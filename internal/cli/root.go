// Package cli wires the pz commands.
package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"

	"github.com/rayanparsa/pz/internal/config"
	"github.com/rayanparsa/pz/internal/shell"
	"github.com/rayanparsa/pz/internal/term"
)

// Version is set at build time with -ldflags "-X .../cli.Version=...".
// go install does not set it: then it is the module version.
var Version = ""

func init() {
	if Version == "" {
		info, _ := debug.ReadBuildInfo()
		Version = moduleVersion(info)
	}
	Version = strings.TrimPrefix(Version, "v")
}

func moduleVersion(info *debug.BuildInfo) string {
	if info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return info.Main.Version
}

// Exit codes.
const (
	exitFailed = 1
	exitUsage  = 64
)

// problem is an error with details and the commands that may fix it.
type problem struct {
	title  string
	detail []string
	try    []string
	usage  bool
}

func (p *problem) Error() string { return p.title }

// exitError passes on the exit code of a program pz ran.
type exitError int

func (e exitError) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

func failed(try []string, format string, a ...any) error {
	return &problem{title: fmt.Sprintf(format, a...), try: try}
}

// Execute runs the root command and returns the exit code.
func Execute() int {
	cmd, err := newRoot().ExecuteC()
	if err == nil {
		return 0
	}
	var code exitError
	if errors.As(err, &code) {
		return int(code)
	}
	if f := cmd.Flags().Lookup("json"); f != nil && f.Changed {
		_ = term.JSON(map[string]any{"ok": false, "error": err.Error()})
		return exitFailed
	}
	var p *problem
	if !errors.As(err, &p) {
		p = &problem{}
	}
	// A message can have several lines: the first is the title.
	lines := strings.Split(err.Error(), "\n")
	term.Stderr.Fail(lines[0], append(lines[1:], p.detail...), p.try)
	if p.usage {
		return exitUsage
	}
	return exitFailed
}

// Command groups of the menu.
const (
	groupSwitch = "switch"
	groupFiles  = "profiles"
	groupDotenv = "dotenv"
	groupTool   = "tool"
)

func newRoot() *cobra.Command {
	cobra.EnableCommandSorting = false // the menu follows the order below
	root := &cobra.Command{
		Use:           "pz",
		Short:         "Switch shell profiles in place: variables, aliases and functions.",
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			// The shell function sends profile names to "use" itself.
			return needsIntegration(args[0])
		},
		ValidArgsFunction: completeProfiles(false),
	}
	root.CompletionOptions.HiddenDefaultCmd = true
	root.SetVersionTemplate("pz {{.Version}}\n")
	root.AddGroup(
		&cobra.Group{ID: groupSwitch, Title: "switch"},
		&cobra.Group{ID: groupFiles, Title: "profiles"},
		&cobra.Group{ID: groupDotenv, Title: ".env"},
		&cobra.Group{ID: groupTool, Title: "tool"},
	)
	add := func(group string, cmds ...*cobra.Command) {
		for _, c := range cmds {
			c.GroupID = group
			root.AddCommand(c)
		}
	}
	add(groupSwitch, useCmd(), addCmd(), offCmd(), reloadCmd(), execCmd(), statusCmd(), currentCmd())
	add(groupFiles, lsCmd(), newCmd(), editCmd(), showCmd(), diffCmd(), pathCmd(), cpCmd(), mvCmd(), rmCmd())
	add(groupDotenv, allowCmd(), denyCmd())
	add(groupTool, initCmd(), configCmd(), linkCmd(), pushCmd(), pullCmd(), gitCmd())
	// Called by the shell integration. Not a stable interface.
	for _, c := range []*cobra.Command{planCmd(), snapshotCmd(), recordCmd(), hookCmd(), startupCmd(), promptCmd(), dumpenvCmd()} {
		c.Hidden = true
		root.AddCommand(c)
	}
	usageErrors(root)
	root.SetHelpFunc(help)
	root.SetHelpCommand(&cobra.Command{
		Use: "help [command]", Short: "Show help for a command.", Hidden: true,
		RunE: func(_ *cobra.Command, args []string) error {
			c, _, err := root.Find(args)
			if err != nil {
				return err
			}
			return c.Help()
		},
	})
	return root
}

// usageErrors marks bad flags and arguments as usage errors, everywhere.
func usageErrors(c *cobra.Command) {
	wrap := func(cmd *cobra.Command, err error) error {
		return &problem{title: err.Error(), try: []string{cmd.CommandPath() + " --help"}, usage: true}
	}
	c.SetFlagErrorFunc(wrap)
	if check := c.Args; check != nil {
		c.Args = func(cmd *cobra.Command, args []string) error {
			if err := check(cmd, args); err != nil {
				return wrap(cmd, err)
			}
			return nil
		}
	}
	for _, sub := range c.Commands() {
		usageErrors(sub)
	}
}

func loadConfig() (*config.Config, error) {
	c, err := config.Load()
	if err != nil {
		return nil, &problem{title: err.Error(), try: []string{"pz config edit"}}
	}
	return c, nil
}

// currentShell is the shell pz answers to: the integration sets PZ_SHELL.
func currentShell() string {
	for _, s := range []string{os.Getenv("PZ_SHELL"), filepath.Base(os.Getenv("SHELL"))} {
		if shell.Valid(s) {
			return s
		}
	}
	return "bash"
}

// cwd prefers $PWD (keeps symlinked paths as the user sees them).
func cwd() (string, error) {
	if p := os.Getenv("PWD"); filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}
	return os.Getwd()
}

func warn(format string, a ...any) { term.Stderr.Warn(fmt.Sprintf(format, a...)) }

func needsIntegration(name string) error {
	sh := currentShell()
	return &problem{
		title:  fmt.Sprintf("pz %s has to change this shell, and the shell integration is not loaded", name),
		detail: []string{fmt.Sprintf("Add this line to ~/.%src and open a new terminal:", sh), fmt.Sprintf(`eval "$(pz init %s)"`, sh)},
	}
}
