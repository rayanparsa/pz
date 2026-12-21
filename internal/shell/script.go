package shell

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/rayanparsa/pz/internal/state"
)

//go:embed scripts/init.zsh
var initZsh string

//go:embed scripts/init.bash
var initBash string

// Init is what the integration script needs to know.
type Init struct {
	Shell      string
	Bin        string   // path of the pz executable
	PromptMode string   // "env" or "ps1"
	Commands   []string // every command name; other words are profile names
	Completion string
}

// Script returns the code for `eval "$(pz init <shell>)"`.
func (i Init) Script() (string, error) {
	var s string
	switch i.Shell {
	case "zsh":
		s = initZsh
	case "bash":
		s = initBash
	default:
		return "", fmt.Errorf("unsupported shell %q (supported: %s)", i.Shell, strings.Join(Supported, ", "))
	}
	return strings.NewReplacer(
		"@PZ_BIN@", Quote(i.Bin),
		"@PZ_PROMPT_MODE@", Quote(i.PromptMode),
		"@PZ_COMMANDS@", strings.Join(i.Commands, "|"),
		"@PZ_COMPLETION@", strings.TrimRight(i.Completion, "\n"),
	).Replace(s), nil
}

// Script collects lines of shell code.
type Script struct{ lines []string }

// Add appends lines.
func (s *Script) Add(lines ...string) { s.lines = append(s.lines, lines...) }

// String returns the code.
func (s *Script) String() string {
	if len(s.lines) == 0 {
		return ""
	}
	return strings.Join(s.lines, "\n") + "\n"
}

// Hook adds the call of a profile's renamed unload function.
func (s *Script) Hook(profile string) {
	fn := HookName(profile)
	s.Add(fmt.Sprintf("if typeset -f %[1]s >/dev/null 2>&1; then %[1]s; unset -f %[1]s; fi", fn))
}

// Undo adds the code for u.
func (s *Script) Undo(u state.Undo) {
	for _, v := range u.Vars {
		if v.Value == nil {
			s.Add("unset " + v.Key)
		} else {
			s.Add(Export(v.Key, *v.Value))
		}
	}
	for _, d := range u.Defs {
		switch {
		case d.Def != nil:
			s.Add("eval " + Quote(d.Def.Code))
		case d.Kind == state.Alias:
			s.Add(fmt.Sprintf("unalias -- %s 2>/dev/null", Quote(d.Name)))
		default:
			s.Add(fmt.Sprintf("unset -f -- %s 2>/dev/null", Quote(d.Name)))
		}
	}
}

// Set exports name, or unsets it when value is empty.
func (s *Script) Set(name, value string) {
	if value == "" {
		s.Add("unset " + name)
	} else {
		s.Add(Export(name, value))
	}
}

// Defs stores the definitions record in its shell variable.
func (s *Script) Defs(d state.Defs) { s.Add("__pz_defs=" + Quote(d.Encode())) }

// Source adds a call that loads a profile file. mode is "", "quiet" or
// "reload".
func (s *Script) Source(name, file, mode string) {
	s.Add(strings.Join([]string{"_pz_source", Quote(name), Quote(file), Quote(mode), HookName(name)}, " "))
}

// HookName is the name a profile's pz_unload gets after loading, so stacked
// profiles do not overwrite each other's. Different profiles always get
// different names.
func HookName(profile string) string {
	return "__pz_unload_" + strings.NewReplacer("_", "__", "-", "_d", ".", "_p").Replace(profile)
}
