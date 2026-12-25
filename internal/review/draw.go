package review

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

var shownInfo = []string{"new file", "deleted file", "rename ", "old mode", "new mode", "Binary files"}

// page puts the body between head and foot, as exactly height lines.
func page(head, body, foot []string, height int) []string {
	room := max(1, height-len(head)-len(foot))
	lines := append(head, body[:min(len(body), room)]...)
	for len(lines) < len(head)+room {
		lines = append(lines, "")
	}
	lines = append(lines, foot...)
	return lines[max(0, len(lines)-height):]
}

// draw gives one row as screen lines.
func (r *Reviewer) draw(x Line, n int, here, picked bool) (lines []string) {
	edge := " "
	if here {
		edge = ui.Paint("▌", "accent")
	} else if picked {
		edge = ui.Paint("▌", "warn")
	}
	if c := x.Comment; c != nil {
		head, pad := "", 0
		if c.Lost {
			head = c.Place + ", changed since: "
		} else if c.File == "" {
			head = "On the whole change: "
		}
		if r.split && !c.Lost && c.Code != "" && c.Code[0] != '-' {
			pad = (n-2)/2 + 1 // under its own side
		}
		for _, l := range str.Fold(head+c.Text, max(10, n-10-pad)) {
			lines = append(lines, edge+str.Spaces(pad+7)+ui.Paint("▎", "warn")+ui.Paint(l, "warn"))
		}
		return
	}
	if p := x.Pair; p != nil {
		half := (n - 2) / 2
		var left, right []string
		if p.Left != nil {
			num := p.Left.Old
			if num == 0 {
				num = p.Left.Num
			}
			left = r.cell(p.Left, half, here && p.Left == r.line(x), num)
		}
		if p.Right != nil {
			right = r.cell(p.Right, half, here && p.Right == r.line(x), p.Right.Num)
		}
		at := func(side []string, i int) string {
			if i < len(side) {
				return side[i]
			}
			return str.Spaces(half)
		}
		for i := 0; i < max(len(left), len(right)); i++ {
			lines = append(lines, edge+at(left, i)+ui.Paint("│", "dim")+at(right, i))
		}
		return
	}
	c := x.Change
	switch c.Kind {
	case "file":
		mark, tone, inside, room := ui.Paint("▾", "dim"), "title", "", n-20
		if r.folded[c.File] {
			mark = ui.Paint("▸", "dim")
			if held := r.about(c.File); held > 0 {
				inside, room = ui.Paint("  "+str.Plural(held, "comment"), "warn"), room-14
			}
		}
		if r.done(c.File) {
			mark, tone = ui.Paint(ui.Icons["good"], "good"), "dim"
		}
		sum := r.count[c.File]
		return []string{"", edge + mark + " " + ui.Paint(str.Last(str.Clean(c.File), max(1, room)), tone) + "  " + ui.Paint(fmt.Sprintf("+%d", sum[0]), "good") + " " + ui.Paint(fmt.Sprintf("-%d", sum[1]), "bad") + inside}
	case "hunk":
		return []string{edge + "      " + ui.Paint(str.First(str.Clean(c.Text), max(1, n-8)), "accent")}
	case "info":
		return []string{edge + "      " + ui.Paint(str.First(str.Clean(c.Text), max(1, n-8)), "dim")}
	}
	for _, l := range r.cell(c, n-1, here, c.Num) {
		lines = append(lines, edge+l)
	}
	return
}

// piece is text, and how many columns it takes.
type piece struct {
	text string
	wide int
}

func expandTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var out strings.Builder
	at := 0
	for _, ch := range s {
		if ch == '\t' {
			out.WriteString(str.Spaces(4 - at%4))
			at += 4 - at%4
			continue
		}
		out.WriteRune(ch)
		at++
	}
	return out.String()
}

// cell draws a code line, numbered and wrapped to exactly n columns.
func (r *Reviewer) cell(c *git.Change, n int, here bool, num int) (lines []string) {
	room, sign, code := max(4, n-8), " ", ""
	if c.Text != "" {
		sign, code = c.Text[:1], c.Text[1:]
	}
	parts := wrapCells(str.First(str.Clean(expandTabs(str.First(code, room*8))), room*7), room) // a minified line can be a megabyte
	if len(parts) > 6 {
		parts = append(parts[:5:5], wrapCells(parts[5].text, room-1)[0])
		parts[5].text, parts[5].wide = parts[5].text+"…", parts[5].wide+1
	}
	style, tone := "text", "dim"
	if c.Kind == "add" {
		style = "good"
	} else if c.Kind == "del" {
		style = "bad"
	}
	if here {
		tone = "accent"
	}
	label := fmt.Sprintf("%5d", num)
	for _, p := range parts {
		lines = append(lines, ui.Paint(label, tone)+" "+ui.Paint(sign+p.text, style)+str.Spaces(n-7-p.wide))
		label, sign = "     ", " "
	}
	return
}

