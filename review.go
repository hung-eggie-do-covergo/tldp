package main

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Comment is about a line, a file (Code is "") or the whole change (File is ""). Lost: its line has changed since.
type Comment struct {
	File  string `json:"file"`
	Place string `json:"place"` // what to tell the agent
	At    string `json:"at"`    // the line it hangs under
	Code  string `json:"code"`
	Text  string `json:"text"`
	Lost  bool   `json:"lost"`
}

// Draft is what is kept of a review until it is sent. Seen: file -> hash of the diff that was reviewed.
type Draft struct {
	Comments []*Comment        `json:"comments"`
	Seen     map[string]string `json:"seen"`
}

func drafts(d string) map[string]Draft {
	at, kept := filepath.Join(d, ".review.json"), map[string]Draft{}
	if !load(at, &kept) {
		kept = map[string]Draft{}
	}
	return kept
}

func saveDraft(d, tree string, draft Draft) error {
	kept := drafts(d)
	if draft.Comments == nil {
		draft.Comments = []*Comment{}
	}
	kept[tree] = draft
	return save(filepath.Join(d, ".review.json"), kept)
}

var (
	generated  = regexp.MustCompile(`(^|/)(package-lock\.json|[\w.-]+\.lock|pnpm-lock\.yaml|go\.sum)$|\.min\.(js|css)$|\.(map|snap)$`)
	shownInfo  = []string{"new file", "deleted file", "rename ", "old mode", "new mode", "Binary files"}
	lastWord   = regexp.MustCompile(`\S*\s*$`)
	reviewKeys = []Hint{{"j k ↑ ↓", "move"}, {"ctrl+d ctrl+u", "half a page"}, {"g G", "top, bottom"}, {"[ ]", "previous, next change"}, {"{ }", "previous, next file"},
		{"c", "comment on the line, file or selection; on a comment, edit it"}, {"v", "select lines, then c"}, {"a", "comment on the whole change"}, {"x", "delete the comment"},
		{"r", "mark the file reviewed; it comes back if the agent changes it"}, {"space", "fold or unfold the file"}, {"/ n N", "search, next, previous"},
		{"t", "side by side, or one column"}, {"← →", "side by side: which side c comments on"}, {"z", "use the whole window, or go back to the pane"}, {"w", "choose another worktree"}, {"R", "read the changes again"}, {"s", "send the comments and close"}, {"q", "close; asks what to do with unsent comments"}}
)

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

// Reviewer shows the agent's diff as one page to comment on. Everything is kept in .review.json until it is sent.
type Reviewer struct {
	Screen
	title, d, cwd string
	args          []string
	sent          []Said
	leave, many   bool // leave: back to the list of worktrees
	comments      []*Comment
	seen          map[string]string

	names  []string // the files, in the diff's order
	files  map[string][]*Change
	hash   map[string]string
	count  map[string][2]int
	folded map[string]bool
	rows   []Line

	mode, text, find string // mode: "", write, find, help or leave
	editing          *Comment
	at, top, mark    int // mark: where the selection began, or -1
	page, width      int
	from             int // where the mouse button went down, or -1
	split, onLeft    bool
	zoomed           bool
	said             string
}

func newReviewer(d, cwd string, args []string, many bool) *Reviewer {
	repo, branch := treeName(cwd)
	kept := drafts(d)[cwd]
	r := &Reviewer{title: repo + sep + branch, d: d, cwd: cwd, args: args, many: many, comments: kept.Comments, seen: kept.Seen, mark: -1, from: -1, page: 10}
	if r.seen == nil {
		r.seen = map[string]string{}
	}
	r.Screen.page = r
	r.setUp(newConfig(""))
	r.split = r.config.Set.SideBySide
	r.read()
	return r
}

