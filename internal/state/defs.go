package state

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// Kind of shell definition.
type Kind string

// Kinds.
const (
	Alias Kind = "alias"
	Func  Kind = "func"
)

// Def is an alias or function. Code creates it again when eval'd.
type Def struct {
	Kind Kind   `json:"k"`
	Name string `json:"n"`
	Code string `json:"c"`
}

// Table is every alias and function of a shell.
type Table map[string]Def

// Key returns the Table key of a definition.
func Key(k Kind, name string) string { return string(k) + ":" + name }

// DefChange is an alias or function a layer changed. Before is nil when it
// did not exist. After is a hash of the new code, "" when it was removed.
type DefChange struct {
	Kind   Kind   `json:"k"`
	Name   string `json:"n"`
	Before *Def   `json:"b,omitempty"`
	After  string `json:"a,omitempty"`
}

// Defs maps a layer name to the definitions it changed. It lives in a plain
// shell variable: child shells get neither the definitions nor this.
type Defs map[string][]DefChange

// DecodeDefs reads Encode output. Empty or damaged input gives no changes.
func DecodeDefs(raw string) Defs {
	d := Defs{}
	if raw != "" && decode(raw, &d) != nil {
		return Defs{}
	}
	return d
}

// Encode packs d for a shell variable.
func (d Defs) Encode() string {
	if len(d) == 0 {
		return ""
	}
	return encode(d)
}

// DiffDefs returns the definitions that differ, sorted by kind and name.
func DiffDefs(before, after Table) []DefChange {
	var out []DefChange
	for k, a := range after {
		b, ok := before[k]
		switch {
		case !ok:
			out = append(out, DefChange{Kind: a.Kind, Name: a.Name, After: hash(a.Code)})
		case b.Code != a.Code:
			out = append(out, DefChange{Kind: a.Kind, Name: a.Name, Before: &b, After: hash(a.Code)})
		}
	}
	for k, b := range before {
		if _, ok := after[k]; !ok {
			out = append(out, DefChange{Kind: b.Kind, Name: b.Name, Before: &b})
		}
	}
	slices.SortFunc(out, func(a, b DefChange) int {
		return strings.Compare(Key(a.Kind, a.Name), Key(b.Kind, b.Name))
	})
	return out
}

func hash(code string) string {
	h := sha256.Sum256([]byte(code))
	return hex.EncodeToString(h[:12])
}

func hashDef(d *Def) string {
	if d == nil {
		return ""
	}
	return hash(d.Code)
}
