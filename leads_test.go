package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// leads makes p lead the agents api and web, in a herdr that says what the test wants.
func leads(t *testing.T) (x *tool, state func(who, s string), steps func(who, doc string)) {
	x = newTool(t)
	script(filepath.Join(x.tmp, "herdr"), "#!/bin/sh\ncat "+x.tmp+"/$3 2>/dev/null\n")
	x.set("HERDR_PANE_ID", "lead")
	x.set("HERDR_SOCKET_PATH", "/none")
	state = func(who, s string) {
		store.Replace(filepath.Join(x.tmp, who), `{"result":{"pane":{"agent":"a","agent_status":"`+s+`"}}}`)
	}
	steps = func(who, doc string) { store.Replace(filepath.Join(x.tmp, "root", who, "STATUS.md"), doc) }
	state("api", "working")
	state("web", "working")
	test.Has(t, x.run("team", "p", "add", "api", "--pane", "api", "--cwd", "/shop/api", "The", "endpoint"),
		"api now: working", `You are "api", led by "p"`, "TLDP_FROM=api tldp note p")
	x.run("team", "p", "add", "web", "--pane", "web")
	steps("api", "# The endpoint\n- [x] schema\n- [~] handler\n- [ ] tests\n")
	steps("web", "# Page\n- [ ] form\n- [ ] deploy it (you)\n")
	return
}

func TestTheLeadHearsHowItsAgentsAreDoing(t *testing.T) {
	x, state, steps := leads(t)
	p := x.start("changed", "p")
	x.settled()
	steps("api", "# The endpoint\n- [x] schema\n- [x] handler\n- [~] tests\n") // progress is no news
	time.Sleep(700 * time.Millisecond)
	test.Equal(t, p.alive(), true)
	steps("api", "# The endpoint\n- [x] schema\n- [x] handler\n- [x] tests\n")
	state("api", "idle")
	test.Has(t, x.end(p), "api: working", "-> finished 3/3", "tldp team p shows")

	p = x.start("changed", "p")
	x.settled()
	state("api", "working")
	time.Sleep(700 * time.Millisecond)
	steps("api", "# The endpoint\n- [x] schema\n- [x] handler\n- [x] tests\n- [x] more\n")
	state("api", "idle") // finished again
	test.Has(t, x.end(p), "-> finished")

	for _, c := range [][3]string{{"idle", "# Page\n- [ ] form\n- [ ] deploy it (you)\n", "waits for the user: deploy it"},
		{"blocked", "# Page\n- [~] form\n", "asks the user something"}, {"idle", "# Page\n- [ ] form\n- [ ] more\n", "stopped with 2 steps open"}} {
		steps("web", c[1])
		state("web", c[0])
		test.Has(t, x.run("changed", "p"), "-> "+c[2])
	}
	store.Replace(filepath.Join(x.tmp, "web"), "{}")
	test.Has(t, x.run("changed", "p"), "-> exited with 2 steps open")
}

func TestTheLeadsOverview(t *testing.T) {
	x, state, _ := leads(t)
	state("web", "idle")
	out := x.run("team", "p")
	test.Has(t, out, "api: working 1/3 · The endpoint\n  works in /shop/api\n", "  - [~] handler", "web: waits for the user: deploy it · Page", "  waits for the user: deploy it\n")
	test.HasNot(t, out, "schema")
	test.Matches(t, x.run("ls"), `(?s)p +not linked.*└ api +working.*└ web +idle`)
	x.run("team", "p", "drop", "web")
	test.HasNot(t, x.run("team", "p"), "web")
	test.HasNot(t, x.run("ls"), "└ web")
	test.Equal(t, store.Exists(filepath.Join(x.tmp, "root", "web", "STATUS.md")), true) // its own things stay
	test.Has(t, x.run("team", "web"), "leads no agents")
	for args, says := range map[string]string{"p add p": "can't lead itself", "p add a;b": "letters, digits", "api add p": "can't lead itself", "p drop no": "does not lead", "p add c --pane lead": "own terminal", "p what": "usage: tldp team"} {
		test.Has(t, x.run(append([]string{"team"}, strings.Fields(args)...)...), says)
	}
}

func TestChangingAnAgentsSteps(t *testing.T) {
	x, _, steps := leads(t)
	x.set("TLDP_FROM", "p")
	file := func(who string) string { return store.Read(filepath.Join(x.tmp, "root", who, "STATUS.md")) }
	p := x.start("wait", "api")
	x.until("wait", func() bool { return store.Listening(filepath.Join(x.tmp, "root", "api")) })
	test.Equal(t, x.run("step", "api", "add", "docs", "too"), "")
	test.Has(t, x.end(p), "[p] I added \"docs too\" to your steps")
	test.Has(t, x.run("step", "api", "add", "log it", "--after", "handler"), "isn't listening")
	test.Equal(t, file("api"), "# The endpoint\n- [x] schema\n- [~] handler\n- [ ] log it\n- [ ] tests\n- [ ] docs too\n")
	x.run("step", "api", "remove", "log")
	test.HasNot(t, file("api"), "log it")
	test.Has(t, x.run("step", "api", "remove", "t"), "no single step")
	steps("web", "# Page\n\nNo steps yet. The agent writes them here.\n")
	x.run("step", "web", "add", "first")
	test.Equal(t, file("web"), "# Page\n\n- [ ] first\n")
}

