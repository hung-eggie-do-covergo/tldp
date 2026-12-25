package pane

import (
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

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
