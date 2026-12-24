// Package test has the checks and samples the tests share.
package test

import (
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const Permission = `
 some earlier talk
 1. not this
 2. nor this

────────────────────────────────────────────
 Bash command
 Remove the old build

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 │ make clean
 │   && make
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 ⚠ This will be blocked in 1:48

 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and don't ask again
      for make commands
   3. No

 tab to amend · esc to cancel
`

var codesRe = regexp.MustCompile(`\x1b\]8;;.*?\x1b\\|\x1b\[[0-9;]*m`)

func Strip(s string) string { return codesRe.ReplaceAllString(s, "") }

func StripAll(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = Strip(l)
	}
	return strings.Join(out, "\n")
}

func Equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %#v\nwant %#v", got, want)
	}
}

func Has(t *testing.T, text string, wanted ...string) {
	t.Helper()
	for _, w := range wanted {
		if !strings.Contains(text, w) {
			t.Fatalf("no %q in:\n%s", w, text)
		}
	}
}

func HasNot(t *testing.T, text, unwanted string) {
	t.Helper()
	if strings.Contains(text, unwanted) {
		t.Fatalf("%q is in:\n%s", unwanted, text)
	}
}

func Matches(t *testing.T, text, pattern string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(text) {
		t.Fatalf("no match for %q in:\n%s", pattern, text)
	}
}

func Swap[T any](t *testing.T, at *T, with T) {
	old := *at
	*at = with
	t.Cleanup(func() { *at = old })
}

// Pull is GitHub's answer about a PR. runs: name, conclusion, started, status.
func Pull(fields string, runs ...[4]string) string {
	nodes := []string{}
	if runs == nil {
		runs = [][4]string{{"unit", "SUCCESS", "1", "COMPLETED"}}
	}
	for _, r := range runs {
		nodes = append(nodes, fmt.Sprintf(`{"__typename":"CheckRun","name":%q,"conclusion":%q,"startedAt":%q,"status":%q,"checkSuite":null}`, r[0], r[1], r[2], r[3]))
	}
	base := fmt.Sprintf(`{"title":"Add export","state":"OPEN","isDraft":false,"reviewDecision":"REVIEW_REQUIRED","mergeable":"MERGEABLE","mergeStateStatus":"BLOCKED","reviewThreads":{"nodes":[]},
"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"SUCCESS","contexts":{"totalCount":%d,"nodes":[%s]}}}}]}%s}`, len(nodes), strings.Join(nodes, ","), fields)
	return strings.ReplaceAll(base, "\n", "")
}

// CleanEnv keeps the terminal and agent that run the tests out of them.
func CleanEnv() {
	for _, k := range []string{"REX_BLOCK", "TMUX", "TMUX_PANE", "HERDR_ENV", "HERDR_PANE_ID", "CLAUDE_CODE_SESSION_ID", "CLAUDE_PID", "TLDP_FROM", "COLORFGBG"} {
		os.Unsetenv(k)
	}
	os.Setenv("TLDP_CONFIG", "/none")
}
