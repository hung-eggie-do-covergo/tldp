package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/git/gittest"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/review"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// fakePrompt is an agent's prompt: arrows move, enter answers.
func fakePrompt() {
	for _, flag := range []string{"-F", "-f"} { // Linux, macOS
		exec.Command("stty", flag, "/dev/tty", "raw", "-echo").Run()
	}
	on, buf := 0, make([]byte, 9)
	for {
		fmt.Print("\033[2J\033[H" + strings.Repeat("─", 30) + "\r\n Bash command\r\n rm old\r\n\r\n Go on?\r\n")
		for i := range 3 {
			fmt.Printf(" %s %d. pick %d\r\n", map[bool]string{true: "❯", false: " "}[i == on], i+1, i+1)
		}
		n, _ := os.Stdin.Read(buf)
		switch key := string(buf[:n]); {
		case key == "\r":
			fmt.Printf("\033[2J\033[Hpicked %d\r\n", on+1)
			time.Sleep(99 * time.Second)
		case strings.HasSuffix(key, "B"):
			on++
		case strings.HasSuffix(key, "A"):
			on--
		}
	}
}

func TestTmuxAnsweringAPrompt(t *testing.T) {
	x := newTmux(t)
	self, _ := os.Executable()
	x.tmux("respawn-pane", "-k", "-t", x.agent, "TLDP_PROMPT=1 exec "+mux.Quote(self))
	x.run("open", "p")
	view := x.view("p")
	x.shows(view, "Go on?")
	x.tmux("send-keys", "-t", view, "y")
	x.shows(view, "› 1 pick 1")
	x.tmux("send-keys", "-t", view, "3")
	x.shows(view, "› 3 pick 3")
	x.tmux("send-keys", "-t", view, "Enter")
	x.shows(x.agent, "picked 3")
	x.shows(view, "answered: pick 3")
}

// --- in a real terminal

type tmuxTest struct {
	*tool
	sock, agent string
}

// ended waits for programs to exit: still running, they would write into the folder being removed.
func ended(pids []string) {
	for _, p := range pids {
		pid, _ := strconv.Atoi(p)
		for end := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil && time.Now().Before(end); {
			time.Sleep(10 * time.Millisecond)
		}
	}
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
		ended(pids)
		os.RemoveAll(dir)
	})
	x.tmux("-f", "/dev/null", "new-session", "-d", "-x", "160", "-y", "30", "cat")
	x.agent = x.tmux("display-message", "-p", "#{pane_id}")
	x.until("cat", func() bool { // tmux starts it through a shell, which counts as no agent
		return x.tmux("display-message", "-p", "-t", x.agent, "#{pane_current_command}") == "cat"
	})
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
	at := mux.ViewAt(filepath.Join(x.tmp, "root", name))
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
	test.Has(t, x.run("open", "p"), filepath.Join(x.d, "STATUS.md"))
	view := x.view("p")
	test.Equal(t, view != x.agent, true)
	test.Has(t, x.run("open", "q")+x.run("orchestrate", "q"), "you already have a pane here: p.")
	test.Equal(t, store.Exists(filepath.Join(filepath.Dir(x.d), "q")), false)
	x.shows(view, "cat · ")
	x.steps("# T\n- [ ] build\n")
	test.Matches(t, x.run("recall"), `(?s)a tldp pane, 'p'.*\[ \] build\n.*run .tldp wait p.`)
	x.run("init", "other")
	x.run("note", "other", "hi")
	test.Has(t, x.run("inbox", "other"), "[p] hi")
	waiting := x.start("wait", "p")
	x.shows(view, "· listening")
	test.HasNot(t, x.run("recall"), "Nothing listens")
	x.tmux("send-keys", "-t", view, "n")
	x.shows(view, "note ")
	x.tmux("send-keys", "-t", view, "-l", "héllo 漢字")
	x.shows(view, "héllo 漢字")
	x.tmux("send-keys", "-t", view, "Enter")
	test.Has(t, x.end(waiting), "héllo 漢字")
	pid := x.tmux("display-message", "-p", "-t", view, "#{pane_pid}")
	x.run("close", "p")
	test.Equal(t, x.run("recall"), "")
	test.Equal(t, x.tmux("list-panes", "-a", "-F", "#{pane_id}"), x.agent)
	ended(strings.Fields(pid))
}

func TestTmuxTabPokeAndAgentGone(t *testing.T) {
	x := newTmux(t)
	x.run("open", "p", "--tab")
	view := x.view("p")
	test.Equal(t, len(strings.Fields(x.tmux("list-windows", "-F", "#{window_id}"))), 2)
	x.shows(view, "cat · ")
	x.tmux("send-keys", "-t", view, "p")
	x.shows(view, "press Enter there")
	test.Has(t, x.tmux("capture-pane", "-p", "-J", "-t", x.agent), "tldp wait p")
	x.tmux("respawn-pane", "-k", "-t", x.agent, "sh")
	x.until("the pane to leave with its agent", func() bool { return len(strings.Fields(x.tmux("list-windows", "-F", "#{window_id}"))) == 1 })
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
	store.Write(filepath.Join(x.d, "STATUS.md"), "# T\n- [ ] ship it (you)\n")
	x.shows(view, "cat · ")
	x.shows(view, "1 for you")
	x.tmux("send-keys", "-t", view, "Down")
	x.shows(view, "y approve")
	x.tmux("send-keys", "-t", view, "y")
	x.shows(view, `approve "ship it"`)
	x.tmux("send-keys", "-t", view, "Enter")
	x.shows(view, "press Enter there")
	test.Has(t, x.tmux("capture-pane", "-p", "-J", "-t", x.agent), `I approve "ship it"`)
	test.Equal(t, store.Read(filepath.Join(x.d, "STATUS.md")), "# T\n- [~] ship it (approved)\n")
}

