package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// stepCalled gives the pane's folder and its step with this id.
func stepCalled(name, id string) (string, *status.Step) {
	d := store.Folder(name, true)
	s := status.ByID(status.Read(d), id)
	if s == nil {
		cli.Fail("no single step of %s ends in ^%s: %s", name, id, str.Or(strings.TrimSpace(status.How(d)), `write it in STATUS.md, as in "- [ ] tests pass ^`+id+`"`))
	}
	return d, s
}

func proofOf(cmd string) status.Proof {
	dir, _ := os.Getwd()
	return status.Proof{Cmd: cmd, Dir: dir}
}

func proofBy(name, label, value string) status.Proof {
	if !slices.ContainsFunc(checks.List(store.Folder(name, true)), func(c checks.Check) bool { return c.Label == label }) {
		cli.Fail("%s has no check '%s'", name, label)
	}
	return status.Proof{Check: label, Value: value}
}

func prove(name string, rest []string) {
	if len(rest) < 2 {
		usage("prove")
	}
	id, rest := strings.TrimPrefix(rest[0], "^"), rest[1:]
	d, s := stepCalled(name, id)
	p := status.Proof{}
	if rest[0] == "--check" {
		if len(rest) != 3 {
			usage("prove")
		}
		p = proofBy(name, rest[1], rest[2])
	} else {
		p = proofOf(strings.Join(rest, " "))
	}
	cli.Check(status.Prove(d, id, p))
	cli.Check(status.Enforce(d, nil))
	fmt.Printf("%q: %s\n", s.Text, p.Text(false, ""))
}

// done runs a step's proof where its agent can see it. Without a proof it only ticks the step.
func done(name string, rest []string) {
	if len(rest) != 1 {
		usage("done")
	}
	id := strings.TrimPrefix(rest[0], "^")
	d, s := stepCalled(name, id)
	if s.Yours {
		cli.Fail("that step waits for the user, so only they can tick it")
	}
	p, has := status.Proofs(d)[id]
	if p.Check != "" {
		cli.Fail("that step ticks itself when \"%s\" says \"%s\"", p.Check, p.Value)
	}
	if !has && s.Done() {
		fmt.Printf("done already: %s\n", s.Text)
		return
	}
	var err error
	if has {
		cmd := ui.Attached("/bin/sh", "-c", p.Cmd)
		cmd.Dir = p.Dir
		if err = cmd.Run(); err == nil {
			p.Code = git.Content(p.Dir)
		}
	}
	cli.Check(status.Proven(d, id, p, err == nil))
	if err != nil {
		cli.Fail("%q stays open: `%s` failed (%s)", s.Text, p.Cmd, err)
	}
	if !has && status.Kept(d) {
		fmt.Printf("said done: %s. Nothing proves it, so it counts once the user accepts it\n", s.Text)
		return
	}
	fmt.Printf("done: %s\n", s.Text)
}

func after(name string, rest []string) {
	if len(rest) != 2 {
		usage("after")
	}
	other, id := rest[0], strings.TrimPrefix(rest[1], "^")
	watch(name, other+" ^"+id, checks.StepCmd(other, id))
}

// stepState is the check behind after.
func stepState(rest []string) {
	d := store.Folder(rest[0], true)
	cli.Check(status.Enforce(d, nil))
	said := checks.NoStep
	if s := status.ByID(status.Read(d), rest[1]); s != nil {
		said = map[byte]string{'x': "done", '?': "said done", '~': "in progress"}[s.Mark]
		if said == "" {
			said = "open"
		}
	}
	fmt.Println(said)
}
