package pane

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/config"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func TestNoteWithPasteAndEscape(t *testing.T) {
	p := testPane(t)
	inbox := filepath.Join(p.D, "INBOX.md")
	p.Input("nab\x7fc\rd")
	test.Equal(t, []string{p.mode, p.text, store.Read(inbox)}, []string{"note", "ac d", ""})
	p.keys("\x1b")
	test.Equal(t, p.mode, "")
	p.keys("n", "hé", "\r")
	test.Matches(t, store.Read(inbox), `\] hé\n$`)
}

func TestKeysStayOnTheLastLine(t *testing.T) {
	p := testPane(t)
	for _, h := range []int{6, 12, 40} {
		test.Matches(t, p.see(t, 60, h), `\nn note.*space menu$`)
	}
	p.say(strings.Repeat("a message ", 9), 6)
	test.Matches(t, p.see(t, 60, 30), `\nn note.*$`)
	p.keys("n", strings.Repeat("long ", 40))
	test.Matches(t, p.see(t, 60, 30), `\nenter send.*$`)
}

func TestALongStatusScrolls(t *testing.T) {
	p, status := testPane(t), []string{"# T", "[x] first"}
	for i := 0; i < 40; i++ {
		status = append(status, fmt.Sprintf("[ ] step %d", i))
	}
	draw := func() string { p.see(t, 40, 16, status...); return p.see(t, 40, 16, status...) } // the hint appears one frame later
	test.Has(t, draw(), "1 step done", "↑↓ steps")
	test.Matches(t, draw(), `↓ \d+ more`)
	seen := draw()
	for i := 0; i < 60; i++ {
		p.Input("\x1b[B")
		seen += draw()
	}
	for i := 0; i < 40; i++ {
		test.Matches(t, seen, fmt.Sprintf("step %d *\n", i))
	}
	test.HasNot(t, draw(), "more")
	test.Matches(t, draw(), `↑ \d+ above`)
	p.Input("\x1b[5~")
	test.Has(t, draw(), "more")
	p.keys("d", "\r")
	test.Has(t, draw(), "✓ first")
}

func TestPrefixWaitsShowsAndCancels(t *testing.T) {
	p := testPane(t)
	p.Config.Keys = []config.Binding{{[]string{"ctrl+b", "n"}, "note", nil}}
	p.Input("n")
	test.Equal(t, p.mode, "")
	p.Input("\x02")
	test.Has(t, p.see(t, 60, 30), "n  Write a note")
	p.Input("\x1b")
	test.Equal(t, len(p.seq), 0)
	p.Input("\x02n")
	test.Equal(t, p.mode, "note")
}

func TestTerminalBackgroundSwitchesTheTheme(t *testing.T) {
	p := testPane(t)
	p.do("theme", map[string]any{"name": "gruvbox"})
	p.keys("\x1b]11;rgb:ffff/ff", "ff/ffff\x1b\\") // the answer can arrive in two reads
	test.Equal(t, p.Dark, false)
	light := ui.InkOf["warn"]
	p.Input("\x1b]11;rgb:1a1a/1b1b/2626\x07")
	test.Equal(t, p.Dark, true)
	test.Equal(t, ui.InkOf["warn"] != light, true)
	test.Equal(t, p.mode, "")
}

func TestReloadKeepsWorking(t *testing.T) {
	p := testPane(t)
	at := filepath.Join(t.TempDir(), "init.lua")
	t.Setenv("TLDP_CONFIG", at)
	store.Write(at, `tldp.bind("x", function(ctx) ctx:run("theme", { name = "mono" }) ctx:note("from lua") end)`)
	p.Input("R")
	test.Equal(t, p.said, "reloaded")
	p.Input("x")
	for i := 0; i < 100 && !strings.Contains(store.Read(filepath.Join(p.D, "INBOX.md")), "from lua"); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	p.Mu.Lock()
	test.Equal(t, p.Theme, "mono")
	p.Mu.Unlock()
	test.Has(t, store.Read(filepath.Join(p.D, "INBOX.md")), "from lua")
	store.Write(at, "oops(")
	p.Input("R")
	test.Has(t, p.said, "init.lua:1")
	p.Input("n")
	test.Equal(t, p.mode, "note")
}

