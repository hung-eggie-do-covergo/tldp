package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	spinner = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	resting = "○○○◎◉◎" // an idle agent: slow, but visibly alive
)

// agentLine says which agent this belongs to, what it is doing, and whether a note would wake it.
func agentLine(who *Who, heard, blind bool, n int, spin, rest string) string {
	if who.New {
		return paint("○", "warn") + paint(first(" no agent yet; start it where you ran tldp", n-1), "warn")
	}
	if who.State == "gone" {
		return paint("✗", "bad") + paint(first(" agent gone; run tldp link in its new terminal", n-1), "bad")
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
	room := n - 2 - size(word) - size(ear) - 2*size(sep)
	if room < 3 {
		return paint(icon, c) + " " + paint(short(word+sep+ear, max(1, n-2)), c)
	}
	name := who.Name
	if size(name) > room {
		name = first(name, room-1) + "…"
	}
	room -= size(name) + size(sep)
	line := paint(icon, c) + " " + name + paint(sep, "dim") + paint(word, c) + paint(sep, "dim") + paint(ear, tone)
	if who.Msg != "" && who.State != "idle" && room > 8 {
		line += paint(sep+short(who.Msg, room), "dim")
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
		name, count := short(name, min(14, n-size(t.Count)-4)), ""
		if t.Count != "" {
			count = " " + t.Count
		}
		wide, room := size(name+count)+2, n
		if len(rows) == 2 {
			room-- // for the …
		}
		if used > 0 && used+wide > room {
			if len(rows) == 2 {
				rows[1] += paint("…", "dim")
				break
			}
			rows, used = append(rows, ""), 0
		}
		used += wide
		row := &rows[len(rows)-1]
		if i == chosen {
			*row += zone(fmt.Sprint("tab:", i), "\033[7m"+paint(" "+name+count+" ", or(t.Style, "title"))+"\033[0m")
			continue
		}
		text := " " + paint(name, or(t.Style, "text"))
		if count != "" {
			text += paint(count, "dim")
		}
		*row += zone(fmt.Sprint("tab:", i), text+" ")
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
	Name, Dir     string
	Status        []string
	Live          []*Entry
	Busy          bool
	Width, Height int
	Now           float64
	Tick          int
	Who           *Who
	Heard, Blind  bool // whether a note wakes the agent, and whether it misses changed checks
	Footer        []string
	View          *View
	OldAfter      float64 // minutes after which the age of the steps is shown; 0 is never
	Jobs          []Job
	Doing         string   // what the agent works on without having marked a step
	Asked         []string // the question the agent waits on

	known map[string]string // set by draw: who owns which repo
	spin  string
}

// overview is the pane's content, ready for the tabs to choose from.
type overview struct {
	status      []string // without the agent's logs, and what is shown as Scheduled
	parts, logs []Section
	live        []string
	broken      bool // a check is
	planned     []string
	own         []string // what the agent itself wrote under Scheduled
	now, doing  []string
}

// draw gives one screen as a list of lines.
func (f Frame) draw() []string {
	if f.View == nil {
		f.View = &View{}
	}
	f.known, f.spin = owners(f.Dir), string([]rune(spinner)[f.Tick%size(spinner)])

	status, logs := cutLogs(f.Status)
	head := f.head(status)
	done, _ := marks(status)
	var o overview
	if len(f.Jobs) > 0 {
		status, o.own = cutSection(status, "Scheduled")
	}
	o.status, o.parts, o.logs = status, sections(status), sections(logs)
	o.live, o.broken = f.live()
	o.planned, o.doing = f.planned(o.own), f.doing()
	o.now = nowLines(slices.Concat(o.parts, []Section{{"", o.own}}), f.Live, f.Width, f.known, f.spin)

	tabs := f.tabs(o)
	f.View.offer(tabs)
	if len(tabs) > 0 {
		head = append(head, tabBar(tabs, slices.Index(f.View.Tabs, f.View.Tab), f.Width)...)
	}
	if len(f.Asked) > 0 {
		head = append(append(head, ""), f.Asked...)
	}
	foot := f.foot()
	head = head[:min(len(head), max(1, f.Height-len(foot)))] // the keys, a note being typed and the menu always show
	room := max(0, f.Height-len(head)-len(foot))

	above, status, done := o.choose(f.View.Tab, done)
	body := f.View.window(f.body(above, status, done, room), f.Width, room)
	blank := make([]string, room-len(body))
	lines := slices.Concat(head, body, blank, foot)
	return lines[max(0, len(lines)-f.Height):] // the footer keeps to the bottom
}

// head is the title, the agent and the progress.
func (f Frame) head(status []string) []string {
	head := []string{fit(titleOf(status, f.Name), f.Width, f.known, "title")}
	if f.Who != nil {
		who := *f.Who
		if f.Doing != "" {
			who.Msg = "" // it has its own line
		}
		rest := []rune(resting)
		head = append(head, zone("do:go", agentLine(&who, f.Heard, f.Blind, f.Width, f.spin, string(rest[f.Tick/2%len(rest)]))))
	}
	if done, all := marks(status); all > 0 {
		head = append(head, f.progress(done, all, forYou(status)))
	}
	return head
}

// progress is the bar, the count, and what fits beside it.
func (f Frame) progress(done, all, mine int) string {
	long := max(5, min(24, f.Width-12))
	full, count := long*done/all, fmt.Sprintf(" %d/%d", done, all)
	line := paint(strings.Repeat("━", full), "good") + paint(strings.Repeat("━", long-full), "dim") + count
	used := long + size(count)
	if mine > 0 && long+20 < f.Width {
		line += paint(sep, "dim") + paint(fmt.Sprintf("%d for you", mine), "warn")
		used += size(sep) + 9
	}
	age := stepsAge(f.Dir)
	if f.OldAfter == 0 || age < f.OldAfter*60 {
		return line
	}
	style := "dim"
	if f.Who != nil && f.Who.State == "working" { // so they should have moved
		style = "warn"
	}
	for _, text := range []string{"updated " + ago(age) + " ago", ago(age) + " old"} {
		if used+size(sep+text) <= f.Width {
			return line + paint(sep, "dim") + paint(text, style)
		}
	}
	return line
}

// live draws the checks: open PRs, merged ones, then the rest. broken says whether one of them is.
func (f Frame) live() (body []string, broken bool) {
	if len(f.Live) == 0 && !f.Busy {
		return
	}
	title := heading("Live", 0, 0, f.Width, f.known)
	if f.Busy {
		title = heading("Live", 0, 0, f.Width-2, f.known) + paint(" "+f.spin, "warn")
	}
	body = []string{"", title}
	pad, others, merged := 0, []*Entry{}, []string{}
	for _, e := range f.Live {
		broken = broken || e.bad()
		ref := prOf(e.Cmd)
		if ref == "" {
			others, pad = append(others, e), max(pad, size(e.Label))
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
		body = append(body, checkLine(e, pad, f.Width, f.known, f.Now, f.spin))
	}
	return
}

func (f Frame) gone() bool { return f.Who != nil && f.Who.State == "gone" }

// planned draws the scheduled tasks, and under the same heading what the agent wrote about them.
func (f Frame) planned(own []string) []string {
	if len(f.Jobs) == 0 {
		return nil
	}
	lines := append([]string{"", heading("Scheduled", 0, 0, f.Width, f.known)}, jobLines(f.Jobs, f.gone(), f.Width, time.UnixMilli(int64(f.Now*1000)))...)
	if len(own) > 0 {
		lines = append(append(lines, ""), steps(own, f.Width, f.known, f.spin, true)...)
	}
	return lines
}

// doing says what the agent works on when no step does.
func (f Frame) doing() []string {
	if f.Doing == "" {
		return nil
	}
	lines := hung(paint(f.spin, "warn"), short(f.Doing, max(8, f.Width-20)), f.Width, nil, "title")
	lines[0] += paint("  not in the list", "dim")
	return lines
}

func (f Frame) foot() []string {
	foot := []string{""}
	if size, seen := unread(f.Dir); size > seen {
		foot = append(foot, paint("● unread note in the inbox", "warn"))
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
	if len(f.Live) > 0 {
		tabs = append(tabs, Tab{"Live", "", styled("bad", o.broken)})
	}
	if len(f.Jobs) > 0 {
		tabs = append(tabs, Tab{"Scheduled", strconv.Itoa(len(f.Jobs)), or(styled("bad", f.gone()), styled("warn", mentionsYou(o.own)))})
	}
	for _, s := range o.parts {
		t := Tab{Name: s.Name, Style: styled("warn", mentionsYou(s.Lines))}
		if done, all := marks(s.Lines); all > 0 {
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
func (o overview) choose(tab string, done int) (above, status []string, _ int) {
	gap := make([]string, min(1, len(o.doing))) // an empty line beside it, if it is there
	switch {
	case tab == "Now":
		return slices.Concat(o.doing, gap, o.now), nil, 0
	case tab == "Live":
		return o.live, nil, 0
	case tab == "Scheduled" && o.planned != nil:
		return o.planned, nil, 0
	case tab != "All":
		for _, s := range slices.Concat(o.parts, o.logs) {
			if s.Name == tab {
				done, _ = marks(s.Lines)
				return nil, slices.Concat([]string{"## " + s.Name}, s.Lines), done
			}
		}
	}
	return slices.Concat(o.live, o.planned, gap, o.doing), o.status, done
}

// body puts the steps under what is above them. When that is too long, finished ones become a count.
func (f Frame) body(above, status []string, done, room int) []string {
	body := slices.Concat(above, []string{""}, steps(status, f.Width, f.known, f.spin, true))
	if len(body) <= room || done == 0 || f.View.All {
		return body
	}
	count := zone("do:done", paint(icons["good"], "good")+" "+paint(fmt.Sprintf("%d done", done), "dim"))
	return slices.Concat(above, []string{"", count}, steps(status, f.Width, f.known, f.spin, false))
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
			body[i] = tint(l+spaces(n-size(clean(l))), 0, n)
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
		more = append(more, zone("do:page_up", paint(fmt.Sprintf("↑ %d above", v.Scroll), "dim")))
	}
	if below := v.Most - v.Scroll; below > 0 {
		more = append(more, zone("do:page_down", paint(fmt.Sprintf("↓ %d more", below), "dim")))
	}
	return slices.Concat(body[v.Scroll:v.Scroll+shown], []string{strings.Join(more, "  ")})
}
