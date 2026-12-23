package main

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// at finds text in a frame and prepares the screen for a click there, as the drawing loop does.
func (s *Screen) at(t *testing.T, lines []string, text string) (x, y int) {
	t.Helper()
	s.zones = findZones(lines)
	for row, l := range lines {
		if strings.Contains(l, zoneMark) {
			t.Fatalf("a mark reached the terminal: %q", l)
		}
		if at := strings.Index(strip(l), text); at >= 0 {
			for _, ch := range strip(l)[:at] {
				x += columns(ch)
			}
			return x + 1, row + 1
		}
	}
	t.Fatalf("no %q in:\n%s", text, stripAll(lines))
	return
}

func (s *Screen) click(t *testing.T, lines []string, text string) {
	t.Helper()
	x, y := s.at(t, lines, text)
	s.input(fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x, y, x, y))
}

func TestZonesAreFoundAndTakenOut(t *testing.T) {
	lines := []string{"漢 " + zone("a", paint("one", "good")) + zone("b", "two") + " " + "\033]8;;https://x.y/z\033\\link\033]8;;\033\\" + " end"}
	zones := findZones(lines)
	equal(t, zones, []Zone{{0, 3, 6, "a"}, {0, 6, 9, "b"}, {0, 10, 14, "open:https://x.y/z"}})
	hasNot(t, lines[0], zoneMark)
	has(t, lines[0], "https://x.y/z")
	equal(t, strip(lines[0]), "漢 onetwo link end")
}

func TestClickingInThePane(t *testing.T) {
	p := tabPane(t)
	draw := func() []string { return p.draw(tabbed, 60, 30, 0) }
	p.click(t, draw(), "Waiting on")
	equal(t, p.view.Tab, "Waiting on")
	p.click(t, draw(), "All")
	equal(t, p.view.Tab, "All")
	p.click(t, draw(), "n note")
	equal(t, p.mode, "note")
	p.keys("hi")
	p.click(t, draw(), "esc cancel")
	equal(t, p.mode, "")
	p.click(t, draw(), "say yes") // plain text does nothing
	equal(t, p.mode+p.view.Tab, "All")
	p.live[0].Cmd = "tldp pr-state acme/api#7"
	p.live[0].Label = "api#7"
	p.click(t, draw(), "api#7")
	equal(t, opened[len(opened)-1], "https://github.com/acme/api/pull/7")
}

func TestClickingTheMenu(t *testing.T) {
	p := testPane(t)
	draw := func() []string { return p.draw([]string{"# T"}, 60, 30, 0) }
	p.click(t, draw(), "space menu")
	equal(t, p.mode, "panel")
	p.click(t, draw(), "Pane") // a heading
	equal(t, p.mode, "panel")
	p.click(t, draw(), "Change theme")
	equal(t, p.mode, "theme")
	p.click(t, draw(), "gruvbox")
	equal(t, []string{p.mode, p.theme}, []string{"theme", "gruvbox"})
	p.click(t, draw(), "gruvbox")
	equal(t, []string{p.mode, p.theme}, []string{"", "gruvbox"})
	p.click(t, draw(), "space menu")
	p.draw([]string{"# T"}, 60, 30, 0)
	p.zones = nil
	p.input("\x1b[<0;1;1M") // outside the box
	equal(t, p.mode, "")
}

func TestTheWheelScrolls(t *testing.T) {
	p, status := testPane(t), []string{"# T"}
	for i := 0; i < 60; i++ {
		status = append(status, fmt.Sprintf("[ ] step %d", i))
	}
	draw := func() []string { return p.draw(status, 40, 16, 0) }
	draw()
	p.input("\x1b[<65;5;5M\x1b[<65;5;5M\x1b[<64;5;5M")
	equal(t, p.view.Scroll, 3)
	p.click(t, draw(), "more")
	equal(t, p.view.Scroll, 13)
	p.click(t, draw(), "above")
	equal(t, p.view.Scroll, 3)
	p.input(strings.Repeat("\x1b[<64;5;5M", 9))
	equal(t, p.view.Scroll, 0)
}

func TestAReportCutInTwoTypesNothing(t *testing.T) {
	p := testPane(t)
	p.click(t, p.draw([]string{"# T"}, 60, 30, 0), "n note")
	p.input("a\x1b[<0;1")
	p.input("2;3Mb\x1b[<16;1;1M\x1b[<2;1;1M")
	equal(t, p.text, "ab")
	p.input("\x1b")
	equal(t, p.mode, "")
}

