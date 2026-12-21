package dotenv

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rayanparsa/pz/internal/config"
)

// Content is the files of a Match, read once: what is checked for approval
// is exactly what gets loaded.
type Content struct {
	*Match
	data [][]byte
}

// Read reads every file of m.
func (m *Match) Read() (*Content, error) {
	c := &Content{Match: m}
	for _, f := range m.Files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		c.data = append(c.data, b)
	}
	return c, nil
}

// Pairs parses all files. Later files come last, so they win.
func (c *Content) Pairs(lookup func(string) string) ([]Pair, error) {
	seen := map[string]string{}
	get := func(k string) string {
		if v, ok := seen[k]; ok {
			return v
		}
		return lookup(k)
	}
	var out []Pair
	for i, b := range c.data {
		pairs, err := Parse(bytes.NewReader(b), get)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", c.Files[i], err)
		}
		for _, p := range pairs {
			seen[p.Key] = p.Value
		}
		out = append(out, pairs...)
	}
	return out, nil
}

// ids identify each file by its real path and content.
func (c *Content) ids() []string {
	out := make([]string, len(c.Files))
	for i, f := range c.Files {
		h := sha256.New()
		h.Write([]byte(config.Real(f)))
		h.Write([]byte{0})
		h.Write(c.data[i])
		out[i] = hex.EncodeToString(h.Sum(nil))
	}
	return out
}

// ID identifies the whole set, to tell one version from another.
func (c *Content) ID() string { return strings.Join(c.ids(), " ") }

// AllowedFile is the approval list inside the pz home.
const AllowedFile = "allowed"

func allowedPath() (string, error) {
	h, err := config.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, AllowedFile), nil
}

// readAllowed returns the lines of the approval list: "<id> <path>".
func readAllowed() ([]string, error) {
	p, err := allowedPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return strings.FieldsFunc(string(b), func(r rune) bool { return r == '\n' }), err
}

// Trusted reports whether every file may be loaded: its folder is trusted
// in the config, or this exact content was approved with `pz allow`.
func (c *Content) Trusted(cfg *config.Config) bool {
	lines, _ := readAllowed()
	approved := map[string]bool{}
	for _, l := range lines {
		id, _, _ := strings.Cut(l, " ")
		approved[id] = true
	}
	for i, id := range c.ids() {
		if !approved[id] && !cfg.Trusted(filepath.Dir(config.Real(c.Files[i]))) {
			return false
		}
	}
	return true
}

// Allow approves the files as they are now, replacing older approvals.
func (c *Content) Allow() error { return c.update(true) }

// Deny takes the approval of the files back.
func (c *Content) Deny() error { return c.update(false) }

func (c *Content) update(allow bool) error {
	lines, err := readAllowed()
	if err != nil {
		return err
	}
	ours := map[string]bool{}
	for _, f := range c.Files {
		ours[config.Real(f)] = true
	}
	var keep []string
	for _, l := range lines {
		if _, path, _ := strings.Cut(l, " "); !ours[path] {
			keep = append(keep, l)
		}
	}
	if allow {
		for i, id := range c.ids() {
			keep = append(keep, id+" "+config.Real(c.Files[i]))
		}
	}
	p, err := allowedPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	out := strings.Join(keep, "\n")
	if out != "" {
		out += "\n"
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), AllowedFile+".tmp-*") // created 0600
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(out)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), p)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// AllowedKey reports whether a .env file may set key. A .env usually comes
// with a project, maybe one you just cloned, so keys that make the shell or
// every program it starts run other code are refused, as are pz's own.
func AllowedKey(key string) bool {
	switch k := strings.ToUpper(key); k {
	case "PATH", "HOME", "SHELL", "IFS", "CDPATH", "FPATH", "ENV", "BASH_ENV", "BASHOPTS", "SHELLOPTS",
		"ZDOTDIR", "PROMPT_COMMAND", "PROMPT", "RPROMPT", "RPS1", "PS0", "PS1", "PS2", "PS3", "PS4":
		return false
	default:
		for _, prefix := range []string{"LD_", "DYLD_", "PZ_", "__PZ"} {
			if strings.HasPrefix(k, prefix) {
				return false
			}
		}
		return true
	}
}
