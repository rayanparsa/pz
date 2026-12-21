package dotenv

import (
	"os"
	"path/filepath"

	"github.com/rayanparsa/pz/internal/config"
)

// Match is the dotenv that applies at a directory.
type Match struct {
	Rule  string   // rule name
	Dir   string   // directory holding the files
	Files []string // existing files, in load order (absolute paths)
}

// Find returns the dotenv files that apply at cwd, or nil when none do.
func Find(c *config.Config, cwd string) *Match {
	name, root, ok := c.DotenvForDir(cwd)
	if !ok {
		return nil
	}
	rule := c.Dotenvs[name]

	dirs := []string{cwd}
	if rule.Scope == config.ScopeTree {
		dirs = ancestors(cwd, root)
	}
	for _, dir := range dirs {
		var files []string
		for _, f := range rule.Files {
			p := filepath.Join(dir, f)
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				files = append(files, p)
			}
		}
		if len(files) > 0 {
			return &Match{Rule: name, Dir: dir, Files: files}
		}
	}
	return nil
}

// ancestors returns cwd and its parents, nearest first, stopping at root
// (inclusive). With root == "" it stops at $HOME when cwd is inside it,
// otherwise at the filesystem root.
func ancestors(cwd, root string) []string {
	if root == "" {
		root = "/"
		if home, err := os.UserHomeDir(); err == nil && inside(cwd, home) {
			root = home
		}
	}
	out := []string{cwd}
	for dir := cwd; dir != "/" && inside(filepath.Dir(dir), root); {
		dir = filepath.Dir(dir)
		out = append(out, dir)
	}
	return out
}

func inside(path, dir string) bool {
	return config.Under(path, dir) || config.Under(config.Real(path), config.Real(dir))
}
