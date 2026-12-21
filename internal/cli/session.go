package cli

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/rayanparsa/pz/internal/config"
	"github.com/rayanparsa/pz/internal/dotenv"
	"github.com/rayanparsa/pz/internal/picker"
	"github.com/rayanparsa/pz/internal/profile"
	"github.com/rayanparsa/pz/internal/shell"
	"github.com/rayanparsa/pz/internal/state"
	"github.com/rayanparsa/pz/internal/term"
)

// session is the calling shell as pz sees it, and the code that will change
// it. env, defs and table follow every planned unload, so several steps can
// be planned in one go.
type session struct {
	cfg   *config.Config
	st    *state.State
	env   map[string]string
	defs  state.Defs
	table state.Table // nil when the shell's definitions were not sent
	quiet bool

	script  shell.Script
	sources []source
}

// source is a profile file to load once everything else is done.
type source struct{ name, file, mode string }

func newSession() (*session, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, err
	}
	st, err := state.Load()
	if err != nil {
		warn("%v", err)
	}
	return &session{cfg: cfg, st: st, env: state.EnvMap(os.Environ()), quiet: cfg.Settings.Quiet}, nil
}

// readTable reads the shell's aliases and functions from stdin.
func (s *session) readTable() error {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	s.defs, s.table, err = shell.ParseState(currentShell(), data)
	return err
}

// say prints what happened, unless pz is quiet.
func (s *session) say(title string, detail string) {
	if s.quiet {
		return
	}
	if detail != "" {
		title += "  " + term.Stderr.Dim(detail)
	}
	term.Stderr.Success(title)
}

// unload plans taking one layer out.
func (s *session) unload(name string, silent bool) {
	l := s.st.Find(name)
	if l == nil {
		return
	}
	if !l.IsDotenv() {
		s.script.Hook(name)
	}
	title := name
	if l.IsDotenv() {
		title = term.Path(l.Dir) + "/" + name
	}
	u := s.st.Unload(name, s.env, s.defs, s.table)
	s.script.Undo(u)
	if silent {
		return
	}
	s.say(title, "unloaded")
	if len(u.Kept) > 0 {
		warn("kept %s: changed since %s was loaded", strings.Join(u.Kept, ", "), name)
	}
}

// file finds a profile's file for this shell.
func (s *session) file(name string) (string, error) {
	path, err := profile.Find(s.cfg, name, currentShell())
	if err != nil {
		return "", &problem{title: err.Error(), try: []string{"pz ls", "pz new " + name}}
	}
	return path, nil
}

// load plans loading a profile after the current step.
func (s *session) load(name, file, mode string) {
	s.sources = append(s.sources, source{name, file, mode})
}

// loadShared plans the shared profile, unless it is loaded or planned.
func (s *session) loadShared(mode string) {
	name := s.cfg.SharedProfile()
	if name == "" || s.st.Find(name) != nil ||
		slices.ContainsFunc(s.sources, func(x source) bool { return x.name == name }) {
		return
	}
	file, err := s.file(name)
	if err != nil {
		warn("shared: %v", err)
		return
	}
	s.load(name, file, mode)
}

// saveState adds the code that stores the state in the shell.
func (s *session) saveState() {
	s.script.Set(state.Env, s.st.Encode())
	names := s.chosen()
	labels := make([]string, len(names))
	for i, n := range names {
		labels[i] = profile.Label(s.cfg, n)
	}
	s.script.Set("PZ_PROFILE", strings.Join(names, "+"))
	s.script.Set("PZ_LABEL", strings.Join(labels, "+"))
	if s.table != nil {
		s.script.Defs(s.defs)
	}
}

// finish stores the state, then loads the planned profiles, and prints the
// code for the shell to run.
func (s *session) finish(after ...string) error {
	s.saveState()
	for _, x := range s.sources {
		s.script.Source(x.name, x.file, x.mode)
	}
	s.script.Add(after...)
	_, err := fmt.Print(s.script.String())
	return err
}

