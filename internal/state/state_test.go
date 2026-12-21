package state

import (
	"maps"
	"testing"
)

// load applies vars on top of env as a new layer.
func load(s *State, env map[string]string, name string, vars map[string]string) {
	before := maps.Clone(env)
	maps.Copy(env, vars)
	s.Layers = append(s.Layers, Layer{Name: name, Vars: DiffEnv(before, env)})
}

func TestUnloadAnyOrder(t *testing.T) {
	orders := [][]string{{"a", "b", "c"}, {"c", "b", "a"}, {"b", "a", "c"}, {"a", "c", "b"}, {"b", "c", "a"}, {"c", "a", "b"}}
	for _, order := range orders {
		start := map[string]string{"K": "orig", "PATH": "/usr/bin:/bin"}
		env := maps.Clone(start)
		s := &State{}
		load(s, env, "a", map[string]string{"K": "a", "NEW": "a", "PATH": "/a:" + env["PATH"]})
		load(s, env, "b", map[string]string{"K": "b", "PATH": env["PATH"] + ":/b"})
		load(s, env, "c", map[string]string{"K": "c", "NEW": "c", "PATH": "/c:" + env["PATH"]})
		for _, n := range order {
			if u := s.Unload(n, env, nil, nil); len(u.Kept) > 0 {
				t.Errorf("%v: unloading %s kept %v", order, n, u.Kept)
			}
		}
		if !maps.Equal(env, start) {
			t.Errorf("%v: env = %v, want %v", order, env, start)
		}
	}
}

func TestUnloadShadowed(t *testing.T) {
	env := map[string]string{"K": "orig"}
	s := &State{}
	load(s, env, "a", map[string]string{"K": "a"})
	load(s, env, DotenvName, map[string]string{"K": "env"})
	s.Unload("a", env, nil, nil)
	if env["K"] != "env" {
		t.Errorf("K = %q, the .env value must stay", env["K"])
	}
	s.Unload(DotenvName, env, nil, nil)
	if env["K"] != "orig" {
		t.Errorf("K = %q, want orig", env["K"])
	}
}

func TestUnloadKeepsOtherChanges(t *testing.T) {
	env := map[string]string{"K": "orig", "PATH": "/bin"}
	s := &State{}
	load(s, env, "a", map[string]string{"K": "a", "PATH": "/a:/bin", "MANPATH": "/man"})
	env["K"] = "mine"
	env["PATH"] = "/nvm:/a:/bin"
	u := s.Unload("a", env, nil, nil)
	want := map[string]string{"K": "mine", "PATH": "/nvm:/bin"}
	if !maps.Equal(env, want) {
		t.Errorf("env = %v, want %v", env, want)
	}
	if len(u.Kept) != 1 || u.Kept[0] != "K" {
		t.Errorf("kept = %v, want [K]", u.Kept)
	}
}

func TestListEntryRemovedByLayer(t *testing.T) {
	env := map[string]string{"PATH": "/x:/bin"}
	s := &State{}
	load(s, env, "a", map[string]string{"PATH": "/a:/bin"})
	env["PATH"] = "/new:" + env["PATH"]
	s.Unload("a", env, nil, nil)
	if env["PATH"] != "/new:/bin:/x" {
		t.Errorf("PATH = %q", env["PATH"])
	}
}

func TestUnloadDefsAnyOrder(t *testing.T) {
	def := func(code string) Table { return Table{Key(Alias, "k"): {Alias, "k", code}} }
	for _, order := range [][]string{{"a", "b"}, {"b", "a"}} {
		orig, a, b := def("orig"), def("a"), def("b")
		s := &State{Layers: []Layer{{Name: "a"}, {Name: "b"}}}
		defs := Defs{"a": DiffDefs(orig, a), "b": DiffDefs(a, b)}
		defs = DecodeDefs(defs.Encode())
		table := maps.Clone(b)
		for _, n := range order {
			s.Unload(n, map[string]string{}, defs, table)
		}
		if !maps.Equal(table, orig) {
			t.Errorf("%v: table = %v", order, table)
		}
	}
}

func TestStateRoundTrip(t *testing.T) {
	v := "x"
	s := &State{Layers: []Layer{{Name: "a", Vars: []VarChange{{Key: "K", New: &v}}}}, Manual: true, Prev: []string{"p"}}
	t.Setenv(Env, s.Encode())
	got, err := Load()
	if err != nil || got.Encode() != s.Encode() {
		t.Errorf("got %+v, %v", got, err)
	}
	if (&State{}).Encode() != "" {
		t.Error("an empty state must encode to nothing")
	}
	t.Setenv(Env, "garbage!")
	if got, err := Load(); err == nil || got == nil {
		t.Errorf("damaged state: got %v, %v", got, err)
	}
}
