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

func addMember(lead, name string, rest []string) {
	if !safeName.MatchString(name) || !safeName.MatchString(lead) {
		cli.Fail("an agent's name can have letters, digits, _ . and -")
	}
	if name == lead || team.Lead(store.Folder(lead, true)) == name {
		cli.Fail("%s can't lead itself", lead)
	}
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
	fmt.Printf(`%s now: %s
Its steps: %s
Put this in its prompt:
  Use the tldp skill. Your pane is "%s", and "%s" leads you: read %s, write your steps there and keep them up to date.
  Run "tldp wait %s" in the background. When you finish or get stuck, tell your lead in one or two lines what it needs to know:
  TLDP_FROM=%s tldp note %s "..."
`, name, now, filepath.Join(d, "STATUS.md"), name, lead, filepath.Join(d, "STATUS.md"), name, name, lead)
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
