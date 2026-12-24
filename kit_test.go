package main

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testFolder makes a throwaway root with one pane's folder in it, and gives that folder.
func testFolder(t *testing.T) string {
	swap(t, &root, t.TempDir())
	d := filepath.Join(root, "p")
	os.Mkdir(d, 0o755)
	write(filepath.Join(d, "STATUS.md"), "# T\n")
	return d
}

// locate finds text in a frame and prepares the screen for a click there, as the drawing loop does.
func locate(t *testing.T, s *Screen, lines []string, text string) (x, y int) {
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

func click(t *testing.T, s *Screen, lines []string, text string) {
	t.Helper()
	x, y := locate(t, s, lines, text)
	s.input(fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x, y, x, y))
}

// clickAround clicks, drags and scrolls at random places in screens of random sizes.
func clickAround(t *testing.T, rounds int, open func() (*Screen, func(w, h int) []string)) {
	rnd := rand.New(rand.NewSource(2))
	for range rounds {
		s, lines := open()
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

// typeAround presses random keys in screens of random sizes.
func typeAround(t *testing.T, rounds int, open func() (*Screen, func(w, h int) []string)) {
	keys := append(strings.Split("zjkhlgGnNcvxartRsqw/?{}[] :pdmy12", ""), "\r", "\x1b", "\x7f", "\x15", "\x17", "\x04", "\t", "\x1b[A", "\x1b[C", "\x1b[Z", "\x1b[6~", "\x1b[I", "漢", "word", "\x1b]")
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
			for i := 0; i < 40 && !s.over; i++ {
				key, w, h := keys[rnd.Intn(len(keys))], 20+rnd.Intn(130), 1+rnd.Intn(50)
				typed += fmt.Sprintf(" %q", key)
				s.input(key)
				if !s.over && len(lines(w, h)) > h {
					t.Fatalf("too tall for %dx%d after %s", w, h, typed)
				}
			}
		}()
	}
}
