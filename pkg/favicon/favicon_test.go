package favicon

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"sitnis/pkg/netguard"
)

var (
	red   = color.NRGBA{255, 0, 0, 255}
	green = color.NRGBA{0, 255, 0, 255}
	blue  = color.NRGBA{0, 0, 255, 255}
	gray  = color.NRGBA{128, 128, 128, 255}
)

// solid is a w×h PNG of one color.
func solid(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}

	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

// center decodes an icon and returns its middle pixel, checking its size.
func center(t *testing.T, icon []byte) color.NRGBA {
	t.Helper()

	img, err := png.Decode(bytes.NewReader(icon))
	if err != nil {
		t.Fatal(err)
	}

	if b := img.Bounds(); b.Dx() != Size || b.Dy() != Size {
		t.Fatalf("icon is %v", b)
	}

	return color.NRGBAModel.Convert(img.At(Size/2, Size/2)).(color.NRGBA)
}

// ico wraps images in an .ico file: PNGs, or DIBs.
func ico(entries ...[]byte) []byte {
	var b bytes.Buffer
	b.Write([]byte{0, 0, 1, 0})
	_ = binary.Write(&b, binary.LittleEndian, uint16(len(entries)))
	offset := 6 + 16*len(entries)
	for _, e := range entries {
		dir := make([]byte, 16)
		dir[0], dir[1] = 32, 32
		binary.LittleEndian.PutUint16(dir[6:], 32)
		binary.LittleEndian.PutUint32(dir[8:], uint32(len(e)))
		binary.LittleEndian.PutUint32(dir[12:], uint32(offset))
		b.Write(dir)
		offset += len(e)
	}

	for _, e := range entries {
		b.Write(e)
	}

	return b.Bytes()
}

// dib32 is a w×w 32-bit .ico bitmap of one color, alpha included.
func dib32(w int, c color.NRGBA) []byte {
	d := make([]byte, 40+4*w*w+((w+31)/32*4)*w)
	binary.LittleEndian.PutUint32(d[0:], 40)
	binary.LittleEndian.PutUint32(d[4:], uint32(w))
	binary.LittleEndian.PutUint32(d[8:], uint32(2*w))
	binary.LittleEndian.PutUint16(d[12:], 1)
	binary.LittleEndian.PutUint16(d[14:], 32)
	for i := 0; i < w*w; i++ {
		p := d[40+4*i:]
		p[0], p[1], p[2], p[3] = c.B, c.G, c.R, c.A
	}

	return d
}

// site serves pages and files; a path without content is a 404.
func site(t *testing.T, files map[string]string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}

		switch {
		case strings.HasSuffix(r.URL.Path, ".svg"):
			w.Header().Set("Content-Type", "image/svg+xml")
		case strings.HasPrefix(body, "<!doctype") || strings.HasPrefix(body, "<html"):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
		}

		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return srv
}

func fetcher() *Fetcher {
	cfg := DefaultConfig()
	cfg.AllowPrivate = true

	return New(cfg)
}

func TestFetchOrder(t *testing.T) {
	big, small, banner := string(solid(t, 180, 180, red)), string(solid(t, 16, 16, green)), string(solid(t, 1200, 630, blue))
	square := string(solid(t, 300, 300, gray))
	head := func(tags string) string {
		return "<!doctype html><html><head>" + tags + "</head><body><link rel=icon href=/late.png></body></html>"
	}

	for name, c := range map[string]struct {
		files map[string]string
		want  color.NRGBA
	}{
		"og:logo first": {map[string]string{
			"/":         head(`<meta property="og:image" content="/square.png"><meta property="og:logo" content="/logo.png"><link rel=icon href=/small.png>`),
			"/logo.png": big, "/square.png": square, "/small.png": small,
		}, red},
		"square og:image": {map[string]string{
			"/":           head(`<meta property="og:image" content="/square.png"><link rel=icon href=/small.png>`),
			"/square.png": square, "/small.png": small,
		}, gray},
		"banner og:image skipped": {map[string]string{
			"/":           head(`<meta property="og:image" content="/banner.png"><link rel="shortcut icon" href="/small.png">`),
			"/banner.png": banner, "/small.png": small,
		}, green},
		"largest link first": {map[string]string{
			"/":          head(`<link rel=icon sizes=16x16 href=/small.png><link rel=apple-touch-icon href=/touch.png>`),
			"/small.png": small, "/touch.png": big,
		}, red},
		"broken candidate skipped": {map[string]string{
			"/":           head(`<link rel=icon sizes=192x192 href=/broken.png><link rel=icon sizes=16x16 href=/small.png>`),
			"/broken.png": "not a png", "/small.png": small,
		}, green},
		"relative to base": {map[string]string{
			"/":                 head(`<base href="/assets/"><link rel=icon href="small.png">`),
			"/assets/small.png": small,
		}, green},
		"favicon.ico with a PNG": {map[string]string{
			"/":            head(``),
			"/favicon.ico": string(ico(solid(t, 32, 32, blue))),
		}, blue},
		"favicon.ico with a bitmap": {map[string]string{
			"/":            head(``),
			"/favicon.ico": string(ico(dib32(32, green))),
		}, green},
		"no page, favicon.ico": {map[string]string{
			"/favicon.ico": string(ico(solid(t, 16, 16, red))),
		}, red},
		"data URL": {map[string]string{
			"/": head(`<link rel=icon href="data:image/png;base64,` + base64.StdEncoding.EncodeToString(solid(t, 16, 16, blue)) + `">`),
		}, blue},
		"oversized skipped": {map[string]string{
			"/":          head(`<link rel=icon sizes=512x512 href=/huge.png><link rel=icon sizes=16x16 href=/small.png>`),
			"/huge.png":  strings.Repeat("x", maxImage+10),
			"/small.png": small,
		}, green},
	} {
		srv := site(t, c.files)
		icon, err := fetcher().Fetch(t.Context(), srv.URL+"/")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		if got := center(t, icon); got != c.want {
			t.Errorf("%s: center %v, want %v", name, got, c.want)
		}
	}
}

