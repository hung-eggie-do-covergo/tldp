package review

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func (r *Reviewer) Clickable(does string) bool {
	return ui.Always(does) || r.mode == "" || r.mode == "go" && strings.HasPrefix(does, "file:")
}

func (r *Reviewer) Pointed(e ui.Mouse) {
	if r.mode == "help" && e.Kind == "click" {
		r.mode = ""
		return
	}
	if r.mode == "go" {
		if to := e.Number("file"); e.Kind == "click" && to >= 0 && to < len(r.names) {
			r.open(to)
		} else if e.Kind == "click" {
			r.mode = ""
		} else if e.Kind == "wheel" {
			r.pick = max(0, r.pick+e.By/3)
		}
		return
	}
	if r.mode != "" || len(r.rows) == 0 {
		return
	}
	if e.Kind == "release" {
		r.from = -1
		return
	}
	r.said = ""
	if e.Kind == "wheel" && e.X < r.shift {
		r.treeTop += e.By
		return
	}
	if e.Kind == "wheel" {
		r.at = max(0, min(r.at+e.By, len(r.rows)-1))
		return
	}
	if to := e.Number("file"); to >= 0 && to < len(r.names) && e.Kind == "click" {
		r.open(to)
		return
	}
	if i := e.Number("dir"); i >= 0 && e.Kind == "click" {
		r.fold(i)
		return
	}
	row := e.Number("row")
	if row < 0 || row >= len(r.rows) {
		return
	}
	if e.Kind == "drag" {
		if r.from >= 0 && (row != r.from || r.mark >= 0) {
			r.mark, r.at = r.from, row
		}
		return
	}
	again := row == r.at && r.mark < 0
	if r.rows[row].Pair != nil {
		left := e.X-r.shift <= (r.width-2)/2
		again, r.onLeft = again && left == r.onLeft, left
	}
	r.at, r.from, r.mark = row, row, -1
	if isFile(r.rows[row]) {
		r.from = -1
		r.press("space")
	} else if again {
		r.press("c")
	}
}

var lastWord = regexp.MustCompile(`\S*\s*$`)

var reviewKeys = []ui.Hint{{"j k ↑ ↓", "move"}, {"ctrl+d ctrl+u", "half a page"}, {"g G", "top, bottom"}, {"[ ]", "previous, next change"}, {"f ctrl+p", "find a file by a few letters of its name"}, {"b", "files as a tree at the left, or on top; remembered"}, {"tab shift+tab", "next, previous file, and unfold it"}, {"{ }", "previous, next file, as it is"},
	{"c", "comment on the line, file or selection; on a comment, edit it"}, {"v", "select lines, then c"}, {"a", "comment on the whole change"}, {"x", "delete the comment"},
	{"r", "mark the file reviewed; it comes back if the agent changes it"}, {"space", "fold or unfold the file"}, {"/ n N", "search, next, previous"},
	{"t", "side by side, or one column"}, {"← →", "side by side: which side c comments on"}, {"z", "use the whole window, or go back to the pane"}, {"w", "choose another worktree"}, {"R", "read the changes again"}, {"s", "send the comments and close"}, {"q", "close; asks what to do with unsent comments"}}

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
			for _, c := range []*git.Change{x.Pair.Left, x.Pair.Right} {
				if c != nil {
					texts = append(texts, c.Text)
				}
			}
		}
		return slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(strings.ToLower(t), find) })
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

func (r *Reviewer) Typed(keys []ui.Key) {
	for i, k := range keys {
		r.said = ""
		switch r.mode {
		case "write", "find":
			r.write(k, i < len(keys)-1)
		case "go":
			r.seek(k, i < len(keys)-1)
		case "help":
			r.mode = ""
		case "leave":
			r.mode = ""
			if k.Name == "y" {
				r.send()
			} else if k.Name == "n" {
				r.Over = true
			}
		default:
			r.press(k.Name)
		}
	}
}

func (r *Reviewer) write(k ui.Key, pasted bool) {
	switch {
	case k.Name == "esc":
		r.mode = ""
	case k.Name == "enter" && pasted:
		r.text += " " // a line break inside a paste must not save
	case k.Name == "enter":
		mode, text := r.mode, strings.TrimSpace(r.text)
		r.mode = ""
		if mode == "find" {
			r.find = text
			r.search(1)
		} else if text != "" {
			r.editing.Text = text
			if !slices.Contains(r.comments, r.editing) {
				r.comments = append(r.comments, r.editing)
			}
			r.mark = -1
			r.keep()
		}
	default:
		r.typing(k)
	}
}

// typing changes the text being typed, and says whether the key was for that.
func (r *Reviewer) typing(k ui.Key) bool {
	switch {
	case k.Name == "backspace":
		r.text = str.First(r.text, str.Size(r.text)-1)
	case k.Name == "ctrl+u":
		r.text = ""
	case k.Name == "ctrl+w":
		r.text = r.text[:lastWord.FindStringIndex(r.text)[0]]
	case k.Char != "":
		r.text += k.Char
	default:
		return false
	}
	return true
}

func (r *Reviewer) ask(about *Comment) { r.mode, r.editing, r.text = "write", about, about.Text }

func isFile(x Line) bool { return x.Change != nil && x.Change.Kind == "file" }

// header is the row a file begins on, or -1.
func (r *Reviewer) header(f string) int {
	return slices.IndexFunc(r.rows, func(x Line) bool { return isFile(x) && x.Change.File == f })
}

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
	case "f", "ctrl+p":
		if len(r.names) > 0 {
			r.mode, r.text, r.pick = "go", "", 0
		}
	case "b":
		r.moveFiles()
	case "tab":
		r.open(slices.Index(r.names, f) + 1)
	case "shift+tab":
		r.open(max(0, slices.Index(r.names, f)) - 1)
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
			r.Over = true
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
		if r.zoomed = !r.zoomed; !mux.Zoom(mux.Here()) {
			r.zoomed, r.said = false, "This terminal can't zoom."
		}
	case "w":
		if r.many {
			r.Over, r.leave = true, true
		}
	case "v":
		if r.mark >= 0 {
			r.mark = -1
		} else if !empty {
			r.mark = r.at
		}
	case "x":
		r.remove(x.Comment)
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
		if r.files[f] != nil {
			r.toggle(f, key == "r")
		}
	}
}

func (r *Reviewer) remove(c *Comment) {
	if at := slices.Index(r.comments, c); at >= 0 {
		r.comments = slices.Delete(slices.Clone(r.comments), at, at+1)
		r.keep()
	}
}

// toggle folds or unfolds a file. As reviewed, it also remembers that, and goes on to the next one.
func (r *Reviewer) toggle(f string, reviewed bool) {
	r.mark = -1
	fold := !r.folded[f]
	if reviewed {
		if fold = !r.done(f); fold {
			r.seen[f] = r.hash[f]
		} else {
			delete(r.seen, f)
		}
	}
	r.folded[f] = fold
	if r.peek == f { // the human decided
		r.peek = ""
	}
	r.keep()
	if at := r.header(f); at >= 0 {
		r.at = at
	}
	if reviewed && fold {
		r.jump(1, func(x Line) bool { return isFile(x) && !r.done(x.Change.File) })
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
				place += fmt.Sprintf(" (it was: %s)", strings.TrimSpace(str.Clean(c.Code[1:])))
			}
			r.sent = append(r.sent, git.Said{place, c.Text})
		}
	}
	for _, c := range r.comments { // those inside folded files have no row
		if !shown[c] {
			r.sent = append(r.sent, git.Said{c.Place, c.Text})
		}
	}
	r.Over = true
}