func TestReviewingWithTheMouse(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	draw := func() []string { return r.lines(100, 40, 0) }
	r.click(t, draw(), "+c")
	equal(t, []string{r.mode, r.line(r.row()).Text}, []string{"", "+c"})
	r.click(t, draw(), "+c") // again: comment on it
	equal(t, []string{r.mode, r.editing.Place}, []string{"write", "f.py:2"})
	r.input("why?")
	r.click(t, draw(), "enter save")
	has(t, r.see(t, 100, 40), "▎why?")

	x, y := r.Screen.at(t, draw(), "-b") // drag over two lines
	_, to := r.Screen.at(t, draw(), "+c")
	r.input(fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<32;%d;%dM\x1b[<0;%d;%dm", x, y, x, to, x, to))
	r.click(t, draw(), "c comment on the selection")
	equal(t, r.editing.Place, "f.py:2")
	r.input("both\r")

	r.click(t, draw(), "g.py")
	hasNot(t, r.see(t, 100, 40), "+two")
	r.click(t, draw(), "g.py  +2")
	has(t, r.see(t, 100, 40), "+two")

	r.click(t, draw(), "t side by side")
	equal(t, r.split, true)
	r.click(t, draw(), "-b")
	equal(t, r.onLeft, true)
	r.click(t, draw(), "+c")
	equal(t, r.onLeft, false)
	r.click(t, draw(), "? keys")
	equal(t, r.mode, "help")
	r.click(t, draw(), "half a page")
	equal(t, r.mode, "")
	was := r.at
	r.input("\x1b[<65;1;1M")
	equal(t, r.at, was+3)
	r.click(t, draw(), "s send 2")
	equal(t, r.sent, []Said{{"f.py:2", "why?"}, {"f.py:2", "both"}})
}

func TestChoosingAWorktreeWithTheMouse(t *testing.T) {
	p := newPicker(t.TempDir(), []*Tree{{Path: "/a", Name: "a", Branch: "x"}, {Path: "/b", Name: "b", Branch: "y"}})
	p.click(t, p.lines(60, 20, 0), "/b")
	equal(t, p.picked.Path, "/b")
}

func TestNoClickAnywhereBreaksAScreen(t *testing.T) {
	diff := one + two
	r, open := testReview(t, &diff)
	swap(t, &show, func(*Place, []string, string, bool, int, bool) (*Place, error) { return nil, nil })
	swap(t, &poke, func(*Place, string, string) string { return "" })
	swap(t, &goTo, func(*Place) string { return "" })
	write(r.d+"/.agent.json", `{"mux":"tmux","pane":"%1"}`)
	rnd := rand.New(rand.NewSource(2))
	for n := 0; n < 200; n++ {
		p := newPane("p")
		p.who = &Who{State: "idle", Name: "漢"}
		s, lines := &p.Screen, func(w, h int) []string { return p.draw(tabbed, w, h, 0) }
		if n%2 == 0 {
			r := open()
			s, lines = &r.Screen, func(w, h int) []string { return r.lines(w, h, 0) }
		}
		for i := 0; i < 60 && !s.over; i++ {
			w, h := 20+rnd.Intn(130), 1+rnd.Intn(50)
			s.zones = findZones(lines(w, h))
			for _, z := range s.zones {
				if z.Row >= h || z.From < 0 || z.To <= z.From || strings.Contains(z.Does, "\x1b") {
					t.Fatalf("bad zone %+v at %dx%d", z, w, h)
				}
			}
			s.input(fmt.Sprintf("\x1b[<%d;%d;%d%s", []int{0, 0, 0, 32, 64, 65}[rnd.Intn(6)], 1+rnd.Intn(w), 1+rnd.Intn(h), []string{"M", "M", "m"}[rnd.Intn(3)]))
		}
	}

}

func TestHoverShowsWhatAClickWouldHit(t *testing.T) {
	p := tabPane(t)
	tinted := func(text string) string { // what is tinted once the mouse is over text
		x, y := p.at(t, p.draw(tabbed, 60, 30, 0), text)
		p.input(fmt.Sprintf("\x1b[<35;%d;%dM", x, y))
		lines := p.draw(tabbed, 60, 30, 0)
		plain := stripAll(lines)
		p.zones = findZones(lines)
		before := strings.Join(lines, "\n")
		p.hover(lines)
		equal(t, strip(strings.ReplaceAll(stripAll(lines), zoneMark, "")), strip(plain))
		if strings.Join(lines, "\n") == before {
			return ""
		}
		var out strings.Builder
		on := false
		for _, l := range lines {
			for _, part := range parts.FindAllString(l, -1) {
				switch {
				case part == "\033["+inkOf["hover"]+"m":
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
	p.near = true
	equal(t, strings.TrimSpace(tinted("Waiting on")), "Waiting on")
	equal(t, p.view.Tab, "All") // hovering does nothing else
	equal(t, tinted("n note"), "n note")
	equal(t, strings.TrimSpace(tinted("say yes")), "● you: say yes (you)")
	tinted("n note")
	p.input("\x1b[O") // focus left
	equal(t, p.pointer.X, 0)
	p.input("n")
	equal(t, tinted("Waiting on"), "") // tabs do nothing while a note is written
	equal(t, tinted("esc cancel"), "esc cancel")
}

func TestTintKeepsTheStyleAround(t *testing.T) {
	swap(t, &inkOf, map[string]string{"hover": "44"})
	equal(t, tint("a\033[1mbcd\033[0me", 2, 3), "a\033[1mb\033[44mc\033[0m\033[1md\033[0me")
	equal(t, tint("\033[1mb\033[0mc", 0, 2), "\033[1m\033[44mb\033[0m\033[44mc\033[0m")
}
