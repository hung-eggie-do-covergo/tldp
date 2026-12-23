package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Place is a terminal: which multiplexer it is in, and which pane.
type Place struct {
	Mux     string `json:"mux,omitempty"`
	Pane    string `json:"pane,omitempty"`
	Server  string `json:"server,omitempty"`
	Cwd     string `json:"cwd,omitempty"`     // where the agent ran
	Session string `json:"session,omitempty"` // Claude Code's session id
}

// Who is the agent in a terminal. State is working, idle, blocked, running (can't tell which) or gone.
type Who struct {
	State, Name, Msg string
	New              bool    // gone, but never seen either: nobody started it yet
	screen           *string // tmux: what was on it last time
}

var shells = []string{"sh", "bash", "zsh", "fish", "dash", "ksh", "nu", "login"}

func isShell(name string) bool { return slices.Contains(shells, strings.TrimLeft(name, "-")) }

// here is this terminal, or nil. tmux first: it is the one started inside the others.
func here() *Place {
	env := os.Getenv
	if env("TMUX") != "" && env("TMUX_PANE") != "" {
		return &Place{Mux: "tmux", Pane: env("TMUX_PANE"), Server: strings.Split(env("TMUX"), ",")[0]}
	}
	if env("HERDR_PANE_ID") != "" {
		return &Place{Mux: "herdr", Pane: env("HERDR_PANE_ID"), Server: env("HERDR_SOCKET_PATH")}
	}
	if env("REX_BLOCK") != "" {
		return &Place{Mux: "rex", Pane: env("REX_BLOCK"), Server: env("REX_SERVER")}
	}
	return nil
}

func loadPlace(p string) *Place {
	var at Place
	if !load(p, &at) || at == (Place{}) {
		return nil
	}
	return &at
}

func agentAt(d string) *Place { return loadPlace(filepath.Join(d, ".agent.json")) }
func viewAt(d string) *Place  { return loadPlace(filepath.Join(d, ".view.json")) }

func (p *Place) id() string {
	if p == nil {
		return ""
	}
	return p.Pane
}

// link remembers where the agent runs. wait and changed call this too, so a restarted agent links itself.
func link(d string) (*Place, error) {
	at := here()
	if at == nil || at.Pane == viewAt(d).id() {
		return at, nil
	}
	was := agentAt(d)
	at.Cwd, _ = os.Getwd()
	// Set in every command Claude Code runs. Linking by hand has none, which doesn't mean the agent changed.
	at.Session = os.Getenv("CLAUDE_CODE_SESSION_ID")
	if at.Session == "" && was.id() == at.Pane {
		at.Session = was.Session
	}
	if was == nil || *was != *at {
		return at, save(filepath.Join(d, ".agent.json"), at)
	}
	return at, nil
}

// tell runs a command of the terminal's multiplexer: its output and whether it worked.
func (p *Place) tell(args ...string) (string, bool) {
	env, argv := os.Environ(), []string{p.Mux}
	switch {
	case p.Mux == "tmux":
		argv = append(argv, "-S", p.Server)
	case p.Server != "" && p.Mux == "rex":
		env = append(env, "REX_SERVER="+p.Server)
	case p.Server != "":
		env = append(env, "HERDR_SOCKET_PATH="+p.Server)
	}
	lines, code := run(append(argv, args...), env, 10*time.Second)
	return strings.Join(lines, "\n"), code == 0
}

var plain = regexp.MustCompile(`^[\w@%+=:,./-]+$`)

func quote(args ...string) string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = a
		if !plain.MatchString(a) {
			out[i] = "'" + strings.ReplaceAll(a, "'", `'"'"'`) + "'"
		}
	}
	return strings.Join(out, " ")
}