// chosen returns the loaded profiles without the shared one.
func (s *session) chosen() []string {
	shared := s.cfg.SharedProfile()
	return slices.DeleteFunc(s.st.Profiles(), func(n string) bool { return n == shared })
}

// use loads names. Without stack, they replace the chosen profiles.
func (s *session) use(names []string, stack, shared bool) error {
	names = unique(names)
	files := map[string]string{}
	for _, n := range names { // find everything first, so a typo changes nothing
		f, err := s.file(n)
		if err != nil {
			return err
		}
		files[n] = f
	}
	sharedName := s.cfg.SharedProfile()
	for _, n := range slices.Backward(s.st.Profiles()) {
		switch {
		case slices.Contains(names, n):
			s.unload(n, true) // loading it again is a reload
		case n == sharedName:
			if !shared {
				s.unload(n, true)
			}
		case !stack:
			s.unload(n, false)
		}
	}
	if shared && !slices.Contains(names, sharedName) {
		s.loadShared("")
	}
	for _, n := range names {
		s.load(n, files[n], "")
	}
	s.st.Manual, s.st.Claimed, s.st.Prev = true, false, nil
	return s.finish()
}

// off unloads names, or everything.
func (s *session) off(names []string) error {
	names = unique(names)
	for _, n := range names {
		if s.st.Find(n) == nil {
			return failed([]string{"pz status"}, "%s is not loaded", n)
		}
		if n == state.DotenvName {
			return failed([]string{"pz deny"}, ".env files follow the folder you are in")
		}
	}
	if len(names) == 0 {
		names = s.st.Profiles()
		slices.Reverse(names)
		if len(names) == 0 && !s.quiet {
			term.Stderr.Info("no profile is loaded")
		}
	}
	for _, n := range names {
		s.unload(n, false)
	}
	if len(s.chosen()) == 0 {
		s.st.Manual, s.st.Claimed, s.st.Prev = false, false, nil
		// Stay off in a claimed folder until it is entered again.
		if dir, err := cwd(); err == nil {
			_, s.st.Claim = s.cfg.ProfileForDir(dir)
		}
	}
	return s.finish()
}

// reload loads names again, or everything that is loaded.
func (s *session) reload(names []string) error {
	names = unique(names)
	all := len(names) == 0
	var order []string
	for _, n := range s.st.Profiles() { // keep the stack's order
		if all || slices.Contains(names, n) {
			order = append(order, n)
		}
	}
	if len(order) < len(names) {
		for _, n := range names {
			if !slices.Contains(order, n) {
				return failed([]string{"pz status"}, "%s is not loaded", n)
			}
		}
	}
	if all && len(s.st.Layers) == 0 {
		return failed([]string{"pz ls"}, "nothing is loaded")
	}
	for _, n := range order {
		f, err := s.file(n)
		if err != nil {
			return err
		}
		s.load(n, f, "")
	}
	if !all {
		for _, n := range slices.Backward(order) {
			s.unload(n, true)
		}
		return s.finish()
	}
	for _, l := range slices.Backward(slices.Clone(s.st.Layers)) {
		s.unload(l.Name, true)
	}
	s.st.Blocked = ""
	return s.finish("_pz_hook")
}

// follow applies the folder rules to the state: it returns the profiles
// that belong here, and whether they differ from what is loaded.
func (s *session) follow(dir string) (names []string, change bool) {
	if s.st.Manual {
		return nil, false
	}
	name, claim := s.cfg.ProfileForDir(dir)
	if claim == s.st.Claim {
		return nil, false
	}
	loaded := s.chosen()
	if claim != "" { // entered a claimed folder
		if !s.st.Claimed {
			s.st.Prev = loaded
		}
		s.st.Claim, s.st.Claimed = claim, true
		return []string{name}, true
	}
	was, prev := s.st.Claimed, s.st.Prev
	s.st.Claim, s.st.Claimed, s.st.Prev = "", false, nil
	if !was {
		return loaded, true
	}
	switch s.cfg.Settings.OnLeave {
	case config.LeaveKeep:
		return loaded, true
	case config.LeaveDefault:
		if d := s.cfg.DefaultProfile(); d != "" {
			return []string{d}, true
		}
		return nil, true
	}
	return prev, true
}

