package cli

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/rayanparsa/pz/internal/term"
)

// help draws the menu of commands, or the help of one command.
func help(cmd *cobra.Command, _ []string) {
	o := term.Stdout
	o.Gap()
	head := "  " + cmd.Short
	if !cmd.HasParent() {
		head += "  " + o.Dim(Version)
	}
	o.Line(o.Bold(o.Cyan(cmd.CommandPath())) + head)
	o.Gap()

	usage := cmd.UseLine()
	if cmd.HasAvailableSubCommands() {
		usage = cmd.CommandPath() + " <command> [options]"
	}
	o.Line(o.Dim("usage") + "  " + o.Cyan(strings.ReplaceAll(usage, "[flags]", "[options]")))
	if !cmd.HasParent() {
		o.Line("       " + o.Cyan("pz <profile>") + "  " + o.Dim("same as pz use <profile>"))
	}
	if cmd.Long != "" {
		o.Gap()
		for _, l := range strings.Split(cmd.Long, "\n") {
			o.Line(l)
		}
	}

	if len(cmd.Groups()) > 0 {
		for _, g := range cmd.Groups() {
			commands(o, g.Title, cmd.Commands(), g.ID)
		}
	} else if cmd.HasAvailableSubCommands() {
		commands(o, "commands", cmd.Commands(), "")
	}

	var opts [][]string
	cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}
		name := "--" + f.Name
		if f.Shorthand != "" {
			name = "-" + f.Shorthand + ", " + name
		}
		if f.Value.Type() != "bool" {
			name += " <" + f.Value.Type() + ">"
		}
		opts = append(opts, []string{o.Cyan(name), f.Usage})
	})
	if len(opts) > 0 {
		o.Section("options")
		o.Grid("  ", opts)
	}
	if cmd.Example != "" {
		o.Section("examples")
		examples(o, cmd.Example)
	}
	if !cmd.HasParent() {
		o.Section("get started")
		examples(o, `pz new work    create a profile and open it in your editor
pz work        load it
pz status      see what it changed
pz off         put everything back`)
	}
	if cmd.HasAvailableSubCommands() {
		o.Gap()
		o.Line(o.Cyan(cmd.CommandPath()+" <command> --help") + "  " + o.Dim("for the options of a command"))
	}
	o.Gap()
}

func commands(o *term.Out, title string, cmds []*cobra.Command, group string) {
	var rows [][]string
	for _, c := range cmds {
		if !c.IsAvailableCommand() || c.GroupID != group {
			continue
		}
		name := o.Cyan(c.Name())
		if c.HasAvailableSubCommands() {
			name += " " + o.Dim("›")
		}
		about := c.Short
		if len(c.Aliases) > 0 {
			about += " " + o.Dim("(also "+strings.Join(c.Aliases, ", ")+")")
		}
		rows = append(rows, []string{name, about})
	}
	if len(rows) > 0 {
		o.Section(title)
		o.Grid("  ", rows)
	}
}

// examples prints "command  what it does" lines.
func examples(o *term.Out, text string) {
	var rows [][]string
	for _, l := range strings.Split(text, "\n") {
		c, note, _ := strings.Cut(strings.TrimSpace(l), "  ")
		rows = append(rows, []string{o.Cyan(c), o.Dim(strings.TrimSpace(note))})
	}
	o.Grid("  ", rows)
}
