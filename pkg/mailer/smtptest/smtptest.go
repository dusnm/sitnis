// Package smtptest is an in-process fake SMTP server for tests: EHLO,
// optional STARTTLS or implicit TLS with a self-signed certificate,
// AUTH PLAIN, MAIL/RCPT/DATA, scripted failure replies, and a record of
// what it received.
package smtptest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Options configure a Server.
type Options struct {
	// STARTTLS offers the STARTTLS extension.
	STARTTLS bool
	// ImplicitTLS speaks TLS from the first byte (like port 465).
	ImplicitTLS bool
	// Auth offers AUTH PLAIN and records the credentials it gets.
	Auth bool
	// Replies replace the success reply to a step with a scripted one,
	// e.g. Replies["RCPT"] = "550 5.1.1 No such user". Steps: "AUTH",
	// "MAIL", "RCPT", "DATA" (the DATA command) and "MESSAGE" (after the
	// message's final dot).
	Replies map[string]string
}

// Message is a message the server accepted.
type Message struct {
	From string
	To   []string
	// Data is the message as sent, with CRLF line endings and dot
	// stuffing removed.
	Data []byte
}

// Credentials are what a client sent with AUTH PLAIN.
type Credentials struct {
	Identity, Username, Password string
}

// Server is a running fake SMTP server on 127.0.0.1.
type Server struct {
	// Host and Port are where it listens.
	Host string
	Port int
	// CertPool trusts the server's certificate (issued to 127.0.0.1 and
	// localhost).
	CertPool *x509.CertPool

	opts Options
	tls  *tls.Config
	ln   net.Listener
	wg   sync.WaitGroup

	mu       sync.Mutex
	conns    map[net.Conn]struct{}
	messages []Message
	auths    []Credentials
}

// NewServer starts a server; it shuts down when the test ends.
func NewServer(t testing.TB, opts Options) *Server {
	t.Helper()

	cert, pool := selfSigned(t)
	s := &Server{
		CertPool: pool,
		opts:     opts,
		tls:      &tls.Config{Certificates: []tls.Certificate{cert}},
		conns:    map[net.Conn]struct{}{},
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("smtptest: listen: %v", err)
	}

	if opts.ImplicitTLS {
		ln = tls.NewListener(ln, s.tls)
	}

	s.ln = ln
	addr := ln.Addr().(*net.TCPAddr)
	s.Host, s.Port = addr.IP.String(), addr.Port

	s.wg.Add(1)
	go s.serve()
	t.Cleanup(s.close)

	return s
}

// Addr is host:port.
func (s *Server) Addr() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// Messages returns the messages accepted so far.
func (s *Server) Messages() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Message(nil), s.messages...)
}

// Auths returns the credentials received so far.
func (s *Server) Auths() []Credentials {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Credentials(nil), s.auths...)
}

// close stops listening, drops open connections and waits for them.
func (s *Server) close() {
	s.ln.Close()

	s.mu.Lock()
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()

	s.wg.Wait()
}

// serve accepts connections until the listener closes.
func (s *Server) serve() {
	defer s.wg.Done()

	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}

		s.mu.Lock()
		s.conns[conn] = struct{}{}
		s.mu.Unlock()

		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.session(conn)
		}()
	}
}

// session is one client's conversation.
type session struct {
	s    *Server
	conn net.Conn
	tp   *textproto.Conn
	tls  bool
	from string
	to   []string
	quit bool
}

// session talks to one client until QUIT or a broken connection.
func (s *Server) session(conn net.Conn) {
	ss := &session{s: s, conn: conn, tp: textproto.NewConn(conn), tls: s.opts.ImplicitTLS}
	defer func() {
		ss.conn.Close()
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
	}()

	ss.reply("220 localhost ESMTP smtptest")

	for !ss.quit {
		line, err := ss.tp.ReadLine()
		if err != nil {
			return
		}

		verb, arg, _ := strings.Cut(line, " ")
		if !ss.handle(strings.ToUpper(verb), arg) {
			return
		}
	}
}

// reply sends one reply line.
func (ss *session) reply(line string) { _ = ss.tp.PrintfLine("%s", line) }

// scripted sends the scripted reply for step, or ok, and reports whether
// it was ok.
func (ss *session) scripted(step, ok string) bool {
	if r, found := ss.s.opts.Replies[step]; found {
		ss.reply(r)
		return false
	}

	ss.reply(ok)

	return true
}