// show runs cmd beside the terminal, or in a new tab, and returns the new terminal.
var show = func(p *Place, cmd []string, label string, tab bool, ratio int, focus bool) (*Place, error) {
	var out, made string
	var ok bool
	switch p.Mux {
	case "tmux":
		out, ok = p.tmuxShow(cmd, label, tab, ratio, focus)
		made = out
	case "rex":
		args := []string{"split", "-b", p.Pane, "--ratio", fmt.Sprint(ratio)}
		if tab {
			args = []string{"window", "new", label, "-s", p.Pane}
		}
		out, ok = p.tell(append(append(args, fmt.Sprintf("--focus=%t", focus), "--json", "--"), cmd...)...)
		made = created(out, "block_ids", 0)
	default:
		out, made, ok = p.herdrShow(cmd, label, tab, ratio, focus)
	}
	// Keys and close go to this id later; the agent's own terminal must never end up here.
	if !ok || made == "" || made == p.Pane {
		return nil, errors.New(p.Mux + ": " + or(out, "could not open a pane"))
	}
	return &Place{Mux: p.Mux, Pane: made, Server: p.Server}, nil
}

func (p *Place) tmuxShow(cmd []string, label string, tab bool, ratio int, focus bool) (string, bool) {
	target, args := p.Pane, []string{"split-window", "-h", "-l", fmt.Sprintf("%d%%", ratio)}
	if tab {
		target, _ = p.tell("display-message", "-p", "-t", p.Pane, "#{window_id}")
		args = []string{"new-window", "-a", "-n", label}
	}
	if !focus {
		args = append(args, "-d")
	}
	return p.tell(append(args, "-t", target, "-P", "-F", "#{pane_id}", quote(cmd...))...)
}

func (p *Place) herdrShow(cmd []string, label string, tab bool, ratio int, focus bool) (out, made string, ok bool) {
	flag := "--no-focus"
	if focus {
		flag = "--focus"
	}
	if tab {
		out, ok = p.tell("tab", "create", "--label", label, "--workspace", strings.Split(p.Pane, ":")[0], flag)
		made = created(out, "result", "root_pane", "pane_id")
	} else {
		out, ok = p.tell("pane", "split", p.Pane, "--direction", "right", "--ratio", fmt.Sprint(1-float64(ratio)/100), flag)
		made = created(out, "result", "pane", "pane_id")
	}
	if ok && made != "" {
		out, ok = p.tell("pane", "run", made, "exec "+quote(cmd...))
	}
	return
}

// created digs a new pane's id out of a JSON reply.
func created(out string, path ...any) string {
	var found any
	if json.Unmarshal([]byte(out), &found) != nil {
		return ""
	}
	for _, key := range path {
		switch k := key.(type) {
		case string:
			m, _ := found.(map[string]any)
			found = m[k]
		case int:
			l, _ := found.([]any)
			if k >= len(l) {
				return ""
			}
			found = l[k]
		}
	}
	id, _ := found.(string)
	return id
}

func (p *Place) close() (string, bool) {
	switch p.Mux {
	case "tmux":
		return p.tell("kill-pane", "-t", p.Pane)
	case "rex":
		return p.tell("block", "close", "-s", p.Pane, p.Pane)
	}
	return p.tell("pane", "close", p.Pane)
}

// zoom makes a pane fill its window, or puts it back.
var zoom = func(p *Place) bool {
	if p == nil {
		return false
	}
	args := []string{"pane", "zoom", p.Pane}
	switch p.Mux {
	case "tmux":
		args = []string{"resize-pane", "-Z", "-t", p.Pane}
	case "rex":
		args = []string{"block", "zoom", "-s", p.Pane, p.Pane}
	}
	_, ok := p.tell(args...)
	return ok
}

func (p *Place) isOpen() bool {
	if p == nil {
		return false
	}
	args := []string{"pane", "get", p.Pane}
	switch p.Mux {
	case "tmux":
		args = []string{"display-message", "-p", "-t", p.Pane, "#{pane_id}"}
	case "rex":
		args = []string{"block", "inspect", "-s", p.Pane, p.Pane, "--json"}
	}
	out, ok := p.tell(args...)
	return ok && strings.Contains(out, p.Pane)
}

