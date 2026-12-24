package review

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// chip is a file in the bar: how it is drawn, and how wide that is.
type chip struct {
	text string
	wide int
}

// labels gives each file its shortest name that no other file has.
func labels(files []string) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = path.Base(f)
		for dir := path.Dir(f); dir != "." && dir != "/"; dir = path.Dir(dir) {
			if !slices.ContainsFunc(files, func(o string) bool { return o != f && strings.HasSuffix("/"+o, "/"+out[i]) }) {
				break
			}
			out[i] = path.Base(dir) + "/" + out[i]
		}
	}
	return out
}

func (r *Reviewer) chip(i int, label string, room int) chip {
	f, edge, mark, tone, held := r.names[i], " ", "", "text", ""
	if r.done(f) {
		mark, tone = ui.Icons["good"]+" ", "dim"
	}
	if f == r.file() {
		edge, tone = "▌", "title"
	}
	n := 0
	for _, c := range r.comments {
		if c.File == f {
			n++
		}
	}
	if n > 0 {
		held = fmt.Sprintf(" (%d)", n)
	}
	label = str.Last(str.Clean(label), max(4, room-1-str.Size(mark)-str.Size(held)))
	text := ui.Paint(edge, "accent") + ui.Paint(mark, "good") + ui.Paint(label, tone) + ui.Paint(held, "warn")
	return chip{ui.Clickable(fmt.Sprint("file:", i), text), str.Size(edge + mark + label + held)}
}

// fileBar is one line with the files around the current one, and how many are left out on each side.
func (r *Reviewer) fileBar(n int) string {
	const gap, more = 1, 6 // more: room for a count at one end
	chips, all := []chip{}, -gap
	for i, label := range labels(r.names) {
		c := r.chip(i, label, n-2*more)
		chips, all = append(chips, c), all+c.wide+gap
	}
	a := max(0, slices.Index(r.names, r.file()))
	b, room := a, n-2*more-chips[a].wide
	if all <= n {
		room = n
	}
	for grew := true; grew; {
		grew = false
		if b+1 < len(chips) && chips[b+1].wide+gap <= room {
			b, room, grew = b+1, room-chips[b+1].wide-gap, true
		}
		if a > 0 && chips[a-1].wide+gap <= room {
			a, room, grew = a-1, room-chips[a-1].wide-gap, true
		}
	}
	parts := []string{}
	if a > 0 {
		parts = append(parts, ui.Clickable(fmt.Sprint("file:", a-1), ui.Paint(fmt.Sprintf("‹ %d", a), "dim")))
	}
	for _, c := range chips[a : b+1] {
		parts = append(parts, c.text)
	}
	if left := len(chips) - 1 - b; left > 0 {
		parts = append(parts, ui.Clickable(fmt.Sprint("file:", b+1), ui.Paint(fmt.Sprintf("%d ›", left), "dim")))
	}
	return strings.Join(parts, str.Spaces(gap))
}

// open goes to a file and unfolds it. The one opened this way before folds again, if it was folded.
func (r *Reviewer) open(i int) {
	if len(r.names) == 0 {
		return
	}
	f := r.names[(i+len(r.names))%len(r.names)]
	if r.peek != "" && r.peek != f {
		r.folded[r.peek], r.peek = true, ""
	}
	if r.folded[f] {
		r.folded[f], r.peek = false, f
	}
	r.mark = -1
	r.build()
	r.at = max(0, slices.IndexFunc(r.rows, func(x Line) bool { return isFile(x) && x.Change.File == f }))
	r.top = r.at
}
