package cli

// Commands in this file are called by the shell integration scripts. They
// are hidden and are not part of pz's stable interface.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/rayanparsa/pz/internal/config"
	"github.com/rayanparsa/pz/internal/shell"
	"github.com/rayanparsa/pz/internal/state"
	"github.com/rayanparsa/pz/internal/term"
)

// snapshot is a shell just before a profile is sourced.
type snapshot struct {
	Env   map[string]string `json:"env"`
	Table state.Table       `json:"table"`
}

func (s snapshot) write() (string, error) {
	f, err := os.CreateTemp("", "pz-snap-*.json") // created 0600
	if err != nil {
		return "", err
	}
	err = json.NewEncoder(f).Encode(s)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// takeSnapshot reads and deletes a snapshot file.
func takeSnapshot(path string) (s snapshot, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	_ = os.Remove(path)
	return s, json.Unmarshal(data, &s)
}

// __snapshot: saves the shell on stdin and the environment, prints the path.
func snapshotCmd() *cobra.Command {
	return &cobra.Command{
		Use: "__snapshot", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				return err
			}
			_, table, err := shell.ParseState(currentShell(), data)
			if err != nil {
				return err
			}
			p, err := snapshot{state.EnvMap(os.Environ()), table}.write()
			if err != nil {
				return err
			}
			fmt.Println(p)
			return nil
		},
	}
}

// __record: compares the shell with the snapshot and adds the difference to
// the state as a new layer.
func recordCmd() *cobra.Command {
	var name, file, snap, mode string
	var status int
	cmd := &cobra.Command{
		Use: "__record", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			before, err := takeSnapshot(snap)
			if err != nil {
				return fmt.Errorf("reading the snapshot: %w", err)
			}
			s, err := newSession()
			if err != nil {
				return err
			}
			if err := s.readTable(); err != nil {
				return err
			}
			l := state.Layer{Name: name, File: file, Vars: state.DiffEnv(before.Env, s.env)}
			changes := state.DiffDefs(before.Table, s.table)
			for _, c := range changes {
				if c.After == "" {
					continue
				}
				if c.Kind == state.Alias {
					l.Aliases = append(l.Aliases, c.Name)
				} else {
					l.Funcs = append(l.Funcs, c.Name)
				}
			}
			s.st.Layers = append(s.st.Layers, l)
			if len(changes) > 0 {
				s.defs[name] = changes
			}
			if status != 0 {
				warn("%s ended with status %d, it may be loaded only in part", name, status)
			}
			if mode == "" {
				s.say(name, summary(l))
			}
			return s.finish()
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "")
	f.StringVar(&file, "file", "", "")
	f.StringVar(&snap, "snapshot", "", "")
	f.StringVar(&mode, "mode", "", "")
	f.IntVar(&status, "status", 0, "")
	return cmd
}

// __hook: runs on every folder change.
func hookCmd() *cobra.Command {
	var recheck bool
	cmd := &cobra.Command{
		Use: "__hook", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, err := newSession()
			if err != nil {
				return err
			}
			return s.hook(recheck)
		},
	}
	cmd.Flags().BoolVar(&recheck, "recheck", false, "")
	return cmd
}

// __startup: runs once in every new shell.
func startupCmd() *cobra.Command {
	return &cobra.Command{
		Use: "__startup", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, err := newSession()
			if err != nil {
				return err
			}
			return s.startup(person())
		},
	}
}

// person reports whether someone is there to answer: there is a terminal,
// and VS Code is not just starting a shell to read its environment.
func person() bool {
	if !term.Stderr.IsTerminal() || os.Getenv("VSCODE_RESOLVING_ENVIRONMENT") != "" {
		return false
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	_ = tty.Close()
	return true
}

// __prompt: the text in front of PS1.
func promptCmd() *cobra.Command {
	return &cobra.Command{
		Use: "__prompt", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			name := os.Getenv("PZ_PROFILE")
			if name == "" {
				return nil
			}
			format := config.DefaultPromptFormat
			if c, err := config.Load(); err == nil {
				format = c.Settings.Prompt.Format
			}
			label := os.Getenv("PZ_LABEL")
			if label == "" {
				label = name
			}
			fmt.Print(strings.NewReplacer("{label}", label, "{name}", name).Replace(format))
			return nil
		},
	}
}

// __dumpenv: the environment as JSON, for `pz diff`.
func dumpenvCmd() *cobra.Command {
	return &cobra.Command{
		Use: "__dumpenv", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			data, err := json.Marshal(state.EnvMap(os.Environ()))
			if err != nil {
				return errors.New("could not read the environment")
			}
			return os.WriteFile(args[0], data, 0o600)
		},
	}
}
