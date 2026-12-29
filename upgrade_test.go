package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// released puts a real build of tldp in a home of its own, and a script that stands in for v9.9.9 on the download page.
func released(x *tool, version string) (home, bin, page string) {
	home, page = filepath.Join(x.tmp, "home"), filepath.Join(x.tmp, "page")
	bin = filepath.Join(home, ".local", "bin", "tldp")
	for _, d := range []string{filepath.Dir(bin), page, filepath.Join(home, ".claude"), filepath.Join(home, ".agents/skills/tldp")} {
		os.MkdirAll(d, 0o755)
	}
	store.Write(filepath.Join(home, ".agents/skills/tldp/SKILL.md"), "old")
	curl, _ := exec.LookPath("curl")
	script(filepath.Join(x.tmp, "curl"), "#!/bin/sh\ncase $1 in *I) echo https://x.y/releases/tag/v9.9.9 ;; *) exec "+curl+` "$@" ;; esac`+"\n")
	script(filepath.Join(page, "tldp"), "#!/bin/sh\ncase $1 in --version) echo tldp v9.9.9 ;; skill) echo new skill ;; render) echo I am new, for $2; sleep 60 ;; esac\n")
	x.sh("go build -ldflags '-X main.version=" + version + "' -o " + mux.Quote(bin) + " .")
	x.sh("cd " + mux.Quote(page) + ` && for s in darwin linux; do for a in arm64 amd64; do tar -czf tldp-$s-$a.tar.gz tldp; done; done
		if command -v sha256sum; then sha256sum *.gz; else shasum -a 256 *.gz; fi | grep gz > checksums.txt`)
	x.set("HOME", home)
	x.set("PATH", filepath.Dir(bin)+":"+x.tmp+":"+os.Getenv("PATH"))
	x.set("PREFIX", "/nowhere") // it stays where it is
	x.set("TLDP_FROM_URL", "file://"+page)
	return
}

func (x *tool) sh(command string) string {
	x.Helper()
	cmd := exec.Command("sh", "-c", command)
	cmd.Env = append(os.Environ(), x.env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		x.Fatalf("%s: %s", err, out)
	}
	return string(out)
}

func TestUpgrading(t *testing.T) {
	x := newTool(t)
	home, bin, page := released(x, "v0.1.0")
	sums := filepath.Join(page, "checksums.txt")
	good := store.Read(sums)
	store.Write(sums, "0000  tldp-darwin-arm64.tar.gz\n0000  tldp-darwin-amd64.tar.gz\n0000  tldp-linux-arm64.tar.gz\n0000  tldp-linux-amd64.tar.gz\n")
	test.Has(t, x.sh(mux.Quote(bin)+" upgrade 2>&1 || true"), "the upgrade failed: ", "does not match its checksum")
	test.Equal(t, x.sh(mux.Quote(bin)+" --version"), "tldp v0.1.0\n")

	store.Write(sums, good)
	test.Has(t, x.sh(mux.Quote(bin)+" upgrade"), "upgraded to v9.9.9")
	test.Equal(t, x.sh(mux.Quote(bin)+" --version"), "tldp v9.9.9\n")
	for _, at := range []string{".claude", ".agents"} {
		test.Equal(t, store.Read(filepath.Join(home, at, "skills/tldp/SKILL.md")), "new skill\n")
	}
	test.Equal(t, store.Exists(filepath.Join(home, ".config/opencode")), false)
	test.Has(t, x.run("upgrade"), "built without a version") // the tests' own build
}

func TestAnUpToDateToolStays(t *testing.T) {
	x := newTool(t)
	_, bin, _ := released(x, "v9.9.9-2-gabc")
	test.Has(t, x.sh(mux.Quote(bin)+" upgrade"), "up to date")
	test.Equal(t, x.sh(mux.Quote(bin)+" --version"), "tldp v9.9.9-2-gabc\n")
}

func TestTmuxUpgradingFromTheMenu(t *testing.T) {
	x := newTmux(t)
	_, bin, _ := released(x.tool, "v0.1.0")
	cmd := "env"
	for _, e := range x.env {
		cmd += " " + mux.Quote(e)
	}
	view := x.agent
	x.tmux("respawn-pane", "-k", "-t", view, cmd+" "+mux.Quote(bin)+" render p")
	x.shows(view, "tldp v9.9.9 is out")
	x.tmux("send-keys", "-t", view, "Space")
	x.shows(view, "type to search")
	x.tmux("send-keys", "-t", view, "upgrade")
	x.shows(view, "Installs the latest release")
	x.tmux("send-keys", "-t", view, "Enter")
	x.shows(view, "I am new, for p") // the same terminal, without closing it
}

func TestAListenerGoesOnAsTheNewVersion(t *testing.T) {
	x := newTool(t)
	_, bin, _ := released(x, "v0.1.0")
	p := &running{Cmd: exec.Command(bin, "wait", "p"), done: make(chan bool)}
	p.Env, p.Stdout, p.Stderr = append(os.Environ(), x.env...), &p.out, &p.out
	test.Equal(t, p.Start(), nil)
	go func() { p.Wait(); close(p.done) }()
	x.Cleanup(func() { p.Process.Kill(); <-p.done })
	x.until("it listens", func() bool { return store.Listening(x.d) })
	script(bin+".new", "#!/bin/sh\ncase $1 in --version) echo tldp v9.9.9 ;; wait) echo I am new, for $2 ;; esac\n")
	os.Rename(bin+".new", bin)
	test.Equal(t, x.end(p), "I am new, for p\n") // the same process, so the agent's harness still waits for it
}

func TestHooksForClaudeCode(t *testing.T) {
	x := newTool(t)
	file := filepath.Join(x.tmp, "claude", "settings.json")
	x.set("CLAUDE_CONFIG_DIR", filepath.Dir(file))
	os.Mkdir(filepath.Dir(file), 0o755)
	mine := `{"hooks":{"UserPromptSubmit":[{"hooks":[{"command":"mine <x>","type":"command"}]}]},"model":"m"}`
	shared := `{"hooks":{"UserPromptSubmit":[{"hooks":[{"command":"mine <x>","type":"command"},{"command":"/bin/tldp inbox","type":"command"}]}]},"model":"m"}`
	os.WriteFile(file, []byte(shared), 0o600)
	x.run("hooks", "--remove") // only ours leaves a group that it shares
	test.Has(t, store.Read(file), "mine <x>")
	test.HasNot(t, store.Read(file), "tldp")
	test.Equal(t, x.run("hooks"), "")
	first := store.Read(file)
	test.Has(t, first, `"command": "tldp inbox"`, `"command": "tldp recall"`, `"matcher": "resume|clear|compact"`, `"command": "mine <x>"`, `"model": "m"`)
	x.run("hooks")
	test.Equal(t, store.Read(file), first) // once
	info, _ := os.Stat(file)
	test.Equal(t, info.Mode().Perm(), os.FileMode(0o600))
	x.run("hooks", "--remove")
	var was, now any
	json.Unmarshal([]byte(mine), &was)
	json.Unmarshal([]byte(store.Read(file)), &now)
	test.Equal(t, fmt.Sprint(now), fmt.Sprint(was))
	os.WriteFile(file, []byte("{oops"), 0o600)
	test.Has(t, x.run("hooks"), "isn't valid JSON")
	test.Equal(t, store.Read(file), "{oops")
}
