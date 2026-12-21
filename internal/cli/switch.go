package cli

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/rayanparsa/pz/internal/picker"
	"github.com/rayanparsa/pz/internal/profile"
	"github.com/rayanparsa/pz/internal/state"
	"github.com/rayanparsa/pz/internal/term"
)

const noSharedHelp = "Do not load the shared profile."

// The commands below change the calling shell. The shell function sends them
// to `pz __plan`, so running these directly means it is not installed.

func integrated(cmd *cobra.Command) *cobra.Command {
	cmd.RunE = func(c *cobra.Command, _ []string) error { return needsIntegration(c.Name()) }
	return cmd
}

func useCmd() *cobra.Command {
	c := integrated(&cobra.Command{
		Use:   "use [profile...]",
		Short: "Switch to a profile. Without a name, pick one.",
		Long: `Unloads the profiles you chose before, then loads the named ones in order.
The shared profile, if there is one, stays loaded under them.

While a profile you chose is loaded, folders do not switch profiles.`,
		Example: `pz use work          switch to work
pz work              the same
pz use work aws      load both, aws on top
pz use               pick from a list`,
		ValidArgsFunction: completeProfiles(false),
	})
	c.Flags().Bool("no-shared", false, noSharedHelp)
	return c
}

func addCmd() *cobra.Command {
	return integrated(&cobra.Command{
		Use:               "add <profile...>",
		Short:             "Load a profile on top of the loaded ones.",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: completeProfiles(false),
	})
}

func offCmd() *cobra.Command {
	return integrated(&cobra.Command{
		Use:               "off [profile...]",
		Aliases:           []string{"unload"},
		Short:             "Unload profiles, all of them by default.",
		Long:              "Puts back what the profiles changed. Stacked profiles can go in any order.",
		ValidArgsFunction: completeProfiles(true),
	})
}

func reloadCmd() *cobra.Command {
	return integrated(&cobra.Command{
		Use:               "reload [profile...]",
		Short:             "Load profiles again after editing them, all by default.",
		ValidArgsFunction: completeProfiles(true),
	})
}

// planCmd answers the shell function with code to run.
func planCmd() *cobra.Command {
	plan := &cobra.Command{Use: "__plan"}
	run := func(f func(s *session, args []string) error) func(*cobra.Command, []string) error {
		return func(_ *cobra.Command, args []string) error {
			s, err := newSession()
			if err != nil {
				return err
			}
			if err := s.readTable(); err != nil {
				return err
			}
			return f(s, args)
		}
	}
	var noShared, shortcut bool
	use := &cobra.Command{Use: "use", RunE: run(func(s *session, args []string) error {
		if shortcut {
			if _, err := profile.Find(s.cfg, args[0], currentShell()); errors.Is(err, profile.ErrNotFound) {
				return failed([]string{"pz ls", "pz --help"}, "no command or profile called %q", args[0])
			}
		}
		if len(args) == 0 {
			pre := s.cfg.DefaultProfile()
			if c := s.chosen(); len(c) > 0 {
				pre = c[0]
			}
			name, err := s.pick(pre)
			if errors.Is(err, picker.ErrCancelled) {
				term.Stderr.Info("nothing changed")
				return exitError(exitFailed)
			}
			if err != nil {
				return err
			}
			args = []string{name}
		}
		return s.use(args, false, !noShared)
	})}
	use.Flags().BoolVar(&noShared, "no-shared", false, noSharedHelp)
	use.Flags().BoolVar(&shortcut, "shortcut", false, "")
	plan.AddCommand(
		use,
		&cobra.Command{Use: "add", Args: cobra.MinimumNArgs(1), RunE: run(func(s *session, args []string) error { return s.use(args, true, true) })},
		&cobra.Command{Use: "off", RunE: run((*session).off)},
		&cobra.Command{Use: "reload", RunE: run((*session).reload)},
		&cobra.Command{Use: "cd", Args: cobra.NoArgs, RunE: run(func(s *session, _ []string) error { return s.cd() })},
	)
	return plan
}

func execCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "exec <profile...> -- <command> [args...]",
		Short: "Run one command with a profile, without changing this shell.",
		Long: `Loads the shared profile and the named ones in a new shell and runs the
command there. Your loaded profiles do not leak into it. The exit code is
the command's.`,
		Example:           "pz exec aws-prod -- terraform plan",
		ValidArgsFunction: completeProfiles(false),
		Args: func(cmd *cobra.Command, args []string) error {
			if n := cmd.ArgsLenAtDash(); n < 1 || n == len(args) {
				return errors.New("expected: pz exec <profile...> -- <command> [args...]")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			n := cmd.ArgsLenAtDash()
			return runWith(unique(args[:n]), args[n:])
		},
	}
}

func runWith(names, command []string) error {
	s, err := newSession()
	if err != nil {
		return err
	}
	if sh := s.cfg.SharedProfile(); sh != "" && !slices.Contains(names, sh) {
		names = append([]string{sh}, names...)
	}
	// .zsh files need zsh; everything else runs in bash.
	sh := "bash"
	files := make([]string, len(names))
	for i, n := range names {
		f, err := profile.Find(s.cfg, n, "zsh")
		if err != nil {
			if f, err = profile.Find(s.cfg, n, "bash"); err != nil {
				return &problem{title: err.Error(), try: []string{"pz ls"}}
			}
		}
		if strings.HasSuffix(f, ".zsh") {
			sh = "zsh"
		}
		files[i] = f
	}
	path, err := exec.LookPath(sh)
	if err != nil {
		return failed(nil, "%s is needed to load %s", sh, strings.Join(names, ", "))
	}
	for _, n := range slices.Backward(s.st.Profiles()) {
		s.st.Unload(n, s.env, nil, nil)
	}
	for i, n := range names { // so a shell started by the command knows them
		s.st.Layers = append(s.st.Layers, state.Layer{Name: n, File: files[i]})
	}
	s.st.Manual, s.st.Claimed, s.st.Prev = true, false, nil
	chosen := s.chosen()
	labels := make([]string, len(chosen))
	for i, n := range chosen {
		labels[i] = profile.Label(s.cfg, n)
	}
	s.env[state.Env] = s.st.Encode()
	s.env["PZ_PROFILE"] = strings.Join(chosen, "+")
	s.env["PZ_LABEL"] = strings.Join(labels, "+")
	env := make([]string, 0, len(s.env))
	for k, v := range s.env {
		env = append(env, k+"="+v)
	}
	argv := []string{sh}
	if sh == "zsh" {
		argv = append(argv, "-f")
	}
	const script = `while [ "$1" != -- ]; do . "$1" || exit $?; shift; done; shift; exec "$@"`
	argv = append(argv, "-c", script, "pz")
	argv = append(argv, files...)
	argv = append(append(argv, "--"), command...)
	return syscall.Exec(path, argv, env)
}

func currentCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "current",
		Short: "Print the loaded profiles, for prompts and scripts.",
		Long:  "Exits with 1 when none is loaded. $PZ_PROFILE has the same value.",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			p := os.Getenv("PZ_PROFILE")
			if asJSON {
				names := []string{}
				if p != "" {
					names = strings.Split(p, "+")
				}
				return term.JSON(map[string]any{"profiles": names, "label": os.Getenv("PZ_LABEL")})
			}
			if p == "" {
				return exitError(exitFailed)
			}
			_, err := os.Stdout.WriteString(p + "\n")
			return err
		},
	}
	jsonFlag(cmd, &asJSON)
	return cmd
}

func jsonFlag(cmd *cobra.Command, v *bool) {
	cmd.Flags().BoolVar(v, "json", false, "Print JSON instead of text.")
}
