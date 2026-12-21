package state

import "slices"

// Undo is what the shell has to do to take a layer out.
type Undo struct {
	Vars []VarSet
	Defs []DefSet
	// Kept are the names something else changed since; they are left alone.
	Kept []string
}

// VarSet sets a variable, or unsets it when Value is nil.
type VarSet struct {
	Key   string
	Value *string
}

// DefSet brings a definition back, or removes it when Def is nil.
type DefSet struct {
	Kind Kind
	Name string
	Def  *Def
}

// Unload takes the layer called name off the stack, wherever it is. env and
// table are the shell's current variables and definitions; they are updated
// so several unloads can follow each other. A nil table skips definitions,
// for shells that never had them.
//
// Two rules keep layers independent:
//   - A value is only restored if it is still the one the layer set.
//   - If a later layer changed the same name, nothing changes in the shell
//     now. The later layer inherits this layer's old value, so the name ends
//     up right when that one goes too.
func (s *State) Unload(name string, env map[string]string, defs Defs, table Table) Undo {
	var u Undo
	i := slices.IndexFunc(s.Layers, func(l Layer) bool { return l.Name == name })
	if i < 0 {
		return u
	}
	later := s.Layers[i+1:]
	for _, c := range s.Layers[i].Vars {
		cur := get(env, c.Key)
		next := cur
		if IsList(c.Key) {
			next = undoList(cur, c)
			for j := range later {
				if l := later[j].change(c.Key); l != nil {
					l.Old, l.New = undoList(l.Old, c), undoList(l.New, c)
				}
			}
		} else if l := firstChange(later, c.Key); l != nil {
			if same(l.Old, c.New) {
				l.Old = c.Old
			}
		} else if same(cur, c.New) {
			next = c.Old
		} else {
			u.Kept = append(u.Kept, c.Key)
		}
		if same(cur, next) {
			continue
		}
		u.Vars = append(u.Vars, VarSet{c.Key, next})
		if next == nil {
			delete(env, c.Key)
		} else {
			env[c.Key] = *next
		}
	}
	if table != nil {
		s.unloadDefs(name, later, defs, table, &u)
	}
	delete(defs, name)
	s.Layers = slices.Delete(s.Layers, i, i+1)
	return u
}

func (s *State) unloadDefs(name string, later []Layer, defs Defs, table Table, u *Undo) {
	for _, c := range defs[name] {
		k := Key(c.Kind, c.Name)
		if l := firstDef(later, defs, c); l != nil {
			if hashDef(l.Before) == c.After {
				l.Before = c.Before
			}
			continue
		}
		var cur string
		if d, ok := table[k]; ok {
			cur = hash(d.Code)
		}
		if cur != c.After {
			u.Kept = append(u.Kept, c.Name)
			continue
		}
		u.Defs = append(u.Defs, DefSet{c.Kind, c.Name, c.Before})
		if c.Before == nil {
			delete(table, k)
		} else {
			table[k] = *c.Before
		}
	}
}

func (l *Layer) change(key string) *VarChange {
	for i := range l.Vars {
		if l.Vars[i].Key == key {
			return &l.Vars[i]
		}
	}
	return nil
}

func firstChange(layers []Layer, key string) *VarChange {
	for i := range layers {
		if c := layers[i].change(key); c != nil {
			return c
		}
	}
	return nil
}

func firstDef(layers []Layer, defs Defs, c DefChange) *DefChange {
	for _, l := range layers {
		for i := range defs[l.Name] {
			if d := &defs[l.Name][i]; d.Kind == c.Kind && d.Name == c.Name {
				return d
			}
		}
	}
	return nil
}

// undoList takes a layer's entries out of a list value and puts back the
// ones it removed. Everything else in the list stays as it is.
func undoList(val *string, c VarChange) *string {
	if same(val, c.New) {
		return c.Old
	}
	if val == nil {
		return nil
	}
	parts := split(val)
	for _, e := range AddedEntries(c.Old, c.New) {
		if i := slices.Index(parts, e); i >= 0 {
			parts = slices.Delete(parts, i, i+1)
		}
	}
	for _, e := range AddedEntries(c.New, c.Old) {
		if !slices.Contains(parts, e) {
			parts = append(parts, e)
		}
	}
	if len(parts) == 0 && c.Old == nil {
		return nil
	}
	out := join(parts)
	return &out
}

func join(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ":"
		}
		out += p
	}
	return out
}
