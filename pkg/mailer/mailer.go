package mailer

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// maxHeaderLine is how long a folded header line may grow before Build
// starts a new one (RFC 5322 recommends 78 characters).
const maxHeaderLine = 76

// base64Line is the length of a base64 attachment line (RFC 2045).
const base64Line = 76

// Build renders msg as an RFC 5322 message with CRLF line endings:
// multipart/alternative (text/plain, then text/html), inside
// multipart/mixed when there are attachments. See types.go.
func Build(msg Message) ([]byte, error) {
	if err := validate(msg); err != nil {
		return nil, err
	}

	messageID, err := newMessageID(msg.From.Address, msg.ID)
	if err != nil {
		return nil, err
	}

	date := msg.Date
	if date.IsZero() {
		date = time.Now()
	}

	var body bytes.Buffer

	contentType, err := writeBody(&body, msg)
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer

	header(&out, "From", formatAddress(msg.From))
	header(&out, "To", formatAddress(msg.To))
	header(&out, "Subject", encodeSubject(msg.Subject))
	header(&out, "Date", date.Format(time.RFC1123Z))
	header(&out, "Message-ID", messageID)
	header(&out, "MIME-Version", "1.0")
	header(&out, "Auto-Submitted", "auto-generated")

	if msg.IdempotencyKey != "" {
		header(&out, "Resend-Idempotency-Key", msg.IdempotencyKey)
	}

	if msg.UnsubscribeURL != "" {
		header(&out, "List-Unsubscribe", "<"+msg.UnsubscribeURL+">")
		header(&out, "List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
	}

	header(&out, "Content-Type", contentType)
	out.WriteString("\r\n")
	out.Write(body.Bytes())

	return out.Bytes(), nil
}

// validate rejects a message Build can't render safely: bad addresses,
// a missing body, or CR/LF in a header value (header injection).
func validate(msg Message) error {
	fields := map[string]string{
		"from name":       msg.From.Name,
		"to name":         msg.To.Name,
		"subject":         msg.Subject,
		"unsubscribe URL": msg.UnsubscribeURL,
	}
	for _, a := range msg.Attachments {
		fields["attachment name"] += a.Name
		fields["attachment content type"] += a.ContentType
	}

	for field, v := range fields {
		if strings.ContainsAny(v, "\r\n") {
			return fmt.Errorf("mailer: %s contains a line break", field)
		}
	}

	if err := validateAddress("from", msg.From.Address); err != nil {
		return err
	}

	if err := validateAddress("to", msg.To.Address); err != nil {
		return err
	}

	if strings.TrimSpace(msg.Text) == "" || strings.TrimSpace(msg.HTML) == "" {
		return errors.New("mailer: both the text and the HTML body are required")
	}

	if msg.UnsubscribeURL != "" {
		u, err := url.Parse(msg.UnsubscribeURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
			strings.ContainsAny(msg.UnsubscribeURL, " <>") || len(msg.UnsubscribeURL) > 900 {
			return fmt.Errorf("mailer: invalid unsubscribe URL %q", msg.UnsubscribeURL)
		}
	}

	if msg.ID != "" && (!printable(msg.ID) || strings.ContainsAny(msg.ID, "<>@()[]\\\",;:")) {
		return fmt.Errorf("mailer: invalid message ID %q", msg.ID)
	}

	if msg.IdempotencyKey != "" && (!printable(msg.IdempotencyKey) || len(msg.IdempotencyKey) > maxIdempotencyKey) {
		return fmt.Errorf("mailer: idempotency key must be 1-%d printable ASCII characters: %q", maxIdempotencyKey, msg.IdempotencyKey)
	}

	for _, in := range msg.Inline {
		if in.ContentID == "" || strings.ContainsAny(in.ContentID, "<>\r\n \t") {
			return fmt.Errorf("mailer: invalid inline content ID %q", in.ContentID)
		}

		if _, _, err := mime.ParseMediaType(in.ContentType); err != nil || strings.ContainsAny(in.ContentType, "\r\n") {
			return fmt.Errorf("mailer: inline %q: content type %q", in.ContentID, in.ContentType)
		}
	}

	for _, a := range msg.Attachments {
		if a.Name == "" {
			return errors.New("mailer: attachment without a name")
		}

		if a.ContentType != "" {
			if _, _, err := mime.ParseMediaType(a.ContentType); err != nil {
				return fmt.Errorf("mailer: attachment %q: content type: %w", a.Name, err)
			}
		}
	}

	return nil
}

// validateAddress checks that addr is a bare address (local@domain).
func validateAddress(field, addr string) error {
	a, err := mail.ParseAddress(addr)
	if err != nil || a.Name != "" || a.Address != addr || !strings.Contains(addr, "@") {
		return fmt.Errorf("mailer: invalid %s address %q", field, addr)
	}

	return nil
}

// formatAddress formats a mailbox for a header, encoding a non-ASCII
// display name (RFC 2047) and quoting an ASCII one as needed.
func formatAddress(a Address) string {
	return (&mail.Address{Name: a.Name, Address: a.Address}).String()
}

// encodeSubject encodes a non-ASCII subject as RFC 2047 encoded-words
// (UTF-8, Q encoding); folding happens in header.
func encodeSubject(s string) string {
	return mime.QEncoding.Encode("utf-8", s)
}

// header writes "Name: value" folded at spaces into lines of at most
// maxHeaderLine characters where possible, each ending in CRLF.
func header(b *bytes.Buffer, name, value string) {
	line := name + ":"

	for i, word := range strings.Split(value, " ") {
		if i > 0 && len(line)+1+len(word) > maxHeaderLine && strings.TrimSpace(line) != "" {
			b.WriteString(line + "\r\n")
			line = ""
		}

		line += " " + word
	}

	b.WriteString(line + "\r\n")
}

// newMessageID returns a unique Message-ID in the sender's domain.
// newMessageID returns <id@domain of from>, with a random id when id is
// empty.
func newMessageID(from, id string) (string, error) {
	if id == "" {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return "", fmt.Errorf("mailer: message ID: %w", err)
		}

		id = hex.EncodeToString(b)
	}

	domain := from[strings.LastIndexByte(from, '@')+1:]

	return "<" + id + "@" + domain + ">", nil
}

// maxIdempotencyKey is the longest key Resend accepts.
const maxIdempotencyKey = 256

// printable reports whether s is non-empty visible ASCII (no spaces or
// control characters), safe as a header value or a Message-ID part.
func printable(s string) bool {
	if s == "" {
		return false
	}

	for i := range len(s) {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}

	return true
}

// writeBody writes the MIME body to b and returns its Content-Type.
func writeBody(b *bytes.Buffer, msg Message) (string, error) {
	if len(msg.Attachments) == 0 {
		return writeAlternative(b, msg)
	}

	mixed := multipart.NewWriter(b)

	altHeader := textproto.MIMEHeader{}
	alt := multipart.NewWriter(nil) // only for its boundary
	altHeader.Set("Content-Type", mime.FormatMediaType("multipart/alternative",
		map[string]string{"boundary": alt.Boundary()}))

	w, err := mixed.CreatePart(altHeader)
	if err != nil {
		return "", fmt.Errorf("mailer: %w", err)
	}

	if err := writeAlternativeParts(w, alt.Boundary(), msg); err != nil {
		return "", err
	}

	for _, a := range msg.Attachments {
		if err := writeAttachment(mixed, a); err != nil {
			return "", err
		}
	}

	if err := mixed.Close(); err != nil {
		return "", fmt.Errorf("mailer: %w", err)
	}

	return mime.FormatMediaType("multipart/mixed", map[string]string{"boundary": mixed.Boundary()}), nil
}

// writeAlternative writes the multipart/alternative body and returns its
// Content-Type.
func writeAlternative(b *bytes.Buffer, msg Message) (string, error) {
	boundary := multipart.NewWriter(nil).Boundary()
	if err := writeAlternativeParts(b, boundary, msg); err != nil {
		return "", err
	}

	return mime.FormatMediaType("multipart/alternative", map[string]string{"boundary": boundary}), nil
}

// writeAlternativeParts writes the text and HTML parts, in that order,
// separated by boundary.
func writeAlternativeParts(w interface{ Write([]byte) (int, error) }, boundary string, msg Message) error {
	mw := multipart.NewWriter(w)
	if err := mw.SetBoundary(boundary); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}

	if err := writeQP(mw, "text/plain", msg.Text); err != nil {
		return err
	}

	if len(msg.Inline) == 0 {
		if err := writeQP(mw, "text/html", msg.HTML); err != nil {
			return err
		}
	} else if err := writeRelated(mw, msg); err != nil {
		return err
	}

	if err := mw.Close(); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}

	return nil
}

