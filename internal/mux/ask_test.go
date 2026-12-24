package mux

import (
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestReadingAPrompt(t *testing.T) {
	a := ParseAsk(test.Permission)
	test.Equal(t, a.Text, "Do you want to proceed?")
	test.Equal(t, a.Options, []string{"Yes", "Yes, and don't ask again", "No"})
	test.Equal(t, strings.TrimSpace(strings.Join(a.About, "|")), "Bash command|Remove the old build||make clean|  && make||⚠ This will be blocked in 1:48")
	test.Equal(t, []any{a.On, a.Multi}, []any{0, false})
	later := ParseAsk(strings.Replace(strings.Replace(test.Permission, "1:48", "0:03", 1), "❯ 1. Yes\n   2.", "  1. Yes\n ❯ 2.", 1))
	test.Equal(t, []any{later.On, a.same(later)}, []any{1, true})
	test.Equal(t, a.same(ParseAsk(strings.Replace(test.Permission, "make clean", "make wipe", 1))), false)
	test.Equal(t, ParseAsk(strings.Replace(test.Permission, "❯ 1. Yes", "❯ 1. [ ] Yes", 1)).Multi, true)
	for _, no := range []string{"", "just text", "a list\n1. one\n2. two\n", "❯ 1. only one\n", test.Permission + strings.Repeat("later talk\n", 9)} {
		if ParseAsk(no) != nil {
			t.Fatalf("a question in %q", no)
		}
	}
}

func TestTheWarningAndHintsOfARealPermissionPrompt(t *testing.T) {
	a := ParseAsk(strings.Repeat("─", 90) + "\n  Bash command\n  Switch the licence\n\n" + strings.Repeat("─", 90) + "\n   cp a LICENSE\n   make dist\n" + strings.Repeat("─", 90) +
		"\n\n   Dangerous rm operation not ruled out\n ⚠ Claude Code will automatically block this request in 1:48\n\n\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n\n tab to amend · ctrl+x r to report unwanted prompt · esc to cancel\n")
	about := strings.Join(a.About, "\n")
	test.Has(t, about, "Bash command", "make dist", "Dangerous rm") // whatever kind of line is between them
	test.Equal(t, a.Options, []string{"Yes", "No"})
}
