package favicon

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// Size is the side of the stored icon, in pixels.
const Size = 64

// Limits on a decoded image, checked from its header before decoding.
const (
	maxSide   = 4096
	maxPixels = 16 << 20
)

// ErrUnsupported means the bytes aren't an image this package reads, or
// not one usable as an icon (blank, or a wide banner).
var ErrUnsupported = errors.New("unsupported image")

// render decodes an icon and draws it as a size×size PNG: centered,
// scaled to fit, transparent around it. squareOnly refuses an image
// further from square than 1.25:1 (an og:image is usually a banner).
func render(ctx context.Context, data []byte, typ string, squareOnly bool, size int) ([]byte, error) {
	return renderOpts(ctx, data, typ, options{squareOnly: squareOnly, size: size})
}

// options are how render draws.
type options struct {
	squareOnly bool
	size       int
	// trim cuts plain white or transparent margins off a raster image
	// first, so a logo uploaded on a large canvas fills the icon.
	trim bool
}

func renderOpts(ctx context.Context, data []byte, typ string, o options) ([]byte, error) {
	type result struct {
		png []byte
		err error
	}

	// A decoder can't be interrupted: run it aside, and give up on it
	// when the time is up.
	done := make(chan result, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- result{err: fmt.Errorf("%w: decoder panic: %v", ErrUnsupported, p)}
			}
		}()

		png, err := drawIcon(data, typ, o)
		done <- result{png, err}
	}()

	select {
	case r := <-done:
		return r.png, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func drawIcon(data []byte, typ string, o options) ([]byte, error) {
	size := o.size
	var dst *image.NRGBA
	if isSVG(data, typ) {
		var err error
		if dst, err = rasterSVG(data, size); err != nil {
			return nil, err
		}
	} else {
		src, err := decode(data)
		if err != nil {
			return nil, err
		}

		b := src.Bounds()
		if o.trim {
			b = content(src)
		}

		if o.squareOnly && !nearlySquare(b.Dx(), b.Dy()) {
			return nil, fmt.Errorf("%w: %d×%d is not square", ErrUnsupported, b.Dx(), b.Dy())
		}

		dst = image.NewNRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(dst, fit(b.Dx(), b.Dy(), size), src, b, draw.Src, nil)
	}

	if blank(dst) {
		return nil, fmt.Errorf("%w: blank", ErrUnsupported)
	}

	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, dst); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// content is the part of img inside its plain margins: rows and columns
// at the edges that are all transparent or near-white. An image that is
// nothing but margin keeps its bounds.
func content(img image.Image) image.Rectangle {
	b := img.Bounds()
	plain := func(x, y int) bool {
		r, g, bl, a := img.At(x, y).RGBA()
		if a < 0x1000 {
			return true
		}

		// Near-white once laid over white: each channel above 96 %.
		const lim = 0xffff * 96 / 100
		over := func(c uint32) uint32 { return c + (0xffff - a) }

		return over(r) >= lim && over(g) >= lim && over(bl) >= lim
	}

	row := func(y int) bool {
		for x := b.Min.X; x < b.Max.X; x++ {
			if !plain(x, y) {
				return false
			}
		}

		return true
	}

	col := func(x, y0, y1 int) bool {
		for y := y0; y < y1; y++ {
			if !plain(x, y) {
				return false
			}
		}

		return true
	}

	y0, y1 := b.Min.Y, b.Max.Y
	for y0 < y1 && row(y0) {
		y0++
	}

	for y1 > y0 && row(y1-1) {
		y1--
	}

	if y0 >= y1 {
		return b
	}

	x0, x1 := b.Min.X, b.Max.X
	for x0 < x1 && col(x0, y0, y1) {
		x0++
	}

	for x1 > x0 && col(x1-1, y0, y1) {
		x1--
	}

	return image.Rect(x0, y0, x1, y1)
}

// nearlySquare reports whether w×h is within 1.25:1.
func nearlySquare(w, h int) bool {
	return w*4 <= h*5 && h*4 <= w*5
}

// fit is where a w×h image goes in the size×size icon: as large as fits,
// centered.
func fit(w, h, size int) image.Rectangle {
	if w <= 0 || h <= 0 {
		return image.Rect(0, 0, size, size)
	}

	sw, sh := size, size
	if w > h {
		sh = max(1, size*h/w)
	} else {
		sw = max(1, size*w/h)
	}

	x, y := (size-sw)/2, (size-sh)/2

	return image.Rect(x, y, x+sw, y+sh)
}

// blank reports whether nothing at all was drawn.
func blank(img *image.NRGBA) bool {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			return false
		}
	}

	return true
}

