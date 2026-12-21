// Package state tracks what pz changed in the current shell. Everything
// loaded is a layer on one ordered stack: profiles and the .env file alike.
//
// The stack travels in the exported PZ_STATE variable, so it is per shell,
// child shells inherit it, and nothing on disk goes stale. The old code of
// aliases and functions is kept apart (see Defs), because child shells do
// not inherit those.
package state

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Env is the variable that holds the encoded State.
const Env = "PZ_STATE"

// DotenvName is the name of the .env layer. No profile can have it.
const DotenvName = ".env"

// VarChange is one variable a layer changed. A nil pointer means "not set".
type VarChange struct {
	Key string  `json:"k"`
	Old *string `json:"o,omitempty"`
	New *string `json:"n,omitempty"`
}

// Layer is everything one load changed.
type Layer struct {
	Name    string      `json:"n"`
	File    string      `json:"f,omitempty"`
	Dir     string      `json:"d,omitempty"` // .env layer: folder of the files
	Rule    string      `json:"r,omitempty"` // .env layer: rule that matched
	Vars    []VarChange `json:"v,omitempty"`
	Aliases []string    `json:"al,omitempty"`
	Funcs   []string    `json:"fn,omitempty"`
}

// IsDotenv reports whether the layer is the .env one.
func (l Layer) IsDotenv() bool { return l.Name == DotenvName }

// State is the stack, oldest layer first, and what pz needs to switch
// profiles by folder.
type State struct {
	Layers []Layer `json:"l,omitempty"`
	// Manual: a person chose the profiles, so folders do not change them.
	Manual bool `json:"m,omitempty"`
	// Claim is the claimed folder the shell is in ("" outside of any).
	Claim string `json:"c,omitempty"`
	// Claimed: the loaded profile is there because of Claim.
	Claimed bool `json:"ca,omitempty"`
	// Prev are the profiles to bring back when leaving Claim.
	Prev []string `json:"p,omitempty"`
	// Blocked is the .env that was last reported as not allowed.
	Blocked string `json:"b,omitempty"`
}

// Load reads the state of the current shell.
func Load() (*State, error) {
	s := &State{}
	raw := os.Getenv(Env)
	if raw == "" {
		return s, nil
	}
	if err := decode(raw, s); err != nil {
		return &State{}, fmt.Errorf("%s is damaged, ignoring it: %w", Env, err)
	}
	return s, nil
}

// Encode returns the value for PZ_STATE, "" when there is nothing to keep.
func (s *State) Encode() string {
	if len(s.Layers) == 0 && !s.Manual && s.Claim == "" && s.Blocked == "" {
		return ""
	}
	return encode(s)
}

// Find returns the layer called name, or nil.
func (s *State) Find(name string) *Layer {
	for i := range s.Layers {
		if s.Layers[i].Name == name {
			return &s.Layers[i]
		}
	}
	return nil
}

// Profiles returns the names of the loaded profiles, oldest first.
func (s *State) Profiles() []string {
	var out []string
	for _, l := range s.Layers {
		if !l.IsDotenv() {
			out = append(out, l.Name)
		}
	}
	return out
}

func encode(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only plain data types are encoded
	}
	return base64.StdEncoding.EncodeToString(b)
}

func decode(raw string, v any) error {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ValidVar reports whether name can be used as a shell variable name.
func ValidVar(name string) bool { return identRe.MatchString(name) }

// Tracked reports whether changes to a variable are recorded.
func Tracked(k string) bool {
	switch k {
	case "_", "PWD", "OLDPWD", "SHLVL":
		return false
	}
	return ValidVar(k) && !strings.HasPrefix(k, "PZ_")
}

// EnvMap turns os.Environ() style entries into a map.
func EnvMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	return m
}
