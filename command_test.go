package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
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
	write(at, text)
	os.Chmod(at, 0o755)
}

func newTool(t *testing.T) *tool {
	t.Parallel()
	x := &tool{T: t, tmp: t.TempDir()}
	self, _ := os.Executable()
	script(filepath.Join(x.tmp, "tldp"), "#!/bin/sh\nTLDP_RUN=1 exec "+quote(self)+` "$@"`+"\n")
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

func (x *tool) value(text string) { replace(filepath.Join(x.tmp, "value"), text) }

func (x *tool) settled() {
	x.until("a baseline", func() bool { return exists(filepath.Join(x.d, ".seen.json")) })
}

func TestWaitReturnsEachNoteOnce(t *testing.T) {
	x := newTool(t)
	x.run("note", "p", "first")
	has(t, x.run("wait", "p"), "first")
	waiting := x.start("wait", "p")
	time.Sleep(300 * time.Millisecond)
	equal(t, waiting.alive(), true)
	x.run("note", "p", "second")
	out := x.end(waiting)
	has(t, out, "second")
	hasNot(t, out, "first")
}

func TestChangedWakesAndRemembersBetweenRuns(t *testing.T) {
	x := newTool(t)
	x.value("queued")
	x.run("check", "p", "ci", "cat "+x.tmp+"/value")
	p := x.start("changed", "p")
	x.settled()
	x.value("running") // not worth waking for
	time.Sleep(300 * time.Millisecond)
	equal(t, []bool{p.alive(), watching(x.d)}, []bool{true, true})
	x.value("failed")
	equal(t, x.end(p), "ci: running -> failed\n"+markIt)
	equal(t, watching(x.d), false)
	old := time.Now().Add(-2 * time.Hour)
	write(filepath.Join(x.d, "STATUS.md"), "# T\n[~] build\n")
	os.Chtimes(filepath.Join(x.d, "STATUS.md"), old, old)
	x.value("success") // nobody is watching now
	equal(t, x.run("changed", "p"), "ci: failed -> success\n(STATUS.md was last edited 2h ago: bring its steps up to date)\n")
}

func TestAChangeBeforeAnyoneWatchesIsReported(t *testing.T) {
	x := newTool(t)
	write(filepath.Join(x.d, "STATUS.md"), "# T\n[~] build\n")
	x.value("running")
	equal(t, x.run("check", "p", "ci", "cat "+x.tmp+"/value"), "ci now: running\n")
	x.value("failed") // a fast CI
	equal(t, x.run("changed", "p"), "ci: running -> failed\n")
	x.value("passed")
	equal(t, x.run("check", "p", "other", "cat "+x.tmp+"/value"), "other now: passed\n")
	equal(t, x.run("changed", "p"), "ci: failed -> passed\n")
}

func TestACheckAddedWhileChangedRuns(t *testing.T) {
	x := newTool(t)
	write(filepath.Join(x.d, "STATUS.md"), "# T\n[~] build\n")
	p := x.start("changed", "p")
	x.until("watching", func() bool { return watching(x.d) })
	x.value("running")
	x.run("check", "p", "ci", "cat "+x.tmp+"/value")
	x.value("failed")
	equal(t, x.end(p), "ci: running -> failed\n")
}

func TestReplacingACheckIsNotAChange(t *testing.T) {
	x := newTool(t)
	x.run("check", "p", "ci", "echo a")
	p := x.start("changed", "p")
	x.settled()
	x.run("check", "p", "ci", "echo b")
	time.Sleep(500 * time.Millisecond)
	equal(t, p.alive(), true)
}

func TestPRReportsOnlyThePartThatMoved(t *testing.T) {
	x := newTool(t)
	script(filepath.Join(x.tmp, "gh"), fmt.Sprintf("#!/bin/sh\n[ \"$PWD\" = / ] || exit 1\necho x >> %s/calls\ncat %s/value\n", x.tmp, x.tmp))
	reply := func(pr string) string { return `{"data":{"repository":{"pullRequest":` + pr + `}}}` }
	x.value(reply(pull("", [4]string{"unit", "", "1", "IN_PROGRESS"})))
	x.run("pr", "p", "https://github.com/acme/api/pull/7/files")
	os.Remove(filepath.Join(x.tmp, "calls"))
	equal(t, read(filepath.Join(x.d, "checks.tsv")), "api#7\ttldp pr-state acme/api#7\n")
	equal(t, x.run("pr-state", "acme/api#7"), "needs review · checks running · no open threads\nAdd export\n")
	equal(t, read(filepath.Join(x.tmp, "calls")), "x\n")
	write(filepath.Join(x.d, "STATUS.md"), "# T\n[~] a\n")
	p := x.start("changed", "p")
	x.settled()
	x.value(reply(pull("", [4]string{"unit", "FAILURE", "1", "COMPLETED"})))
	equal(t, x.end(p), "api#7: checks running -> 1 check failed (now: needs review · 1 check failed · no open threads)\n")
	x.value(reply(pull(`,"state":"MERGED"`)))
	equal(t, x.run("changed", "p"), "api#7: needs review · 1 check failed · no open threads -> merged\n")
	matches(t, x.run("changed", "p", "--help"), "tldp changed NAME")
}

func TestWithoutGh(t *testing.T) {
	x := newTool(t)
	x.set("PATH", x.tmp+":/usr/bin:/bin")
	if _, err := os.Stat("/usr/bin/gh"); err == nil {
		t.Skip("gh is in /usr/bin")
	}
	has(t, x.run("pr-state", "acme/api#7"), "needs GitHub's gh")
}

func TestLs(t *testing.T) {
	x := newTool(t)
	other := filepath.Join(x.tmp, "root", "other-tool")
	os.Mkdir(other, 0o755)
	write(filepath.Join(other, "STATUS.md"), "# not ours\n")
	x.run("note", "p", "hi")
	rows := splitLines(x.run("ls"))
	equal(t, len(rows), 2)
	equal(t, strings.Fields(rows[0]), []string{"NAME", "AGENT", "PANE", "INBOX", "TITLE"})
	equal(t, strings.Fields(rows[1]), []string{"p", "not", "linked", "unread", "notes", "Title"})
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
	equal(t, got, want)
}

func TestANoteAfterTheInboxWasCleared(t *testing.T) {
	x := newTool(t)
	x.run("note", "p", strings.Repeat("a long first note ", 5))
	x.run("wait", "p")
	write(filepath.Join(x.d, "INBOX.md"), "")
	x.run("note", "p", "short")
	has(t, x.run("wait", "p"), "short")
}

func TestChecksAddedAtOnce(t *testing.T) {
	x, all := newTool(t), []*running{}
	for i := 0; i < 15; i++ {
		all = append(all, x.start("check", "p", fmt.Sprintf("c%d", i), "echo"))
	}
	for _, p := range all {
		x.end(p)
	}
	equal(t, len(checks(x.d)), 15)
}

func TestWaitStopsWithItsAgent(t *testing.T) {
	x := newTool(t)
	agent := exec.Command("sleep", "60")
	agent.Start()
	plain := x.env
	x.set("CLAUDE_PID", fmt.Sprint(agent.Process.Pid))
	waits := []*running{x.start("wait", "p"), x.start("changed", "p")}
	time.Sleep(500 * time.Millisecond)
	equal(t, waits[0].alive() && waits[1].alive(), true)
	agent.Process.Kill()
	agent.Wait()
	for _, w := range waits {
		has(t, x.end(w), "the agent has exited")
	}
	x.env = plain
	x.run("note", "p", "for the next one")
	has(t, x.run("wait", "p"), "for the next one")
}

func TestWaitYieldsToANewTerminal(t *testing.T) {
	x := newTool(t)
	x.set("TMUX", "/none,1,0")
	x.set("TMUX_PANE", "%1")
	old := x.start("wait", "p")
	x.until("listening", func() bool { return listening(x.d) })
	x.set("TMUX_PANE", "%2")
	new := x.start("wait", "p")
	has(t, x.end(old), "now belongs to another terminal")
	x.run("note", "p", "hello")
	has(t, x.end(new), "hello")
}

func TestWaitStopsWhenThePaneIsRemoved(t *testing.T) {
	x := newTool(t)
	p := x.start("wait", "p")
	x.until("listening", func() bool { return listening(x.d) })
	os.RemoveAll(x.d)
	has(t, x.end(p), "was removed")
}

func TestRenderIntoAPipePrintsOnce(t *testing.T) {
	x := newTool(t)
	x.run("check", "p", "deploy", "echo v2")
	out := x.run("render", "p")
	has(t, out, "Title", "deploy", "v2")
	hasNot(t, out, "\x1b")
}

func TestAHangingCheckIsStopped(t *testing.T) {
	began := time.Now()
	out, code := run([]string{"/bin/sh", "-c", "sleep 30 & sleep 30"}, os.Environ(), 300*time.Millisecond)
	equal(t, []any{out, code}, []any{[]string{"timed out"}, 1})
	equal(t, time.Since(began) < 5*time.Second, true)
}

func TestMistakesGetAPlainAnswer(t *testing.T) {
	x := newTool(t)
	for args, said := range map[string]string{"nonsense": "no command 'nonsense'", "nonsense p": "no command 'nonsense'", "uncheck p": "usage: tldp uncheck", "uncheck p x": "no check 'x'",
		"check p a": "usage: tldp check", "open p --ratio x": "from 10 to 99", "open p --ratio 5": "from 10 to 99", "wait": "usage: tldp wait", "pr p x": "usage: tldp pr",
		"wait nope": "no pane 'nope'", "note ../x hi": "bad pane name", "note p": "usage: tldp note", "close p": "has no pane", "link p": "not in Rex", "open p": "not in Rex",
		"--version": version, "--help": "tldp wait NAME", "wait --help": "tldp wait NAME", "review p": "", "path p": x.d} {
		out := x.run(strings.Fields(args)...)
		has(t, out, said)
		hasNot(t, out, "goroutine")
	}
}

func TestConfigCommandReportsAMistake(t *testing.T) {
	x := newTool(t)
	x.set("TLDP_CONFIG", filepath.Join(x.tmp, "init.lua"))
	has(t, x.run("config"), "not there", "n              Write a note", "gruvbox")
	write(filepath.Join(x.tmp, "init.lua"), "tldp.bind('n', 'nope')")
	p := x.start("config")
	has(t, x.end(p), "ERROR init.lua: no action 'nope'")
	equal(t, p.ProcessState.ExitCode(), 1)
}

func TestEditorCommentsWakeTheAgent(t *testing.T) {
	x := newTool(t)
	repo := filepath.Join(x.tmp, "repo")
	os.Mkdir(repo, 0o755)
	gitDo(t, repo, "init", "-q", "-b", "main")
	write(filepath.Join(repo, "f.py"), "a\nb\n")
	gitDo(t, repo, "add", ".")
	gitDo(t, repo, "commit", "-qm", "x")
	gitDo(t, repo, "checkout", "-qb", "work")
	write(filepath.Join(repo, "f.py"), "a\nc\n")
	gitDo(t, repo, "commit", "-qam", "y")
	write(filepath.Join(repo, "new.py"), "hello\n")
	editor := filepath.Join(x.tmp, "my editor")
	script(editor, "#!/bin/sh\nawk '{print} /^[+]c$/{print \">> name it\"} /^[+]hello$/{print \">> why?\"}' \"$1\" > \"$1.new\" && mv \"$1.new\" \"$1\"\n")
	write(filepath.Join(x.tmp, "init.lua"), "tldp.set{ review = 'editor' }")
	x.set("VISUAL", quote(editor))
	x.set("TLDP_CONFIG", filepath.Join(x.tmp, "init.lua"))
	save(filepath.Join(x.d, ".agent.json"), Place{Cwd: repo})
	waiting := x.start("wait", "p")
	x.until("listening", func() bool { return listening(x.d) })
	equal(t, x.run("review", "p"), "sent 2\n")
	has(t, x.end(waiting), "\n  f.py:2: name it\n  new.py:1: why?\n")
}

// --- in a real terminal

type tmuxTest struct {
	*tool
	sock, agent string
}

func newTmux(t *testing.T) *tmuxTest {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	x := &tmuxTest{tool: newTool(t)}
	dir, _ := os.MkdirTemp("/tmp", "pp") // a socket's path must be short
	x.sock = filepath.Join(dir, "s")
	t.Cleanup(func() {
		pids := strings.Fields(x.tmux("list-panes", "-a", "-F", "#{pane_pid}"))
		x.tmux("kill-server")
		for _, p := range pids { // still running, they would write into the folder being removed
			pid, _ := strconv.Atoi(p)
			for end := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil && time.Now().Before(end); {
				time.Sleep(10 * time.Millisecond)
			}
		}
		os.RemoveAll(dir)
	})
	x.tmux("-f", "/dev/null", "new-session", "-d", "-x", "160", "-y", "30", "cat")
	x.agent = x.tmux("display-message", "-p", "#{pane_id}")
	x.set("TMUX", x.sock+",1,0")
	x.set("TMUX_PANE", x.agent)
	return x
}

func (x *tmuxTest) tmux(args ...string) string {
	out, _ := exec.Command("tmux", append([]string{"-S", x.sock}, args...)...).Output()
	return strings.TrimSpace(string(out))
}

func (x *tmuxTest) view(name string) string {
	x.Helper()
	at := viewAt(filepath.Join(x.tmp, "root", name))
	if at == nil {
		x.Fatal("no view of " + name)
	}
	return at.Pane
}

func (x *tmuxTest) shows(pane, text string) {
	x.Helper()
	screen := ""
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if screen = x.tmux("capture-pane", "-p", "-t", pane); strings.Contains(screen, text) {
			return
		}
	}
	x.Fatalf("no %q in:\n%s", text, screen)
}

