package mailer

import (
	"bytes"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"sitnis/pkg/config"
	"sitnis/pkg/mailer/smtptest"
)

// senderFor returns a sender for srv that trusts its certificate.
func senderFor(srv *smtptest.Server, security config.SMTPSecurity, user string) *SMTPSender {
	s := NewSMTPSender(config.SMTP{
		Host:     srv.Host,
		Port:     srv.Port,
		Security: security,
		Username: user,
		Password: "tajna",
	}, "sitnis.example.com")
	s.rootCAs = srv.CertPool

	return s
}

// builtMessage is a Build()-ed message with dot-stuffing bait.
func builtMessage(t *testing.T) []byte {
	t.Helper()

	msg := testMessage()
	msg.Text = ".\n.. Tačka na početku reda\n"

	raw, err := Build(msg)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	return raw
}

// send sends builtMessage through s and returns the message.
func send(t *testing.T, s *SMTPSender) ([]byte, error) {
	t.Helper()

	raw := builtMessage(t)

	return raw, s.Send(context.Background(), "sitnis@example.com", "milos@example.org", raw)
}

// checkReceived checks srv got exactly raw from and to the test addresses.
func checkReceived(t *testing.T, srv *smtptest.Server, raw []byte) {
	t.Helper()

	msgs := srv.Messages()
	if len(msgs) != 1 {
		t.Fatalf("server got %d messages, want 1", len(msgs))
	}

	m := msgs[0]
	if m.From != "sitnis@example.com" || len(m.To) != 1 || m.To[0] != "milos@example.org" {
		t.Errorf("envelope = %q → %q", m.From, m.To)
	}

	if !bytes.Equal(m.Data, raw) {
		t.Errorf("data differs:\n%s\nwant:\n%s", m.Data, raw)
	}
}

func TestSendStartTLSAuth(t *testing.T) {
	srv := smtptest.NewServer(t, smtptest.Options{STARTTLS: true, Auth: true})

	raw, err := send(t, senderFor(srv, config.SMTPStartTLS, "sitnis"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	checkReceived(t, srv, raw)

	auths := srv.Auths()
	if len(auths) != 1 || auths[0].Username != "sitnis" || auths[0].Password != "tajna" {
		t.Errorf("auths = %+v", auths)
	}
}

func TestSendImplicitTLS(t *testing.T) {
	srv := smtptest.NewServer(t, smtptest.Options{ImplicitTLS: true, Auth: true})

	raw, err := send(t, senderFor(srv, config.SMTPTLS, "sitnis"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	checkReceived(t, srv, raw)

	if len(srv.Auths()) != 1 {
		t.Errorf("auths = %+v", srv.Auths())
	}
}

func TestSendNone(t *testing.T) {
	// 127.0.0.1 counts as local, so net/smtp allows AUTH PLAIN in the clear.
	srv := smtptest.NewServer(t, smtptest.Options{Auth: true})

	raw, err := send(t, senderFor(srv, config.SMTPNone, "sitnis"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	checkReceived(t, srv, raw)
}

func TestSendUntrustedCertificate(t *testing.T) {
	srv := smtptest.NewServer(t, smtptest.Options{STARTTLS: true})
	s := senderFor(srv, config.SMTPStartTLS, "")
	s.rootCAs = nil

	if _, err := send(t, s); err == nil {
		t.Fatal("Send trusted a self-signed certificate")
	}

	if len(srv.Messages()) != 0 {
		t.Error("message sent anyway")
	}
}

func TestSendStartTLSRequired(t *testing.T) {
	srv := smtptest.NewServer(t, smtptest.Options{Auth: true})

	_, err := send(t, senderFor(srv, config.SMTPStartTLS, "sitnis"))
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("Send = %v, want a missing STARTTLS error", err)
	}

	if len(srv.Messages()) != 0 || len(srv.Auths()) != 0 {
		t.Error("sent credentials or the message in the clear")
	}
}

func TestSendReplies(t *testing.T) {
	tests := []struct {
		step, reply string
		permanent   bool
	}{
		{"RCPT", "451 4.3.0 Try again later", false},
		{"RCPT", "550 5.1.1 No such user", true},
		{"MAIL", "421 4.7.0 Too many connections", false},
		{"DATA", "554 5.7.1 Rejected", true},
		{"MESSAGE", "452 4.3.1 Out of storage", false},
		{"MESSAGE", "552 5.3.4 Too big", true},
		{"AUTH", "535 5.7.8 Bad credentials", true},
	}

	for _, tt := range tests {
		t.Run(tt.step+" "+tt.reply[:3], func(t *testing.T) {
			srv := smtptest.NewServer(t, smtptest.Options{
				STARTTLS: true, Auth: true,
				Replies: map[string]string{tt.step: tt.reply},
			})

			_, err := send(t, senderFor(srv, config.SMTPStartTLS, "sitnis"))
			if err == nil {
				t.Fatal("Send succeeded")
			}

			if got := errors.Is(err, ErrPermanent); got != tt.permanent {
				t.Errorf("errors.Is(%v, ErrPermanent) = %v, want %v", err, got, tt.permanent)
			}

			if !strings.Contains(err.Error(), tt.reply[4:]) {
				t.Errorf("error %q doesn't carry the server's text", err)
			}
		})
	}
}

// silentServer accepts connections and never says a word; it returns a
// sender for it.
func silentServer(t *testing.T) *SMTPSender {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	conns := make(chan net.Conn, 10)
	t.Cleanup(func() {
		ln.Close()
		close(conns)

		for c := range conns {
			c.Close()
		}
	})

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			conns <- c
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port

	return NewSMTPSender(config.SMTP{Host: "127.0.0.1", Port: port, Security: config.SMTPNone}, "localhost")
}

func TestSendTimeout(t *testing.T) {
	s := silentServer(t)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := s.Send(ctx, "sitnis@example.com", "milos@example.org", builtMessage(t))

	if err == nil {
		t.Fatal("Send succeeded")
	}

	if errors.Is(err, ErrPermanent) {
		t.Errorf("timeout is permanent: %v", err)
	}

	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Send took %v despite a 200 ms deadline", d)
	}
}

func TestSendCancel(t *testing.T) {
	s := silentServer(t)

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)

	start := time.Now()
	if err := s.Send(ctx, "sitnis@example.com", "milos@example.org", builtMessage(t)); err == nil {
		t.Fatal("Send succeeded")
	}

	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Send took %v after cancel", d)
	}
}
