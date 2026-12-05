// Package config loads the application configuration from the environment.
package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/dusnm/sienna/middleware"
	"github.com/dusnm/sienna/server"
)

// Environment variables.
const (
	EnvDev             = "APP_DEV"
	EnvNetwork         = "APP_NETWORK"
	EnvAddr            = "APP_ADDR"
	EnvSocketPath      = "APP_SOCKET_PATH"
	EnvTrustedProxies  = "APP_TRUSTED_PROXIES"
	EnvTrustedOrigins  = "APP_TRUSTED_ORIGINS"
	EnvLogLevel        = "APP_LOG_LEVEL"
	EnvRequestIDHeader = "APP_REQUEST_ID_HEADER"
	EnvDatabaseURL     = "APP_DATABASE_URL"
	EnvSigningKey      = "APP_SIGNING_KEY"
	EnvTOTPKey         = "APP_TOTP_KEY"
	EnvPowerSyncAud    = "APP_POWERSYNC_AUDIENCE"
	EnvPriceRefresh    = "APP_PRICE_REFRESH"
	EnvMonthlyReports  = "APP_MONTHLY_REPORTS"
	EnvVAPIDPublicKey  = "APP_VAPID_PUBLIC_KEY"
	EnvVAPIDPrivateKey = "APP_VAPID_PRIVATE_KEY"
	EnvVAPIDSubject    = "APP_VAPID_SUBJECT"
	EnvUIDevURL        = "APP_UI_DEV_URL"
	EnvTLSCert         = "APP_TLS_CERT"
	EnvTLSKey          = "APP_TLS_KEY"
	EnvStorageDir      = "APP_STORAGE_DIR"
	EnvUIDir           = "APP_UI_DIR"
)

// KeySize is the length of APP_SIGNING_KEY (an Ed25519 seed) and
// APP_TOTP_KEY (an AES-256 key), before base64 encoding.
const KeySize = 32

// Config is the application configuration.
type Config struct {
	// Dev enables development conveniences: templates and assets are read
	// from disk and missing secrets are generated.
	Dev bool

	Network    server.Network
	Addr       string
	SocketPath string

	// TLSCert and TLSKey (APP_TLS_CERT, APP_TLS_KEY) are PEM files; set
	// both to serve HTTPS directly, e.g. in development so phones on the
	// local network get a secure context (`task dev:cert` makes them with
	// mkcert). In production NGINX terminates TLS and both stay empty.
	TLSCert string
	TLSKey  string

	TrustedProxies []netip.Prefix
	// TrustedOrigins may make cross-origin, state-changing requests from a
	// browser (e.g. a web client on another domain); CSRF protection
	// rejects all others. Each is scheme://host[:port].
	TrustedOrigins  []string
	LogLevel        slog.Level
	RequestIDHeader string

	// DatabaseURL is the Postgres connection string, e.g.
	// postgres://user:pass@localhost:5432/sitnis?sslmode=disable.
	DatabaseURL string

	// SigningKey is the Ed25519 seed session tokens are signed with.
	SigningKey []byte
	// TOTPKey encrypts TOTP secrets at rest.
	TOTPKey []byte
	// PowerSyncAudience is added to session tokens' audiences so PowerSync
	// accepts them.
	PowerSyncAudience string

	// PriceRefresh runs the daily refresh of the retail price lists in
	// serve (APP_PRICE_REFRESH, on by default).
	PriceRefresh bool

	// MonthlyReports makes everyone's monthly report on the 1st of each
	// month in serve (APP_MONTHLY_REPORTS, on by default).
	MonthlyReports bool

	// VAPID identifies this server to browsers' push services (Web Push,
	// RFC 8292): APP_VAPID_PUBLIC_KEY and APP_VAPID_PRIVATE_KEY are a
	// P-256 key pair, base64url (`sitnis vapid-keys` makes one), and
	// APP_VAPID_SUBJECT is how a push service can reach the operator, a
	// mailto: or https: URL. Without them, notifications only go to the
	// in-app inbox.
	VAPID VAPID

	// StorageDir (APP_STORAGE_DIR) holds stored files such as profile
	// photos: var/storage in development, /var/lib/sitnis/storage (the
	// Docker image's volume) otherwise.
	StorageDir string

	// UIDevURL is the Vite dev server the UI is proxied to on / in
	// development (APP_UI_DEV_URL), for hot reload. Ignored outside
	// development.
	UIDevURL *url.URL

	// UIDir (APP_UI_DIR) is the built web UI the app serves on /: the
	// Docker image's /usr/share/sitnis/ui in production; ui/build in
	// development when empty. Empty in production serves no UI (the API
	// alone, for a proxy that serves the UI itself).
	UIDir string

	// Warnings are logged at startup.
	Warnings []string
}

