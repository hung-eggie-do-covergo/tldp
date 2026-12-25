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
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/session"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/store/storetest"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func testPane(t *testing.T) *Pane {
	storetest.Folder(t)
	t.Cleanup(func() { ui.BuiltinThemes().Use("terminal", true) })
	return New("p")
}

func (p *Pane) see(t *testing.T, w, h int, status ...string) string {
	t.Helper()
	if status == nil {
		status = []string{"# T", "[ ] a"}
	}
	lines := p.draw(status, w, h, 0)
	test.Equal(t, len(lines), h)
	for _, l := range lines {
		if str.Size(test.Strip(l)) > w {
			t.Fatalf("wider than %d: %q", w, test.Strip(l))
		}
	}
	return test.StripAll(lines)
}

func (p *Pane) keys(keys ...string) {
	for _, k := range keys {
		p.Input(k)
	}
}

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
	test.Has(t, draw(), "1 done", "↑↓ steps")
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
	test.Has(t, draw(), "↓ 10 more")
	p.keys("\x1b[H", "d")
	test.Has(t, draw(), "✓ first")
}

func TestMenuFitsFiltersAndRuns(t *testing.T) {
	p := testPane(t)
	card := entry("api#7", "tldp pr-state acme/api#7", "merged")
	card.Extra = strings.Repeat("T", 99)
	p.live = []*checks.Entry{card}
	p.Input(" ")
	for _, s := range [][2]int{{120, 50}, {60, 30}, {32, 12}, {24, 9}} {
		for i, row := range p.choices() {
			p.pick = i
			test.Has(t, p.see(t, s[0], s[1]), str.First(row.Title, 8))
		}
	}
	p.Input("open")
	test.Equal(t, p.choices()[0].Title, "Open api#7")
	p.Input("\r")
	test.Equal(t, opened[len(opened)-1], "https://github.com/acme/api/pull/7")
	p.Input(" ")
	p.Input("zzz\r")
	test.Equal(t, p.mode, "panel")
	test.Has(t, p.see(t, 60, 30), "nothing matches")
	p.Input("\x15write a\r")
	test.Equal(t, p.mode, "note")
}

func TestMenuSaysWhyAnActionIsOff(t *testing.T) {
	p := testPane(t)
	p.keys(" ", "poke\r")
	test.Has(t, p.said, "No agent is linked")
	p.who = &mux.Who{State: "idle", Name: "a"}
	test.Equal(t, p.unavailable("poke"), "")
	p.facts.Heard = true
	test.Has(t, p.unavailable("poke"), "listening")
}

