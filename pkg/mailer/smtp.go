package mailer

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"time"

	"sitnis/pkg/config"
)

// defaultTimeout bounds a Send whose context has no deadline.
const defaultTimeout = 30 * time.Second

// SMTPSender sends through the configured mail server (net/smtp):
// implicit TLS, required STARTTLS or, for local servers, plain; AUTH
// PLAIN when a username is set. 5xx replies wrap ErrPermanent.
//
// net/smtp refuses AUTH PLAIN over an unencrypted connection unless the
// host is localhost, 127.0.0.1 or ::1, so security "none" with a username
// only works against a server on this machine (Mailpit in development).
type SMTPSender struct {
	cfg  config.SMTP
	helo string
	// rootCAs, when set, replaces the system roots for verifying the
	// server's certificate (tests trust the fake server's own).
	rootCAs *x509.CertPool
}

// NewSMTPSender creates a sender. helo is the name it greets the server
// with (the APP_PUBLIC_URL host).
func NewSMTPSender(cfg config.SMTP, helo string) *SMTPSender {
	return &SMTPSender{cfg: cfg, helo: helo}
}

// Send implements Sender. It gives up when ctx is done, or after 30
// seconds when ctx has no deadline.
func (s *SMTPSender) Send(ctx context.Context, from, to string, raw []byte) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultTimeout)
		defer cancel()
	}

	c, stop, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer stop()
	defer c.Close()

	if err := s.deliver(c, from, to, raw); err != nil {
		return err
	}

	// The message is accepted; a failed QUIT mustn't make it be resent.
	_ = c.Quit()

	return nil
}

// connect dials the server, secures the connection as configured, greets
// it and authenticates. The connection's deadline follows ctx; call stop
// when done with the client.
func (s *SMTPSender) connect(ctx context.Context) (c *smtp.Client, stop func() bool, err error) {
	var d net.Dialer

	conn, err := d.DialContext(ctx, "tcp", s.cfg.Addr())
	if err != nil {
		return nil, nil, fmt.Errorf("smtp: connect to %s: %w", s.cfg.Addr(), err)
	}

	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	// Cancelling ctx unblocks whatever the client is waiting for.
	stop = context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })

	c, err = s.open(ctx, conn)
	if err != nil {
		stop()
		conn.Close()

		return nil, nil, err
	}

	return c, stop, nil
}

// open runs the session up to and including authentication on conn.
func (s *SMTPSender) open(ctx context.Context, conn net.Conn) (*smtp.Client, error) {
	if s.cfg.Security == config.SMTPTLS {
		tc := tls.Client(conn, s.tlsConfig())
		if err := tc.HandshakeContext(ctx); err != nil {
			return nil, fmt.Errorf("smtp: TLS handshake: %w", err)
		}

		conn = tc
	}

	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return nil, classify("greeting", err)
	}

	if err := c.Hello(s.helo); err != nil {
		return nil, classify("EHLO", err)
	}

	if s.cfg.Security == config.SMTPStartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return nil, fmt.Errorf("smtp: %s doesn't offer STARTTLS", s.cfg.Addr())
		}

		if err := c.StartTLS(s.tlsConfig()); err != nil {
			return nil, classify("STARTTLS", err)
		}
	}

	if s.cfg.Username != "" {
		auth := smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
		if err := c.Auth(auth); err != nil {
			return nil, classify("AUTH", err)
		}
	}

	return c, nil
}

// deliver sends one message over an open session.
func (s *SMTPSender) deliver(c *smtp.Client, from, to string, raw []byte) error {
	if err := c.Mail(from); err != nil {
		return classify("MAIL FROM", err)
	}

	if err := c.Rcpt(to); err != nil {
		return classify("RCPT TO", err)
	}

	w, err := c.Data()
	if err != nil {
		return classify("DATA", err)
	}

	if _, err := w.Write(raw); err != nil {
		return classify("DATA", err)
	}

	if err := w.Close(); err != nil {
		return classify("DATA", err)
	}

	return nil
}

// tlsConfig verifies the server's certificate for the configured host.
func (s *SMTPSender) tlsConfig() *tls.Config {
	return &tls.Config{
		ServerName: s.cfg.Host,
		RootCAs:    s.rootCAs,
		MinVersion: tls.VersionTLS12,
	}
}

// classify wraps err from the step op, adding ErrPermanent when the
// server answered with a 5xx reply.
func classify(op string, err error) error {
	var te *textproto.Error
	if errors.As(err, &te) && te.Code >= 500 {
		return fmt.Errorf("smtp: %s: %w: %w", op, ErrPermanent, err)
	}

	return fmt.Errorf("smtp: %s: %w", op, err)
}
