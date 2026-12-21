package shell

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/rayanparsa/pz/internal/state"
)

// UnloadHook is the function a profile can define to run on unload.
const UnloadHook = "pz_unload"

// internal names pz itself defines; they are never tracked.
func internal(name string) bool {
	return name == "pz" || name == UnloadHook ||
		strings.HasPrefix(name, "_pz_") || strings.HasPrefix(name, "__pz_")
}

// ParseState parses what the init script's _pz_state function prints: pz's
// own $__pz_defs, a NUL byte, then every alias and function.
//
// zsh prints NUL-terminated records "A\x1fname\x1fvalue" for aliases and
// "F\x1fname\x1fbody" for functions, read straight from $aliases and
// $functions (no subshells, so it stays fast with large setups).
//
// bash prints `alias -p`, a NUL byte, then `declare -f` of each function,
// each followed by a NUL byte.
func ParseState(shell string, data []byte) (state.Defs, state.Table, error) {
	raw, rest, ok := bytes.Cut(data, []byte{0})
	if !ok {
		return nil, nil, fmt.Errorf("no shell state on stdin")
	}
	defs := state.DecodeDefs(string(raw))
	switch shell {
	case "zsh":
		t, err := parseZsh(rest)
		return defs, t, err
	case "bash":
		return defs, parseBash(rest), nil
	}
	return nil, nil, fmt.Errorf("unsupported shell %q", shell)
}

func parseZsh(data []byte) (state.Table, error) {
	t := state.Table{}
	for _, rec := range bytes.Split(data, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		parts := strings.SplitN(string(rec), "\x1f", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("malformed zsh state record")
		}
		kind, name, val := parts[0], parts[1], parts[2]
		if internal(name) {
			continue
		}
		switch kind {
		case "A":
			add(t, state.Alias, name, "alias -- "+Quote(name+"="+val))
		case "F":
			add(t, state.Func, name, fmt.Sprintf("function %s {\n%s\n}", Quote(name), val))
		default:
			return nil, fmt.Errorf("unknown zsh state kind %q", kind)
		}
	}
	return t, nil
}

func parseBash(data []byte) state.Table {
	t := state.Table{}
	aliases, funcs, _ := strings.Cut(string(data), "\x00")

	// alias -p prints one `alias name='value'` per entry; a value with a
	// newline continues on the following lines.
	var cur []string
	flush := func() {
		code := strings.Join(cur, "\n")
		name, _, ok := strings.Cut(strings.TrimPrefix(code, "alias "), "=")
		if ok && !internal(name) {
			add(t, state.Alias, name, code)
		}
		cur = nil
	}
	for _, line := range strings.Split(aliases, "\n") {
		if strings.HasPrefix(line, "alias ") {
			flush()
		}
		if line != "" || len(cur) > 0 {
			cur = append(cur, line)
		}
	}
	flush()

	// Each record is one function as declare -f prints it, starting with a
	// "name () " line. Bodies are kept as is: a heredoc in one may contain
	// anything, including "}" at column 0.
	for _, rec := range strings.Split(funcs, "\x00") {
		code := strings.TrimRight(rec, "\n")
		header, _, _ := strings.Cut(code, "\n")
		name, ok := strings.CutSuffix(strings.TrimRight(header, " "), " ()")
		if ok && !internal(name) {
			add(t, state.Func, name, code)
		}
	}
	return t
}

func add(t state.Table, k state.Kind, name, code string) {
	t[state.Key(k, name)] = state.Def{Kind: k, Name: name, Code: code}
}
