// Package photos turns an uploaded picture into a profile photo: a
// 512×512 JPEG made from the decoded pixels only. It is the one place
// uploaded image bytes are parsed, so it is defensive: the format is
// sniffed from the bytes (never the name or Content-Type), the size is
// checked before decoding, decoding is bounded in concurrency and time
// and recovers from decoder panics, and nothing of the original file
// (EXIF, GPS, color profiles, trailing data) reaches the output.
package photos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"time"

	"github.com/gen2brain/h265/heic"
	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	// MaxBytes caps an upload; photos from phones are 2–6 MB.
	MaxBytes = 15 << 20
	// MaxPixels and MaxSide refuse images whose header promises more
	// pixels than any camera makes (decompression bombs), before decoding.
	MaxPixels = 40_000_000
	MaxSide   = 10_000
	// Size is the side of the stored photo, in pixels.
	Size = 512
	// Quality of the stored JPEG.
	Quality = 85
	// Timeout bounds one decode.
	Timeout = 20 * time.Second
)

var (
	// ErrInvalid means the bytes aren't a supported, well-formed image
	// (JPEG, PNG, WebP or HEIF/HEIC).
	ErrInvalid = errors.New("not a supported image")
	// ErrTooLarge means the file or its dimensions exceed the limits.
	ErrTooLarge = errors.New("image too large")
)

// Format is a supported image format.
type Format string

const (
	JPEG Format = "jpeg"
	PNG  Format = "png"
	WebP Format = "webp"
	HEIF Format = "heif"
)

// heifBrands are the ftyp brands of HEIF still images (HEIC from phones,
// and the generic image brands).
var heifBrands = map[string]bool{"heic": true, "heix": true, "hevc": true, "heim": true, "heis": true, "mif1": true, "msf1": true}

// Sniff returns the format of b from its magic bytes, or "".
func Sniff(b []byte) Format {
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return JPEG
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return PNG
	case len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return WebP
	case len(b) >= 16 && string(b[4:8]) == "ftyp":
		size := int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3])
		if size < 16 || size > len(b) {
			size = min(len(b), 256)
		}

		// The major brand, then the compatible brands (after the version).
		if heifBrands[string(b[8:12])] {
			return HEIF
		}

		for i := 16; i+4 <= size; i += 4 {
			if heifBrands[string(b[i:i+4])] {
				return HEIF
			}
		}
	}

	return ""
}

// sem bounds concurrent decodes: each may hold a few hundred MB.
var sem = make(chan struct{}, 2)

// Process decodes data and returns the profile photo as JPEG bytes:
// the centered square, scaled to Size, upright (EXIF orientation for
// JPEG; HEIF's own transforms), on white where it was transparent.
func Process(ctx context.Context, data []byte) ([]byte, error) {
	if len(data) > MaxBytes {
		return nil, ErrTooLarge
	}

	f := Sniff(data)
	if f == "" {
		return nil, ErrInvalid
	}

	cfg, err := decodeConfig(f, data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrInvalid
	}

	if cfg.Width > MaxSide || cfg.Height > MaxSide || cfg.Width*cfg.Height > MaxPixels {
		return nil, fmt.Errorf("%w: %d×%d", ErrTooLarge, cfg.Width, cfg.Height)
	}

	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	type result struct {
		out []byte
		err error
	}

	done := make(chan result, 1)
	// The slot is released when the decode really ends, even after a
	// timeout, so slow decodes can't pile up.
	go func() {
		defer func() { <-sem }()
		defer func() {
			if p := recover(); p != nil {
				done <- result{err: fmt.Errorf("%w: decoder failed: %v", ErrInvalid, p)}
			}
		}()

		out, err := render(f, data)
		done <- result{out, err}
	}()

	select {
	case r := <-done:
		return r.out, r.err
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: decoding took too long", ErrInvalid)
	}
}

func decodeConfig(f Format, data []byte) (image.Config, error) {
	r := bytes.NewReader(data)
	switch f {
	case JPEG:
		return jpeg.DecodeConfig(r)
	case PNG:
		return png.DecodeConfig(r)
	case WebP:
		return webp.DecodeConfig(r)
	case HEIF:
		return heic.DecodeConfig(r)
	}

	return image.Config{}, ErrInvalid
}

func decode(f Format, data []byte) (image.Image, error) {
	r := bytes.NewReader(data)
	switch f {
	case JPEG:
		return jpeg.Decode(r)
	case PNG:
		return png.Decode(r)
	case WebP:
		return webp.Decode(r)
	case HEIF:
		return heic.Decode(r, heic.Options{AutoRotate: true, FrameSizeLimit: MaxPixels, Threads: 2})
	}

	return nil, ErrInvalid
}

func render(f Format, data []byte) ([]byte, error) {
	img, err := decode(f, data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx()*b.Dy() > MaxPixels {
		return nil, ErrInvalid
	}

	// The centered square. Cropping commutes with the orientation's
	// rotations and flips, so orient the small result instead of the
	// full picture.
	side := min(b.Dx(), b.Dy())
	minPt := image.Pt(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2)
	crop := image.Rectangle{Min: minPt, Max: minPt.Add(image.Pt(side, side))}

	// Large pictures: a fast first pass, then a good one.
	src, srcRect := img, crop
	if side > 4*Size {
		mid := image.NewNRGBA(image.Rect(0, 0, 2*Size, 2*Size))
		draw.ApproxBiLinear.Scale(mid, mid.Bounds(), img, crop, draw.Src, nil)
		src, srcRect = mid, mid.Bounds()
	}

	out := image.NewRGBA(image.Rect(0, 0, Size, Size))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(out, out.Bounds(), src, srcRect, draw.Over, nil)

	if f == JPEG {
		if o := jpegOrientation(data); o > 1 {
			out = orient(out, o)
		}
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: Quality}); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// orient applies an EXIF orientation (2–8) to a square image.
func orient(img *image.RGBA, o int) *image.RGBA {
	n := img.Bounds().Dx()
	out := image.NewRGBA(img.Bounds())
	for y := range n {
		for x := range n {
			// (sx, sy) is the stored pixel that shows at (x, y).
			var sx, sy int
			switch o {
			case 2: // mirrored
				sx, sy = n-1-x, y
			case 3: // rotated 180°
				sx, sy = n-1-x, n-1-y
			case 4: // mirrored vertically
				sx, sy = x, n-1-y
			case 5: // transposed
				sx, sy = y, x
			case 6: // rotated 90° clockwise to view
				sx, sy = y, n-1-x
			case 7: // transversed
				sx, sy = n-1-y, n-1-x
			case 8: // rotated 90° counter-clockwise to view
				sx, sy = n-1-y, x
			default:
				return img
			}

			out.SetRGBA(x, y, img.RGBAAt(sx, sy))
		}
	}

	return out
}
