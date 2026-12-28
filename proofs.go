package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/session"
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
		cli.Fail("that step waits for the user, so only they can tick it. If they answered in chat: tldp answered %s %s \"THEIR WORDS\"", name, id)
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
		shot := status.Shot(d, id)
		cli.Check(os.MkdirAll(filepath.Dir(shot), 0o755))
		os.Remove(shot) // an earlier one shows something else
		cmd.Dir, cmd.Env = p.Dir, append(os.Environ(), "TLDP_PROOF="+shot)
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

// answered settles a step that waits for the human with what they typed to the agent, if they did.
func answered(name string, rest []string) {
	if len(rest) != 2 {
		usage("answered")
	}
	d, id, words := keptFolder(name), strings.TrimPrefix(rest[0], "^"), strings.Join(strings.Fields(rest[1]), " ")
	_, s := stepCalled(name, id)
	if !s.Yours || s.Done() {
		cli.Fail("%q doesn't wait for the user", s.Text)
	}
	asked, at := status.AskedAt(d, id), mux.AgentAt(d)
	// The session that runs this may have replaced the linked one.
	if !session.Said(os.Getenv("CLAUDE_CODE_SESSION_ID"), words, asked) && (at == nil || !session.Said(at.Session, words, asked)) {
		cli.Fail("the user hasn't typed %q to you since that step was added. Quote them exactly, or leave the step to them", words)
	}
	cli.Check(status.Answered(d, id, words))
	fmt.Printf("done: %s\n", s.Text)
}

// maybeAnswered names the steps that wait for the human and are older than their last message. Once per message.
func maybeAnswered(d string) {
	doc, f := status.Read(d), filepath.Join(d, ".answers_asked")
	if at := mux.AgentAt(d); at == nil || at.ID() != mux.Here().ID() { // another agent changed the list
		return
	}
	if !status.Kept(d) || status.ForYou(doc) == 0 {
		return
	}
	told := session.LastTyped(os.Getenv("CLAUDE_CODE_SESSION_ID"))
	if told.IsZero() || !told.After(edited(f)) {
		return
	}
	text := ""
	for i := range doc {
		if s := status.StepAt(doc, i); s != nil && s.Yours && !s.Done() && told.After(status.AskedAt(d, s.ID)) {
			text += "  ^" + s.ID + " " + str.Short(s.Text, 80) + "\n"
		}
	}
	if text != "" {
		fmt.Printf("The user wrote to you since these began to wait for them. Settle those they answered: tldp answered %s ID \"THEIR WORDS\"\n%s", filepath.Base(d), text)
	}
	cli.Check(store.Write(f, ""))
}

func after(name string, rest []string) {
	if len(rest) != 2 {
		usage("after")
	}
	other, id := rest[0], strings.TrimPrefix(rest[1], "^")
	watch(name, other+" ^"+id, checks.StepCmd(other, id))
}

// state tells other programs, such as rex-browser, what an agent is on and what waits for the human.
func state(name string, rest []string) {
	if name == "--at" && len(rest) == 1 {
		if name = paneOf(rest[0]); name == "" {
			cli.Fail("no pane belongs to the terminal %s", rest[0])
		}
	}
	d := store.Folder(name, true)
	doc, _ := status.CutLogs(status.Read(d))
	type item struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	said := struct {
		Name    string `json:"name"`
		Doing   []item `json:"doing"`
		Next    []item `json:"next"`
		Waiting []item `json:"waiting"`
		Done    int    `json:"done"`
		All     int    `json:"all"`
	}{Name: name, Doing: []item{}, Next: []item{}, Waiting: []item{}}
	said.Done, _, said.All = status.Marks(doc)
	for i := range doc {
		switch s := status.StepAt(doc, i); {
		case s == nil || s.Done() || s.Said():
		case s.Yours:
			said.Waiting = append(said.Waiting, item{s.ID, s.Text})
		case s.Mark == '~':
			said.Doing = append(said.Doing, item{s.ID, s.Text})
		default:
			said.Next = append(said.Next, item{s.ID, s.Text})
		}
	}
	cli.Check(json.NewEncoder(os.Stdout).Encode(said))
}

// paneOf gives the pane of the agent in that terminal: the one linked last, if it has had more.
func paneOf(terminal string) (name string) {
	last := time.Time{}
	for _, d := range store.Panes() {
		at, err := os.Stat(filepath.Join(d, ".agent.json"))
		if err == nil && mux.AgentAt(d).ID() == terminal && at.ModTime().After(last) {
			name, last = filepath.Base(d), at.ModTime()
		}
	}
	return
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