func TestTmuxNoteWakesAndClose(t *testing.T) {
	x := newTmux(t)
	has(t, x.run("open", "p"), filepath.Join(x.d, "STATUS.md"))
	view := x.view("p")
	equal(t, view != x.agent, true)
	x.shows(view, "cat · ")
	waiting := x.start("wait", "p")
	x.shows(view, "· listening")
	x.tmux("send-keys", "-t", view, "n")
	x.shows(view, "note ")
	x.tmux("send-keys", "-t", view, "-l", "héllo 漢字")
	x.shows(view, "héllo 漢字")
	x.tmux("send-keys", "-t", view, "Enter")
	has(t, x.end(waiting), "héllo 漢字")
	x.run("close", "p")
	equal(t, x.tmux("list-panes", "-a", "-F", "#{pane_id}"), x.agent)
}

func TestTmuxTabPokeAndAgentGone(t *testing.T) {
	x := newTmux(t)
	x.run("open", "p", "--tab")
	view := x.view("p")
	equal(t, len(strings.Fields(x.tmux("list-windows", "-F", "#{window_id}"))), 2)
	x.shows(view, "cat · ")
	x.tmux("send-keys", "-t", view, "p")
	x.shows(view, "press Enter there")
	has(t, x.tmux("capture-pane", "-p", "-J", "-t", x.agent), "tldp wait p")
	x.tmux("respawn-pane", "-k", "-t", x.agent, "sh")
	x.shows(view, "agent gone")
}

