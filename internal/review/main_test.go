package review

import (
	"os"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/store/storetest"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestMain(m *testing.M) {
	test.CleanEnv()
	mux.Zoom = func(*mux.Place) bool { return true } // never the real terminal
	os.Exit(m.Run())
}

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