// goTo moves the human to the agent's terminal. Returns an error or "".
var goTo = func(p *Place) string {
	var out string
	var ok bool
	switch p.Mux {
	case "rex":
		out, ok = p.tell("focus", "-s", p.Pane, p.Pane)
	case "tmux":
		out, ok = p.tell("switch-client", "-t", p.Pane, ";", "select-window", "-t", p.Pane, ";", "select-pane", "-t", p.Pane)
	default:
		out, ok = p.tell("agent", "focus", p.Pane)
	}
	if ok {
		return ""
	}
	return out
}

var onlyShells = regexp.MustCompile(`^\d+ (?:background )?shells? still running$`)

var gone = Who{State: "gone"}

// agent looks at who is in a terminal. last: what it found before.
func (p *Place) agent(last *Who) *Who {
	switch p.Mux {
	case "tmux":
		return p.tmuxAgent(last)
	case "herdr":
		return p.herdrAgent()
	}
	return p.rexAgent(last)
}

func (p *Place) tmuxAgent(last *Who) *Who {
	out, ok := p.tell("display-message", "-p", "-t", p.Pane, "#{pane_id}|#{pane_dead}|#{pane_current_command}|#{pane_title}")
	parts := strings.SplitN(out, "|", 4)
	if !ok || len(parts) < 4 || parts[0] != p.Pane || parts[1] != "0" || isShell(parts[2]) {
		return new(gone)
	}
	command, title := parts[2], parts[3]
	// tmux has no agent state; agents animate while they work, so a still screen means idle.
	screen, _ := p.tell("capture-pane", "-p", "-t", p.Pane)
	who := &Who{State: "running", Name: title, screen: &screen}
	if last != nil && last.screen != nil {
		who.State = "working"
		if *last.screen == screen {
			who.State = "idle"
		}
	}
	if who.State != "working" && parseAsk(screen) != nil {
		who.State = "blocked"
	}
	host, _ := os.Hostname()
	if title == "" || title == host || title == strings.Split(host, ".")[0] { // an unset title is the host name
		who.Name = command
	}
	return who
}

func (p *Place) herdrAgent() *Who {
	out, _ := p.tell("pane", "get", p.Pane)
	var reply struct {
		Result struct {
			Pane struct {
				Agent, Title string
				Status       string `json:"agent_status"`
			}
		}
	}
	if json.Unmarshal([]byte(out), &reply) != nil || reply.Result.Pane.Agent == "" {
		return new(gone)
	}
	found := reply.Result.Pane
	state := "running"
	switch found.Status {
	case "done":
		state = "idle"
	case "working", "idle", "blocked":
		state = found.Status
	}
	return &Who{State: state, Name: found.Agent, Msg: found.Title}
}

func (p *Place) rexAgent(last *Who) *Who {
	out, _ := p.tell("block", "call", "-s", p.Pane, "-b", p.Pane, "program_status", "{}")
	var reply struct {
		Records *[]struct {
			ID              any
			State, Msg, App string
		}
	}
	if json.Unmarshal([]byte(out), &reply) != nil || reply.Records == nil {
		if last == nil || strings.Contains(out, "not found") {
			return new(gone)
		}
		return last // Rex didn't answer; that says nothing about the agent
	}
	for _, x := range *reply.Records {
		if x.ID != nil && x.ID != "" {
			continue
		}
		state := "idle"
		// Claude Code calls it working while only its background commands run, which is how a waiting agent looks.
		if (x.State == "working" || x.State == "blocked") && !onlyShells.MatchString(x.Msg) {
			state = x.State
		}
		return &Who{State: state, Name: clean(or(x.App, "agent")), Msg: clean(x.Msg)}
	}
	// It reports no agent, so go by the program that runs there.
	out, _ = p.tell("block", "call", "-s", p.Pane, "-b", p.Pane, "process", "{}")
	var process struct{ Foreground struct{ Name string } }
	if json.Unmarshal([]byte(out), &process) != nil || process.Foreground.Name == "" || isShell(process.Foreground.Name) {
		return new(gone)
	}
	return &Who{State: "running", Name: clean(process.Foreground.Name)}
}