// New reads and validates the configuration.
func New() (*Config, error) {
	var errs []error
	cfg := &Config{
		Dev:               isTrue(os.Getenv(EnvDev)),
		Addr:              getenv(EnvAddr, "localhost:8080"),
		SocketPath:        getenv(EnvSocketPath, "/run/sitnis/sitnis.sock"),
		RequestIDHeader:   os.Getenv(EnvRequestIDHeader),
		DatabaseURL:       strings.TrimSpace(os.Getenv(EnvDatabaseURL)),
		TLSCert:           strings.TrimSpace(os.Getenv(EnvTLSCert)),
		TLSKey:            strings.TrimSpace(os.Getenv(EnvTLSKey)),
		PowerSyncAudience: getenv(EnvPowerSyncAud, "sitnis-powersync"),
	}

	network, err := server.ParseNetwork(getenv(EnvNetwork, "tcp"))
	if err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", EnvNetwork, err))
	}

	cfg.Network = network

	if cfg.Network == server.Unix && !filepath.IsAbs(cfg.SocketPath) {
		errs = append(errs, fmt.Errorf("%s must be an absolute path", EnvSocketPath))
	}

	if v := os.Getenv(EnvTrustedProxies); v != "" {
		cfg.TrustedProxies, err = middleware.ParsePrefixes(strings.Split(v, ",")...)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", EnvTrustedProxies, err))
		}
	}

	for o := range strings.SplitSeq(os.Getenv(EnvTrustedOrigins), ",") {
		if o = strings.TrimSpace(o); o == "" {
			continue
		}

		if err := checkOrigin(o); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", EnvTrustedOrigins, err))
			continue
		}

		cfg.TrustedOrigins = append(cfg.TrustedOrigins, o)
	}

	switch v := strings.ToLower(strings.TrimSpace(os.Getenv(EnvPriceRefresh))); v {
	case "", "1", "true", "yes", "on":
		cfg.PriceRefresh = true
	case "0", "false", "no", "off":
	default:
		errs = append(errs, fmt.Errorf("%s must be on or off, not %q", EnvPriceRefresh, v))
	}

	switch v := strings.ToLower(strings.TrimSpace(os.Getenv(EnvMonthlyReports))); v {
	case "", "1", "true", "yes", "on":
		cfg.MonthlyReports = true
	case "0", "false", "no", "off":
	default:
		errs = append(errs, fmt.Errorf("%s must be on or off, not %q", EnvMonthlyReports, v))
	}

	cfg.VAPID, err = readVAPID()
	if err != nil {
		errs = append(errs, err)
	}

	if (cfg.TLSCert == "") != (cfg.TLSKey == "") {
		errs = append(errs, fmt.Errorf("%s and %s must be set together", EnvTLSCert, EnvTLSKey))
	}

	if v := strings.TrimSpace(os.Getenv(EnvUIDevURL)); v != "" {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, fmt.Errorf("%s must be an http(s) URL such as http://localhost:5173", EnvUIDevURL))
		} else {
			cfg.UIDevURL = u
		}
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(getenv(EnvLogLevel, "info"))); err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", EnvLogLevel, err))
	}

	cfg.SigningKey, err = cfg.secret(EnvSigningKey, "session tokens stop working after a restart")
	if err != nil {
		errs = append(errs, err)
	}

	cfg.TOTPKey, err = cfg.secret(EnvTOTPKey, "TOTP set up now cannot be verified after a restart")
	if err != nil {
		errs = append(errs, err)
	}

	cfg.UIDir = strings.TrimSpace(os.Getenv(EnvUIDir))

	cfg.StorageDir = strings.TrimSpace(os.Getenv(EnvStorageDir))
	if cfg.StorageDir == "" {
		cfg.StorageDir = "/var/lib/sitnis/storage"
		if cfg.Dev {
			cfg.StorageDir = "var/storage"
		}
	}

	// A warning rather than an error: commands such as `routes` run
	// without a database. `serve` refuses to start without one.
	if cfg.DatabaseURL == "" {
		cfg.Warnings = append(cfg.Warnings, EnvDatabaseURL+" is not set; the server cannot start without a database")
	}

	return cfg, errors.Join(errs...)
}

