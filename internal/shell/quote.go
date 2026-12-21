// Package shell produces the shell code that pz hands to bash and zsh, and
// reads back what those shells hold.
package shell

import (
	"fmt"
	"slices"
	"strings"
)

// Supported shells.
var Supported = []string{"bash", "zsh"}

// Valid reports whether s is a supported shell name.
func Valid(s string) bool { return slices.Contains(Supported, s) }

// Quote returns s as a single-quoted word, safe in bash and zsh.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Export returns `export NAME='value'`.
func Export(name, value string) string {
	return fmt.Sprintf("export %s=%s", name, Quote(value))
}
