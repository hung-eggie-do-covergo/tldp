package pane

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func TestAnIdleAgentStillMoves(t *testing.T) {
	p, seen := testPane(t), map[string]bool{}
	p.who = &mux.Who{State: "idle", Name: "a"}
	for tick := 0; tick < 12; tick++ {
		seen[test.StripAll(p.draw([]string{"# T"}, 60, 20, tick))] = true
	}
	test.Equal(t, len(seen), 3)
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

const prA = "tldp pr-state acme/api#38"

func TestTheFooterSurvivesAFullPane(t *testing.T) {
	live := []*checks.Entry{}
	for i := 0; i < 20; i++ {
		live = append(live, entry(fmt.Sprint(i), "x", "x"))
	}
	for h := 3; h < 30; h++ {
		f := Frame{Name: "n", Status: []string{"# T", "[ ] a"}, Live: live, Width: 40, Height: h, Footer: []string{"p1", "p2"}}.draw()
		test.Equal(t, f[len(f)-2:], []string{"p1", "p2"})
		test.Equal(t, len(f) <= h, true)
	}
}

func TestAShortPaneFoldsFinishedStepsFirst(t *testing.T) {
	f := Frame{Name: "n", Status: []string{"# T", "[x] one", "[x] two", "[ ] three", "## Waiting on", "- you"}, Width: 40, Height: 8}.draw()
	test.Equal(t, test.StripAll(f[3:]), "○ three\nWaiting on "+strings.Repeat("─", 29)+"\n- you\n\n✓ 2 steps done")
}

func TestFramesFitEverySize(t *testing.T) {
	d, at := t.TempDir(), proc.Now()
	store.Write(filepath.Join(d, "checks.tsv"), "api#38\t"+prA+"\n")
	card := entry("api#38", prA, "changes requested · merge conflicts · 12 checks failed · 3 open threads")
	card.Extra, card.Since, card.Moved = strings.Repeat("T", 90), at-5, map[string]bool{"3 open threads": true}
	running, failed, stale := entry("ci", "x", "running"), entry("bad", "x", "failed "+strings.Repeat("y", 90)), entry("old", "x", strings.Repeat("y", 90))
	running.Since, failed.Code, stale.Fails, stale.Since = at-5, 1, 2, at-5
	live := []*checks.Entry{card, {Label: "web#1", Cmd: "tldp pr-state acme/api#1", Error: "gh: could not resolve host", Fails: 1}, running, failed, stale, {Label: "new", Cmd: "x", Error: "boom", Fails: 1}}
	status := []string{"# T [P](https://x.y)", "", "- [x] done a#1", "[~] doing", "- [ ] todo", "## Waiting on", "- " + strings.Repeat("z", 200)}
	for _, s := range [][2]int{{100, 50}, {45, 40}, {30, 14}, {20, 5}} {
		f := Frame{Name: "n", Facts: Facts{Known: checks.Owners(d)}, Status: status, Live: live, Busy: true, Width: s[0], Height: s[1], Now: at, Tick: 1}.draw()
		test.Equal(t, len(f) <= s[1], true)
		for _, l := range f {
			if n := str.Size(test.Strip(l)); n > s[0] && (s[0] >= 40 || n > s[0]+20) {
				t.Fatalf("%d wide at %v: %q", n, s, test.Strip(l))
			}
		}
	}
	f := Frame{Name: "n", Facts: Facts{Known: checks.Owners(d)}, Status: status, Live: live, Busy: true, Width: 100, Height: 50, Now: at, Tick: 1}.draw()
	test.Matches(t, test.Strip(f[1]), " 1/3$")
	test.Has(t, test.StripAll(f), "\n  changes requested · merge conflicts · 12 checks failed · 3 open threads · 5s ago\n")
	Frame{Name: "n", Facts: Facts{Known: checks.Owners(d)}, Width: 40, Height: 20}.draw()
}

func TestUnreadNotesSayWhetherAnyoneListens(t *testing.T) {
	f := Frame{Name: "n", Status: []string{"# T"}, Width: 60, Height: 14, Facts: Facts{Unread: 2}}
	test.Has(t, test.StripAll(f.draw()), "● 2 unread notes: nothing is listening")
	f.Unread, f.Heard = 1, true
	test.Has(t, test.StripAll(f.draw()), "● 1 unread note")
	test.HasNot(t, test.StripAll(f.draw()), "listening")
}

func TestWhatTheWorkIsAboutStaysOnTop(t *testing.T) {
	doc := []string{"# Save cards", "", "Cards can be saved without", "a charge.", "", "- [x] a", "## Later", "- [ ] b"}
	f := Frame{Name: "n", Status: doc, Width: 30, Height: 24, View: &View{Tab: "Later"}}
	want := "┌─ Save cards ───────────────┐\n│ Cards can be saved without │\n│ a charge.                  │\n└────────────────────────────┘\n"
	for _, tab := range []string{"Later", "All"} {
		f.View.Tab = tab
		got := test.StripAll(f.draw())
		test.Has(t, got, want)
		test.Equal(t, strings.Count(got, "a charge"), 1)
	}
	f.Height = 16 // no room for the box
	test.Has(t, test.StripAll(f.draw()), "Save cards\n", "Cards can be saved")

	f.Height, f.Status = 40, []string{"# T", strings.Repeat("word ", 40) + "end", "- [ ] a"}
	got := test.StripAll(f.draw())
	test.Has(t, got, "…", "end\n") // cut in the box, whole in the list
	for _, l := range strings.Split(got, "\n") {
		if str.Size(l) > 30 {
			t.Fatalf("too wide: %q", l)
		}
	}
}

func TestANarrowPaneKeepsWhatIsForYou(t *testing.T) {
	doc := []string{"# T", "- [x] a", "- [ ] b (you)"}
	f := Frame{Name: "p", Status: doc, Width: 30, Height: 20, OldAfter: 10, Facts: Facts{Age: 720, Edited: true}, Newer: "v9.9.9"}
	seen := test.StripAll(f.draw())
	test.Has(t, seen, "1/2 · 1 for you", "↑ tldp v9.9.9 is out\n", "↑ tldp can keep these steps")
	test.HasNot(t, seen, "click")
	f.Width = 80
	test.Has(t, test.StripAll(f.draw()), "1 for you · updated 12m ago", "these steps: click here, or see the menu")
}
