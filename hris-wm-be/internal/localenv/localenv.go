package localenv

import (
	"bufio"
	"os"
	"strings"
)

// Load reads simple KEY=VALUE entries from .env without overriding shell values.
func Load() error {
	f, err := os.Open(".env")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, set := os.LookupEnv(key); !set {
			if err := os.Setenv(key, strings.TrimSpace(value)); err != nil {
				return err
			}
		}
	}
	return s.Err()
}