// handle runs one command; false ends the session.
func (ss *session) handle(verb, arg string) bool {
	switch verb {
	case "EHLO":
		ss.ehlo()
	case "HELO", "NOOP":
		ss.reply("250 OK")
	case "STARTTLS":
		return ss.startTLS()
	case "AUTH":
		return ss.auth(arg)
	case "MAIL":
		if ss.scripted("MAIL", "250 OK") {
			ss.from = path(arg)
		}
	case "RCPT":
		if ss.scripted("RCPT", "250 OK") {
			ss.to = append(ss.to, path(arg))
		}
	case "DATA":
		return ss.data()
	case "RSET":
		ss.from, ss.to = "", nil
		ss.reply("250 OK")
	case "QUIT":
		ss.reply("221 Bye")
		ss.quit = true
	default:
		ss.reply("502 Command not implemented")
	}

	return true
}

// ehlo lists the extensions on offer.
func (ss *session) ehlo() {
	lines := []string{"localhost", "8BITMIME"}
	if ss.s.opts.STARTTLS && !ss.tls {
		lines = append(lines, "STARTTLS")
	}

	if ss.s.opts.Auth {
		lines = append(lines, "AUTH PLAIN")
	}

	for i, l := range lines {
		sep := "-"
		if i == len(lines)-1 {
			sep = " "
		}

		ss.reply("250" + sep + l)
	}
}

// startTLS upgrades the connection.
func (ss *session) startTLS() bool {
	if !ss.s.opts.STARTTLS || ss.tls {
		ss.reply("502 STARTTLS not available")
		return true
	}

	ss.reply("220 Ready to start TLS")

	tc := tls.Server(ss.conn, ss.s.tls)
	if err := tc.Handshake(); err != nil {
		return false
	}

	ss.conn, ss.tp, ss.tls = tc, textproto.NewConn(tc), true
	ss.from, ss.to = "", nil

	return true
}

// auth handles AUTH PLAIN, with or without the initial response.
func (ss *session) auth(arg string) bool {
	mech, resp, _ := strings.Cut(arg, " ")
	if !ss.s.opts.Auth || !strings.EqualFold(mech, "PLAIN") {
		ss.reply("504 Unrecognized authentication type")
		return true
	}

	if resp == "" {
		ss.reply("334 ")

		line, err := ss.tp.ReadLine()
		if err != nil {
			return false
		}

		resp = line
	}

	raw, err := base64.StdEncoding.DecodeString(resp)
	parts := strings.Split(string(raw), "\x00")

	if err != nil || len(parts) != 3 {
		ss.reply("501 Malformed AUTH PLAIN")
		return true
	}

	ss.s.mu.Lock()
	ss.s.auths = append(ss.s.auths, Credentials{Identity: parts[0], Username: parts[1], Password: parts[2]})
	ss.s.mu.Unlock()

	ss.scripted("AUTH", "235 Authentication successful")

	return true
}

// data reads a message up to the lone dot, undoing dot stuffing.
func (ss *session) data() bool {
	if ss.from == "" || len(ss.to) == 0 {
		ss.reply("503 Need MAIL and RCPT first")
		return true
	}

	if !ss.scripted("DATA", "354 End data with <CR><LF>.<CR><LF>") {
		return true
	}

	var data []byte

	for {
		line, err := ss.tp.R.ReadString('\n')
		if err != nil {
			return false
		}

		if line == ".\r\n" {
			break
		}

		data = append(data, strings.TrimPrefix(line, ".")...)
	}

	if ss.scripted("MESSAGE", "250 OK: queued") {
		ss.s.mu.Lock()
		ss.s.messages = append(ss.s.messages, Message{From: ss.from, To: ss.to, Data: data})
		ss.s.mu.Unlock()
	}

	ss.from, ss.to = "", nil

	return true
}

// path extracts the address from "FROM:<a@b> PARAMS" or "TO:<a@b>".
func path(arg string) string {
	_, rest, _ := strings.Cut(arg, "<")
	addr, _, _ := strings.Cut(rest, ">")

	return addr
}

// selfSigned makes a certificate for 127.0.0.1 and localhost, and a pool
// that trusts it.
func selfSigned(t testing.TB) (tls.Certificate, *x509.CertPool) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("smtptest: key: %v", err)
	}

	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "smtptest"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("smtptest: certificate: %v", err)
	}

	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("smtptest: certificate: %v", err)
	}

	pool := x509.NewCertPool()
	pool.AddCert(leaf)

	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}
