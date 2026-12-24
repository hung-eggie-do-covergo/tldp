package pane

import (
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func (p *Pane) Clickable(does string) bool {
	menu := p.mode == "panel" || p.mode == "theme" || p.mode == "agents"
	return ui.Always(does) || p.mode == "" || p.mode == "ask" && strings.HasPrefix(does, "ask:") || menu && strings.HasPrefix(does, "row:")
}

func (p *Pane) Pointed(e ui.Mouse) {
	row, tab, step := e.Number("row"), e.Number("tab"), e.Number("step")
	answer := e.Number("ask")
	action, does := strings.CutPrefix(e.Does, "do:")
	switch {
	case p.mode == "panel" || p.mode == "theme" || p.mode == "agents":
		switch {
		case e.Kind == "wheel" && e.By < 0:
			p.write(ui.Key{Name: "up"}, false)
		case e.Kind == "wheel":
			p.write(ui.Key{Name: "down"}, false)
		case e.Kind != "click" || e.Does == "none":
		case row < 0:
			p.write(ui.Key{Name: "esc"}, false)
		case p.mode == "theme" && row != p.pick: // shows it; a second click keeps it
			if found := p.choices(); row < len(found) {
				p.pick = row
				p.preview(arg(found[row].Args, "name"))
			}
		default:
			p.pick = row
			p.write(ui.Key{Name: "enter"}, false)
		}
	case e.Kind == "click" && answer >= 0 && p.asked != nil && !p.typing():
		again := p.mode == "ask" && p.pick == answer
		if p.enter("ask"); again {
			p.pick = answer
			p.answer()
		} else {
			p.pick = answer
		}
	case e.Kind == "wheel":
		p.view.Scroll = max(0, min(p.view.Scroll+e.By, p.view.Most))
	case e.Kind != "click" || p.mode != "":
	case tab >= 0 && tab < len(p.view.Tabs):
		p.view.Tab, p.view.Scroll, p.step, p.member = p.view.Tabs[tab], 0, nil, ""
	case does:
		p.do(action, nil)
	case step >= members:
		if step -= members; step < len(p.team) {
			p.show(p.team[step].Name)
		}
	case step >= 0:
		p.member = ""
		again := p.step != nil && p.step.At == step
		if p.step = status.StepAt(p.status, step); again || e.X < 2 { // the box itself, or a second click
			p.ask("tick")
		}
	default:
		p.step, p.member = nil, ""
	}
}
