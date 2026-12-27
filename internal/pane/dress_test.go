package pane

import (
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

const darkGround = "\x1b]11;rgb:1a1a/1b1b/2626\x1b\\" // what a terminal answers

func TestSurfacesNeedTheTerminalsColour(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	p := testPane(t)
	t.Cleanup(func() { ui.Look = "plain" })
	doc := []string{"# T", "About it.", "## Build", "- [x] a", "- [ ] pick one (you)", "", "## Later", "- [ ] b"}
	test.Has(t, p.see(t, 60, 40, doc...), "Build ───", "pick one (you)")
	p.Input(darkGround)
	test.Matches(t, p.see(t, 60, 40, doc...), `▄{60}\n  T +\n  About it\. +\n(?s).*▀{60}\n.*▄{60}\n  Build +1/2  \n  ✓ a +\n▎ ● pick one +\n▀{60}\n▄{60}\n  Later`)

	p.Config.Set.Look = "quiet"
	p.Recolour()
	test.Matches(t, p.see(t, 60, 40, doc...), `▎ ● pick one +\n +\n  Later +0/1  \n  ○ b\n`)
	p.Theme = "mono"
	p.Recolour()
	test.Has(t, p.see(t, 60, 40, doc...), "Build ───")
}

func TestFinishedSectionsMakeRoomForWhatIsLeft(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	p := testPane(t)
	t.Cleanup(func() { ui.Look = "plain" })
	p.Input(darkGround)
	doc := []string{"# T", "## Old", "[x] a", "[x] b", "[x] c", "", "## Older", "[x] d", "", "## Build", "[x] e", "[ ] look (you); then go", "", "## Waiting on", "- (you): the button"}
	for _, h := range []int{26, 60} { // whether they would fit or not
		got := p.see(t, 60, h, doc...)
		test.Matches(t, got, `Waiting on +\n▄{60}\n  Build +1/2  \n  ✓ e +\n▎ ● look; then go +\n`)
		test.Matches(t, got, `▎ ● the button +\n`)
		test.Matches(t, got, `\n  ✓ 2 sections done +d open  \n▄+\n  Scratch pad +s write  \n▀+\n[^\n]*\n[^\n]*$`)
		test.HasNot(t, got, "Old")
	}
}

func TestSurfacesFitEverySizeAndCanBeClicked(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	testPane(t)
	t.Cleanup(func() { ui.Look = "plain" })
	test.Swap(t, &mux.Poke, func(*mux.Place, string, string) string { return "" })
	test.Swap(t, &mux.GoTo, func(*mux.Place) string { return "" })
	test.Swap(t, &mux.Show, func(*mux.Place, []string, string, bool, int, bool) (*mux.Place, error) { return nil, nil })
	n := 0
	open := func() (*screen.Screen, func(w, h int) []string) {
		p := New("p")
		n++
		p.Config.Set.Look = []string{"glass", "quiet"}[n%2]
		p.Input(darkGround)
		p.page = somePage()
		p.who = &mux.Who{State: "idle", Name: "claude-code"}
		return &p.Screen, func(w, h int) []string {
			lines := p.draw(tabbed, w, h, 0)
			for _, l := range lines {
				if l = test.Strip(l); w >= 40 && str.Size(l) > w || strings.ContainsAny(l, headMark+yoursMark+proofMark+looseMark) {
					t.Fatalf("at %dx%d: %q", w, h, l)
				}
			}
			return lines
		}
	}
	screentest.ClickAround(t, 12, open)
	screentest.TypeAround(t, 12, open)
}
