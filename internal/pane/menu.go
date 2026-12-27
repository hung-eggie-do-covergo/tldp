package pane

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/browser"
	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/config"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/team"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// write handles a key while a text or a menu is open.
func (p *Pane) write(k ui.Key, pasted bool) {
	var found []Row
	if !p.typing() {
		found = p.choices()
	}
	last := len(found) - 1
	at := min(p.pick, last)
	switch k.Name {
	case "esc":
		if p.trying() {
			p.preview(p.before)
		}
		p.enter("")
	case "backspace":
		p.text, p.pick = str.First(p.text, str.Size(p.text)-1), 0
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
	case "tab":
		if p.mode == "agents" {
			if last >= 0 && !pasted {
				p.show(found[at].Title)
			}
			break
		}
		if p.mode == "after" || p.mode == "before" {
			if !pasted {
				what, text := p.mode, p.text
				p.enter("")
				p.addApproved(what, text)
			}
			break
		}
		fallthrough
	default:
		if to, moves := moveIn(k.Name, at, last); moves && last >= 0 {
			p.pick = to
		} else if k.Char != "" {
			p.text, p.pick = p.text+k.Char, 0
		}
	}
	if p.trying() {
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
		team.Tell(p.D, "I sent it this note: "+text)
	}
}

func (p *Pane) runRow(x Row) {
	if x.Off != "" {
		p.say(x.Off, 6)
	} else {
		p.do(x.Action, x.Args)
	}
}

// trying says whether the list is one that shows each choice on the pane itself.
func (p *Pane) trying() bool { return p.mode == "theme" || p.mode == "look" }

func (p *Pane) preview(name string) {
	if p.mode == "look" {
		p.Config.Set.Look = name
	} else {
		p.Theme = name
	}
	p.Recolour()
}

// ofOne are the actions on one agent, which mean nothing where all are shown.
var ofOne = map[string]bool{"note": true, "review": true, "go": true, "poke": true, "clear_done": true, "accept_done": true, "convert": true, "scratch": true, "browser": true, "browser_small": true, "browser_close": true, "browser_done": true, "browser_no": true, "scratch_edit": true}

