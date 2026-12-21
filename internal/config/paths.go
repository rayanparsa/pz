package config

import (
	"os"
	"path/filepath"
	"strings"
)

// Home returns the pz home directory: $PZ_HOME, or ~/.pz.
func Home() (string, error) {
	if h := os.Getenv("PZ_HOME"); h != "" {
		return ExpandHome(h)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".pz"), nil
}

// ConfigPath returns the path of config.yaml inside the pz home.
func ConfigPath() (string, error) {
	h, err := Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "config.yaml"), nil
}

// ExpandHome expands a leading ~ to the user's home directory and
// returns a cleaned absolute path when the input is absolute.
func ExpandHome(p string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return filepath.Clean(p), nil
}
