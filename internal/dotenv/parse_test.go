package dotenv

import (
	"strings"
	"testing"
)

func lookup(k string) string { return map[string]string{"HOME": "/home/me"}[k] }

func TestParse(t *testing.T) {
	in := `# comment
A=1
export B=two words # trailing comment
C="double \"quoted\"\nline"
D='single $literal'
E=
F="multi
line"
G=url#not-a-comment

H = spaced
I=$HOME/x:${A}:$(whoami):$1
J="$B \$A"
export	K=tab
`
	got, err := Parse(strings.NewReader("\ufeff"+in), lookup)
	if err != nil {
		t.Fatal(err)
	}
	want := []Pair{
		{"A", "1"},
		{"B", "two words"},
		{"C", "double \"quoted\"\nline"},
		{"D", "single $literal"},
		{"E", ""},
		{"F", "multi\nline"},
		{"G", "url#not-a-comment"},
		{"H", "spaced"},
		{"I", "/home/me/x:1:$(whoami):$1"},
		{"J", "two words $A"},
		{"K", "tab"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d pairs %+v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("pair %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, in := range []string{"NOEQUALS\n", "1BAD=x\n", "A=\"open\n"} {
		if _, err := Parse(strings.NewReader(in), lookup); err == nil {
			t.Errorf("Parse(%q): expected error", in)
		}
	}
}
