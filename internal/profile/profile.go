// Package profile finds profile script files and joins them with config.
package profile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rayanparsa/pz/internal/config"
)

// Extensions recognised for profile files, in lookup order per shell.
var extOrder = map[string][]string{
	"zsh":  {".zsh", ".sh"},
	"bash": {".bash", ".sh"},
}

// Info describes one profile, from config, from a file, or both.
type Info struct {
	Name    string
	Path    string // "" when no file was found
	Config  config.Profile
	InConf  bool
	Enabled bool
}

// ErrNotFound is returned for a profile that does not exist.
var ErrNotFound = errors.New("not found")

// Find returns the profile file for name and shell.
func Find(c *config.Config, name, shell string) (string, error) {
	if !config.ValidName(name) {
		return "", fmt.Errorf("%q is not a profile name (%s): %w", name, config.NameHelp, ErrNotFound)
	}
	if p, ok := c.Profiles[name]; ok && !p.IsEnabled() {
		return "", fmt.Errorf("profile %q is disabled", name)
	}
	return findFile(c, name, shell)
}

func findFile(c *config.Config, name, shell string) (string, error) {
	if p, ok := c.Profiles[name]; ok {
		if p.File != "" {
			path := filepath.Join(c.Settings.ProfilesDir, p.File)
			if _, err := os.Stat(path); err != nil {
				return "", fmt.Errorf("profile %q: file %s not found", name, path)
			}
			return path, nil
		}
	}
	exts, ok := extOrder[shell]
	if !ok {
		exts = []string{".sh"}
	}
	for _, ext := range exts {
		path := filepath.Join(c.Settings.ProfilesDir, name+ext)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("profile %q %w in %s (looked for %s)", name, ErrNotFound,
		c.Settings.ProfilesDir, strings.Join(withPrefix(name, exts), ", "))
}

// List returns every known profile: config entries plus files that have
// no config entry. Sorted by name.
func List(c *config.Config, shell string) ([]Info, error) {
	seen := map[string]*Info{}
	for name, p := range c.Profiles {
		info := &Info{Name: name, Config: p, InConf: true, Enabled: p.IsEnabled()}
		if path, err := findFile(c, name, shell); err == nil {
			info.Path = path
		}
		seen[name] = info
	}
	entries, err := os.ReadDir(c.Settings.ProfilesDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := filepath.Ext(e.Name())
		if ext != ".sh" && ext != ".zsh" && ext != ".bash" {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ext)
		if !config.ValidName(name) {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		if path, err := Find(c, name, shell); err == nil {
			seen[name] = &Info{Name: name, Path: path, Enabled: true}
		}
	}
	out := make([]Info, 0, len(seen))
	for _, i := range seen {
		out = append(out, *i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out, nil
}

// Label returns the prompt label for a profile.
func Label(c *config.Config, name string) string {
	if p, ok := c.Profiles[name]; ok && p.Label != "" {
		return p.Label
	}
	return name
}

func withPrefix(name string, exts []string) []string {
	out := make([]string, len(exts))
	for i, e := range exts {
		out[i] = name + e
	}
	return out
}
