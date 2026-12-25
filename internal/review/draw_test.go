package review

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestReviewDrawing(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	page := r.see(t, 70, 30)
	test.HasNot(t, page, "\x1b")
	test.Has(t, page, "Review of repo", "0/2 files reviewed · 0 comments", "f.py  +3 -2", "    2 -b", "    3 +    if x:", "g.py  +2 -0", "c comment")
	r.on("+c")
	r.Input("cwhy?\r")
	test.Has(t, r.see(t, 70, 30), "▎why?")
	r.Lines(12, 5, 0)
	r.Lines(30, 9, 0)
	r.see(t, 200, 60)
	r.Input("?")
	test.Has(t, r.see(t, 100, 30), "mark the file reviewed")
	r.see(t, 40, 30)
}

func TestSideBySide(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.on("+c")
	r.Input("t")
	page := r.see(t, 90, 30)
	test.Matches(t, page, `(?m)^▌    2 -b +│    2 \+c +$`)
	test.Matches(t, page, `    3  d +│    4  d `) // each side has its own number
	test.Matches(t, page, `\n +│    3 \+    if x:`)
	r.Input("cnew\r")
	r.Input("hcold\r")
	for _, l := range strings.Split(r.see(t, 90, 30), "\n") {
		if at := strings.Index(l, "▎"); at >= 0 {
			test.Equal(t, str.Size(l[:at]) > 45, strings.Contains(l, "new"))
		}
	}
	r.Input("lvjjcrange\r")
	r.Input("t")
	test.HasNot(t, r.see(t, 90, 30), "│")
	r.Input("s")
	test.Equal(t, r.sent, []git.Said{{"f.py:2 (deleted line)", "old"}, {"f.py:2", "new"}, {"f.py:2", "range"}})
}

func TestSideBySideEdges(t *testing.T) {
	diff := one + two
	r, open := testReview(t, &diff)
	r.Input("t")
	for _, keys := range []string{"G", "/two\r", "g", "}]", "r", " ", "vjjj", "\x1b", "x"} {
		r.Input(keys)
		r.see(t, 80, 12)
	}
	test.Has(t, r.see(t, 60, 12), "Too narrow")
	test.Equal(t, r.split, false)
	diff = "diff --git a/w b/w\n--- a/w\n+++ b/w\n@@ -1,2 +1,1 @@\n-" + strings.Repeat("漢字", 160) + "\n-gone\n+" + strings.Repeat("y", 900) + "\n"
	r = open()
	r.Input("tjj")
	for _, w := range []int{80, 81, 133} {
		cut := 0
		for _, l := range r.Lines(w, 30, 0) {
			if l = test.Strip(l); strings.Contains(l, "│") {
				wide := 0
				for _, ch := range l {
					wide += str.Columns(ch)
				}
				test.Equal(t, wide == w || wide == w-1, true)
				cut += strings.Count(l, "…")
			}
		}
		test.Equal(t, cut, 2) // both sides say that they were cut
	}
}

func TestALineThatJustFitsIsNotMarkedAsCut(t *testing.T) {
	diff := "diff --git a/w b/w\n--- a/w\n+++ b/w\n@@ -0,0 +1 @@\n+" + strings.Repeat("y", 6*31) + "\n"
	r, _ := testReview(t, &diff)
	test.HasNot(t, r.see(t, 40, 30), "…")
}

func TestLongDiffKeepsTheCursorInView(t *testing.T) {
	diff := "diff --git a/l b/l\n--- a/l\n+++ b/l\n@@ -0,0 +1,400 @@\n"
	for i := 0; i < 400; i++ {
		diff += fmt.Sprintf("+line %d %s\n", i, strings.Repeat("x", i%150))
	}
	r, _ := testReview(t, &diff)
	for _, keys := range []string{"G", "\x15", "g", "\x04\x04", strings.Repeat("k", 9), strings.Repeat("j", 30), "/line 333\r", "N"} {
		r.Input(keys)
		test.Has(t, r.see(t, 60, 20), "▌")
	}
	test.Has(t, r.see(t, 60, 20), "line 333 ")
}

func TestANarrowReviewStillSaysHowToCommentAndSend(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.many = true
	test.Has(t, r.see(t, 48, 20), "c comment")
	test.Has(t, r.see(t, 48, 20), "z zoom")
	r.on("+c")
	r.Input("c")
	r.Input("why\r")
	r.Input("jj")
	for _, key := range []string{"c comment", "s send 1", "q close"} {
		test.Has(t, r.see(t, 48, 20), key)
	}
	test.Has(t, r.see(t, 130, 20), "w worktrees")
}