// unavailable says why an action can't run now, or "".
func (p *Pane) unavailable(action string) string {
	switch {
	case p.D == store.Root && p.member == "" && ofOne[action]:
		return "Choose an agent first, with ↑ ↓ or a click."
	case strings.HasPrefix(action, "browser") && p.inRex() == "":
		return "Only in Rex, for an agent that is linked."
	case action == "browser" && !browser.Installed():
		return "rex-browser isn't installed: see its page on GitHub."
	case action == "convert" && status.Kept(p.D):
		return "tldp keeps these steps already."
	case action != "go" && action != "poke" && action != "review":
		return ""
	case p.who == nil:
		return "No agent is linked: run tldp link in its terminal."
	case action != "review" && p.who.State == "gone":
		return "The agent's terminal is gone."
	case action == "poke" && p.facts.Heard:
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
	switch p.mode {
	case "theme":
		rows = p.themeRows
	case "look":
		rows = p.lookRows
	case "agents":
		rows = p.agentRows
	case "past":
		rows = p.pastRows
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
	for _, t := range p.Config.Themes.Names {
		rows = append(rows, Row{Group: "Themes", Title: t, Action: "theme", Args: map[string]any{"name": t}})
	}
	return
}

func (p *Pane) lookRows() (rows []Row) {
	for _, name := range config.Looks {
		key := ""
		if name == p.before {
			key = "in use"
		}
		rows = append(rows, Row{Group: "Looks", Title: name, Key: key, Action: "look", Args: map[string]any{"name": name}})
	}
	return
}

// pastRows lists the sections with finished steps, those that are over first.
func (p *Pane) pastRows() (rows []Row) {
	doc, _ := status.CutLogs(p.status)
	going := []Row{}
	for _, s := range status.Sections(doc) {
		texts := []string{}
		for i := range s.Lines {
			if x := status.StepAt(s.Lines, i); x != nil && (x.Done() || x.Said()) {
				texts = append(texts, x.Text)
			}
		}
		_, _, all := status.Marks(s.Lines)
		x := Row{"Finished", s.Name, fmt.Sprintf("%d/%d", len(texts), all), "past", map[string]any{"name": s.Name}, strings.Join(texts, str.Sep), ""}
		if s.Finished() {
			rows = append(rows, x)
		} else if len(texts) > 0 {
			x.Group = "Still going"
			going = append(going, x)
		}
	}
	return append(rows, going...)
}

// openPast shows that list, on the section that was open.
func (p *Pane) openPast() {
	p.enter("past")
	rows := p.pastRows()
	if len(rows) == 0 {
		p.enter("")
		p.say("nothing is finished yet", 6)
	} else if p.view.All {
		p.pick = max(0, slices.IndexFunc(rows, func(x Row) bool { return x.Title == p.view.Tab }))
		p.view = View{}
	}
}

func (p *Pane) actionRows() (rows []Row) {
	for _, a := range p.Config.Actions {
		if a.Name != "panel" && (a.Group != "Step" || p.step != nil) && (a.Group != "Browser" || p.inRex() != "") {
			rows = append(rows, Row{a.Group, a.Title, p.Config.KeyOf(a.Name), a.Name, nil, a.Detail, p.unavailable(a.Name)})
		}
	}
	for _, e := range p.live {
		if ref := checks.PROf(e.Cmd); ref != "" {
			rows = append(rows, Row{Group: "Pull requests", Title: "Open " + e.Label, Action: "open", Args: map[string]any{"url": prURL(ref)}, Detail: e.Extra})
		}
	}
	groups := []string{"Step", "Agent", "Browser", "Pull requests", "Yours", "Pane"}
	slices.SortStableFunc(rows, func(a, b Row) int { return slices.Index(groups, a.Group) - slices.Index(groups, b.Group) })
	return
}

// coverWithMenu puts the menu or the theme list over the top height lines.
func (p *Pane) coverWithMenu(lines []string, n, height int) {
	box, wide := p.menu(n, height)
	top := (height - len(box)) / 3
	if p.trying() { // sits low, so the cards above it show the preview
		top = height - len(box)
	}
	top = max(0, top)
	bare := strings.NewReplacer("╭", " ", "╮", " ", "╰", " ", "╯", " ", "├", " ", "┤", " ", "│", " ", "─", " ")
	for i, l := range box[:min(len(box), len(lines)-top)] {
		if !strings.Contains(l, ui.ZoneMark) {
			l = ui.Clickable("none", l) // a click between the rows must not close the box
		}
		if !ui.Plain() {
			l = ui.On(bare.Replace(l), wide, ui.Cap)
		}
		lines[top+i] = str.Spaces((n-wide)/2) + l
	}
}

// menuLine is a line of the box, with text that is used characters wide.
func menuLine(text string, used, inner int) string {
	edge := ui.Paint("│", "dim")
	return edge + " " + text + str.Spaces(inner-used) + " " + edge
}

// menu is the box for the menu and the theme list, and how wide it is.
func (p *Pane) menu(n, height int) ([]string, int) {
	wide, rows := min(n, 68), p.choices()
	inner, at := wide-4, max(0, min(p.pick, len(rows)-1))
	name := " Menu "
	if p.mode == "theme" {
		name = " Themes "
	} else if p.mode == "look" {
		name = " Looks "
	} else if p.mode == "agents" {
		name = " Agents "
	} else if p.mode == "past" {
		name = " Finished work "
	}
	out := []string{ui.Paint("╭─", "dim") + ui.Paint(name, "title") + ui.Paint(strings.Repeat("─", wide-3-str.Size(name))+"╮", "dim")}
	if typed := str.Last(p.text, inner-3); typed != "" {
		out = append(out, menuLine(ui.Paint("› ", "accent")+typed+ui.Paint("▏", "accent"), 3+str.Size(typed), inner))
	} else {
		out = append(out, menuLine(ui.Paint("› ", "accent")+ui.Paint("▏", "accent")+ui.Paint("type to search", "dim"), 17, inner))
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
	return append(out, ui.Paint("╰"+strings.Repeat("─", wide-2)+"╯", "dim")), wide
}

// menuRows draws the rows with their group headings, and says on which line the chosen one is.
func (p *Pane) menuRows(rows []Row, at, inner int) (listed []string, chosen int) {
	if len(rows) == 0 {
		return []string{menuLine(ui.Paint("nothing matches", "dim"), 15, inner)}, 0
	}
	empty := menuLine("", 0, inner)
	grouped := p.mode == "panel" || p.mode == "past"
	if !grouped {
		listed = append(listed, empty)
	}
	for i, x := range rows {
		if grouped && (i == 0 || rows[i-1].Group != x.Group) {
			listed = append(listed, empty, menuLine(ui.Paint(x.Group, "accent"), str.Size(x.Group), inner))
		}
		if i == at {
			chosen = len(listed)
		}
		listed = append(listed, ui.Clickable(fmt.Sprint("row:", i), p.menuRow(x, i == at, inner)))
	}
	return
}

func (p *Pane) menuRow(x Row, chosen bool, inner int) string {
	title := str.Short(x.Title, inner-str.Size(x.Key)-3)
	gap := str.Spaces(inner - 2 - str.Size(title) - str.Size(x.Key))
	switch {
	case chosen:
		edge := ui.Paint("│", "dim")
		return edge + "\033[7m" + ui.Paint("  "+title+gap+x.Key+"  ", "title") + "\033[0m" + edge
	case p.mode == "theme":
		return menuLine(p.themeRow(x.Title, inner), inner, inner)
	case x.Off != "":
		return menuLine(ui.Paint(" "+title+gap+x.Key+" ", "dim"), inner, inner)
	}
	return menuLine(" "+title+gap+ui.Paint(x.Key, "dim")+" ", inner, inner)
}

// themeRow shows a theme's name and its colours.
func (p *Pane) themeRow(name string, inner int) string {
	look, _ := p.Config.Themes.Look(name, p.IsDark(), 0)
	dots, mark := []string{}, ""
	for _, role := range []string{"accent", "good", "warn", "bad"} {
		dot := "●"
		if code, _ := ui.Sgr(look[role], false); code != "" {
			dot = "\033[" + code + "m●\033[0m"
		}
		dots = append(dots, dot)
	}
	if name == p.before {
		mark = "in use"
	}
	title := str.Short(name, inner-18)
	return " " + title + str.Spaces(inner-9-str.Size(title)-str.Size(mark)) + ui.Paint(mark, "dim") + " " + strings.Join(dots, " ")
}

// menuDetail is the part below the rows: a line, then what the chosen one does or why it can't be used.
func (p *Pane) menuDetail(rows []Row, at, inner, height int) []string {
	if p.trying() || height < 14 {
		return nil
	}
	text, tone := []string{}, "dim"
	if len(rows) > 0 {
		if rows[at].Off != "" {
			tone = "warn"
		}
		text = str.Fold(str.Or(rows[at].Off, rows[at].Detail), inner)
	}
	text = append(text, "", "")[:2] // so the box doesn't jump
	lines := []string{ui.Paint("├"+strings.Repeat("─", inner+2)+"┤", "dim")}
	for _, l := range text {
		lines = append(lines, menuLine(ui.Paint(l, tone), str.Size(l), inner))
	}
	return lines
}