func (r *Reviewer) read() {
	r.names, r.files, r.hash, r.count, r.folded = nil, map[string][]*Change{}, map[string]string{}, map[string][2]int{}, map[string]bool{}
	for _, c := range readDiff(agentDiff(r.cwd, r.args)) {
		shown := c.Kind != "info"
		for _, start := range shownInfo {
			shown = shown || strings.HasPrefix(c.Text, start)
		}
		if c.File == "" || c.Kind == "said" || !shown {
			continue
		}
		if r.files[c.File] == nil {
			r.names = append(r.names, c.File)
		}
		r.files[c.File] = append(r.files[c.File], c)
	}
	for f, changes := range r.files {
		sum, n := sha1.New(), [2]int{}
		for i, c := range changes {
			if i > 0 {
				sum.Write([]byte("\n"))
			}
			sum.Write([]byte(c.Text))
			if c.Kind == "add" {
				n[0]++
			} else if c.Kind == "del" {
				n[1]++
			}
		}
		r.hash[f], r.count[f] = fmt.Sprintf("%x", sum.Sum(nil)), n
		r.folded[f] = r.done(f) || generated.MatchString(f) || len(changes) > 1000
	}
	r.build()
}

func (r *Reviewer) done(f string) bool { return r.seen[f] == r.hash[f] }

// build lays out the page: the diff, with comments under the line they are about.
func (r *Reviewer) build() {
	type spot struct{ at, code string }
	spots, lines := map[spot][]*Comment{}, map[spot]bool{}
	for _, c := range r.comments {
		if c.Code != "" {
			lines[spot{c.At, c.Code}] = false
		}
	}
	if len(lines) > 0 {
		for _, changes := range r.files {
			for _, x := range changes {
				if _, wanted := lines[spot{x.Place, x.Text}]; wanted && x.Kind != "hunk" {
					lines[spot{x.Place, x.Text}] = true
				}
			}
		}
	}
	r.rows = nil
	for _, c := range r.comments {
		_, there := r.files[c.File]
		c.Lost = c.Code != "" && !lines[spot{c.At, c.Code}] || c.File != "" && !there
		key := spot{c.At, c.Code}
		if c.Lost || c.Code == "" {
			key = spot{c.File, ""}
		}
		spots[key] = append(spots[key], c)
		if !there { // on the whole change, or on a file that is no longer in it
			r.rows = append(r.rows, Line{Comment: c})
		}
	}
	under := func(key spot) {
		for _, c := range spots[key] {
			r.rows = append(r.rows, Line{Comment: c})
		}
	}
	for _, f := range r.names {
		layout := single
		if r.split {
			layout = paired
		}
		if r.folded[f] {
			for _, c := range r.files[f] {
				if c.Kind == "file" {
					r.rows = append(r.rows, Line{Change: c})
					under(spot{f, ""})
				}
			}
			continue
		}
		for _, x := range layout(r.files[f]) {
			r.rows = append(r.rows, x)
			switch {
			case x.Pair != nil:
				if x.Pair.Left != nil {
					under(spot{x.Pair.Left.Place, x.Pair.Left.Text})
				}
				if x.Pair.Right != nil && x.Pair.Right != x.Pair.Left {
					under(spot{x.Pair.Right.Place, x.Pair.Right.Text})
				}
			case x.Change.Kind == "file":
				under(spot{f, ""})
			case x.Change.Kind != "hunk":
				under(spot{x.Change.Place, x.Change.Text})
			}
		}
	}
	r.at = max(0, min(r.at, len(r.rows)-1))
}

func (r *Reviewer) keep() {
	if err := saveDraft(r.d, r.cwd, Draft{Comments: r.comments, Seen: r.seen}); err != nil {
		r.said = "Not saved: " + err.Error()
	}
	r.build()
}

// row is what the cursor is on; empty when there is nothing.
func (r *Reviewer) row() Line {
	if r.at < len(r.rows) && r.at >= 0 {
		return r.rows[r.at]
	}
	return Line{}
}

// side gives the pair's line on the cursor's side, which can be missing.
func (r *Reviewer) side(p *Pair) *Change {
	if r.onLeft {
		return p.Left
	}
	return p.Right
}

// line gives the diff line a row stands for: in a pair, the one on the cursor's side if there is one.
func (r *Reviewer) line(x Line) *Change {
	if x.Pair == nil {
		return x.Change
	}
	for _, c := range []*Change{r.side(x.Pair), x.Pair.Left, x.Pair.Right} {
		if c != nil {
			return c
		}
	}
	return nil
}

