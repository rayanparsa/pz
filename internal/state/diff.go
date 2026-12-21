package state

import (
	"slices"
	"strings"
)

// DiffEnv returns the tracked variables that differ, sorted by name.
func DiffEnv(before, after map[string]string) []VarChange {
	var out []VarChange
	for k := range after {
		if o, n := get(before, k), get(after, k); Tracked(k) && !same(o, n) {
			out = append(out, VarChange{Key: k, Old: o, New: n})
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok && Tracked(k) {
			out = append(out, VarChange{Key: k, Old: get(before, k)})
		}
	}
	slices.SortFunc(out, func(a, b VarChange) int { return strings.Compare(a.Key, b.Key) })
	return out
}

// IsList reports whether a variable is a ":" separated list such as PATH,
// MANPATH or XDG_DATA_DIRS. Those are restored entry by entry.
func IsList(key string) bool {
	return strings.HasSuffix(key, "PATH") || strings.HasSuffix(key, "_DIRS")
}

// AddedEntries returns the list entries in after that are not in before.
func AddedEntries(before, after *string) []string {
	counts := map[string]int{}
	for _, p := range split(before) {
		counts[p]++
	}
	var out []string
	for _, p := range split(after) {
		if counts[p] > 0 {
			counts[p]--
			continue
		}
		out = append(out, p)
	}
	return out
}

func split(v *string) []string {
	if v == nil || *v == "" {
		return nil
	}
	return strings.Split(*v, ":")
}

func get(m map[string]string, k string) *string {
	if v, ok := m[k]; ok {
		return &v
	}
	return nil
}

func same(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
