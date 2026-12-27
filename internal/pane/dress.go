package pane

import (
	"regexp"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// Clean text can't contain these. They tell dress what a row is, and never reach the screen.
const headMark, yoursMark, proofMark, looseMark = "\x01", "\x02", "\x03", "\x04"

var forYou = regexp.MustCompile(` *\(you\):?`)

// spoken is the text of a line that waits on the human. On a surface the amber says so already.
func spoken(text string) string {
	if ui.Plain() {
		return text
	}
	return strings.TrimSpace(forYou.ReplaceAllString(text, ""))
}

// surfaces says whether there is room to spare for them.
func (f Frame) surfaces() bool { return !ui.Plain() && f.Height >= 20 && f.Width >= 40 }

// inner is the width of what lies on a card.
func (f Frame) inner() Frame {
	if f.surfaces() {
		f.Width -= 4
	}
	return f
}

// dress puts the sections on surfaces: each on its own card, or in the quiet look only its heading.
func (f Frame) dress(body []string) (out []string) {
	unmark := strings.NewReplacer(headMark, "", yoursMark, "", looseMark, "")
	if !f.surfaces() {
		for _, l := range body {
			out = append(out, unmark.Replace(l))
		}
		return
	}
	n, glass, open := f.Width, ui.Look == "glass", false
	shut := func() {
		if open {
			out, open = append(out, ui.Edge("▀", n, ui.Card)), false
		}
	}
	over := func(i int) bool { // nothing more in this section
		rest := strings.TrimLeft(strings.Join(body[i+1:], "\n"), "\n")
		return rest == "" || strings.HasPrefix(rest, headMark) || strings.HasPrefix(rest, looseMark)
	}
	for i, l := range body {
		head, yours := strings.Contains(l, headMark), strings.Contains(l, yoursMark)
		if l == "" && glass && (!open || over(i)) { // the edges make the gap
			shut()
			continue
		}
		loose := strings.HasPrefix(l, looseMark) || head && over(i)
		l = "  " + unmark.Replace(l)
		if loose { // too short for a card of its own
			shut()
			out = append(out, l)
			continue
		}
		height := ui.Card
		if head {
			height = ui.Raised
		}
		if glass && (head || !open) {
			shut()
			out, open = append(out, ui.Edge("▄", n, height)), true
		}
		switch {
		case yours:
			l = ui.Lit(l[1:], n)
		case head || glass:
			l = ui.On(l, n, height)
		}
		out = append(out, l)
	}
	shut()
	return
}

// header puts the title, what the work is about, the agent and the progress on one card, lit from above.
func (f Frame) header(title, about string, facts []string) (rows []string, whole bool) {
	n := f.inner().Width
	text, whole := f.aboutLines(about, n)
	rows = append([]string{ui.Fit(title, n, f.Known, "title")}, text...)
	if ui.Look == "glass" {
		if len(text) > 0 && len(facts) > 0 {
			rows = append(rows, "")
		}
		rows, facts = append(rows, facts...), nil
	}
	rows = f.lit(rows)
	for _, l := range facts {
		rows = append(rows, "  "+l)
	}
	if len(facts) > 0 {
		rows = append(rows, "")
	}
	return rows, whole
}

// lit puts rows on one card, lit from above.
func (f Frame) lit(rows []string) []string {
	for i, r := range rows {
		rows[i] = ui.On("  "+r, f.Width, ui.Top-(ui.Top-ui.Raised)*float64(i)/float64(max(1, len(rows)-1)))
	}
	return append(append([]string{ui.Edge("▄", f.Width, ui.Top)}, rows...), ui.Edge("▀", f.Width, ui.Raised))
}

// aboutLines wraps what the work is about. whole: nothing had to be left out.
func (f Frame) aboutLines(text string, n int) (lines []string, whole bool) {
	if text == "" {
		return nil, true
	}
	lines = ui.Wrap(text, n, f.Known, "", 0)
	if whole = len(lines) <= aboutRows; !whole {
		lines = lines[:aboutRows]
		lines[aboutRows-1] = ui.Fit(str.Clean(lines[aboutRows-1])+" …", n, f.Known, "")
	}
	return
}
