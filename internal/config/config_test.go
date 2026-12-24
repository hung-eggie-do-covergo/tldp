package config

import (
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// --- init.lua

func config(t *testing.T, text string) *Config {
	p := filepath.Join(t.TempDir(), "init.lua")
	store.Write(p, text)
	c := New(p)
	t.Cleanup(c.Stop)
	return c
}

func TestEverythingInInitLua(t *testing.T) {
	c := config(t, `
		print("noise") io.write("noise") io.stdout:write("noise")
		tldp.set{ prefix = "ctrl+a", theme = "mine" }
		tldp.theme("mine", { extends = "gruvbox", light = { warn = "#101010" } })
		tldp.unbind("prefix+p")
		tldp.bind("ctrl+t", "theme", { name = "mono" })
		tldp.bind("prefix+x>y", function(ctx) ctx:say(ctx.name .. " " .. ctx.state) end)
		tldp.action{ name = "hi", title = "Say hi", run = function(ctx, args)
		  ctx:note('a "quoted"\n' .. args.x) ctx:run("theme", { name = "mono" }) ctx.say("done") end }
	`)
	test.Equal(t, c.Error, "")
	test.Equal(t, c.Set.Theme, "mine")
	test.Equal(t, c.Binding([]string{"ctrl+a", "n"}).Action, "note")
	test.Equal(t, c.Binding([]string{"n"}) == nil, true)
	test.Equal(t, c.Binding([]string{"ctrl+a", "p"}) == nil, true)
	test.Equal(t, *c.Binding([]string{"ctrl+t"}), Binding{[]string{"ctrl+t"}, "theme", map[string]any{"name": "mono"}})
	fn, _ := strconv.Atoi(c.Binding([]string{"ctrl+a", "x", "y"}).Action[4:])
	todo, err := c.Call(fn, map[string]any{"name": `é"]]..os.exit()..[["`, "state": "idle"}, nil)
	test.Equal(t, err, nil)
	test.Equal(t, todo, []Todo{{Op: "say", Text: `é"]]..os.exit()..[[" idle`}})
	todo, err = c.Call(c.Runs["hi"], map[string]any{}, map[string]any{"x": "z"})
	test.Equal(t, err, nil)
	test.Equal(t, todo, []Todo{{Op: "note", Text: "a \"quoted\"\nz"}, {Op: "run", Text: "theme", Args: map[string]any{"name": "mono"}}, {Op: "say", Text: "done"}})
	_, err = c.Call(c.Runs["hi"], map[string]any{}, nil)
	test.Has(t, fmt.Sprint(err), "init.lua:9")
	todo, _ = c.Call(fn, map[string]any{"name": "still", "state": "up"}, nil)
	test.Equal(t, todo[0].Text, "still up")
}

func TestMistakesKeepTheDefaultsAndSayWhatIsWrong(t *testing.T) {
	for text, why := range map[string]string{"x x": "init.lua:1", "tldp.bind('cmd+n', 'note')": "cmd and super", "tldp.bind('n', 'nope')": "no action 'nope'",
		"tldp.set{ them = 'x' }": "unknown setting them", "tldp.set{ theme = 'x' }": "no theme 'x'", "tldp.set{ notify = 'x' }": "true or false", "tldp.set{ old_after = 'x' }": "number of minutes", "tldp.set{ old_after = -1 }": "number of minutes",
		"tldp.theme('a', { warn = 'purplish' })": "not a colour", "tldp.bind(1, 'note')": "must be a string", "tldp.theme('a', { warn = 1 })": "must be a string",
		"os.exit()": "stopped", "tldp.set{ prefix = {} }": "init.lua", "tldp.set{ review = 'x' }": "must be one of", "tldp.action{}": "needs a name", "error('oh')": "init.lua:1: oh"} {
		c := config(t, text)
		test.Has(t, c.Error, why)
		test.Has(t, c.Error, "init.lua")
		test.Equal(t, c.Binding([]string{"n"}).Action, "note")
	}
}

func TestAScriptThatNeverEnds(t *testing.T) {
	t.Parallel()
	began := time.Now()
	c := config(t, "while true do end")
	test.Has(t, c.Error, "init.lua took longer than 5s")
	test.Equal(t, time.Since(began) < 8*time.Second, true)
	test.Equal(t, c.Binding([]string{"n"}).Action, "note")
}

func TestExampleConfigWorks(t *testing.T) {
	c := New("../../examples/init.lua")
	defer c.Stop()
	test.Equal(t, c.Error, "")
	todo, err := c.Call(c.Runs["ship"], map[string]any{"state": "idle"}, nil)
	test.Equal(t, err, nil)
	test.Equal(t, todo[0].Op, "note")
	n, _ := strconv.Atoi(c.Binding([]string{"ctrl+a", "b"}).Action[4:])
	todo, err = c.Call(n, map[string]any{"cwd": t.TempDir() + "/it's"}, nil)
	test.Equal(t, err, nil)
	test.Equal(t, todo, []Todo{{Op: "say", Text: "no branch"}})
}
