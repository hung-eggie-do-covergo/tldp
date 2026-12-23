package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const long = 60 // seconds of work after which the agent stopping is worth a notification

var every, tick = 60 * time.Second, 5 * time.Second

// Pane is the pane on screen: it polls in the background, draws, and turns keys into actions.
type Pane struct {
	Screen
	name, d   string
	live      []*Entry
	busy      bool
	again     chan bool
	who       *Who
	heard     bool
	blind     bool // checks can change without the agent hearing of it
	status    []string
	step      *Step  // the one the human is on
	mode      string // "", note, panel, theme, or what is said about the step
	text      string
	pick      int
	seq       []string // keys of a half-typed sequence
	before    string   // the theme to go back to
	said      string
	saidUntil time.Time
	view      View
	lastAlert map[string]time.Time
	busySince time.Time
	jobs      []Job
	asked     *Ask // what the agent waits for the human to answer
}

func newPane(name string) *Pane {
	p := &Pane{name: name, d: folder(name, true), again: make(chan bool, 1), lastAlert: map[string]time.Time{}}
	p.page = p
	p.configure()
	return p
}

func (p *Pane) configure() {
	if p.config != nil {
		p.config.stop()
	}
	dark, known := p.dark, p.config != nil
	p.setUp(newConfig(""))
	if known {
		p.dark = dark
		p.recolour()
	}
	if p.config.Error != "" {
		p.say(p.config.Error, 30)
	}
}

func (p *Pane) say(text string, seconds int) {
	p.said, p.saidUntil = clean(text), time.Now().Add(time.Duration(seconds)*time.Second)
}

// notify pokes the human, unless they are looking at this pane or were told the same moments ago.
func (p *Pane) notify(text string) {
	if text == "" || !p.config.Set.Notify || p.focused || time.Since(p.lastAlert[text]) < 30*time.Second {
		return
	}
	p.lastAlert[text] = time.Now()
	p.alerts = append(p.alerts, alert(here(), p.name, text)) // printed by the drawing loop, so it can't split a frame
}

func (p *Pane) agentChanged(old, new *Who) {
	if new.State == "working" && p.busySince.IsZero() {
		p.busySince = time.Now()
	}
	if old == nil || old.State == new.State {
		return
	}
	switch new.State {
	case "blocked":
		p.notify("the agent needs your answer")
	case "gone":
		p.notify("the agent has exited")
	case "idle": // not after every short turn: you are probably still there
		if !p.busySince.IsZero() && time.Since(p.busySince) >= long*time.Second {
			p.notify("the agent has stopped working")
		}
	}
	if new.State == "idle" || new.State == "gone" {
		p.busySince = time.Time{}
	}
}

// took works out the new entries from a round of results.
func (p *Pane) took(results []Result) {
	old, at := map[string]*Entry{}, now()
	for _, e := range p.live {
		old[e.Label] = e
	}
	p.live = nil
	for _, r := range results {
		was := old[r.Label]
		e := settle(was, r)
		if was != nil && was.Cmd == r.Cmd {
			if news := alertNews(was, e); news != "" {
				p.notify(r.Label + ": " + news)
			}
			e.Since, e.Moved = was.Since, was.Moved
			if was.Val != nil && *was.Val != e.val() {
				e.Since, e.Moved = at, map[string]bool{}
				for _, x := range without(strings.Split(e.val(), sep), strings.Split(*was.Val, sep)) {
					e.Moved[x] = true
				}
			}
		}
		p.live = append(p.live, e)
	}
}

func (p *Pane) poll() {
	for {
		p.mu.Lock()
		p.busy = true
		p.mu.Unlock()
		results := runChecks(p.d)
		p.mu.Lock()
		p.took(results)
		p.busy = false
		p.mu.Unlock()
		select {
		case <-p.again:
		case <-time.After(every):
		}
	}
}

func (p *Pane) watch() {
	plan := &Schedule{}
	for ; ; time.Sleep(tick) {
		var who *Who
		var jobs []Job
		var asked *Ask
		p.mu.Lock()
		old := p.who
		p.mu.Unlock()
		if at := agentAt(p.d); at != nil {
			if at.Mux != "" {
				who = at.agent(old)
				who.New = who.State == "gone" && at.Session == "" && (old == nil || old.New)
				if who.State == "blocked" {
					asked = asks(at)
				}
			}
			jobs = stillPlanned(plan.read(at.Session, time.Now()), who, time.Now())
		}
		p.mu.Lock()
		p.who, p.jobs, p.asked = who, jobs, asked
		if p.mode == "ask" && asked == nil {
			p.enter("")
		}
		if who != nil {
			p.agentChanged(old, who)
		}
		p.mu.Unlock()
	}
}

