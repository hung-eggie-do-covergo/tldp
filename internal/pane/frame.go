package pane

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/session"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/team"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

const (
	saidIcon = "◇" // done by the agent's word
	spinner  = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	resting  = "○○○◎◉◎" // an idle agent: slow, but visibly alive
)

// agentLine says which agent this belongs to, what it is doing, and whether a note would wake it.
func agentLine(who *mux.Who, heard, blind bool, n int, spin, rest string) string {
	if who.New {
		return ui.Paint("○", "warn") + ui.Paint(str.First(" no agent yet; start it where you ran tldp", n-1), "warn")
	}
	if who.State == "gone" {
		return ui.Paint("✗", "bad") + ui.Paint(str.First(" agent gone; run tldp link in its new terminal", n-1), "bad")
	}
	icon, c, word := "·", "dim", "running"
	switch who.State {
	case "working":
		icon, c, word = spin, "warn", "working"
	case "blocked":
		icon, c, word = "!", "alarm", "needs you"
	case "idle":
		icon, word = rest, "idle"
	}
	ear, tone := "not listening", "warn"
	if heard {
		ear, tone = "listening", "dim"
		if blind {
			ear, tone = "hears notes, not checks", "warn"
		}
	}
	room := n - 2 - str.Size(word) - str.Size(ear) - 2*str.Size(str.Sep)
	if room < 3 {
		return ui.Paint(icon, c) + " " + ui.Paint(str.Short(word+str.Sep+ear, max(1, n-2)), c)
	}
	name := who.Name
	if str.Size(name) > room {
		name = str.First(name, room-1) + "…"
	}
	room -= str.Size(name) + str.Size(str.Sep)
	line := ui.Paint(icon, c) + " " + name + ui.Paint(str.Sep, "dim") + ui.Paint(word, c) + ui.Paint(str.Sep, "dim") + ui.Paint(ear, tone)
	if who.Msg != "" && who.State != "idle" && room > 8 {
		line += ui.Paint(str.Sep+str.Short(who.Msg, room), "dim")
	}
	return line
}

type Tab struct{ Name, Count, Style string }

// tabBar draws the tabs on at most two lines.
func tabBar(tabs []Tab, chosen, n int) []string {
	rows, used := []string{""}, 0
	for i, t := range tabs {
		name := t.Name
		if at := strings.IndexAny(name, ":("); at >= 0 && strings.TrimSpace(name[:at]) != "" {
			name = strings.TrimSpace(name[:at]) // "Batch 1: the long story" -> "Batch 1"
		}
		name, count := str.Short(name, min(14, n-str.Size(t.Count)-4)), ""
		if t.Count != "" {
			count = " " + t.Count
		}
		gap, strong := "", "title"
		if !ui.Plain() {
			gap, strong = " ", "link"
		}
		wide, room := str.Size(name+count+gap)+2, n
		if len(rows) == 2 {
			room-- // for the …
		}
		if used > 0 && used+wide > room {
			if len(rows) == 2 {
				rows[1] += ui.Paint("…", "dim")
				break
			}
			rows, used = append(rows, ""), 0
		}
		used += wide
		chip := " " + ui.Paint(name, str.Or(t.Style, "text")) + ui.Paint(count, "dim") + " "
		if i == chosen {
			chip = "\033[7m" + ui.Paint(" "+name+count+" ", str.Or(t.Style, strong)) + "\033[0m"
		} else if !ui.Plain() {
			chip = ui.On(chip, wide-1, ui.Chip)
		}
		rows[len(rows)-1] += ui.Clickable(fmt.Sprint("tab:", i), chip) + gap
	}
	return rows
}

// View is what the human chose to see; Most and Tabs come out of drawing.
type View struct {
	Tabs         []string
	Tab          string
	Scroll, Most int
	All          bool  // looks back at finished work, so nothing is left out
	Step         int   // the chosen line of STATUS.md, or -1
	Follow       bool  // scroll to it
	Steps, Rows  []int // what can be chosen, and the row each starts on
}

