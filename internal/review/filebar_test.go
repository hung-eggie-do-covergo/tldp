package review

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestTheFileBar(t *testing.T) {
	file := func(name string) string { return strings.ReplaceAll(two, "g.py", name) }
	diff := one + file("a/x.go") + file("b/x.go") + file("go.sum")
	r, _ := testReview(t, &diff)
	draw := func() []string { return r.Lines(100, 40, 0) }
	bar := func() string { return strings.TrimRight(strings.Split(r.see(t, 100, 40), "\n")[1], " ") }
	test.Equal(t, bar(), "▌a/x.go  b/x.go  f.py  go.sum")
	r.on("+c")
	r.Input("cwhy?\r")
	r.Input("r")
	test.Equal(t, bar(), " a/x.go  b/x.go  ✓ f.py (1) ▌go.sum")
	screentest.Click(t, &r.Screen, draw(), "✓ f.py")
	test.Equal(t, bar(), " a/x.go  b/x.go ▌✓ f.py (1)  go.sum")
	test.Has(t, r.see(t, 100, 40), "+c", "▎why?") // a reviewed file opens to look at
	r.Input("\t")
	test.Equal(t, []any{r.file(), r.folded["go.sum"], r.folded["f.py"]}, []any{"go.sum", false, true}) // and folds when left
	r.Input("\t")
	test.Equal(t, []any{r.file(), r.folded["go.sum"], r.done("f.py")}, []any{"a/x.go", true, true})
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
