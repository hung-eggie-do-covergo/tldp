package review

import (
	"crypto/sha1"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/config"
	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

var generated = regexp.MustCompile(`(^|/)(package-lock\.json|[\w.-]+\.lock|pnpm-lock\.yaml|go\.sum)$|\.min\.(js|css)$|\.(map|snap)$`)

// Reviewer shows the agent's diff as one page to comment on. Everything is kept in .review.json until it is sent.
type Reviewer struct {
	screen.Screen
	title, d, cwd string
	args          []string
	sent          []git.Said
	leave, many   bool // leave: back to the list of worktrees
	comments      []*Comment
	seen          map[string]string

	names  []string // the files, sorted
	labels []string // their short names
	files  map[string][]*git.Change
	hash   map[string]string
	count  map[string][2]int
	folded map[string]bool
	peek   string // the file that switching to it unfolded
	rows   []Line

	mode, text, find string // mode: "", write, find, go, help or leave
	editing          *Comment
	at, top, mark    int // mark: where the selection began, or -1
	page, width      int // the diff's, without the tree
	shift            int // the columns left of the diff
	from             int // where the mouse button went down, or -1
	split, onLeft    bool
	zoomed           bool
	said             string

	look    look
	shut    map[string]bool // the tree's closed folders, with a / at the end
	treeTop int
	treeAt  string // the file the tree last scrolled to
	visited []string
	pick    int // in the finder
}

func newReviewer(d, cwd string, args []string, many bool) *Reviewer {
	repo, branch := git.TreeName(cwd)
	kept := Drafts(d)[cwd]
	r := &Reviewer{title: repo + str.Sep + branch, d: d, cwd: cwd, args: args, many: many, comments: kept.Comments, seen: kept.Seen, mark: -1, from: -1, page: 10, shut: map[string]bool{}}
	store.Load(lookFile(), &r.look)
	if r.seen == nil {
		r.seen = map[string]string{}
	}
	r.Screen.Page = r
	r.SetUp(config.New(""))
	r.split = r.Config.Set.SideBySide
	r.read()
	return r
}

func (r *Reviewer) read() {
	r.peek = ""
	r.names, r.files, r.hash, r.count, r.folded = nil, map[string][]*git.Change{}, map[string]string{}, map[string][2]int{}, map[string]bool{}
	for _, c := range git.ReadDiff(git.AgentDiff(r.cwd, r.args)) {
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
	slices.Sort(r.names) // new files too, which come last in the diff
	r.labels = labels(r.names)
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
func (r *Reviewer) side(p *Pair) *git.Change {
	if r.onLeft {
		return p.Left
	}
	return p.Right
}

// line gives the diff line a row stands for: in a pair, the one on the cursor's side if there is one.
func (r *Reviewer) line(x Line) *git.Change {
	if x.Pair == nil {
		return x.Change
	}
	for _, c := range []*git.Change{r.side(x.Pair), x.Pair.Left, x.Pair.Right} {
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
func (r *Reviewer) selected() (picked []*git.Change) {
	a, b := r.span()
	one, any := []*git.Change{}, []*git.Change{}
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

// wrapCells splits text into pieces that fit the room on screen.
func wrapCells(text string, room int) (out []piece) {
	from, used := 0, 0
	for i, ch := range text {
		w := str.Columns(ch)
		if used+w > room {
			out, from, used = append(out, piece{text[from:i], used}), i, 0
		}
		used += w
	}
	return append(out, piece{text[from:], used})
}
