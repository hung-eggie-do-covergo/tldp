package main

import "fmt"

// Picker asks which worktree to review, when the agent has changed several.
type Picker struct {
	Screen
	d      string
	trees  []*Tree
	at     int
	picked *Tree
}

func newPicker(d string, trees []*Tree) *Picker {
	p := &Picker{d: d, trees: trees}
	p.page = p
	p.setUp(newConfig(""))
	return p
}

func (p *Picker) typed(keys []Key) {
	for _, k := range keys {
		number := 0
		if len(k.Name) == 1 && k.Name[0] >= '0' && k.Name[0] <= '9' {
			number = int(k.Name[0] - '0')
		}
		switch {
		case p.over:
			return
		case k.Name == "j" || k.Name == "down":
			p.at = min(p.at+1, len(p.trees)-1)
		case k.Name == "k" || k.Name == "up":
			p.at = max(p.at-1, 0)
		case k.Name == "q" || k.Name == "esc":
			p.over = true
		case number > 0 && number <= len(p.trees):
			p.over, p.picked = true, p.trees[number-1]
		case k.Name == "enter" || k.Name == "space":
			p.over, p.picked = true, p.trees[p.at]
		}
	}
}

func (p *Picker) lines(n, height, tick int) []string {
	kept, body := drafts(p.d), []string{}
	for i, t := range p.trees {
		unsent, facts, style := len(kept[t.Path].Comments), plural(t.Files, "file")+" changed", "dim"
		if t.Used > 0 {
			facts += sep + "last used " + ago(now()-t.Used) + " ago"
		}
		if unsent > 0 {
			facts, style = facts+sep+plural(unsent, "unsent comment"), "warn"
		}
		edge := " "
		if i == p.at {
			edge = paint("▌", "accent")
		}
		row := []string{edge + paint(first(fmt.Sprintf("%d  %s · %s", i+1, t.Name, t.Branch), max(1, n-2)), "title"),
			edge + "   " + paint(first(facts, max(1, n-5)), style), "    " + paint(last(shortHome(t.Path), max(1, n-5)), "dim")}
		for _, l := range row {
			body = append(body, zone(fmt.Sprint("row:", i), l))
		}
		body = append(body, "")
	}
	head := []string{paint(first("Which changes do you want to review?", n), "title"), rule(n), ""}
	foot := []string{rule(n), bar([]Hint{{"↑↓", "choose"}, {"enter", "review"}}, []Hint{{"q", "close"}}, n)}
	room := max(1, height-len(head)-len(foot))
	from := min(4*p.at, max(0, 4*(p.at+1)-room))
	return page(head, body[from:], foot, height)
}