// Frame is everything one drawing of the pane depends on.
type Frame struct {
	Name string
	Facts
	Status        []string
	Live          []*checks.Entry
	Busy          bool
	Width, Height int
	Now           float64
	Tick          int
	Who           *mux.Who
	Footer        []string
	View          *View
	OldAfter      float64 // minutes after which the age of the steps is shown; 0 is never
	Jobs          []session.Job
	Doing         string   // what the agent works on without having marked a step
	Asked         []string // the question the agent waits on
	Team          []team.Member
	Lead          string // who leads this agent
	Over          bool   // shown in another agent's pane
	Everyone      bool   // shows all agents
	Newer         string // a release to upgrade to
	PastKey       string // shows finished work
	AcceptKey     string // accepts what is said done
	ScratchOpen   bool
	ScratchKey    string // opens and closes the scratch pad
	EditKey       string // edits it
	Browser       Browser

	spin string
}

// Facts are what the files of the pane say, apart from the steps.
type Facts struct {
	Known        map[string]string       // who owns which repo
	Age          float64                 // of the steps, in seconds
	Heard, Blind bool                    // whether a note wakes the agent, and whether it misses changed checks
	Unread       int                     // notes
	Quiet        int                     // notes the agent took and did nothing visible about
	Edited       bool                    // by the agent itself, as in older panes
	Proofs       map[string]status.Proof // by the step's id
	Settled      map[string]float64      // when each was done, by its id
	Scratch      []string                // the lines of the scratch pad
	Code         map[string]string       // what the folders of the proofs hold now
}

// overview is the pane's content, ready for the tabs to choose from.
type overview struct {
	status      []string // without the agent's logs, and what is shown as Scheduled
	parts, logs []status.Section
	live        []string
	broken      bool // a check is
	planned     []string
	own         []string // what the agent itself wrote under Scheduled
	now, doing  []string
	team        []string
}

// draw gives one screen as a list of lines.
func (f Frame) draw() []string {
	if f.View == nil {
		f.View = &View{}
	}
	f.spin = string([]rune(spinner)[f.Tick%str.Size(spinner)])

	doc, logs := status.CutLogs(f.Status)
	rest, about := status.CutAbout(doc)
	head, whole := f.head(doc, about)
	if whole {
		doc = rest
	}
	var o overview
	if len(f.Jobs) > 0 {
		doc, o.own = status.CutSection(doc, "Scheduled")
	}
	o.status, o.parts, o.logs = doc, status.Sections(doc), status.Sections(logs)
	past := 0
	if !f.View.All {
		o.status, past = status.CutFinished(doc)
	}
	in := f.inner()
	o.live, o.broken = in.live()
	o.planned, o.doing = in.planned(o.own), in.doing()
	o.team = in.teamLines()
	o.now = nowLines(slices.Concat(o.parts, []status.Section{{"", o.own}, {"", f.wants()}}), f.Live, in.Width, f.Known, f.spin)

	tabs := f.tabs(o)
	f.View.offer(tabs)
	if len(tabs) > 0 {
		head = append(head, tabBar(tabs, slices.Index(f.View.Tabs, f.View.Tab), f.Width)...)
	}
	if len(f.Asked) > 0 {
		if !f.surfaces() {
			head = append(head, "")
		}
		head = append(head, f.dress(f.Asked)...)
	}
	above, doc := o.choose(f.View.Tab)
	foot := f.foot(past, 0)
	body, folded := f.body(above, doc, f.Height-len(head)-len(foot))
	if folded > 0 {
		foot = f.foot(past, folded)
	}
	head = head[:min(len(head), max(1, f.Height-len(foot)))] // the keys, a note being typed and the menu always show
	room := max(0, f.Height-len(head)-len(foot))

	body = f.View.window(body, f.Width, room)
	if v := f.View; past+folded > 0 && (len(v.Steps) > 0 || v.Most == 0) { // else the arrows scroll
		v.Steps, v.Rows = append(v.Steps, pastLine), append(v.Rows, v.Most+len(body))
	}
	blank := make([]string, room-len(body))
	lines := slices.Concat(head, body, blank, foot)
	return lines[max(0, len(lines)-f.Height):] // the footer keeps to the bottom
}