// --- what the human can do

func arg(args map[string]any, name string) string {
	s, _ := args[name].(string)
	return s
}

func (p *Pane) do(action string, args map[string]any) {
	at, number := agentAt(p.d), p.config.runs[action]
	if at != nil && at.Mux == "" {
		at = nil
	}
	if n, ok := strings.CutPrefix(action, "lua:"); ok {
		number, _ = strconv.Atoi(n)
	}
	move, isTab := tabKeys[action]
	scroll, isScroll := scrolls[action]
	about, isStep := stepKeys[action]
	switch {
	case number > 0:
		facts := map[string]any{"name": p.name, "dir": p.d, "cwd": "", "agent": "", "state": "", "listening": p.heard}
		if at != nil {
			facts["cwd"] = at.Cwd
		}
		if p.who != nil {
			facts["agent"], facts["state"] = p.who.Name, p.who.State
		}
		config := p.config
		go guard(func() { p.callLua(config, number, facts, args) })
	case action == "note":
		if text := arg(args, "text"); text != "" {
			p.send(text)
		} else {
			p.enter("note")
		}
	case isStep:
		p.ask(about)
	case action == "next_step":
		p.choose(1)
	case action == "previous_step":
		p.choose(-1)
	case action == "panel":
		p.enter("panel")
	case action == "refresh":
		select {
		case p.again <- true:
		default:
		}
	case isTab:
		if len(p.view.Tabs) == 0 {
			return
		}
		if !strings.HasPrefix(action, "tab_") {
			move = (slices.Index(p.view.Tabs, p.view.Tab) + move + len(p.view.Tabs)) % len(p.view.Tabs)
		}
		if move < len(p.view.Tabs) {
			p.view.Tab, p.view.Scroll, p.step = p.view.Tabs[move], 0, nil
		}
	case isScroll:
		p.view.Scroll = max(0, min(p.view.Scroll+scroll, p.view.Most))
	case action == "done":
		p.view.All = !p.view.All
	case action == "reload":
		p.configure()
		if p.config.Error == "" {
			p.say("reloaded", 6)
		}
	case action == "quit":
		p.over = true
	case action == "open":
		if err := browse(arg(args, "url")); err != nil {
			p.say("could not open the browser: "+err.Error(), 6)
		}
	case action == "theme":
		name := arg(args, "name")
		if name == "" {
			p.enter("theme")
			return
		}
		if slices.Index(p.config.Themes.Names, name) < 0 {
			p.say(fmt.Sprintf("no theme '%s'", name), 6)
			return
		}
		p.preview(name)
		if name != p.config.Set.Theme {
			p.say(fmt.Sprintf(`%s; keep it with tldp.set{ theme = "%s" }`, name, name), 6)
		}
	case at == nil:
		p.say("no agent linked: run tldp link in its terminal", 6)
	case action == "go":
		p.say(goTo(at), 6)
	case action == "poke":
		if p.heard {
			p.say("the agent is listening, a note wakes it", 6)
			return
		}
		state := "gone"
		if p.who != nil {
			state = p.who.State
		}
		p.say(poke(at, state, p.name), 6)
	case action == "review":
		p.lent, p.back = ownCommand("review", p.name), func(said string) { p.say(said, 6) }
	}
}

// browse opens a page in the human's browser.
var browse = func(url string) error {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	cmd := exec.Command(opener, url)
	err := cmd.Start()
	if err == nil {
		go cmd.Wait()
	}
	return err
}

func (p *Pane) callLua(config *Config, number int, about, args map[string]any) {
	todo, err := config.call(number, about, args)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		p.say(err.Error(), 15)
	}
	for _, x := range todo {
		switch {
		case x.Op == "say":
			p.say(x.Text, 6)
		case x.Op == "note":
			p.send(x.Text)
		case p.config.known(x.Text):
			p.do(x.Text, x.Args)
		default:
			p.say(fmt.Sprintf("no action '%s'", x.Text), 6)
		}
	}
}

func (p *Pane) send(text string) {
	heard, err := deliver(p.d, userName("human"), text)
	if err != nil {
		p.say("the note was not saved: "+err.Error(), 15)
		return
	}
	p.heard = heard
	said := "saved, but the agent isn't listening"
	if p.heard {
		said = "sent, the agent is waking up"
	} else if key := p.config.keyOf("poke"); p.who != nil && key != "" {
		said += ": " + key + " pokes it"
	}
	p.say(said, 6)
}

