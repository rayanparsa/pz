package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/rayanparsa/pz/internal/config"
	"github.com/rayanparsa/pz/internal/dotenv"
	"github.com/rayanparsa/pz/internal/shell"
	"github.com/rayanparsa/pz/internal/term"
)

func initCmd() *cobra.Command {
	return &cobra.Command{
		Use:       "init <bash|zsh>",
		Short:     "Print the shell integration, for your rc file.",
		Example:   "eval \"$(pz init zsh)\"   in ~/.zshrc\neval \"$(pz init bash)\"  in ~/.bashrc",
		Args:      cobra.ExactArgs(1),
		ValidArgs: shell.Supported,
		RunE: func(cmd *cobra.Command, args []string) error {
			mode := config.PromptEnv
			if c, err := config.Load(); err == nil {
				mode = c.Settings.Prompt.Mode
			} // a broken config is reported when the shell starts
			bin, err := os.Executable()
			if err != nil {
				bin = "pz"
			}
			root := cmd.Root()
			var completion bytes.Buffer
			switch args[0] {
			case "zsh":
				err = root.GenZshCompletion(&completion)
			case "bash":
				err = root.GenBashCompletionV2(&completion, true)
			default:
				err = failed([]string{"pz init zsh", "pz init bash"}, "unsupported shell %q", args[0])
			}
			if err != nil {
				return err
			}
			names := []string{"help", "completion"}
			for _, c := range root.Commands() {
				if !c.Hidden {
					names = append(append(names, c.Name()), c.Aliases...)
				}
			}
			slices.Sort(names)
			s, err := shell.Init{Shell: args[0], Bin: bin, PromptMode: mode,
				Commands: slices.Compact(names), Completion: completion.String()}.Script()
			if err != nil {
				return err
			}
			fmt.Print(s)
			return nil
		},
	}
}

// here returns the .env files that apply in the current folder.
func here(c *config.Config) (*dotenv.Content, error) {
	dir, err := cwd()
	if err != nil {
		return nil, err
	}
	m := dotenv.Find(c, dir)
	if m == nil {
		return nil, failed(nil, "no .env applies in %s", term.Path(dir))
	}
	return m.Read()
}

func fileNames(c *dotenv.Content) string {
	names := make([]string, len(c.Files))
	for i, f := range c.Files {
		names[i] = term.Path(f)
	}
	return strings.Join(names, ", ")
}

func allowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "allow",
		Short: "Allow the .env of this folder to load.",
		Long: `Approves the files as they are now. pz asks again when they change.
Folders under settings.trusted_dirs in config.yaml need no approval.`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			c, err := loadConfig()
			if err != nil {
				return err
			}
			files, err := here(c)
			if err != nil {
				return err
			}
			if err := files.Allow(); err != nil {
				return err
			}
			term.Stderr.Success("allowed " + fileNames(files))
			return nil
		},
	}
}

func denyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "deny",
		Short: "Take the approval of this folder's .env back and unload it.",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			c, err := loadConfig()
			if err != nil {
				return err
			}
			files, err := here(c)
			if err != nil {
				return err
			}
			if err := files.Deny(); err != nil {
				return err
			}
			if files.Trusted(c) {
				return &problem{
					title:  term.Path(files.Dir) + " is in a trusted folder, so its .env still loads",
					detail: []string{"Remove it from settings.trusted_dirs, or add a dotenvs rule with enabled: false."},
					try:    []string{"pz config edit"},
				}
			}
			term.Stderr.Success("denied " + fileNames(files))
			return nil
		},
	}
}

const configTemplate = `# pz configuration. Every key is optional.
version: 1

settings:
  startup: default        # new terminals: default, prompt, notice or none
  on_leave: restore       # leaving a claimed folder: restore, default or keep
  trusted_dirs: []        # .env files under these folders need no "pz allow"

# profiles:
#   base:
#     shared: true        # loaded under every other profile
#   personal:
#     default: true       # loaded in new terminals
#   work:
#     description: AWS and kube for the day job
#     dirs: [~/work]      # loaded when you cd into ~/work
`

func configCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "config", Short: "Edit or check ~/.pz/config.yaml."}
	var asJSON bool
	check := &cobra.Command{
		Use:   "check",
		Short: "Check the config file.",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			c, err := loadConfig()
			if err != nil {
				return err
			}
			if asJSON {
				return term.JSON(map[string]any{"ok": true, "file": c.Path, "profiles": len(c.Profiles), "dotenvs": len(c.Dotenvs)})
			}
			if c.Path == "" {
				term.Stdout.Info("no config file, the defaults are in use")
				term.Stdout.Next("pz config edit")
				return nil
			}
			term.Stdout.Success(term.Path(c.Path)+" is valid", fmt.Sprintf("%d profiles, %d .env rules", len(c.Profiles), len(c.Dotenvs)))
			return nil
		},
	}
	jsonFlag(check, &asJSON)
	cmd.AddCommand(
		&cobra.Command{
			Use:   "edit",
			Short: "Open the config file in your editor, creating it if needed.",
			Args:  cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error {
				p, err := config.ConfigPath()
				if err != nil {
					return err
				}
				if err := create(p, []byte(configTemplate)); err != nil && !errors.Is(err, os.ErrExist) {
					return err
				}
				if err := openEditor(p); err != nil {
					return err
				}
				if _, err := loadConfig(); err != nil {
					return err
				}
				term.Stdout.Success(term.Path(p) + " is valid")
				return nil
			},
		},
		check,
		&cobra.Command{
			Use:   "path",
			Short: "Print the path of the config file.",
			Args:  cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error {
				p, err := config.ConfigPath()
				if err != nil {
					return err
				}
				fmt.Println(filepath.Clean(p))
				return nil
			},
		},
	)
	return cmd
}
