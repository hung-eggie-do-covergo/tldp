package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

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

func TestRenderIntoAPipePrintsOnce(t *testing.T) {
	x := newTool(t)
	x.run("check", "p", "deploy", "echo v2")
	out := x.run("render", "p")
	test.Has(t, out, "Title", "deploy", "v2")
	test.HasNot(t, out, "\x1b")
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

func TestEveryAgentInOneView(t *testing.T) {
	x := newTool(t)
	script(filepath.Join(x.tmp, "herdr"), "#!/bin/sh\necho '{\"result\":{\"pane\":{\"agent\":\"a\",\"agent_status\":\"idle\"}}}'\n")
	for name, doc := range map[string]string{"calm": "# C\n- [x] a\n", "hot": "# H\nHeating the house.\n- [x] a\n- say yes (you)\n", "red": "# R\n- [ ] a\n", "over": "# O\n- [x] a\n", "p": "# P\n- [x] a\n"} {
		x.run("init", name)
		d := filepath.Join(x.tmp, "root", name)
		byHand(d, doc)
		if name != "over" && name != "p" {
			store.Write(filepath.Join(d, ".agent.json"), `{"mux":"herdr","pane":"`+name+`"}`)
		}
	}
	x.run("check", "red", "ci", "echo failed; exit 1")
	x.d = filepath.Join(x.tmp, "root", "red")
	x.run("changed", "red") // hears that it failed, so the next one goes on listening
	x.start("changed", "red")
	x.until("the broken check, and somebody listening for it", func() bool {
		return strings.Contains(store.Read(filepath.Join(x.d, ".broken.json")), "ci") && store.Watching(x.d)
	})
	out := x.run("all")
	test.Matches(t, out, `(?s)● hot +1/1 +needs you: say yes\n +Heating the house\..*◎ red +0/1 +broken: ci.*✓ calm`)
	test.HasNot(t, out, "over")
	test.Equal(t, store.Exists(filepath.Join(x.tmp, "root", ".wait.lock")), false)
}

func TestTheScratchPadIsShared(t *testing.T) {
	x := newTool(t)
	x.run("init", "p")
	test.Equal(t, x.run("scratch", "p"), "")
	x.run("scratch", "p", "port", "8080")
	x.run("scratch", "p", "see --help")
	test.Equal(t, strings.TrimSpace(x.run("scratch", "p")), "port 8080\nsee --help")
	test.Equal(t, store.UnreadNotes(x.d), 0)
}
