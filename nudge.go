package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/session"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
)

// How long the agent has to be idle before it is reminded, and how often to look. The human may be reading its answer.
var restFor, restLook = 5 * time.Minute, 15 * time.Second

// rest notices an agent whose list is behind, or that stopped with steps left that nothing will wake it for.
type rest struct {
	who          *mux.Who
	idle, looked time.Time
	plan         session.Schedule
}

const reminded = "?" // it was just reminded: what it leaves open next is on purpose

// reminder gives what to tell the agent, or "". It comes once, and again only after the human wrote or more steps were ticked.
func (r *rest) reminder(d string) string {
	if time.Since(r.looked) < restLook {
		return ""
	}
	r.looked = time.Now()
	at := mux.AgentAt(d)
	if at == nil {
		return ""
	}
	f, jobs := filepath.Join(d, ".reminded"), r.plan.Read(at.Session, time.Now())
	if time.Since(r.plan.Told) < restFor {
		return ""
	}
	if r.who = at.Agent(r.who); r.who.State != "idle" {
		r.idle = time.Time{}
		return ""
	}
	if r.idle.IsZero() {
		r.idle = time.Now()
	}
	if time.Since(r.idle) < restFor {
		return ""
	}
	doc := status.Read(d)
	ticked, told := status.Ticked(doc)+".", store.Read(f)
	if told == reminded {
		store.Write(f, ticked)
		return ""
	}
	open, missing := status.StillOpen(doc), "no step is marked [~]"
	if told == ticked || open == "" || store.Watching(d) {
		return ""
	}
	if !status.Unowned(doc) { // a job can be planned and the user still not know that a step waits for them
		if missing = "nothing is marked (you)"; status.ForYou(doc) > 0 {
			return ""
		}
	} else if len(session.StillPlanned(jobs, r.who, time.Now())) > 0 {
		return ""
	}
	text := "(From tldp, not a note.) You stopped, " + missing + ", and these lines of STATUS.md are still open:\n" + open +
		"Compare the whole file with how things really are. Tick what is done, wherever it is written. Mark what waits for the user \"(you)\",\n" +
		"with the full path or link they need: without it the pane shows it as your work. Mark what waits for anything else [~].\n"
	if unheard := unheard(d); len(unheard) > 0 {
		text += "Nothing listens to " + strings.Join(unheard, ", ") + ": start `tldp changed " + filepath.Base(d) + "` in the background.\n"
	}
	return text
}

// behind says, once for each message, that the user wrote and the list is the same 5 minutes later. It comes with what the agent
// reads anyway, a note or what its own command prints: waking it for this would cost a whole turn.
func behind(d string) string {
	at, f := mux.AgentAt(d), filepath.Join(d, ".reminded")
	if at == nil || at.ID() != mux.Here().ID() {
		return ""
	}
	told := session.LastTyped(at.Session)
	if told.IsZero() || time.Since(told) < restFor || !told.After(edited(filepath.Join(d, "STATUS.md"))) || !told.After(edited(f)) {
		return ""
	}
	cli.Check(store.Write(f, reminded))
	return "(From tldp, not a note.) The user wrote since you last changed your steps. Add what they asked for, finish what is over, and go on.\n"
}

func edited(path string) (at time.Time) {
	if info, err := os.Stat(path); err == nil {
		at = info.ModTime()
	}
	return
}

// unheard gives the checks that can still change.
func unheard(d string) (labels []string) {
	known := checks.Told(d)
	for _, c := range checks.List(d) {
		if e := known[c.Label]; e == nil || !e.Settled() {
			labels = append(labels, c.Label)
		}
	}
	return
}
