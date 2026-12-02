package fetch

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func newCert(t *testing.T, tmpl *x509.Certificate, parent *testCA) *testCA {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	tmpl.SerialNumber = big.NewInt(time.Now().UnixNano())
	tmpl.NotBefore, tmpl.NotAfter = time.Now().Add(-time.Hour), time.Now().Add(time.Hour)

	signer, parentCert := key, tmpl
	if parent != nil {
		signer, parentCert = parent.key, parent.cert
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, parentCert, &key.PublicKey, signer)
	if err != nil {
		t.Fatal(err)
	}

	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	return &testCA{cert: c, key: key}
}

// A server that sends only its own certificate, not its intermediate,
// like openapi.apr.gov.rs: refused unless the intermediate is known, and
// a known intermediate never replaces a trusted root.
func TestIncompleteChain(t *testing.T) {
	ca := &x509.Certificate{IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	root := newCert(t, &x509.Certificate{Subject: pkix.Name{CommonName: "Test Root"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: ca.KeyUsage}, nil)
	inter := newCert(t, &x509.Certificate{Subject: pkix.Name{CommonName: "Test Intermediate"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: ca.KeyUsage}, root)
	leaf := newCert(t, &x509.Certificate{Subject: pkix.Name{CommonName: "leaf"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}, inter)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leaf.cert.Raw}, PrivateKey: leaf.key}}}
	srv.StartTLS()
	defer srv.Close()

	roots := x509.NewCertPool()
	roots.AddCert(root.cert)

	download := func(intermediates []*x509.Certificate, rootPool *x509.CertPool) error {
		cfg := DefaultConfig()
		cfg.AllowPrivate, cfg.RootCAs, cfg.ExtraIntermediates = true, rootPool, intermediates

		f := New(nil, cfg)
		defer f.Close()

		rc, _, _, err := f.Download(t.Context(), srv.URL+"/c.csv", Validators{})
		if err == nil {
			rc.Close()
		}

		return err
	}

	if err := download(nil, roots); err == nil {
		t.Fatal("accepted an incomplete chain without the intermediate")
	}

	if err := download([]*x509.Certificate{inter.cert}, roots); err != nil {
		t.Fatalf("refused the chain completed by the intermediate: %v", err)
	}

	// Untrusted root: the intermediate alone isn't enough.
	if err := download([]*x509.Certificate{inter.cert}, x509.NewCertPool()); err == nil {
		t.Fatal("accepted a chain to an untrusted root")
	}

	// The embedded intermediate is the one APR omits.
	if len(knownIntermediates) == 0 || knownIntermediates[0].Subject.CommonName != "SSL2BUY EMEA RSA Domain Validation Secure Server CA" {
		t.Fatalf("embedded intermediates %v", knownIntermediates)
	}
}
