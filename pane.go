package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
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
	number := p.config.runs[action]
	if n, ok := strings.CutPrefix(action, "lua:"); ok {
		number, _ = strconv.Atoi(n)
	}
	move, isTab := tabKeys[action]
	scroll, isScroll := scrolls[action]
	about, isStep := stepKeys[action]
	switch {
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
	case "refresh":
		select {
		case p.again <- true:
		default:
		}
	case "done":
		p.view.All = !p.view.All
	case "reload":
		p.configure()
		if p.config.Error == "" {
			p.say("reloaded", 6)
		}
	case "quit":
		p.over = true
	case "open":
		if err := browse(arg(args, "url")); err != nil {
			p.say("could not open the browser: "+err.Error(), 6)
		}
	case "theme":
		p.useTheme(arg(args, "name"))
	case "go", "poke", "review":
		p.doWithAgent(action)
	}
}

func (p *Pane) doWithAgent(action string) {
	at := agentAt(p.d)
	if at == nil || at.Mux == "" {
		p.say("no agent linked: run tldp link in its terminal", 6)
		return
	}
	switch action {
	case "go":
		p.say(goTo(at), 6)
	case "review":
		p.lent, p.back = ownCommand("review", p.name), func(said string) { p.say(said, 6) }
	case "poke":
		if p.heard {
			p.say("the agent is listening, a note wakes it", 6)
			return
		}
		state := "gone"
		if p.who != nil {
			state = p.who.State
		}
		p.say(poke(at, state, p.name), 6)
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
		p.view.Tab, p.view.Scroll, p.step = p.view.Tabs[to], 0, nil
	}
}

func (p *Pane) useTheme(name string) {
	switch {
	case name == "":
		p.enter("theme")
	case !slices.Contains(p.config.Themes.Names, name):
		p.say(fmt.Sprintf("no theme '%s'", name), 6)
	default:
		p.preview(name)
		if name != p.config.Set.Theme {
			p.say(fmt.Sprintf(`%s; keep it with tldp.set{ theme = "%s" }`, name, name), 6)
		}
	}
}

// runLua calls a function of init.lua with what it may want to know.
func (p *Pane) runLua(number int, args map[string]any) {
	facts := map[string]any{"name": p.name, "dir": p.d, "cwd": "", "agent": "", "state": "", "listening": p.heard}
	if at := agentAt(p.d); at != nil && at.Mux != "" {
		facts["cwd"] = at.Cwd
	}
	if p.who != nil {
		facts["agent"], facts["state"] = p.who.Name, p.who.State
	}
	config := p.config
	go guard(func() { p.callLua(config, number, facts, args) })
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

// --- drawing

// footer is the bar at the bottom: a rule, then keys, the note being written, or a half-typed key sequence.
func (p *Pane) footer(n, height int) (lines []string) {
	if height > 10 {
		lines = []string{rule(n)}
	}
	choose := func(enter string) []string {
		return append(lines, bar([]Hint{{"↑↓", "choose"}, {"enter", enter}, {"esc", "back"}}, nil, n))
	}
	rows := min(5, max(1, height-4)) // for text being typed
	switch {
	case p.mode == "note":
		to := "the agent"
		if p.who != nil && p.who.Name != "" {
			to = p.who.Name
		}
		return append(inputBox("note to "+to, p.text, n, rows), bar([]Hint{{"enter", "send"}, {"esc", "cancel"}}, nil, n))
	case p.typing():
		return p.stepBox(n, rows)
	case p.mode == "ask":
		return choose("answer")
	case p.mode == "theme":
		return choose("keep it")
	case p.mode != "":
		return choose("run")
	case len(p.seq) > 0:
		return append(append(lines, p.nextKeys(n, height-5)...), bar([]Hint{{strings.Join(p.seq, " "), "…"}}, []Hint{{"esc", "cancel"}}, n))
	}
	said := []string{}
	for _, l := range fold(p.said, max(10, n)) {
		said = append(said, paint(l, "warn"))
	}
	keys, menu := p.hints()
	return append(append(said[:min(3, len(said))], lines...), bar(keys, menu, n))
}

// nextKeys lists what can follow the keys typed so far.
func (p *Pane) nextKeys(n, height int) (lines []string) {
	after, wide := []Hint{}, 0
	for _, b := range p.config.Keys {
		if startsWith(b.Keys, p.seq) {
			h := Hint{strings.Join(b.Keys[len(p.seq):], " "), p.config.title(b.Action, "your function")}
			after, wide = append(after, h), max(wide, size(h.Key))
		}
	}
	for _, h := range after[:min(len(after), max(1, height))] {
		lines = append(lines, zone("key:"+h.Key, "  "+paint(spaces(wide-size(h.Key))+h.Key, "title")+"  "+fit(h.Does, max(1, n-wide-4), nil, "")))
	}
	return
}

// hints are the keys worth showing now, and the one at the right.
func (p *Pane) hints() (keys, right []Hint) {
	if p.step != nil {
		return p.stepHints(p.step), []Hint{{"esc", "back"}}
	}
	add := func(action, does string, useful bool) {
		if key := p.config.keyOf(action); useful && key != "" && p.unavailable(action) == "" {
			keys = append(keys, Hint{key, does})
		}
	}
	size, seen := unread(p.d)
	add("step_approve", "answer", p.asked != nil)
	add("note", "note", true)
	add("review", "review", true)
	add("go", "agent", true)
	add("poke", "poke", size > seen)
	if len(p.view.Steps) > 0 {
		keys = append(keys, Hint{"↑↓", "steps"})
	}
	if len(p.view.Tabs) > 0 {
		keys = append(keys, Hint{"←→", "tabs"})
	}
	if p.view.Most > 0 && len(p.view.Steps) == 0 {
		keys = append(keys, Hint{"↑↓", "scroll"})
	}
	if key := p.config.keyOf("panel"); key != "" {
		right = []Hint{{key, "menu"}}
	}
	return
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
		p.coverWithMenu(lines, n, height-len(foot))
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