func (r *Reviewer) file() string {
	x := r.row()
	if x.Comment != nil {
		return x.Comment.File
	}
	if c := r.line(x); c != nil {
		return c.File
	}
	return ""
}

// layOut switches between one column and side by side, keeping the cursor on its line.
func (r *Reviewer) layOut(split bool) {
	x := r.row()
	c := r.line(x)
	r.split, r.mark = split, -1
	r.build()
	for i, y := range r.rows {
		if x.Comment != nil && y.Comment == x.Comment || c != nil && (y.Change == c || y.Pair != nil && (y.Pair.Left == c || y.Pair.Right == c)) {
			r.at = i
			return
		}
	}
}

func (r *Reviewer) span() (int, int) {
	if r.mark < 0 {
		return r.at, r.at
	}
	return min(r.mark, r.at), max(r.mark, r.at)
}

// selected gives the code lines between the mark and the cursor, in the cursor's file.
func (r *Reviewer) selected() (picked []*Change) {
	a, b := r.span()
	one, any := []*Change{}, []*Change{}
	for i := a; i <= b && i < len(r.rows); i++ {
		x := r.rows[i]
		if x.Comment != nil {
			continue
		}
		c := x.Change
		if x.Pair != nil {
			c = r.side(x.Pair)
		}
		if c != nil && c.Num > 0 {
			one = append(one, c)
		}
		any = append(any, r.line(x))
	}
	if len(one) == 0 {
		one = any
	}
	for _, c := range one {
		if c.Num > 0 && c.File == r.file() {
			picked = append(picked, c)
		}
	}
	return
}

// target is what a new comment is about, or nil.
func (r *Reviewer) target() *Comment {
	c, picked := r.line(r.row()), r.selected()
	if len(picked) == 0 {
		if c == nil || c.Kind != "file" && c.Kind != "info" && c.Kind != "hunk" {
			return nil
		}
		return &Comment{File: c.File, Place: c.File, At: c.File}
	}
	end := picked[len(picked)-1]
	place := end.Place
	if len(picked) > 1 {
		nums, note := []int{}, ""
		for _, x := range picked {
			if x.Kind != "del" {
				nums = append(nums, x.Num)
			}
		}
		if len(nums) == 0 {
			note = " (deleted lines)"
			for _, x := range picked {
				nums = append(nums, x.Num)
			}
		}
		place = fmt.Sprintf("%s:%d", end.File, nums[0])
		if to := nums[len(nums)-1]; to != nums[0] {
			place += fmt.Sprintf("-%d", to)
		}
		place += note
	}
	return &Comment{File: end.File, Place: place, At: end.Place, Code: end.Text}
}

// jump moves to the next row (or previous, step -1) that wanted accepts.
func (r *Reviewer) jump(step int, wanted func(Line) bool) bool {
	for i := r.at + step; i >= 0 && i < len(r.rows); i += step {
		if wanted(r.rows[i]) {
			r.at = i
			return true
		}
	}
	return false
}

func (r *Reviewer) search(step int) {
	if r.find == "" {
		return
	}
	find := strings.ToLower(r.find)
	has := func(x Line) bool {
		texts := []string{}
		switch {
		case x.Comment != nil:
			texts = append(texts, x.Comment.Text)
		case x.Change != nil:
			texts = append(texts, x.Change.Text)
		default:
			for _, c := range []*Change{x.Pair.Left, x.Pair.Right} {
				if c != nil {
					texts = append(texts, c.Text)
				}
			}
		}
		for _, t := range texts {
			if strings.Contains(strings.ToLower(t), find) {
				return true
			}
		}
		return false
	}
	if r.jump(step, has) {
		return
	}
	start := r.at
	r.at = -1 // round to the other end
	if step < 0 {
		r.at = len(r.rows)
	}
	if !r.jump(step, has) {
		r.at, r.said = start, fmt.Sprintf("No '%s' in what is unfolded.", r.find)
	}
}

func (r *Reviewer) typed(keys []Key) {
	for i, k := range keys {
		r.said = ""
		switch r.mode {
		case "write", "find":
			r.write(k, i < len(keys)-1)
		case "help":
			r.mode = ""
		case "leave":
			r.mode = ""
			if k.Name == "y" {
				r.send()
			} else if k.Name == "n" {
				r.over = true
			}
		default:
			r.press(k.Name)
		}
	}
}

