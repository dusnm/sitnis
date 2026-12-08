package config_test

import (
	"strings"
	"testing"

	"sitnis/pkg/config"
)

// clearMail unsets every email setting, so the developer's environment
// doesn't leak into a test.
func clearMail(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		config.EnvDev, config.EnvSMTPHost, config.EnvSMTPPort, config.EnvSMTPSecurity, config.EnvSMTPUsername,
		config.EnvSMTPPassword, config.EnvSMTPFrom, config.EnvPublicURL, config.EnvEmailBlocked, config.EnvEmailAllowed,
	} {
		t.Setenv(k, "")
	}
}

func TestSMTPOff(t *testing.T) {
	clearMail(t)

	cfg, err := config.New()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.SMTP.Enabled() || cfg.PublicURL != nil {
		t.Errorf("email should be off: %+v %v", cfg.SMTP, cfg.PublicURL)
	}
}

func TestSMTPDefaults(t *testing.T) {
	for _, tc := range []struct {
		port     string
		wantPort int
		want     config.SMTPSecurity
	}{
		{"", 587, config.SMTPStartTLS},
		{"465", 465, config.SMTPTLS},
		{"2525", 2525, config.SMTPStartTLS},
	} {
		clearMail(t)
		t.Setenv(config.EnvSMTPHost, "smtp.example.com")
		t.Setenv(config.EnvSMTPPort, tc.port)
		t.Setenv(config.EnvSMTPFrom, "Sitniš <sitnis@example.com>")
		t.Setenv(config.EnvSMTPUsername, "u")
		t.Setenv(config.EnvSMTPPassword, "p")
		t.Setenv(config.EnvPublicURL, "https://sitnis.example.com/")

		cfg, err := config.New()
		if err != nil {
			t.Fatalf("port %q: %v", tc.port, err)
		}

		s := cfg.SMTP
		if !s.Enabled() || s.Port != tc.wantPort || s.Security != tc.want ||
			s.FromAddress != "sitnis@example.com" || s.FromName != "Sitniš" {
			t.Errorf("port %q: got %+v", tc.port, s)
		}

		if got := cfg.PublicURL.String(); got != "https://sitnis.example.com" {
			t.Errorf("public URL = %q", got)
		}
	}
}

func TestSMTPInvalid(t *testing.T) {
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"no from":        {map[string]string{config.EnvSMTPFrom: ""}, config.EnvSMTPFrom},
		"bad from":       {map[string]string{config.EnvSMTPFrom: "not an address"}, config.EnvSMTPFrom},
		"no public url":  {map[string]string{config.EnvPublicURL: ""}, config.EnvPublicURL},
		"bad public url": {map[string]string{config.EnvPublicURL: "https://x.com/app?a=1"}, config.EnvPublicURL},
		"bad port":       {map[string]string{config.EnvSMTPPort: "smtp"}, config.EnvSMTPPort},
		"bad security":   {map[string]string{config.EnvSMTPSecurity: "ssl"}, config.EnvSMTPSecurity},
		"user only":      {map[string]string{config.EnvSMTPPassword: ""}, config.EnvSMTPUsername},
		"none remote":    {map[string]string{config.EnvSMTPSecurity: "none"}, "in the clear"},
		"bad domain":     {map[string]string{config.EnvEmailBlocked: "mail@x.com"}, config.EnvEmailBlocked},
		"none auth dev":  {map[string]string{config.EnvSMTPSecurity: "none", config.EnvDev: "1"}, "can't sign in"},
	} {
		clearMail(t)
		t.Setenv(config.EnvSMTPHost, "smtp.example.com")
		t.Setenv(config.EnvSMTPFrom, "sitnis@example.com")
		t.Setenv(config.EnvSMTPUsername, "u")
		t.Setenv(config.EnvSMTPPassword, "p")
		t.Setenv(config.EnvPublicURL, "https://sitnis.example.com")
		for k, v := range tc.env {
			t.Setenv(k, v)
		}

		_, err := config.New()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want one mentioning %s", name, err, tc.want)
		}
	}
}

func TestSMTPNoneLocal(t *testing.T) {
	for _, host := range []string{"localhost", "127.0.0.1", "::1"} {
		clearMail(t)
		t.Setenv(config.EnvSMTPHost, host)
		t.Setenv(config.EnvSMTPPort, "1025")
		t.Setenv(config.EnvSMTPSecurity, "none")
		t.Setenv(config.EnvSMTPFrom, "sitnis@localhost")
		t.Setenv(config.EnvPublicURL, "http://localhost:8080")

		cfg, err := config.New()
		if err != nil {
			t.Fatalf("%s: %v", host, err)
		}

		if cfg.SMTP.Security != config.SMTPNone || cfg.SMTP.FromName != "" {
			t.Errorf("%s: %+v", host, cfg.SMTP)
		}
	}
}

func TestEmailDomains(t *testing.T) {
	clearMail(t)
	t.Setenv(config.EnvEmailBlocked, " Spam.Example. , ,junk.test")
	t.Setenv(config.EnvEmailAllowed, "fine.example")

	cfg, err := config.New()
	if err != nil {
		t.Fatal(err)
	}

	if strings.Join(cfg.EmailBlockedDomains, ",") != "spam.example,junk.test" ||
		strings.Join(cfg.EmailAllowedDomains, ",") != "fine.example" {
		t.Errorf("blocked %v, allowed %v", cfg.EmailBlockedDomains, cfg.EmailAllowedDomains)
	}
}
