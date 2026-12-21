// Package term is the visual language of pz's human output, so every
// command looks the same (and like vz):
//
//	✓ green    done          ✗ red      failed (stderr)
//	! yellow   warning       › blue     information
//	● / ○      loaded or not
//	next, try  the commands to run after this one, in cyan
//
// Every line is indented two spaces and secondary text is dim. Colors and
// the blank lines around blocks only appear on a terminal. NO_COLOR turns
// colors off, FORCE_COLOR=1 turns them on. --json never comes through here.
package term

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-isatty"
)

// Out is one output stream.
type Out struct {
	f     *os.File
	tty   bool
	color bool
}

// The streams. Results go to Stdout; messages of commands that answer with
// shell code, warnings, errors and questions go to Stderr.
var (
	Stdout = newOut(os.Stdout)
	Stderr = newOut(os.Stderr)
)

func newOut(f *os.File) *Out {
	tty := isatty.IsTerminal(f.Fd())
	color := tty && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	if os.Getenv("FORCE_COLOR") == "1" {
		color = true
	}
	return &Out{f: f, tty: tty, color: color}
}

// IsTerminal reports whether the stream is a terminal.
func (o *Out) IsTerminal() bool { return o.tty }

func (o *Out) paint(code, s string) string {
	if !o.color || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// Styles.
func (o *Out) Bold(s string) string   { return o.paint("1", s) }
func (o *Out) Dim(s string) string    { return o.paint("2", s) }
func (o *Out) Red(s string) string    { return o.paint("31", s) }
func (o *Out) Green(s string) string  { return o.paint("32", s) }
func (o *Out) Yellow(s string) string { return o.paint("33", s) }
func (o *Out) Blue(s string) string   { return o.paint("34", s) }
func (o *Out) Cyan(s string) string   { return o.paint("36", s) }

// Gap prints a blank line on a terminal.
func (o *Out) Gap() {
	if o.tty {
		_, _ = fmt.Fprintln(o.f)
	}
}

// Line prints one indented line.
func (o *Out) Line(s string) {
	if s != "" {
		s = "  " + s
	}
	_, _ = fmt.Fprintln(o.f, strings.TrimRight(s, " "))
}

func (o *Out) message(glyph, title string, detail []string) {
	o.Line(glyph + " " + title)
	for _, d := range detail {
		o.Line("  " + o.Dim(d))
	}
}

// Success prints "✓ title" and dim detail lines.
func (o *Out) Success(title string, detail ...string) { o.message(o.Green("✓"), title, detail) }

// Info prints "› title" and dim detail lines.
func (o *Out) Info(title string, detail ...string) { o.message(o.Blue("›"), title, detail) }

// Warn prints "! title" and dim detail lines.
func (o *Out) Warn(title string, detail ...string) { o.message(o.Yellow("!"), title, detail) }

// Fail prints "✗ title", dim detail lines and the commands that may fix it.
func (o *Out) Fail(title string, detail, try []string) {
	o.message(o.Red("✗"), title, detail)
	o.commands("try", try)
}

// Next prints the commands worth running after this one.
func (o *Out) Next(cmds ...string) { o.commands("next", cmds) }

func (o *Out) commands(label string, cmds []string) {
	if len(cmds) == 0 {
		return
	}
	o.Gap()
	for i, c := range cmds {
		head := pad("", 6)
		if i == 0 {
			head = pad(o.Dim(label), 6)
		}
		if strings.HasPrefix(c, "pz ") {
			c = o.Cyan(c)
		}
		o.Line(head + c)
	}
}

// Header prints the bold title of a report with its context after it.
func (o *Out) Header(title string, context ...string) {
	parts := []string{o.Bold(title)}
	for _, c := range context {
		if c != "" {
			parts = append(parts, o.Dim(c))
		}
	}
	o.Line(strings.Join(parts, "  "+o.Dim("·")+"  "))
}

// Section prints a bold heading inside a report.
func (o *Out) Section(title string) {
	o.Gap()
	o.Line(o.Bold(title))
}

// Summary prints the dim line that closes a report.
func (o *Out) Summary(parts ...string) {
	o.Gap()
	o.Line(o.Dim(strings.Join(parts, "  ·  ")))
}

// Grid prints rows with aligned columns. Columns empty in every row take no
// space.
func (o *Out) Grid(indent string, rows [][]string) {
	var widths []int
	for _, row := range rows {
		for i, c := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], width(c))
		}
	}
	for _, row := range rows {
		var cells []string
		for i, c := range row {
			if widths[i] > 0 {
				cells = append(cells, pad(c, widths[i]))
			}
		}
		o.Line(indent + strings.Join(cells, "  "))
	}
}

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

func width(s string) int { return utf8.RuneCountInString(ansiRe.ReplaceAllString(s, "")) }

func pad(s string, w int) string {
	return s + strings.Repeat(" ", max(w-width(s), 0))
}

// Ask asks a yes or no question. The default is no.
func Ask(question string) bool {
	_, _ = fmt.Fprintf(os.Stderr, "  %s %s %s ", Stderr.Yellow("?"), Stderr.Bold(question), Stderr.Dim("[y/N]"))
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}

// JSON prints v on stdout.
func JSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// Path shortens a path below the home folder to "~/...".
func Path(p string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(p, home+"/"); ok {
		return "~/" + rest
	}
	return p
}
