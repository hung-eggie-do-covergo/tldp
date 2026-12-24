package review

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/git/gittest"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/store/storetest"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// --- review

const (
	one = "diff --git a/f.py b/f.py\n--- a/f.py\n+++ b/f.py\n@@ -1,4 +1,5 @@\n a\n-b\n+c\n+\tif x:\x1b[31m\n d\n-e\n+f\n"
	two = "diff --git a/g.py b/g.py\nnew file mode 100644\n--- /dev/null\n+++ b/g.py\n@@ -0,0 +1,2 @@\n+one\n+two\n"
)

func testReview(t *testing.T, diff *string) (*Reviewer, func() *Reviewer) {
	d := storetest.Folder(t)
	test.Swap(t, &git.AgentDiff, func(string, []string) string { return *diff })
	open := func() *Reviewer { return newReviewer(d, "/x/repo", nil, false) }
	return open(), open
}

func (r *Reviewer) see(t *testing.T, w, h int) string {
	t.Helper()
	lines := r.Lines(w, h, 0)
	test.Equal(t, len(lines), h)
	for _, l := range lines {
		if str.Size(test.Strip(l)) > w {
			t.Fatalf("wider than %d: %q", w, test.Strip(l))
		}
	}
	return test.StripAll(lines)
}

func (r *Reviewer) on(text string) {
	for i, x := range r.rows {
		if x.Change != nil && x.Change.Text == text {
			r.at = i
			return
		}
	}
	panic("no line " + text)
}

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

func TestPickerAndDraftsPerWorktree(t *testing.T) {
	x := gittest.New(t)
	x.Change(x.Wt, 0)
	x.Change(x.Repo, 0)
	x.Did(x.Tmp, gittest.Bash("cd "+x.Repo), gittest.Bash("cd "+x.Wt))
	for _, top := range []string{x.Repo, x.Wt} {
		r := newReviewer(x.D, top, nil, true)
		test.Has(t, test.StripAll(r.Lines(80, 20, 0)), "Review of shop · ")
		r.Input("ca note\r")
		r.Input("w")
		test.Equal(t, r.leave, true)
	}
	kept := Drafts(x.D)
	test.Equal(t, []int{len(kept), len(kept[x.Wt].Comments), len(kept[x.Repo].Comments)}, []int{2, 1, 1})
	p := newPicker(x.D, git.AgentTrees(x.D))
	for _, s := range [][2]int{{70, 20}, {40, 8}} {
		page := p.Lines(s[0], s[1], 0)
		test.Equal(t, len(page), s[1])
		test.Has(t, test.StripAll(page), "1  shop · export")
	}
	test.Matches(t, test.StripAll(p.Lines(70, 20, 0)), regexp.QuoteMeta("1 file changed · last used 8m ago · 1 unsent comment"))
	p.Input("jj\r")
	test.Equal(t, p.picked.Path, x.Repo)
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
