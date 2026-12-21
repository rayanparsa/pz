package config

import (
	"strings"
	"testing"
)

func TestParseDefaults(t *testing.T) {
	t.Setenv("PZ_HOME", "/tmp/pzhome")
	c, err := Parse([]byte("dotenvs:\n  everywhere: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Settings.ProfilesDir != "/tmp/pzhome/profiles" {
		t.Errorf("profiles_dir = %q", c.Settings.ProfilesDir)
	}
	d := c.Dotenvs["everywhere"]
	if d.Scope != ScopeTree || len(d.Files) != 1 || d.Files[0] != ".env" || !d.IsEnabled() {
		t.Errorf("dotenv defaults not applied: %+v", d)
	}
	if c.Settings.Prompt.Mode != PromptEnv {
		t.Errorf("prompt mode = %q", c.Settings.Prompt.Mode)
	}
}

func TestValidate(t *testing.T) {
	cases := map[string]string{
		"two defaults":     "profiles:\n  a: {default: true}\n  b: {default: true}\n",
		"disabled default": "profiles:\n  a: {default: true, enabled: false}\n",
		"dup dir":          "profiles:\n  a: {dirs: [/x]}\n  b: {dirs: [/x]}\n",
		"bad name":         "profiles:\n  Bad: {}\n",
		"two fallbacks":    "dotenvs:\n  a: {}\n  b: {}\n",
		"bad scope":        "dotenvs:\n  a: {scope: nope}\n",
		"unknown key":      "profiles:\n  a: {defualt: true}\n",
		"newer version":    "version: 99\n",
		"two shared":       "profiles:\n  a: {shared: true}\n  b: {shared: true}\n",
		"shared default":   "profiles:\n  a: {shared: true, default: true}\n",
		"shared dirs":      "profiles:\n  a: {shared: true, dirs: [/x]}\n",
		"bad startup":      "settings: {startup: ask}\n",
		"bad on_leave":     "settings: {on_leave: stay}\n",
		"relative trust":   "settings: {trusted_dirs: [work]}\n",
		"name ends in dot": "profiles:\n  a.: {}\n",
		"relative dir":     "profiles:\n  a: {dirs: [work]}\n",
	}
	for name, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestDotenvsDefault(t *testing.T) {
	for in, want := range map[string]int{"version: 1\n": 1, "": 1, "dotenvs: {}\n": 0} {
		c, err := Parse([]byte(in))
		if err != nil || len(c.Dotenvs) != want {
			t.Errorf("%q: %d rules, %v, want %d", in, len(c.Dotenvs), err, want)
		}
	}
}

func TestDirMatching(t *testing.T) {
	c, err := Parse([]byte(strings.Join([]string{
		"profiles:",
		"  acme: {dirs: [/w/acme]}",
		"  prod: {dirs: [/w/acme/prod]}",
		"  off: {enabled: false, dirs: [/w/off]}",
		"dotenvs:",
		"  all: {}",
		"  acme: {dirs: [/w/acme]}",
		"  tmp: {enabled: false, dirs: [/tmp]}",
	}, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/w/acme":         "acme",
		"/w/acme/api":     "acme",
		"/w/acme/prod/x":  "prod",
		"/w/acmex":        "",
		"/w/off":          "",
		"/somewhere/else": "",
	} {
		got, _ := c.ProfileForDir(path)
		if got != want {
			t.Errorf("ProfileForDir(%s) = %q, want %q", path, got, want)
		}
	}
	for path, want := range map[string]string{
		"/w/acme/api": "acme",
		"/home/me":    "all",
		"/tmp/x":      "",
	} {
		got, _, _ := c.DotenvForDir(path)
		if got != want {
			t.Errorf("DotenvForDir(%s) = %q, want %q", path, got, want)
		}
	}
}
