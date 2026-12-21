package dotenv

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rayanparsa/pz/internal/config"
)

func TestTrust(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PZ_HOME", filepath.Join(home, "pz"))
	repo, work := filepath.Join(home, "repo"), filepath.Join(home, "work")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(repo, ".env"), "A=1\n")
	write(filepath.Join(work, "app", ".env"), "A=1\n")
	if err := os.Symlink(repo, filepath.Join(work, "link")); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse([]byte("settings: {trusted_dirs: [" + work + "]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	read := func(dir string) *Content {
		t.Helper()
		c, err := (&Match{Dir: dir, Files: []string{filepath.Join(dir, ".env")}}).Read()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	expect := func(step, dir string, want bool) {
		t.Helper()
		if got := read(dir).Trusted(cfg); got != want {
			t.Errorf("%s: trusted = %v, want %v", step, got, want)
		}
	}
	expect("unknown", repo, false)
	expect("trusted dir", filepath.Join(work, "app"), true)
	expect("symlink out of a trusted dir", filepath.Join(work, "link"), false)
	if err := read(repo).Allow(); err != nil {
		t.Fatal(err)
	}
	expect("allowed", repo, true)
	write(filepath.Join(repo, ".env"), "A=2\n")
	expect("changed", repo, false)
	if err := read(repo).Allow(); err != nil {
		t.Fatal(err)
	}
	if err := read(repo).Deny(); err != nil {
		t.Fatal(err)
	}
	expect("denied", repo, false)
}

func TestAllowedKey(t *testing.T) {
	for _, k := range []string{"PATH", "path", "LD_PRELOAD", "DYLD_INSERT_LIBRARIES", "BASH_ENV", "PROMPT_COMMAND", "PS1", "PZ_STATE"} {
		if AllowedKey(k) {
			t.Errorf("AllowedKey(%s) = true", k)
		}
	}
	for _, k := range []string{"DATABASE_URL", "API_KEY", "PATHS", "MY_PATH", "HOMEPAGE"} {
		if !AllowedKey(k) {
			t.Errorf("AllowedKey(%s) = false", k)
		}
	}
}
