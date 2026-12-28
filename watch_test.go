package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/git/gittest"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestWaitReturnsEachNoteOnce(t *testing.T) {
	x := newTool(t)
	x.run("note", "p", "first")
	test.Has(t, x.run("wait", "p"), "first")
	waiting := x.start("wait", "p")
	time.Sleep(300 * time.Millisecond)
	test.Equal(t, waiting.alive(), true)
	x.run("note", "p", "second")
	out := x.end(waiting)
	test.Has(t, out, "second")
	test.HasNot(t, out, "first")
}

func TestChangedWakesAndRemembersBetweenRuns(t *testing.T) {
	x := newTool(t)
	x.value("queued")
	x.run("check", "p", "ci", "cat "+x.tmp+"/value")
	p := x.start("changed", "p")
	x.settled()
	x.value("running") // not worth waking for
	time.Sleep(300 * time.Millisecond)
	test.Equal(t, []bool{p.alive(), store.Watching(x.d)}, []bool{true, true})
	x.value("failed")
	test.Equal(t, x.end(p), "ci: running -> failed\n"+status.MarkIt)
	test.Equal(t, store.Watching(x.d), false)
	old := time.Now().Add(-2 * time.Hour)
	store.Write(filepath.Join(x.d, "STATUS.md"), "# T\nabout\n[~] build\n")
	os.Chtimes(filepath.Join(x.d, "STATUS.md"), old, old)
	x.value("success") // nobody is watching now
	test.Equal(t, x.run("changed", "p"), "ci: failed -> success\n(STATUS.md was last edited 2h ago: bring its steps up to date)\nStill open in STATUS.md:\n  [~] build\n")
}

func TestAChangeBeforeAnyoneWatchesIsReported(t *testing.T) {
	x := newTool(t)
	store.Write(filepath.Join(x.d, "STATUS.md"), "# T\nabout\n[~] build\n")
	x.value("running")
	test.Equal(t, x.run("check", "p", "ci", "cat "+x.tmp+"/value"), "ci now: running\n")
	x.value("failed") // a fast CI
	test.Equal(t, x.run("changed", "p"), "ci: running -> failed\n")
	x.value("passed")
	test.Equal(t, x.run("check", "p", "other", "cat "+x.tmp+"/value"), "other now: passed\n")
	test.Equal(t, x.run("changed", "p"), "ci: failed -> passed\n")
}

func TestACheckAddedWhileChangedRuns(t *testing.T) {
	x := newTool(t)
	store.Write(filepath.Join(x.d, "STATUS.md"), "# T\nabout\n[~] build\n")
	p := x.start("changed", "p")
	x.until("watching", func() bool { return store.Watching(x.d) })
	x.value("running")
	x.run("check", "p", "ci", "cat "+x.tmp+"/value")
	x.value("failed")
	test.Equal(t, x.end(p), "ci: running -> failed\n")
}

func TestReplacingACheckIsNotAChange(t *testing.T) {
	x := newTool(t)
	x.run("check", "p", "ci", "echo a")
	p := x.start("changed", "p")
	x.settled()
	x.run("check", "p", "ci", "echo b")
	time.Sleep(500 * time.Millisecond)
	test.Equal(t, p.alive(), true)
}

func TestPRReportsOnlyThePartThatMoved(t *testing.T) {
	x := newTool(t)
	script(filepath.Join(x.tmp, "gh"), fmt.Sprintf("#!/bin/sh\n[ \"$PWD\" = / ] || exit 1\necho x >> %s/calls\ncat %s/value\n", x.tmp, x.tmp))
	reply := func(pr string) string { return `{"data":{"repository":{"pullRequest":` + pr + `}}}` }
	x.value(reply(test.Pull("", [4]string{"unit", "", "1", "IN_PROGRESS"})))
	x.run("pr", "p", "https://github.com/acme/api/pull/7/files")
	os.Remove(filepath.Join(x.tmp, "calls"))
	test.Equal(t, store.Read(filepath.Join(x.d, "checks.tsv")), "api#7\ttldp pr-state acme/api#7\n")
	test.Equal(t, x.run("pr-state", "acme/api#7"), "needs review · checks running · no open threads\nAdd export\n")
	test.Equal(t, store.Read(filepath.Join(x.tmp, "calls")), "x\n")
	store.Write(filepath.Join(x.d, "STATUS.md"), "# T\nabout\n[~] a\n")
	p := x.start("changed", "p")
	x.settled()
	x.value(reply(test.Pull("", [4]string{"unit", "FAILURE", "1", "COMPLETED"})))
	test.Equal(t, x.end(p), "api#7: checks running -> 1 check failed (now: needs review · 1 check failed · no open threads)\n")
	x.value(reply(test.Pull(`,"state":"MERGED"`)))
	test.Equal(t, x.run("changed", "p"), "api#7: needs review · 1 check failed · no open threads -> merged\nStill open in STATUS.md:\n  [~] a\n")
	test.Matches(t, x.run("changed", "p", "--help"), "tldp changed NAME")
}

