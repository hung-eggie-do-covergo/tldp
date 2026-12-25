package review

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// hit is a file the finder offers, and which of its characters matched.
type hit struct {
	file, score int
	at          map[int]bool
}

func lower(s string) []rune {
	out := []rune(s)
	for i, ch := range out {
		out[i] = unicode.ToLower(ch)
	}
	return out
}

// nameAt is where the file's name begins in its path.
func nameAt(path []rune) (base int) {
	for i, ch := range path {
		if ch == '/' {
			base = i + 1
		}
	}
	return
}

func indexOf(in, what []rune, from int) int {
	for i := from; i+len(what) <= len(in); i++ {
		if slices.Equal(in[i:i+len(what)], what) {
			return i
		}
	}
	return -1
}

// match scores one word against a path whose file name begins at base. Best: the name starts with it, or has it;
// then the folders have it; last, its letters are there in order.
func match(word, path []rune, base int, at map[int]bool) (score int, ok bool) {
	mark := func(from int) {
		for i := range word {
			at[from+i] = true
		}
	}
	if i := indexOf(path, word, base); i >= 0 {
		mark(i)
		if i == base {
			return 400, true
		}
		return 300 - min(i-base, 50), true
	}
	if i := indexOf(path, word, 0); i >= 0 {
		mark(i)
		return 200, true
	}
	for _, from := range []int{base, 0} {
		found := []int{}
		for i := from; i < len(path) && len(found) < len(word); i++ {
			if path[i] == word[len(found)] {
				found = append(found, i)
			}
		}
		if len(found) == len(word) {
			for _, i := range found {
				at[i] = true
			}
			return 100 - min(found[len(found)-1]-found[0], 99), true
		}
	}
	return 0, false
}

// hits gives the files that match what was typed, best first; before that, the ones last looked at.
func (r *Reviewer) hits() (out []hit) {
	words := strings.Fields(r.text)
	for i, f := range r.names {
		h := hit{i, 0, map[int]bool{}}
		if len(words) == 0 {
			if v := slices.Index(r.visited, f); v == 0 {
				h.score = -1 // the one already open
			} else if v > 0 {
				h.score = len(r.visited) - v
			}
			out = append(out, h)
			continue
		}
		path, all := lower(str.Clean(f)), true
		base := nameAt(path)
		for _, w := range words {
			score, ok := match(lower(w), path, base, h.at)
			h.score, all = h.score+score, all && ok
		}
		if all {
			out = append(out, h)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	return
}

func (r *Reviewer) seek(k ui.Key, pasted bool) {
	hits := r.hits()
	switch k.Name {
	case "down", "tab", "ctrl+n":
		r.pick = min(r.pick+1, max(0, len(hits)-1))
	case "up", "shift+tab", "ctrl+p":
		r.pick = max(0, r.pick-1)
	case "enter":
		if !pasted && r.pick < len(hits) {
			r.open(hits[r.pick].file)
		}
	case "esc":
		r.mode = ""
	default:
		if was := r.text; r.typing(k) && r.text != was {
			r.pick = 0
		}
	}
}

// finder draws the box: what was typed, and the files that match.
func (r *Reviewer) finder(n, height int) []string {
	hits := r.hits()
	r.pick = max(0, min(r.pick, len(hits)-1))
	lines := append(ui.InputBox("go to file", r.text, n, 1), "")
	room := max(1, min(10, height-len(lines)-2))
	from := max(0, r.pick-room+1)
	for i := from; i < len(hits) && i < from+room; i++ {
		lines = append(lines, r.drawHit(hits[i], n, i == r.pick))
	}
	if len(hits) == 0 {
		lines = append(lines, "  "+ui.Paint(str.First("No changed file matches.", n-2), "dim"))
	}
	if more := len(hits) - from - room; more > 0 {
		lines = append(lines, "  "+ui.Paint(fmt.Sprintf("%d more", more), "dim"))
	}
	return append(lines, ui.Paint(strings.Repeat("─", n), "accent"))
}

func (r *Reviewer) drawHit(h hit, n int, here bool) string {
	f := r.names[h.file]
	edge, mark := " ", "  "
	if here {
		edge = "▌"
	}
	if r.done(f) {
		mark = ui.Icons["good"] + " "
	}
	sum, held := r.count[f], r.held(f)
	added, gone := fmt.Sprintf("  +%d", sum[0]), fmt.Sprintf(" -%d", sum[1])
	path := []rune(str.Clean(f))
	cut := max(0, len(path)-max(4, n-4-str.Size(held+added+gone)))
	base := nameAt(path)
	tone := func(i int) string {
		switch {
		case h.at[i]:
			return "accent"
		case i < base:
			return "dim"
		case here:
			return "title"
		}
		return "text"
	}
	text := ui.Paint(edge, "accent") + ui.Paint(mark, "good")
	for i := cut; i < len(path); {
		end := i + 1
		for end < len(path) && tone(end) == tone(i) {
			end++
		}
		text += ui.Paint(string(path[i:end]), tone(i))
		i = end
	}
	text += ui.Paint(held, "warn") + ui.Paint(added, "good") + ui.Paint(gone, "bad")
	return ui.Clickable(fmt.Sprint("file:", h.file), text)
}