func isSVG(data []byte, typ string) bool {
	if typ == "image/svg+xml" {
		return true
	}

	head := strings.ToLower(string(data[:min(len(data), 1024)]))

	return strings.Contains(head, "<svg")
}

// rasterSVG draws an SVG into the icon. Only its shapes are drawn: oksvg
// knows no scripts, external references or embedded images, and <use>
// only refers within the file, with limits on depth and expansions.
func rasterSVG(data []byte, size int) (*image.NRGBA, error) {
	if len(data) > maxSVG {
		return nil, ErrTooLarge
	}

	icon, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}

	w, h := icon.ViewBox.W, icon.ViewBox.H
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("%w: SVG without a size", ErrUnsupported)
	}

	r := fit(int(w*1000), int(h*1000), size)
	icon.SetTarget(float64(r.Min.X), float64(r.Min.Y), float64(r.Dx()), float64(r.Dy()))

	rgba := image.NewRGBA(image.Rect(0, 0, size, size))
	scanner := rasterx.NewScannerGV(size, size, rgba, rgba.Bounds())
	icon.Draw(rasterx.NewDasher(size, size, scanner), 1)

	out := image.NewNRGBA(rgba.Bounds())
	draw.Draw(out, out.Bounds(), rgba, image.Point{}, draw.Src)

	return out, nil
}

// decode decodes a raster image of a format sniffed from its bytes,
// refusing one whose header promises too many pixels.
func decode(data []byte) (image.Image, error) {
	type format struct {
		magic  func([]byte) bool
		config func([]byte) (image.Config, error)
		decode func([]byte) (image.Image, error)
	}

	reader := func(f func(r *bytes.Reader) (image.Config, error)) func([]byte) (image.Config, error) {
		return func(b []byte) (image.Config, error) { return f(bytes.NewReader(b)) }
	}
	decoder := func(f func(r *bytes.Reader) (image.Image, error)) func([]byte) (image.Image, error) {
		return func(b []byte) (image.Image, error) { return f(bytes.NewReader(b)) }
	}

	formats := []format{
		{
			func(b []byte) bool { return bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) },
			reader(func(r *bytes.Reader) (image.Config, error) { return png.DecodeConfig(r) }),
			decoder(func(r *bytes.Reader) (image.Image, error) { return png.Decode(r) }),
		},
		{
			func(b []byte) bool { return len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF },
			reader(func(r *bytes.Reader) (image.Config, error) { return jpeg.DecodeConfig(r) }),
			decoder(func(r *bytes.Reader) (image.Image, error) { return jpeg.Decode(r) }),
		},
		{
			func(b []byte) bool { return bytes.HasPrefix(b, []byte("GIF8")) },
			reader(func(r *bytes.Reader) (image.Config, error) { return gif.DecodeConfig(r) }),
			decoder(func(r *bytes.Reader) (image.Image, error) { return gif.Decode(r) }),
		},
		{
			func(b []byte) bool { return len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP" },
			reader(func(r *bytes.Reader) (image.Config, error) { return webp.DecodeConfig(r) }),
			decoder(func(r *bytes.Reader) (image.Image, error) { return webp.Decode(r) }),
		},
		{
			func(b []byte) bool { return bytes.HasPrefix(b, []byte("BM")) },
			reader(func(r *bytes.Reader) (image.Config, error) { return bmp.DecodeConfig(r) }),
			decoder(func(r *bytes.Reader) (image.Image, error) { return bmp.Decode(r) }),
		},
	}

	if bytes.HasPrefix(data, []byte{0, 0, 1, 0}) {
		return decodeICO(data)
	}

	for _, f := range formats {
		if !f.magic(data) {
			continue
		}

		cfg, err := f.config(data)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
		}

		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxSide || cfg.Height > maxSide || cfg.Width*cfg.Height > maxPixels {
			return nil, fmt.Errorf("%w: %d×%d", ErrUnsupported, cfg.Width, cfg.Height)
		}

		img, err := f.decode(data)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
		}

		return img, nil
	}

	return nil, ErrUnsupported
}

// icoEntry is one image of an .ico file.
type icoEntry struct {
	side, bpp int
	data      []byte
}

