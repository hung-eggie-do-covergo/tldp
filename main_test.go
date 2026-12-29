package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/pane"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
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
	os.Mkdir(filepath.Join(x.tmp, "root"), 0o755)
	store.Write(filepath.Join(x.tmp, "root", ".short"), "") // or a tldp that runs on this computer could count as an old one
	x.set("CLAUDECODE", "")                                 // the tests may be run by an agent
	x.set("CLAUDE_JOB_DIR", "")
	x.run("init", "p", "Title")
	x.d = filepath.Join(x.tmp, "root", "p")
	x.steps(x.doc())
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

func (x *tool) quiet(p *running, why string) {
	x.Helper()
	if time.Sleep(900 * time.Millisecond); !p.alive() {
		x.Fatalf("reminded %s: %s", why, x.end(p))
	}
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

// steps writes a list as an agent does in a pane whose list tldp doesn't keep.
func (x *tool) steps(doc string) { byHand(x.d, doc) }

func byHand(d, doc string) {
	os.Remove(filepath.Join(d, "steps.json"))
	store.Replace(filepath.Join(d, "STATUS.md"), doc)
}

// doc gives the whole list, also what STATUS.md leaves out.
func (x *tool) doc() string {
	return strings.Join(status.Read(x.d), "\n") + "\n"
}
