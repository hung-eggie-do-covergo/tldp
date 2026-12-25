package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestPlaces(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	for _, line := range []string{"-b", "+c", " d"} {
		r.on(line)
		r.Input("cabout " + line + "\r")
	}
	r.on(" a")
	r.Input("vjjjcthese\r")
	r.on("-b")
	r.Input("k")
	r.Input("ghello\x15")
	r.Input("acall\x7f\x7f\x7f\x7fwhole\r")
	r.on("diff --git a/g.py b/g.py")
	r.Input("cfile\r")
	r.Input("s")
	test.Equal(t, r.Over, true)
	test.Equal(t, r.sent, []git.Said{{"", "whole"}, {"f.py:2 (deleted line)", "about -b"}, {"f.py:2", "about +c"}, {"f.py:1-2", "these"}, {"f.py:4", "about  d"}, {"g.py", "file"}})
}

func TestDraftSurvivesAndReviewedComesBack(t *testing.T) {
	diff := one + two
	r, open := testReview(t, &diff)
	r.on("+c")
	r.Input("cwhy?\r")
	r.Input("q")
	test.Has(t, r.see(t, 70, 30), "Send 1 comment to the agent?")
	r.Input("n")
	test.Equal(t, r.Over && len(r.sent) == 0, true)
	r = open()
	test.Has(t, r.see(t, 70, 30), "▎why?")
	r.on("+c")
	r.Input("r")
	test.Has(t, r.see(t, 70, 30), "1/2 files")
	test.HasNot(t, r.see(t, 70, 30), "+c")
	test.Equal(t, r.file(), "g.py")
	diff = strings.Replace(one, "+c", "+changed", 1) + two
	r = open()
	test.Has(t, r.see(t, 70, 30), "0/2 files", "f.py:2, changed since: why?")
	r.Input("s")
	test.Equal(t, r.sent, []git.Said{{"f.py:2 (it was: c)", "why?"}})
}

func TestCommentsInAFoldedFileAreSent(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.on("+c")
	r.Input("cwhy?\r")
	r.Input("r")
	test.Has(t, r.see(t, 70, 30), "✓ f.py  +3 -2  1 comment")
	r.Input("s")
	test.Equal(t, r.sent, []git.Said{{"f.py:2", "why?"}})
}

func TestEditDeleteAndNothingToSend(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.on("+one")
	r.Input("cfirst\r")
	r.Input("jc second\r")
	test.Has(t, r.see(t, 70, 30), "▎first second")
	r.Input("x")
	r.Input("s")
	test.Equal(t, r.Over || len(r.comments) > 0, false)
	test.Has(t, r.see(t, 70, 30), "No comments yet")
	r.Input("q")
	test.Equal(t, r.Over, true)
}

func TestEmptyAndVanished(t *testing.T) {
	diff := one + two
	r, open := testReview(t, &diff)
	r.on("+one")
	r.Input("ckeep me\r")
	diff = ""
	r = open()
	test.Has(t, r.see(t, 70, 30), "keep me")
	r.Input("gGjk[]{}vcxrn")
	os.Remove(filepath.Join(r.d, ".review.json"))
	r = open()
	r.Input("gGjk[]{}vcxr n")
	test.Has(t, r.see(t, 70, 30), "Nothing to review")
}

func TestPasteDoesNotSaveEarly(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.on("+c")
	r.Input("c")
	r.Input("two\rlines")
	test.Equal(t, []string{r.mode, r.text}, []string{"write", "two lines"})
}

func TestNoKeyAtAnySizeBreaksTheReview(t *testing.T) {
	diff := one + two
	_, open := testReview(t, &diff)
	test.Swap(t, &mux.Show, func(*mux.Place, []string, string, bool, int, bool) (*mux.Place, error) { return nil, nil })
	screentest.TypeAround(t, 200, func() (*screen.Screen, func(w, h int) []string) {
		r := open()
		return &r.Screen, func(w, h int) []string { return r.Lines(w, h, 0) }
	})
}
