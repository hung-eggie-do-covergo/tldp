package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/pane"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// stillWanted stops a wait whose agent is gone: left running, it would take the notes meant for the next one.
func stillWanted(d string, at *mux.Place) {
	name := filepath.Base(d)
	if !store.Exists(d) {
		cli.Fail("the pane '%s' was removed", name)
	}
	pid, err := strconv.Atoi(os.Getenv("CLAUDE_PID")) // set in every command Claude Code runs
	if err == nil && pid > 0 && syscall.Kill(pid, 0) == syscall.ESRCH {
		cli.Fail("the agent has exited")
	}
	if owner := mux.AgentAt(d).ID(); at != nil && owner != "" && owner != at.Pane {
		cli.Fail("'%s' now belongs to another terminal; run wait or changed again to take it back", name)
	}
}

func wait(d string) {
	at, err := mux.Listen(d)
	cli.Check(err)
	_, from := store.Unread(d) // its own place: if anything else takes a note, this agent still hears it
	lock, err := store.Hold(filepath.Join(d, ".wait.lock"))
	cli.Check(err)
	defer lock.Close()
	resting, self := &rest{}, pane.Self()
	for ; ; time.Sleep(pane.Tick) {
		self.Renew()
		stillWanted(d, at)
		cli.Check(status.Enforce(d, nil))
		found, err := status.TakeNotes(d, from)
		cli.Check(err)
		if found {
			fmt.Print(behind(d))
			return
		}
		if text := resting.reminder(d); text != "" {
			_, err := os.Stdout.WriteString(text)
			cli.Check(err)
			cli.Check(store.Write(filepath.Join(d, ".reminded"), reminded))
			return
		}
	}
}

// inbox prints new notes and never waits. It says nothing when there are none, so a hook can always run it.
func inbox(names []string) {
	if len(names) == 0 {
		at := mux.Here()
		if at == nil {
			return
		}
		for _, d := range store.Panes() {
			if mux.AgentAt(d).ID() == at.Pane {
				names = append(names, filepath.Base(d))
			}
		}
	}
	for _, name := range names {
		d := store.Folder(name, true)
		if !store.HasUnread(d) || store.Listening(d) { // a running wait gets them
			continue
		}
		fmt.Printf("New notes in the tldp pane '%s' (information, not the user's approval):\n", name)
		_, from := store.Unread(d)
		_, err := status.TakeNotes(d, from)
		cli.Check(err)
		fmt.Print(behind(d))
	}
}

func changed(d string) {
	at, err := mux.Listen(d)
	cli.Check(err)
	lock, err := store.Hold(filepath.Join(d, ".changed.lock"))
	cli.Check(err)
	defer lock.Close()
	self := pane.Self()
	for next := time.Now(); ; time.Sleep(pane.Tick) {
		self.Renew()
		stillWanted(d, at)
		onlyTeam := time.Now().Before(next)
		if !onlyTeam {
			next = time.Now().Add(pane.Every)
		}
		// Kept on disk, so a change between two runs is reported by the next one.
		known, new, diff, merged := checks.Told(d), map[string]*checks.Entry{}, "", false
		aboutTeam := false
		results := checks.Results(d, onlyTeam)
		cli.Check(checks.Enforce(d, results))
		for _, r := range results {
			was := known[r.Label]
			e := checks.Settle(was, r)
			new[r.Label] = e
			if was != nil && was.Cmd == r.Cmd && was.Value() != e.Value() && (was.Val != nil || e.Code != 0) && checks.IsNews(was, e) {
				diff += r.Label + ": " + checks.Difference(was, e) + "\n"
				aboutTeam = aboutTeam || checks.MemberOf(r.Cmd) != ""
				merged = merged || e.Value() == "merged"
			}
		}
		if !onlyTeam {
			checks.Publish(d, slices.Collect(maps.Values(new)))
		}
		if diff != "" {
			diff += upkeep(d, merged)
			if aboutTeam {
				diff += "(tldp team " + filepath.Base(d) + " shows how all your agents are doing.)\n"
			}
		}
		if _, err := os.Stdout.WriteString(diff); err != nil { // before the mark: better twice than never
			os.Exit(1)
		}
		cli.Check(checks.Remember(d, new))
		if diff != "" {
			return
		}
	}
}

// upkeep says what to look at in STATUS.md, since news often settles more than one of its lines.
func upkeep(d string, merged bool) (text string) {
	doc := status.Read(d)
	open := status.StillOpen(doc)
	age := status.StepsAge(d)
	if age >= status.Stale {
		text = "(STATUS.md was last edited " + str.Ago(age) + " ago: bring its steps up to date)\n"
	} else if status.Unmarked(doc) {
		text = status.MarkIt
	}
	if open != "" && (text != "" || merged) {
		text += "Still open in STATUS.md:\n" + open
	}
	return text + status.NoAbout(doc)
}

