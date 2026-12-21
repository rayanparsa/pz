package picker

import (
	"slices"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	got := split([]byte("\x1b[B\x1bOAj\r\x1b[1;5C\x1b"))
	want := []string{"\x1b[B", "\x1bOA", "j", "\r", "\x1b[1;5C", "\x1b"}
	if !slices.Equal(got, want) {
		t.Errorf("split = %q, want %q", got, want)
	}
}

func TestList(t *testing.T) {
	l := list{title: "T", opts: []Option{{"a", ""}, {"b", "second"}, {"c", ""}}, width: 40, rows: 2}
	if l.press("\x1b[A"); l.cur != 2 {
		t.Errorf("up from the top: cur = %d", l.cur)
	}
	if out := l.draw(); strings.Contains(out, "    a") || !strings.Contains(out, "› c") {
		t.Errorf("the list did not scroll:\n%s", out)
	}
	if l.press("j"); l.cur != 0 {
		t.Errorf("down from the end: cur = %d", l.cur)
	}
	if n := strings.Count(l.draw(), "\n"); n != l.rows+2 {
		t.Errorf("draw has %d lines, home() goes up %d", n, l.rows+2)
	}
	if l.press("\r") != picked || l.press("\x03") != cancelled || l.press("\x1b") != cancelled {
		t.Error("enter picks, ctrl-c and esc cancel")
	}
}
