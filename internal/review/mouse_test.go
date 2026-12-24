package review

import (
	"fmt"
	"strings"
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

func TestTheFileBar(t *testing.T) {
	file := func(name string) string { return strings.ReplaceAll(two, "g.py", name) }
	diff := one + file("a/x.go") + file("b/x.go") + file("go.sum")
	r, _ := testReview(t, &diff)
	draw := func() []string { return r.Lines(100, 40, 0) }
	bar := func() string { return strings.TrimRight(strings.Split(r.see(t, 100, 40), "\n")[1], " ") }
	test.Equal(t, bar(), "▌f.py  a/x.go  b/x.go  go.sum")
	r.on("+c")
	r.Input("cwhy?\r")
	r.Input("r")
	test.Equal(t, bar(), " ✓ f.py (1) ▌a/x.go  b/x.go  go.sum")
	screentest.Click(t, &r.Screen, draw(), "✓ f.py")
	test.Equal(t, bar(), "▌✓ f.py (1)  a/x.go  b/x.go  go.sum")
	test.Has(t, r.see(t, 100, 40), "+c", "▎why?") // a reviewed file opens to look at
	r.Input("\x1b[Z")
	test.Equal(t, []any{r.file(), r.folded["go.sum"], r.folded["f.py"]}, []any{"go.sum", false, true}) // and folds when left
	r.Input("\t")
	test.Equal(t, []any{r.file(), r.folded["go.sum"], r.done("f.py")}, []any{"f.py", true, true})
	test.HasNot(t, r.see(t, 100, 12), "b/x.go") // no room for it
}

func TestTheFileBarWithManyFiles(t *testing.T) {
	diff := ""
	for i := range 40 {
		diff += strings.ReplaceAll(two, "g.py", fmt.Sprintf("dir/file%02d.go", i))
	}
	r, _ := testReview(t, &diff)
	for i := range 40 {
		page := strings.Split(r.see(t, 70, 30), "\n")
		test.Has(t, page[1], fmt.Sprintf("▌file%02d.go", i))
		test.Has(t, page[4]+page[5], fmt.Sprintf("dir/file%02d.go", i)) // its top is the top of the page
		r.Input("\t")
	}
	test.Equal(t, r.file(), "dir/file00.go")
	test.Has(t, r.see(t, 70, 30), "▌file00.go  file01.go", " ›")
	r.Input("\x1b[Z")
	screentest.Click(t, &r.Screen, r.Lines(70, 30, 0), "‹ ")
	test.Has(t, r.see(t, 70, 30), " ›\n", "‹ ")
}
