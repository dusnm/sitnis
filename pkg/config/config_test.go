package config_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"sitnis/pkg/cache"
	"sitnis/pkg/config"
)

func TestDatabaseURL(t *testing.T) {
	const url = "postgres://sitnis:sitnis@localhost:5432/sitnis?sslmode=disable"
	t.Setenv(config.EnvDatabaseURL, " "+url+" ")

	cfg, err := config.New()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.DatabaseURL != url {
		t.Fatalf("DatabaseURL = %q, want %q", cfg.DatabaseURL, url)
	}

	if hasWarning(cfg, config.EnvDatabaseURL) {
		t.Fatalf("unexpected warning: %v", cfg.Warnings)
	}
}

func TestDatabaseURLMissingWarns(t *testing.T) {
	t.Setenv(config.EnvDatabaseURL, "")

	cfg, err := config.New()
	if err != nil {
		t.Fatalf("a missing database URL must not be an error: %v", err)
	}

	if !hasWarning(cfg, config.EnvDatabaseURL) {
		t.Fatalf("no warning for a missing %s: %v", config.EnvDatabaseURL, cfg.Warnings)
	}
}

func hasWarning(cfg *config.Config, substr string) bool {
	return slices.ContainsFunc(cfg.Warnings, func(w string) bool { return strings.Contains(w, substr) })
}

func TestKeys(t *testing.T) {
	key := strings.Repeat("A", 43) + "=" // 32 zero bytes, base64
	t.Setenv(config.EnvDev, "")
	t.Setenv(config.EnvSigningKey, key)
	t.Setenv(config.EnvTOTPKey, key)
	t.Setenv(config.EnvDatabaseURL, "postgres://x")

	cfg, err := config.New()
	if err != nil {
		t.Fatal(err)
	}

	if len(cfg.SigningKey) != config.KeySize || len(cfg.TOTPKey) != config.KeySize || cfg.PowerSyncAudience != "sitnis-powersync" {
		t.Fatalf("keys %d/%d, audience %q", len(cfg.SigningKey), len(cfg.TOTPKey), cfg.PowerSyncAudience)
	}

	if err := cfg.CheckServe(); err != nil {
		t.Fatalf("CheckServe: %v", err)
	}
}

func TestKeysInvalid(t *testing.T) {
	t.Setenv(config.EnvSigningKey, "dG9vIHNob3J0") // "too short"
	t.Setenv(config.EnvTOTPKey, "not base64!")

	if _, err := config.New(); err == nil ||
		!strings.Contains(err.Error(), config.EnvSigningKey) || !strings.Contains(err.Error(), config.EnvTOTPKey) {
		t.Fatalf("New = %v", err)
	}
}

func TestKeysMissing(t *testing.T) {
	t.Setenv(config.EnvSigningKey, "")
	t.Setenv(config.EnvTOTPKey, "")
	t.Setenv(config.EnvDatabaseURL, "postgres://x")

	// Production: other commands still run, but serving is refused.
	t.Setenv(config.EnvDev, "")
	cfg, err := config.New()
	if err != nil {
		t.Fatalf("missing keys must not fail New: %v", err)
	}

	if err := cfg.CheckServe(); err == nil || !strings.Contains(err.Error(), config.EnvSigningKey) {
		t.Fatalf("CheckServe = %v", err)
	}

	// Development: temporary keys are generated, with warnings.
	t.Setenv(config.EnvDev, "1")
	cfg, err = config.New()
	if err != nil || len(cfg.SigningKey) != config.KeySize || !hasWarning(cfg, config.EnvSigningKey) || !hasWarning(cfg, config.EnvTOTPKey) {
		t.Fatalf("dev: %v, warnings %v", err, cfg.Warnings)
	}

	if err := cfg.CheckServe(); err != nil {
		t.Fatalf("dev CheckServe: %v", err)
	}
}

func TestTrustedOrigins(t *testing.T) {
	t.Setenv(config.EnvTrustedOrigins, " https://app.example.com , http://localhost:5173,")

	cfg, err := config.New()
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(cfg.TrustedOrigins, []string{"https://app.example.com", "http://localhost:5173"}) {
		t.Fatalf("TrustedOrigins = %q", cfg.TrustedOrigins)
	}

	for _, bad := range []string{"app.example.com", "https://app.example.com/", "https://app.example.com/path", "ftp://x.example.com", "https://user@x.example.com"} {
		t.Setenv(config.EnvTrustedOrigins, bad)
		if _, err := config.New(); err == nil || !strings.Contains(err.Error(), config.EnvTrustedOrigins) {
			t.Errorf("%q accepted: %v", bad, err)
		}
	}
}

