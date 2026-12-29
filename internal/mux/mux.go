// Package mux works with Rex, tmux and herdr, and with the agent in one of their terminals.
package mux

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Place is a terminal: which multiplexer it is in, and which pane.
type Place struct {
	Mux     string `json:"mux,omitempty"`
	Pane    string `json:"pane,omitempty"`
	Server  string `json:"server,omitempty"`
	Cwd     string `json:"cwd,omitempty"`     // where the agent ran
	Session string `json:"session,omitempty"` // Claude Code's session id
}

// Here is this terminal, or nil. tmux first: it is the one started inside the others.
func Here() *Place {
	env := os.Getenv
	if job := env("CLAUDE_JOB_DIR"); job != "" {
		env = shownBy(filepath.Base(job))
	}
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

// shownBy reads the environment of the Claude Code session that shows this one from the background. Its own names whichever terminal
// started the helper, often another agent's. Unknown gives nothing, since a wrong terminal could get the user's approval.
func shownBy(job string) func(string) string {
	found, _ := filepath.Glob(filepath.Join(store.ClaudeDir(), "sessions", "*.json"))
	for _, f := range found {
		var s struct {
			PID         int
			ParkedJobID string
		}
		if store.Load(f, &s) && s.PID > 0 && s.ParkedJobID == job {
			lines, _ := proc.Run([]string{"ps", "eww", "-o", "command=", "-p", fmt.Sprint(s.PID)}, os.Environ(), 5*time.Second)
			said := strings.Join(lines, " ")
			return func(key string) string {
				if m := regexp.MustCompile(` ` + key + `=(\S+)`).FindStringSubmatch(said); m != nil {
					return m[1]
				}
				return ""
			}
		}
	}
	return func(string) string { return "" }
}

func LoadPlace(p string) *Place {
	var at Place
	if !store.Load(p, &at) || at.Mux == "" {
		return nil
	}
	return &at
}

func AgentAt(d string) *Place { return LoadPlace(filepath.Join(d, ".agent.json")) }

func ViewAt(d string) *Place { return LoadPlace(filepath.Join(d, ".view.json")) }

func (p *Place) ID() string {
	if p == nil {
		return ""
	}
	return p.Pane
}

// Link remembers where the agent runs. wait and changed call this too, so a restarted agent links itself.
func Link(d string) (*Place, error) {
	at := Here()
	if at == nil || at.Pane == ViewAt(d).ID() {
		return at, nil
	}
	was := AgentAt(d)
	at.Cwd, _ = os.Getwd()
	// Set in every command Claude Code runs. Linking by hand has none, which doesn't mean the agent changed.
	at.Session = os.Getenv("CLAUDE_CODE_SESSION_ID")
	if at.Session == "" && was.ID() == at.Pane {
		at.Session = was.Session
	}
	if was == nil || *was != *at {
		return at, store.Save(filepath.Join(d, ".agent.json"), at)
	}
	return at, nil
}

// Listen is Link for an agent that starts to listen. A terminal holds one agent, so a pane it had before lets go.
func Listen(d string) (*Place, error) {
	at, err := Link(d)
	if at == nil || at.Pane == ViewAt(d).ID() {
		return at, err
	}
	for _, other := range store.Panes() {
		if o := AgentAt(other); other != d && o != nil && o.Mux == at.Mux && o.Server == at.Server && o.Pane == at.Pane {
			os.Remove(filepath.Join(other, ".agent.json"))
		}
	}
	return at, err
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
	lines, code := proc.Run(append(argv, args...), env, 10*time.Second)
	return strings.Join(lines, "\n"), code == 0
}

var plain = regexp.MustCompile(`^[\w@%+=:,./-]+$`)

func Quote(args ...string) string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = a
		if !plain.MatchString(a) {
			out[i] = "'" + strings.ReplaceAll(a, "'", `'"'"'`) + "'"
		}
	}
	return strings.Join(out, " ")
}

// Show runs cmd beside the terminal, or in a new tab, and returns the new terminal.
var Show = func(p *Place, cmd []string, label string, tab bool, ratio int, focus bool) (*Place, error) {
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
		return nil, errors.New(p.Mux + ": " + str.Or(out, "could not open a pane"))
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
	return p.tell(append(args, "-t", target, "-P", "-F", "#{pane_id}", Quote(cmd...))...)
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
		out, ok = p.tell("pane", "run", made, "exec "+Quote(cmd...))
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

func (p *Place) Close() (string, bool) {
	switch p.Mux {
	case "tmux":
		return p.tell("kill-pane", "-t", p.Pane)
	case "rex":
		return p.tell("block", "close", "-s", p.Pane, p.Pane)
	}
	return p.tell("pane", "close", p.Pane)
}

// Zoom makes a pane fill its window, or puts it back.
var Zoom = func(p *Place) bool {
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

func (p *Place) IsOpen() bool {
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

// GoTo moves the human to the agent's terminal. Returns an error or "".
var GoTo = func(p *Place) string {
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