func TestTmuxAPaneOpenedBeforeItsAgent(t *testing.T) {
	x := newTmux(t)
	x.tmux("respawn-pane", "-k", "-t", x.agent, "sh")
	x.run("open", "p")
	view := x.view("p")
	x.shows(view, "no agent yet")
	x.shows(view, "No steps yet")
	x.tmux("respawn-pane", "-k", "-t", x.agent, "cat")
	x.shows(view, "cat · ")
}

func TestTmuxApprovingAStep(t *testing.T) {
	x := newTmux(t)
	x.run("open", "p")
	view := x.view("p")
	write(filepath.Join(x.d, "STATUS.md"), "# T\n- [ ] ship it (you)\n")
	x.shows(view, "cat · ")
	x.shows(view, "1 for you")
	x.tmux("send-keys", "-t", view, "Down")
	x.shows(view, "y approve")
	x.tmux("send-keys", "-t", view, "y")
	x.shows(view, `approve "ship it"`)
	x.tmux("send-keys", "-t", view, "Enter")
	x.shows(view, "press Enter there")
	has(t, x.tmux("capture-pane", "-p", "-J", "-t", x.agent), `I approve "ship it"`)
	equal(t, read(filepath.Join(x.d, "STATUS.md")), "# T\n- [~] ship it (approved)\n")
}

