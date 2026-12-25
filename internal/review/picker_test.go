package review

import (
	"regexp"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/git/gittest"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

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