func (r *Reviewer) write(k Key, pasted bool) {
	switch {
	case k.Name == "esc":
		r.mode = ""
	case k.Name == "backspace":
		r.text = first(r.text, size(r.text)-1)
	case k.Name == "ctrl+u":
		r.text = ""
	case k.Name == "ctrl+w":
		r.text = r.text[:lastWord.FindStringIndex(r.text)[0]]
	case k.Name == "enter" && pasted:
		r.text += " " // a line break inside a paste must not save
	case k.Name == "enter":
		mode, text := r.mode, strings.TrimSpace(r.text)
		r.mode = ""
		if mode == "find" {
			r.find = text
			r.search(1)
		} else if text != "" {
			known := false
			for _, c := range r.comments {
				known = known || c == r.editing
			}
			r.editing.Text = text
			if !known {
				r.comments = append(r.comments, r.editing)
			}
			r.mark = -1
			r.keep()
		}
	case k.Char != "":
		r.text += k.Char
	}
}

func (r *Reviewer) ask(about *Comment) { r.mode, r.editing, r.text = "write", about, about.Text }

func isFile(x Line) bool { return x.Change != nil && x.Change.Kind == "file" }

func (r *Reviewer) press(key string) {
	x, f, end := r.row(), r.file(), len(r.rows)-1
	empty := x == Line{}
	step := func(back string) int {
		if key == back {
			return -1
		}
		return 1
	}
	moves := map[string]int{"j": 1, "down": 1, "k": -1, "up": -1, "ctrl+d": r.page / 2, "ctrl+u": -(r.page / 2), "pagedown": r.page, "pageup": -r.page,
		"g": -end, "home": -end, "shift+g": end, "end": end}
	if by, ok := moves[key]; ok {
		r.at = max(0, min(end, r.at+by))
		return
	}
	switch key {
	case "[", "]":
		r.jump(step("["), func(x Line) bool { return x.Change != nil && x.Change.Kind == "hunk" })
	case "{", "}":
		r.jump(step("{"), isFile)
	case "a":
		r.ask(&Comment{})
	case "?":
		r.mode = "help"
	case "/":
		r.mode, r.text = "find", ""
	case "n", "shift+n":
		r.search(step("shift+n"))
	case "shift+r":
		r.read()
	case "s":
		r.send()
	case "q":
		if len(r.comments) > 0 {
			r.mode = "leave"
		} else {
			r.over = true
		}
	case "esc":
		r.mark = -1
	case "t":
		r.layOut(!r.split)
	case "h", "left", "l", "right":
		if r.split {
			r.onLeft = key == "h" || key == "left"
		}
	case "z":
		if r.zoomed = !r.zoomed; !zoom(here()) {
			r.zoomed, r.said = false, "This terminal can't zoom."
		}
	case "w":
		if r.many {
			r.over, r.leave = true, true
		}
	case "v":
		if r.mark >= 0 {
			r.mark = -1
		} else if !empty {
			r.mark = r.at
		}
	case "x":
		if x.Comment != nil {
			for i, c := range r.comments {
				if c == x.Comment {
					r.comments = append(r.comments[:i:i], r.comments[i+1:]...)
					break
				}
			}
			r.keep()
		}
	case "c":
		if empty {
			return
		}
		if x.Comment != nil && r.mark < 0 {
			r.ask(x.Comment)
		} else if about := r.target(); about != nil {
			r.ask(about)
		}
	case "r", "space":
		if r.files[f] == nil {
			return
		}
		r.mark = -1
		fold := !r.folded[f]
		if key == "r" {
			if fold = !r.done(f); fold {
				r.seen[f] = r.hash[f]
			} else {
				delete(r.seen, f)
			}
		}
		r.folded[f] = fold
		r.keep()
		for i, x := range r.rows {
			if isFile(x) && x.Change.File == f {
				r.at = i
				break
			}
		}
		if key == "r" && fold {
			r.jump(1, func(x Line) bool { return isFile(x) && !r.done(x.Change.File) })
		}
	}
}

