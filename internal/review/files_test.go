package review

import (
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func filesReview(t *testing.T, names ...string) (*Reviewer, func() *Reviewer) {
	diff := ""
	for _, n := range names {
		diff += strings.ReplaceAll(two, "g.py", n)
	}
	return testReview(t, &diff)
}

// column gives the tree as text, without its empty lines.
func (r *Reviewer) column(t *testing.T, w int) (out []string) {
	for _, l := range strings.Split(r.see(t, w, 30), "\n")[3:28] {
		if left, _, ok := strings.Cut(l, "│"); ok && strings.TrimSpace(left) != "" {
			out = append(out, strings.TrimRight(left, " "))
		}
	}
	return
}

func TestTheFileTree(t *testing.T) {
	r, open := filesReview(t, "web/src/app/main.ts", "web/src/app/page.ts", "web/readme.md", "api.go", "api-v2/x.go")
	draw := func() []string { return r.Lines(110, 30, 0) }
	r.see(t, 110, 30)
	r.Input("b")
	all := []string{" ▾ api-v2", "▌    x.go", "   api.go", " ▾ web", "     readme.md", "   ▾ src/app", "       main.ts", "       page.ts"}
	test.Equal(t, r.column(t, 110), all)

	screentest.Click(t, &r.Screen, draw(), "page.ts")
	test.Equal(t, r.file(), "web/src/app/page.ts")
	screentest.Click(t, &r.Screen, draw(), "▾ src/app") // closed: its line stands for the file in it
	test.Equal(t, r.column(t, 110)[5:], []string{"▌  ▸ src/app"})
	r.Input("\x1b[Z") // going to a file opens its folder
	test.Equal(t, r.column(t, 110)[5:], []string{"   ▾ src/app", "▌      main.ts", "       page.ts"})

	r = open() // another session
	test.Equal(t, len(r.column(t, 110)), 8)
	test.Has(t, r.see(t, 60, 30), "▌x.go  api.go") // too narrow: the bar
	r.Input("b")
	r = open()
	test.Equal(t, len(r.column(t, 110)), 0)
}

func TestTheTreeNextToSideBySide(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.see(t, 140, 30)
	r.Input("bt")
	screentest.Click(t, &r.Screen, r.Lines(140, 30, 0), "-b")
	test.Equal(t, []any{r.split, r.onLeft}, []any{true, true})
	screentest.Click(t, &r.Screen, r.Lines(140, 30, 0), "+c")
	test.Equal(t, r.onLeft, false)
	test.Has(t, r.see(t, 90, 30), "press b, then t")
}

func TestALongTreeScrolls(t *testing.T) {
	names := []string{}
	for _, a := range strings.Split("abcdefghijklmnopqrstuvwxyz", "") {
		names = append(names, "dir/"+a+"/one.go", "dir/"+a+"/two.go")
	}
	r, _ := filesReview(t, names...)
	r.see(t, 110, 30)
	r.Input("b\x1b[Z")
	r.see(t, 110, 30)
	test.Equal(t, r.file(), "dir/z/two.go")
	test.Has(t, strings.Join(r.column(t, 110), "\n"), "▌")
	was := r.at
	r.Input("\x1b[<64;3;9M") // the wheel over the tree leaves the diff alone
	test.Equal(t, r.at, was)
	test.HasNot(t, strings.Join(r.column(t, 110), "\n"), "▌")
}

func TestFindingAFile(t *testing.T) {
	r, _ := filesReview(t, "internal/review/keys.go", "internal/ui/keys.go", "internal/ui/theme.go", "review/notes.md", "docs/PolicyCreate.md")
	find := func(text string) (out []string) {
		r.see(t, 100, 40)
		r.Input("f")
		r.Input(text)
		for _, h := range r.hits() {
			out = append(out, r.names[h.file])
		}
		return
	}
	test.Equal(t, find("keys"), []string{"internal/review/keys.go", "internal/ui/keys.go"})
	r.Input("\x1b")
	test.Equal(t, find("ui key"), []string{"internal/ui/keys.go"})
	test.Has(t, r.see(t, 100, 40), "go to file", "▌  internal/ui/keys.go  +2 -0", "enter open")
	r.Input("\r")
	test.Equal(t, []string{r.mode, r.file()}, []string{"", "internal/ui/keys.go"})
	test.Equal(t, find("plcr"), []string{"docs/PolicyCreate.md"})
	r.Input("\r")
	test.Equal(t, find("")[0], "internal/ui/keys.go") // where it was before
	r.Input("\r")
	test.Equal(t, r.file(), "internal/ui/keys.go")
	test.Equal(t, find("review")[0], "internal/review/keys.go")
	r.Input("\x1b[B")
	r.Input("\r")
	test.Equal(t, r.file(), "review/notes.md")
	test.Equal(t, len(find("zzz")), 0)
	test.Has(t, r.see(t, 100, 40), "No changed file matches.")
	r.Input("\r\x15the")
	screentest.Click(t, &r.Screen, r.Lines(100, 40, 0), "internal/ui/theme.go")
	test.Equal(t, []string{r.mode, r.file()}, []string{"", "internal/ui/theme.go"})
	find("q") // q is typed, not close
	test.Equal(t, r.Over, false)
}

func TestTheWheelStopsAtTheFirstFileFound(t *testing.T) {
	r, _ := filesReview(t, "a.go", "b.go")
	r.see(t, 90, 30)
	r.Input("f")
	r.Pointed(ui.Mouse{Kind: "wheel", By: -3})
	r.Input("\r") // before the next drawing
	test.Equal(t, r.mode, "")
}
