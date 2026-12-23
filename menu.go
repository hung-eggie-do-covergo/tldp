package main

import (
	"fmt"
	"slices"
	"strings"
)

// write handles a key while a text or a menu is open.
func (p *Pane) write(k Key, pasted bool) {
	var found []Row
	if !p.typing() {
		found = p.choices()
	}
	last := len(found) - 1
	at := min(p.pick, last)
	switch k.Name {
	case "esc":
		if p.mode == "theme" {
			p.preview(p.before)
		}
		p.enter("")
	case "backspace":
		p.text, p.pick = first(p.text, size(p.text)-1), 0
	case "ctrl+u":
		p.text, p.pick = "", 0
	case "enter":
		if pasted {
			p.text += " " // a line break inside a paste must not send
		} else if p.typing() {
			p.finish()
		} else if last >= 0 {
			p.enter("")
			p.runRow(found[at])
		}
	default:
		if to, moves := moveIn(k.Name, at, last); moves && last >= 0 {
			p.pick = to
		} else if k.Char != "" {
			p.text, p.pick = p.text+k.Char, 0
		}
	}
	if p.mode == "theme" {
		if found := p.choices(); len(found) > 0 {
			p.preview(arg(found[min(p.pick, len(found)-1)].Args, "name"))
		}
	}
}

// moveIn says where a key goes in a list, from at.
func moveIn(key string, at, last int) (to int, moves bool) {
	switch key {
	case "up", "ctrl+p", "shift+tab":
		if at == 0 {
			return last, true
		}
		return at - 1, true
	case "down", "ctrl+n", "tab":
		if at == last {
			return 0, true
		}
		return at + 1, true
	case "home", "pageup":
		return 0, true
	case "end", "pagedown":
		return last, true
	}
	return at, false
}

// finish sends the text that was typed.
func (p *Pane) finish() {
	mode, text := p.mode, p.text
	p.enter("")
	if mode != "note" {
		p.tell(mode, text)
	} else if strings.TrimSpace(text) != "" {
		p.send(text)
	}
}

func (p *Pane) runRow(x Row) {
	if x.Off != "" {
		p.say(x.Off, 6)
	} else {
		p.do(x.Action, x.Args)
	}
}

func (p *Pane) preview(theme string) {
	p.theme = theme
	p.recolour()
}

// unavailable says why an action can't run now, or "".
func (p *Pane) unavailable(action string) string {
	switch {
	case action != "go" && action != "poke" && action != "review":
		return ""
	case p.who == nil:
		return "No agent is linked: run tldp link in its terminal."
	case action != "review" && p.who.State == "gone":
		return "The agent's terminal is gone."
	case action == "poke" && p.heard:
		return "The agent is listening, so a note wakes it."
	}
	return ""
}

// Row is a line of the menu. Off says why it can't be used now.
type Row struct {
	Group, Title, Key, Action string
	Args                      map[string]any
	Detail, Off               string
}

// choices gives the menu's rows that match what was typed.
func (p *Pane) choices() (found []Row) {
	rows := p.actionRows
	if p.mode == "theme" {
		rows = p.themeRows
	}
	words := strings.Fields(strings.ToLower(p.text))
	for _, x := range rows() {
		all := strings.ToLower(x.Group + " " + x.Title + " " + x.Detail)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(all, w) }) {
			found = append(found, x)
		}
	}
	return
}

func (p *Pane) themeRows() (rows []Row) {
	for _, t := range p.config.Themes.Names {
		rows = append(rows, Row{Group: "Themes", Title: t, Action: "theme", Args: map[string]any{"name": t}})
	}
	return
}

func (p *Pane) actionRows() (rows []Row) {
	for _, a := range p.config.Actions {
		if a.Name != "panel" && (a.Group != "Step" || p.step != nil) {
			rows = append(rows, Row{a.Group, a.Title, p.config.keyOf(a.Name), a.Name, nil, a.Detail, p.unavailable(a.Name)})
		}
	}
	for _, e := range p.live {
		if ref := prOf(e.Cmd); ref != "" {
			m := prRef.FindStringSubmatch(ref)
			rows = append(rows, Row{Group: "Pull requests", Title: "Open " + e.Label, Action: "open", Args: map[string]any{"url": prURL(m[1], m[2], m[3])}, Detail: e.Extra})
		}
	}
	groups := []string{"Step", "Agent", "Pull requests", "Yours", "Pane"}
	slices.SortStableFunc(rows, func(a, b Row) int { return slices.Index(groups, a.Group) - slices.Index(groups, b.Group) })
	return
}

// coverWithMenu puts the menu or the theme list over the top height lines.
func (p *Pane) coverWithMenu(lines []string, n, height int) {
	box, wide := p.menu(n, height)
	top := (height - len(box)) / 3
	if p.mode == "theme" { // sits low, so the cards above it show the preview
		top = height - len(box)
	}
	top = max(0, top)
	for i, l := range box[:min(len(box), len(lines)-top)] {
		if !strings.Contains(l, zoneMark) {
			l = zone("none", l) // a click between the rows must not close the box
		}
		lines[top+i] = spaces((n-wide)/2) + l
	}
}

