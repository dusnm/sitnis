package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"sitnis/pkg/config"
)

func TestLoadEnvFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	content := "# comment\n\nSITNIS_T_A=plain\nexport SITNIS_T_B=\"quoted value\"\nSITNIS_T_C='single'\nSITNIS_T_D=already set in env\nSITNIS_T_E=has=equals\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, k := range []string{"SITNIS_T_A", "SITNIS_T_B", "SITNIS_T_C", "SITNIS_T_E"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("SITNIS_T_D", "wins")
	t.Setenv(config.EnvFile, path)

	if err := config.LoadEnvFile(); err != nil {
		t.Fatal(err)
	}

	for k, want := range map[string]string{
		"SITNIS_T_A": "plain", "SITNIS_T_B": "quoted value", "SITNIS_T_C": "single",
		"SITNIS_T_D": "wins", "SITNIS_T_E": "has=equals",
	} {
		if got := os.Getenv(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestLoadEnvFileErrors(t *testing.T) {
	t.Setenv(config.EnvFile, "")
	if err := config.LoadEnvFile(); err != nil {
		t.Fatalf("unset: %v", err)
	}

	t.Setenv(config.EnvFile, filepath.Join(t.TempDir(), "missing"))
	if err := config.LoadEnvFile(); err == nil {
		t.Fatal("missing file accepted")
	}

	bad := filepath.Join(t.TempDir(), ".env")
	_ = os.WriteFile(bad, []byte("NOT A PAIR\n"), 0o600)
	t.Setenv(config.EnvFile, bad)
	if err := config.LoadEnvFile(); err == nil {
		t.Fatal("malformed line accepted")
	}
}
