package pane

import (
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestMergedPRsStepAside(t *testing.T) {
	p := testPane(t)
	done, open := entry("api#7", "tldp pr-state acme/api#7", "merged"), entry("web#8", "tldp pr-state acme/web#8", "approved · checks passed")
	done.Extra, done.Since, open.Extra = "Add export", proc.Now()-7200, "Show it"
	p.live = []*checks.Entry{done, open}
	test.Matches(t, test.StripAll(p.draw([]string{"# T"}, 60, 30, 0)), `web#8 Show it\n +approved · checks passed\n✓ api#7 merged · 2h ago  Add export\n`)
	p.see(t, 24, 12)
	done.Since, done.Moved = proc.Now(), map[string]bool{"merged": true} // stands out at first
	test.Matches(t, test.StripAll(p.draw([]string{"# T"}, 60, 30, 0)), `api#7 Add export\n +merged`)
}
