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
	spinner = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	resting = "○○○◎◉◎" // an idle agent: slow, but visibly alive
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
		wide, room := str.Size(name+count)+2, n
		if !ui.Plain() {
			wide++ // the gap between chips
		}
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
		row := &rows[len(rows)-1]
		if !ui.Plain() {
			chip := ui.On(" "+ui.Paint(name, str.Or(t.Style, "text"))+ui.Paint(count, "dim")+" ", wide-1, ui.Chip)
			if i == chosen {
				chip = "\033[7m" + ui.Paint(" "+name+count+" ", str.Or(t.Style, "link")) + "\033[0m"
			}
			*row += ui.Clickable(fmt.Sprint("tab:", i), chip) + " "
			continue
		}
		if i == chosen {
			*row += ui.Clickable(fmt.Sprint("tab:", i), "\033[7m"+ui.Paint(" "+name+count+" ", str.Or(t.Style, "title"))+"\033[0m")
			continue
		}
		text := " " + ui.Paint(name, str.Or(t.Style, "text"))
		if count != "" {
			text += ui.Paint(count, "dim")
		}
		*row += ui.Clickable(fmt.Sprint("tab:", i), text+" ")
	}
	return rows
}

// View is what the human chose to see; Most and Tabs come out of drawing.
type View struct {
	Tabs         []string
	Tab          string
	Scroll, Most int
	All          bool  // show finished steps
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

	spin string
}

// Facts are what the files of the pane say, apart from the steps.
type Facts struct {
	Known        map[string]string       // who owns which repo
	Age          float64                 // of the steps, in seconds
	Heard, Blind bool                    // whether a note wakes the agent, and whether it misses changed checks
	Unread       int                     // notes
	Proofs       map[string]status.Proof // by the step's id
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
	done, _ := status.Marks(doc)
	var o overview
	if len(f.Jobs) > 0 {
		doc, o.own = status.CutSection(doc, "Scheduled")
	}
	o.status, o.parts, o.logs = doc, status.Sections(doc), status.Sections(logs)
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
	foot := f.foot()
	head = head[:min(len(head), max(1, f.Height-len(foot)))] // the keys, a note being typed and the menu always show
	room := max(0, f.Height-len(head)-len(foot))

	above, doc, done := o.choose(f.View.Tab, done)
	body := f.View.window(f.body(above, doc, done, room), f.Width, room)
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
	box := f
	box.Width = in
	lines, whole := box.aboutLines(text)
	line := func(s string) string { return ui.Paint(s, "dim") }
	rows = []string{line("┌─ ") + ui.Fit(title, in, f.Known, "title") + line(" "+strings.Repeat("─", f.Width-5-str.Size(title))+"┐")}
	for _, l := range lines {
		wide := 0
		for _, ch := range str.Clean(l) {
			wide += str.Columns(ch)
		}
		rows = append(rows, line("│ ")+l+str.Spaces(in-wide)+line(" │"))
	}
	return append(rows, line("└"+strings.Repeat("─", f.Width-2)+"┘")), whole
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
	if done, all := status.Marks(doc); all > 0 {
		head = append(head, f.progress(done, all, status.ForYou(doc)))
	}
	return head
}