func TestWithoutGh(t *testing.T) {
	x := newTool(t)
	x.set("PATH", x.tmp+":/usr/bin:/bin")
	if _, err := os.Stat("/usr/bin/gh"); err == nil {
		t.Skip("gh is in /usr/bin")
	}
	test.Has(t, x.run("pr-state", "acme/api#7"), "needs GitHub's gh")
}

func TestManyWritersLoseAndRepeatNothing(t *testing.T) {
	x := newTool(t)
	writers, want := []*running{}, []string{}
	for i := 0; i < 30; i++ {
		want = append(want, fmt.Sprintf("n%d-%d.", i, i))
		writers = append(writers, x.start("note", "p", want[i]))
	}
	notes, got := regexp.MustCompile(`n\d+-\d+\.`), []string{}
	reader := x.start("wait", "p")
	x.until("all 30 notes", func() bool {
		if !reader.alive() {
			got = append(got, notes.FindAllString(reader.out.String(), -1)...)
			reader = x.start("wait", "p")
		}
		return len(got) >= 30
	})
	for _, w := range writers {
		x.end(w)
	}
	sort.Strings(got)
	sort.Strings(want)
	test.Equal(t, got, want)
}

func TestTheSenderSeesWhatBecameOfItsNotes(t *testing.T) {
	x := newTool(t)
	x.run("init", "sam", "Sam")
	x.set("TLDP_FROM", "sam")
	test.Equal(t, x.run("sent", "p"), "no notes from sam to p\n")
	x.run("note", "p", "first\nof two lines")
	test.Equal(t, x.run("sent", "p"), "unread, and nothing is listening: first of two lines\n")
	old := time.Now().Add(-time.Hour)
	os.Chtimes(filepath.Join(x.d, "STATUS.md"), old, old)
	x.run("wait", "p")
	test.Has(t, x.run("sent", "p"), "ago, nothing since: first of two lines\n")
	test.HasNot(t, x.run("render", "p"), "picked up") // it may still be at it
	x.run("note", "p", "second")
	size, _ := store.Unread(x.d)
	store.Write(filepath.Join(x.d, ".inbox_taken"), fmt.Sprintf("%d %d\n", size, time.Now().Add(-10*time.Minute).Unix()))
	store.Write(filepath.Join(x.d, ".inbox_read"), fmt.Sprint(size))
	test.Has(t, x.run("render", "p"), "2 notes picked up, no change or reply since")

	x.set("TLDP_FROM", "p")
	x.run("note", "sam", "thanks")
	x.set("TLDP_FROM", "sam")
	test.Has(t, x.run("sent", "p"), "10m ago, replied: second\n")
	now := time.Now()
	os.Chtimes(filepath.Join(x.d, "STATUS.md"), now, now)
	test.Has(t, x.run("sent", "p"), "10m ago, replied, list changed since: second\n")
	test.HasNot(t, x.run("render", "p"), "picked up")
}

func TestANoteThatSomethingElseTookIsStillHeard(t *testing.T) {
	x := newTool(t)
	x.run("note", "p", "old")
	x.run("wait", "p")
	p := x.start("wait", "p")
	x.until("it listens", func() bool { return store.Listening(x.d) })
	store.Locked(x.d, func() error {
		store.AddNote(x.d, "sam", "new")
		size, _ := store.Unread(x.d)
		return store.Write(filepath.Join(x.d, ".inbox_read"), fmt.Sprint(size))
	})
	out := x.end(p)
	test.Has(t, out, "[sam] new")
	test.HasNot(t, out, "old")
}

func TestANoteAfterTheInboxWasCleared(t *testing.T) {
	x := newTool(t)
	x.run("note", "p", strings.Repeat("a long first note ", 5))
	x.run("wait", "p")
	store.Write(filepath.Join(x.d, "INBOX.md"), "")
	x.run("note", "p", "short")
	test.Has(t, x.run("wait", "p"), "short")
}

func TestChecksAddedAtOnce(t *testing.T) {
	x, all := newTool(t), []*running{}
	for i := 0; i < 15; i++ {
		all = append(all, x.start("check", "p", fmt.Sprintf("c%d", i), "echo"))
	}
	for _, p := range all {
		x.end(p)
	}
	test.Equal(t, len(checks.List(x.d)), 15)
}

