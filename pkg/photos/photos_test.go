package photos

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"testing"
)

func solid(w, h int, fill func(x, y int) color.Color) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, fill(x, y))
		}
	}

	return img
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

// withOrientation inserts an EXIF APP1 segment with the orientation tag
// right after the JPEG's SOI marker.
func withOrientation(jpg []byte, o uint16) []byte {
	var tiff bytes.Buffer
	tiff.WriteString("MM\x00\x2a")
	_ = binary.Write(&tiff, binary.BigEndian, uint32(8)) // IFD0 offset
	_ = binary.Write(&tiff, binary.BigEndian, uint16(1)) // one entry
	_ = binary.Write(&tiff, binary.BigEndian, []uint16{0x0112, 3})
	_ = binary.Write(&tiff, binary.BigEndian, uint32(1))
	_ = binary.Write(&tiff, binary.BigEndian, []uint16{o, 0})
	_ = binary.Write(&tiff, binary.BigEndian, uint32(0)) // no next IFD

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	seg = append(seg, payload...)

	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)

	return append(out, jpg[2:]...)
}

// checkOutput decodes a result and checks it's a clean 512×512 JPEG.
func checkOutput(t *testing.T, out []byte) image.Image {
	t.Helper()
	if Sniff(out) != JPEG || bytes.Contains(out, []byte("Exif\x00\x00")) {
		t.Fatal("output is not a JPEG without EXIF")
	}

	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}

	if b := img.Bounds(); b.Dx() != Size || b.Dy() != Size {
		t.Fatalf("output %v", b)
	}

	return img
}

func near(c color.Color, r, g, b uint8) bool {
	cr, cg, cb, _ := c.RGBA()
	d := func(a uint32, b uint8) bool { x := int(a>>8) - int(b); return x > -40 && x < 40 }
	return d(cr, r) && d(cg, g) && d(cb, b)
}

func TestSniff(t *testing.T) {
	heif, _ := os.ReadFile("testdata/basic.heic")
	for name, c := range map[string]struct {
		b    []byte
		want Format
	}{
		"jpeg":     {[]byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0}, JPEG},
		"png":      {[]byte("\x89PNG\r\n\x1a\n...."), PNG},
		"webp":     {[]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), WebP},
		"heif":     {heif, HEIF},
		"text":     {[]byte("<?php system($_GET['c']); ?>"), ""},
		"svg":      {[]byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), ""},
		"mp4":      {[]byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isomiso2"), ""},
		"empty":    {nil, ""},
		"riff avi": {[]byte("RIFF\x00\x00\x00\x00AVI LIST"), ""},
	} {
		if got := Sniff(c.b); got != c.want {
			t.Errorf("%s: Sniff = %q, want %q", name, got, c.want)
		}
	}
}

func TestProcessCropsAndScales(t *testing.T) {
	// 300×200, red in the middle 200×200, blue on the sides: the centered
	// square is all red.
	src := solid(300, 200, func(x, _ int) color.Color {
		if x >= 50 && x < 250 {
			return color.NRGBA{255, 0, 0, 255}
		}
		return color.NRGBA{0, 0, 255, 255}
	})

	for name, data := range map[string][]byte{"jpeg": encodeJPEG(t, src), "png": encodePNG(t, src)} {
		out, err := Process(context.Background(), data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		img := checkOutput(t, out)
		for _, p := range []image.Point{{5, 5}, {506, 5}, {256, 256}, {5, 506}} {
			if !near(img.At(p.X, p.Y), 255, 0, 0) {
				t.Fatalf("%s: pixel %v is %v, want red", name, p, img.At(p.X, p.Y))
			}
		}
	}
}

func TestProcessTransparentOnWhite(t *testing.T) {
	src := solid(64, 64, func(int, int) color.Color { return color.NRGBA{0, 0, 0, 0} })
	out, err := Process(context.Background(), encodePNG(t, src))
	if err != nil {
		t.Fatal(err)
	}

	if c := checkOutput(t, out).At(10, 10); !near(c, 255, 255, 255) {
		t.Fatalf("transparent became %v, want white", c)
	}
}

func TestProcessJPEGOrientation(t *testing.T) {
	// Stored: red on the left, blue on the right. Orientation 6 means
	// "rotate 90° clockwise to view": red ends up on top.
	src := solid(100, 100, func(x, _ int) color.Color {
		if x < 50 {
			return color.NRGBA{255, 0, 0, 255}
		}
		return color.NRGBA{0, 0, 255, 255}
	})
	data := withOrientation(encodeJPEG(t, src), 6)

	if o := jpegOrientation(data); o != 6 {
		t.Fatalf("orientation %d", o)
	}

	out, err := Process(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}

	img := checkOutput(t, out)
	if !near(img.At(256, 40), 255, 0, 0) || !near(img.At(256, 470), 0, 0, 255) {
		t.Fatalf("top %v, bottom %v: not rotated", img.At(256, 40), img.At(256, 470))
	}
}

func TestProcessHEIF(t *testing.T) {
	data, err := os.ReadFile("testdata/basic.heic")
	if err != nil {
		t.Fatal(err)
	}

	out, err := Process(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}

	checkOutput(t, out)
}

// pngClaiming is a valid PNG header (correct CRC) whose IHDR claims the
// given size; there are no pixels behind it.
func pngClaiming(w, h uint32) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 6 // 8-bit RGBA

	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	_ = binary.Write(&b, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))

	return b.Bytes()
}

func TestProcessRefuses(t *testing.T) {
	jpg := encodeJPEG(t, solid(64, 64, func(int, int) color.Color { return color.White }))

	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"text":           {[]byte("hello, this is not a photo"), ErrInvalid},
		"truncated jpeg": {jpg[:len(jpg)/2], ErrInvalid},
		"bomb":           {pngClaiming(50_000, 50_000), ErrTooLarge},
		"too wide":       {pngClaiming(12_000, 10), ErrTooLarge},
		"zero size":      {pngClaiming(0, 0), ErrInvalid},
		"too many bytes": {append(append([]byte{}, jpg...), make([]byte, MaxBytes)...), ErrTooLarge},
		"heif header only": {func() []byte {
			b, _ := os.ReadFile("testdata/basic.heic")
			return b[:64]
		}(), ErrInvalid},
	} {
		if _, err := Process(context.Background(), c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

func TestJPEGOrientationMalformed(t *testing.T) {
	// Garbage after the SOI, lying segment sizes and truncated EXIF must
	// not panic or read out of bounds.
	for _, b := range [][]byte{
		{0xFF, 0xD8},
		{0xFF, 0xD8, 0xFF, 0xE1, 0xFF, 0xFF, 'E', 'x', 'i', 'f'},
		{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x0A, 'E', 'x', 'i', 'f', 0, 0, 'M', 'M'},
		withOrientation([]byte{0xFF, 0xD8}, 9),
	} {
		if o := jpegOrientation(b); o != 1 {
			t.Errorf("%x: orientation %d", b, o)
		}
	}
}
