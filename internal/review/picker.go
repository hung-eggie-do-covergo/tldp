package review

import (
	"fmt"

	"github.com/hung-eggie-do-covergo/tldp/internal/config"
	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func (p *Picker) Clickable(string) bool { return true }

func (p *Picker) Pointed(e ui.Mouse) {
	if e.Kind == "wheel" {
		p.at = max(0, min(p.at+e.By/3, len(p.trees)-1))
	} else if row := e.Number("row"); e.Kind == "click" && row >= 0 && row < len(p.trees) {
		p.Over, p.picked = true, p.trees[row]
	}
}

// Picker asks which worktree to review, when the agent has changed several.
type Picker struct {
	screen.Screen
	d      string
	trees  []*git.Tree
	at     int
	picked *git.Tree
}

func newPicker(d string, trees []*git.Tree) *Picker {
	p := &Picker{d: d, trees: trees}
	p.Page = p
	p.SetUp(config.New(""))
	return p
}

func (p *Picker) Typed(keys []ui.Key) {
	for _, k := range keys {
		number := 0
		if len(k.Name) == 1 && k.Name[0] >= '0' && k.Name[0] <= '9' {
			number = int(k.Name[0] - '0')
		}
		switch {
		case p.Over:
			return
		case k.Name == "j" || k.Name == "down":
			p.at = min(p.at+1, len(p.trees)-1)
		case k.Name == "k" || k.Name == "up":
			p.at = max(p.at-1, 0)
		case k.Name == "q" || k.Name == "esc":
			p.Over = true
		case number > 0 && number <= len(p.trees):
			p.Over, p.picked = true, p.trees[number-1]
		case k.Name == "enter" || k.Name == "space":
			p.Over, p.picked = true, p.trees[p.at]
		}
	}
}

func (p *Picker) Lines(n, height, tick int) []string {
	kept, body := Drafts(p.d), []string{}
	for i, t := range p.trees {
		unsent, facts, style := len(kept[t.Path].Comments), str.Plural(t.Files, "file")+" changed", "dim"
		if t.Used > 0 {
			facts += str.Sep + "last used " + str.Ago(proc.Now()-t.Used) + " ago"
		}
		if unsent > 0 {
			facts, style = facts+str.Sep+str.Plural(unsent, "unsent comment"), "warn"
		}
		edge := " "
		if i == p.at {
			edge = ui.Paint("▌", "accent")
		}
		row := []string{edge + ui.Paint(str.First(fmt.Sprintf("%d  %s · %s", i+1, t.Name, t.Branch), max(1, n-2)), "title"),
			edge + "   " + ui.Paint(str.First(facts, max(1, n-5)), style), "    " + ui.Paint(str.Last(store.ShortHome(t.Path), max(1, n-5)), "dim")}
		for _, l := range row {
			body = append(body, ui.Clickable(fmt.Sprint("row:", i), l))
		}
		body = append(body, "")
	}
	head := []string{ui.Paint(str.First("Which changes do you want to review?", n), "title"), ui.Rule(n), ""}
	foot := []string{ui.Rule(n), ui.Bar([]ui.Hint{{"↑↓", "choose"}, {"enter", "review"}}, []ui.Hint{{"q", "close"}}, n)}
	room := max(1, height-len(head)-len(foot))
	from := min(4*p.at, max(0, 4*(p.at+1)-room))
	return page(head, body[from:], foot, height)
}