func (r *Reviewer) footer(n int) []string {
	if r.mode == "write" || r.mode == "find" {
		title, does := "search", "find"
		if r.mode == "write" {
			title, does = "comment on "+str.Or(r.editing.Place, "the whole change"), "save"
		}
		return append(ui.InputBox(title, r.text, n, 5), ui.Bar([]ui.Hint{{"enter", does}, {"esc", "cancel"}}, nil, n))
	}
	count := len(r.comments)
	switch r.mode {
	case "leave":
		return []string{ui.Rule(n), ui.Paint("Send "+str.Plural(count, "comment")+" to the agent?", "title"), ui.Bar([]ui.Hint{{"y", "send"}, {"n", "close, keep them for later"}, {"esc", "back"}}, nil, n)}
	case "go":
		return []string{ui.Rule(n), ui.Bar([]ui.Hint{{"enter", "open"}, {"↑↓", "choose"}, {"esc", "cancel"}}, nil, n)}
	case "help":
		return []string{ui.Rule(n), ui.Bar([]ui.Hint{{"any key", "back"}}, nil, n)}
	}
	var keys []ui.Hint
	switch {
	case r.mark >= 0:
		keys = []ui.Hint{{"c", "comment on the selection"}, {"esc", "drop it"}}
	case r.row().Comment != nil:
		keys = []ui.Hint{{"c", "edit"}, {"x", "delete"}, {"s", "send"}}
	default:
		view, files := "side by side", "tree"
		if r.look.Tree {
			files = "bar"
		}
		if r.split {
			view = "one column"
		}
		keys = []ui.Hint{{"c", "comment"}}
		if count > 0 { // before the rest: a narrow pane drops the last ones
			keys = append(keys, ui.Hint{"s", fmt.Sprintf("send %d", count)})
		}
		keys = append(keys, ui.Hint{"z", "zoom"}, ui.Hint{"f", "find"}, ui.Hint{"b", files}, ui.Hint{"t", view})
		if r.many {
			keys = append(keys, ui.Hint{"w", "worktrees"})
		}
		keys = append(keys, ui.Hint{"r", "reviewed"}, ui.Hint{"v", "select"}, ui.Hint{"tab", "next file"})
	}
	foot := []string{ui.Rule(n), ui.Bar(keys, []ui.Hint{{"?", "keys"}, {"q", "close"}}, n)}
	if r.said != "" {
		foot = append([]string{ui.Paint(r.said, "warn")}, foot...)
	}
	return foot
}

func (r *Reviewer) Lines(n, height, tick int) []string {
	side, wide := r.treeWidth(n), n
	if side > 0 {
		wide = n - side - 1
	}
	r.width, r.shift = wide, n-wide
	if r.split && wide < 80 {
		r.layOut(false)
		r.said = "Too narrow for side by side: press z, then t."
		if n >= 80 {
			r.said = "Too narrow for side by side next to the files: press b, then t."
		}
	}
	r.visit(r.file())
	seen := 0
	for _, f := range r.names {
		if r.done(f) {
			seen++
		}
	}
	facts := fmt.Sprintf("%d/%d files reviewed · %s", seen, len(r.names), str.Plural(len(r.comments), "comment"))
	title := str.First("Review of "+str.Clean(r.title), max(1, n-str.Size(facts)-2))
	head := []string{ui.Paint(title, "title") + str.Spaces(max(1, n-str.Size(title)-str.Size(facts))) + ui.Paint(facts, "dim"), ui.Paint(str.Last(str.Clean(r.file()), n), "accent"), ui.Rule(n)}
	if side == 0 && len(r.names) > 1 && height > 12 {
		head = slices.Insert(head, 1, r.fileBar(n))
	}
	if !ui.Plain() {
		for i := range head[:len(head)-1] {
			head[i] = ui.On(head[i], n, ui.Raised)
		}
		head[len(head)-1] = ui.Edge("▀", n, ui.Raised)
	}
	foot := r.footer(n)
	room := max(1, height-len(head)-len(foot))
	r.page = max(1, room-2)
	body := []string{}
	switch {
	case r.mode == "help":
		wide := 0
		for _, h := range reviewKeys {
			wide = max(wide, str.Size(h.Key))
		}
		for _, h := range reviewKeys {
			body = append(body, "  "+ui.Paint(str.Padded(h.Key, wide), "title")+"  "+str.Short(h.Does, n-wide-4))
		}
	case len(r.rows) == 0:
		body = []string{"", fmt.Sprintf("  Nothing to review: no changes in %s.", r.cwd)}
	default:
		a, b := r.span()
		show := func(i int) []string { return r.draw(r.rows[i], wide, i == r.at, r.mark >= 0 && a <= i && i <= b) }
		r.top = min(r.top, r.at)
		from, used := r.at, len(show(r.at))
		for ; from > r.top; from-- { // walk back from the cursor, so it is always in view
			more := len(show(from - 1))
			if used+more > room {
				break
			}
			used += more
		}
		r.top = from
		for i := from; i < len(r.rows) && len(body) < room; i++ {
			for _, l := range show(i) {
				if l != "" {
					l = ui.Clickable(fmt.Sprint("row:", i), l)
				}
				body = append(body, l)
			}
		}
	}
	if side > 0 {
		for len(body) < room {
			body = append(body, "")
		}
		for i, l := range r.drawTree(side, room) {
			body[i] = l + ui.Paint("│", "dim") + body[i]
		}
	}
	if r.mode == "go" {
		box := r.finder(n, room)
		body = append(box, body[min(len(box), len(body)):]...)
	}
	return page(head, body, foot, height)
}