// switchTo plans the move from the chosen profiles to names. Profiles that
// can not be loaded are reported and skipped.
func (s *session) switchTo(names []string, mode string) {
	for _, n := range slices.Backward(s.chosen()) {
		if !slices.Contains(names, n) {
			s.unload(n, mode != "")
		}
	}
	if len(names) > 0 {
		s.loadShared(mode)
	}
	for _, n := range names {
		if s.st.Find(n) != nil {
			continue
		}
		f, err := s.file(n)
		if err != nil {
			warn("%v", err)
			continue
		}
		s.load(n, f, mode)
	}
}

// cd plans the profile switch for the current folder.
func (s *session) cd() error {
	dir, err := cwd()
	if err != nil {
		return err
	}
	if names, change := s.follow(dir); change {
		s.switchTo(names, "")
	}
	return s.finish()
}

// hook handles a folder change. If a profile has to change it asks the
// shell to run the full plan, then to come back for the .env.
func (s *session) hook(recheck bool) error {
	dir, err := cwd()
	if err != nil {
		return nil // the folder is gone
	}
	probe := *s
	copied := *s.st
	probe.st = &copied
	if _, change := probe.follow(dir); change {
		fmt.Println("_pz_plan cd && _pz_hook")
		return nil
	}
	before := s.st.Encode()
	s.dotenv(dir, recheck)
	if s.st.Encode() == before {
		return nil
	}
	return s.finish()
}

// dotenv plans loading and unloading .env files for dir.
func (s *session) dotenv(dir string, recheck bool) {
	cur := s.st.Find(state.DotenvName)
	m := dotenv.Find(s.cfg, dir)
	same := m != nil && cur != nil && cur.Dir == m.Dir && cur.Rule == m.Rule
	if same && !recheck {
		s.st.Blocked = ""
		return
	}
	var c *dotenv.Content
	if m != nil {
		var err error
		if c, err = m.Read(); err != nil {
			warn("%v", err)
			c = nil
		}
	}
	if c != nil && !c.Trusted(s.cfg) {
		if id := c.ID(); id != s.st.Blocked {
			s.st.Blocked = id
			term.Stderr.Info(fmt.Sprintf("%s is not loaded: you have not allowed it yet", term.Path(c.Files[len(c.Files)-1])))
			term.Stderr.Next("pz allow")
		}
		c = nil
	} else {
		s.st.Blocked = ""
	}
	if same && c != nil {
		return
	}
	s.unload(state.DotenvName, c != nil)
	if c != nil {
		s.loadDotenv(c)
	}
}

// loadDotenv plans setting the variables of c. The files are data: nothing
// in them is run.
func (s *session) loadDotenv(c *dotenv.Content) {
	pairs, err := c.Pairs(func(k string) string { return s.env[k] })
	if err != nil {
		warn("%v (not loaded)", err)
		return
	}
	after := maps.Clone(s.env)
	var skipped []string
	for _, p := range pairs {
		if !state.Tracked(p.Key) || !dotenv.AllowedKey(p.Key) {
			skipped = append(skipped, p.Key)
			continue
		}
		after[p.Key] = p.Value
	}
	if len(skipped) > 0 {
		warn("%s: ignored %s (a .env can not set these)", term.Path(c.Dir), strings.Join(unique(skipped), ", "))
	}
	l := state.Layer{Name: state.DotenvName, Dir: c.Dir, Rule: c.Rule, Vars: state.DiffEnv(s.env, after)}
	for _, v := range l.Vars {
		s.script.Add(shell.Export(v.Key, *v.New))
	}
	s.env = after
	s.st.Layers = append(s.st.Layers, l)
	names := make([]string, len(c.Files))
	for i, f := range c.Files {
		names[i] = term.Path(f)
	}
	s.say(strings.Join(names, ", "), summary(l))
}