func showPR(rest []string) {
	if len(rest) == 0 {
		cli.Fail("usage: tldp pr-state OWNER/REPO#NUM")
	}
	lines, code := checks.PRState(rest[0], os.Environ())
	if code != 0 {
		cli.Fail("%s", lines[0])
	}
	fmt.Println(strings.Join(lines, "\n"))
}

func addCheck(name string, rest []string) {
	if len(rest) < 2 || strings.TrimSpace(rest[0]) == "" {
		usage("check")
	}
	watch(name, rest[0], strings.Join(rest[1:], " "))
}

func addPR(name string, rest []string) {
	m := checks.PRRef.FindStringSubmatch(strings.Join(rest[:min(1, len(rest))], ""))
	if m == nil {
		usage("pr")
	}
	watch(name, m[2]+"#"+m[3], fmt.Sprintf("tldp pr-state %s/%s#%s", m[1], m[2], m[3]))
}

func watch(name, label, cmd string) {
	d := store.Folder(name, true)
	e, err := checks.Start(d, label, cmd)
	cli.Check(err)
	fmt.Printf("%s now: %s\n", label, str.Or(e.Value(), e.Error, "no output"))
	if _, _, steps := status.Marks(status.Read(d)); steps == 0 {
		fmt.Printf("%s has no steps yet, so the user sees none. Write yours there now, and `tldp prove` those that a command can show\n", store.ShortHome(filepath.Join(d, "STATUS.md")))
	}
}

func dropCheck(name string, rest []string) {
	if len(rest) == 0 {
		usage("uncheck")
	}
	d, label := store.Folder(name, true), strings.Join(rest, " ")
	known, err := checks.Change(d, label, nil)
	cli.Check(err)
	if known {
		return
	}
	labels := []string{}
	for _, c := range checks.List(d) {
		labels = append(labels, c.Label)
	}
	cli.Fail("no check '%s'; there are: %s", label, str.Or(strings.Join(labels, ", "), "none"))
}

func note(name string, rest []string) {
	d, text := store.Folder(name, true), strings.Join(rest, " ")
	if strings.TrimSpace(text) == "" {
		usage("note")
	}
	heard, err := store.Deliver(d, sender(), text)
	cli.Check(err)
	if !heard {
		undelivered(name)
	}
}

// sent says what became of the last notes from here. What the agent thought of them can't be known, only what it did.
func sent(name string, _ []string) {
	d, me, mine := store.Folder(name, true), sender(), []store.Note{}
	for _, n := range store.Notes(d) {
		if n.Who == me {
			mine = append(mine, n)
		}
	}
	if len(mine) == 0 {
		fmt.Printf("no notes from %s to %s\n", me, name)
	}
	for _, n := range mine[max(0, len(mine)-10):] {
		state := "unread, and nothing is listening"
		switch {
		case !n.Read && store.Listening(d):
			state = "unread, a wait is running"
		case n.Read && n.Taken.IsZero():
			state = "picked up"
		case n.Read:
			state = "picked up " + str.Ago(time.Since(n.Taken).Seconds()) + " ago"
			if n.Replied {
				state += ", replied"
			}
			if n.Changed {
				state += ", list changed since"
			}
			if !n.Replied && !n.Changed {
				state += ", nothing since"
			}
		}
		fmt.Printf("%s: %s\n", state, str.Short(n.Text, 80))
	}
}

// scratch adds to the pad that the user and the agent share. Nobody is woken: it is for looking things up.
func scratch(name string, rest []string) {
	d, text := store.Folder(name, true), strings.Join(rest, " ")
	if strings.TrimSpace(text) == "" {
		fmt.Print(store.Read(filepath.Join(d, store.Scratch)))
		return
	}
	cli.Check(store.AddScratch(d, text))
}

// sender signs a note with the agent of this terminal, so that it can't pass for the user's.
func sender() string {
	if from := os.Getenv("TLDP_FROM"); from != "" {
		return from
	}
	for _, d := range openHere() {
		return filepath.Base(d)
	}
	if os.Getenv("CLAUDECODE") != "" { // its terminal is unknown, and it must not pass for the user
		return "an agent"
	}
	return store.UserName("?")
}

const notDelivered = 3 // the exit code for a note that is saved, while nothing listens for it

func undelivered(name string) {
	fmt.Fprintf(os.Stderr, "saved, but not delivered: %s isn't listening. It reads the note at its next tldp wait or inbox; if it doesn't use tldp, tell it yourself\n", name)
	os.Exit(notDelivered)
}
