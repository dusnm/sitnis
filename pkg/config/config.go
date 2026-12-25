// Package config loads the application configuration from the environment.
package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dusnm/sienna/middleware"
	"github.com/dusnm/sienna/server"

	"sitnis/pkg/cache"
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
	EnvLogDir          = "APP_LOG_DIR"
	EnvBackupReport    = "APP_BACKUP_REPORT"
	EnvRequestIDHeader = "APP_REQUEST_ID_HEADER"
	EnvDatabaseURL     = "APP_DATABASE_URL"
	EnvSigningKey      = "APP_SIGNING_KEY"
	EnvTOTPKey         = "APP_TOTP_KEY"
	EnvPowerSyncAud    = "APP_POWERSYNC_AUDIENCE"
	EnvPriceRefresh    = "APP_PRICE_REFRESH"
	EnvMonthlyReports  = "APP_MONTHLY_REPORTS"
	EnvCache           = "APP_CACHE"
	EnvCacheEntries    = "APP_CACHE_ENTRIES"
	EnvCacheTTL        = "APP_CACHE_TTL"
	EnvVAPIDPublicKey  = "APP_VAPID_PUBLIC_KEY"
	EnvVAPIDPrivateKey = "APP_VAPID_PRIVATE_KEY"
	EnvVAPIDSubject    = "APP_VAPID_SUBJECT"
	EnvSMTPHost        = "APP_SMTP_HOST"
	EnvSMTPPort        = "APP_SMTP_PORT"
	EnvSMTPSecurity    = "APP_SMTP_SECURITY"
	EnvSMTPUsername    = "APP_SMTP_USERNAME"
	EnvSMTPPassword    = "APP_SMTP_PASSWORD"
	EnvSMTPFrom        = "APP_SMTP_FROM"
	EnvPublicURL       = "APP_PUBLIC_URL"
	EnvEmailBlocked    = "APP_EMAIL_BLOCKED_DOMAINS"
	EnvEmailAllowed    = "APP_EMAIL_ALLOWED_DOMAINS"
	EnvUIDevURL        = "APP_UI_DEV_URL"
	EnvTLSCert         = "APP_TLS_CERT"
	EnvTLSKey          = "APP_TLS_KEY"
	EnvStorageDir      = "APP_STORAGE_DIR"
	EnvUIDir           = "APP_UI_DIR"
	EnvOperatorName    = "APP_OPERATOR_NAME"
	EnvOperatorContact = "APP_OPERATOR_CONTACT"
	EnvOperatorCountry = "APP_OPERATOR_COUNTRY"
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
	TrustedOrigins []string
	LogLevel       slog.Level
	// LogDir (APP_LOG_DIR), when set, is where the application log is
	// also written, in rotated files the admin page reads (see
	// pkg/logfile); the log still goes to stderr. Empty: stderr only.
	LogDir string
	// BackupReport (APP_BACKUP_REPORT), when set, is the report of the
	// server's borg backups that sitnisctl writes after each one (see
	// pkg/backups), for the admin page. Empty: the page shows none.
	BackupReport    string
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

	// Cache sizes the in-process cache of heavy reads (reports, the
	// categories, obligations): APP_CACHE (on by default) turns it on or
	// off, APP_CACHE_ENTRIES is how many results of each kind it keeps
	// (2000) and APP_CACHE_TTL how long at most (5m). Off is the zero
	// value.
	Cache cache.Config

	// VAPID identifies this server to browsers' push services (Web Push,
	// RFC 8292): APP_VAPID_PUBLIC_KEY and APP_VAPID_PRIVATE_KEY are a
	// P-256 key pair, base64url (`sitnis vapid-keys` makes one), and
	// APP_VAPID_SUBJECT is how a push service can reach the operator, a
	// mailto: or https: URL. Without them, notifications only go to the
	// in-app inbox.
	VAPID VAPID

	// SMTP is the mail server email is sent through (APP_SMTP_*); zero
	// when email is off. With it, addresses must be verified before the
	// app can be used, and password reset, address change and
	// notification emails work.
	SMTP SMTP

	// PublicURL (APP_PUBLIC_URL) is the site's address, e.g.
	// https://sitnis.example.com, for links in emails; required with
	// SMTP. Nil without it.
	PublicURL *url.URL

	// EmailBlockedDomains (APP_EMAIL_BLOCKED_DOMAINS) are refused at
	// registration and address change on top of the bundled list of
	// disposable-mail domains; EmailAllowedDomains
	// (APP_EMAIL_ALLOWED_DOMAINS) are exempt from it. Lowercase, without
	// a trailing dot; a domain covers its subdomains.
	EmailBlockedDomains []string
	EmailAllowedDomains []string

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

	// Operator (APP_OPERATOR_*) is who runs this instance, the controller
	// of its users' personal data, for the privacy notice; zero when
	// unset.
	Operator Operator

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

	cfg.Cache, err = readCache()
	if err != nil {
		errs = append(errs, err)
	}

	cfg.VAPID, err = readVAPID()
	if err != nil {
		errs = append(errs, err)
	}

	if v := strings.TrimSpace(os.Getenv(EnvPublicURL)); v != "" {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
			(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			errs = append(errs, fmt.Errorf("%s must be the site's address, like https://sitnis.example.com", EnvPublicURL))
		} else {
			u.Path = ""
			cfg.PublicURL = u
		}
	}

	cfg.SMTP, err = readSMTP(cfg.Dev)
	if err != nil {
		errs = append(errs, err)
	}

	if cfg.SMTP.Enabled() && cfg.PublicURL == nil {
		errs = append(errs, fmt.Errorf("%s is required with %s (links in emails point to it)", EnvPublicURL, EnvSMTPHost))
	}

	cfg.EmailBlockedDomains, err = readDomains(EnvEmailBlocked)
	if err != nil {
		errs = append(errs, err)
	}

	cfg.EmailAllowedDomains, err = readDomains(EnvEmailAllowed)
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

	cfg.LogDir = strings.TrimSpace(os.Getenv(EnvLogDir))
	cfg.BackupReport = strings.TrimSpace(os.Getenv(EnvBackupReport))

	cfg.SigningKey, err = cfg.secret(EnvSigningKey, "session tokens stop working after a restart")
	if err != nil {
		errs = append(errs, err)
	}

	cfg.TOTPKey, err = cfg.secret(EnvTOTPKey, "TOTP set up now cannot be verified after a restart")
	if err != nil {
		errs = append(errs, err)
	}

	cfg.UIDir = strings.TrimSpace(os.Getenv(EnvUIDir))

	cfg.Operator = Operator{
		Name:    strings.TrimSpace(os.Getenv(EnvOperatorName)),
		Contact: strings.TrimSpace(os.Getenv(EnvOperatorContact)),
		Country: strings.TrimSpace(os.Getenv(EnvOperatorCountry)),
	}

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