const aboutRows = 4

// about frames what the work is about, with the title in the border, so that a glance brings it back on every tab.
// whole: nothing was left out. If not, or without room for the frame, it stays in the list as well.
func (f Frame) about(title, text string) (rows []string, whole bool) {
	if text == "" || f.Height < 20 || f.Width < 24 {
		return []string{ui.Fit(title, f.Width, f.Known, "title")}, false
	}
	in := f.Width - 4
	title = str.Short(title, in-2)
	lines, whole := f.aboutLines(text, in)
	return box(ui.Fit(title, in, f.Known, "title"), "", lines, f.Width), whole
}

// box is a thin outline n wide, with a title and what goes to the right of it in the border.
func box(title, right string, lines []string, n int) (rows []string) {
	line := func(s string) string { return ui.Paint(s, "dim") }
	if right != "" {
		right = " " + right + line(" ─")
	}
	rule := strings.Repeat("─", max(0, n-5-str.Size(str.Clean(title+right))))
	rows = []string{line("╭─ ") + title + line(" "+rule) + right + line("╮")}
	for _, l := range lines {
		wide := 0
		for _, ch := range str.Clean(l) {
			wide += str.Columns(ch)
		}
		rows = append(rows, line("│ ")+l+str.Spaces(n-4-wide)+line(" │"))
	}
	return append(rows, line("╰"+strings.Repeat("─", n-2)+"╯"))
}

// head is the title, the agent and the progress.
func (f Frame) head(doc []string, about string) (head []string, whole bool) {
	title, facts := status.Title(doc, f.Name), f.inner().state(doc)
	if f.surfaces() {
		head, whole = f.header(title, about, facts)
	} else {
		head, whole = f.about(title, about)
		head = append(head, facts...)
	}
	if f.Lead != "" && f.Height > 12 {
		mark, does := "↑ led by "+f.Lead, "do:lead"
		if f.Over {
			mark, does = "‹ "+f.Lead+" / "+f.Name, "do:back"
		}
		head = append([]string{ui.Clickable(does, ui.Paint(str.Short(mark, f.Width), "accent"))}, head...)
	}
	return
}

// state is how the agent is doing, and how far it is.
func (f Frame) state(doc []string) (head []string) {
	if f.Who != nil {
		who := *f.Who
		if f.Doing != "" {
			who.Msg = "" // it has its own line
		}
		rest := []rune(resting)
		head = append(head, ui.Clickable("do:go", agentLine(&who, f.Heard, f.Blind, f.Width, f.spin, string(rest[f.Tick/2%len(rest)]))))
	}
	if done, said, all := status.Marks(doc); all > 0 {
		head = append(head, f.progress(done, said, all, status.ForYou(doc)))
	}
	return head
}

// progress is the bar, the count, and what fits beside it.
func (f Frame) progress(done, said, all, mine int) string {
	most, track := 24, ui.Paint("━", "dim")
	if !ui.Plain() {
		most, track = 52, ui.Edge("━", 1, ui.Track)
	}
	claim, yours, count := "", "", fmt.Sprintf(" %d/%d", done, all)
	if said > 0 {
		claim = fmt.Sprintf(" %s %d said done", saidIcon, said)
	}
	if mine > 0 {
		yours = fmt.Sprintf("%s%d for you", str.Sep, mine)
	}
	long := max(5, min(most, f.Width-26-str.Size(claim)), min(24, f.Width-12))
	long = max(5, min(long, f.Width-str.Size(count+yours))) // what waits for you goes first
	full, upTo := long*done/all, long*(done+said)/all
	line := ui.Paint(strings.Repeat("━", full), "good") + ui.Paint(strings.Repeat("━", upTo-full), "accent") + strings.Repeat(track, long-upTo) + count
	used := long + str.Size(count)
	if used+str.Size(claim+yours) <= f.Width {
		line += ui.Paint(claim, "accent")
		used += str.Size(claim)
	}
	if used+str.Size(yours) <= f.Width {
		line += ui.Paint(yours, "warn")
		used += str.Size(yours)
	}
	if f.OldAfter == 0 || f.Age < f.OldAfter*60 {
		return line
	}
	style := "dim"
	if f.Who != nil && f.Who.State == "working" { // so they should have moved
		style = "warn"
	}
	for _, text := range []string{"updated " + str.Ago(f.Age) + " ago", str.Ago(f.Age) + " old"} {
		if used+str.Size(str.Sep+text) <= f.Width {
			return line + ui.Paint(str.Sep, "dim") + ui.Paint(text, style)
		}
	}
	return line
}

