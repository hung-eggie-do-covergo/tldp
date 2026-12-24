package status

import (
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestClearingFinishedSteps(t *testing.T) {
	for _, c := range []struct {
		doc, want string
		n         int
	}{
		{"# T\n- [x] a\n  - [x] b\n  more\n- [ ] c\n  - [x] d\n", "# T\n- [ ] c\n", 3},
		{"- [x] a\n  - [ ] open\n  - [x] b\n", "- [x] a\n  - [ ] open\n", 1},
		{"- [x] a\n  - still yours (you)\n", "- [x] a\n  - still yours (you)\n", 0},
		{"# T\n\n## Old\n- [x] a\n\n## New\n- [~] b\n\n## Notes\n", "# T\n\n## New\n- [~] b\n\n## Notes\n", 1}, // Notes was empty before
		{"## Old\nabout it\n- [x] a\n", "## Old\nabout it\n", 1},
	} {
		got, n := withoutDone(c.doc)
		test.Equal(t, got, c.want)
		test.Equal(t, n, c.n)
	}
}
