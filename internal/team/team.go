// Package team links an agent that leads others with the ones it delegated to.
package team

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

func dir(name string) string { return filepath.Join(store.Root, name) }

func exists(name string) bool {
	return name != "" && !strings.Contains(name, "/") && store.Exists(filepath.Join(dir(name), "STATUS.md"))
}

// Make gives the folder of a pane, with the steps and notes that are there already.
func Make(name, title string) (d string, err error) {
	d = dir(name)
	if err = os.MkdirAll(d, 0o755); err != nil {
		return
	}
	if doc := filepath.Join(d, "STATUS.md"); !store.Exists(doc) {
		if err = store.Write(doc, fmt.Sprintf("# %s\n\n%s\n", str.Or(title, name), status.NoSteps)); err != nil {
			return
		}
	}
	f, err := store.OpenLock(filepath.Join(d, "INBOX.md"))
	if err != nil {
		return
	}
	f.Close()
	return d, store.Write(filepath.Join(d, ".path"), os.Getenv("PATH"))
}

// Lead gives the name of the pane that leads this one, or "".
func Lead(d string) string {
	if name := strings.TrimSpace(store.Read(filepath.Join(d, ".lead"))); exists(name) {
		return name
	}
	return ""
}

// Names gives the agents a pane leads. Each is a check of the lead, so its news wakes the lead as any other.
func Names(d string) (names []string) {
	for _, c := range checks.List(d) {
		if name := checks.MemberOf(c.Cmd); exists(name) {
			names = append(names, name)
		}
	}
	return
}

func Join(lead, name string) (now string, err error) {
	if old := Lead(dir(name)); old != "" && old != lead {
		Leave(old, name)
	}
	if err := store.Write(filepath.Join(dir(name), ".lead"), lead+"\n"); err != nil {
		return "", err
	}
	e, err := checks.Start(dir(lead), name, checks.MemberCmd(name))
	if err != nil {
		return "", err
	}
	return str.Or(e.Value(), e.Error), nil
}

func Leave(lead, name string) (known bool, err error) {
	if Lead(dir(name)) == lead {
		os.Remove(filepath.Join(dir(name), ".lead"))
	}
	return checks.Change(dir(lead), name, nil)
}

// Tell lets the lead know what the human did with one of its agents. heard: it wakes the lead.
func Tell(d, text string) {
	if lead := Lead(d); lead != "" {
		store.AddNote(dir(lead), store.UserName("human"), "About your agent "+filepath.Base(d)+", which knows this already: "+text+
			"\nNothing to do, unless it changes your plan or what the others work on.")
	}
}

// Member is one delegated agent, as its lead sees it.
type Member struct {
	Name, Title string
	Who         *mux.Who // nil: not linked to a terminal yet
	Done, All   int
	Doing       string   // the step marked [~]
	Yours       []string // what waits for the human
	Unread      bool
	Expects     bool // something will wake it
}

// Look says how an agent is doing. last is who was seen there before, if anyone was.
func Look(name string, last *mux.Who) Member {
	d := dir(name)
	doc, _ := status.CutLogs(status.Read(d))
	m := Member{Name: name, Title: status.Title(doc, name)}
	m.Done, m.All = status.Marks(doc)
	for i := range doc {
		s := status.StepAt(doc, i)
		if s == nil || s.Done() {
			continue
		}
		if s.Yours {
			m.Yours = append(m.Yours, s.Text)
		} else if s.Mark == '~' && m.Doing == "" {
			m.Doing = s.Text
		}
	}
	size, seen := store.Unread(d)
	m.Unread = size > seen
	m.Expects = store.Watching(d) || m.Doing != "" && store.Listening(d)
	if at := mux.AgentAt(d); at != nil && at.Mux != "" {
		m.Who = at.Agent(last)
	}
	return m
}

func All(d string, last []Member) []Member {
	return proc.Each(Names(d), func(name string) Member {
		var who *mux.Who
		for _, m := range last {
			if m.Name == name {
				who = m.Who
			}
		}
		return Look(name, who)
	})
}

// State says in a few words how it is doing. checks.MemberNews knows which of these the lead should hear of.
func (m Member) State() string {
	open := "with " + str.Plural(m.All-m.Done, "step") + " open"
	if m.All == 0 && m.Who != nil && len(m.Yours) == 0 && m.Who.State != "blocked" { // it keeps no list
		switch m.Who.State {
		case "gone":
			return "exited"
		case "idle":
			return "idle"
		}
		return "working"
	}
	finished := m.All > 0 && m.Done == m.All
	switch {
	case m.Who == nil:
		return "not started"
	case m.Who.State == "blocked":
		return "asks the user something"
	case m.Who.State == "gone" && !finished:
		return "exited " + open
	case m.Who.State != "idle" && m.Who.State != "gone":
		return fmt.Sprintf("working %d/%d", m.Done, m.All)
	case finished:
		return fmt.Sprintf("finished %d/%d", m.Done, m.All)
	case len(m.Yours) > 0:
		return "waits for the user: " + m.Yours[0]
	case m.Expects:
		return fmt.Sprintf("waiting %d/%d", m.Done, m.All)
	}
	return "stopped " + open
}

// StateOf is for a check, which sees the agent only once a run. tmux tells working from idle by a moving screen.
func StateOf(name string) string {
	m := Look(name, nil)
	if m.Who != nil && m.Who.State == "running" {
		time.Sleep(1500 * time.Millisecond)
		m = Look(name, m.Who)
	}
	return m.State()
}

// Brief tells the lead how all its agents are doing.
func Brief(d string) (text string) {
	names := Names(d)
	for i, state := range proc.Each(names, StateOf) {
		w := dir(names[i])
		doc := status.Read(w)
		m := Member{}
		text += names[i] + ": " + state
		if title := status.Title(doc, ""); title != "" && title != names[i] {
			text += str.Sep + title
		}
		text += "\n"
		if at := mux.AgentAt(w); at != nil && at.Cwd != "" {
			text += "  works in " + at.Cwd + "\n"
		}
		if size, seen := store.Unread(w); size > seen {
			text += "  has not read its last note\n"
		}
		for j := range doc {
			if s := status.StepAt(doc, j); s != nil && s.Yours && !s.Done() {
				m.Yours = append(m.Yours, s.Text)
			}
		}
		for _, y := range m.Yours {
			text += "  waits for the user: " + y + "\n"
		}
		if open := status.StillOpen(doc); open != "" {
			text += open
		}
	}
	return
}