// live draws the checks: open PRs, merged ones, then the rest. broken says whether one of them is.
func (f Frame) live() (body []string, broken bool) {
	all := len(f.Live)
	f.Live = slices.DeleteFunc(slices.Clone(f.Live), func(e *checks.Entry) bool { return checks.MemberOf(e.Cmd) != "" }) // they have their own list
	if len(f.Live) == 0 && (all > 0 || !f.Busy) {
		return
	}
	title := heading("Live", 0, 0, 0, f.Width, f.Known)
	if f.Busy {
		title = heading("Live", 0, 0, 0, f.Width-2, f.Known) + ui.Paint(" "+f.spin, "warn")
	}
	body = []string{"", title}
	pad, others, merged := 0, []*checks.Entry{}, []string{}
	for _, e := range f.Live {
		broken = broken || e.Bad()
		ref := checks.PROf(e.Cmd)
		if ref == "" {
			others, pad = append(others, e), max(pad, str.Size(e.Label))
		} else if card := prCard(e, ref, f.Width, f.Now, f.spin); len(card) == 1 {
			merged = append(merged, card...)
		} else {
			body = append(body, card...)
		}
	}
	body = append(body, merged...)
	if len(others) > 0 && len(others) < len(f.Live) {
		body = append(body, "")
	}
	for _, e := range others {
		body = append(body, checkLine(e, pad, f.Width, f.Known, f.Now, f.spin))
	}
	return
}

func (f Frame) gone() bool { return f.Who != nil && f.Who.State == "gone" }

// planned draws the scheduled tasks, and under the same heading what the agent wrote about them.
func (f Frame) planned(own []string) []string {
	if len(f.Jobs) == 0 {
		return nil
	}
	lines := append([]string{"", heading("Scheduled", 0, 0, 0, f.Width, f.Known)}, jobLines(f.Jobs, f.gone(), f.Width, time.UnixMilli(int64(f.Now*1000)))...)
	if len(own) > 0 {
		lines = append(append(lines, ""), steps(own, f.Width, f.Known, f.spin, false)...)
	}
	return lines
}

// doing says what the agent works on when no step does.
func (f Frame) doing() []string {
	if f.Doing == "" {
		return nil
	}
	lines := hung(ui.Paint(f.spin, "warn"), str.Short(f.Doing, max(8, f.Width-20)), f.Width, nil, "title")
	lines[0] = looseMark + lines[0] + ui.Paint("  not in the list", "dim")
	return lines
}

const pastLine = members - 1 // stands for the line about finished work where a step is chosen

