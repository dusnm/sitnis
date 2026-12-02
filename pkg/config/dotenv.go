package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// EnvFile names a .env file to load at startup, for runs that don't load
// .env themselves (e.g. a debugger: Delve has no envFile option). Values
// already in the environment win.
const EnvFile = "APP_ENV_FILE"

// LoadEnvFile loads the file named by APP_ENV_FILE, if set. It reads
// KEY=VALUE lines (optionally prefixed with "export "), skips blank lines
// and # comments, strips matching single or double quotes, and never
// overrides a variable that is already set.
func LoadEnvFile() error {
	path := os.Getenv(EnvFile)
	if path == "" {
		return nil
	}

	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("%s: %w", EnvFile, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			return fmt.Errorf("%s: %s line %d: expected KEY=VALUE", EnvFile, path, n)
		}

		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}

		if _, set := os.LookupEnv(key); set {
			continue
		}

		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}

	return sc.Err()
}
