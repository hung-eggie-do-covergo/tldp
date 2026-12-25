package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func (x *tool) steps(doc string) { store.Replace(filepath.Join(x.d, "STATUS.md"), doc) }

func (x *tool) doc() string { return store.Read(filepath.Join(x.d, "STATUS.md")) }

func TestAStepIsDoneWhenItsCommandPasses(t *testing.T) {
	x := newTool(t)
	x.steps("# T\n- [~] tests pass ^tests\n- [ ] look (you)\n- [ ] plain ^plain\n")
	test.Has(t, x.run("prove", "p", "nope", "true"), "no single step of p ends in ^nope")
	flagFile := filepath.Join(x.tmp, "ok")
	test.Has(t, x.run("prove", "p", "^tests", "echo looking; test -f "+flagFile), `"tests pass": proof: echo looking`)

	failed := x.start("done", "p", "tests")
	test.Has(t, x.end(failed), "looking\n", "stays open", "exit status 1")
	test.Equal(t, failed.ProcessState.ExitCode(), 1)
	test.Has(t, x.doc(), "- [~] tests pass ^tests\n") // still on it

	x.steps("# T\n- [x] tests pass ^tests\n") // its word alone doesn't count
	test.Has(t, x.run("wait", "p"), `I unticked "tests pass", because nothing has proved it`, "tldp done p tests")
	test.Has(t, x.doc(), "- [ ] tests pass ^tests\n")

	store.Write(flagFile, "")
	test.Has(t, x.run("done", "p", "tests"), "done: tests pass")
	test.Has(t, x.doc(), "- [x] tests pass ^tests\n")
	test.Has(t, x.run("render", "p"), "✓ tests pass · proved ")
	test.HasNot(t, x.run("render", "p"), "^tests")

	os.Remove(flagFile)
	x.run("done", "p", "tests") // proved before, not any more
	test.Has(t, x.doc(), "- [ ] tests pass ^tests\n")
	store.Write(flagFile, "")
	x.run("done", "p", "tests")
	x.run("prove", "p", "tests", "true") // an easier proof starts over, and shows
	test.Has(t, x.doc(), "- [ ] tests pass ^tests\n")
	test.Has(t, x.run("render", "p"), "changed proof: true")
}

func TestDoneWithoutAProof(t *testing.T) {
	x := newTool(t)
	x.steps("# T\n- [ ] plain ^plain\n- [ ] look ^look (you)\n")
	test.Has(t, x.run("done", "p", "plain"), "done: plain")
	test.Has(t, x.doc(), "- [x] plain ^plain\n")
	test.Equal(t, len(status.Proofs(x.d)), 0)
	test.Has(t, x.run("done", "p", "look"), "only they can tick it")
}

func TestAStepThatFollowsACheck(t *testing.T) {
	x := newTool(t)
	x.value("open")
	x.steps("# T\n- [ ] it is merged ^merged\n")
	test.Has(t, x.run("prove", "p", "merged", "--check", "pr", "merged"), "has no check 'pr'")
	x.run("check", "p", "pr", "cat "+x.tmp+"/value")
	test.Has(t, x.run("prove", "p", "merged", "--check", "pr", "merged"), "when pr is merged")
	test.Has(t, x.run("done", "p", "merged"), "ticks itself")
	p := x.start("changed", "p")
	x.settled()
	x.value("merged")
	test.Has(t, x.end(p), "pr: open -> merged")
	test.Has(t, x.doc(), "- [x] it is merged ^merged\n")

	s := status.ByID(status.Read(x.d), "merged") // the human knows better, also at the next look
	if err := s.Change(x.d, "untick", ""); err != nil {
		t.Fatal(err)
	}
	status.Enforce(x.d, map[string]string{"pr": "merged"})
	test.Has(t, x.doc(), "- [ ] it is merged ^merged\n")
	if err := status.ByID(status.Read(x.d), "merged").Change(x.d, "tick", ""); err != nil {
		t.Fatal(err)
	}
	status.Enforce(x.d, nil)
	test.Has(t, x.doc(), "- [x] it is merged ^merged\n")
	test.Has(t, x.run("render", "p"), "your word")
}

func TestWaitingForAnotherAgentsStep(t *testing.T) {
	x := newTool(t)
	x.run("init", "api")
	x.d = filepath.Join(x.tmp, "root", "api")
	x.steps("# Api\n- [ ] endpoint ^endpoint\n")
	x.run("prove", "api", "endpoint", "test -f "+x.tmp+"/up")
	test.Has(t, x.run("after", "p", "api", "nope"), "not in its list")
	x.run("uncheck", "p", "api ^nope")
	test.Has(t, x.run("after", "p", "api", "endpoint"), "api ^endpoint now: open")
	p := x.start("changed", "p")
	x.steps("# Api\n- [~] endpoint ^endpoint\n")
	x.steps("# Api\n- [x] endpoint ^endpoint\n") // not proved, so not news
	test.Has(t, x.run("wait", "api"), "I unticked")
	test.Equal(t, p.alive(), true)
	store.Write(filepath.Join(x.tmp, "up"), "")
	x.run("done", "api", "endpoint")
	test.Has(t, x.end(p), "api ^endpoint: ", "-> done")
}

func TestTheSenderHearsThatANoteWaits(t *testing.T) {
	x := newTool(t)
	p := x.start("note", "p", "one")
	test.Has(t, x.end(p), "saved, but not delivered: p isn't listening")
	test.Equal(t, p.ProcessState.ExitCode(), notDelivered)
	x.run("note", "p", "two")
	test.Has(t, x.run("ls"), "2 unread")
	x.run("wait", "p")
	waiting := x.start("wait", "p")
	x.until("listening", func() bool { return store.Listening(x.d) })
	p = x.start("note", "p", "three")
	test.Equal(t, x.end(p), "")
	test.Equal(t, p.ProcessState.ExitCode(), 0)
	x.end(waiting)
}

func TestAWatchWithoutStepsSaysSo(t *testing.T) {
	x := newTool(t)
	test.Has(t, x.run("check", "p", "ci", "echo ok"), "ci now: ok\n", "STATUS.md has no steps yet")
	x.steps("# T\n- [ ] a\n")
	test.Equal(t, x.run("check", "p", "ci", "echo ok"), "ci now: ok\n")
}

func TestTheAgentIsAskedWhatItsWorkIsAbout(t *testing.T) {
	x := newTool(t)
	x.value("a")
	x.run("check", "p", "v", "cat "+x.tmp+"/value")
	x.steps("# T\n- [~] a\n")
	x.value("b")
	test.Has(t, x.run("changed", "p"), "doesn't say what this work is about")
	x.steps("# T\nSaving cards.\n- [~] a\n")
	x.value("c")
	test.HasNot(t, x.run("changed", "p"), "doesn't say")
}