func (r *Reviewer) send() {
	if len(r.comments) == 0 {
		r.said = "No comments yet: press c on a line."
		return
	}
	r.sent = nil
	shown := map[*Comment]bool{}
	for _, x := range r.rows {
		if c := x.Comment; c != nil {
			shown[c] = true
			place := c.Place
			if c.Lost && c.Code != "" { // quoted, because its number may be wrong by now
				place += fmt.Sprintf(" (it was: %s)", strings.TrimSpace(clean(c.Code[1:])))
			}
			r.sent = append(r.sent, Said{place, c.Text})
		}
	}
	for _, c := range r.comments { // those inside folded files have no row
		if !shown[c] {
			r.sent = append(r.sent, Said{c.Place, c.Text})
		}
	}
	r.over = true
}

// draw gives one row as screen lines.
func (r *Reviewer) draw(x Line, n int, here, picked bool) (lines []string) {
	edge := " "
	if here {
		edge = paint("▌", "accent")
	} else if picked {
		edge = paint("▌", "warn")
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
		for _, l := range fold(head+c.Text, max(10, n-10-pad)) {
			lines = append(lines, edge+spaces(pad+7)+paint("▎", "warn")+paint(l, "warn"))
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
			return spaces(half)
		}
		for i := 0; i < max(len(left), len(right)); i++ {
			lines = append(lines, edge+at(left, i)+paint("│", "dim")+at(right, i))
		}
		return
	}
	c := x.Change
	switch c.Kind {
	case "file":
		mark, tone, inside, room := paint("▾", "dim"), "title", "", n-20
		if r.folded[c.File] {
			mark = paint("▸", "dim")
			held := 0
			for _, x := range r.comments {
				if x.File == c.File {
					held++
				}
			}
			if held > 0 {
				inside, room = paint("  "+plural(held, "comment"), "warn"), room-14
			}
		}
		if r.done(c.File) {
			mark, tone = paint(icons["good"], "good"), "dim"
		}
		sum := r.count[c.File]
		return []string{"", edge + mark + " " + paint(last(clean(c.File), max(1, room)), tone) + "  " + paint(fmt.Sprintf("+%d", sum[0]), "good") + " " + paint(fmt.Sprintf("-%d", sum[1]), "bad") + inside}
	case "hunk":
		return []string{edge + "      " + paint(first(clean(c.Text), max(1, n-8)), "accent")}
	case "info":
		return []string{edge + "      " + paint(first(clean(c.Text), max(1, n-8)), "dim")}
	}
	for _, l := range r.cell(c, n-1, here, c.Num) {
		lines = append(lines, edge+l)
	}
	return
}

type piece struct {
	text string
	wide int
}

// wrapCells splits text into pieces that fit the room on screen.
func wrapCells(text string, room int) (out []piece) {
	from, used := 0, 0
	for i, ch := range text {
		w := columns(ch)
		if used+w > room {
			out, from, used = append(out, piece{text[from:i], used}), i, 0
		}
		used += w
	}
	return append(out, piece{text[from:], used})
}

func expandTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var out strings.Builder
	at := 0
	for _, ch := range s {
		if ch == '\t' {
			out.WriteString(spaces(4 - at%4))
			at += 4 - at%4
			continue
		}
		out.WriteRune(ch)
		at++
	}
	return out.String()
}

// cell draws a code line, numbered and wrapped to exactly n columns.
func (r *Reviewer) cell(c *Change, n int, here bool, num int) (lines []string) {
	room, sign, code := max(4, n-8), " ", ""
	if c.Text != "" {
		sign, code = c.Text[:1], c.Text[1:]
	}
	parts := wrapCells(first(clean(expandTabs(first(code, room*8))), room*7), room) // a minified line can be a megabyte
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
		lines = append(lines, paint(label, tone)+" "+paint(sign+p.text, style)+spaces(n-7-p.wide))
		label, sign = "     ", " "
	}
	return
}

