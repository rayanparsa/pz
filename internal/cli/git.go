package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/rayanparsa/pz/internal/config"
	"github.com/rayanparsa/pz/internal/gitsync"
	"github.com/rayanparsa/pz/internal/state"
	"github.com/rayanparsa/pz/internal/term"
)

func linkCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "link <git-url>",
		Short: "Sync ~/.pz with a private git repo.",
		Long: `The first machine commits its profiles and config and pushes them to an
empty repo. On a machine without profiles, the repo is checked out.

Profiles often hold secrets, so use a private repo. Profiles called
<name>.local and your .env approvals stay on this machine.`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error { return link(args[0]) },
	}
}

// syncDir returns the pz home. Profiles kept elsewhere can not be synced.
func syncDir() (string, error) {
	home, err := config.Home()
	if err != nil {
		return "", err
	}
	c, err := loadConfig()
	if err != nil {
		return "", err
	}
	if !config.Under(c.Settings.ProfilesDir, home) {
		return "", failed([]string{"pz config edit"}, "git sync covers %s, but profiles_dir is %s", term.Path(home), term.Path(c.Settings.ProfilesDir))
	}
	return home, os.MkdirAll(home, 0o700)
}

// ensureIgnore adds the missing lines to .gitignore.
func ensureIgnore(home string) error {
	p := filepath.Join(home, ".gitignore")
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	have := strings.Split(string(b), "\n")
	out := string(b)
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	for _, l := range strings.Fields(gitsync.GitIgnore) {
		if !slices.Contains(have, l) {
			out += l + "\n"
		}
	}
	if out == string(b) {
		return nil
	}
	return os.WriteFile(p, []byte(out), 0o600)
}

