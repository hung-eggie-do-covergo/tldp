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
		fmt.Println("started: " + s.Text)
		return
	default:
		usage("step")
	}
	if sender() == name {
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
	mine := slices.Index(rest, "--you")
	if mine >= 0 {
		rest = slices.Delete(slices.Clone(rest), mine, mine+1)
	}
	if section != "" || open != "" || mine >= 0 || by != (status.Proof{}) {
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
	id, err := status.Add(d, section, after, line)
	cli.Check(err)
	if by != (status.Proof{}) {
		cli.Check(status.Prove(d, id, by))
	}
	if id != "" {
		fmt.Printf("^%s %s\n", id, line)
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
	gone, err := status.Plan(d, string(doc))
	cli.Check(err)
	fmt.Println(strings.TrimSpace(strings.Join(status.Read(d), "\n")))
	for _, text := range gone {
		fmt.Println("left out: " + text)
	}
}

// showSteps prints the list as it stands.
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
		fmt.Println(strings.TrimSpace(strings.Join(status.Read(store.Folder(name, true)), "\n")))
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
