package team

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/session"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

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

// Finder notices the agents that a lead starts, so that nobody has to register them.
type Finder struct {
	record session.Launches
	known  int
	looked time.Time
}

const lookEvery = 15 * time.Second // while a command that may start an agent still runs

// Look adopts the agents that the lead's own commands started, and lets go of those that left nothing behind.
func (f *Finder) Look(d string, team []Member) {
	f.tidy(d, team)
	at := mux.AgentAt(d)
	if at == nil || at.Mux == "" {
		return
	}
	f.record.Read(at.Session)
	if len(f.record.All) == 0 || len(f.record.All) == f.known && (f.settled() || time.Since(f.looked) < lookEvery) {
		return
	}
	f.known, f.looked = len(f.record.All), time.Now()
	for _, a := range mux.Agents(at) {
		if a.Pane != at.Pane && slices.ContainsFunc(f.record.All, func(l *session.Launch) bool { return l.Started(a) }) {
			adopt(d, at, a)
		}
	}
}

// settled says that every such command had ended when the terminals were last looked at.
func (f *Finder) settled() bool {
	return !slices.ContainsFunc(f.record.All, func(l *session.Launch) bool { return l.EndsAfter(f.looked) })
}

func adopt(d string, at *mux.Place, a mux.Found) {
	seen, done, id := filepath.Join(d, ".found.json"), []string{}, a.Pane+" "+a.Began.UTC().Format(time.RFC3339)
	store.Load(seen, &done)
	if slices.Contains(done, id) { // dropped since, or already here
		return
	}
	lead := filepath.Base(d)
	name := linked(a.Pane)
	if name == "" {
		name = free(str.Or(at.Label(a.Pane), filepath.Base(a.Cwd)), lead)
		w, err := Make(name, "")
		if err != nil {
			return
		}
		store.Write(filepath.Join(w, ".auto"), "")
		store.Save(filepath.Join(w, ".agent.json"), mux.Place{Mux: at.Mux, Server: at.Server, Pane: a.Pane, Cwd: a.Cwd})
	}
	if name == lead || Lead(dir(name)) != "" || Lead(d) == name {
		return
	}
	if _, err := Join(lead, name); err == nil {
		store.Save(seen, append(done, id))
	}
}

var unsafe = regexp.MustCompile(`[^\w.-]+`)

// free gives a name for a new pane, close to what the terminal is called.
func free(label, lead string) string {
	base := strings.Trim(unsafe.ReplaceAllString(label, "-"), "-.")
	if base == "" {
		base = "agent"
	}
	if store.Exists(dir(base)) {
		base = lead + "-" + base
	}
	name := base
	for n := 2; store.Exists(dir(name)); n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	return name
}

func auto(name string) bool { return store.Exists(filepath.Join(dir(name), ".auto")) }

// linked gives the pane of the agent in a terminal, one that it or the human made before one made here.
func linked(terminal string) (name string) {
	links, _ := filepath.Glob(filepath.Join(store.Root, "*", ".agent.json"))
	for _, l := range links {
		n := filepath.Base(filepath.Dir(l))
		if mux.LoadPlace(l).ID() == terminal && exists(n) && (name == "" || auto(name)) {
			name = n
		}
	}
	return
}

// tidy lets go of an adopted agent that has exited without steps or notes, or that has made its own pane since.
func (f *Finder) tidy(d string, team []Member) {
	lead := filepath.Base(d)
	for _, m := range team {
		w := dir(m.Name)
		if size, _ := store.Unread(w); !auto(m.Name) || m.All > 0 || size > 0 || Lead(w) != lead {
			continue
		}
		own := linked(mux.AgentAt(w).ID())
		moved := own != "" && own != m.Name && own != lead && Lead(dir(own)) == ""
		if moved || m.Who != nil && m.Who.State == "gone" {
			Leave(lead, m.Name)
			os.RemoveAll(w)
		}
		if moved {
			Join(lead, own)
		}
	}
}
