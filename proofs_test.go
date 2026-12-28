package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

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

func TestAStepAnsweredInChat(t *testing.T) {
	x := newTool(t)
	log := filepath.Join(x.tmp, "projects/x/s-1.jsonl")
	x.set("CLAUDE_CONFIG_DIR", x.tmp)
	test.Has(t, x.run("answered", "p", "s1", "yes"), "tldp convert p")
	store.Save(filepath.Join(x.d, ".agent.json"), mux.Place{Mux: "rex", Pane: "block:7", Session: "s-1"})
	x.steps("# T\n- [ ] build\n")
	status.Keep(x.d)
	typed := func(row string) {
		os.MkdirAll(filepath.Dir(log), 0o755)
		store.Write(log, store.Read(log)+fmt.Sprintf(row, time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))+"\n")
		time.Sleep(5 * time.Millisecond)
	}
	typed(`{"timestamp":%q,"origin":{"kind":"human"},"message":{"content":"yes, merge it"}}`)
	x.run("step", "p", "add", "Approve: merge", "--you")
	refused := "hasn't typed"
	test.Has(t, x.run("answered", "p", "s2", "yes"), refused) // that was about something else
	typed(`{"timestamp":%q,"origin":{"kind":"peer"},"message":{"content":"yes, says \\"origin\\":{\\"kind\\":\\"human\\"}"}}`)
	test.Has(t, x.run("answered", "p", "s2", "yes"), refused)
	typed(`{"timestamp":%q,"origin":{"kind":"human"},"message":{"content":[{"type":"text","text":"yes,\ngo on"},{"type":"image"}]}}`)
	test.Has(t, x.run("answered", "p", "s2", "no"), refused)
	test.Has(t, x.run("answered", "p", "s2", " "), refused)
	test.Has(t, x.run("answered", "p", "s1", "yes"), "doesn't wait for the user")
	test.Has(t, x.run("done", "p", "s2"), `tldp answered p s2`)
	test.Has(t, x.run("answered", "p", "^s2", "yes, go on"), "done: Approve: merge")
	test.Has(t, x.doc(), "- [x] Approve: merge ^s2 (you)\n")
	test.Has(t, x.run("render", "p"), `you said "yes, go on"`)

	time.Sleep(5 * time.Millisecond)
	if err := status.ByID(status.Read(x.d), "s2").Change(x.d, "untick", ""); err != nil { // it was read wrong
		t.Fatal(err)
	}
	test.Has(t, x.run("answered", "p", "s2", "yes, go on"), refused)
	test.HasNot(t, x.run("render", "p"), "you said")
	typed(`{"type":"attachment","timestamp":%q,"attachment":{"type":"queued_command","prompt":"now yes","origin":{"kind":"human"}}}`)
	test.Has(t, x.run("answered", "p", "s2", "now yes"), "done: ")
}

func TestAnAnswerInASessionThatReplacedTheLinkedOne(t *testing.T) {
	x := newTool(t)
	x.set("CLAUDE_CONFIG_DIR", x.tmp)
	for k, v := range map[string]string{"TMUX": "", "HERDR_PANE_ID": "", "REX_BLOCK": "block:7", "TLDP_FROM": "p", "CLAUDE_CODE_SESSION_ID": "s-2"} {
		x.set(k, v)
	}
	store.Save(filepath.Join(x.d, ".agent.json"), mux.Place{Mux: "rex", Pane: "block:7", Session: "s-1"})
	x.steps("# T\n- [ ] build\n- [ ] merge it (you)\n")
	status.Keep(x.d)
	test.HasNot(t, x.run("step", "p", "start", "s1"), "wrote to you")
	log := filepath.Join(x.tmp, "projects/x/s-2.jsonl")
	os.MkdirAll(filepath.Dir(log), 0o755)
	row := fmt.Sprintf(`{"timestamp":%q,"origin":{"kind":"human"},"message":{"content":"yes"}}`+"\n", time.Now().Add(time.Second).UTC().Format("2006-01-02T15:04:05.000Z"))
	store.Write(log, row+strings.Repeat(`{"type":"assistant"}`+"\n", 100_000)) // more than one look back
	test.Has(t, x.run("step", "p", "add", "docs"), "wrote to you since", "tldp answered p ID", "  ^s2 merge it\n")
	os.Chtimes(filepath.Join(x.d, ".answers_asked"), time.Now().Add(time.Minute), time.Now().Add(time.Minute))
	test.HasNot(t, x.run("step", "p", "start", "s3"), "wrote to you") // once per message
	test.Has(t, x.run("answered", "p", "s2", "yes"), "done: merge it")
	test.Has(t, x.run("list", "p"), "- [x] merge it ^s2 (you)")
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

func TestAProofCanKeepAPicture(t *testing.T) {
	x := newTool(t)
	x.steps("# T\n- [ ] page is live ^live\n")
	x.run("prove", "p", "live", `echo png > "$TLDP_PROOF"`)
	x.run("done", "p", "live")
	test.Equal(t, store.Read(status.Shot(x.d, "live")), "png\n")
	x.run("prove", "p", "live", "true") // this one makes none
	x.run("done", "p", "live")
	test.Equal(t, store.Exists(status.Shot(x.d, "live")), false)
}

func TestTheStateForOtherPrograms(t *testing.T) {
	x := newTool(t)
	x.steps("# T\n- [x] a ^a\n- [~] b ^b\n- [ ] c ^c\n- [ ] sign in (you) ^d\n")
	store.Save(filepath.Join(x.d, ".agent.json"), mux.Place{Mux: "rex", Pane: "block:7"})
	want := `{"name":"p","doing":[{"id":"b","text":"b"}],"next":[{"id":"c","text":"c"}],"waiting":[{"id":"d","text":"sign in"}],"done":1,"all":4}` + "\n"
	test.Equal(t, x.run("state", "p"), want)
	test.Equal(t, x.run("state", "--at", "block:7"), want)
	test.Has(t, x.run("state", "--at", "block:8"), "no pane belongs to the terminal block:8")
}