func TestTmuxPlainCommand(t *testing.T) {
	x := newTmux(t)
	project := filepath.Join(x.tmp, "my project")
	os.Mkdir(project, 0o755)
	in := func(cwd string, args ...string) string { return x.end(x.startIn(cwd, args...)) }
	has(t, in(project), "my-project/STATUS.md")
	matches(t, x.run("ls"), `my-project +running +open`)
	x.shows(x.view("my-project"), "my-project")
	has(t, in(project), "my-project is already open")
	has(t, in(x.tmp), "my-project is already open") // found by terminal, not by folder
	x.run("close", "my-project")
	in(project)
	x.shows(x.view("my-project"), "my-project")
	// a second agent in the same project gets its own
	x.set("TMUX_PANE", x.tmux("new-window", "-d", "-P", "-F", "#{pane_id}", "cat"))
	in(project, "--tab")
	x.shows(x.view("my-project-2"), "my-project-2")
}

func TestTmuxReviewWakesTheAgent(t *testing.T) {
	x := newTmux(t)
	repo := filepath.Join(x.tmp, "repo")
	os.Mkdir(repo, 0o755)
	gitDo(t, repo, "init", "-q", "-b", "main")
	gitDo(t, repo, "config", "diff.mnemonicPrefix", "true")
	write(filepath.Join(repo, "f é.py"), "a\nb\n")
	gitDo(t, repo, "add", ".")
	gitDo(t, repo, "commit", "-qm", "x")
	write(filepath.Join(repo, "f é.py"), "a\nc\n")
	write(filepath.Join(repo, "new.py"), "hello\n")
	waiting := x.startIn(repo, "wait", "p") // it links itself to the folder it runs in
	x.until("listening", func() bool { return listening(x.d) })
	pane := x.tmux("new-window", "-dP", "-F", "#{pane_id}", "env", "TLDP_HOME="+filepath.Join(x.tmp, "root"), "TLDP_CONFIG=/none", filepath.Join(x.tmp, "tldp"), "review", "p")
	x.shows(pane, "0/2 files reviewed")
	x.tmux("send-keys", "-t", pane, "/", "+", "c") // each step on its own: keys that arrive together are a paste
	x.shows(pane, "enter find")
	x.tmux("send-keys", "-t", pane, "Enter")
	x.shows(pane, "v select")
	x.tmux("send-keys", "-t", pane, "-l", "c")
	x.shows(pane, "comment on f é.py:2")
	x.tmux("send-keys", "-t", pane, "-l", "name it")
	x.shows(pane, "name it")
	x.tmux("send-keys", "-t", pane, "Enter")
	x.shows(pane, "1 comment")
	x.tmux("send-keys", "-t", pane, "s")
	has(t, x.end(waiting), "\n  f é.py:2: name it\n")
	x.until("an empty draft", func() bool {
		for _, d := range drafts(x.d) {
			return len(d.Comments) == 0
		}
		return false
	})
}