func TestPriceRefresh(t *testing.T) {
	t.Setenv(config.EnvDev, "1")

	for v, want := range map[string]bool{"": true, "on": true, "1": true, "off": false, "OFF": false, "0": false} {
		t.Setenv(config.EnvPriceRefresh, v)

		cfg, err := config.New()
		if err != nil || cfg.PriceRefresh != want {
			t.Errorf("%s=%q: PriceRefresh %v, %v", config.EnvPriceRefresh, v, cfg != nil && cfg.PriceRefresh, err)
		}
	}

	t.Setenv(config.EnvPriceRefresh, "daily")
	if _, err := config.New(); err == nil || !strings.Contains(err.Error(), config.EnvPriceRefresh) {
		t.Fatalf("invalid value: %v", err)
	}
}

func TestTLS(t *testing.T) {
	t.Setenv(config.EnvDev, "1")

	cfg, err := config.New()
	if err != nil || cfg.TLSCert != "" || cfg.TLSKey != "" {
		t.Fatalf("default: %+v, %v", cfg, err)
	}

	t.Setenv(config.EnvTLSCert, " .cert/dev.pem ")
	t.Setenv(config.EnvTLSKey, ".cert/dev-key.pem")
	if cfg, err := config.New(); err != nil || cfg.TLSCert != ".cert/dev.pem" || cfg.TLSKey != ".cert/dev-key.pem" {
		t.Fatalf("both set: %+v, %v", cfg, err)
	}

	t.Setenv(config.EnvTLSKey, "")
	if _, err := config.New(); err == nil || !strings.Contains(err.Error(), config.EnvTLSKey) {
		t.Fatalf("cert without key: %v", err)
	}
}

func TestOperator(t *testing.T) {
	t.Setenv(config.EnvDev, "1")
	t.Setenv(config.EnvOperatorName, "")
	t.Setenv(config.EnvOperatorContact, "")
	t.Setenv(config.EnvOperatorCountry, "")

	cfg, err := config.New()
	if err != nil || cfg.Operator.Set() {
		t.Fatalf("default: %+v, %v", cfg.Operator, err)
	}

	t.Setenv(config.EnvOperatorName, " Ana Anić ")
	t.Setenv(config.EnvOperatorContact, "privatnost@example.com")
	t.Setenv(config.EnvOperatorCountry, "Srbija ")

	cfg, err = config.New()
	want := config.Operator{Name: "Ana Anić", Contact: "privatnost@example.com", Country: "Srbija"}
	if err != nil || cfg.Operator != want || !cfg.Operator.Set() {
		t.Fatalf("Operator = %+v, %v", cfg.Operator, err)
	}
}

func TestCache(t *testing.T) {
	cases := []struct {
		on, entries, ttl string
		want             cache.Config
		err              bool
	}{
		{"", "", "", cache.DefaultConfig(), false},
		{"on", "500", "90s", cache.Config{Entries: 500, TTL: 90 * time.Second}, false},
		{"off", "500", "90s", cache.Config{}, false},
		{"maybe", "", "", cache.Config{}, true},
		{"", "0", "", cache.Config{}, true},
		{"", "", "5", cache.Config{}, true},
	}

	for _, c := range cases {
		t.Setenv(config.EnvCache, c.on)
		t.Setenv(config.EnvCacheEntries, c.entries)
		t.Setenv(config.EnvCacheTTL, c.ttl)

		cfg, err := config.New()
		if (err != nil && strings.Contains(err.Error(), "APP_CACHE")) != c.err {
			t.Errorf("%q %q %q: err = %v, want error: %v", c.on, c.entries, c.ttl, err, c.err)
			continue
		}

		if !c.err && cfg.Cache != c.want {
			t.Errorf("%q %q %q: Cache = %+v, want %+v", c.on, c.entries, c.ttl, cfg.Cache, c.want)
		}
	}
}
