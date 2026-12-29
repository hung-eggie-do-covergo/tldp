package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// keptFolder gives the folder of a pane whose list tldp keeps.
func keptFolder(name string) string {
	d := store.Folder(name, true)
	if !status.Kept(d) {
		cli.Fail("the agent edits STATUS.md itself in this pane. `tldp convert %s` lets tldp keep the list, and then this works", name)
	}
	return d
}

// step changes a list, and tells the agent it belongs to, unless that is who changes it.
func step(name string, rest []string) {
	if len(rest) == 0 { // what agents type to see their steps
		showSteps([]string{name})
		return
	}
	if rest[0] == "done" {
		done(name, rest[1:])
		return
	}
	if len(rest) < 2 {
		usage("step")
	}
	what, rest := rest[0], rest[1:]
	d := store.Folder(name, true)
	said := ""
	switch what {
	case "add":
		said = addStep(name, d, rest)
	case "remove":
		s := stepLike(name, d, strings.Join(rest, " "))
		cli.Check(s.Change(d, "remove", ""))
		said = s.Answer("remove", "")
	case "start":
		s := stepLike(name, keptFolder(name), strings.Join(rest, " "))
		if s.Done() {
			cli.Fail("%q is done already", s.Text)
		}
		cli.Check(s.Change(d, "start", ""))
		return
	default:
		usage("step")
	}
	if said == "" || sender() == name {
		return
	}
	heard, err := store.Deliver(d, sender(), said)
	cli.Check(err)
	if !heard {
		undelivered(name)
	}
}

func stepLike(name, d, words string) *status.Step {
	s := status.FindStep(status.Read(d), words)
	if s == nil {
		cli.Fail("no single step of %s matches '%s'", name, words)
	}
	return s
}

// addStep gives what to tell the agent.
func addStep(name, d string, rest []string) string {
	next, section, proof, open := flag(&rest, "--after"), flag(&rest, "--section"), flag(&rest, "--proof"), flag(&rest, "--open")
	var by status.Proof
	if i := slices.Index(rest, "--check"); i >= 0 {
		if i+2 >= len(rest) {
			cli.Fail("--check needs a check's label and the value it has to say")
		}
		by, rest = proofBy(name, rest[i+1], rest[i+2]), slices.Delete(slices.Clone(rest), i, i+3)
	} else if proof != "" {
		by = proofOf(proof)
	}
	mine, finished := slices.Index(rest, "--you"), false
	if mine >= 0 {
		rest = slices.Delete(slices.Clone(rest), mine, mine+1)
	}
	if i := slices.Index(rest, "--done"); i >= 0 {
		finished, rest = true, slices.Delete(slices.Clone(rest), i, i+1)
	}
	if section != "" || open != "" || mine >= 0 || finished || by != (status.Proof{}) {
		keptFolder(name)
	}
	text := strings.Join(strings.Fields(strings.Join(rest, " ")), " ")
	if text == "" {
		usage("step")
	}
	line := text
	if strings.Contains(open, "://") {
		line += " " + open
	} else if open != "" {
		at, err := filepath.Abs(store.ExpandHome(open))
		cli.Check(err)
		if !store.Exists(at) {
			cli.Fail("there is no file %s", at)
		}
		line += " [" + filepath.Base(at) + "](" + at + ")"
	}
	if mine >= 0 {
		line += " (you)"
	}
	var after *status.Step
	if next != "" {
		after = stepLike(name, d, next)
	}
	id, there, err := status.Add(d, section, after, line)
	cli.Check(err)
	if there {
		fmt.Printf("^%s is in the list already, and still open\n", id)
		return ""
	}
	if by != (status.Proof{}) {
		cli.Check(status.Prove(d, id, by))
	}
	if id != "" {
		fmt.Println("^" + id)
	}
	if finished { // work that was done before it was written down
		done(name, []string{id})
	}
	if after != nil {
		return after.Answer("after", text)
	}
	return status.Added(text)
}

// plan reads a whole list and makes it the agent's.
func plan(name string, _ []string) {
	d := keptFolder(name)
	doc, err := io.ReadAll(os.Stdin)
	cli.Check(err)
	had := status.Read(d)
	gone, err := status.Plan(d, string(doc))
	cli.Check(err)
	now := status.Read(d)
	for i := range now {
		if s := status.StepAt(now, i); s != nil && status.ByID(had, s.ID) == nil && !strings.Contains(string(doc), "^"+s.ID) {
			fmt.Printf("^%s %s\n", s.ID, str.Short(s.Text, 40))
		}
	}
	for _, text := range gone {
		fmt.Println("left out: " + text)
	}
}

// showSteps prints the steps that are left. What is done would only cost the agent.
func showSteps(names []string) {
	if len(names) == 0 {
		for _, d := range openHere() {
			names = append(names, filepath.Base(d))
		}
	}
	if len(names) == 0 {
		usage("list")
	}
	for _, name := range names {
		doc := status.Read(store.Folder(name, true))
		for i := range doc {
			if s := status.StepAt(doc, i); s != nil && !s.Done() && !s.Said() {
				fmt.Println(strings.TrimSpace(s.Line))
			}
		}
		fmt.Print(behind(store.Dir(name)))
	}
}

// convert makes tldp keep a list that the agent has edited until now, and tells it.
func convert(name string, _ []string) {
	d := store.Folder(name, true)
	if status.Kept(d) {
		cli.Fail("tldp keeps the list of %s already", name)
	}
	said, old, tell, err := status.Convert(d)
	cli.Check(err)
	fmt.Printf("tldp keeps this list now. %d of its finished steps have no proof, so they are said done.\nAs it was: %s\n", said, old)
	if sender() == name {
		fmt.Println(tell)
		return
	}
	heard, err := store.Deliver(d, sender(), tell)
	cli.Check(err)
	if !heard {
		undelivered(name)
	}
}
