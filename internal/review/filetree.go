package review

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// look is how the human likes the review, in every pane and session.
type look struct {
	Tree bool `json:"tree"` // the files at the left, by folder
}

func lookFile() string { return filepath.Join(store.Root, ".review-look.json") }

// branch is a line of the tree: a folder (file is -1), or a file.
type branch struct {
	dir, label  string
	file, depth int
}

// tree lists the folders and files that are not inside a closed folder. Folders with nothing but one folder share a line.
func (r *Reviewer) tree() (out []branch) {
	var walk func(from, to, cut, depth int)
	walk = func(from, to, cut, depth int) {
		for i := from; i < to; {
			f := r.names[i]
			slash := strings.IndexByte(f[cut:], '/')
			if slash < 0 {
				out = append(out, branch{label: f[cut:], file: i, depth: depth})
				i++
				continue
			}
			dir, end := f[:cut+slash+1], i+1
			for end < to && strings.HasPrefix(r.names[end], dir) {
				end++
			}
			for { // the names are sorted, so the first and the last say what all share
				next := strings.IndexByte(f[len(dir):], '/')
				if next < 0 || !strings.HasPrefix(r.names[end-1], f[:len(dir)+next+1]) {
					break
				}
				dir = f[:len(dir)+next+1]
			}
			out = append(out, branch{dir, strings.TrimSuffix(dir[cut:], "/"), -1, depth})
			if !r.shut[dir] {
				walk(i, end, len(dir), depth+1)
			}
			i = end
		}
	}
	walk(0, len(r.names), 0, 0)
	return
}

func cellsOf(s string) (n int) {
	for _, ch := range s {
		n += str.Columns(ch)
	}
	return
}

// treeWidth gives the columns the tree takes, or 0 when it is off or there is no room.
func (r *Reviewer) treeWidth(n int) int {
	if !r.look.Tree || len(r.names) < 2 || n < 70 || r.mode == "help" {
		return 0
	}
	wide := 0
	for _, b := range r.tree() {
		wide = max(wide, 2*b.depth+cellsOf(str.Clean(b.label))+8)
	}
	return max(18, min(wide, 40, n/3))
}

// drawTree gives the tree as exactly height lines of n columns.
func (r *Reviewer) drawTree(n, height int) (lines []string) {
	rows, here, f := r.tree(), 0, r.file()
	for i, b := range rows {
		if b.file >= 0 && r.names[b.file] == f || b.file < 0 && r.shut[b.dir] && strings.HasPrefix(f, b.dir) {
			here = i
		}
	}
	if r.treeAt != f { // follow the cursor, but let the wheel look elsewhere
		r.treeAt = f
		r.treeTop = max(min(r.treeTop, here), here-height+1)
	}
	r.treeTop = max(0, min(r.treeTop, len(rows)-height))
	for i := r.treeTop; i < len(rows) && len(lines) < height; i++ {
		b := rows[i]
		edge, mark, tone, held, does := " ", "  ", "text", "", fmt.Sprint("file:", b.file)
		if b.file < 0 {
			mark, tone, does = "▾ ", "dim", fmt.Sprint("dir:", i)
			if r.shut[b.dir] {
				mark = "▸ "
			}
		} else {
			if r.done(r.names[b.file]) {
				mark, tone = ui.Icons["good"]+" ", "dim"
			}
			held = r.held(r.names[b.file])
		}
		if i == here && f != "" {
			edge, tone = "▌", "title"
		}
		pad := min(2*b.depth, n/2)
		room := max(1, n-pad-3-str.Size(held))
		label := str.Clean(b.label)
		if cellsOf(label) > room {
			label = wrapCells(label, max(1, room-1))[0].text + "…"
		}
		markTone := "dim"
		if b.file >= 0 {
			markTone = "good"
		}
		text := ui.Paint(edge, "accent") + str.Spaces(pad) + ui.Paint(mark, markTone) + ui.Paint(label, tone) + ui.Paint(held, "warn") + str.Spaces(room-cellsOf(label))
		lines = append(lines, ui.Clickable(does, text))
	}
	for len(lines) < height {
		lines = append(lines, str.Spaces(n))
	}
	return
}

// fold opens or closes a folder of the tree.
func (r *Reviewer) fold(i int) {
	if rows := r.tree(); i < len(rows) && rows[i].file < 0 {
		r.shut[rows[i].dir] = !r.shut[rows[i].dir]
	}
}

// reveal opens the folders a file is in.
func (r *Reviewer) reveal(f string) {
	for dir := range r.shut {
		if strings.HasPrefix(f, dir) {
			delete(r.shut, dir)
		}
	}
}

func (r *Reviewer) moveFiles() {
	r.look.Tree = !r.look.Tree
	if err := store.Save(lookFile(), r.look); err != nil {
		r.said = "Not remembered: " + err.Error()
	} else if r.look.Tree && r.treeWidth(r.width+r.shift) == 0 && len(r.names) > 1 {
		r.said = "Too narrow for the file tree here: press z."
	}
}

// held says how many comments a file has, such as " (2)".
func (r *Reviewer) held(f string) string {
	if n := r.about(f); n > 0 {
		return fmt.Sprintf(" (%d)", n)
	}
	return ""
}

func (r *Reviewer) about(f string) (n int) {
	for _, c := range r.comments {
		if c.File == f {
			n++
		}
	}
	return
}

// visit remembers the files looked at, last first.
func (r *Reviewer) visit(f string) {
	if f != "" && (len(r.visited) == 0 || r.visited[0] != f) {
		r.visited = append([]string{f}, slices.DeleteFunc(r.visited, func(v string) bool { return v == f })...)
	}
}
