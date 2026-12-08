package mailer

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"
)

const diacritics = "č ć š ž đ Č Ć Š Ž Đ"

// testMessage is a message with Serbian text everywhere.
func testMessage() Message {
	return Message{
		From:    Address{Address: "sitnis@example.com", Name: "Sitniš"},
		To:      Address{Address: "milos@example.org", Name: "Miloš Đorđević"},
		Subject: "Izveštaj za novembar: " + diacritics + " — dugačak naslov koji se mora preklopiti u više redova",
		Text:    "Zdravo, Miloše!\n\n" + diacritics + "\n" + strings.Repeat("dugačak red ", 20) + "\n",
		HTML:    "<p>Zdravo, <b>Miloše</b>!</p>\r\n<p>" + diacritics + "</p>",
		Date:    time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
	}
}

// parsed is a built message read back.
type parsed struct {
	msg   *mail.Message
	parts []*multipart.Part
	// bodies are the decoded part bodies, in order.
	bodies [][]byte
}

// parse reads raw back with net/mail and mime/multipart, descending into
// a nested multipart/alternative.
func parse(t *testing.T, raw []byte) parsed {
	t.Helper()

	m, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}

	p := parsed{msg: m}
	p.walk(t, m.Header.Get("Content-Type"), m.Body)

	return p
}

// walk collects the leaf parts of a multipart body.
func (p *parsed) walk(t *testing.T, contentType string, body io.Reader) {
	t.Helper()

	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.HasPrefix(mediaType, "multipart/") {
		t.Fatalf("Content-Type %q: not multipart (%v)", contentType, err)
	}

	r := multipart.NewReader(body, params["boundary"])

	for {
		part, err := r.NextRawPart()
		if err == io.EOF {
			return
		}

		if err != nil {
			t.Fatalf("NextRawPart: %v", err)
		}

		ct := part.Header.Get("Content-Type")
		if strings.HasPrefix(ct, "multipart/") {
			p.walk(t, ct, part)
			continue
		}

		data, err := io.ReadAll(decoder(part))
		if err != nil {
			t.Fatalf("read part %q: %v", ct, err)
		}

		p.parts = append(p.parts, part)
		p.bodies = append(p.bodies, data)
	}
}

// decoder undoes a part's Content-Transfer-Encoding.
func decoder(part *multipart.Part) io.Reader {
	switch strings.ToLower(part.Header.Get("Content-Transfer-Encoding")) {
	case "quoted-printable":
		return quotedprintable.NewReader(part)
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, part)
	default:
		return part
	}
}

