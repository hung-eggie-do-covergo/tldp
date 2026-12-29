package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// The ticket rows say the same as the batches below them, so finishing a batch leaves them behind.
const twoLists = `# Hotfix
## Tickets
[ ] SHOP-1 blank name
[x] SHOP-2 rounding
[ ] SHOP-3 look at it (you)
## Batch 1: SHOP-1
[x] shop#9 merged
## Waiting on
- shop#9 approval
- (none)
`

func TestAnAgentThatStopsWithStepsLeftIsReminded(t *testing.T) {
	x := newTool(t)
	state := func(s string) { x.value(`{"result":{"pane":{"agent":"a","agent_status":"` + s + `"}}}`) }
	doc := func(s string) { store.Replace(filepath.Join(x.d, "STATUS.md"), s) }
	script(filepath.Join(x.tmp, "herdr"), "#!/bin/sh\ncat "+x.tmp+"/value\n")
	x.set("HERDR_PANE_ID", "w1:p1")
	x.set("HERDR_SOCKET_PATH", "/none")
	x.set("TLDP_REST", "1")
	state("working")
	doc(twoLists)
	x.run("check", "p", "deploy", "echo running")
	p := x.start("wait", "p")
	x.quiet(p, "while it works")
	watching := x.start("changed", "p")
	x.settled()
	state("idle")
	x.quiet(p, "though changed will wake it")
	watching.Process.Kill()
	out := x.end(p)
	test.Has(t, out, "  [ ] SHOP-1 blank name\n  Waiting on: shop#9 approval\nCompare", "Nothing listens to deploy: start `tldp changed p`")
	for _, no := range []string{"SHOP-2", "SHOP-3", "none"} {
		test.HasNot(t, out, no)
	}

	p = x.start("wait", "p")
	x.quiet(p, "again about the same steps")
	doc(strings.Replace(twoLists, "[ ] SHOP-1", "[~] SHOP-1", 1) + "[x] more\n")
	x.quiet(p, "about a step it is on")
	doc(twoLists + "[x] more\n")
	test.Has(t, x.end(p), "SHOP-1")

	p = x.start("wait", "p")
	x.quiet(p, "again")
	doc("# T\n[x] cut\n[~] v5 with Sam for review\n")
	test.Has(t, x.end(p), "nothing is marked (you)", "v5 with Sam")
}

func TestAnAgentIsToldOnceWhenItsStepsAreOlderThanYourMessage(t *testing.T) {
	x := newTool(t)
	x.value(`{"result":{"pane":{"agent":"a","agent_status":"idle"}}}`)
	script(filepath.Join(x.tmp, "herdr"), "#!/bin/sh\ncat "+x.tmp+"/value\n")
	for k, v := range map[string]string{"HERDR_PANE_ID": "w1:p1", "HERDR_SOCKET_PATH": "/none", "TLDP_REST": "1", "CLAUDE_CODE_SESSION_ID": "s-1", "CLAUDE_CONFIG_DIR": x.tmp} {
		x.set(k, v)
	}
	log := filepath.Join(x.tmp, "projects/x/s-1.jsonl")
	os.MkdirAll(filepath.Dir(log), 0o755)
	wrote := func(row string) {
		f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		fmt.Fprintf(f, row+"\n", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
		f.Close()
	}
	typed := `{"type":"user","timestamp":%q,"origin":{"kind":"human"},"message":{"content":"and the help page"}}`
	wrote(typed)
	time.Sleep(20 * time.Millisecond)
	store.Replace(filepath.Join(x.d, "STATUS.md"), "# T\n[~] Apple reviews it\n[ ] upload it (you)\n")
	p := x.start("wait", "p")
	wrote(`{"type":"user","timestamp":%q,"origin":{"kind":"task-notification"},"message":{"content":"done"}}`)
	x.quiet(p, "about a message it had seen, or one from a command")
	wrote(typed)
	test.HasNot(t, x.run("list", "p"), "The user wrote") // not right after the answer
	x.quiet(p, "by waking it, which costs a whole turn")
	test.Has(t, x.run("list", "p"), "The user wrote since you last changed your steps") // with what it reads anyway
	test.HasNot(t, x.run("list", "p"), "The user wrote")                                // once
	x.value(`{"result":{"pane":{"agent":"a","agent_status":"working"}}}`)
	wrote(`{"type":"attachment","timestamp":%q,"attachment":{"type":"queued_command","origin":{"kind":"human"}}}`)
	x.quiet(p, "by waking it, also for the next message")
	store.AddNote(x.d, "sam", "hi")
	test.Has(t, x.end(p), "[sam] hi", "The user wrote since you last changed your steps") // or with its next note
}