func (r *Reviewer) footer(n int) []string {
	if r.mode == "write" || r.mode == "find" {
		title, does := "search", "find"
		if r.mode == "write" {
			title, does = "comment on "+or(r.editing.Place, "the whole change"), "save"
		}
		return append(inputBox(title, r.text, n, 5), bar([]Hint{{"enter", does}, {"esc", "cancel"}}, nil, n))
	}
	count := len(r.comments)
	switch r.mode {
	case "leave":
		return []string{rule(n), paint("Send "+plural(count, "comment")+" to the agent?", "title"), bar([]Hint{{"y", "send"}, {"n", "close, keep them for later"}, {"esc", "back"}}, nil, n)}
	case "help":
		return []string{rule(n), bar([]Hint{{"any key", "back"}}, nil, n)}
	}
	var keys, right []Hint
	switch {
	case r.mark >= 0:
		keys = []Hint{{"c", "comment on the selection"}, {"esc", "drop it"}}
	case r.row().Comment != nil:
		keys = []Hint{{"c", "edit"}, {"x", "delete"}, {"s", "send"}}
	default:
		view := "side by side"
		if r.split {
			view = "one column"
		}
		keys = []Hint{{"c", "comment"}, {"v", "select"}}
		if count > 0 { // before the rest: a narrow pane drops the last ones
			keys = append(keys, Hint{"s", fmt.Sprintf("send %d", count)})
		}
		keys = append(keys, Hint{"r", "reviewed"}, Hint{"t", view}, Hint{"}", "next file"})
	}
	right = append(right, Hint{"z", "zoom"})
	if r.many {
		right = append(right, Hint{"w", "worktrees"})
	}
	foot := []string{rule(n), bar(keys, append(right, Hint{"?", "keys"}, Hint{"q", "close"}), n)}
	if r.said != "" {
		foot = append([]string{paint(r.said, "warn")}, foot...)
	}
	return foot
}

func (r *Reviewer) lines(n, height, tick int) []string {
	if r.split && n < 80 {
		r.layOut(false)
		r.said = "Too narrow for side by side: press z, then t."
	}
	seen := 0
	for _, f := range r.names {
		if r.done(f) {
			seen++
		}
	}
	facts := fmt.Sprintf("%d/%d files reviewed · %s", seen, len(r.names), plural(len(r.comments), "comment"))
	title := first("Review of "+clean(r.title), max(1, n-size(facts)-2))
	head := []string{paint(title, "title") + spaces(max(1, n-size(title)-size(facts))) + paint(facts, "dim"), paint(last(clean(r.file()), n), "accent"), rule(n)}
	foot := r.footer(n)
	room := max(1, height-len(head)-len(foot))
	r.page, r.width = max(1, room-2), n
	body := []string{}
	switch {
	case r.mode == "help":
		wide := 0
		for _, h := range reviewKeys {
			wide = max(wide, size(h.Key))
		}
		for _, h := range reviewKeys {
			body = append(body, "  "+paint(padded(h.Key, wide), "title")+"  "+short(h.Does, n-wide-4))
		}
	case len(r.rows) == 0:
		body = []string{"", fmt.Sprintf("  Nothing to review: no changes in %s.", r.cwd)}
	default:
		a, b := r.span()
		show := func(i int) []string { return r.draw(r.rows[i], n, i == r.at, r.mark >= 0 && a <= i && i <= b) }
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
					l = zone(fmt.Sprint("row:", i), l)
				}
				body = append(body, l)
			}
		}
	}
	return page(head, body, foot, height)
}

// --- the review command

const editorHelp = "# Type a comment under any line, starting with >>. Save and quit to send them; no comments sends nothing.\n"

func editorReview(cwd string, args []string) []Said {
	diff := agentDiff(cwd, args)
	if strings.TrimSpace(diff) == "" {
		fail("nothing to review in %s", cwd)
	}
	tmp, err := os.MkdirTemp("", "tldp")
	check(err)
	defer os.RemoveAll(tmp)
	f := filepath.Join(tmp, "review.diff")
	check(write(f, editorHelp+diff))
	editor := or(os.Getenv("VISUAL"), or(os.Getenv("EDITOR"), "vi"))
	if attached("/bin/sh", "-c", editor+" "+quote(f)).Run() != nil {
		os.RemoveAll(tmp)
		fail("the editor failed, nothing sent")
	}
	return diffComments(strings.ToValidUTF8(read(f), "\uFFFD"))
}

func attached(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd
}

