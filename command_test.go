package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/git/gittest"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/pane"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// tool runs the real command against a throwaway folder, with fast polling and a fake gh.
type tool struct {
	*testing.T
	tmp, d string
	env    []string
}

type running struct {
	*exec.Cmd
	out  bytes.Buffer
	done chan bool
}

// script writes a program. No other test may start one meanwhile: it would hold the file open, and Linux then refuses to run it.
func script(at, text string) {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	store.Write(at, text)
	os.Chmod(at, 0o755)
}

func newTool(t *testing.T) *tool {
	t.Parallel()
	x := &tool{T: t, tmp: t.TempDir()}
	self, _ := os.Executable()
	script(filepath.Join(x.tmp, "tldp"), "#!/bin/sh\nTLDP_RUN=1 exec "+mux.Quote(self)+` "$@"`+"\n")
	x.set("PATH", x.tmp+":"+os.Getenv("PATH"))
	x.set("TLDP_HOME", filepath.Join(x.tmp, "root"))
	x.run("init", "p", "Title")
	x.d = filepath.Join(x.tmp, "root", "p")
	return x
}

func (x *tool) set(key, val string) { x.env = append(x.env, key+"="+val) }

func (x *tool) startIn(cwd string, args ...string) *running {
	p := &running{Cmd: exec.Command(filepath.Join(x.tmp, "tldp"), args...), done: make(chan bool)}
	p.Env, p.Dir, p.Stdout, p.Stderr = append(os.Environ(), x.env...), cwd, &p.out, &p.out
	if err := p.Start(); err != nil {
		x.Fatal(err)
	}
	go func() { p.Wait(); close(p.done) }()
	x.Cleanup(func() { p.Process.Kill(); <-p.done })
	return p
}

func (x *tool) start(args ...string) *running { return x.startIn("", args...) }

func (x *tool) end(p *running) string {
	x.Helper()
	select {
	case <-p.done:
	case <-time.After(20 * time.Second):
		x.Fatalf("%v is still running", p.Args)
	}
	return p.out.String()
}

func (x *tool) run(args ...string) string { x.Helper(); return x.end(x.start(args...)) }

func (p *running) alive() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (x *tool) until(what string, ok func() bool) {
	x.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	x.Fatal("never: " + what)
}

func (x *tool) value(text string) { store.Replace(filepath.Join(x.tmp, "value"), text) }

func (x *tool) settled() {
	x.until("a baseline", func() bool { return store.Exists(filepath.Join(x.d, ".seen.json")) })
}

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
	quiet := func(p *running, why string) {
		t.Helper()
		if time.Sleep(900 * time.Millisecond); !p.alive() {
			t.Fatalf("reminded %s: %s", why, x.end(p))
		}
	}
	state("working")
	doc(twoLists)
	x.run("check", "p", "deploy", "echo running")
	p := x.start("wait", "p")
	quiet(p, "while it works")
	watching := x.start("changed", "p")
	x.settled()
	state("idle")
	quiet(p, "though changed will wake it")
	watching.Process.Kill()
	out := x.end(p)
	test.Has(t, out, "  [ ] SHOP-1 blank name\n  Waiting on: shop#9 approval\nCompare", "Nothing listens to deploy: start `tldp changed p`")
	for _, no := range []string{"SHOP-2", "SHOP-3", "none"} {
		test.HasNot(t, out, no)
	}

	p = x.start("wait", "p")
	quiet(p, "again about the same steps")
	doc(strings.Replace(twoLists, "[ ] SHOP-1", "[~] SHOP-1", 1) + "[x] more\n")
	quiet(p, "about a step it is on")
	doc(twoLists + "[x] more\n")
	test.Has(t, x.end(p), "SHOP-1")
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
	quiet := func(p *running, why string) {
		t.Helper()
		if time.Sleep(900 * time.Millisecond); !p.alive() {
			t.Fatalf("told %s: %s", why, x.end(p))
		}
	}
	typed := `{"type":"user","timestamp":%q,"origin":{"kind":"human"},"message":{"content":"and the help page"}}`
	wrote(typed)
	time.Sleep(20 * time.Millisecond)
	store.Replace(filepath.Join(x.d, "STATUS.md"), "# T\n[~] Apple reviews it\n")
	p := x.start("wait", "p")
	quiet(p, "about a message it had seen")
	wrote(`{"type":"user","timestamp":%q,"origin":{"kind":"task-notification"},"message":{"content":"done"}}`)
	quiet(p, "about a message from a command")
	wrote(typed)
	test.Has(t, x.end(p), "The user wrote to you after your last edit")
	p = x.start("wait", "p")
	quiet(p, "twice about one message")
	wrote(`{"type":"attachment","timestamp":%q,"attachment":{"type":"queued_command","origin":{"kind":"human"}}}`)
	test.Has(t, x.end(p), "The user wrote to you after your last edit")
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