// fixPerms makes profiles readable by the owner only: git drops modes.
func fixPerms(home string) error {
	files, err := filepath.Glob(filepath.Join(home, "profiles", "*"))
	if err != nil {
		return err
	}
	for _, f := range files {
		if st, err := os.Lstat(f); err == nil && st.Mode().IsRegular() {
			if err := os.Chmod(f, 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

func link(url string) error {
	home, err := syncDir()
	if err != nil {
		return err
	}
	r := gitsync.Repo{Dir: home}
	if !r.IsRepo() {
		if _, err := r.Output("init", "-q"); err != nil {
			return err
		}
		if _, err := r.Output("symbolic-ref", "HEAD", "refs/heads/main"); err != nil {
			return err
		}
	}
	// Look for local work before writing anything here.
	entries, err := os.ReadDir(home)
	if err != nil {
		return err
	}
	fresh := !r.HasCommits() && !slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		if e.Name() == "profiles" {
			files, err := os.ReadDir(filepath.Join(home, "profiles"))
			return err != nil || len(files) > 0
		}
		return e.Name() != ".git" && e.Name() != ".gitignore" && e.Name() != "allowed"
	})
	if err := r.SetRemote(url); err != nil {
		return err
	}
	branch, err := r.RemoteBranch()
	if err != nil {
		return err
	}
	if fresh && branch != "" { // a new machine: take the remote
		if err := r.Run("fetch", "-q", "origin", branch); err != nil {
			return err
		}
		if err := r.Run("checkout", "-q", "-f", "-B", branch, "--track", "origin/"+branch); err != nil {
			return err
		}
		if err := ensureIgnore(home); err != nil {
			return err
		}
		if err := fixPerms(home); err != nil {
			return err
		}
		term.Stdout.Success("linked, and your profiles are here", url)
		term.Stdout.Next("pz ls")
		return nil
	}
	if err := ensureIgnore(home); err != nil {
		return err
	}
	if branch == "" { // an empty remote: publish what we have
		if _, err := r.CommitAll("Add pz profiles"); err != nil {
			return err
		}
		if err := r.Run("push", "-q", "-u", "origin", "HEAD"); err != nil {
			return err
		}
		term.Stdout.Success("linked, and your profiles are pushed", url)
		term.Stderr.Warn("profiles often hold secrets, make sure this repo is private")
		return nil
	}
	if err := r.Run("fetch", "-q", "origin", branch); err != nil {
		return err
	}
	remote := "origin/" + branch
	if r.HasCommits() && (isAncestor(r, remote, "HEAD") || isAncestor(r, "HEAD", remote)) {
		if _, err := r.Output("branch", "--set-upstream-to="+remote); err != nil {
			return err
		}
		term.Stdout.Success("linked", url)
		term.Stdout.Next("pz pull", "pz push")
		return nil
	}
	if _, err := r.CommitAll("Add pz profiles"); err != nil {
		return err
	}
	return failed([]string{"pz git pull --no-rebase --allow-unrelated-histories origin " + branch, "pz push"},
		"the repo already has profiles, and so does this machine: merge them, then push")
}

func isAncestor(r gitsync.Repo, a, b string) bool {
	_, err := r.Output("merge-base", "--is-ancestor", a, b)
	return err == nil
}

// linkedRepo returns the repo, or an error telling the user to link first.
func linkedRepo() (gitsync.Repo, error) {
	home, err := syncDir()
	r := gitsync.Repo{Dir: home}
	if err != nil {
		return r, err
	}
	if !r.IsRepo() || r.Remote() == "" {
		return r, failed([]string{"pz link <git-url>"}, "~/.pz is not linked to a git repo yet")
	}
	return r, ensureIgnore(home)
}

func pushCmd() *cobra.Command {
	var message string
	cmd := &cobra.Command{
		Use:   "push",
		Short: "Commit profile and config changes and push them.",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			r, err := linkedRepo()
			if err != nil {
				return err
			}
			committed, err := r.CommitAll(message)
			if err != nil {
				return err
			}
			args := []string{"push", "-q"}
			if !r.HasUpstream() {
				args = append(args, "-u", "origin", "HEAD")
			}
			if err := r.Run(args...); err != nil {
				return &problem{title: err.Error(), try: []string{"pz pull"}}
			}
			if committed {
				term.Stdout.Success("committed and pushed")
			} else {
				term.Stdout.Success("pushed, there was nothing new to commit")
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&message, "message", "m", "Update pz profiles", "Commit message.")
	return cmd
}

func pullCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "pull",
		Short: "Get profile and config changes from the repo.",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			r, err := linkedRepo()
			if err != nil {
				return err
			}
			if !r.HasUpstream() {
				branch, err := r.RemoteBranch()
				if err != nil {
					return err
				}
				if branch == "" {
					return failed([]string{"pz push"}, "the repo is empty, there is nothing to pull")
				}
				if err := r.Run("fetch", "-q", "origin", branch); err != nil {
					return err
				}
				if _, err := r.Output("branch", "--set-upstream-to=origin/"+branch); err != nil {
					return err
				}
			}
			before, _ := r.Output("rev-parse", "HEAD")
			if err := r.Run("pull", "-q", "--rebase", "--autostash"); err != nil {
				return &problem{title: err.Error(), try: []string{"pz git status"}}
			}
			if err := fixPerms(r.Dir); err != nil {
				return err
			}
			after, _ := r.Output("rev-parse", "HEAD")
			if before == after {
				term.Stdout.Success("already up to date")
				return nil
			}
			term.Stdout.Success("pulled")
			if before == "" {
				return nil
			}
			changed, _ := r.Output("diff", "--name-only", before, after)
			files := strings.Split(changed, "\n")
			var next []string
			if st, err := state.Load(); err == nil {
				for _, l := range st.Layers {
					if !l.IsDotenv() && slices.Contains(files, "profiles/"+filepath.Base(l.File)) {
						next = append(next, "pz reload "+l.Name)
					}
				}
			}
			term.Stdout.Next(next...)
			return nil
		},
	}
}

func gitCmd() *cobra.Command {
	return &cobra.Command{
		Use:                "git [args...]",
		Short:              "Run any git command in ~/.pz.",
		Example:            "pz git status\npz git log --oneline",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
				return cmd.Help()
			}
			home, err := config.Home()
			if err != nil {
				return err
			}
			if !(gitsync.Repo{Dir: home}).IsRepo() { // never act on a repo around it
				return failed([]string{"pz link <git-url>"}, "~/.pz is not a git repo yet")
			}
			c := exec.Command("git", append([]string{"-C", home}, args...)...)
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
			err = c.Run()
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				return exitError(exit.ExitCode())
			}
			if err != nil {
				return fmt.Errorf("git: %w", err)
			}
			return nil
		},
	}
}