type tuicrComment struct {
	ID       any
	Content  string
	Location string
	Side     string
	Type     string `json:"comment_type"`
}

func tuicrComments(cwd string) (found []tuicrComment) {
	ask := func(into any, args ...string) {
		out, _ := exec.Command("tuicr", append(append([]string{"review"}, args...), "--repo", cwd)...).Output()
		json.Unmarshal(out, into)
	}
	var sessions []struct {
		Slug  string
		Count int `json:"comment_count"`
	}
	ask(&sessions, "list")
	for _, s := range sessions {
		if s.Count > 0 {
			var all []tuicrComment
			ask(&all, "comments", "--session", s.Slug)
			found = append(found, all...)
		}
	}
	return
}

func tuicrReview(cwd string, args []string) (found []Said) {
	key := func(c tuicrComment) string { return fmt.Sprint(c.ID, "\x00", c.Content) }
	before := map[string]bool{}
	for _, c := range tuicrComments(cwd) {
		before[key(c)] = true
	}
	if len(args) == 0 { // the same changes the editor would show
		if base := branchBase(cwd); git(cwd, "rev-list", base+"..HEAD") != "" {
			args = []string{"-r", base + "..HEAD"}
		}
		args = append(args, "-w")
	}
	cmd := attached("tuicr", args...)
	cmd.Dir = cwd
	cmd.Run()
	for _, c := range tuicrComments(cwd) {
		if before[key(c)] {
			continue
		}
		if c.Side == "old" {
			c.Location += " (deleted line)"
		}
		if c.Type != "" && c.Type != "none" {
			c.Content = "[" + c.Type + "] " + c.Content
		}
		found = append(found, Said{c.Location, c.Content})
	}
	return
}

func needTerminal() {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		fail("this needs a terminal")
	}
}

func review(name string, args []string) {
	d, c := folder(name, true), newConfig("")
	how := c.Set.Review
	c.stop()
	if _, err := exec.LookPath("tuicr"); how == "tuicr" && err != nil {
		fail("tuicr is not installed")
	}
	var trees []*Tree
	if len(args) > 0 && args[0] == "--in" {
		if len(args) < 2 {
			fail("--in needs a folder")
		}
		trees, args = []*Tree{{Path: args[1]}}, args[2:]
	} else {
		if isTerminal(os.Stdout) {
			fmt.Println("Finding the agent's changes...")
		}
		if trees = agentTrees(d); len(trees) == 0 {
			cwd, _ := os.Getwd()
			if at := agentAt(d); at != nil && at.Cwd != "" {
				cwd = at.Cwd
			}
			trees = []*Tree{{Path: cwd}}
		}
	}
	var top string
	var found []Said
	for {
		tree := trees[0]
		if len(trees) > 1 {
			needTerminal()
			p := newPicker(d, trees)
			p.loop()
			if tree = p.picked; tree == nil {
				return
			}
		}
		if top = topOf(tree.Path); top == "" {
			fail("%s is not a git repository", tree.Path)
		}
		if how == "editor" {
			found = editorReview(top, args)
		} else if how == "tuicr" {
			found = tuicrReview(top, args)
		} else {
			needTerminal()
			r := newReviewer(d, top, args, len(trees) > 1)
			r.loop()
			if r.zoomed {
				zoom(here())
			}
			if r.leave {
				continue
			}
			found = r.sent
		}
		break
	}
	if len(found) == 0 {
		report("")
		fmt.Println("no comments, nothing sent")
		return
	}
	text := fmt.Sprintf("Review of %s, %s:", top, plural(len(found), "comment"))
	for _, s := range found {
		if s.Place != "" {
			s.Text = s.Place + ": " + s.Text
		}
		text += "\n" + s.Text
	}
	check(addNote(d, userName("human"), text))
	if draft, ok := drafts(d)[top]; ok && how == "builtin" { // only now that they are in the inbox
		check(saveDraft(d, top, Draft{Seen: draft.Seen}))
	}
	said := fmt.Sprintf("sent %d", len(found))
	if !listening(d) {
		said += ", but the agent isn't listening; it reads them at its next tldp wait"
	}
	report(said)
	fmt.Println(said)
}
