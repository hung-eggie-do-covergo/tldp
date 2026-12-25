package mux

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Who is the agent in a terminal. State is working, idle, blocked, running (can't tell which) or gone.
type Who struct {
	State, Name, Msg string
	Guess            bool    // blocked is read off its screen, not reported
	New              bool    // gone, but never seen either: nobody started it yet
	screen           *string // tmux: what was on it last time
}

var shells = []string{"sh", "bash", "zsh", "fish", "dash", "ksh", "nu", "login"}

func isShell(name string) bool { return slices.Contains(shells, strings.TrimLeft(name, "-")) }

var onlyShells = regexp.MustCompile(`^\d+ (?:background )?shells? still running$`)

var gone = Who{State: "gone"}

// Agent looks at who is in a terminal. last: what it found before.
func (p *Place) Agent(last *Who) *Who {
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
	if who.State != "working" && ParseAsk(screen) != nil {
		who.State, who.Guess = "blocked", true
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
		return &Who{State: state, Name: str.Clean(str.Or(x.App, "agent")), Msg: str.Clean(x.Msg)}
	}
	// It reports no agent, so go by the program that runs there.
	out, _ = p.tell("block", "call", "-s", p.Pane, "-b", p.Pane, "process", "{}")
	var process struct{ Foreground struct{ Name string } }
	if json.Unmarshal([]byte(out), &process) != nil || process.Foreground.Name == "" || isShell(process.Foreground.Name) {
		return new(gone)
	}
	return &Who{State: "running", Name: str.Clean(process.Foreground.Name)}
}

// Poke types into the agent's terminal, for an agent that isn't running wait. Returns what to tell the human.
var Poke = func(p *Place, state, name string) string {
	said, ok := TypeIn(p, state, fmt.Sprintf("New note for you: run `tldp wait %s` to read it.", name))
	if ok && said == "" {
		return "poked"
	}
	return said
}

// TypeIn enters text in the agent's terminal as if the human typed it. said is what they should know, if anything.
var TypeIn = func(p *Place, state, text string) (said string, ok bool) {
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

// Alert notifies the human. Returns escape codes for the pane to print; tmux and herdr are also told directly.
var Alert = func(p *Place, title, text string) string {
	title, text = str.Clean(title), str.Clean(text)
	code := fmt.Sprintf("\033]9;tldp: %s: %s\007", title, text) // shown by Rex, iTerm2, Ghostty, WezTerm and kitty
	if p != nil && p.Mux == "herdr" {
		go proc.Guard(func() { p.tell("notification", "show", title, "--body", text) })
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