func TestThePaneSurvivesItsFolderBeingRemoved(t *testing.T) {
	p := testPane(t)
	os.RemoveAll(p.D)
	test.Has(t, test.StripAll(p.Lines(60, 20, 0)), "folder was removed. Press q")
	p.keys("n", "hello", "\r")
	test.Has(t, p.said, "not saved")
}

func alertPane(t *testing.T) (*Pane, *[]string, func(states ...string)) {
	p, sent := testPane(t), &[]string{}
	test.Swap(t, &mux.Alert, func(_ *mux.Place, _, text string) string { *sent = append(*sent, text); return "" })
	return p, sent, func(states ...string) {
		for _, state := range states {
			who := &mux.Who{State: state, Name: "a"}
			p.agentChanged(p.who, who)
			p.who = who
		}
	}
}

func TestTheAgentsStateReachesTheHuman(t *testing.T) {
	p, sent, agent := alertPane(t)
	agent("idle", "working", "idle")
	test.Equal(t, len(*sent), 0) // a short turn
	agent("working")
	p.busySince = p.busySince.Add(-(long + 1) * time.Second)
	agent("blocked", "working", "blocked", "working", "idle", "gone")
	test.Equal(t, *sent, []string{"the agent needs your answer", "the agent has stopped working", "the agent has exited"})
	test.Equal(t, p.Over, false) // one look can fail
	agent("gone")
	test.Equal(t, p.Over, true)
}

func TestAPaneOpenedForAnAgentThatLeftStays(t *testing.T) {
	p, _, agent := alertPane(t)
	agent("gone", "gone", "gone")
	test.Equal(t, p.Over, false) // you opened it to read what it did
}

func TestQuietWhenLookingOrSwitchedOff(t *testing.T) {
	p, sent, agent := alertPane(t)
	p.Input("\x1b[I")
	agent("working", "blocked")
	p.Input("\x1b[O")
	p.Config.Set.Notify = false
	agent("working", "blocked")
	test.Equal(t, len(*sent), 0)
	test.Equal(t, p.mode, "")
	p.Config.Set.Notify = true
	agent("working", "blocked")
	test.Equal(t, len(*sent), 1)
}

func TestChangedChecksStandOut(t *testing.T) {
	p, sent, _ := alertPane(t)
	round := func(val string) { p.Took([]checks.Result{{checks.Check{"ci", "tldp ci-state a/b"}, val, "", 0}}) }
	round("running")
	test.Equal(t, p.live[0].Since, 0.0)
	round("failed: unit")
	test.Equal(t, *sent, []string{"ci: failed: unit"})
	test.Equal(t, p.live[0].Since > 0, true)
	since := p.live[0].Since
	round("failed: unit")
	test.Equal(t, p.live[0].Since, since)
}

func TestNoKeyAtAnySizeBreaksThePane(t *testing.T) {
	testPane(t)
	store.Write(filepath.Join(store.Root, "p", ".agent.json"), `{"mux":"tmux","pane":"%1"}`)
	test.Swap(t, &mux.Poke, func(*mux.Place, string, string) string { return "" })
	test.Swap(t, &mux.GoTo, func(*mux.Place) string { return "" })
	test.Swap(t, &mux.Show, func(*mux.Place, []string, string, bool, int, bool) (*mux.Place, error) { return nil, nil })
	n := 0
	screentest.TypeAround(t, 200, func() (*screen.Screen, func(w, h int) []string) {
		p := New("p")
		n++
		p.live = []*checks.Entry{entry("c", "x", strings.Repeat("漢", n))}
		p.page = somePage()
		return &p.Screen, func(w, h int) []string { return p.draw(tabbed, w, h, 0) }
	})
}
