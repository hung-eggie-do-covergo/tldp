package pane

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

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
		{"\x1b[C", "intro", "nothing"}, {"\x1b[Z", "same name", "two"}, {"9", "same name", "two"}, {"1", "intro", "nothing"}} {
		p.Input(x[0])
		out := p.see(t, 60, 30, tabbed...)
		test.Has(t, out, x[1])
		test.HasNot(t, out, x[2])
	}
}

func TestOverallProgressStaysWhileTheTabHasItsOwnCount(t *testing.T) {
	p, status := tabPane(t), []string{"# T", "## A", "[x] a", "## B", "[x] b", "[ ] c"}
	test.Has(t, p.see(t, 60, 30, status...), "━ 2/3")
	p.Input("4")
	test.Has(t, p.see(t, 60, 30, status...), "━ 2/3", " B 1/2 ")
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

func TestLookingBackAtFinishedWork(t *testing.T) {
	p, status := testPane(t), []string{"# T", "## Old", "[x] dig", "note", "## Older", "[x] draw", "## Build", "[x] pour", "[ ] roof"}
	see := func() string { return p.see(t, 60, 30, status...) }
	click := func(does string) { p.Pointed(ui.Mouse{Kind: "click", Does: does, X: 9}) }
	page := see()
	test.Has(t, page, "2 sections done", "pour", "roof")
	test.HasNot(t, page, "Old")

	p.keys("\x1b[A", "\x1b[B", "\x1b[B", "\x1b[B") // to the last step, and then the line itself
	test.Has(t, see(), "enter see what is done")
	p.Input("\r")
	test.Matches(t, see(), `(?s)Finished.*Old +1/1.*Older +1/1.*Still going.*Build +1/2`)
	p.Input("draw") // finds a step
	test.HasNot(t, see(), "Build  ")
	p.Input("\r")
	page = see()
	test.Has(t, page, " Older 1/1 ", "✓ draw", "esc back")
	test.HasNot(t, page, "roof")

	p.Input("\x1b")
	see()
	test.Equal(t, []any{p.mode, p.pick, p.view.Tab}, []any{"past", 1, "All"})
	click("row:0")
	test.Has(t, see(), "✓ dig", "note")
	p.Input("\x1b[D") // to a tab: it is over
	test.HasNot(t, see(), "Old")
	click("do:done")
	test.Has(t, see(), "Older")
	p.keys("\x1b", "\x1b")
	test.HasNot(t, see(), "Old")
}