// menuLine is a line of the box, with text that is used characters wide.
func menuLine(text string, used, inner int) string {
	edge := paint("│", "dim")
	return edge + " " + text + spaces(inner-used) + " " + edge
}

// menu is the box for the menu and the theme list, and how wide it is.
func (p *Pane) menu(n, height int) ([]string, int) {
	wide, rows := min(n, 68), p.choices()
	inner, at := wide-4, max(0, min(p.pick, len(rows)-1))
	name := " Menu "
	if p.mode == "theme" {
		name = " Themes "
	}
	out := []string{paint("╭─", "dim") + paint(name, "title") + paint(strings.Repeat("─", wide-3-size(name))+"╮", "dim")}
	if typed := last(p.text, inner-3); typed != "" {
		out = append(out, menuLine(paint("› ", "accent")+typed+paint("▏", "accent"), 3+size(typed), inner))
	} else {
		out = append(out, menuLine(paint("› ", "accent")+paint("▏", "accent")+paint("type to search", "dim"), 17, inner))
	}
	about := p.menuDetail(rows, at, inner, height)
	room := height - len(out) - len(about) - 1

	listed, chosen := p.menuRows(rows, at, inner)
	room = max(1, room)
	start := min(max(0, chosen-room/2), max(0, len(listed)-room))
	if chosen < min(3, room) { // keep the first heading in sight
		start = 0
	}
	out = append(out, listed[start:min(len(listed), start+room)]...)
	out = append(out, about...)
	return append(out, paint("╰"+strings.Repeat("─", wide-2)+"╯", "dim")), wide
}

// menuRows draws the rows with their group headings, and says on which line the chosen one is.
func (p *Pane) menuRows(rows []Row, at, inner int) (listed []string, chosen int) {
	if len(rows) == 0 {
		return []string{menuLine(paint("nothing matches", "dim"), 15, inner)}, 0
	}
	empty := menuLine("", 0, inner)
	if p.mode == "theme" {
		listed = append(listed, empty)
	}
	for i, x := range rows {
		if p.mode == "panel" && (i == 0 || rows[i-1].Group != x.Group) {
			listed = append(listed, empty, menuLine(paint(x.Group, "accent"), size(x.Group), inner))
		}
		if i == at {
			chosen = len(listed)
		}
		listed = append(listed, zone(fmt.Sprint("row:", i), p.menuRow(x, i == at, inner)))
	}
	return
}

func (p *Pane) menuRow(x Row, chosen bool, inner int) string {
	title := short(x.Title, inner-size(x.Key)-3)
	gap := spaces(inner - 2 - size(title) - size(x.Key))
	switch {
	case chosen:
		edge := paint("│", "dim")
		return edge + "\033[7m" + paint("  "+title+gap+x.Key+"  ", "title") + "\033[0m" + edge
	case p.mode == "theme":
		return menuLine(p.themeRow(x.Title, inner), inner, inner)
	case x.Off != "":
		return menuLine(paint(" "+title+gap+x.Key+" ", "dim"), inner, inner)
	}
	return menuLine(" "+title+gap+paint(x.Key, "dim")+" ", inner, inner)
}

// themeRow shows a theme's name and its colours.
func (p *Pane) themeRow(name string, inner int) string {
	look, _ := p.config.Themes.look(name, p.isDark(), 0)
	dots, mark := []string{}, ""
	for _, role := range []string{"accent", "good", "warn", "bad"} {
		dot := "●"
		if code, _ := sgr(look[role], false); code != "" {
			dot = "\033[" + code + "m●\033[0m"
		}
		dots = append(dots, dot)
	}
	if name == p.before {
		mark = "in use"
	}
	title := short(name, inner-18)
	return " " + title + spaces(inner-9-size(title)-size(mark)) + paint(mark, "dim") + " " + strings.Join(dots, " ")
}

// menuDetail is the part below the rows: a line, then what the chosen one does or why it can't be used.
func (p *Pane) menuDetail(rows []Row, at, inner, height int) []string {
	if p.mode != "panel" || height < 14 {
		return nil
	}
	text, tone := []string{}, "dim"
	if len(rows) > 0 {
		if rows[at].Off != "" {
			tone = "warn"
		}
		text = fold(or(rows[at].Off, rows[at].Detail), inner)
	}
	text = append(text, "", "")[:2] // so the box doesn't jump
	lines := []string{paint("├"+strings.Repeat("─", inner+2)+"┤", "dim")}
	for _, l := range text {
		lines = append(lines, menuLine(paint(l, tone), size(l), inner))
	}
	return lines
}
