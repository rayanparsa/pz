package config

import (
	"path/filepath"
	"runtime"
	"strings"
)

// Under reports whether path is dir or inside it. macOS file systems ignore
// case by default, so the comparison does too there.
func Under(path, dir string) bool {
	if runtime.GOOS == "darwin" {
		path, dir = strings.ToLower(path), strings.ToLower(dir)
	}
	if path == dir || dir == "/" {
		return true
	}
	return strings.HasPrefix(path, dir+"/")
}

// Real returns path without symlinks, or path itself when it does not exist.
func Real(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return path
}

// contains reports whether dir claims path, as typed or with symlinks
// resolved (/tmp is /private/tmp on macOS).
func contains(dir, path, realPath string) bool {
	return Under(path, dir) || Under(realPath, Real(dir))
}

// ProfileForDir returns the enabled profile whose dirs contain path and the
// dir that matched. The longest match wins. Both are "" without a match.
func (c *Config) ProfileForDir(path string) (name, dir string) {
	realPath := Real(path)
	for n, p := range c.Profiles {
		if !p.IsEnabled() {
			continue
		}
		for _, d := range p.Dirs {
			if len(d) > len(dir) && contains(d, path, realPath) {
				name, dir = n, d
			}
		}
	}
	return name, dir
}

// DotenvForDir returns the dotenv rule that applies at path: the rule with
// the longest matching dir, else the fallback rule (no dirs). A matching
// rule that is disabled means "nothing here": ok is false.
// root is the dir the rule matched on ("" for the fallback).
func (c *Config) DotenvForDir(path string) (name, root string, ok bool) {
	realPath := Real(path)
	for n, d := range c.Dotenvs {
		for _, dir := range d.Dirs {
			if len(dir) > len(root) && contains(dir, path, realPath) {
				name, root = n, dir
			}
		}
	}
	if root == "" {
		for n, d := range c.Dotenvs {
			if len(d.Dirs) == 0 {
				name = n
			}
		}
	}
	if name == "" || !c.Dotenvs[name].IsEnabled() {
		return "", "", false
	}
	return name, root, true
}

// Trusted reports whether .env files in dir need no approval. Only the real
// location counts, so a symlink cannot bring outside files in.
func (c *Config) Trusted(dir string) bool {
	realDir := Real(dir)
	for _, d := range c.Settings.TrustedDirs {
		if Under(realDir, Real(d)) {
			return true
		}
	}
	return false
}
