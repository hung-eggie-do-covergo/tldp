package pane

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/team"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// Everyone is the name of the view of all agents, whose folder is the one that holds them all.
const Everyone = "."

func shownName(name string) string {
	if name == Everyone {
		return "all agents"
	}
	return name
}

const members = 1 << 20 // from here on, what can be chosen is an agent and not a line of STATUS.md

// teamLines draws a row for each agent this one leads.
func (f Frame) teamLines() (body []string) {
	if len(f.Team) == 0 {
		return
	}
	finished, pad, count := 0, 0, 0
	for _, m := range f.Team {
		if strings.HasPrefix(m.State(), "finished") {
			finished++
		}
		pad, count = max(pad, str.Size(m.Name)), max(count, str.Size(fmt.Sprintf("%d/%d", m.Done, m.All)))
	}
	pad = min(pad, f.Width/3)
	body = []string{"", heading("Agents", finished, 0, len(f.Team), f.Width, f.Known)}
	for i, m := range f.Team {
		icon, tone, text, style := "○", "dim", m.State(), "dim"
		switch word, _, _ := strings.Cut(text, " "); word {
		case "working":
			icon, tone, style, text = f.spin, "warn", "text", str.Or(m.Doing, str.Or(m.Who.Msg, "working"))
		case "asks", "waits":
			icon, tone, style, text = "●", "warn", "warn", strings.Replace(strings.Replace(text, "asks the user something", "asks you something", 1), "waits for the user", "needs you", 1)
			if m.Who.Guess {
				text = "seems to ask you something"
			}
		case "finished":
			icon, tone, text = "✓", "good", "finished"
		case "waiting":
			icon, text = "◎", str.Or(m.Doing, "waiting")
		case "exited":
			if icon, tone = "✗", "dim"; m.All > 0 {
				tone, style = "bad", "bad"
			}
		case "stopped":
			icon, tone, style = "●", "warn", "warn"
		}
		if len(m.Yours) > 0 && icon == f.spin { // it goes on with something else meanwhile
			text, style = "needs you: "+m.Yours[0], "warn"
		} else if len(m.Yours) > 0 && icon == "✓" { // its own steps are done, yours aren't
			icon, tone, text, style = "●", "warn", "needs you: "+m.Yours[0], "warn"
		}
		if len(m.Broken) > 0 && style != "warn" {
			text, style = "broken: "+strings.Join(m.Broken, ", "), "bad"
		}
		if m.Unread {
			text = "unread note" + str.Sep + text
		}
		steps := ""
		if m.All > 0 {
			steps = fmt.Sprintf("%d/%d", m.Done, m.All)
		}
		room := f.Width - pad - count - 6
		mark := ""
		if len(m.Yours) > 0 || m.Who != nil && m.Who.State == "blocked" {
			mark = yoursMark
		}
		row := mark + ui.Paint(icon, tone) + " " + ui.Paint(str.Padded(str.Short(m.Name, pad), pad), "title") + "  " + ui.Paint(str.Padded(steps, count), "dim")
		if room > 3 {
			row += "  " + ui.Paint(str.Short(str.Clean(text), room), style)
		}
		body = append(body, ui.Clickable(fmt.Sprint("step:", members+i), row))
		if about := str.Or(m.About, m.Title); f.Everyone && about != m.Name {
			body = append(body, ui.Clickable(fmt.Sprint("step:", members+i), mark+"  "+ui.Paint(str.Short(about, f.Width-2), "dim")))
		}
	}
	return
}

// wants gives what the delegated agents need from the human, for the Now tab.
func (f Frame) wants() (lines []string) {
	for _, m := range f.Team {
		for _, y := range m.Yours {
			lines = append(lines, "- "+m.Name+": "+y+" (you)")
		}
		if m.Who != nil && m.Who.State == "blocked" {
			lines = append(lines, "- "+m.Name+" asks something (you)")
		}
	}
	return
}

// member is the place in the list of the chosen agent, or -1.
func (p *Pane) memberAt() int {
	return slices.IndexFunc(p.team, func(m team.Member) bool { return m.Name == p.member })
}

// show puts another agent's pane here, as if it were its own. esc goes back.
func (p *Pane) show(name string) {
	if name == p.name || name != Everyone && !store.Exists(filepath.Join(store.Dir(name), "STATUS.md")) {
		return
	}
	if p.home == "" {
		p.home, p.homeLive, p.homeWho, p.homeTeam = p.name, p.live, p.who, p.team
	}
	p.name, p.D, p.unclear = name, store.Dir(name), nil
	p.lead = team.Lead(p.D)
	p.live, p.who, p.jobs, p.asked, p.team, p.status = nil, nil, nil, nil, nil, nil
	p.page = Browser{Small: p.page.Small}
	p.unchoose()
	if name == p.home { // as it was, until the next look
		p.home, p.live, p.who, p.team = "", p.homeLive, p.homeWho, p.homeTeam
	}
	p.view = View{}
	p.enter("")
	p.reread()
	p.look()
	hurry(p.again)
	hurry(p.lookNow)
}

// hurry ends a wait for the next round.
func hurry(now chan bool) {
	select {
	case now <- true:
	default:
	}
}

func (p *Pane) goTo(name string) {
	at := mux.AgentAt(store.Dir(name))
	if at == nil {
		p.say(name+" has no terminal yet: it links itself when it runs tldp wait", 6)
		return
	}
	p.say(mux.GoTo(at), 6)
}

// onMember runs an action on the chosen agent. false: it isn't one for an agent.
func (p *Pane) onMember(action string) bool {
	switch action {
	case "step_tick":
		p.show(p.member)
	case "go":
		p.goTo(p.member)
	case "note", "review":
		p.show(p.member)
		p.doNamed(action, nil)
	default:
		return false
	}
	return true
}

// agentRows lists the lead, and the agents it leads, for the finder.
func (p *Pane) agentRows() (rows []Row) {
	base := str.Or(p.lead, p.name)
	names := append([]string{base}, team.Names(store.Dir(base))...)
	if base != p.name {
		names = append(names, team.Names(p.D)...)
	}
	for i, name := range names {
		if name == p.name {
			continue
		}
		doc := status.Read(store.Dir(name))
		done, said, all := status.Marks(doc)
		detail := status.Title(doc, "")
		if i == 0 {
			detail = "Leads. " + detail
		}
		count := ""
		if all > 0 {
			count = fmt.Sprintf("%d/%d", done+said, all)
		}
		rows = append(rows, Row{Group: "Agents", Title: name, Key: count, Action: "agent", Args: map[string]any{"name": name}, Detail: detail})
	}
	return
}
