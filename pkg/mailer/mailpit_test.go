package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"sitnis/pkg/config"
)

// mailpitURL returns Mailpit's web address, skipping the test without it.
// Run with Mailpit from docker/docker-compose.yml (SMTP on port 1025):
//
//	SITNIS_TEST_MAILPIT_URL=http://localhost:8025 go test ./pkg/mailer
func mailpitURL(t *testing.T) *url.URL {
	t.Helper()

	v := os.Getenv("SITNIS_TEST_MAILPIT_URL")
	if v == "" {
		t.Skip("SITNIS_TEST_MAILPIT_URL not set")
	}

	u, err := url.Parse(strings.TrimSuffix(v, "/"))
	if err != nil || u.Host == "" {
		t.Fatalf("SITNIS_TEST_MAILPIT_URL: invalid URL %q", v)
	}

	return u
}

// mailpitGet fetches path from Mailpit's API into v (JSON) or returns the
// raw body when v is nil.
func mailpitGet(t *testing.T, base *url.URL, path string, v any) []byte {
	t.Helper()

	resp, err := http.Get(base.String() + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %s %v\n%s", path, resp.Status, err, body)
	}

	if v != nil {
		if err := json.Unmarshal(body, v); err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
	}

	return body
}

// mailpitMessage is the part of Mailpit's message summary the test reads.
type mailpitMessage struct {
	ID          string
	Subject     string
	Text        string
	HTML        string
	Attachments []struct {
		PartID      string
		FileName    string
		ContentType string
	}
}

// mailpitFind waits for the message whose subject contains token.
func mailpitFind(t *testing.T, base *url.URL, token string) string {
	t.Helper()

	path := "/api/v1/search?query=" + url.QueryEscape("subject:"+token)

	for range 50 {
		var res struct {
			Messages []struct{ ID string }
		}
		mailpitGet(t, base, path, &res)

		if len(res.Messages) == 1 {
			return res.Messages[0].ID
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("Mailpit has no message with %q in the subject", token)

	return ""
}

func TestMailpit(t *testing.T) {
	base := mailpitURL(t)

	id := make([]byte, 6)
	_, _ = rand.Read(id)
	token := "sitnistest" + hex.EncodeToString(id)

	pdf := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte{0, 0xff, 0x80}, 300)...)
	msg := testMessage()
	msg.Subject = "Izveštaj " + diacritics + " " + token
	msg.Text = "Zdravo, Miloše!\n" + diacritics + "\n"
	msg.HTML = "<!DOCTYPE html><html><body><p>Zdravo, Miloše!</p><p>" + diacritics + "</p></body></html>"
	msg.UnsubscribeURL = "https://sitnis.example.com/email/unsubscribe/" + token
	msg.Attachments = []Attachment{{Name: "sitnis-2026-11.pdf", ContentType: "application/pdf", Data: pdf}}

	raw, err := Build(msg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	s := NewSMTPSender(config.SMTP{
		Host:     base.Hostname(),
		Port:     1025,
		Security: config.SMTPNone,
		Username: "sitnis",
		Password: "sitnis",
	}, "localhost")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.Send(ctx, msg.From.Address, msg.To.Address, raw); err != nil {
		t.Fatalf("Send: %v", err)
	}

	mid := mailpitFind(t, base, token)

	var got mailpitMessage
	mailpitGet(t, base, "/api/v1/message/"+mid, &got)

	if got.Subject != msg.Subject {
		t.Errorf("Subject = %q, want %q", got.Subject, msg.Subject)
	}

	if strings.ReplaceAll(got.Text, "\r\n", "\n") != msg.Text {
		t.Errorf("Text = %q, want %q", got.Text, msg.Text)
	}

	if !strings.Contains(got.HTML, "<p>"+diacritics+"</p>") {
		t.Errorf("HTML = %q", got.HTML)
	}

	if len(got.Attachments) != 1 || got.Attachments[0].FileName != "sitnis-2026-11.pdf" ||
		got.Attachments[0].ContentType != "application/pdf" {
		t.Fatalf("Attachments = %+v", got.Attachments)
	}

	data := mailpitGet(t, base, "/api/v1/message/"+mid+"/part/"+got.Attachments[0].PartID, nil)
	if !bytes.Equal(data, pdf) {
		t.Error("attachment data differs")
	}

	var headers map[string][]string
	mailpitGet(t, base, "/api/v1/message/"+mid+"/headers", &headers)

	if h := headers["List-Unsubscribe"]; len(h) != 1 || h[0] != "<"+msg.UnsubscribeURL+">" {
		t.Errorf("List-Unsubscribe = %q", h)
	}

	if h := headers["List-Unsubscribe-Post"]; len(h) != 1 || h[0] != "List-Unsubscribe=One-Click" {
		t.Errorf("List-Unsubscribe-Post = %q", h)
	}
}
