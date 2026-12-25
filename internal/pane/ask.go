package pane

import (
	"fmt"
	"strconv"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// --- in the pane

// answer sends the chosen reply without holding up the screen.
func (p *Pane) answer() {
	a, to, at := p.asked, p.pick, mux.AgentAt(p.D)
	p.enter("")
	if a == nil || at == nil || to >= len(a.Options) {
		return
	}
	if a.Multi || mux.AskWords.MatchString(a.Options[to]) { // needs typing
		p.say(str.Or(mux.GoTo(at), "answer it there"), 6)
		return
	}
	p.say("answering…", 6)
	go proc.Guard(func() {
		said := mux.Reply(at, a, to)
		now := mux.ReadAsk(at)
		p.Mu.Lock()
		defer p.Mu.Unlock()
		p.asked = now
		p.say(said, 6)
	})
}

func (p *Pane) askKey(k ui.Key) {
	n := len(p.asked.Options)
	digit, _ := strconv.Atoi(k.Name)
	switch {
	case k.Name == "esc" || k.Name == "q":
		p.enter("")
	case k.Name == "enter":
		p.answer()
	case k.Name == "up" || k.Name == "k":
		p.pick = (p.pick + n - 1) % n
	case k.Name == "down" || k.Name == "j" || k.Name == "tab":
		p.pick = (p.pick + 1) % n
	case digit >= 1 && digit <= n:
		p.pick = digit - 1
	}
}

// askLines draws the question; while it is being answered it may take the whole pane.
func (p *Pane) askLines(n, height int) (lines []string) {
	a := p.asked
	if a == nil {
		return nil
	}
	body := []string{}
	for _, l := range a.About {
		in := min(status.Indented(l), n/2)
		rows := str.Fold(l, n-in)
		if len(rows) == 0 {
			rows = []string{""}
		}
		for _, r := range rows {
			body = append(body, str.Spaces(in)+r)
		}
	}
	rest := []string{""}
	for _, l := range str.Fold(a.Text, n) {
		rest = append(rest, ui.Paint(l, "title"))
	}
	for i, o := range a.Options {
		mark, style := "  ", ""
		if p.mode == "ask" && i == p.pick {
			mark, style = "› ", "title"
		}
		row := ui.Paint(mark, "accent") + ui.Paint(strconv.Itoa(i+1), "dim") + " " + ui.Paint(str.Short(o, max(4, n-5)), style)
		if style != "" {
			row = ui.Tint(row+str.Spaces(n-str.Size(str.Clean(row))), 0, n)
		}
		rest = append(rest, ui.Clickable(fmt.Sprint("ask:", i), row))
	}
	room := height*3/5 - len(rest) - 3
	if p.mode == "ask" {
		room = height - len(rest) - 3
	}
	if cut := len(body) - max(1, room); cut > 0 {
		body = append(body[:len(body)-cut], ui.Paint(fmt.Sprintf("… %d more lines, g shows them", cut), "warn"))
	}
	lines = []string{headMark + yoursMark + ui.Paint("The agent asks ", "warn") + ui.Rule(max(0, n-15))}
	for i, l := range body {
		if i == 0 && len(body) > 1 {
			l = ui.Paint(l, "title")
		}
		lines = append(lines, l)
	}
	return append(lines, rest...)
}