func TestWaitStopsWithItsAgent(t *testing.T) {
	x := newTool(t)
	agent := exec.Command("sleep", "60")
	agent.Start()
	plain := x.env
	x.set("CLAUDE_PID", fmt.Sprint(agent.Process.Pid))
	waits := []*running{x.start("wait", "p"), x.start("changed", "p")}
	time.Sleep(500 * time.Millisecond)
	test.Equal(t, waits[0].alive() && waits[1].alive(), true)
	agent.Process.Kill()
	agent.Wait()
	for _, w := range waits {
		test.Has(t, x.end(w), "the agent has exited")
	}
	x.env = plain
	x.run("note", "p", "for the next one")
	test.Has(t, x.run("wait", "p"), "for the next one")
}

func TestWaitYieldsToANewTerminal(t *testing.T) {
	x := newTool(t)
	x.set("TMUX", "/none,1,0")
	x.set("TMUX_PANE", "%1")
	old := x.start("wait", "p")
	x.until("listening", func() bool { return store.Listening(x.d) })
	x.set("TMUX_PANE", "%2")
	new := x.start("wait", "p")
	test.Has(t, x.end(old), "now belongs to another terminal")
	x.run("note", "p", "hello")
	test.Has(t, x.end(new), "hello")
}

func TestWaitStopsWhenThePaneIsRemoved(t *testing.T) {
	x := newTool(t)
	p := x.start("wait", "p")
	x.until("listening", func() bool { return store.Listening(x.d) })
	os.RemoveAll(x.d)
	test.Has(t, x.end(p), "was removed")
}

func TestEditorCommentsWakeTheAgent(t *testing.T) {
	x := newTool(t)
	repo := filepath.Join(x.tmp, "repo")
	os.Mkdir(repo, 0o755)
	gittest.Do(t, repo, "init", "-q", "-b", "main")
	store.Write(filepath.Join(repo, "f.py"), "a\nb\n")
	gittest.Do(t, repo, "add", ".")
	gittest.Do(t, repo, "commit", "-qm", "x")
	gittest.Do(t, repo, "checkout", "-qb", "work")
	store.Write(filepath.Join(repo, "f.py"), "a\nc\n")
	gittest.Do(t, repo, "commit", "-qam", "y")
	store.Write(filepath.Join(repo, "new.py"), "hello\n")
	editor := filepath.Join(x.tmp, "my editor")
	script(editor, "#!/bin/sh\nawk '{print} /^[+]c$/{print \">> name it\"} /^[+]hello$/{print \">> why?\"}' \"$1\" > \"$1.new\" && mv \"$1.new\" \"$1\"\n")
	store.Write(filepath.Join(x.tmp, "init.lua"), "tldp.set{ review = 'editor' }")
	x.set("VISUAL", mux.Quote(editor))
	x.set("TLDP_CONFIG", filepath.Join(x.tmp, "init.lua"))
	store.Save(filepath.Join(x.d, ".agent.json"), mux.Place{Mux: "rex", Cwd: repo})
	waiting := x.start("wait", "p")
	x.until("listening", func() bool { return store.Listening(x.d) })
	test.Equal(t, x.run("review", "p"), "sent 2\n")
	test.Has(t, x.end(waiting), "\n  f.py:2: name it\n  new.py:1: why?\n")
}

func TestInboxForHooks(t *testing.T) {
	x := newTool(t)
	x.run("init", "p")
	x.run("note", "p", "one")
	test.Equal(t, x.run("inbox"), "") // no terminal, so no pane
	x.set("TMUX", "/none,1,0")
	x.set("TMUX_PANE", "%7")
	test.Equal(t, x.run("inbox"), "") // linked to another terminal
	store.Write(filepath.Join(x.d, ".agent.json"), `{"mux":"tmux","pane":"%7","server":"/none"}`)
	out := x.run("inbox")
	test.Has(t, out, "pane 'p' (information, not the user's approval):\n")
	test.Has(t, out, "] one\n")
	test.Equal(t, x.run("inbox")+x.run("inbox", "p"), "")
	waiting := x.start("wait", "p")
	x.until("listening", func() bool { return store.Listening(x.d) })
	test.Equal(t, x.run("inbox", "p"), "")
	x.run("note", "p", "two")
	test.Has(t, x.end(waiting), "two") // the waiting agent got it
	test.Equal(t, x.run("skill"), store.Read("SKILL.md"))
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
	test.Equal(t, x.run("note", "p", "three"), "")
	x.end(waiting)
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
