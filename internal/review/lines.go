package review

import (
	"github.com/hung-eggie-do-covergo/tldp/internal/git"
)

// Pair is one row of the side by side view; an unchanged line is on both sides.
type Pair struct{ Left, Right *git.Change }

// Line is one row of the review: a line of the diff, a pair of them, or a comment.
type Line struct {
	Change  *git.Change
	Pair    *Pair
	Comment *Comment
}

func single(changes []*git.Change) (rows []Line) {
	for _, c := range changes {
		rows = append(rows, Line{Change: c})
	}
	return
}

// paired sets each run of deletions beside the additions that follow it.
func paired(changes []*git.Change) (rows []Line) {
	var cut, add []*git.Change
	flush := func() {
		for i := 0; i < max(len(cut), len(add)); i++ {
			p := &Pair{}
			if i < len(cut) {
				p.Left = cut[i]
			}
			if i < len(add) {
				p.Right = add[i]
			}
			rows = append(rows, Line{Pair: p})
		}
		cut, add = nil, nil
	}
	for _, c := range changes {
		switch {
		case c.Kind == "add":
			add = append(add, c)
		case c.Kind == "del":
			if len(add) > 0 {
				flush()
			}
			cut = append(cut, c)
		default:
			flush()
			if c.Kind == "same" {
				rows = append(rows, Line{Pair: &Pair{c, c}})
			} else {
				rows = append(rows, Line{Change: c})
			}
		}
	}
	flush()
	return
}
