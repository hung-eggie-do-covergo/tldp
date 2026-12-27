package pane

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/config"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// --- what the human can do

func arg(args map[string]any, name string) string {
	s, _ := args[name].(string)
	return s
}

func (p *Pane) do(action string, args map[string]any) {
	number := p.Config.Runs[action]
	if n, ok := strings.CutPrefix(action, "lua:"); ok {
		number, _ = strconv.Atoi(n)
	}
	move, isTab := ui.TabKeys[action]
	scroll, isScroll := ui.Scrolls[action]
	about, isStep := stepKeys[action]
	if p.member != "" && p.onMember(action) {
		return
	}
	if p.D == store.Root && p.member == "" && ofOne[action] {
		p.say(p.unavailable(action), 6)
		return
	}
	switch {
	case p.past && action == "step_tick": // enter
		p.openPast()
	case number > 0:
		p.runLua(number, args)
	case isStep:
		p.ask(about)
	case isTab:
		p.switchTab(move, strings.HasPrefix(action, "tab_"))
	case isScroll:
		p.view.Scroll = max(0, min(p.view.Scroll+scroll, p.view.Most))
	default:
		p.doNamed(action, args)
	}
}

func (p *Pane) doNamed(action string, args map[string]any) {
	switch action {
	case "note":
		if text := arg(args, "text"); text != "" {
			p.send(text)
		} else {
			p.enter("note")
		}
	case "next_step":
		p.choose(1)
	case "previous_step":
		p.choose(-1)
	case "panel":
		p.enter("panel")
	case "agents":
		if p.enter("agents"); len(p.agentRows()) == 0 {
			p.enter("")
			p.say("no delegated agents: the agent that leads runs tldp team "+p.name+" add NAME", 8)
		}
	case "agent":
		p.goTo(arg(args, "name"))
	case "lead":
		p.goTo(p.lead)
	case "back":
		p.show(p.home)
	case "refresh":
		hurry(p.again)
	case "done":
		p.openPast()
	case "past":
		p.unchoose()
		p.view.Tab, p.view.Scroll, p.view.All = arg(args, "name"), 0, true
	case "reload":
		p.configure()
		if p.Config.Error == "" {
			p.say("reloaded", 6)
		}
	case "quit":
		p.Over = true
	case "open":
		p.browse(arg(args, "url"))
	case "step_open":
		if link := p.toOpen(); link.URL != "" {
			p.browse(link.URL)
		} else if p.asksIn(p.step) {
			p.openBrowser()
		} else {
			p.say("no link or file to open there", 6)
		}
	case "clear_done":
		p.clearDone()
	case "browser", "browser_page":
		p.openBrowser()
	case "browser_close":
		p.closeBrowser()
	case "browser_small":
		p.page.Small = !p.page.Small
	case "browser_done", "browser_no":
		p.answerBrowser(action == "browser_done")
	case "scratch":
		p.toggleScratch()
	case "scratch_edit":
		p.editScratch()
	case "accept_done":
		p.accept()
	case "convert":
		p.convert()
	case "upgrade":
		p.lend("upgrade")
	case "theme":
		p.useTheme(arg(args, "name"))
	case "look":
		p.useLook(arg(args, "name"))
	case "go", "poke", "review":
		p.doWithAgent(action)
	}
}

func (p *Pane) browse(url string) {
	if err := ui.Browse(url); err != nil {
		p.say("not opened: "+err.Error(), 10)
	}
}

// lend gives the terminal to one of our own commands, and then says what came of it.
func (p *Pane) lend(command ...string) {
	p.Lent, p.Back = cli.OwnCommand(command...), func(said string) { p.say(said, 6) }
}

func (p *Pane) doWithAgent(action string) {
	at := mux.AgentAt(p.D)
	if at == nil {
		p.say("no agent linked: run tldp link in its terminal", 6)
		return
	}
	switch action {
	case "go":
		p.say(mux.GoTo(at), 6)
	case "review":
		p.lend("review", p.name)
	case "poke":
		if p.facts.Heard {
			p.say("the agent is listening, a note wakes it", 6)
			return
		}
		state := "gone"
		if p.who != nil {
			state = p.who.State
		}
		p.say(mux.Poke(at, state, p.name), 6)
	}
}

// switchTab goes to a tab by its place in the bar, or by so many from this one.
func (p *Pane) switchTab(to int, byPlace bool) {
	all := len(p.view.Tabs)
	if all == 0 {
		return
	}
	if !byPlace {
		to = (slices.Index(p.view.Tabs, p.view.Tab) + to + all) % all
	}
	if to < all {
		p.unchoose()
		p.view.Tab, p.view.Scroll, p.view.All = p.view.Tabs[to], 0, false
	}
}

func (p *Pane) useTheme(name string) {
	switch {
	case name == "":
		p.enter("theme")
	case !slices.Contains(p.Config.Themes.Names, name):
		p.say(fmt.Sprintf("no theme '%s'", name), 6)
	default:
		p.preview(name)
		if name != p.Config.Set.Theme {
			p.say(fmt.Sprintf(`%s; keep it with tldp.set{ theme = "%s" }`, name, name), 6)
		}
	}
}

func (p *Pane) useLook(name string) {
	switch {
	case name == "":
		p.enter("look")
	case !slices.Contains(config.Looks, name):
		p.say(fmt.Sprintf("no look '%s'", name), 6)
	default:
		p.Config.Set.Look = name
		p.Recolour()
		p.say(fmt.Sprintf(`%s; keep it with tldp.set{ look = "%s" }`, name, name), 6)
	}
}

// runLua calls a function of init.lua with what it may want to know.
func (p *Pane) runLua(number int, args map[string]any) {
	facts := map[string]any{"name": p.name, "dir": p.D, "cwd": "", "agent": "", "state": "", "listening": p.facts.Heard}
	if at := mux.AgentAt(p.D); at != nil {
		facts["cwd"] = at.Cwd
	}
	if p.who != nil {
		facts["agent"], facts["state"] = p.who.Name, p.who.State
	}
	config := p.Config
	go proc.Guard(func() { p.callLua(config, number, facts, args) })
}

func (p *Pane) callLua(config *config.Config, number int, about, args map[string]any) {
	todo, err := config.Call(number, about, args)
	p.Mu.Lock()
	defer p.Mu.Unlock()
	if err != nil {
		p.say(err.Error(), 15)
	}
	for _, x := range todo {
		switch {
		case x.Op == "say":
			p.say(x.Text, 6)
		case x.Op == "note":
			p.send(x.Text)
		case p.Config.Known(x.Text):
			p.do(x.Text, x.Args)
		default:
			p.say(fmt.Sprintf("no action '%s'", x.Text), 6)
		}
	}
}

func (p *Pane) send(text string) {
	if p.D == store.Root { // asked for by init.lua
		p.say(p.unavailable("note"), 6)
		return
	}
	heard, err := store.Deliver(p.D, store.UserName("human"), text)
	if err != nil {
		p.say("the note was not saved: "+err.Error(), 15)
		return
	}
	p.facts.Heard = heard
	p.facts.Unread++
	said := "saved, but the agent isn't listening"
	if p.facts.Heard {
		said = "sent, the agent is waking up"
	} else if key := p.Config.KeyOf("poke"); p.who != nil && key != "" {
		said += ": " + key + " pokes it"
	}
	p.say(said, 6)
}

func startsWith(keys, seq []string) bool {
	return len(keys) >= len(seq) && slices.Equal(keys[:len(seq)], seq)
}