// writeRelated adds a multipart/related part: the HTML, then the inline
// images it shows (RFC 2387).
func writeRelated(mw *multipart.Writer, msg Message) error {
	boundary := multipart.NewWriter(nil).Boundary()
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", mime.FormatMediaType("multipart/related",
		map[string]string{"boundary": boundary, "type": "text/html"}))

	w, err := mw.CreatePart(h)
	if err != nil {
		return fmt.Errorf("mailer: %w", err)
	}

	related := multipart.NewWriter(w)
	if err := related.SetBoundary(boundary); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}

	if err := writeQP(related, "text/html", msg.HTML); err != nil {
		return err
	}

	for _, in := range msg.Inline {
		ih := textproto.MIMEHeader{}
		ih.Set("Content-Type", in.ContentType)
		ih.Set("Content-ID", "<"+in.ContentID+">")
		ih.Set("Content-Disposition", "inline")
		ih.Set("Content-Transfer-Encoding", "base64")

		pw, err := related.CreatePart(ih)
		if err != nil {
			return fmt.Errorf("mailer: %w", err)
		}

		if err := writeBase64(pw, in.Data); err != nil {
			return err
		}
	}

	if err := related.Close(); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}

	return nil
}

// writeQP adds a UTF-8 quoted-printable part of the given media type.
func writeQP(mw *multipart.Writer, mediaType, content string) error {
	if !utf8.ValidString(content) {
		return fmt.Errorf("mailer: %s body is not valid UTF-8", mediaType)
	}

	h := textproto.MIMEHeader{}
	h.Set("Content-Type", mediaType+"; charset=UTF-8")
	h.Set("Content-Transfer-Encoding", "quoted-printable")

	w, err := mw.CreatePart(h)
	if err != nil {
		return fmt.Errorf("mailer: %w", err)
	}

	// The writer turns each \n into CRLF; normalize CRLF first so it
	// doesn't become an encoded =0D.
	qp := quotedprintable.NewWriter(w)
	if _, err := qp.Write([]byte(strings.ReplaceAll(content, "\r\n", "\n"))); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}

	if err := qp.Close(); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}

	return nil
}

// writeAttachment adds a as a base64 attachment part.
func writeAttachment(mw *multipart.Writer, a Attachment) error {
	contentType := a.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// Content-Disposition carries the name RFC 2231-encoded; the older
	// Content-Type name parameter gets RFC 2047 for clients that only
	// read that.
	mediaType, params, _ := mime.ParseMediaType(contentType)
	params["name"] = mime.BEncoding.Encode("utf-8", a.Name)

	h := textproto.MIMEHeader{}
	h.Set("Content-Type", mime.FormatMediaType(mediaType, params))
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Name}))
	h.Set("Content-Transfer-Encoding", "base64")

	w, err := mw.CreatePart(h)
	if err != nil {
		return fmt.Errorf("mailer: %w", err)
	}

	return writeBase64(w, a.Data)
}

// writeBase64 writes data base64-encoded in lines of base64Line.
func writeBase64(w io.Writer, data []byte) error {
	enc := base64.StdEncoding.EncodeToString(data)
	for len(enc) > 0 {
		n := min(base64Line, len(enc))
		if _, err := fmt.Fprintf(w, "%s\r\n", enc[:n]); err != nil {
			return fmt.Errorf("mailer: %w", err)
		}

		enc = enc[n:]
	}

	return nil
}