func TestTmuxLeadingAgents(t *testing.T) {
	x := newTmux(t)
	worker := x.tmux("new-window", "-d", "-P", "-F", "#{pane_id}", "cat")
	x.until("cat", func() bool { return x.tmux("display-message", "-p", "-t", worker, "#{pane_current_command}") == "cat" })
	x.run("team", "p", "add", "api", "--pane", worker)
	d := filepath.Join(x.tmp, "root", "api")
	store.Write(filepath.Join(d, "STATUS.md"), "# Endpoint\n- [ ] handler\n- [ ] tests\n")
	test.Has(t, x.run("team", "p"), "api: stopped with 2 steps open")
	x.run("open", "p")
	view := x.view("p")
	keys := func(k ...string) { x.tmux(append([]string{"send-keys", "-t", view}, k...)...) }
	x.shows(view, "Agents")
	x.shows(view, "api")
	keys("Down")
	x.shows(view, "enter see its steps")
	keys("Enter")
	x.shows(view, "‹ p / api")
	keys("Down")
	x.shows(view, "x tick")
	keys("X")
	x.shows(view, `remove "handler"`)
	keys("Enter")
	x.until("removed", func() bool { return store.Read(filepath.Join(d, "STATUS.md")) == "# Endpoint\n- [ ] tests\n" })
	x.until("told", func() bool {
		return strings.Contains(store.Read(filepath.Join(x.d, "INBOX.md")), "About your agent api")
	})
	test.Has(t, store.Read(filepath.Join(d, "INBOX.md")), `I removed "handler"`)
	keys("Escape")
	x.shows(view, "Agents")
	keys("f")
	x.shows(view, "go to it")
	keys("Tab") // Enter needs a tmux that someone looks at
	x.shows(view, "‹ p / api")
}

func TestTmuxAgentsThatTheLeadStartsAreFound(t *testing.T) {
	x := newTmux(t)
	log := filepath.Join(x.tmp, "claude-home/projects/x/s-1.jsonl")
	os.MkdirAll(filepath.Dir(log), 0o755)
	x.set("CLAUDE_CONFIG_DIR", filepath.Join(x.tmp, "claude-home"))
	x.tmux("set-environment", "-g", "CLAUDE_CONFIG_DIR", filepath.Join(x.tmp, "claude-home")) // for the pane
	x.set("CLAUDE_CODE_SESSION_ID", "s-1")
	x.run("link", "p")
	bin := filepath.Join(x.tmp, "claude")
	cat, _ := exec.LookPath("cat")
	os.Symlink(cat, bin)
	x.tmux("new-window", "-d", "-n", "someone else's", bin) // before the lead's command
	time.Sleep(2 * time.Second)
	row := func(block string) string {
		return `{"timestamp":"` + time.Now().UTC().Format(time.RFC3339) + `","message":{"content":[` + block + "]}}\n"
	}
	text := row(`{"type":"tool_use","id":"a","input":{"command":"tmux new-window claude"}}`)
	worker := x.tmux("new-window", "-d", "-n", "the api", "-P", "-F", "#{pane_id}", bin)
	store.Write(log, text+row(`{"type":"tool_result","tool_use_id":"a","content":"ok"}`))
	x.run("open", "p")
	view := x.view("p")
	x.shows(view, "Agents")
	x.shows(view, "the-api")
	test.HasNot(t, x.run("team", "p"), "someone")

	x.run("team", "p", "drop", "the-api")
	time.Sleep(500 * time.Millisecond)
	test.HasNot(t, x.run("team", "p"), "the-api") // dropped stays dropped

	store.Replace(log, text+row(`{"type":"tool_result","tool_use_id":"a","content":"ok"}`))
	os.Remove(filepath.Join(x.d, ".found.json"))
	os.RemoveAll(filepath.Join(x.tmp, "root", "the-api"))
	test.Has(t, x.run("team", "p"), "the-api: ")
	x.tmux("kill-pane", "-t", worker)
	x.until("let go of", func() bool { return !store.Exists(filepath.Join(x.tmp, "root", "the-api")) })
}

func TestOrchestrateAndJoin(t *testing.T) {
	x := newTmux(t)
	test.Has(t, x.run("orchestrate", "shop", "Toy", "shop"), "opened shop", "tldp join shop NAME", "tldp changed shop")
	test.Has(t, x.run("orchestrate", "shop"), "already open") // again, after a restart
	test.Has(t, x.run("join", "shop", "api"), "the terminal of shop itself")
	worker := func() string {
		id := x.tmux("new-window", "-d", "-P", "-F", "#{pane_id}", "cat")
		x.until("cat", func() bool { return x.tmux("display-message", "-p", "-t", id, "#{pane_current_command}") == "cat" })
		return id
	}
	api, other := worker(), worker()
	x.set("TMUX_PANE", api)
	test.Has(t, x.run("join", "shop", "api", "The", "API"), `You are "api", led by "shop"`, "api/STATUS.md", "TLDP_FROM=api tldp note shop")
	test.Has(t, x.run("join", "shop", "api"), `You are "api"`)
	x.set("TMUX_PANE", other)
	test.Has(t, x.run("join", "shop", "api"), "another agent's pane")
	for args, says := range map[string]string{"shop": "usage: tldp join", "shop shop": "can't lead itself", "nobody web": "nobody", "shop a;b": "letters, digits"} {
		test.Has(t, x.run(append([]string{"join"}, strings.Fields(args)...)...), says)
	}
	x.set("TMUX_PANE", x.agent)
	test.Has(t, x.run("team", "shop"), "api: ", "The API")
	x.shows(x.view("shop"), "Agents")
	x.tmux("kill-pane", "-t", api)
	x.set("TMUX_PANE", other)
	test.Has(t, x.run("join", "shop", "api"), `You are "api"`) // its successor
}
