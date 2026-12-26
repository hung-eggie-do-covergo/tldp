package checks

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func entry(label, cmd, val string) *Entry { return &Entry{Label: label, Cmd: cmd, Val: &val} }

func result(val string, code int) Result { return Result{Check{"l", "x"}, val, "", code} }

// --- checks

func TestOneFailureKeepsTheLastValue(t *testing.T) {
	e := Settle(entry("l", "x", "OPEN"), result("could not resolve host", 1))
	test.Equal(t, []any{e.Value(), e.Fails}, []any{"OPEN", 1})
	e = Settle(e, result("OPEN", 0))
	test.Equal(t, []any{e.Value(), e.Fails}, []any{"OPEN", 0})
}

func TestALastingFailureIsNews(t *testing.T) {
	e := entry("l", "x", "OPEN")
	for i := 0; i < tries; i++ {
		e = Settle(e, result("no such repo", 1))
	}
	test.Equal(t, []any{e.Value(), e.Code}, []any{"no such repo", 1})
}

func TestEmptyOutputIsAFailureOnlyAfterAValue(t *testing.T) {
	test.Equal(t, Settle(entry("l", "x", "5"), result("", 0)).Value(), "5")
	test.Equal(t, Settle(nil, result("", 0)).Val != nil, true)
}

func partsOf(t *testing.T, reply string) []string {
	var pr PR
	if err := json.Unmarshal([]byte(reply), &pr); err != nil {
		t.Fatal(err)
	}
	return pr.parts()
}

func TestAPRInPlainWords(t *testing.T) {
	test.Equal(t, partsOf(t, test.Pull(`,"state":"MERGED"`)), []string{"merged"})
	test.Equal(t, partsOf(t, test.Pull(`,"isDraft":true,"reviewDecision":"","mergeable":"CONFLICTING","reviewThreads":{"nodes":[{"isResolved":false},{"isResolved":true}]}`)),
		[]string{"draft", "no review required", "merge conflicts", "checks passed", "1 open thread"})
	test.Has(t, strings.Join(partsOf(t, test.Pull(`,"commits":{"nodes":[{"commit":{"statusCheckRollup":null}}]}`)), str.Sep), "no checks")
}

func TestARerunReplacesTheFailedCheck(t *testing.T) {
	test.Has(t, strings.Join(partsOf(t, test.Pull("", [4]string{"unit", "SUCCESS", "2", "COMPLETED"}, [4]string{"unit", "FAILURE", "1", "COMPLETED"})), str.Sep), "checks passed")
	test.Has(t, strings.Join(partsOf(t, test.Pull("", [4]string{"unit", "FAILURE", "1", "COMPLETED"}, [4]string{"lint", "TIMED_OUT", "1", "COMPLETED"}, [4]string{"e2e", "", "1", "QUEUED"})), str.Sep), "2 checks failed")
}

func TestWhatReachesTheHuman(t *testing.T) {
	const pr, base = "tldp pr-state a/b#1", "needs review · checks running · no open threads"
	news := func(cmd, a, b string, code int) string {
		e := entry("l", cmd, b)
		e.Code = code
		return AlertNews(entry("l", cmd, a), e)
	}
	test.Equal(t, news(pr, base, strings.Replace(base, "running", "passed", 1), 0), "")
	test.Equal(t, news(pr, base, "changes requested · 2 checks failed · 1 open thread", 0), "changes requested, 2 checks failed, new review comments")
	test.Equal(t, news(pr, base, "merged", 0), "merged")
	test.Equal(t, news(pr, base, "gh: no network", 1), "")
	test.Equal(t, news("x", "running", "failed: x", 1), "failed: x")
	test.Equal(t, news("x", "running", "0 errors", 0), "") // its exit code says it is fine
	test.Equal(t, news("x", "running", "success", 0), "")
	test.Equal(t, AlertNews(nil, entry("l", pr, "merged")), "")
}

func TestOnlyNewsWakesTheAgent(t *testing.T) {
	const pr = "tldp pr-state acme/api#7"
	for _, x := range []struct {
		cmd, old, new string
		news          bool
	}{
		{pr, "needs review · checks passed · 2 open threads", "needs review · checks running · no open threads", false},
		{pr, "needs review · behind base · checks passed · no open threads", "needs review · checks passed · no open threads", false},
		{pr, "no review required · checks passed · no open threads", "needs review · checks passed · no open threads", false},
		{pr, "needs review · checks passed · 2 open threads", "needs review · checks passed · 1 open thread", false},
		{pr, "needs review · checks passed · 1 open thread", "needs review · checks passed · no open threads", true},
		{pr, "needs review · checks passed · 1 open thread", "needs review · checks running · 2 open threads", true},
		{pr, "needs review · checks running · no open threads", "needs review · checks passed · no open threads", true},
		{pr, "approved · checks passed · no open threads", "needs review · checks running · no open threads", true},
		{pr, "draft · needs review · checks passed · no open threads", "needs review · checks passed · no open threads", true},
		{pr, "approved · checks passed · no open threads", "merged", true},
		{"x", "queued", "in_progress", false},
		{"x", "#303 pending", "#304 pending", true},
		{"x", "running", "completed success", true},
		{"x", "2.1", "2.2", true},
	} {
		if IsNews(entry("l", x.cmd, x.old), entry("l", x.cmd, x.new)) != x.news {
			t.Errorf("%s -> %s: want %v", x.old, x.new, x.news)
		}
	}
}

func TestMergedIsNotAskedAgain(t *testing.T) {
	d := t.TempDir()
	store.Write(d+"/checks.tsv", "z#1\ttldp pr-state acme/z#1\n")
	merged.Store("acme/z#1", "A title")
	got := Results(d, false)[0]
	test.Equal(t, []string{got.Val, got.Extra}, []string{"merged", "A title"})
}
