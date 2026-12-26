// Package team links an agent that leads others with the ones it delegated to.
package team

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

func exists(name string) bool {
	return name != "" && !strings.Contains(name, "/") && store.Exists(filepath.Join(store.Dir(name), "STATUS.md"))
}

// Make gives the folder of a pane, with the steps and notes that are there already.
func Make(name, title string) (d string, err error) {
	d = store.Dir(name)
	if err = os.MkdirAll(d, 0o755); err != nil {
		return
	}
	if doc := filepath.Join(d, "STATUS.md"); !store.Exists(doc) {
		if err = store.Write(doc, fmt.Sprintf("# %s\n\n%s\n", str.Or(title, name), status.NoSteps)); err != nil {
			return
		}
		if err = status.Keep(d); err != nil {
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
	if d == store.Root { // everyone
		for _, p := range store.Panes() {
			names = append(names, filepath.Base(p))
		}
		return
	}
	for _, c := range checks.List(d) {
		if name := checks.MemberOf(c.Cmd); exists(name) {
			names = append(names, name)
		}
	}
	return
}

func Join(lead, name string) (now string, err error) {
	if old := Lead(store.Dir(name)); old != "" && old != lead {
		Leave(old, name)
	}
	if err := store.Write(filepath.Join(store.Dir(name), ".lead"), lead+"\n"); err != nil {
		return "", err
	}
	e, err := checks.Start(store.Dir(lead), name, checks.MemberCmd(name))
	if err != nil {
		return "", err
	}
	return str.Or(e.Value(), e.Error), nil
}

func Leave(lead, name string) (known bool, err error) {
	if Lead(store.Dir(name)) == lead {
		os.Remove(filepath.Join(store.Dir(name), ".lead"))
	}
	return checks.Change(store.Dir(lead), name, nil)
}

// Tell lets the lead know what the human did with one of its agents.
func Tell(d, text string) {
	if lead := Lead(d); lead != "" {
		store.AddNote(store.Dir(lead), store.UserName("human"), "About your agent "+filepath.Base(d)+", which knows this already: "+text+
			"\nNothing to do, unless it changes your plan or what the others work on.")
	}
}

// Member is one delegated agent, as its lead sees it.
type Member struct {
	Name, Title string
	About       string   // what its work is about
	Who         *mux.Who // nil: not linked to a terminal yet
	Done, All   int      // Done counts what it says is done
	Said        int      // of these, what nothing proves
	Doing       string   // the step marked [~]
	Yours       []string // what waits for the human
	Unread      bool
	Expects     bool     // something will wake it
	Broken      []string // its failing checks
}

// Look says how an agent is doing. last is who was seen there before, if anyone was.
func Look(name string, last *mux.Who) Member {
	d, m := store.Dir(name), Member{Name: name}
	// Before its steps: it ticks the last one and then stops, so the other order could show it stopped with one open.
	if at := mux.AgentAt(d); at != nil {
		m.Who = at.Agent(last)
	}
	status.Enforce(d, nil) // or a step nobody proved could count as done
	doc, _ := status.CutLogs(status.Read(d))
	m.Title = status.Title(doc, name)
	_, m.About = status.CutAbout(doc)
	m.Done, m.Said, m.All = status.Marks(doc)
	m.Done += m.Said
	for i := range doc {
		s := status.StepAt(doc, i)
		if s == nil || s.Done() || s.Said() {
			continue
		}
		if s.Yours {
			m.Yours = append(m.Yours, s.Text)
		} else if s.Mark == '~' && m.Doing == "" {
			m.Doing = s.Text
		}
	}
	m.Unread, m.Broken = store.HasUnread(d), checks.Broken(d)
	m.Expects = store.Watching(d) || m.Doing != "" && store.Listening(d)
	return m
}

func All(d string, last []Member) []Member {
	all := proc.Each(Names(d), func(name string) Member {
		var who *mux.Who
		for _, m := range last {
			if m.Name == name {
				who = m.Who
			}
		}
		return Look(name, who)
	})
	if d == store.Root {
		all = slices.DeleteFunc(all, func(m Member) bool { return m.rank() > 5 })
		slices.SortStableFunc(all, func(a, b Member) int { return a.rank() - b.rank() })
	}
	return all
}

// rank puts those that need the human first. An agent that has exited with nothing left comes out above 5.
func (m Member) rank() int {
	here := m.Who != nil && m.Who.State != "gone"
	switch {
	case here && (m.Who.State == "blocked" || len(m.Yours) > 0):
		return 0
	case here && len(m.Broken) > 0:
		return 1
	case here && m.Unread:
		return 2
	case here && m.Who.State != "idle":
		return 3
	case here:
		return 4
	case m.Done < m.All || m.Unread || len(m.Yours) > 0:
		return 5
	}
	return 6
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

// settled looks once, or twice where that is needed: tmux tells working from idle by a moving screen.
func settled(name string) Member {
	m := Look(name, nil)
	if m.Who != nil && m.Who.State == "running" {
		time.Sleep(1500 * time.Millisecond)
		m = Look(name, m.Who)
	}
	return m
}

func StateOf(name string) string { return settled(name).State() }

// Brief tells the lead how all its agents are doing.
func Brief(d string) (text string) {
	for _, m := range proc.Each(Names(d), settled) {
		w := store.Dir(m.Name)
		text += m.Name + ": " + m.State()
		if m.Title != m.Name {
			text += str.Sep + m.Title
		}
		text += "\n"
		if at := mux.AgentAt(w); at != nil && at.Cwd != "" {
			text += "  works in " + at.Cwd + "\n"
		}
		if m.Said > 0 {
			text += fmt.Sprintf("  %d of those done by its word, not proved\n", m.Said)
		}
		if m.Unread {
			text += "  has not read its last note\n"
		}
		for _, y := range m.Yours {
			text += "  waits for the user: " + y + "\n"
		}
		text += status.StillOpen(status.Read(w))
	}
	return
}