func TestTmuxPlainCommand(t *testing.T) {
	x := newTmux(t)
	project := filepath.Join(x.tmp, "my project")
	os.Mkdir(project, 0o755)
	in := func(cwd string, args ...string) string { return x.end(x.startIn(cwd, args...)) }
	test.Has(t, in(project), "tldp plan my-project")
	test.Matches(t, x.run("ls"), `my-project +running +open`)
	x.shows(x.view("my-project"), "my-project")
	test.Has(t, in(project), "my-project is already open")
	test.Has(t, in(x.tmp), "my-project is already open") // found by terminal, not by folder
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
	gittest.Do(t, repo, "init", "-q", "-b", "main")
	gittest.Do(t, repo, "config", "diff.mnemonicPrefix", "true")
	store.Write(filepath.Join(repo, "f é.py"), "a\nb\n")
	gittest.Do(t, repo, "add", ".")
	gittest.Do(t, repo, "commit", "-qm", "x")
	store.Write(filepath.Join(repo, "f é.py"), "a\nc\n")
	store.Write(filepath.Join(repo, "new.py"), "hello\n")
	waiting := x.startIn(repo, "wait", "p") // it links itself to the folder it runs in
	x.until("listening", func() bool { return store.Listening(x.d) })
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
	test.Has(t, x.end(waiting), "\n  f é.py:2: name it\n")
	x.until("an empty draft", func() bool {
		for _, d := range review.Drafts(x.d) {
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
		line("echo before-" + end[:1] + "; stty -a | grep -o '[-]*icanon'; " + mux.Quote(filepath.Join(x.tmp, "tldp")) + " render p; stty -a | grep -o '[-]*icanon'; echo after-" + end[:1])
		x.shows(pane, "space menu")
		x.tmux("send-keys", "-t", pane, end)
		x.shows(pane, "\nafter-"+end[:1])
		screen := x.tmux("capture-pane", "-p", "-t", pane)
		test.Has(t, screen, "\nbefore-"+end[:1])
		test.HasNot(t, screen, "\n-icanon")
	}
}

func TestTmuxKeepsMovingWhenTheTerminalTellsItsColour(t *testing.T) {
	x := newTmux(t)
	x.tmux("set", "-g", "window-style", "bg=#1a1b26") // makes tmux answer at once
	store.Write(filepath.Join(x.d, "STATUS.md"), "# T\n[~] in progress\n")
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
	gittest.Do(t, repo, "init", "-q", "-b", "main")
	store.Write(filepath.Join(repo, "f.py"), "a\n")
	gittest.Do(t, repo, "add", ".")
	gittest.Do(t, repo, "commit", "-qm", "x")
	store.Write(filepath.Join(repo, "f.py"), "b\n")
	agent := x.tmux("new-window", "-dP", "-F", "#{pane_id}", "sleep 99")
	store.Write(filepath.Join(x.d, "STATUS.md"), "# T\n[ ] a step\n")
	place, _ := json.Marshal(mux.Place{Mux: "tmux", Pane: agent, Server: x.sock, Cwd: repo})
	store.Write(filepath.Join(x.d, ".agent.json"), string(place))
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
	test.Has(t, store.Read(filepath.Join(x.d, "INBOX.md")), "good")
	test.Equal(t, len(strings.Split(x.tmux("list-panes", "-a"), "\n")), len(strings.Split(windows, "\n")))
	x.until("the mouse back on", func() bool { return x.tmux("display", "-p", "-t", pane, "#{mouse_all_flag}") == "1" })
	x.tmux("send-keys", "-t", pane, "r")
	x.shows(pane, "0/1 files reviewed")
	pid, _ := strconv.Atoi(x.tmux("display", "-p", "-t", pane, "#{pane_pid}"))
	x.tmux("kill-pane", "-t", pane)
	x.until("the pane and its review gone", func() bool { return syscall.Kill(-pid, 0) != nil })
}

func TestTmuxPassesTheMouseOn(t *testing.T) {
	x := newTmux(t)
	x.tmux("set", "-g", "mouse", "on")
	store.Write(filepath.Join(x.d, "STATUS.md"), "# T\n[ ] a step\n")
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
	mux.Alert(&mux.Place{Mux: "tmux", Pane: x.agent, Server: x.sock}, "p", fmt.Sprintf("web#88 #(touch %s) 100%% #{pane_id}", mark))
	time.Sleep(1200 * time.Millisecond)
	test.Equal(t, store.Exists(mark), false)
}

func TestTmuxCloseNeverClosesTheAgent(t *testing.T) {
	x := newTmux(t)
	store.Save(filepath.Join(x.d, ".view.json"), mux.Place{Mux: "tmux", Pane: x.agent, Server: x.sock})
	test.Has(t, x.run("close", "p"), "agent's own terminal")
	test.Equal(t, x.tmux("list-panes", "-a", "-F", "#{pane_id}"), x.agent)
}

func TestTmuxComesBackWholeFromAShortResize(t *testing.T) {
	x := newTmux(t)
	store.Write(filepath.Join(x.d, "STATUS.md"), "# The top line\n[ ] a step\n")
	pane := x.tmux("new-window", "-dP", "-F", "#{pane_id}", "env", "TLDP_HOME="+filepath.Join(x.tmp, "root"), filepath.Join(x.tmp, "tldp"), "render", "p")
	x.shows(pane, "The top line")
	for range 5 {
		x.tmux("resize-window", "-t", pane, "-x", "30", "-y", "8", ";", "resize-window", "-t", pane, "-x", "160", "-y", "30")
		time.Sleep(300 * time.Millisecond)
		x.shows(pane, "The top line")
	}
}