func TestLs(t *testing.T) {
	x := newTool(t)
	other := filepath.Join(x.tmp, "root", "other-tool")
	os.Mkdir(other, 0o755)
	store.Write(filepath.Join(other, "STATUS.md"), "# not ours\n")
	x.run("note", "p", "hi")
	rows := str.Lines(x.run("ls"))
	test.Equal(t, len(rows), 2)
	test.Equal(t, strings.Fields(rows[0]), []string{"NAME", "AGENT", "PANE", "INBOX", "TITLE"})
	test.Equal(t, strings.Fields(rows[1]), []string{"p", "not", "linked", "1", "unread", "Title"})
}

func TestManyWritersAndTwoReadersLoseAndRepeatNothing(t *testing.T) {
	x := newTool(t)
	writers, want := []*running{}, []string{}
	for i := 0; i < 30; i++ {
		want = append(want, fmt.Sprintf("n%d-%d.", i, i))
		writers = append(writers, x.start("note", "p", want[i]))
	}
	notes, got := regexp.MustCompile(`n\d+-\d+\.`), []string{}
	readers := []*running{x.start("wait", "p"), x.start("wait", "p")}
	x.until("all 30 notes", func() bool {
		for i, r := range readers {
			if !r.alive() {
				got = append(got, notes.FindAllString(r.out.String(), -1)...)
				readers[i] = x.start("wait", "p")
			}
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

func TestRenderIntoAPipePrintsOnce(t *testing.T) {
	x := newTool(t)
	x.run("check", "p", "deploy", "echo v2")
	out := x.run("render", "p")
	test.Has(t, out, "Title", "deploy", "v2")
	test.HasNot(t, out, "\x1b")
}

func TestAHangingCheckIsStopped(t *testing.T) {
	began := time.Now()
	out, code := proc.Run([]string{"/bin/sh", "-c", "sleep 30 & sleep 30"}, os.Environ(), 300*time.Millisecond)
	test.Equal(t, []any{out, code}, []any{[]string{"timed out"}, 1})
	test.Equal(t, time.Since(began) < 5*time.Second, true)
}

func TestMistakesGetAPlainAnswer(t *testing.T) {
	x := newTool(t)
	for args, said := range map[string]string{"nonsense": "no command 'nonsense'", "nonsense p": "no command 'nonsense'", "uncheck p": "usage: tldp uncheck", "uncheck p x": "no check 'x'",
		"check p a": "usage: tldp check", "open p --ratio x": "from 10 to 99", "open p --ratio 5": "from 10 to 99", "wait": "usage: tldp wait", "pr p x": "usage: tldp pr",
		"wait nope": "no pane 'nope'", "note ../x hi": "bad pane name", "note p": "usage: tldp note", "close p": "has no pane", "link p": "not in Rex", "open p": "not in Rex",
		"--version": version, "--help": "tldp wait NAME", "wait --help": "tldp wait NAME", "review p": "", "path p": x.d} {
		out := x.run(strings.Fields(args)...)
		test.Has(t, out, said)
		test.HasNot(t, out, "goroutine")
	}
}

func TestConfigCommandReportsAMistake(t *testing.T) {
	x := newTool(t)
	x.set("TLDP_CONFIG", filepath.Join(x.tmp, "init.lua"))
	test.Has(t, x.run("config"), "not there", "n              Write a note", "gruvbox")
	store.Write(filepath.Join(x.tmp, "init.lua"), "tldp.bind('n', 'nope')")
	p := x.start("config")
	test.Has(t, x.end(p), "ERROR init.lua: no action 'nope'")
	test.Equal(t, p.ProcessState.ExitCode(), 1)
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

func TestMain(m *testing.M) {
	if os.Getenv("TLDP_PROMPT") != "" {
		fakePrompt()
	}
	if os.Getenv("TLDP_RUN") != "" { // the command tests run this same file as the tool, with fast polling
		pane.Every, pane.Tick = 50*time.Millisecond, 50*time.Millisecond
		if os.Getenv("TLDP_REST") != "" {
			restFor, restLook = 300*time.Millisecond, 50*time.Millisecond
		}
		main()
		os.Exit(0)
	}
	test.CleanEnv()
	os.Exit(m.Run())
}