func TestThemeListPreviewsAndGoesBack(t *testing.T) {
	p := testPane(t)
	p.keys("t", "\x1b[B")
	test.Equal(t, p.Theme, "tokyo-night")
	p.see(t, 60, 30)
	p.Input("\x1b")
	test.Equal(t, []string{p.Theme, p.mode}, []string{"terminal", ""})
	p.keys("t", "gruv", "\r")
	test.Equal(t, []string{p.Theme, p.mode}, []string{"gruvbox", ""})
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

// --- tabs

var tabbed = []string{"# T", "intro", "## Build: api", "[x] one", "[ ] two", "## Waiting on", "- you: say yes (you)", "## Live", "same name", "## Empty", ""}

func tabPane(t *testing.T) *Pane {
	p := testPane(t)
	e := entry("api", "x", "failed")
	e.Code = 1
	p.live = []*checks.Entry{e}
	return p
}

func TestEachSectionIsATabAndAllShowsEverything(t *testing.T) {
	p := tabPane(t)
	test.Has(t, p.see(t, 60, 30, tabbed...), " Build 1/2 ", "intro", "api", "two", "say yes", "same name")
	test.Equal(t, p.view.Tabs, []string{"All", "Now", "Live", "Build: api", "Waiting on", "Live 2"})
}

func TestLogsStayOutOfEverythingButTheirOwnTab(t *testing.T) {
	p, status := testPane(t), []string{"# T", "[ ] ship", "## Log", "- old story (you)", "[x] x", "## Login", "[ ] form"}
	for i := 1; i < 3; i++ {
		page := p.see(t, 60, 30, status...)
		test.Has(t, page, "ship", "form", " 0/2", " Log")
		test.HasNot(t, page, "old story")
		test.HasNot(t, page, "for you")
		p.Input("2")
	}
	test.Equal(t, p.view.Tabs, []string{"All", "Now", "Steps", "Login", "Log"})
	p.Input("5")
	test.Has(t, p.see(t, 60, 30, status...), "old story")
}

func TestNowSaysWhatNeedsYouWhatBrokeAndWhatIsNext(t *testing.T) {
	p := tabPane(t)
	status := []string{"# T", "## Build", "[x] one", "[~] two", "[ ] three", "[ ] four", "## Waiting on", "- the bot", "- say yes (you)"}
	test.Has(t, p.see(t, 60, 30, status...), "1 for you")
	test.Equal(t, p.view.Tab, "All")
	p.Input("2")
	page := p.see(t, 60, 30, status...)
	last := 0
	for _, x := range []string{"Needs you ─", "say yes", "Broken ─", "failed", "Doing ─", "two", "Next ─", "three"} {
		at := strings.Index(page, x)
		test.Equal(t, at > last, true)
		last = at
	}
	for _, x := range []string{"one", "four", "the bot"} {
		test.HasNot(t, page, x)
	}
}

func TestMovingBetweenTabs(t *testing.T) {
	p := tabPane(t)
	p.keys("\x1b[D", "\x1b[Z", "3") // before anything was drawn there are no tabs
	p.see(t, 60, 30, tabbed...)
	for _, x := range [][3]string{{"3", "failed", "two"}, {"\t", "two", "failed"}, {"5", "say yes", "two"}, {"\x1b[D", "two", "say yes"}, {"6", "same name", "failed"},
		{"\x1b[C", "intro", "nothing"}, {"\x1b[Z", "same name", "intro"}, {"9", "same name", "intro"}, {"1", "intro", "nothing"}} {
		p.Input(x[0])
		out := p.see(t, 60, 30, tabbed...)
		test.Has(t, out, x[1])
		test.HasNot(t, out, x[2])
	}
}

func TestOverallProgressStaysWhileTheTabHasItsOwnCount(t *testing.T) {
	p, status := tabPane(t), []string{"# T", "## A", "[x] a", "## B", "[x] b", "[ ] c"}
	test.Has(t, p.see(t, 60, 30, status...), "━ 2/3")
	p.Input("5")
	test.Has(t, p.see(t, 60, 30, status...), "━ 2/3", " B 1/2 ")
}

func TestAnIdleAgentStillMoves(t *testing.T) {
	p, seen := testPane(t), map[string]bool{}
	p.who = &mux.Who{State: "idle", Name: "a"}
	for tick := 0; tick < 12; tick++ {
		seen[test.StripAll(p.draw([]string{"# T"}, 60, 20, tick))] = true
	}
	test.Equal(t, len(seen), 3)
}

func TestATabThatDisappearsFallsBackToAll(t *testing.T) {
	p := tabPane(t)
	p.see(t, 60, 30, tabbed...)
	p.Input("5")
	test.Has(t, p.see(t, 60, 30, "# T", "intro", "## Build: api", "[ ] two"), "intro")
}

func TestNoTabsWhenThereIsNothingToSeparateOrNoRoom(t *testing.T) {
	p := testPane(t)
	p.see(t, 60, 30, "# T", "[ ] a", "[x] b")
	test.Equal(t, len(p.view.Tabs), 0)
	p.see(t, 60, 10, tabbed...)
	test.Equal(t, len(p.view.Tabs), 0)
}

func TestManyLongTabsStayOnTwoLinesThatFit(t *testing.T) {
	tabs := []Tab{}
	for i := 0; i < 20; i++ {
		tabs = append(tabs, Tab{fmt.Sprintf("A rather long heading %d", i), "1/2", ""})
	}
	for _, w := range []int{20, 34, 60} {
		rows := tabBar(tabs, 0, w)
		test.Equal(t, len(rows), 2)
		for _, l := range rows {
			test.Equal(t, str.Size(test.Strip(l)) <= w, true)
		}
	}
}

// --- what reaches the human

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
	round := func(val string) { p.Took([]checks.Result{{checks.Check{"ci", "x"}, val, "", 0}}) }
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
		return &p.Screen, func(w, h int) []string { return p.draw(tabbed, w, h, 0) }
	})
}