// secret decodes a base64 KeySize-byte key. A missing key is generated in
// development (with a warning about the consequence) and otherwise left
// nil for CheckServe to report, so commands like `routes` still run.
func (cfg *Config) secret(env, consequence string) ([]byte, error) {
	v := strings.TrimSpace(os.Getenv(env))
	if v == "" {
		if !cfg.Dev {
			return nil, nil
		}

		key := make([]byte, KeySize)
		_, _ = rand.Read(key)
		cfg.Warnings = append(cfg.Warnings, env+" is not set; generated a temporary key, so "+consequence)

		return key, nil
	}

	key, err := base64.StdEncoding.DecodeString(v)
	if err != nil || len(key) != KeySize {
		return nil, fmt.Errorf("%s must be %d bytes, base64-encoded (head -c %d /dev/urandom | base64)", env, KeySize, KeySize)
	}

	return key, nil
}

// CheckServe reports settings the server cannot start without.
func (cfg *Config) CheckServe() error {
	var errs []error
	if cfg.DatabaseURL == "" {
		errs = append(errs, fmt.Errorf("%s is not set", EnvDatabaseURL))
	}

	if cfg.SigningKey == nil {
		errs = append(errs, fmt.Errorf("%s is not set (head -c 32 /dev/urandom | base64)", EnvSigningKey))
	}

	if cfg.TOTPKey == nil {
		errs = append(errs, fmt.Errorf("%s is not set (head -c 32 /dev/urandom | base64)", EnvTOTPKey))
	}

	return errors.Join(errs...)
}

// VAPID is the server's Web Push identity; zero when push is off.
type VAPID struct {
	PublicKey, PrivateKey string
	// Subject is a mailto: or https: URL.
	Subject string
}

// Enabled reports whether push notifications can be sent.
func (v VAPID) Enabled() bool { return v.PublicKey != "" }

// readVAPID reads the VAPID settings: all three or none.
func readVAPID() (VAPID, error) {
	v := VAPID{
		PublicKey:  strings.TrimSpace(os.Getenv(EnvVAPIDPublicKey)),
		PrivateKey: strings.TrimSpace(os.Getenv(EnvVAPIDPrivateKey)),
		Subject:    strings.TrimSpace(os.Getenv(EnvVAPIDSubject)),
	}

	if v == (VAPID{}) {
		return v, nil
	}

	var errs []error
	if pub, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(v.PublicKey, "=")); err != nil || len(pub) != 65 || pub[0] != 4 {
		errs = append(errs, fmt.Errorf("%s must be an uncompressed P-256 public key, base64url (sitnis vapid-keys)", EnvVAPIDPublicKey))
	}

	if priv, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(v.PrivateKey, "=")); err != nil || len(priv) != 32 {
		errs = append(errs, fmt.Errorf("%s must be a P-256 private key, base64url (sitnis vapid-keys)", EnvVAPIDPrivateKey))
	}

	u, err := url.Parse(v.Subject)
	if err != nil || !(u.Scheme == "mailto" && u.Opaque != "" || u.Scheme == "https" && u.Host != "") {
		errs = append(errs, fmt.Errorf("%s must be a mailto: or https: URL, e.g. mailto:admin@example.com", EnvVAPIDSubject))
	}

	if len(errs) > 0 {
		return VAPID{}, errors.Join(errs...)
	}

	return v, nil
}

// checkOrigin accepts an origin as browsers send it: scheme://host[:port],
// with no path, query or trailing slash.
func checkOrigin(o string) error {
	u, err := url.Parse(o)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return fmt.Errorf("%q is not an origin like https://app.example.com", o)
	}

	return nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return def
}

func isTrue(s string) bool {
	switch strings.ToLower(s) {
	case "1", "true", "yes", "on":
		return true
	}

	return false
}