func TestTmuxThePaneLeavesTheTerminalAsItWas(t *testing.T) {
	x := newTmux(t)
	pane := x.tmux("new-window", "-dP", "-F", "#{pane_id}", "env", "TLDP_HOME="+filepath.Join(x.tmp, "root"), "PS1=ready> ", "sh")
	x.shows(pane, "ready>")
	line := func(s string) { x.tmux("send-keys", "-t", pane, s, "Enter") }
	for _, end := range []string{"q", "C-c"} {
		line("echo before-" + end[:1] + "; stty -a | grep -o '[-]*icanon'; " + quote(filepath.Join(x.tmp, "tldp")) + " render p; stty -a | grep -o '[-]*icanon'; echo after-" + end[:1])
		x.shows(pane, "space menu")
		x.tmux("send-keys", "-t", pane, end)
		x.shows(pane, "\nafter-"+end[:1])
		screen := x.tmux("capture-pane", "-p", "-t", pane)
		has(t, screen, "\nbefore-"+end[:1])
		hasNot(t, screen, "\n-icanon")
	}
}

func TestTmuxKeepsMovingWhenTheTerminalTellsItsColour(t *testing.T) {
	x := newTmux(t)
	x.tmux("set", "-g", "window-style", "bg=#1a1b26") // makes tmux answer at once
	write(filepath.Join(x.d, "STATUS.md"), "# T\n[~] in progress\n")
	pane := x.tmux("new-window", "-dP", "-F", "#{pane_id}", "env", "TLDP_HOME="+filepath.Join(x.tmp, "root"), filepath.Join(x.tmp, "tldp"), "render", "p")
	x.shows(pane, "in progress")
	seen := map[string]bool{}
	x.until("a moving spinner", func() bool {
		seen[x.tmux("capture-pane", "-p", "-t", pane)] = true
		return len(seen) >= 8
	})
}

