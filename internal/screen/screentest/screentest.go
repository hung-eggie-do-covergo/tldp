// Package screentest clicks and types in a screen for tests.
package screentest

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// Locate finds text in a frame and prepares the screen for a click there, as the drawing loop does.
func Locate(t *testing.T, s *screen.Screen, lines []string, text string) (x, y int) {
	t.Helper()
	s.Zones = ui.FindZones(lines)
	for row, l := range lines {
		if strings.Contains(l, ui.ZoneMark) {
			t.Fatalf("a mark reached the terminal: %q", l)
		}
		if at := strings.Index(test.Strip(l), text); at >= 0 {
			for _, ch := range test.Strip(l)[:at] {
				x += str.Columns(ch)
			}
			return x + 1, row + 1
		}
	}
	t.Fatalf("no %q in:\n%s", text, test.StripAll(lines))
	return
}

func Click(t *testing.T, s *screen.Screen, lines []string, text string) {
	t.Helper()
	x, y := Locate(t, s, lines, text)
	s.Input(fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x, y, x, y))
}

// ClickAround clicks, drags and scrolls at random places in screens of random sizes.
func ClickAround(t *testing.T, rounds int, open func() (*screen.Screen, func(w, h int) []string)) {
	rnd := rand.New(rand.NewSource(2))
	for range rounds {
		s, lines := open()
		for i := 0; i < 60 && !s.Over; i++ {
			w, h := 20+rnd.Intn(130), 1+rnd.Intn(50)
			s.Zones = ui.FindZones(lines(w, h))
			for _, z := range s.Zones {
				if z.Row >= h || z.From < 0 || z.To <= z.From || strings.Contains(z.Does, "\x1b") {
					t.Fatalf("bad zone %+v at %dx%d", z, w, h)
				}
			}
			s.Input(fmt.Sprintf("\x1b[<%d;%d;%d%s", []int{0, 0, 0, 32, 64, 65}[rnd.Intn(6)], 1+rnd.Intn(w), 1+rnd.Intn(h), []string{"M", "M", "m"}[rnd.Intn(3)]))
		}
	}
}

// TypeAround presses random keys in screens of random sizes.
func TypeAround(t *testing.T, rounds int, open func() (*screen.Screen, func(w, h int) []string)) {
	keys := append(strings.Split("zjkhlgGnNcvxartRsqwfb/?{}[] :pdmy12", ""), "\r", "\x1b", "\x7f", "\x15", "\x17", "\x04", "\x10", "\t", "\x1b[A", "\x1b[C", "\x1b[Z", "\x1b[6~", "\x1b[I", "漢", "word", "\x1b]")
	rnd := rand.New(rand.NewSource(1))
	for range rounds {
		s, lines := open()
		typed := ""
		func() {
			defer func() {
				if x := recover(); x != nil {
					t.Fatalf("after %s: %v", typed, x)
				}
			}()
			for i := 0; i < 40 && !s.Over; i++ {
				key, w, h := keys[rnd.Intn(len(keys))], 20+rnd.Intn(130), 1+rnd.Intn(50)
				typed += fmt.Sprintf(" %q", key)
				s.Input(key)
				if !s.Over && len(lines(w, h)) > h {
					t.Fatalf("too tall for %dx%d after %s", w, h, typed)
				}
			}
		}()
	}
}
