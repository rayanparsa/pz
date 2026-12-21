// Package picker asks the user to choose a profile on the terminal.
package picker

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	style "github.com/rayanparsa/pz/internal/term"
)

// Option is one choice.
type Option struct {
	Name        string
	Description string
}

// ErrCancelled is returned when nothing is picked: the user cancelled or
// the time ran out.
var ErrCancelled = errors.New("cancelled")

// Pick shows a list on /dev/tty, so it works while stdin and stdout belong
// to the shell integration. The cursor starts on preselect. After timeout
// (0: never) without a key it gives up like a cancel.
func Pick(title string, opts []Option, preselect string, timeout time.Duration) (string, error) {
	if len(opts) == 0 {
		return "", errors.New("nothing to choose from")
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", errors.New("no terminal to ask on")
	}
	defer func() { _ = tty.Close() }()
	fd := int(tty.Fd())
	width, height, err := term.GetSize(fd)
	if err != nil || width <= 0 || height <= 0 {
		width, height = 80, 24
	}
	old, err := term.MakeRaw(fd)
	if err != nil {
		return "", err
	}
	defer func() { _ = term.Restore(fd, old) }()

	l := list{title: title, opts: opts, width: width, rows: min(len(opts), max(height-4, 1))}
	for i, o := range opts {
		if o.Name == preselect {
			l.cur = i
		}
	}
	// Hide the cursor while the list is up, then erase the list.
	_, _ = fmt.Fprint(tty, "\x1b[?25l"+l.draw())
	defer func() { _, _ = fmt.Fprint(tty, l.home()+"\x1b[J\x1b[?25h") }()

	keys := make(chan []byte)
	go func() {
		defer close(keys)
		for {
			buf := make([]byte, 64)
			n, err := tty.Read(buf)
			if err != nil || n == 0 {
				return
			}
			keys <- buf[:n]
		}
	}()
	var expired <-chan time.Time
	if timeout > 0 {
		expired = time.After(timeout)
	}
	for {
		select {
		case <-expired:
			return "", ErrCancelled
		case b, ok := <-keys:
			if !ok {
				return "", ErrCancelled
			}
			expired = nil // someone is there
			for _, k := range split(b) {
				switch l.press(k) {
				case picked:
					return opts[l.cur].Name, nil
				case cancelled:
					return "", ErrCancelled
				}
			}
			_, _ = fmt.Fprint(tty, l.home()+l.draw())
		}
	}
}

// split cuts terminal input into keys: escape sequences and single bytes.
func split(b []byte) []string {
	var out []string
	for i := 0; i < len(b); i++ {
		if b[i] == 0x1b && i+2 < len(b) && (b[i+1] == '[' || b[i+1] == 'O') {
			end := i + 2
			for end < len(b)-1 && (b[end] < 0x40 || b[end] > 0x7e) {
				end++
			}
			out = append(out, string(b[i:end+1]))
			i = end
			continue
		}
		out = append(out, string(b[i]))
	}
	return out
}

type result int

const (
	moved result = iota
	picked
	cancelled
)

type list struct {
	title       string
	opts        []Option
	width, rows int // rows is how many options fit on the screen
	cur, top    int
}

func (l *list) press(key string) result {
	switch key {
	case "\r", "\n":
		return picked
	case "\x03", "\x04", "\x1b", "q":
		return cancelled
	case "\x1b[A", "\x1bOA", "k", "\x10":
		l.cur = (l.cur + len(l.opts) - 1) % len(l.opts)
	case "\x1b[B", "\x1bOB", "j", "\x0e", "\t":
		l.cur = (l.cur + 1) % len(l.opts)
	case "\x1b[H", "g":
		l.cur = 0
	case "\x1b[F", "G":
		l.cur = len(l.opts) - 1
	}
	return moved
}

// home moves back to the first line of the list.
func (l *list) home() string { return fmt.Sprintf("\r\x1b[%dA", l.rows+2) }

func (l *list) draw() string {
	if l.cur < l.top {
		l.top = l.cur
	}
	if l.cur >= l.top+l.rows {
		l.top = l.cur - l.rows + 1
	}
	o := style.Stderr
	name := 0
	for _, opt := range l.opts {
		name = max(name, len(opt.Name))
	}
	var b strings.Builder
	line := func(s string) { b.WriteString("\x1b[2K" + s + "\r\n") }
	line("  " + o.Yellow("?") + " " + o.Bold(l.title))
	for i := l.top; i < l.top+l.rows; i++ {
		opt := l.opts[i]
		label := cut(fmt.Sprintf("%-*s", name, opt.Name), l.width-5)
		desc := cut(opt.Description, l.width-name-8)
		if i == l.cur {
			line("  " + o.Cyan("› "+label) + "  " + desc)
		} else {
			line("    " + label + "  " + o.Dim(desc))
		}
	}
	line(o.Dim(cut("  ↑↓ move  ·  enter load  ·  esc cancel", l.width-1)))
	return b.String()
}

func cut(s string, w int) string {
	if r := []rune(s); len(r) > max(w, 0) {
		return string(r[:max(w, 0)])
	}
	return s
}
