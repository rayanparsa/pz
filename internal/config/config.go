// Package config loads and validates ~/.pz/config.yaml.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// CurrentVersion is the config schema version this binary understands.
const CurrentVersion = 1

// Config is the whole config file.
type Config struct {
	Version  int                `yaml:"version"`
	Settings Settings           `yaml:"settings"`
	Profiles map[string]Profile `yaml:"profiles"`
	Dotenvs  map[string]Dotenv  `yaml:"dotenvs"`

	// Path is where the config was loaded from ("" when no file exists).
	Path string `yaml:"-"`
}

// Settings holds application-wide options.
type Settings struct {
	ProfilesDir   string   `yaml:"profiles_dir"`
	Startup       string   `yaml:"startup"`        // default | prompt | notice | none
	PromptTimeout int      `yaml:"prompt_timeout"` // seconds, 0 waits
	OnLeave       string   `yaml:"on_leave"`       // restore | default | keep
	Quiet         bool     `yaml:"quiet"`
	TrustedDirs   []string `yaml:"trusted_dirs"` // .env files here need no approval
	Prompt        Prompt   `yaml:"prompt"`
}

// Startup modes: what a new terminal does outside a claimed folder.
const (
	StartupDefault = "default" // load the default profile
	StartupPrompt  = "prompt"  // ask
	StartupNotice  = "notice"  // load nothing, say so
	StartupNone    = "none"    // load nothing, say nothing
)

// What happens to a folder's profile when you leave the folder.
const (
	LeaveRestore = "restore" // bring back what was loaded before
	LeaveDefault = "default" // load the default profile
	LeaveKeep    = "keep"    // leave it loaded
)

// Prompt controls how the active profile is shown.
type Prompt struct {
	Mode   string `yaml:"mode"`   // env | ps1
	Format string `yaml:"format"` // e.g. "[{label}] "
}

// Profile is one entry under "profiles".
type Profile struct {
	Enabled     *bool    `yaml:"enabled"`
	Default     bool     `yaml:"default"`
	Shared      bool     `yaml:"shared"` // loaded under every other profile
	File        string   `yaml:"file"`
	Description string   `yaml:"description"`
	Label       string   `yaml:"label"`
	Dirs        []string `yaml:"dirs"`
}

// IsEnabled reports whether the profile is enabled (default true).
func (p Profile) IsEnabled() bool { return p.Enabled == nil || *p.Enabled }

// Dotenv is one rule under "dotenvs".
type Dotenv struct {
	Enabled *bool    `yaml:"enabled"`
	Dirs    []string `yaml:"dirs"`
	Files   []string `yaml:"files"`
	Scope   string   `yaml:"scope"` // tree | dir
}

// IsEnabled reports whether the rule is enabled (default true).
func (d Dotenv) IsEnabled() bool { return d.Enabled == nil || *d.Enabled }

// Scope values.
const (
	ScopeTree = "tree"
	ScopeDir  = "dir"
)

// DefaultPromptFormat is the text put before PS1 in ps1 mode.
const DefaultPromptFormat = "[{label}] "

// Prompt modes.
const (
	PromptEnv = "env"
	PromptPS1 = "ps1"
)

// NameHelp says what a valid name looks like.
const NameHelp = "use a-z, 0-9, '-', '_' and '.'"

var nameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9_.-]*[a-z0-9_-])?$`)

// ValidName reports whether s is a valid profile or rule name.
func ValidName(s string) bool { return nameRe.MatchString(s) }

// Load reads the config from the default location. A missing file is not
// an error: an empty config with defaults is returned.
func Load() (*Config, error) {
	p, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	return LoadFile(p)
}

// LoadFile reads and validates the config at path.
func LoadFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c := &Config{Version: CurrentVersion}
		if err := c.applyDefaults(); err != nil {
			return nil, err
		}
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	c, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.Path = path
	return c, nil
}

// Parse decodes, defaults and validates config bytes.
func Parse(data []byte) (*Config, error) {
	c := &Config{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(c); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if c.Version == 0 {
		c.Version = CurrentVersion
	}
	if c.Version > CurrentVersion {
		return nil, fmt.Errorf("config version %d is newer than this pz supports (%d); upgrade pz", c.Version, CurrentVersion)
	}
	if err := c.applyDefaults(); err != nil {
		return nil, err
	}
	if errs := c.Validate(); len(errs) > 0 {
		return nil, joinErrs(errs)
	}
	return c, nil
}

func (c *Config) applyDefaults() error {
	if c.Profiles == nil {
		c.Profiles = map[string]Profile{}
	}
	if c.Dotenvs == nil { // no section at all: .env files work everywhere
		c.Dotenvs = map[string]Dotenv{"everywhere": {}}
	}
	if c.Settings.Startup == "" {
		c.Settings.Startup = StartupDefault
	}
	if c.Settings.OnLeave == "" {
		c.Settings.OnLeave = LeaveRestore
	}
	if c.Settings.ProfilesDir == "" {
		h, err := Home()
		if err != nil {
			return err
		}
		c.Settings.ProfilesDir = filepath.Join(h, "profiles")
	}
	dir, err := ExpandHome(c.Settings.ProfilesDir)
	if err != nil {
		return err
	}
	c.Settings.ProfilesDir = dir
	for i, d := range c.Settings.TrustedDirs {
		if c.Settings.TrustedDirs[i], err = ExpandHome(d); err != nil {
			return err
		}
	}
	if c.Settings.Prompt.Mode == "" {
		c.Settings.Prompt.Mode = PromptEnv
	}
	if c.Settings.Prompt.Format == "" {
		c.Settings.Prompt.Format = DefaultPromptFormat
	}
	for name, p := range c.Profiles {
		for i, d := range p.Dirs {
			if p.Dirs[i], err = ExpandHome(d); err != nil {
				return err
			}
		}
		c.Profiles[name] = p
	}
	for name, d := range c.Dotenvs {
		if len(d.Files) == 0 {
			d.Files = []string{".env"}
		}
		if d.Scope == "" {
			d.Scope = ScopeTree
		}
		for i, dir := range d.Dirs {
			if d.Dirs[i], err = ExpandHome(dir); err != nil {
				return err
			}
		}
		c.Dotenvs[name] = d
	}
	return nil
}

// Validate returns every problem found in the config.
func (c *Config) Validate() []error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	switch c.Settings.Prompt.Mode {
	case PromptEnv, PromptPS1:
	default:
		add("settings.prompt.mode: %q must be %q or %q", c.Settings.Prompt.Mode, PromptEnv, PromptPS1)
	}

	switch c.Settings.Startup {
	case StartupDefault, StartupPrompt, StartupNotice, StartupNone:
	default:
		add("settings.startup: %q must be %q, %q, %q or %q", c.Settings.Startup, StartupDefault, StartupPrompt, StartupNotice, StartupNone)
	}
	switch c.Settings.OnLeave {
	case LeaveRestore, LeaveDefault, LeaveKeep:
	default:
		add("settings.on_leave: %q must be %q, %q or %q", c.Settings.OnLeave, LeaveRestore, LeaveDefault, LeaveKeep)
	}
	if c.Settings.PromptTimeout < 0 {
		add("settings.prompt_timeout: %d must be 0 or more seconds", c.Settings.PromptTimeout)
	}
	for _, d := range c.Settings.TrustedDirs {
		if !filepath.IsAbs(d) {
			add("settings.trusted_dirs: %q must be absolute or start with ~", d)
		}
	}

	var defaults, shared []string
	profileDirs := map[string]string{}
	for _, name := range sortedKeys(c.Profiles) {
		p := c.Profiles[name]
		if !ValidName(name) {
			add("profiles.%s: invalid name (%s)", name, NameHelp)
		}
		if p.Default {
			defaults = append(defaults, name)
			if !p.IsEnabled() {
				add("profiles.%s: a disabled profile cannot be the default", name)
			}
		}
		if p.Shared {
			shared = append(shared, name)
			if !p.IsEnabled() {
				add("profiles.%s: a disabled profile cannot be shared", name)
			}
			if p.Default {
				add("profiles.%s: the shared profile always loads, so it cannot also be the default", name)
			}
			if len(p.Dirs) > 0 {
				add("profiles.%s: the shared profile always loads, so it cannot have dirs", name)
			}
		}
		if strings.ContainsRune(p.File, '/') {
			add("profiles.%s.file: must be a file name inside profiles_dir, not a path", name)
		}
		for _, d := range p.Dirs {
			if !filepath.IsAbs(d) {
				add("profiles.%s.dirs: %q must be absolute or start with ~", name, d)
			}
			if other, ok := profileDirs[d]; ok {
				add("profiles: dir %q is used by both %q and %q", d, other, name)
			}
			profileDirs[d] = name
		}
	}
	if len(defaults) > 1 {
		add("profiles: only one profile can be the default, found %s", strings.Join(defaults, ", "))
	}

	if len(shared) > 1 {
		add("profiles: only one profile can be shared, found %s", strings.Join(shared, ", "))
	}

	var fallbacks []string
	dotenvDirs := map[string]string{}
	for _, name := range sortedKeys(c.Dotenvs) {
		d := c.Dotenvs[name]
		if !ValidName(name) {
			add("dotenvs.%s: invalid name (%s)", name, NameHelp)
		}
		if d.Scope != ScopeTree && d.Scope != ScopeDir {
			add("dotenvs.%s.scope: %q must be %q or %q", name, d.Scope, ScopeTree, ScopeDir)
		}
		for _, f := range d.Files {
			if f == "" || strings.ContainsRune(f, '/') {
				add("dotenvs.%s.files: %q must be a plain file name", name, f)
			}
		}
		if len(d.Dirs) == 0 {
			fallbacks = append(fallbacks, name)
		}
		for _, dir := range d.Dirs {
			if !filepath.IsAbs(dir) {
				add("dotenvs.%s.dirs: %q must be absolute or start with ~", name, dir)
			}
			if other, ok := dotenvDirs[dir]; ok {
				add("dotenvs: dir %q is used by both %q and %q", dir, other, name)
			}
			dotenvDirs[dir] = name
		}
	}
	if len(fallbacks) > 1 {
		add("dotenvs: only one rule can omit dirs (the fallback), found %s", strings.Join(fallbacks, ", "))
	}
	return errs
}

// DefaultProfile returns the name of the default profile, or "".
func (c *Config) DefaultProfile() string {
	for name, p := range c.Profiles {
		if p.Default && p.IsEnabled() {
			return name
		}
	}
	return ""
}

// SharedProfile returns the name of the shared profile, or "".
func (c *Config) SharedProfile() string {
	for name, p := range c.Profiles {
		if p.Shared && p.IsEnabled() {
			return name
		}
	}
	return ""
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func joinErrs(errs []error) error {
	msgs := make([]string, len(errs))
	for i, e := range errs {
		msgs[i] = "  - " + e.Error()
	}
	return fmt.Errorf("invalid config:\n%s", strings.Join(msgs, "\n"))
}
