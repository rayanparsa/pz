package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/rayanparsa/pz/internal/config"
	"github.com/rayanparsa/pz/internal/gitsync"
	"github.com/rayanparsa/pz/internal/profile"
	"github.com/rayanparsa/pz/internal/state"
	"github.com/rayanparsa/pz/internal/term"
)

func completeProfiles(loaded bool) cobra.CompletionFunc {
	return func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		c, err := config.Load()
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		infos, err := profile.List(c, currentShell())
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		st, _ := state.Load()
		var out []string
		for _, i := range infos {
			if !i.Enabled || i.Path == "" || loaded && st.Find(i.Name) == nil {
				continue
			}
			out = append(out, cobra.CompletionWithDesc(i.Name, i.Config.Description))
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

func lsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List profiles.",
		Args:    cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, err := newSession()
			if err != nil {
				return err
			}
			infos, err := profile.List(s.cfg, currentShell())
			if err != nil {
				return err
			}
			if asJSON {
				return term.JSON(profilesJSON(s, infos))
			}
			o := term.Stdout
			o.Gap()
			if len(infos) == 0 {
				o.Info("no profiles in " + term.Path(s.cfg.Settings.ProfilesDir) + " yet")
				o.Next("pz new <name>")
				o.Gap()
				return nil
			}
			var rows [][]string
			loaded := 0
			for _, i := range infos {
				dot, name := o.Dim("○"), i.Name
				if s.st.Find(i.Name) != nil {
					dot, name = o.Green("●"), o.Bold(name)
					loaded++
				}
				var tags []string
				if i.Config.Default {
					tags = append(tags, o.Cyan("default"))
				}
				if i.Config.Shared {
					tags = append(tags, o.Cyan("shared"))
				}
				if !i.Enabled {
					tags = append(tags, o.Dim("disabled"))
				} else if i.Path == "" {
					tags = append(tags, o.Red("file missing"))
				}
				dirs := make([]string, len(i.Config.Dirs))
				for j, d := range i.Config.Dirs {
					dirs[j] = term.Path(d)
				}
				rows = append(rows, []string{dot, name, strings.Join(tags, " "), i.Config.Description, o.Dim(strings.Join(dirs, ", "))})
			}
			o.Grid("", rows)
			o.Summary(append([]string{fmt.Sprintf("%d of %d loaded", loaded, len(infos)), "in " + term.Path(s.cfg.Settings.ProfilesDir)}, gitStatus()...)...)
			o.Gap()
			return nil
		},
	}
	jsonFlag(cmd, &asJSON)
	return cmd
}

type profileJSON struct {
	Name        string   `json:"name"`
	Path        string   `json:"path,omitempty"`
	Description string   `json:"description,omitempty"`
	Dirs        []string `json:"dirs,omitempty"`
	Loaded      bool     `json:"loaded"`
	Enabled     bool     `json:"enabled"`
	Default     bool     `json:"default"`
	Shared      bool     `json:"shared"`
}

func profilesJSON(s *session, infos []profile.Info) []profileJSON {
	out := []profileJSON{}
	for _, i := range infos {
		out = append(out, profileJSON{i.Name, i.Path, i.Config.Description, i.Config.Dirs,
			s.st.Find(i.Name) != nil, i.Enabled, i.Config.Default, i.Config.Shared})
	}
	return out
}

// gitStatus is the state of the synced repo as a summary part, if any.
func gitStatus() []string {
	home, err := config.Home()
	if err != nil {
		return nil
	}
	r := gitsync.Repo{Dir: home}
	if !r.IsRepo() {
		return nil
	}
	st, err := r.Status()
	if err != nil {
		return nil
	}
	return []string{"git: " + st.String()}
}

func statusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show what is loaded in this shell and what it changed.",
		Long:  "Values that look like secrets are masked.",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, err := newSession()
			if err != nil {
				return err
			}
			if asJSON {
				return statusJSON(s)
			}
			o := term.Stdout
			o.Gap()
			if len(s.st.Layers) == 0 {
				o.Info("nothing is loaded in this shell")
				o.Next("pz ls", "pz use")
				o.Gap()
				return nil
			}
			for i, l := range s.st.Layers {
				if i > 0 {
					_, _ = fmt.Println()
				}
				from := l.File
				if l.IsDotenv() {
					from = l.Dir
				}
				o.Line(o.Green("●") + " " + o.Bold(l.Name) + "  " + o.Dim(term.Path(from)))
				printVars(l.Vars)
				if len(l.Aliases) > 0 {
					o.Line("    " + o.Dim("aliases   ") + strings.Join(l.Aliases, ", "))
				}
				if len(l.Funcs) > 0 {
					o.Line("    " + o.Dim("functions ") + strings.Join(l.Funcs, ", "))
				}
			}
			why := "loaded by default"
			if s.st.Manual {
				why = "chosen by you, folders do not switch it"
			} else if s.st.Claimed {
				why = "loaded for " + term.Path(s.st.Claim)
			}
			if len(s.chosen()) > 0 {
				o.Summary(strings.Join(s.chosen(), "+") + ": " + why)
			}
			o.Gap()
			return nil
		},
	}
	jsonFlag(cmd, &asJSON)
	return cmd
}