// poke types into the agent's terminal, for an agent that isn't running wait. Returns what to tell the human.
var poke = func(p *Place, state, name string) string {
	said, ok := typeIn(p, state, fmt.Sprintf("New note for you: run `tldp wait %s` to read it.", name))
	if ok && said == "" {
		return "poked"
	}
	return said
}

// typeIn enters text in the agent's terminal as if the human typed it. said is what they should know, if anything.
var typeIn = func(p *Place, state, text string) (said string, ok bool) {
	// Enter could approve an open question, and a shell would run the text as a command.
	if state == "gone" {
		return "the agent is gone", false
	}
	if state == "blocked" {
		return "the agent is asking you something, answer that first (g)", false
	}
	var out string
	switch p.Mux {
	case "tmux": // can't see an open question here, so the human presses Enter
		if out, ok = p.tell("send-keys", "-t", p.Pane, "-l", text); ok {
			return "typed into the agent's terminal, press Enter there (g)", true
		}
	case "herdr":
		out, ok = p.tell("agent", "prompt", p.Pane, text)
	default:
		if out, ok = p.tell("send", "-s", p.Pane, "-b", p.Pane, text); ok {
			out, ok = p.tell("send-key", "-s", p.Pane, "-b", p.Pane, "enter")
		}
	}
	if ok {
		return "", true
	}
	return out, false
}

var threadCount = regexp.MustCompile(`(\d+) open thread`)

// alertNews says what a check's change means to the human, or "". Quiet progress is left out; it is on the pane.
func alertNews(old, new *Entry) string {
	if old == nil || new.Val == nil || old.Val == nil || *old.Val == *new.Val {
		return ""
	}
	if !isPR(new.Cmd) {
		if colour(*new.Val, new.Code) == "bad" {
			return *new.Val
		}
		return ""
	}
	if new.Code != 0 {
		return ""
	}
	news := []string{}
	for _, p := range without(strings.Split(*new.Val, sep), strings.Split(*old.Val, sep)) {
		if partStyle(p) == "alarm" || p == "approved" || p == "merged" {
			news = append(news, p)
		}
	}
	threads := func(v string) (n int) {
		if m := threadCount.FindStringSubmatch(v); m != nil {
			fmt.Sscan(m[1], &n)
		}
		return
	}
	if threads(*new.Val) > threads(*old.Val) {
		news = append(news, "new review comments")
	}
	return strings.Join(news, ", ")
}

// alert notifies the human. Returns escape codes for the pane to print; tmux and herdr are also told directly.
var alert = func(p *Place, title, text string) string {
	title, text = clean(title), clean(text)
	code := fmt.Sprintf("\033]9;tldp: %s: %s\007", title, text) // shown by Rex, iTerm2, Ghostty, WezTerm and kitty
	if p != nil && p.Mux == "herdr" {
		go guard(func() { p.tell("notification", "show", title, "--body", text) })
		return ""
	}
	if p != nil && p.Mux == "tmux" {
		// Doubled, or tmux would run a #(command) hidden in the text.
		said := strings.NewReplacer("#", "##", "%", "%%").Replace(fmt.Sprintf("tldp: %s: %s", title, text))
		// Later, because tmux drops the desktop notification if its message line is already up.
		time.AfterFunc(600*time.Millisecond, func() { p.tell("display-message", "-d", "5000", "-t", p.Pane, said) })
		return "\a\033Ptmux;" + strings.ReplaceAll(code, "\033", "\033\033") + "\033\\"
	}
	return code
}