func TestFetchSVG(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><script>alert(1)</script>` +
		`<image href="http://127.0.0.1:1/x.png" width="10" height="10"/><rect width="10" height="10" fill="#0000ff"/></svg>`
	small := string(solid(t, 16, 16, green))

	for name, c := range map[string]struct {
		files map[string]string
		want  color.NRGBA
	}{
		// An SVG ranks after a big raster icon, before a small one.
		"svg before small": {map[string]string{
			"/":          `<!doctype html><head><link rel=icon sizes=16x16 href=/small.png><link rel=icon type="image/svg+xml" href=/icon.svg>`,
			"/icon.svg":  svg,
			"/small.png": small,
		}, blue},
		"unparseable svg skipped": {map[string]string{
			"/":          `<!doctype html><head><link rel=icon href=/icon.svg><link rel=icon sizes=16x16 href=/small.png>`,
			"/icon.svg":  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><filter id="f"/><g filter="url(#f)"/></svg>`,
			"/small.png": small,
		}, green},
	} {
		srv := site(t, c.files)
		icon, err := fetcher().Fetch(t.Context(), srv.URL+"/")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		// The output is a plain PNG: nothing of the SVG is left.
		if bytes.Contains(icon, []byte("script")) || bytes.Contains(icon, []byte("<svg")) {
			t.Errorf("%s: SVG text in the icon", name)
		}

		if got := center(t, icon); got != c.want {
			t.Errorf("%s: center %v, want %v", name, got, c.want)
		}
	}
}

func TestFetchFails(t *testing.T) {
	// Nothing usable.
	srv := site(t, map[string]string{"/": `<!doctype html><head><link rel=icon href=/x.png></head>`, "/x.png": "nope"})
	if _, err := fetcher().Fetch(t.Context(), srv.URL); !errors.Is(err, ErrNotFound) {
		t.Errorf("nothing usable: %v", err)
	}

	// The server's own networks are refused.
	if _, err := New(DefaultConfig()).Fetch(t.Context(), srv.URL); !errors.Is(err, netguard.ErrPrivate) {
		t.Errorf("loopback: %v", err)
	}

	// A redirect to a private address too, after the first public hop
	// would have been fine: the dial itself is checked.
	if _, err := New(DefaultConfig()).Fetch(t.Context(), "http://localhost:1/"); !errors.Is(err, netguard.ErrPrivate) {
		t.Errorf("localhost: %v", err)
	}

	for _, s := range []string{"ftp://example.com", "javascript:alert(1)", "/relative", "https://"} {
		if _, err := fetcher().Fetch(t.Context(), s); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func TestParse(t *testing.T) {
	base, _ := url.Parse("https://example.com/app/")
	got := parse([]byte(`<html><head>
		<link rel="icon" sizes="16x16 32x32" href="/i32.png">
		<link rel="mask-icon" href="mask.svg" color="#000">
		<link rel="icon" href="javascript:alert(1)">
		<meta name="og:logo" content="https://cdn.example.com/logo.png">
		</head><body><link rel="icon" href="/body.png">`), base)

	want := []candidate{
		{url: "https://example.com/i32.png", kind: smallIcon, size: 32},
		{url: "https://example.com/app/mask.svg", kind: maskIcon, svg: true},
		{url: "https://cdn.example.com/logo.png", kind: ogLogo},
	}

	if len(got) != len(want) {
		t.Fatalf("parse = %+v", got)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("candidate %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestContentTrimsPlainMargins(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 100, 40))
	for i := range img.Pix {
		img.Pix[i] = 0xff // white, opaque
	}

	for y := 10; y < 20; y++ {
		for x := 30; x < 50; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, A: 255})
		}
	}

	if got, want := content(img), image.Rect(30, 10, 50, 20); got != want {
		t.Fatalf("content = %v, want %v", got, want)
	}

	clear := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	clear.SetNRGBA(4, 6, color.NRGBA{B: 255, A: 255})
	if got, want := content(clear), image.Rect(4, 6, 5, 7); got != want {
		t.Fatalf("content of a transparent image = %v, want %v", got, want)
	}

	blankImg := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	if got := content(blankImg); got != blankImg.Bounds() {
		t.Fatalf("content of a blank image = %v, want its bounds", got)
	}
}