// Operator is who runs the instance, a person or an organization, as the
// privacy notice names them. Each field is optional.
type Operator struct {
	// Name is the person's or organization's name.
	Name string
	// Contact is where users send requests about their data: an email
	// address or a postal address.
	Contact string
	// Country is where the operator is established, e.g. Srbija.
	Country string
}

// Set reports whether any of the operator's details are.
func (o Operator) Set() bool { return o != Operator{} }

// SMTPSecurity is how the connection to the mail server is protected.
type SMTPSecurity string

const (
	// SMTPStartTLS upgrades a plain connection with STARTTLS, which the
	// server must offer (port 587).
	SMTPStartTLS SMTPSecurity = "starttls"
	// SMTPTLS is TLS from the start (implicit TLS, port 465).
	SMTPTLS SMTPSecurity = "tls"
	// SMTPNone sends in the clear: only to a server on this machine, or in
	// development (Mailpit).
	SMTPNone SMTPSecurity = "none"
)

// SMTP is the mail server; zero when email is off.
type SMTP struct {
	Host     string
	Port     int
	Security SMTPSecurity
	// Username and Password authenticate (AUTH PLAIN); both empty for
	// none.
	Username, Password string
	// From is the sender, e.g. "Sitniš <sitnis@example.com>"; FromAddress
	// is its address part, FromName its name ("" for none).
	From, FromAddress, FromName string
}

// Enabled reports whether email can be sent.
func (s SMTP) Enabled() bool { return s.Host != "" }