// past is that line. It keeps to the bottom, so that finished work is always in the same place and never in the way.
func (f Frame) past(sections, steps int) string {
	text := str.Plural(sections, "section")
	if sections == 0 {
		text = str.Plural(steps, "step")
	} else if steps > 0 {
		text += " and " + str.Plural(steps, "more step")
	}
	icon, end, hints := ui.Paint(ui.Icons["good"], "good"), " done", []ui.Hint{{f.PastKey, "open"}}
	if _, said, _ := status.Marks(f.Status); said > 0 {
		icon, end, hints = ui.Paint(saidIcon, "accent"), " done or said done", []ui.Hint{{f.AcceptKey, "accept all"}, {f.PastKey, "open"}}
	}
	n := f.inner().Width - 2
	text = str.Short(text+end, n)
	keys, wide := fitting(hints, n-str.Size(text)-1)
	line := strings.TrimRight(icon+" "+text+str.Spaces(n-str.Size(text)-wide)+keys, " ")
	if f.surfaces() {
		line = ui.On("  "+line, f.Width, ui.Chip)
	}
	if f.View.Step == pastLine {
		line = ui.Tint(line, 0, f.Width)
	}
	return ui.Clickable("do:done", line)
}

// fitting gives the keys that fit in room, the last ones first, and how wide they are.
func fitting(hints []ui.Hint, room int) (keys string, wide int) {
	for i := len(hints) - 1; i >= 0; i-- {
		h := hints[i]
		size := str.Size(h.Key+" "+h.Does) + 3*min(1, wide)
		if h.Key == "" {
			continue
		}
		if wide+size > room {
			break
		}
		keys, wide = ui.Paint(h.Key, "title")+ui.Paint(" "+h.Does, "dim")+str.Spaces(3*min(1, wide))+keys, wide+size
	}
	return
}

// offer is a line to click. how says so, if there is room for all of it.
func (f Frame) offer(does, what, how string) string {
	if str.Size(what+how) <= f.Width {
		what += how
	}
	return ui.Clickable(does, ui.Paint(str.Short(what, f.Width), "accent"))
}

// foot is what always shows below the list. sections and steps: how many are done and left out of it.
func (f Frame) foot(sections, steps int) []string {
	foot := []string{""}
	if f.Unread > 0 {
		text := "● " + str.Plural(f.Unread, "unread note")
		if !f.Heard {
			text += ": nothing is listening"
		}
		foot = append(foot, ui.Paint(str.Short(text, f.Width), "warn"))
	}
	if f.Quiet > 0 {
		foot = append(foot, ui.Paint(str.Short("● "+str.Plural(f.Quiet, "note")+" picked up, no change or reply since", f.Width), "warn"))
	}
	if f.Newer != "" && f.Height > 12 {
		foot = append(foot, f.offer("do:upgrade", "↑ tldp "+f.Newer+" is out", ": click here, or upgrade from the menu"))
	}
	if f.Edited && f.Height > 12 {
		foot = append(foot, f.offer("do:convert", "↑ tldp can keep these steps", ": click here, or see the menu"))
	}
	if sections+steps > 0 {
		foot = append(foot, f.past(sections, steps))
		if f.surfaces() && ui.Look != "glass" {
			foot = append(foot, "") // sets the scratch pad apart, as the edge of its card does in glass
		}
	}
	return slices.Concat(foot, f.browser(), f.scratch(), f.Footer)
}

// tabs gives the tabs, or none if there is too little to separate or no room to spare.
func (f Frame) tabs(o overview) []Tab {
	tabs, enough := []Tab{{Name: "All"}}, 3
	styled := func(style string, yes bool) string {
		if yes {
			return style
		}
		return ""
	}
	if len(o.now) > 0 {
		tabs, enough = append(tabs, Tab{Name: "Now"}), enough+1
	}
	if len(f.Team) > 0 {
		tabs = append(tabs, Tab{"Agents", strconv.Itoa(len(f.Team)), styled("warn", len(f.wants()) > 0)})
	}
	if len(o.live) > 0 && len(f.Live) > 0 {
		tabs = append(tabs, Tab{"Live", "", styled("bad", o.broken)})
	}
	if len(f.Jobs) > 0 {
		tabs = append(tabs, Tab{"Scheduled", strconv.Itoa(len(f.Jobs)), str.Or(styled("bad", f.gone()), styled("warn", mentionsYou(o.own)))})
	}
	for _, s := range o.parts {
		if s.Finished() && !(f.View.All && s.Name == f.View.Tab) {
			continue
		}
		t := Tab{Name: s.Name, Style: styled("warn", mentionsYou(s.Lines))}
		if done, said, all := status.Marks(s.Lines); all > 0 {
			t.Count = fmt.Sprintf("%d/%d", done+said, all)
		}
		tabs = append(tabs, t)
	}
	for _, s := range o.logs { // these show nowhere else
		tabs, enough = append(tabs, Tab{Name: s.Name, Style: "dim"}), 0
	}
	if !f.View.All && (len(tabs) < enough || f.Height < 14) {
		return nil
	}
	return tabs
}

