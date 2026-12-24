package mux

import (
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Found is an agent in some terminal of the same multiplexer.
type Found struct {
	Pane, Label, Cwd string
	Began            time.Time
}

const programs = `claude|codex|opencode|gemini|cursor-agent|copilot|aider|goose|amp|hermes`

var (
	inCommand = regexp.MustCompile(`(?:^|[\s;&|("'/])(?:` + programs + `)(?:$|[\s;&|)"'])`)
	agentRuns = regexp.MustCompile(`^(?:\S*/)?(?:(?:node|bun|python3?)\s+)?(?:\S*/)?(?:` + programs + `)(?:\s|$)`)
)

// NamesAgent says whether a shell command names the program of an agent.
func NamesAgent(cmd string) bool { return inCommand.MatchString(cmd) }

// Agents lists the agents in this one's multiplexer, with when they began. herdr doesn't say enough for that.
var Agents = func(p *Place) []Found {
	switch p.Mux {
	case "rex":
		return p.rexAgents()
	case "tmux":
		return p.tmuxAgents()
	}
	return nil
}

func (p *Place) rexAgents() (found []Found) {
	out, ok := p.tell("block", "ls", "-A", "-q", "--short=false")
	if !ok {
		return
	}
	type at struct {
		Found
		pid int
	}
	all := proc.Each(strings.Fields(out), func(id string) at {
		var reply struct {
			Foreground struct {
				Pid int
				Cwd string
			}
		}
		out, _ := p.tell("block", "call", "-s", id, "-b", id, "process", "{}")
		json.Unmarshal([]byte(out), &reply)
		return at{Found{Pane: id, Cwd: reply.Foreground.Cwd}, reply.Foreground.Pid}
	})
	pids := []string{}
	for _, a := range all {
		if a.pid > 0 {
			pids = append(pids, strconv.Itoa(a.pid))
		}
	}
	running := processes("-p", strings.Join(pids, ","))
	for _, a := range all {
		for _, r := range running {
			if r.pid == a.pid && agentRuns.MatchString(r.command) {
				a.Began = r.began
				found = append(found, a.Found)
			}
		}
	}
	return
}

// Label gives the name a human sees for a terminal, or "".
func (p *Place) Label(pane string) string {
	if p.Mux == "tmux" {
		out, _ := p.tell("display-message", "-p", "-t", pane, "#{window_name}")
		return out
	}
	var at struct {
		Block struct {
			Label  string
			Window string `json:"window_id"`
		}
	}
	out, _ := p.tell("block", "inspect", "-s", pane, pane, "--json")
	json.Unmarshal([]byte(out), &at)
	if l := at.Block.Label; l != "" && l != "shell" {
		return l
	}
	var windows struct {
		Windows []struct {
			ID    string `json:"window_id"`
			Label string
		}
	}
	out, _ = p.tell("window", "ls", "-s", pane, "--json")
	json.Unmarshal([]byte(out), &windows)
	for _, w := range windows.Windows {
		if w.ID == at.Block.Window {
			return w.Label
		}
	}
	return ""
}

func (p *Place) tmuxAgents() (found []Found) {
	out, ok := p.tell("list-panes", "-a", "-F", "#{pane_id}|#{pane_tty}|#{pane_current_path}")
	if !ok {
		return
	}
	ttys := []string{}
	for _, l := range str.Lines(out) {
		if parts := strings.SplitN(l, "|", 3); len(parts) == 3 {
			ttys = append(ttys, strings.TrimPrefix(parts[1], "/dev/"))
		}
	}
	running := processes("-t", strings.Join(ttys, ","))
	for _, l := range str.Lines(out) {
		parts := strings.SplitN(l, "|", 3)
		for _, r := range running {
			if len(parts) == 3 && "/dev/"+r.tty == parts[1] && agentRuns.MatchString(r.command) {
				found = append(found, Found{Pane: parts[0], Cwd: parts[2], Began: r.began})
				break
			}
		}
	}
	return
}

type process struct {
	pid          int
	tty, command string
	began        time.Time
}

func processes(which, list string) (all []process) {
	if list == "" {
		return
	}
	lines, _ := proc.Run([]string{"ps", "-o", "pid=,tty=,lstart=,command=", which, list}, append(os.Environ(), "LC_ALL=C"), 10*time.Second)
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) < 8 {
			continue
		}
		pid, _ := strconv.Atoi(f[0])
		began, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.Join(f[2:7], " "), time.Local)
		if err == nil {
			all = append(all, process{pid, f[1], strings.Join(f[7:], " "), began})
		}
	}
	return
}
