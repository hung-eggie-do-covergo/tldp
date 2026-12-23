package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Ask is a question on the agent's screen with numbered answers, such as a permission prompt.
type Ask struct {
	About   []string // what it is about, as the agent shows it
	Text    string
	Options []string
	On      int  // the answer its cursor is on
	Multi   bool // several can be ticked, which is not done from here
}

var (
	askOption = regexp.MustCompile(`^[\s│┃]*([❯❱›>▶]\s*)?(\d{1,2})[.)]\s+(\S.*?)[\s│┃]*$`)
	askRule   = regexp.MustCompile(`^\s*[╭┌]?[─━]{20,}`)
	askDashes = regexp.MustCompile(`^\s*[╌┄┈-]{20,}\s*$`)
	askBox    = regexp.MustCompile(`^\s*[│┃]\s?|^ |\s*[│┃]\s*$`)
	askTicks  = regexp.MustCompile(`^(\[.?\]|[◯◉☐☑☒])`)
	askWords  = regexp.MustCompile(`(?i)^(type something|other\b|chat about|tell |no, and tell)`)
	askClock  = regexp.MustCompile(`\d+:\d\d|\d+ ?s\b`)
)

// parseAsk finds the question at the bottom of a screen, or gives nil.
func parseAsk(screen string) *Ask {
	lines := splitLines(strings.TrimRight(screen, " \n\r"))
	for i := range lines {
		lines[i] = clean(lines[i])
	}
	a, top := findOptions(lines)
	if a == nil {
		return nil
	}
	a.About = textAbove(lines[:top])
	for len(a.About) > 0 && a.Text == "" {
		end := len(a.About) - 1
		a.Text, a.About = strings.TrimSpace(a.About[end]), a.About[:end]
	}
	for len(a.About) > 0 && a.About[len(a.About)-1] == "" {
		a.About = a.About[:len(a.About)-1]
	}
	return a
}

// findOptions reads the numbered answers from the bottom up, and says on which line the first one is.
func findOptions(lines []string) (*Ask, int) {
	const mostHints, mostDetail = 6, 4 // lines under the answers, and under one answer
	a, number := &Ask{On: -1}, 0       // number: of the answer above which we are
	hints, detail := 0, 0
	for i := len(lines) - 1; i >= 0; i-- {
		m, n := askOption.FindStringSubmatch(lines[i]), 0
		if m != nil {
			n, _ = strconv.Atoi(m[2])
		}
		switch {
		case n > 0 && (number == 0 || n == number-1):
			number, detail = n, 0
			a.Options = append([]string{m[3]}, a.Options...)
			a.Multi = a.Multi || askTicks.MatchString(m[3])
			if m[1] != "" {
				a.On = 0
			} else if a.On >= 0 {
				a.On++
			}
		case number > 0:
			detail++
		case strings.TrimSpace(lines[i]) != "":
			hints++
		}
		if hints > mostHints || detail > mostDetail {
			return nil, 0
		}
		if number == 1 {
			if len(a.Options) < 2 || a.On < 0 {
				return nil, 0
			}
			return a, i
		}
	}
	return nil, 0
}

// textAbove gives the box above the answers, without its lines and borders.
func textAbove(lines []string) (text []string) {
	from := max(0, len(lines)-12)
	// The command can sit between two rules of its own. Better to show too much than to leave out what is being approved.
	dashed, rules := false, 0
	for i := len(lines) - 1; i >= 0 && rules < 3; i-- {
		dashed = dashed || askDashes.MatchString(lines[i])
		if askRule.MatchString(lines[i]) {
			from = i + 1
			if rules++; dashed {
				break
			}
		}
	}
	for _, l := range lines[from:] {
		if l = strings.TrimRight(askBox.ReplaceAllString(l, ""), " "); askDashes.MatchString(l) || askRule.MatchString(l) {
			l = ""
		}
		if l != "" || len(text) > 0 && text[len(text)-1] != "" {
			text = append(text, l)
		}
	}
	return
}