func TestTmuxReviewOpensInThePane(t *testing.T) {
	x := newTmux(t)
	repo := filepath.Join(x.tmp, "repo")
	os.Mkdir(repo, 0o755)
	gitDo(t, repo, "init", "-q", "-b", "main")
	write(filepath.Join(repo, "f.py"), "a\n")
	gitDo(t, repo, "add", ".")
	gitDo(t, repo, "commit", "-qm", "x")
	write(filepath.Join(repo, "f.py"), "b\n")
	agent := x.tmux("new-window", "-dP", "-F", "#{pane_id}", "sleep 99")
	write(filepath.Join(x.d, "STATUS.md"), "# T\n[ ] a step\n")
	place, _ := json.Marshal(Place{Mux: "tmux", Pane: agent, Server: x.sock, Cwd: repo})
	write(filepath.Join(x.d, ".agent.json"), string(place))
	pane := x.tmux("split-window", "-dhP", "-t", agent, "-F", "#{pane_id}", "env", "PATH="+x.tmp+":"+os.Getenv("PATH"), "TLDP_HOME="+filepath.Join(x.tmp, "root"), "TLDP_CONFIG=/none", filepath.Join(x.tmp, "tldp"), "render", "p")
	x.shows(pane, "r review")
	windows := x.tmux("list-panes", "-a")
	x.tmux("send-keys", "-t", pane, "r")
	x.shows(pane, "0/1 files reviewed")
	zoomed := func() string { return x.tmux("display", "-p", "-t", pane, "#{window_zoomed_flag}") }
	x.tmux("send-keys", "-t", pane, "z")
	x.until("zoomed", func() bool { return zoomed() == "1" })
	x.tmux("send-keys", "-t", pane, "C-c") // ends the review, not the pane
	x.shows(pane, "a step")
	x.tmux("send-keys", "-t", pane, "r")
	x.shows(pane, "0/1 files reviewed")
	x.tmux("send-keys", "-t", pane, "a")
	x.shows(pane, "the whole change")
	x.tmux("send-keys", "-t", pane, "-l", "good")
	x.shows(pane, "good")
	x.tmux("send-keys", "-t", pane, "Enter")
	x.shows(pane, "1 comment")
	x.tmux("send-keys", "-t", pane, "s")
	x.shows(pane, "sent 1, but the agent isn't listening")
	has(t, read(filepath.Join(x.d, "INBOX.md")), "good")
	equal(t, len(strings.Split(x.tmux("list-panes", "-a"), "\n")), len(strings.Split(windows, "\n")))
	x.until("the mouse back on", func() bool { return x.tmux("display", "-p", "-t", pane, "#{mouse_all_flag}") == "1" })
	x.tmux("send-keys", "-t", pane, "r")
	x.shows(pane, "0/1 files reviewed")
	pid, _ := strconv.Atoi(x.tmux("display", "-p", "-t", pane, "#{pane_pid}"))
	x.tmux("kill-pane", "-t", pane)
	x.until("the pane and its review gone", func() bool { return syscall.Kill(-pid, 0) != nil })
}

