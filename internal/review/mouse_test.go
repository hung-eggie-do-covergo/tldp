package review

import (
	"fmt"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestReviewingWithTheMouse(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	draw := func() []string { return r.Lines(100, 40, 0) }
	screentest.Click(t, &r.Screen, draw(), "+c")
	test.Equal(t, []string{r.mode, r.line(r.row()).Text}, []string{"", "+c"})
	screentest.Click(t, &r.Screen, draw(), "+c") // again: comment on it
	test.Equal(t, []string{r.mode, r.editing.Place}, []string{"write", "f.py:2"})
	r.Input("why?")
	screentest.Click(t, &r.Screen, draw(), "enter save")
	test.Has(t, r.see(t, 100, 40), "▎why?")

	x, y := screentest.Locate(t, &r.Screen, draw(), "-b") // drag over two lines
	_, to := screentest.Locate(t, &r.Screen, draw(), "+c")
	r.Input(fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<32;%d;%dM\x1b[<0;%d;%dm", x, y, x, to, x, to))
	screentest.Click(t, &r.Screen, draw(), "c comment on the selection")
	test.Equal(t, r.editing.Place, "f.py:2")
	r.Input("both\r")

	screentest.Click(t, &r.Screen, draw(), "g.py  +2")
	test.HasNot(t, r.see(t, 100, 40), "+two")
	screentest.Click(t, &r.Screen, draw(), "g.py  +2")
	test.Has(t, r.see(t, 100, 40), "+two")

	screentest.Click(t, &r.Screen, draw(), "t side by side")
	test.Equal(t, r.split, true)
	screentest.Click(t, &r.Screen, draw(), "-b")
	test.Equal(t, r.onLeft, true)
	screentest.Click(t, &r.Screen, draw(), "+c")
	test.Equal(t, r.onLeft, false)
	screentest.Click(t, &r.Screen, draw(), "? keys")
	test.Equal(t, r.mode, "help")
	screentest.Click(t, &r.Screen, draw(), "half a page")
	test.Equal(t, r.mode, "")
	was := r.at
	r.Input("\x1b[<65;1;1M")
	test.Equal(t, r.at, was+3)
	screentest.Click(t, &r.Screen, draw(), "s send 2")
	test.Equal(t, r.sent, []git.Said{{"f.py:2", "why?"}, {"f.py:2", "both"}})
}

func TestChoosingAWorktreeWithTheMouse(t *testing.T) {
	p := newPicker(t.TempDir(), []*git.Tree{{Path: "/a", Name: "a", Branch: "x"}, {Path: "/b", Name: "b", Branch: "y"}})
	screentest.Click(t, &p.Screen, p.Lines(60, 20, 0), "/b")
	test.Equal(t, p.picked.Path, "/b")
}

func TestNoClickAnywhereBreaksTheReview(t *testing.T) {
	diff := one + two
	_, open := testReview(t, &diff)
	test.Swap(t, &mux.Show, func(*mux.Place, []string, string, bool, int, bool) (*mux.Place, error) { return nil, nil })
	screentest.ClickAround(t, 100, func() (*screen.Screen, func(w, h int) []string) {
		r := open()
		return &r.Screen, func(w, h int) []string { return r.Lines(w, h, 0) }
	})
}