// startup plans what a new shell gets.
func (s *session) startup(person bool) error {
	dir, err := cwd()
	if err != nil {
		dir = "/"
	}
	s.quiet = s.quiet || !person
	mode := ""
	if s.quiet {
		mode = "quiet"
	}

	// A child shell has the variables of its parent but not the aliases and
	// functions. Take every layer out, then load the same profiles again.
	if len(s.st.Layers) > 0 {
		shared := s.cfg.SharedProfile()
		hadShared := s.st.Find(shared) != nil
		names := s.chosen()
		if to, change := s.follow(dir); change {
			names = to
		}
		for _, l := range slices.Backward(slices.Clone(s.st.Layers)) {
			s.unload(l.Name, true)
		}
		if hadShared {
			s.loadShared("reload")
		}
		s.switchTo(names, "reload")
		return s.finish("_pz_hook")
	}

	s.st = &state.State{Blocked: s.st.Blocked}
	s.loadShared(mode)
	set := s.cfg.Settings
	def := s.cfg.DefaultProfile()
	names, claimed := s.follow(dir)
	if claimed {
		if def != "" && set.Startup == config.StartupDefault {
			s.st.Prev = []string{def}
		}
		s.switchTo(names, mode)
		return s.finish("_pz_hook")
	}
	start := set.Startup
	if start == config.StartupPrompt && !person {
		start = config.StartupDefault
	}
	switch start {
	case config.StartupDefault:
		if def != "" {
			s.switchTo([]string{def}, mode)
		}
	case config.StartupPrompt:
		name, err := s.pick(def)
		switch {
		case errors.Is(err, picker.ErrCancelled):
			term.Stderr.Info("no profile loaded")
			term.Stderr.Next("pz use")
		case err != nil:
			warn("%v", err)
		default:
			s.switchTo([]string{name}, mode)
			s.st.Manual = true
		}
	case config.StartupNotice:
		if person {
			term.Stderr.Info("no profile loaded")
			term.Stderr.Next("pz use")
		}
	}
	return s.finish("_pz_hook")
}

// pick asks the person to choose a profile.
func (s *session) pick(preselect string) (string, error) {
	infos, err := profile.List(s.cfg, currentShell())
	if err != nil {
		return "", err
	}
	var opts []picker.Option
	for _, i := range infos {
		if i.Enabled && i.Path != "" && !i.Config.Shared {
			opts = append(opts, picker.Option{Name: i.Name, Description: i.Config.Description})
		}
	}
	if len(opts) == 0 {
		return "", failed([]string{"pz new <name>"}, "no profiles to choose from")
	}
	return picker.Pick("Choose a profile", opts, preselect, time.Duration(s.cfg.Settings.PromptTimeout)*time.Second)
}

// summary describes a layer: "+2 vars · ~1 var · 1 alias".
func summary(l state.Layer) string {
	var added, changed, removed int
	for _, v := range l.Vars {
		switch {
		case v.Old == nil:
			added++
		case v.New == nil:
			removed++
		default:
			changed++
		}
	}
	var parts []string
	count := func(sign string, n int, one, many string) {
		if n == 1 {
			parts = append(parts, sign+"1 "+one)
		} else if n > 1 {
			parts = append(parts, fmt.Sprintf("%s%d %s", sign, n, many))
		}
	}
	count("+", added, "var", "vars")
	count("~", changed, "var", "vars")
	count("-", removed, "var", "vars")
	count("", len(l.Aliases), "alias", "aliases")
	count("", len(l.Funcs), "function", "functions")
	if len(parts) == 0 {
		return "no changes"
	}
	return strings.Join(parts, " · ")
}

// unique returns names without repeats, keeping the first of each.
func unique(names []string) []string {
	var out []string
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}