func statusJSON(s *session) error {
	type change struct {
		Name   string `json:"name"`
		Change string `json:"change"`
		Value  string `json:"value,omitempty"`
	}
	type layer struct {
		Name      string   `json:"name"`
		File      string   `json:"file,omitempty"`
		Dir       string   `json:"dir,omitempty"`
		Vars      []change `json:"vars"`
		Aliases   []string `json:"aliases,omitempty"`
		Functions []string `json:"functions,omitempty"`
	}
	layers := []layer{}
	for _, l := range s.st.Layers {
		vars := []change{}
		for _, v := range l.Vars {
			c := change{Name: v.Key, Change: "changed"}
			switch {
			case v.New == nil:
				c.Change = "removed"
			case v.Old == nil:
				c.Change = "added"
			}
			if v.New != nil {
				c.Value = display(v.Key, *v.New)
			}
			vars = append(vars, c)
		}
		layers = append(layers, layer{l.Name, l.File, l.Dir, vars, l.Aliases, l.Funcs})
	}
	return term.JSON(map[string]any{"layers": layers, "manual": s.st.Manual, "folder": s.st.Claim})
}

// printVars prints changes as + added, ~ changed, - removed.
func printVars(vars []state.VarChange) {
	o := term.Stdout
	for _, v := range vars {
		switch {
		case v.New == nil:
			o.Line("  " + o.Red("-") + " " + v.Key)
		case v.Old == nil:
			o.Line("  " + o.Green("+") + " " + v.Key + o.Dim("=") + display(v.Key, *v.New))
		case state.IsList(v.Key):
			line := "  " + o.Yellow("~") + " " + v.Key
			for _, e := range state.AddedEntries(v.Old, v.New) {
				line += "  " + o.Green("+"+e)
			}
			for _, e := range state.AddedEntries(v.New, v.Old) {
				line += "  " + o.Red("-"+e)
			}
			o.Line(line)
		default:
			o.Line("  " + o.Yellow("~") + " " + v.Key + o.Dim("=") + display(v.Key, *v.New) + "  " + o.Dim("was "+display(v.Key, *v.Old)))
		}
	}
}

// secretKey matches names whose values should not be shown on screen;
// secretURL matches a password inside a URL.
var (
	secretKey = regexp.MustCompile(`(?i)(KEY|TOKEN|SECRET|PASS|PASSWORD|PASSWD|CREDENTIAL|PRIVATE)`)
	secretURL = regexp.MustCompile(`(://[^/:@\s]*:)[^@\s]+@`)
)

// display formats a value for the screen. Long secrets keep a short prefix,
// so you can tell keys apart; shorter ones are hidden entirely.
func display(key, value string) string {
	if secretKey.MatchString(key) {
		if r := []rune(value); len(r) >= 20 {
			return string(r[:7]) + "****"
		}
		return "****"
	}
	value = secretURL.ReplaceAllString(value, "${1}****@")
	r := []rune(strings.ReplaceAll(value, "\n", `\n`))
	if len(r) > 60 {
		return string(r[:57]) + "..."
	}
	return string(r)
}

func findProfile(name string) (*session, string, error) {
	s, err := newSession()
	if err != nil {
		return nil, "", err
	}
	path, err := s.file(name)
	return s, path, err
}

func showCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "show <profile>",
		Aliases:           []string{"cat"},
		Short:             "Print a profile's file.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeProfiles(false),
		RunE: func(_ *cobra.Command, args []string) error {
			_, path, err := findProfile(args[0])
			if err != nil {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			_, err = os.Stdout.Write(b)
			return err
		},
	}
}

func pathCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "path <profile>",
		Short:             "Print the path of a profile's file.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeProfiles(false),
		RunE: func(_ *cobra.Command, args []string) error {
			_, path, err := findProfile(args[0])
			if err != nil {
				return err
			}
			fmt.Println(path)
			return nil
		},
	}
}

func diffCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "diff <profile>",
		Short: "Preview which variables a profile would change.",
		Long: `Runs the profile in a throwaway shell and compares the variables with this
one. Commands in the profile really run there.`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeProfiles(false),
		RunE: func(_ *cobra.Command, args []string) error {
			s, path, err := findProfile(args[0])
			if err != nil {
				return err
			}
			s.st.Unload(args[0], s.env, nil, nil) // compare with a shell that does not have it
			env := make([]string, 0, len(s.env))
			for k, v := range s.env {
				env = append(env, k+"="+v)
			}
			f, err := os.CreateTemp("", "pz-diff-*.json")
			if err != nil {
				return err
			}
			_ = f.Close()
			defer func() { _ = os.Remove(f.Name()) }()
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			argv := []string{"--noprofile", "--norc"}
			if currentShell() == "zsh" {
				argv = []string{"-f"}
			}
			argv = append(argv, "-c", `. "$1" >/dev/null </dev/null; "$2" __dumpenv "$3"`, "pz", path, exe, f.Name())
			c := exec.Command(currentShell(), argv...)
			c.Env, c.Stderr = env, os.Stderr
			if err := c.Run(); err != nil {
				return fmt.Errorf("running %s: %w", term.Path(path), err)
			}
			data, err := os.ReadFile(f.Name())
			if err != nil {
				return err
			}
			after := map[string]string{}
			if err := json.Unmarshal(data, &after); err != nil {
				return fmt.Errorf("%s ended the shell before pz could read it", term.Path(path))
			}
			vars := state.DiffEnv(s.env, after)
			o := term.Stdout
			o.Gap()
			if len(vars) == 0 {
				o.Info(args[0] + " changes no variables")
			} else {
				o.Header(args[0], term.Path(path))
				printVars(vars)
			}
			o.Gap()
			return nil
		},
	}
}