// --- keys

func (p *Pane) enter(mode string) {
	p.mode, p.text, p.pick, p.seq = mode, "", 0, nil
	if mode == "theme" {
		p.before, p.pick = p.theme, slices.Index(p.config.Themes.Names, p.theme)
	}
}

func (p *Pane) typed(keys []Key) {
	for i, k := range keys {
		if p.mode == "ask" && p.asked != nil {
			p.askKey(k)
		} else if p.mode != "" {
			p.write(k, i < len(keys)-1)
		} else {
			p.press(k.Name)
		}
	}
}

func startsWith(keys, seq []string) bool {
	return len(keys) >= len(seq) && slices.Equal(keys[:len(seq)], seq)
}

func (p *Pane) press(key string) {
	if key == "esc" && len(p.seq) > 0 {
		p.seq = nil
		return
	}
	if key == "esc" && p.step != nil {
		p.step = nil
		return
	}
	seq := append(append([]string{}, p.seq...), key)
	p.seq = nil
	if b := p.config.binding(seq); b != nil {
		p.do(b.Action, b.Args)
		return
	}
	for _, b := range p.config.Keys {
		if startsWith(b.Keys, seq) {
			p.seq = seq
			return
		}
	}
}

func (p *Pane) write(k Key, pasted bool) {
	var found []Row
	if !p.typing() {
		found = p.choices()
	}
	at := min(p.pick, len(found)-1)
	switch {
	case k.Name == "esc":
		if p.mode == "theme" {
			p.preview(p.before)
		}
		p.enter("")
	case k.Name == "backspace":
		p.text, p.pick = first(p.text, size(p.text)-1), 0
	case k.Name == "ctrl+u":
		p.text, p.pick = "", 0
	case k.Name == "enter" && pasted:
		p.text += " " // a line break inside a paste must not send
	case k.Name == "enter":
		mode, text := p.mode, p.text
		typing := p.typing()
		if !typing && len(found) == 0 {
			return
		}
		p.enter("")
		if mode == "note" {
			if strings.TrimSpace(text) != "" {
				p.send(text)
			}
		} else if typing {
			p.tell(mode, text)
		} else if row := found[at]; row.Off != "" {
			p.say(row.Off, 6)
		} else {
			p.do(row.Action, row.Args)
		}
	case len(found) > 0 && slices.Contains([]string{"up", "ctrl+p", "shift+tab"}, k.Name):
		p.pick = (at - 1 + len(found)) % len(found)
	case len(found) > 0 && slices.Contains([]string{"down", "ctrl+n", "tab"}, k.Name):
		p.pick = (at + 1) % len(found)
	case len(found) > 0 && (k.Name == "home" || k.Name == "pageup"):
		p.pick = 0
	case len(found) > 0 && (k.Name == "end" || k.Name == "pagedown"):
		p.pick = len(found) - 1
	case k.Char != "":
		p.text, p.pick = p.text+k.Char, 0
	}
	if p.mode == "theme" {
		if found := p.choices(); len(found) > 0 {
			p.preview(arg(found[min(p.pick, len(found)-1)].Args, "name"))
		}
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
	rows := []Row{}
	if p.mode == "theme" {
		for _, t := range p.config.Themes.Names {
			rows = append(rows, Row{Group: "Themes", Title: t, Action: "theme", Args: map[string]any{"name": t}})
		}
	} else {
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
		sort.SliceStable(rows, func(i, j int) bool { return slices.Index(groups, rows[i].Group) < slices.Index(groups, rows[j].Group) })
	}
	words := strings.Fields(strings.ToLower(p.text))
next:
	for _, x := range rows {
		all := strings.ToLower(x.Group + " " + x.Title + " " + x.Detail)
		for _, w := range words {
			if !strings.Contains(all, w) {
				continue next
			}
		}
		found = append(found, x)
	}
	return
}

// --- drawing

// footer is the bar at the bottom: a rule, then keys, the note being written, or a half-typed key sequence.
func (p *Pane) footer(n, height int) (lines []string) {
	if height > 10 {
		lines = []string{rule(n)}
	}
	if p.mode == "note" {
		to := "the agent"
		if p.who != nil && p.who.Name != "" {
			to = p.who.Name
		}
		return append(inputBox("note to "+to, p.text, n, min(5, max(1, height-4))), bar([]Hint{{"enter", "send"}, {"esc", "cancel"}}, nil, n))
	}
	if p.typing() {
		return p.stepBox(n, min(5, max(1, height-4)))
	}
	if p.mode == "ask" {
		return append(lines, bar([]Hint{{"↑↓", "choose"}, {"enter", "answer"}, {"esc", "back"}}, nil, n))
	}
	if p.mode != "" {
		does := "run"
		if p.mode == "theme" {
			does = "keep it"
		}
		return append(lines, bar([]Hint{{"↑↓", "choose"}, {"enter", does}, {"esc", "back"}}, nil, n))
	}
	if len(p.seq) > 0 {
		after, wide := []Hint{}, 0
		for _, b := range p.config.Keys {
			if startsWith(b.Keys, p.seq) {
				h := Hint{strings.Join(b.Keys[len(p.seq):], " "), p.config.title(b.Action, "your function")}
				after, wide = append(after, h), max(wide, size(h.Key))
			}
		}
		for i, h := range after {
			if i < max(1, height-5) {
				lines = append(lines, zone("key:"+h.Key, "  "+paint(spaces(wide-size(h.Key))+h.Key, "title")+"  "+fit(h.Does, max(1, n-wide-4), nil, "")))
			}
		}
		return append(lines, bar([]Hint{{strings.Join(p.seq, " "), "…"}}, []Hint{{"esc", "cancel"}}, n))
	}
	size, seen := unread(p.d)
	shown, menu := []Hint{}, []Hint{}
	if key := p.config.keyOf("step_approve"); key != "" && p.asked != nil {
		shown = append(shown, Hint{key, "answer"})
	}
	for _, x := range [][2]string{{"note", "note"}, {"review", "review"}, {"go", "agent"}, {"poke", "poke"}} {
		if key := p.config.keyOf(x[0]); key != "" && p.unavailable(x[0]) == "" && (x[0] != "poke" || size > seen) {
			shown = append(shown, Hint{key, x[1]})
		}
	}
	if len(p.view.Steps) > 0 {
		shown = append(shown, Hint{"↑↓", "steps"})
	}
	if len(p.view.Tabs) > 0 {
		shown = append(shown, Hint{"←→", "tabs"})
	}
	if p.view.Most > 0 && len(p.view.Steps) == 0 {
		shown = append(shown, Hint{"↑↓", "scroll"})
	}
	if key := p.config.keyOf("panel"); key != "" {
		menu = append(menu, Hint{key, "menu"})
	}
	if s := p.step; s != nil {
		shown, menu = p.stepHints(s), []Hint{{"esc", "back"}}
	}
	said := []string{}
	for i, l := range fold(p.said, max(10, n)) {
		if i < 3 {
			said = append(said, paint(l, "warn"))
		}
	}
	return append(append(said, lines...), bar(shown, menu, n))
}

// menu is the box for the menu and the theme list, and how wide it is.
func (p *Pane) menu(n, height int) ([]string, int) {
	wide, rows := min(n, 68), p.choices()
	inner, at := wide-4, max(0, min(p.pick, len(rows)-1))
	edge := paint("│", "dim")
	line := func(text string, used int) string { return edge + " " + text + spaces(inner-used) + " " + edge }
	name := " Menu "
	if p.mode == "theme" {
		name = " Themes "
	}
	out := []string{paint("╭─", "dim") + paint(name, "title") + paint(strings.Repeat("─", wide-3-size(name))+"╮", "dim")}
	if typed := last(p.text, inner-3); typed != "" {
		out = append(out, line(paint("› ", "accent")+typed+paint("▏", "accent"), 3+size(typed)))
	} else {
		out = append(out, line(paint("› ", "accent")+paint("▏", "accent")+paint("type to search", "dim"), 17))
	}
	listed, where := []string{}, 0 // rows with their group headings
	if p.mode == "theme" {
		listed = append(listed, line("", 0))
	}
	for i, x := range rows {
		was := len(listed)
		if p.mode == "panel" && (i == 0 || rows[i-1].Group != x.Group) {
			listed = append(listed, line("", 0), line(paint(x.Group, "accent"), size(x.Group)))
		}
		if i == at {
			where = len(listed)
		}
		title := short(x.Title, inner-size(x.Key)-3)
		gap := spaces(inner - 2 - size(title) - size(x.Key))
		switch {
		case i == at:
			listed = append(listed, edge+"\033[7m"+paint("  "+title+gap+x.Key+"  ", "title")+"\033[0m"+edge)
		case p.mode == "theme":
			look, _ := p.config.Themes.look(x.Title, p.isDark(), 0)
			dots, mark := []string{}, ""
			for _, role := range []string{"accent", "good", "warn", "bad"} {
				dot := "●"
				if code, _ := sgr(look[role], false); code != "" {
					dot = "\033[" + code + "m●\033[0m"
				}
				dots = append(dots, dot)
			}
			if x.Title == p.before {
				mark = "in use"
			}
			title = short(x.Title, inner-18)
			listed = append(listed, line(" "+title+spaces(inner-9-size(title)-size(mark))+paint(mark, "dim")+" "+strings.Join(dots, " "), inner))
		case x.Off != "":
			listed = append(listed, line(paint(" "+title+gap+x.Key+" ", "dim"), inner))
		default:
			listed = append(listed, line(" "+title+gap+paint(x.Key, "dim")+" ", inner))
		}
		if len(listed) > was {
			listed[len(listed)-1] = zone(fmt.Sprint("row:", i), listed[len(listed)-1])
		}
	}
	if len(rows) == 0 {
		listed = []string{line(paint("nothing matches", "dim"), 15)}
	}
	more, tone := []string{}, "dim"
	if p.mode == "panel" && height >= 14 {
		if len(rows) > 0 {
			if rows[at].Off != "" {
				tone = "warn"
			}
			more = fold(or(rows[at].Off, rows[at].Detail), inner)
		}
		more = append(more, "", "")[:2] // so the box doesn't jump
	}
	room := height - len(out) - len(more) - 1
	if len(more) > 0 {
		room--
	}
	room = max(1, room)
	start := min(max(0, where-room/2), max(0, len(listed)-room))
	if where < min(3, room) {
		start = 0
	}
	out = append(out, listed[start:min(len(listed), start+room)]...)
	if len(more) > 0 {
		out = append(out, paint("├"+strings.Repeat("─", wide-2)+"┤", "dim"))
		for _, x := range more {
			out = append(out, line(paint(x, tone), size(x)))
		}
	}
	return append(out, paint("╰"+strings.Repeat("─", wide-2)+"╯", "dim")), wide
}

// draw gives everything on screen, as exactly height lines.
func (p *Pane) draw(status []string, n, height, tick int) []string {
	p.status, p.view.Step = status, -1
	if s := p.chosen(); s != nil {
		p.view.Step = s.At
	} else if p.typing() && p.mode != "note" {
		p.enter("")
		p.say("the agent just changed that step, look again", 6)
	}
	foot := p.footer(n, height)
	lines := Frame{
		Name: p.name, Dir: p.d, Status: numbered(status), Live: p.live, Busy: p.busy, Jobs: p.jobs,
		Who: p.who, Heard: p.heard, Blind: p.blind, Doing: p.unlisted(), Asked: p.askLines(n, height-len(foot)-5),
		Width: n, Height: height, Now: now(), Tick: tick, Footer: foot, View: &p.view,
	}.draw()
	if p.mode == "panel" || p.mode == "theme" {
		space := height - len(foot)
		box, wide := p.menu(n, space)
		top := (space - len(box)) / 3
		if p.mode == "theme" { // sits low, so the cards above it show the preview
			top = space - len(box)
		}
		top = max(0, top)
		for i, l := range box {
			if !strings.Contains(l, zoneMark) {
				l = zone("none", l) // a click between the rows must not close the box
			}
			l = spaces((n-wide)/2) + l
			if top+i < len(lines) {
				lines[top+i] = l
			}
		}
	}
	return lines
}

func (p *Pane) reread() {
	if text := read(filepath.Join(p.d, "STATUS.md")); text != "" {
		p.status = splitLines(text)
		for i, l := range p.status {
			p.status[i] = clean(l)
		}
	}
}

func (p *Pane) lines(n, height, tick int) []string {
	if tick%5 == 0 {
		if !exists(p.d) {
			p.say("This pane's folder was removed. Press "+or(p.config.keyOf("quit"), "ctrl+c")+" to close it.", 5)
		} else {
			p.reread()
		}
		p.heard, p.blind = listening(p.d), false
		for _, e := range p.live {
			p.blind = p.blind || e.val() != "merged" && !watching(p.d)
		}
	}
	if p.said != "" && time.Now().After(p.saidUntil) {
		p.said = ""
	}
	return p.draw(p.status, n, height, tick)
}

func (p *Pane) run() {
	go guard(p.poll)
	go guard(p.watch)
	p.loop()
}
