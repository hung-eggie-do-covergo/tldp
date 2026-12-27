package pane

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func TestClickingInThePane(t *testing.T) {
	p := tabPane(t)
	draw := func() []string { return p.draw(tabbed, 60, 30, 0) }
	screentest.Click(t, &p.Screen, draw(), "Waiting on")
	test.Equal(t, p.view.Tab, "Waiting on")
	screentest.Click(t, &p.Screen, draw(), "All")
	test.Equal(t, p.view.Tab, "All")
	screentest.Click(t, &p.Screen, draw(), "n note")
	test.Equal(t, p.mode, "note")
	p.keys("hi")
	screentest.Click(t, &p.Screen, draw(), "esc cancel")
	test.Equal(t, p.mode, "")
	screentest.Click(t, &p.Screen, draw(), "say yes") // plain text does nothing
	test.Equal(t, p.mode+p.view.Tab, "All")
	p.live[0].Cmd = "tldp pr-state acme/api#7"
	p.live[0].Label = "api#7"
	screentest.Click(t, &p.Screen, draw(), "api#7")
	test.Equal(t, opened[len(opened)-1], "https://github.com/acme/api/pull/7")
}

func TestClickingTheMenu(t *testing.T) {
	p := testPane(t)
	draw := func() []string { return p.draw([]string{"# T"}, 60, 30, 0) }
	screentest.Click(t, &p.Screen, draw(), "space menu")
	test.Equal(t, p.mode, "panel")
	screentest.Click(t, &p.Screen, draw(), "Pane") // a heading
	test.Equal(t, p.mode, "panel")
	screentest.Click(t, &p.Screen, draw(), "Change theme")
	test.Equal(t, p.mode, "theme")
	screentest.Click(t, &p.Screen, draw(), "gruvbox")
	test.Equal(t, []string{p.mode, p.Theme}, []string{"theme", "gruvbox"})
	screentest.Click(t, &p.Screen, draw(), "gruvbox")
	test.Equal(t, []string{p.mode, p.Theme}, []string{"", "gruvbox"})
	screentest.Click(t, &p.Screen, draw(), "space menu")
	p.draw([]string{"# T"}, 60, 30, 0)
	p.Zones = nil
	p.Input("\x1b[<0;1;1M") // outside the box
	test.Equal(t, p.mode, "")
}

func TestTryingTheLooks(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	p := testPane(t)
	t.Cleanup(func() { ui.Look = "plain" })
	p.Input(darkGround)
	p.keys(" ", "change look", "\r")
	test.Equal(t, []string{p.mode, ui.Look}, []string{"look", "glass"})
	test.Matches(t, p.see(t, 60, 30), "glass +in use")
	p.keys("\x1b[B")
	test.Equal(t, ui.Look, "quiet")
	p.keys("\x1b")
	test.Equal(t, []string{p.mode, ui.Look}, []string{"", "glass"})
	p.do("look", nil)
	p.keys("plain", "\r")
	test.Equal(t, []string{p.mode, ui.Look}, []string{"", "plain"})
	test.Has(t, p.see(t, 80, 30), `keep it with tldp.set{ look = "plain" }`)
}

func TestTheWheelScrolls(t *testing.T) {
	p, status := testPane(t), []string{"# T"}
	for i := 0; i < 60; i++ {
		status = append(status, fmt.Sprintf("[ ] step %d", i))
	}
	draw := func() []string { return p.draw(status, 40, 16, 0) }
	draw()
	p.Input("\x1b[<65;5;5M\x1b[<65;5;5M\x1b[<64;5;5M")
	test.Equal(t, p.view.Scroll, 3)
	screentest.Click(t, &p.Screen, draw(), "more")
	test.Equal(t, p.view.Scroll, 13)
	screentest.Click(t, &p.Screen, draw(), "above")
	test.Equal(t, p.view.Scroll, 3)
	p.Input(strings.Repeat("\x1b[<64;5;5M", 9))
	test.Equal(t, p.view.Scroll, 0)
}

