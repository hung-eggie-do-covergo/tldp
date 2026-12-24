package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/team"
)

var safeName = regexp.MustCompile(`^\w[\w.-]*$`) // it goes into a shell command

// teamCmd is for the agent that leads: who it delegated to, and how they are doing.
func teamCmd(lead string, rest []string) {
	d := store.Folder(lead, true)
	switch {
	case len(rest) == 0:
		text := team.Brief(d)
		fmt.Print(str.Or(text, lead+" leads no agents: tldp team "+lead+" add NAME\n"))
	case len(rest) >= 2 && rest[0] == "add":
		addMember(lead, rest[1], rest[2:])
	case len(rest) == 2 && rest[0] == "drop":
		known, err := team.Leave(lead, rest[1])
		cli.Check(err)
		if !known {
			cli.Fail("%s does not lead '%s'", lead, rest[1])
		}
	default:
		usage("team")
	}
}

// orchestrate is for an agent that is about to delegate, in any harness.
func orchestrate(lead string, rest []string) {
	checkNames(lead)
	d := create(lead, strings.Join(rest, " "))
	if mux.Here() == nil {
		fmt.Printf("Not in Rex, tmux or herdr: ask the user to run this in another terminal: tldp render %s\n", lead)
	} else {
		open(lead, nil)
	}
	fmt.Printf(`You lead now. Put this at the top of the prompt of every agent you start, with a short NAME for each:
  First run: tldp join %[1]s NAME "what you are for". Then do what it prints.
Run both in the background. Each ends when there is something for you, and then you start it again:
  tldp changed %[1]s    an agent finished, stopped, exited or needs the user
  tldp wait %[1]s       a note from an agent or the user
How they are all doing: tldp team %[1]s
Change an agent's steps: TLDP_FROM=%[1]s tldp step NAME add "..." (or remove "...")
`, lead)
	if text := team.Brief(d); text != "" {
		fmt.Print("Your agents now:\n" + text)
	}
}

// join is for a delegated agent, run in its own terminal.
func join(lead string, rest []string) {
	if len(rest) == 0 {
		usage("join")
	}
	name, here := rest[0], mux.Here()
	checkNames(lead, name)
	notItself(lead, name)
	if here != nil && here.Pane == mux.AgentAt(store.Folder(lead, true)).ID() {
		cli.Fail("this is the terminal of %s itself: join is for the agents it starts, each in its own terminal", lead)
	}
	if at := mux.AgentAt(filepath.Join(store.Root, name)); at != nil && (here == nil || at.Pane != here.Pane) {
		if who := team.Look(name, nil).Who; who != nil && who.State != "gone" {
			cli.Fail("'%s' is another agent's pane: join with another name", name)
		}
	}
	d := create(name, strings.Join(rest[1:], " "))
	os.Remove(filepath.Join(d, ".auto")) // it has taken over what was found
	_, err := team.Join(lead, name)
	cli.Check(err)
	fmt.Print(duties(lead, name, d))
}

func duties(lead, name, d string) string {
	return fmt.Sprintf(`You are "%[1]s", led by "%[2]s", which sees your steps.
1. Read %[3]s, write your steps there as "- [ ] step", and keep them up to date: [~] on it, [x] done.
2. Run in the background, and again each time it ends: tldp wait %[1]s
   It ends when there is a note for you. If you can't run things in the background, run "tldp inbox %[1]s" between steps.
3. When you finish or get stuck, say so in one or two lines: TLDP_FROM=%[1]s tldp note %[2]s "..."
`, name, lead, filepath.Join(d, "STATUS.md"))
}

func checkNames(names ...string) {
	for _, n := range names {
		if !safeName.MatchString(n) {
			cli.Fail("an agent's name can have letters, digits, _ . and -")
		}
	}
}

func notItself(lead, name string) {
	if name == lead || team.Lead(store.Folder(lead, true)) == name {
		cli.Fail("%s can't lead itself", lead)
	}
}

func addMember(lead, name string, rest []string) {
	checkNames(lead, name)
	notItself(lead, name)
	at := flag(&rest, "--pane")
	cwd := flag(&rest, "--cwd")
	d := makeFolder(name, strings.Join(rest, " "))
	if at != "" {
		here := mux.Here()
		if here == nil {
			here = mux.AgentAt(store.Folder(lead, true))
		}
		if here == nil {
			cli.Fail("--pane needs a lead that runs in Rex, tmux or herdr")
		}
		if at == here.Pane {
			cli.Fail("that is the lead's own terminal")
		}
		if was := mux.AgentAt(d); was.ID() != at {
			cli.Check(store.Save(filepath.Join(d, ".agent.json"), mux.Place{Mux: here.Mux, Server: here.Server, Pane: at, Cwd: cwd}))
		}
	}
	now, err := team.Join(lead, name)
	cli.Check(err)
	fmt.Printf("%s now: %s\nTell it this:\n%s", name, now, duties(lead, name, d))
}

// flag takes "--name value" out of the arguments.
func flag(rest *[]string, name string) string {
	i := slices.Index(*rest, name)
	if i < 0 {
		return ""
	}
	if i+1 >= len(*rest) {
		cli.Fail("%s needs a value", name)
	}
	value := (*rest)[i+1]
	*rest = slices.Delete(slices.Clone(*rest), i, i+2)
	return value
}

// step changes another agent's list and tells it, in one go.
func step(name string, rest []string) {
	d := store.Folder(name, true)
	next := flag(&rest, "--after")
	if len(rest) < 2 || !slices.Contains([]string{"add", "remove"}, rest[0]) {
		usage("step")
	}
	what, text := rest[0], strings.TrimSpace(strings.Join(rest[1:], " "))
	doc := status.Read(d)
	about := text
	if what == "add" {
		about = next
	}
	var s *status.Step
	if about != "" {
		if s = status.FindStep(doc, about); s == nil {
			cli.Fail("no single step of %s matches '%s'", name, about)
		}
	}
	from := str.Or(os.Getenv("TLDP_FROM"), store.UserName("?"))
	switch {
	case what == "remove":
		cli.Check(s.Change(d, "remove", ""))
		text = s.Answer("remove", "")
	case s != nil:
		cli.Check(s.Change(d, "after", text))
		text = s.Answer("after", text)
	default:
		cli.Check(status.Append(d, text))
		text = status.Added(text)
	}
	heard, err := store.Deliver(d, from, text)
	cli.Check(err)
	if !heard {
		fmt.Printf("done, but %s isn't listening; it reads the note at its next tldp wait. If it doesn't use tldp, tell it yourself\n", name)
	}
}