// Addr is host:port.
func (s SMTP) Addr() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// readSMTP reads the mail server settings: none without APP_SMTP_HOST.
func readSMTP(dev bool) (SMTP, error) {
	s := SMTP{
		Host:     strings.TrimSpace(os.Getenv(EnvSMTPHost)),
		Username: os.Getenv(EnvSMTPUsername),
		Password: os.Getenv(EnvSMTPPassword),
		From:     strings.TrimSpace(os.Getenv(EnvSMTPFrom)),
	}

	if s.Host == "" {
		return SMTP{}, nil
	}

	var errs []error

	s.Port = 587
	if v := strings.TrimSpace(os.Getenv(EnvSMTPPort)); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("%s must be a port number, not %q", EnvSMTPPort, v))
		}

		s.Port = p
	}

	switch v := SMTPSecurity(strings.ToLower(strings.TrimSpace(os.Getenv(EnvSMTPSecurity)))); v {
	case "":
		s.Security = SMTPStartTLS
		if s.Port == 465 {
			s.Security = SMTPTLS
		}
	case SMTPStartTLS, SMTPTLS:
		s.Security = v
	case SMTPNone:
		s.Security = v
		if !dev && !loopback(s.Host) {
			errs = append(errs, fmt.Errorf("%s=none sends passwords and mail in the clear; it is allowed only for a server on this machine or with %s=1", EnvSMTPSecurity, EnvDev))
		}
	default:
		errs = append(errs, fmt.Errorf("%s must be starttls, tls or none, not %q", EnvSMTPSecurity, v))
	}

	if (s.Username == "") != (s.Password == "") {
		errs = append(errs, fmt.Errorf("%s and %s must be set together", EnvSMTPUsername, EnvSMTPPassword))
	}

	// Go's SMTP client refuses to send a password unencrypted, except to
	// this machine.
	if s.Security == SMTPNone && s.Username != "" && !loopback(s.Host) {
		errs = append(errs, fmt.Errorf("%s=none can't sign in (%s) to a server on another machine: use starttls or tls", EnvSMTPSecurity, EnvSMTPUsername))
	}

	if s.From == "" {
		errs = append(errs, fmt.Errorf("%s is required with %s, e.g. Sitniš <sitnis@example.com>", EnvSMTPFrom, EnvSMTPHost))
	} else if a, err := mail.ParseAddress(s.From); err != nil {
		errs = append(errs, fmt.Errorf("%s must be an address like Sitniš <sitnis@example.com>: %w", EnvSMTPFrom, err))
	} else {
		s.FromAddress, s.FromName = a.Address, a.Name
	}

	if len(errs) > 0 {
		return SMTP{}, errors.Join(errs...)
	}

	return s, nil
}

// loopback reports whether host is this machine.
func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}

	a, err := netip.ParseAddr(host)

	return err == nil && a.IsLoopback()
}

// readDomains reads a comma-separated list of mail domains.
func readDomains(env string) ([]string, error) {
	var out []string
	for d := range strings.SplitSeq(os.Getenv(env), ",") {
		d = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(d)), ".")
		if d == "" {
			continue
		}

		if strings.ContainsAny(d, "@/: ") || !strings.Contains(d, ".") {
			return nil, fmt.Errorf("%s: %q is not a domain like example.com", env, d)
		}

		out = append(out, d)
	}

	return out, nil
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

// readCache reads APP_CACHE, APP_CACHE_ENTRIES and APP_CACHE_TTL.
func readCache() (cache.Config, error) {
	cfg := cache.DefaultConfig()

	switch v := strings.ToLower(strings.TrimSpace(os.Getenv(EnvCache))); v {
	case "", "1", "true", "yes", "on":
	case "0", "false", "no", "off":
		return cache.Config{}, nil
	default:
		return cache.Config{}, fmt.Errorf("%s must be on or off, not %q", EnvCache, v)
	}

	var errs []error
	if v := strings.TrimSpace(os.Getenv(EnvCacheEntries)); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			errs = append(errs, fmt.Errorf("%s must be a whole number above 0, not %q", EnvCacheEntries, v))
		}
		cfg.Entries = n
	}

	if v := strings.TrimSpace(os.Getenv(EnvCacheTTL)); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s must be a duration such as 5m or 30s, not %q", EnvCacheTTL, v))
		}
		cfg.TTL = d
	}

	if len(errs) > 0 {
		return cache.Config{}, errors.Join(errs...)
	}

	return cfg, nil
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
