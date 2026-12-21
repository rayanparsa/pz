package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/rayanparsa/pz/internal/config"
	"github.com/rayanparsa/pz/internal/term"
)

const profileTemplate = `# pz profile: %[1]s
#
# Sourced into your shell by "pz %[1]s". pz records what changes (exported
# variables, aliases, functions) and undoes it on "pz off".
#
# Use "export" for variables: "local", "declare" and "typeset" without -g
# disappear after loading.

# export AWS_PROFILE=%[1]s
# export PATH="$HOME/%[1]s/bin:$PATH"
# alias k=kubectl

# Optional: undo what pz can not see (files, shell options, agents).
# pz_unload() {
#   ssh-agent -k >/dev/null
# }
`

func openEditor(path string) error {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	e := exec.Command("sh", "-c", editor+` "$1"`, "pz-edit", path)
	e.Stdin, e.Stdout, e.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := e.Run(); err != nil {
		return fmt.Errorf("editor %q: %w", editor, err)
	}
	return nil
}

// newPath returns the file a new profile gets. It fails if name is invalid
// or taken, by a file for any shell.
func newPath(c *config.Config, name, ext string) (string, error) {
	if !config.ValidName(name) {
		return "", failed(nil, "%q is not a valid profile name: %s", name, config.NameHelp)
	}
	file := name + ext
	if p, ok := c.Profiles[name]; ok && p.File != "" {
		file = p.File
	}
	for _, f := range []string{file, name + ".sh", name + ".zsh", name + ".bash"} {
		if _, err := os.Lstat(filepath.Join(c.Settings.ProfilesDir, f)); err == nil {
			return "", failed([]string{"pz edit " + name}, "profile %q already exists", name)
		}
	}
	return filepath.Join(c.Settings.ProfilesDir, file), nil
}

// create writes a new file, never over an existing one. Profiles often hold
// secrets, so only the owner can read them.
func create(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func newCmd() *cobra.Command {
	var noEdit bool
	cmd := &cobra.Command{
		Use:   "new <profile>",
		Short: "Create a profile and open it in your editor.",
		Long:  "A name that ends in .local stays on this machine: git sync skips it.",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			c, err := loadConfig()
			if err != nil {
				return err
			}
			path, err := newPath(c, args[0], ".sh")
			if err != nil {
				return err
			}
			if err := create(path, fmt.Appendf(nil, profileTemplate, args[0])); err != nil {
				return err
			}
			if !noEdit {
				if err := openEditor(path); err != nil {
					warn("%v", err)
				}
			}
			term.Stdout.Success("created "+args[0], term.Path(path))
			term.Stdout.Next("pz "+args[0], "pz edit "+args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&noEdit, "no-edit", false, "Do not open the editor.")
	return cmd
}

func editCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "edit <profile>",
		Short:             "Open a profile in your editor.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeProfiles(false),
		RunE: func(_ *cobra.Command, args []string) error {
			s, path, err := findProfile(args[0])
			if err != nil {
				return err
			}
			if err := openEditor(path); err != nil {
				return err
			}
			if s.st.Find(args[0]) != nil {
				term.Stdout.Info(args[0] + " is loaded here with the old content")
				term.Stdout.Next("pz reload " + args[0])
			}
			return nil
		},
	}
}

// configNote says when config.yaml still has settings under an old name.
func configNote(c *config.Config, name string) {
	if _, ok := c.Profiles[name]; ok {
		term.Stdout.Info(fmt.Sprintf("config.yaml still has settings for %q", name))
		term.Stdout.Next("pz config edit")
	}
}

func cpCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "cp <profile> <new>",
		Short:             "Copy a profile's file.",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeProfiles(false),
		RunE: func(_ *cobra.Command, args []string) error {
			s, from, err := findProfile(args[0])
			if err != nil {
				return err
			}
			to, err := newPath(s.cfg, args[1], filepath.Ext(from))
			if err != nil {
				return err
			}
			body, err := os.ReadFile(from)
			if err != nil {
				return err
			}
			if err := create(to, body); err != nil {
				return err
			}
			term.Stdout.Success("copied "+args[0]+" to "+args[1], term.Path(to))
			return nil
		},
	}
}

func mvCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "mv <profile> <new>",
		Aliases:           []string{"rename"},
		Short:             "Rename a profile.",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeProfiles(false),
		RunE: func(_ *cobra.Command, args []string) error {
			s, from, err := findProfile(args[0])
			if err != nil {
				return err
			}
			if s.st.Find(args[0]) != nil {
				return failed([]string{"pz off " + args[0]}, "%s is loaded in this shell", args[0])
			}
			to, err := newPath(s.cfg, args[1], filepath.Ext(from))
			if err != nil {
				return err
			}
			if err := os.Rename(from, to); err != nil {
				return err
			}
			term.Stdout.Success("renamed "+args[0]+" to "+args[1], term.Path(to))
			configNote(s.cfg, args[0])
			return nil
		},
	}
}

func rmCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:               "rm <profile...>",
		Short:             "Delete profiles. Asks first.",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: completeProfiles(false),
		RunE: func(_ *cobra.Command, args []string) error {
			for _, n := range unique(args) {
				s, path, err := findProfile(n)
				if err != nil {
					return err
				}
				if s.st.Find(n) != nil {
					return failed([]string{"pz off " + n}, "%s is loaded in this shell", n)
				}
				if !yes {
					if !isatty.IsTerminal(os.Stdin.Fd()) {
						return errors.New("pass --yes to confirm")
					}
					if !term.Ask("Delete " + term.Path(path) + "?") {
						term.Stdout.Info("kept " + n)
						continue
					}
				}
				if err := os.Remove(path); err != nil {
					return err
				}
				term.Stdout.Success("deleted " + n)
				configNote(s.cfg, n)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Do not ask for confirmation.")
	return cmd
}
