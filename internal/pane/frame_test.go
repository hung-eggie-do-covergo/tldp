package pane

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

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
	test.Equal(t, test.StripAll(f[3:7]), "✓ 2 done\n○ three\nWaiting on "+strings.Repeat("─", 29)+"\n- you")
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

func entry(label, cmd, val string) *checks.Entry {
	return &checks.Entry{Label: label, Cmd: cmd, Val: &val}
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