func TestMergedPRsStepAside(t *testing.T) {
	p := testPane(t)
	done, open := entry("api#7", "tldp pr-state acme/api#7", "merged"), entry("web#8", "tldp pr-state acme/web#8", "approved · checks passed")
	done.Extra, done.Since, open.Extra = "Add export", proc.Now()-7200, "Show it"
	p.live = []*checks.Entry{done, open}
	test.Matches(t, test.StripAll(p.draw([]string{"# T"}, 60, 30, 0)), `web#8 Show it\n +approved · checks passed\n✓ api#7 merged · 2h ago  Add export\n`)
	p.see(t, 24, 12)
	done.Since, done.Moved = proc.Now(), map[string]bool{"merged": true} // stands out at first
	test.Matches(t, test.StripAll(p.draw([]string{"# T"}, 60, 30, 0)), `api#7 Add export\n +merged`)
}

func TestScheduledIsOneTab(t *testing.T) {
	p := testPane(t)
	p.jobs = []session.Job{{ID: "1", Text: "check the deploy", Next: time.Now().Add(time.Hour)}}
	status := []string{"# T", "[ ] a", "## Scheduled", "- then tell QA (you)", "## Later", "- b"}
	screen := test.StripAll(p.draw(status, 60, 30, 0))
	test.Equal(t, strings.Count(screen, "Scheduled"), 2) // the tab and the heading
	test.Has(t, screen, "check the deploy")
	test.Has(t, screen, "then tell QA")
	p.view.Tab = "Scheduled"
	screen = test.StripAll(p.draw(status, 60, 30, 0))
	test.Has(t, screen, "then tell QA")
	test.HasNot(t, screen, "- b")
	p.jobs, p.view.Tab = nil, "Scheduled" // nothing planned: an ordinary section
	test.Has(t, test.StripAll(p.draw(status, 60, 30, 0)), "then tell QA")
}

func TestStaleStepsAndMissedChecksShow(t *testing.T) {
	p := testPane(t)
	at := filepath.Join(p.D, "STATUS.md")
	raw := func(wide int) string {
		p.facts.Age = status.StepsAge(p.D)
		return strings.Join(p.draw(str.Lines(store.Read(at)), wide, 30, 0), "\n")
	}
	draw := func() string { return test.Strip(raw(60)) }
	store.Write(at, "# T\n[~] a\n")
	test.HasNot(t, draw(), "updated")
	old := time.Now().Add(-3 * time.Hour)
	os.Chtimes(at, old, old)
	test.Has(t, draw(), "0/1 · updated 3h ago")
	test.HasNot(t, raw(60), ui.Paint("updated 3h ago", "warn"))
	p.who = &mux.Who{State: "working", Name: "a"}
	test.Has(t, raw(60), ui.Paint("updated 3h ago", "warn"))
	store.Write(at, "# T\n[~] a\n[ ] b (you)\n")
	recent := time.Now().Add(-12 * time.Minute)
	os.Chtimes(at, recent, recent)
	test.Has(t, test.Strip(raw(50)), "0/2 · 1 for you · 12m old") // no room for more
	for minutes, shown := range map[float64]bool{0: false, 5: true, 20: false} {
		p.Config.Set.OldAfter = minutes
		test.Equal(t, strings.Contains(draw(), "updated 12m ago"), shown)
	}
	p.Config.Set.OldAfter = 10
	store.Write(at, "# T\n[x] a\n")
	os.Chtimes(at, old, old)
	test.HasNot(t, draw(), "updated")
	p.who, p.facts.Heard, p.facts.Blind = &mux.Who{State: "idle", Name: "a"}, true, true
	test.Has(t, draw(), "hears notes, not checks")
}