// progress is the bar, the count, and what fits beside it.
func (f Frame) progress(done, all, mine int) string {
	most, track := 24, ui.Paint("━", "dim")
	if !ui.Plain() {
		most, track = 52, ui.Edge("━", 1, ui.Track)
	}
	long := max(5, min(most, f.Width-26), min(24, f.Width-12))
	full, count := long*done/all, fmt.Sprintf(" %d/%d", done, all)
	line := ui.Paint(strings.Repeat("━", full), "good") + strings.Repeat(track, long-full) + count
	used := long + str.Size(count)
	if mine > 0 && long+20 < f.Width {
		line += ui.Paint(str.Sep, "dim") + ui.Paint(fmt.Sprintf("%d for you", mine), "warn")
		used += str.Size(str.Sep) + 9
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
	title := heading("Live", 0, 0, f.Width, f.Known)
	if f.Busy {
		title = heading("Live", 0, 0, f.Width-2, f.Known) + ui.Paint(" "+f.spin, "warn")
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
	lines := append([]string{"", heading("Scheduled", 0, 0, f.Width, f.Known)}, jobLines(f.Jobs, f.gone(), f.Width, time.UnixMilli(int64(f.Now*1000)))...)
	if len(own) > 0 {
		lines = append(append(lines, ""), steps(own, f.Width, f.Known, f.spin, true)...)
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

func (f Frame) foot() []string {
	foot := []string{""}
	if f.Unread > 0 {
		text := "● " + str.Plural(f.Unread, "unread note")
		if !f.Heard {
			text += ": nothing is listening"
		}
		foot = append(foot, ui.Paint(str.Short(text, f.Width), "warn"))
	}
	if f.Newer != "" && f.Height > 12 {
		text := "↑ tldp " + f.Newer + " is out: click here, or upgrade from the menu"
		foot = append(foot, ui.Clickable("do:upgrade", ui.Paint(str.Short(text, f.Width), "accent")))
	}
	return append(foot, f.Footer...)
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
		t := Tab{Name: s.Name, Style: styled("warn", mentionsYou(s.Lines))}
		if done, all := status.Marks(s.Lines); all > 0 {
			t.Count = fmt.Sprintf("%d/%d", done, all)
		}
		tabs = append(tabs, t)
	}
	for _, s := range o.logs { // these show nowhere else
		tabs, enough = append(tabs, Tab{Name: s.Name, Style: "dim"}), 0
	}
	if len(tabs) < enough || f.Height < 14 {
		return nil
	}
	return tabs
}

func mentionsYou(lines []string) bool { return strings.Contains(strings.Join(lines, "\n"), "(you)") }

// choose gives what a tab shows: finished lines, the part of STATUS.md below them, and how many of its steps are done.
func (o overview) choose(tab string, done int) (above, doc []string, _ int) {
	gap := make([]string, min(1, len(o.doing))) // an empty line beside it, if it is there
	switch {
	case tab == "Now":
		return slices.Concat(o.doing, gap, o.now), nil, 0
	case tab == "Agents" && o.team != nil:
		return o.team, nil, 0
	case tab == "Live":
		return o.live, nil, 0
	case tab == "Scheduled" && o.planned != nil:
		return o.planned, nil, 0
	case tab != "All":
		for _, s := range slices.Concat(o.parts, o.logs) {
			if s.Name == tab {
				done, _ = status.Marks(s.Lines)
				return nil, slices.Concat([]string{"## " + s.Name}, s.Lines), done
			}
		}
	}
	return slices.Concat(o.team, o.live, o.planned, gap, o.doing), o.status, done
}

// body puts the steps under what is above them. When that is too long, finished ones become a count.
func (f Frame) body(above, status []string, done, room int) []string {
	in := f.inner()
	body := f.dress(slices.Concat(above, []string{""}, steps(status, in.Width, f.Known, f.spin, true)))
	if len(body) <= room || done == 0 || f.View.All {
		return body
	}
	count := ui.Clickable("do:done", ui.Paint(ui.Icons["good"], "good")+" "+ui.Paint(fmt.Sprintf("%d done", done), "dim"))
	return f.dress(slices.Concat(above, []string{"", looseMark + count}, steps(status, in.Width, f.Known, f.spin, false)))
}

// offer updates the tabs there are. A chosen one that is gone falls back to All.
func (v *View) offer(tabs []Tab) {
	v.Tabs = nil
	for _, t := range tabs {
		v.Tabs = append(v.Tabs, t.Name)
	}
	if !slices.Contains(v.Tabs, v.Tab) {
		v.Tab = "All"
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
			body[i] = ui.Tint(l+str.Spaces(n-str.Size(str.Clean(l))), 0, n)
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
