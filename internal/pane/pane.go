// Package pane is the status pane.
package pane

import (
	"os"
	"slices"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/config"
	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/release"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen"
	"github.com/hung-eggie-do-covergo/tldp/internal/session"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/team"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

const long = 60 // seconds of work after which the agent stopping is worth a notification

var Every, Tick = 60 * time.Second, 5 * time.Second

// Pane is the pane on screen: it polls in the background, draws, and turns keys into actions.
type Pane struct {
	screen.Screen
	name, D   string
	live      []*checks.Entry
	busy      bool
	code      map[string]string // see proofCode
	again     chan bool
	who       *mux.Who
	facts     Facts
	status    []string
	step      *status.Step // the one the human is on
	mode      string       // "", note, panel, theme, or what is said about the step
	text      string
	pick      int
	seq       []string // keys of a half-typed sequence
	before    string   // the theme to go back to
	said      string
	saidUntil time.Time
	view      View
	lastAlert map[string]time.Time
	busySince time.Time
	jobs      []session.Job
	asked     *mux.Ask // what the agent waits for the human to answer
	team      []team.Member
	member    string // the delegated agent the human is on
	past      bool   // the human is on the line about finished work
	scratch   bool   // the scratch pad is open
	page      Browser
	lead      string // who leads this agent
	lookNow   chan bool
	program   Program
	renew     bool   // it ends to restart as a new version
	met       bool   // its agent was there, so it can leave
	newer     string // a release that is newer than this

	home     string // the pane's own name, while it shows another agent's
	homeLive []*checks.Entry
	homeWho  *mux.Who
	homeTeam []team.Member
	unclear  func() bool // puts back the finished steps that were cleared last
}

func New(name string) *Pane {
	if name != Everyone {
		store.Folder(name, true)
	}
	p := &Pane{name: name, D: store.Dir(name), again: make(chan bool, 1), lookNow: make(chan bool, 1), lastAlert: map[string]time.Time{}}
	p.Page, p.Place, p.lead, p.program = p, p.place, team.Lead(p.D), Self()
	p.configure()
	return p
}

func (p *Pane) configure() {
	if p.Config != nil {
		p.Config.Stop()
	}
	dark, known := p.Dark, p.Config != nil
	p.SetUp(config.New(""))
	if known {
		p.Dark = dark
		p.Recolour()
	}
	if p.Config.Error != "" {
		p.say(p.Config.Error, 30)
	}
}

func (p *Pane) say(text string, seconds int) {
	p.said, p.saidUntil = str.Clean(text), time.Now().Add(time.Duration(seconds)*time.Second)
}

// notify pokes the human, unless they are looking at this pane or were told the same moments ago.
func (p *Pane) notify(text string) { p.notifyAs(p.name, text) }

func (p *Pane) notifyAs(name, text string) {
	if text == "" || !p.Config.Set.Notify || p.Focused || time.Since(p.lastAlert[name+text]) < 30*time.Second {
		return
	}
	p.lastAlert[name+text] = time.Now()
	p.Alerts = append(p.Alerts, mux.Alert(mux.Here(), name, text)) // printed by the drawing loop, so it can't split a frame
}

func (p *Pane) agentChanged(old, new *mux.Who) {
	if new.State == "working" && p.busySince.IsZero() {
		p.busySince = time.Now()
	}
	if new.State != "gone" {
		p.met = true
	} else if p.met && p.home == "" && old != nil && old.State == "gone" { // twice: one failed look is no exit
		p.Over = true // a pane without its agent shows nothing that still changes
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

// LookOnce does the work of a first round, for a pane that is printed instead of shown.
func (p *Pane) LookOnce() {
	p.code = proofCode(p.D)
	p.Took(checks.Results(p.D, false))
	p.team = team.All(p.D, nil)
	p.view.Tab, p.view.All = "All", true
}

// proofCode reads what is now in the folders where proofs passed. Only from time to time: git has to look at every file.
func proofCode(d string) map[string]string {
	now := map[string]string{}
	for _, p := range status.Proofs(d) {
		if _, known := now[p.Dir]; p.Code != "" && p.Passed > 0 && !known {
			now[p.Dir] = git.Content(p.Dir)
		}
	}
	return now
}

func (p *Pane) Took(results []checks.Result) { p.live = p.settle(p.name, p.live, results) }

// settle works out the new entries from a round of results, and tells the human what is news in the pane called name.
func (p *Pane) settle(name string, live []*checks.Entry, results []checks.Result) (now []*checks.Entry) {
	old, at := map[string]*checks.Entry{}, proc.Now()
	for _, e := range live {
		old[e.Label] = e
	}
	for _, r := range results {
		was := old[r.Label]
		e := checks.Settle(was, r)
		if was != nil && was.Cmd == r.Cmd {
			if news := checks.AlertNews(was, e); news != "" {
				p.notifyAs(name, r.Label+": "+news)
			}
			e.Since, e.Moved = was.Since, was.Moved
			if was.Val != nil && *was.Val != e.Value() {
				e.Since, e.Moved = at, map[string]bool{}
				for _, x := range checks.Without(strings.Split(e.Value(), str.Sep), strings.Split(*was.Val, str.Sep)) {
					e.Moved[x] = true
				}
			}
		}
		now = append(now, e)
	}
	return
}

func (p *Pane) poll() {
	for {
		p.Mu.Lock()
		p.busy = true
		d, home := p.D, p.home
		p.Mu.Unlock()
		results, over := checks.Results(d, false), []checks.Result(nil)
		if home != "" {
			over = checks.Results(store.Dir(home), false)
			checks.Enforce(store.Dir(home), over)
		}
		checks.Enforce(d, results)
		code := proofCode(d)
		p.Mu.Lock()
		if p.D == d { // else the human went to another agent meanwhile
			p.Took(results)
			p.code = code
			if home != "" {
				p.homeLive = p.settle(home, p.homeLive, over)
			}
			if d != store.Root {
				checks.Publish(d, p.live)
			}
		}
		p.busy = false
		updates := p.Config.Set.Updates
		p.Mu.Unlock()
		newer := ""
		if updates {
			newer = release.News()
		}
		p.Mu.Lock()
		p.newer = newer
		p.Mu.Unlock()
		select {
		case <-p.again:
		case <-time.After(Every):
		}
	}
}

func (p *Pane) watch() {
	plan, of := &session.Schedule{}, ""
	for ; ; p.rest() {
		var who *mux.Who
		var jobs []session.Job
		var asked *mux.Ask
		p.Mu.Lock()
		old, d, home, homeWho, mates, accept := p.who, p.D, p.home, p.homeWho, p.team, p.Config.Set.AcceptAfter
		p.Mu.Unlock()
		if d != of {
			plan, of = &session.Schedule{}, d
		}
		status.Enforce(d, nil)
		if accept > 0 && status.Kept(d) { // the user had that long to doubt it
			status.Accept(d, proc.Now()-accept*60)
		}
		mates = team.All(d, mates)
		if at := mux.AgentAt(store.Dir(home)); home != "" && at != nil {
			homeWho = at.Agent(homeWho)
		}
		if at := mux.AgentAt(d); at != nil {
			who = at.Agent(old)
			who.New = who.State == "gone" && at.Session == "" && (old == nil || old.New)
			if who.State == "blocked" {
				asked = mux.ReadAsk(at)
			}
			jobs = session.StillPlanned(plan.Read(at.Session, time.Now()), who, time.Now())
		}
		renewed := p.program.replaced()
		p.Mu.Lock()
		if renewed && p.atRest() && !p.Over {
			p.renew, p.Over = true, true
		}
		if p.D != d { // the human went to another agent meanwhile
			p.Mu.Unlock()
			continue
		}
		if was := p.homeWho; home != "" && was != nil && homeWho != nil && was.State != homeWho.State && homeWho.State == "blocked" {
			p.notifyAs(home, "the agent needs your answer")
		}
		p.homeWho, p.team, p.lead = homeWho, mates, team.Lead(d)
		p.who, p.jobs, p.asked = who, jobs, asked
		if p.mode == "ask" && asked == nil {
			p.enter("")
		}
		if who != nil {
			p.agentChanged(old, who)
		}
		p.Mu.Unlock()
	}
}

// rest waits for the next look, or until the human wants one now.
func (p *Pane) rest() {
	select {
	case <-p.lookNow:
	case <-time.After(Tick):
	}
}

// --- keys

func (p *Pane) enter(mode string) {
	p.mode, p.text, p.pick, p.seq = mode, "", 0, nil
	if mode == "theme" {
		p.before, p.pick = p.Theme, slices.Index(p.Config.Themes.Names, p.Theme)
	} else if mode == "look" {
		p.before, p.pick = p.Config.Set.Look, slices.Index(config.Looks, p.Config.Set.Look)
	}
}

func (p *Pane) Typed(keys []ui.Key) {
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

func (p *Pane) press(key string) {
	if key == "esc" && (len(p.seq) > 0 || p.step != nil || p.member != "" || p.past || p.view.All || p.home != "") {
		switch {
		case len(p.seq) > 0:
			p.seq = nil
		case p.step != nil || p.member != "" || p.past:
			p.unchoose()
		case p.view.All:
			p.openPast()
		default:
			p.show(p.home)
		}
		return
	}
	seq := append(append([]string{}, p.seq...), key)
	p.seq = nil
	if b := p.Config.Binding(seq); b != nil {
		p.do(b.Action, b.Args)
		return
	}
	for _, b := range p.Config.Keys {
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
		lines = []string{ui.Rule(n)}
	}
	choose := func(enter string) []string {
		return append(lines, ui.Bar([]ui.Hint{{"↑↓", "choose"}, {"enter", enter}, {"esc", "back"}}, nil, n))
	}
	rows := min(5, max(1, height-4)) // for text being typed
	switch {
	case p.mode == "note":
		to := "the agent"
		if p.who != nil && p.who.Name != "" {
			to = p.who.Name
		}
		return append(ui.InputBox("note to "+to, p.text, n, rows), ui.Bar([]ui.Hint{{"enter", "send"}, {"esc", "cancel"}}, nil, n))
	case p.typing():
		return p.stepBox(n, rows)
	case p.mode == "ask":
		return choose("answer")
	case p.trying():
		return choose("keep it")
	case p.mode == "past":
		return choose("open")
	case p.mode == "agents":
		return append(lines, ui.Bar([]ui.Hint{{"↑↓", "choose"}, {"enter", "go to it"}, {"tab", "see it here"}, {"esc", "back"}}, nil, n))
	case p.mode != "":
		return choose("run")
	case len(p.seq) > 0:
		return append(append(lines, p.nextKeys(n, height-5)...), ui.Bar([]ui.Hint{{strings.Join(p.seq, " "), "…"}}, []ui.Hint{{"esc", "cancel"}}, n))
	}
	said := []string{}
	for _, l := range str.Fold(p.said, max(10, n)) {
		said = append(said, ui.Paint(l, "warn"))
	}
	keys, menu := p.hints()
	return append(append(said[:min(3, len(said))], lines...), ui.Bar(keys, menu, n))
}

// nextKeys lists what can follow the keys typed so far.
func (p *Pane) nextKeys(n, height int) (lines []string) {
	after, wide := []ui.Hint{}, 0
	for _, b := range p.Config.Keys {
		if startsWith(b.Keys, p.seq) {
			h := ui.Hint{strings.Join(b.Keys[len(p.seq):], " "), p.Config.Title(b.Action, "your function")}
			after, wide = append(after, h), max(wide, str.Size(h.Key))
		}
	}
	for _, h := range after[:min(len(after), max(1, height))] {
		lines = append(lines, ui.Clickable("key:"+h.Key, "  "+ui.Paint(str.Spaces(wide-str.Size(h.Key))+h.Key, "title")+"  "+ui.Fit(h.Does, max(1, n-wide-4), nil, "")))
	}
	return
}

// keysFor gives the hints for these actions, each with what it does. One without a key is left out.
func (p *Pane) keysFor(actions [][2]string) (hints []ui.Hint) {
	for _, x := range actions {
		if key := p.Config.KeyOf(x[0]); key != "" {
			hints = append(hints, ui.Hint{key, x[1]})
		}
	}
	return
}

// hints are the keys worth showing now, and the one at the right.
func (p *Pane) hints() (keys, right []ui.Hint) {
	if p.step != nil {
		return p.stepHints(p.step), []ui.Hint{{"esc", "back"}}
	}
	if p.member != "" {
		return append([]ui.Hint{{"enter", "see its steps"}}, p.keysFor([][2]string{{"go", "go to it"}, {"note", "note"}, {"review", "review"}})...), []ui.Hint{{"esc", "back"}}
	}
	if p.past {
		return []ui.Hint{{"enter", "see what is done"}}, []ui.Hint{{"esc", "back"}}
	}
	add := func(action, does string, useful bool) {
		if useful && p.unavailable(action) == "" {
			keys = append(keys, p.keysFor([][2]string{{action, does}})...)
		}
	}
	add("step_approve", "answer", p.asked != nil)
	link := p.toOpen()
	add("step_open", "open "+str.Short(link.Text, 24), link.URL != "")
	add("note", "note", true)
	add("review", "review", true)
	add("go", "agent", true)
	add("agents", "find agent", len(p.team) > 0 || p.lead != "")
	add("poke", "poke", p.facts.Unread > 0)
	if len(p.view.Steps) > 0 {
		keys = append(keys, ui.Hint{"↑↓", "steps"})
	}
	if len(p.view.Tabs) > 0 {
		keys = append(keys, ui.Hint{"←→", "tabs"})
	}
	if p.view.Most > 0 && len(p.view.Steps) == 0 {
		keys = append(keys, ui.Hint{"↑↓", "scroll"})
	}
	if p.view.All {
		right = []ui.Hint{{"esc", "back"}}
	} else if p.home != "" {
		right = []ui.Hint{{"esc", "back to " + shownName(p.home)}}
	} else if key := p.Config.KeyOf("panel"); key != "" {
		right = []ui.Hint{{key, "menu"}}
	}
	return
}

// draw gives everything on screen, as exactly height lines.
func (p *Pane) draw(status []string, n, height, tick int) []string {
	p.status, p.view.Step = status, -1
	if s := p.chosen(); s != nil {
		p.view.Step = s.At
	} else if i := p.memberAt(); i >= 0 {
		p.view.Step = members + i
	} else if p.past {
		p.view.Step = pastLine
	} else if p.typing() && p.mode != "note" {
		p.enter("")
		p.say("the agent just changed that step, look again", 6)
	}
	foot, asked := p.footer(n, height), Frame{Width: n, Height: height}.inner().Width
	lead := p.lead
	if p.home != "" {
		lead = shownName(p.home)
	}
	p.page.OpenKey, p.page.SmallKey, p.page.CloseKey = p.Config.KeyOf("browser"), p.Config.KeyOf("browser_small"), p.Config.KeyOf("browser_close")
	f := Frame{
		Name: shownName(p.name), Facts: p.facts, Status: numbered(status, p.facts, p.view.All), Live: p.live, Team: p.team, Lead: lead, Over: p.home != "", Everyone: p.D == store.Root, Busy: p.busy, Jobs: p.jobs,
		Who: p.who, Doing: p.unlisted(), Asked: p.askLines(asked, height-len(foot)-7),
		Width: n, Height: height, Now: proc.Now(), Tick: tick, Footer: foot, View: &p.view, OldAfter: p.Config.Set.OldAfter, Newer: p.newer, PastKey: p.Config.KeyOf("done"), AcceptKey: p.Config.KeyOf("accept_done"),
		ScratchOpen: p.scratch && len(p.facts.Scratch) > 0, ScratchKey: p.Config.KeyOf("scratch"), EditKey: p.Config.KeyOf("scratch_edit"), Browser: p.page,
	}
	lines := f.draw()
	p.page.cols, p.page.rows = f.pictureSize(n - 4)
	if p.inMenu() {
		p.coverWithMenu(lines, n, height-len(foot))
	}
	return lines
}

// look reads what the folder says besides the steps. Not for every frame: these are files.
func (p *Pane) look() {
	if p.D == store.Root {
		p.facts = Facts{Known: map[string]string{}}
		return
	}
	p.facts = Facts{Known: checks.Owners(p.D), Age: status.StepsAge(p.D), Unread: store.UnreadNotes(p.D), Quiet: quiet(p.D), Proofs: status.Proofs(p.D), Settled: status.Settled(p.D), Code: p.code, Scratch: readScratch(p.D), Edited: !status.Kept(p.D), Heard: store.Listening(p.D)}
	p.facts.Blind = !store.Watching(p.D) && slices.ContainsFunc(p.live, func(e *checks.Entry) bool { return !e.Settled() })
}

func (p *Pane) reread() {
	if doc := status.Read(p.D); len(doc) > 0 { // empty while an editor is saving it
		p.status = doc
	}
}

func (p *Pane) Lines(n, height, tick int) []string {
	if tick%5 == 0 {
		if !store.Exists(p.D) {
			p.say("This pane's folder was removed. Press "+str.Or(p.Config.KeyOf("quit"), "ctrl+c")+" to close it.", 5)
		} else {
			p.reread()
		}
		p.look()
	}
	if p.said != "" && time.Now().After(p.saidUntil) {
		p.said = ""
	}
	return p.draw(p.status, n, height, tick)
}

func (p *Pane) Run() {
	status.Short() // a pane that came here from an older version says so, even if its own list never asks
	if at := os.Getenv(spotIn); at != "" {
		os.Unsetenv(spotIn) // or what the pane starts would get it too
		p.goBack(at)
	}
	go proc.Guard(p.poll)
	go proc.Guard(p.watch)
	if os.Getenv("REX_BLOCK") != "" {
		go proc.Guard(p.follow)
	}
	if p.Loop(); p.renew {
		cli.Check(p.restart())
	}
}

func quiet(d string) (count int) {
	for _, n := range store.Notes(d) {
		if n.Quiet() {
			count++
		}
	}
	return
}
