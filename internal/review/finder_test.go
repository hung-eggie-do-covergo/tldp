package review

import (
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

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