func TestBuildAlternative(t *testing.T) {
	msg := testMessage()

	raw, err := Build(msg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	p := parse(t, raw)

	if ct := p.msg.Header.Get("Content-Type"); !strings.HasPrefix(ct, "multipart/alternative;") {
		t.Errorf("Content-Type = %q, want multipart/alternative", ct)
	}

	if len(p.parts) != 2 {
		t.Fatalf("got %d parts, want 2", len(p.parts))
	}

	wantTypes := []string{"text/plain; charset=UTF-8", "text/html; charset=UTF-8"}
	for i, want := range wantTypes {
		if got := p.parts[i].Header.Get("Content-Type"); got != want {
			t.Errorf("part %d Content-Type = %q, want %q", i, got, want)
		}

		if got := p.parts[i].Header.Get("Content-Transfer-Encoding"); got != "quoted-printable" {
			t.Errorf("part %d Content-Transfer-Encoding = %q", i, got)
		}
	}

	// The text round-trips, with each line ending in CRLF.
	if want := strings.ReplaceAll(msg.Text, "\n", "\r\n"); string(p.bodies[0]) != want {
		t.Errorf("text = %q, want %q", p.bodies[0], want)
	}

	if !strings.Contains(string(p.bodies[1]), "<p>"+diacritics+"</p>") {
		t.Errorf("HTML lost the diacritics: %q", p.bodies[1])
	}

	if got := p.msg.Header.Get("Auto-Submitted"); got != "auto-generated" {
		t.Errorf("Auto-Submitted = %q", got)
	}

	if got := p.msg.Header.Get("MIME-Version"); got != "1.0" {
		t.Errorf("MIME-Version = %q", got)
	}

	if got := p.msg.Header.Get("Date"); got != "Tue, 01 Dec 2026 08:00:00 +0000" {
		t.Errorf("Date = %q", got)
	}

	if id := p.msg.Header.Get("Message-ID"); !strings.HasPrefix(id, "<") || !strings.HasSuffix(id, "@example.com>") {
		t.Errorf("Message-ID = %q", id)
	}
}

func TestBuildHeadersDecode(t *testing.T) {
	msg := testMessage()

	raw, err := Build(msg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	p := parse(t, raw)

	var dec mime.WordDecoder

	subject, err := dec.DecodeHeader(p.msg.Header.Get("Subject"))
	if err != nil || subject != msg.Subject {
		t.Errorf("Subject decodes to %q (%v), want %q", subject, err, msg.Subject)
	}

	from, err := p.msg.Header.AddressList("From")
	if err != nil || len(from) != 1 || from[0].Name != msg.From.Name || from[0].Address != msg.From.Address {
		t.Errorf("From = %v (%v)", from, err)
	}

	to, err := p.msg.Header.AddressList("To")
	if err != nil || len(to) != 1 || to[0].Name != msg.To.Name || to[0].Address != msg.To.Address {
		t.Errorf("To = %v (%v)", to, err)
	}

	// Header lines carry only ASCII.
	head, _, _ := bytes.Cut(raw, []byte("\r\n\r\n"))
	for _, b := range head {
		if b >= 0x80 {
			t.Fatalf("non-ASCII byte in the header:\n%s", head)
		}
	}
}

func TestBuildLines(t *testing.T) {
	msg := testMessage()
	msg.HTML = "<p>" + strings.Repeat("ž", 2000) + "</p>"
	msg.Attachments = []Attachment{{Name: "a.bin", Data: bytes.Repeat([]byte{0xff}, 5000)}}

	raw, err := Build(msg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if !bytes.HasSuffix(raw, []byte("\r\n")) {
		t.Error("message doesn't end in CRLF")
	}

	for i, line := range bytes.Split(raw, []byte("\r\n")) {
		if bytes.ContainsAny(line, "\r\n") {
			t.Fatalf("line %d has a bare CR or LF: %q", i, line)
		}

		if len(line) > 998 {
			t.Fatalf("line %d is %d bytes long", i, len(line))
		}
	}
}

func TestBuildAttachments(t *testing.T) {
	msg := testMessage()
	pdf := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte{0, 1, 2, 0xfe}, 100)...)
	msg.Attachments = []Attachment{
		{Name: "sitnis-2026-11.pdf", ContentType: "application/pdf", Data: pdf},
		{Name: "izveštaj čćžšđ.csv", Data: []byte("a;b\n")},
	}

	raw, err := Build(msg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	p := parse(t, raw)

	if ct := p.msg.Header.Get("Content-Type"); !strings.HasPrefix(ct, "multipart/mixed;") {
		t.Errorf("Content-Type = %q, want multipart/mixed", ct)
	}

	if len(p.parts) != 4 {
		t.Fatalf("got %d parts, want 4", len(p.parts))
	}

	if !strings.HasPrefix(p.parts[0].Header.Get("Content-Type"), "text/plain") ||
		!strings.HasPrefix(p.parts[1].Header.Get("Content-Type"), "text/html") {
		t.Error("the alternative part doesn't come first")
	}

	for i, a := range msg.Attachments {
		part := p.parts[2+i]

		if got := part.FileName(); got != a.Name {
			t.Errorf("attachment %d file name = %q, want %q", i, got, a.Name)
		}

		if !bytes.Equal(p.bodies[2+i], a.Data) {
			t.Errorf("attachment %d data differs", i)
		}
	}

	if got := p.parts[2].Header.Get("Content-Type"); !strings.HasPrefix(got, "application/pdf;") {
		t.Errorf("PDF Content-Type = %q", got)
	}

	if got := p.parts[3].Header.Get("Content-Type"); !strings.HasPrefix(got, "application/octet-stream;") {
		t.Errorf("default Content-Type = %q", got)
	}
}

func TestBuildInline(t *testing.T) {
	msg := testMessage()
	msg.HTML = `<img src="cid:` + LogoCID + `" alt=""><p>Zdravo</p>`
	msg.Inline = InlineFor(msg.HTML)
	msg.Attachments = []Attachment{{Name: "sitnis-2026-11.pdf", ContentType: "application/pdf", Data: []byte("%PDF-1.7")}}

	raw, err := Build(msg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if !bytes.Contains(raw, []byte("Content-Type: multipart/related; boundary=")) ||
		!bytes.Contains(raw, []byte(`type="text/html"`)) {
		t.Error("no multipart/related part of type text/html")
	}

	p := parse(t, raw)
	want := []string{"text/plain", "text/html", "image/png", "application/pdf"}
	if len(p.parts) != len(want) {
		t.Fatalf("got %d parts, want %d", len(p.parts), len(want))
	}

	for i, w := range want {
		if ct := p.parts[i].Header.Get("Content-Type"); !strings.HasPrefix(ct, w) {
			t.Errorf("part %d Content-Type = %q, want %s", i, ct, w)
		}
	}

	logo := p.parts[2]
	if got := logo.Header.Get("Content-ID"); got != "<"+LogoCID+">" {
		t.Errorf("Content-ID = %q", got)
	}

	if got := logo.Header.Get("Content-Disposition"); got != "inline" {
		t.Errorf("Content-Disposition = %q", got)
	}

	if !bytes.Equal(p.bodies[2], logoPNG) || !bytes.HasPrefix(logoPNG, []byte("\x89PNG")) {
		t.Error("the logo isn't the embedded PNG")
	}

	if InlineFor("<p>no logo</p>") != nil {
		t.Error("InlineFor adds the logo to HTML that doesn't show it")
	}
}

func TestBuildIdempotency(t *testing.T) {
	msg := testMessage()
	msg.ID = "0193a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
	msg.IdempotencyKey = "verify/" + msg.ID

	raw, err := Build(msg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	p := parse(t, raw)
	if got := p.msg.Header.Get("Resend-Idempotency-Key"); got != msg.IdempotencyKey {
		t.Errorf("Resend-Idempotency-Key = %q", got)
	}

	if got := p.msg.Header.Get("Message-ID"); got != "<"+msg.ID+"@example.com>" {
		t.Errorf("Message-ID = %q", got)
	}

	// Without them: a random Message-ID and no key.
	raw, err = Build(testMessage())
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(raw, []byte("Resend-Idempotency-Key")) {
		t.Error("key header without a key")
	}

	for _, bad := range []Message{
		{IdempotencyKey: strings.Repeat("k", 257)},
		{IdempotencyKey: "has space"},
		{IdempotencyKey: "line\r\nBcc: x@example.com"},
		{ID: "a@b"},
		{ID: "a>b"},
	} {
		msg := testMessage()
		msg.ID, msg.IdempotencyKey = bad.ID, bad.IdempotencyKey
		if _, err := Build(msg); err == nil {
			t.Errorf("Build accepted ID %q, key %q", bad.ID, bad.IdempotencyKey)
		}
	}

	msg = testMessage()
	msg.IdempotencyKey = strings.Repeat("k", 256)
	if _, err := Build(msg); err != nil {
		t.Errorf("256-character key: %v", err)
	}
}

func TestBuildUnsubscribe(t *testing.T) {
	msg := testMessage()

	raw, err := Build(msg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	h := parse(t, raw).msg.Header
	if h.Get("List-Unsubscribe") != "" || h.Get("List-Unsubscribe-Post") != "" {
		t.Error("List-Unsubscribe set without an UnsubscribeURL")
	}

	msg.UnsubscribeURL = "https://sitnis.example.com/email/unsubscribe/abc_DEF-123"

	raw, err = Build(msg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	h = parse(t, raw).msg.Header
	if got := h.Get("List-Unsubscribe"); got != "<"+msg.UnsubscribeURL+">" {
		t.Errorf("List-Unsubscribe = %q", got)
	}

	if got := h.Get("List-Unsubscribe-Post"); got != "List-Unsubscribe=One-Click" {
		t.Errorf("List-Unsubscribe-Post = %q", got)
	}
}

func TestBuildRejects(t *testing.T) {
	tests := map[string]func(*Message){
		"subject injection":   func(m *Message) { m.Subject = "Zdravo\r\nBcc: evil@example.com" },
		"name injection":      func(m *Message) { m.To.Name = "Miloš\nBcc: evil@example.com" },
		"address injection":   func(m *Message) { m.To.Address = "a@example.com\r\nBcc: evil@example.com" },
		"url injection":       func(m *Message) { m.UnsubscribeURL = "https://x.example/\r\nBcc: e@example.com" },
		"attachment name":     func(m *Message) { m.Attachments = []Attachment{{Name: "a\r\nb.pdf"}} },
		"bad to":              func(m *Message) { m.To.Address = "not an address" },
		"named to address":    func(m *Message) { m.To.Address = "Miloš <a@example.com>" },
		"bad from":            func(m *Message) { m.From.Address = "" },
		"no text":             func(m *Message) { m.Text = " " },
		"no HTML":             func(m *Message) { m.HTML = "" },
		"bad unsubscribe URL": func(m *Message) { m.UnsubscribeURL = "javascript:alert(1)" },
		"bad content type":    func(m *Message) { m.Attachments = []Attachment{{Name: "a", ContentType: "a/b; ="}} },
	}

	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			msg := testMessage()
			change(&msg)

			if _, err := Build(msg); err == nil {
				t.Error("Build succeeded, want an error")
			}
		})
	}
}