// decodeICO decodes the largest image of an .ico file that decodes: a
// PNG, or a BMP without its file header (a DIB) whose height counts its
// AND mask too.
func decodeICO(data []byte) (image.Image, error) {
	if len(data) < 6 {
		return nil, ErrUnsupported
	}

	n := int(binary.LittleEndian.Uint16(data[4:]))
	var entries []icoEntry
	for i := range n {
		at := 6 + 16*i
		if at+16 > len(data) {
			break
		}

		e := data[at : at+16]
		side := int(e[0])
		if side == 0 {
			side = 256
		}

		size, offset := int(binary.LittleEndian.Uint32(e[8:])), int(binary.LittleEndian.Uint32(e[12:]))
		if size <= 0 || offset < 0 || offset > len(data) || size > len(data)-offset {
			continue
		}

		entries = append(entries, icoEntry{side: side, bpp: int(binary.LittleEndian.Uint16(e[6:])), data: data[offset : offset+size]})
	}

	slices.SortStableFunc(entries, func(a, b icoEntry) int {
		if a.side != b.side {
			return b.side - a.side
		}

		return b.bpp - a.bpp
	})

	for _, e := range entries {
		var img image.Image
		var err error
		if bytes.HasPrefix(e.data, []byte("\x89PNG")) {
			img, err = decode(e.data)
		} else {
			img, err = decodeDIB(e.data)
		}

		if err == nil {
			return img, nil
		}
	}

	return nil, fmt.Errorf("%w: no image in the .ico", ErrUnsupported)
}

// decodeDIB decodes an .ico's bitmap: 1, 4 or 8 bits with a palette, or
// 24 or 32 bits, rows bottom up, followed (except mostly for 32 bits,
// which have alpha) by a 1-bit AND mask of the transparent pixels.
func decodeDIB(d []byte) (image.Image, error) {
	if len(d) < 40 {
		return nil, ErrUnsupported
	}

	header := int(binary.LittleEndian.Uint32(d[0:]))
	w := int(int32(binary.LittleEndian.Uint32(d[4:])))
	h := int(int32(binary.LittleEndian.Uint32(d[8:]))) / 2
	bpp := int(binary.LittleEndian.Uint16(d[14:]))
	compression := binary.LittleEndian.Uint32(d[16:])
	colors := int(binary.LittleEndian.Uint32(d[32:]))
	if header < 40 || header > len(d) || w <= 0 || h <= 0 || w > 256 || h > 256 || (compression != 0 && compression != 3) {
		return nil, ErrUnsupported
	}

	at := header
	var palette []color.NRGBA
	if bpp <= 8 {
		if bpp != 1 && bpp != 4 && bpp != 8 {
			return nil, ErrUnsupported
		}

		if colors == 0 || colors > 1<<bpp {
			colors = 1 << bpp
		}

		if at+4*colors > len(d) {
			return nil, ErrUnsupported
		}

		for i := range colors {
			p := d[at+4*i:]
			palette = append(palette, color.NRGBA{R: p[2], G: p[1], B: p[0], A: 255})
		}

		at += 4 * colors
	} else if bpp != 24 && bpp != 32 {
		return nil, ErrUnsupported
	}

	stride := (w*bpp + 31) / 32 * 4
	maskStride := (w + 31) / 32 * 4
	if at+stride*h > len(d) {
		return nil, ErrUnsupported
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	anyAlpha := false
	for y := range h {
		row := d[at+stride*(h-1-y):]
		for x := range w {
			var c color.NRGBA
			switch bpp {
			case 32:
				c = color.NRGBA{R: row[4*x+2], G: row[4*x+1], B: row[4*x], A: row[4*x+3]}
				anyAlpha = anyAlpha || c.A != 0
			case 24:
				c = color.NRGBA{R: row[3*x+2], G: row[3*x+1], B: row[3*x], A: 255}
			default:
				bit := x * bpp
				idx := int(row[bit/8]>>(8-bpp-bit%8)) & (1<<bpp - 1)
				if idx < len(palette) {
					c = palette[idx]
				}
			}

			img.SetNRGBA(x, y, c)
		}
	}

	if bpp == 32 && anyAlpha {
		return img, nil
	}

	// The AND mask, when there is one, says which pixels are transparent.
	mask := at + stride*h
	if mask+maskStride*h > len(d) {
		if bpp == 32 {
			opaque(img)
		}

		return img, nil
	}

	for y := range h {
		row := d[mask+maskStride*(h-1-y):]
		for x := range w {
			i := img.PixOffset(x, y) + 3
			if row[x/8]>>(7-x%8)&1 == 1 {
				img.Pix[i] = 0
			} else {
				img.Pix[i] = 255
			}
		}
	}

	return img, nil
}

func opaque(img *image.NRGBA) {
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
}