func TestInboxForHooks(t *testing.T) {
	x := newTool(t)
	x.run("init", "p")
	x.run("note", "p", "one")
	equal(t, x.run("inbox"), "") // no terminal, so no pane
	x.set("TMUX", "/none,1,0")
	x.set("TMUX_PANE", "%7")
	equal(t, x.run("inbox"), "") // linked to another terminal
	write(filepath.Join(x.d, ".agent.json"), `{"mux":"tmux","pane":"%7","server":"/none"}`)
	out := x.run("inbox")
	has(t, out, "pane 'p' (information, not the user's approval):\n")
	has(t, out, "] one\n")
	equal(t, x.run("inbox")+x.run("inbox", "p"), "")
	waiting := x.start("wait", "p")
	x.until("listening", func() bool { return listening(x.d) })
	equal(t, x.run("inbox", "p"), "")
	x.run("note", "p", "two")
	has(t, x.end(waiting), "two") // the waiting agent got it
	equal(t, x.run("skill"), read("SKILL.md"))
}

func TestTmuxPassesTheMouseOn(t *testing.T) {
	x := newTmux(t)
	x.tmux("set", "-g", "mouse", "on")
	write(filepath.Join(x.d, "STATUS.md"), "# T\n[ ] a step\n")
	pane := x.tmux("new-window", "-dP", "-F", "#{pane_id}", "env", "TLDP_HOME="+filepath.Join(x.tmp, "root"), filepath.Join(x.tmp, "tldp"), "render", "p")
	x.shows(pane, "a step")
	x.until("mouse reports switched on", func() bool {
		return x.tmux("display", "-p", "-t", pane, "#{mouse_all_flag}#{mouse_sgr_flag}") == "11"
	})
	for y, l := range strings.Split(x.tmux("capture-pane", "-p", "-t", pane), "\n") {
		if at := strings.Index(l, "n note"); at >= 0 {
			x.tmux("send-keys", "-t", pane, "-l", fmt.Sprintf("\x1b[<0;%d;%dM", at+1, y+1))
		}
	}
	x.shows(pane, "esc cancel")
}

func TestTmuxNotificationTextIsNeverRun(t *testing.T) {
	x := newTmux(t)
	mark := filepath.Join(x.tmp, "ran")
	alert(&Place{Mux: "tmux", Pane: x.agent, Server: x.sock}, "p", fmt.Sprintf("web#88 #(touch %s) 100%% #{pane_id}", mark))
	time.Sleep(1200 * time.Millisecond)
	equal(t, exists(mark), false)
}

func TestTmuxCloseNeverClosesTheAgent(t *testing.T) {
	x := newTmux(t)
	save(filepath.Join(x.d, ".view.json"), Place{Mux: "tmux", Pane: x.agent, Server: x.sock})
	has(t, x.run("close", "p"), "agent's own terminal")
	equal(t, x.tmux("list-panes", "-a", "-F", "#{pane_id}"), x.agent)
}