func TestAReportCutInTwoTypesNothing(t *testing.T) {
	p := testPane(t)
	screentest.Click(t, &p.Screen, p.draw([]string{"# T"}, 60, 30, 0), "n note")
	p.Input("a\x1b[<0;1")
	p.Input("2;3Mb\x1b[<16;1;1M\x1b[<2;1;1M")
	test.Equal(t, p.text, "ab")
	p.Input("\x1b")
	test.Equal(t, p.mode, "")
}

func TestNoClickAnywhereBreaksThePane(t *testing.T) {
	testPane(t)
	store.Write(filepath.Join(store.Root, "p", ".agent.json"), `{"mux":"tmux","pane":"%1"}`)
	test.Swap(t, &mux.Poke, func(*mux.Place, string, string) string { return "" })
	test.Swap(t, &mux.GoTo, func(*mux.Place) string { return "" })
	test.Swap(t, &mux.Show, func(*mux.Place, []string, string, bool, int, bool) (*mux.Place, error) { return nil, nil })
	screentest.ClickAround(t, 100, func() (*screen.Screen, func(w, h int) []string) {
		p := New("p")
		p.who = &mux.Who{State: "idle", Name: "漢"}
		return &p.Screen, func(w, h int) []string { return p.draw(tabbed, w, h, 0) }
	})
}

func TestHoverShowsWhatAClickWouldHit(t *testing.T) {
	p := tabPane(t)
	shift := 1
	tinted := func(text string) string { // what is tinted once the mouse is over text
		x, y := screentest.Locate(t, &p.Screen, p.draw(tabbed, 60, 30, 0), text)
		x += shift
		p.Input(fmt.Sprintf("\x1b[<35;%d;%dM", x, y))
		lines := p.draw(tabbed, 60, 30, 0)
		plain := test.StripAll(lines)
		p.Zones = ui.FindZones(lines)
		before := strings.Join(lines, "\n")
		p.Hover(lines, 60)
		test.Equal(t, test.Strip(strings.ReplaceAll(test.StripAll(lines), ui.ZoneMark, "")), test.Strip(plain))
		if strings.Join(lines, "\n") == before {
			return ""
		}
		var out strings.Builder
		on := false
		for _, l := range lines {
			for _, part := range regexp.MustCompile(`\x1b\]8;;[^\x1b]*\x1b\\|\x1b\[[\d;]*m|[\s\S]`).FindAllString(l, -1) {
				switch {
				case part == "\033["+ui.InkOf["hover"]+"m":
					on = true
				case part == "\033[0m":
					on = false
				case part[0] != '\033' && on:
					out.WriteString(part)
				}
			}
		}
		return out.String()
	}
	test.Equal(t, tinted("Waiting on"), "") // not in focus
	p.Input("\x1b[I")
	test.Equal(t, strings.TrimSpace(tinted("Waiting on")), "Waiting on")
	test.Equal(t, p.view.Tab, "All") // hovering does nothing else
	test.Equal(t, tinted("n note"), "n note")
	test.Equal(t, strings.TrimSpace(tinted("say yes")), "● you: say yes (you)")
	lines := p.draw(tabbed, 60, 30, 0)
	p.Zones, p.Pointer.Seen = ui.FindZones(lines), time.Now().Add(-2*time.Second) // the mouse has left, which nothing reports
	before := strings.Join(lines, "\n")
	p.Hover(lines, 60)
	test.Equal(t, strings.Join(lines, "\n"), before)
	shift = 0
	test.Equal(t, tinted("● you: say yes"), "") // left of the pane
	shift = 1
	tinted("n note")
	p.Input("\x1b[O") // focus left
	test.Equal(t, p.Pointer.X, 0)
	test.Equal(t, tinted("n note"), "") // the mouse passes over on its way elsewhere
	p.Input("\x1b[I")
	p.Input("n")
	test.Equal(t, tinted("Waiting on"), "") // tabs do nothing while a note is written
	test.Equal(t, tinted("esc cancel"), "esc cancel")
}