// same says whether it is still that question. A countdown in it may have moved on.
func (a *Ask) same(b *Ask) bool {
	all := func(x *Ask) string {
		return askClock.ReplaceAllString(strings.Join(append(append([]string{x.Text}, x.About...), x.Options...), "\n"), "")
	}
	return a != nil && b != nil && all(a) == all(b)
}

// asks reads the question on the agent's screen.
var asks = func(p *Place) *Ask {
	var out string
	var ok bool
	switch p.Mux {
	case "tmux":
		out, ok = p.tell("capture-pane", "-p", "-t", p.Pane)
	case "herdr":
		out, ok = p.tell("pane", "read", "--source", "visible", p.Pane)
	default:
		out, ok = p.tell("capture", "-s", p.Pane, "-b", p.Pane, "--trim")
	}
	if !ok {
		return nil
	}
	return parseAsk(out)
}

var press = func(p *Place, key string) bool {
	args := []string{"send-key", "-s", p.Pane, "-b", p.Pane, key}
	switch p.Mux {
	case "tmux":
		args = []string{"send-keys", "-t", p.Pane, map[string]string{"up": "Up", "down": "Down", "enter": "Enter"}[key]}
	case "herdr":
		args = []string{"pane", "send-keys", p.Pane, key}
	}
	_, ok := p.tell(args...)
	return ok
}

// reply gives the answer: it moves the agent's own cursor, and presses enter only while that is still on the answer.
func reply(p *Place, a *Ask, to int) string {
	for try := 0; try < 40; try++ {
		now := asks(p)
		if !a.same(now) {
			return "the question changed, nothing was answered"
		}
		if now.On == to {
			if !press(p, "enter") {
				break
			}
			return "answered: " + a.Options[to]
		}
		key := "down"
		if now.On > to {
			key = "up"
		}
		if !press(p, key) {
			break
		}
		for wait := 0; wait < 10; wait++ { // until it moved
			time.Sleep(30 * time.Millisecond)
			if next := asks(p); !a.same(next) || next.On != now.On {
				break
			}
		}
	}
	return "could not answer from here, go to the agent (g)"
}

// --- in the pane

// answer sends the chosen reply without holding up the screen.
func (p *Pane) answer() {
	a, to, at := p.asked, p.pick, agentAt(p.d)
	p.enter("")
	if a == nil || at == nil || to >= len(a.Options) {
		return
	}
	if a.Multi || askWords.MatchString(a.Options[to]) { // needs typing
		p.say(or(goTo(at), "answer it there"), 6)
		return
	}
	p.say("answering…", 6)
	go guard(func() {
		said := reply(at, a, to)
		now := asks(at)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.asked = now
		p.say(said, 6)
	})
}

func (p *Pane) askKey(k Key) {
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
		in := min(indented(l), n/2)
		rows := fold(l, n-in)
		if len(rows) == 0 {
			rows = []string{""}
		}
		for _, r := range rows {
			body = append(body, spaces(in)+r)
		}
	}
	rest := []string{""}
	for _, l := range fold(a.Text, n) {
		rest = append(rest, paint(l, "title"))
	}
	for i, o := range a.Options {
		mark, style := "  ", ""
		if p.mode == "ask" && i == p.pick {
			mark, style = "› ", "title"
		}
		row := paint(mark, "accent") + paint(strconv.Itoa(i+1), "dim") + " " + paint(short(o, max(4, n-5)), style)
		if style != "" {
			row = tint(row+spaces(n-size(clean(row))), 0, n)
		}
		rest = append(rest, zone(fmt.Sprint("ask:", i), row))
	}
	room := height*3/5 - len(rest) - 3
	if p.mode == "ask" {
		room = height - len(rest) - 3
	}
	if cut := len(body) - max(1, room); cut > 0 {
		body = append(body[:len(body)-cut], paint(fmt.Sprintf("… %d more lines, g shows them", cut), "warn"))
	}
	lines = []string{paint("The agent asks ", "warn") + rule(max(0, n-15))}
	for i, l := range body {
		if i == 0 && len(body) > 1 {
			l = paint(l, "title")
		}
		lines = append(lines, l)
	}
	return append(lines, rest...)
}
