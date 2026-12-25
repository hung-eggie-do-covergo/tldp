package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// stepCalled gives the pane's folder and its step with this id.
func stepCalled(name, id string) (string, *status.Step) {
	d := store.Folder(name, true)
	s := status.ByID(status.Read(d), id)
	if s == nil {
		cli.Fail("no single step of %s ends in ^%s: write it in STATUS.md, as in \"- [ ] tests pass ^%s\"", name, id, id)
	}
	return d, s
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
		p.Check, p.Value = rest[1], rest[2]
		known := false
		for _, c := range checks.List(d) {
			known = known || c.Label == p.Check
		}
		if !known {
			cli.Fail("%s has no check '%s'", name, p.Check)
		}
	} else {
		p.Cmd = strings.Join(rest, " ")
		p.Dir, _ = os.Getwd()
	}
	cli.Check(status.Prove(d, id, p))
	cli.Check(status.Enforce(d, nil))
	fmt.Printf("%q: %s\n", s.Text, p.Text(false))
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
	var err error
	if has {
		cmd := ui.Attached("/bin/sh", "-c", p.Cmd)
		cmd.Dir = p.Dir
		if err = cmd.Run(); err != nil && !errors.As(err, new(*exec.ExitError)) {
			cli.Fail("the proof could not run: %s", err)
		}
	}
	ok, saving := status.Proven(d, id, p, err == nil)
	cli.Check(saving)
	if !ok {
		cli.Fail("the step or its proof changed meanwhile, run it again")
	}
	if err != nil {
		cli.Fail("%q stays open: `%s` failed (%s)", s.Text, p.Cmd, err)
	}
	fmt.Printf("done: %s\n", s.Text)
}

func after(name string, rest []string) {
	if len(rest) != 2 {
		usage("after")
	}
	other, id := rest[0], strings.TrimPrefix(rest[1], "^")
	checkNames(other)
	store.Folder(other, true)
	if cmd := checks.StepCmd(other, id); checks.IsStep(cmd) {
		watch(name, other+" ^"+id, cmd)
	} else {
		cli.Fail("'%s' can't be a step's id: use letters, digits, _ and -", id)
	}
}

// stepState is the check behind after.
func stepState(rest []string) {
	if len(rest) != 2 {
		usage("after")
	}
	d := store.Folder(rest[0], true)
	cli.Check(status.Enforce(d, nil))
	said := checks.NoStep
	if s := status.ByID(status.Read(d), rest[1]); s != nil {
		said = map[byte]string{'x': "done", '~': "in progress"}[s.Mark]
		if said == "" {
			said = "open"
		}
	}
	fmt.Println(said)
}