func mentionsYou(lines []string) bool { return strings.Contains(strings.Join(lines, "\n"), "(you)") }

// choose gives what a tab shows: finished lines, and the part of STATUS.md below them.
func (o overview) choose(tab string) (above, doc []string) {
	gap := make([]string, min(1, len(o.doing))) // an empty line beside it, if it is there
	switch {
	case tab == "Now":
		return slices.Concat(o.doing, gap, o.now), nil
	case tab == "Agents" && o.team != nil:
		return o.team, nil
	case tab == "Live":
		return o.live, nil
	case tab == "Scheduled" && o.planned != nil:
		return o.planned, nil
	case tab != "All":
		for _, s := range slices.Concat(o.parts, o.logs) {
			if s.Name == tab {
				return nil, slices.Concat([]string{"## " + s.Name}, s.Lines)
			}
		}
	}
	return slices.Concat(o.team, o.live, o.planned, gap, o.doing), o.status
}

// body puts the steps under what is above them. When that is too long, the finished ones are left out: folded says how many.
func (f Frame) body(above, doc []string, room int) (body []string, folded int) {
	draw := func(fold bool) []string {
		return f.dress(slices.Concat(above, []string{""}, steps(doc, f.inner().Width, f.Known, f.spin, fold)))
	}
	body = draw(false)
	if done, said, _ := status.Marks(doc); done+said > 0 && len(body) > room && !f.View.All {
		return draw(true), done + said
	}
	return body, 0
}

// offer updates the tabs there are. A chosen one that is gone falls back to All.
func (v *View) offer(tabs []Tab) {
	v.Tabs = nil
	for _, t := range tabs {
		v.Tabs = append(v.Tabs, t.Name)
	}
	if !slices.Contains(v.Tabs, v.Tab) {
		v.Tab, v.All = "All", false
	}
}

// window finds the steps in the body, marks the chosen one, and gives the part that fits in room.
func (v *View) window(body []string, n, room int) []string {
	v.Steps, v.Rows = nil, nil
	end := 0 // the last row of the chosen step
	for i, l := range body {
		k := stepOf(l)
		if k < 0 {
			continue
		}
		if len(v.Steps) == 0 || v.Steps[len(v.Steps)-1] != k {
			v.Steps, v.Rows = append(v.Steps, k), append(v.Rows, i)
		}
		if k == v.Step {
			end = i
			body[i] = ui.Tint(l, 0, n)
		}
	}
	if start := slices.Index(v.Steps, v.Step); v.Follow && start >= 0 {
		v.Scroll = max(min(v.Scroll, v.Rows[start]), end-room+2)
	}
	v.Follow, v.Most = false, 0
	if len(body) <= room || room <= 1 {
		return body[:min(len(body), room)]
	}
	shown := room - 1 // the last line says how much is out of sight
	v.Most = len(body) - shown
	v.Scroll = max(0, min(v.Scroll, v.Most))
	more := []string{}
	if v.Scroll > 0 {
		more = append(more, ui.Clickable("do:page_up", ui.Paint(fmt.Sprintf("↑ %d above", v.Scroll), "dim")))
	}
	if below := v.Most - v.Scroll; below > 0 {
		more = append(more, ui.Clickable("do:page_down", ui.Paint(fmt.Sprintf("↓ %d more", below), "dim")))
	}
	return slices.Concat(body[v.Scroll:v.Scroll+shown], []string{strings.Join(more, "  ")})
}
