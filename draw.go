package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

const (
	spinner = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	resting = "○○○◎◉◎" // an idle agent: slow, but visibly alive
	fresh   = 15       // seconds for which a change stands out
)

var (
	icons   = map[string]string{"bad": "✗", "warn": "●", "good": "✓", "dim": "·"}
	stepRow = regexp.MustCompile(`^\s*(?:[-*] )?\[([ x~])\]`)
	waiting = regexp.MustCompile(`(?i)running|queued|progress|pending`)
	links   = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)|(https?://[^\s)>\]]+)|(?:([\p{L}\p{N}_.-]+)/)?([\p{L}\p{N}_.-]+)#(\d+)`)
	repos   = regexp.MustCompile(`(?:-R |--repo |repos/|pr-state )([\w.-]+)/([\w.-]+)`)
)

// --- text, counted in characters

func size(s string) int { return len([]rune(s)) }

// first gives the first n characters.
func first(s string, n int) string {
	if n <= 0 {
		return ""
	}
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

func last(s string, n int) string {
	r := []rune(s)
	return string(r[max(0, len(r)-max(0, n)):])
}

// short cuts to n characters, the last one a … if something was lost.
func short(s string, n int) string {
	if size(s) <= n {
		return s
	}
	return first(s, n-1) + "…"
}

func spaces(n int) string { return strings.Repeat(" ", max(0, n)) }

func padded(s string, n int) string { return s + spaces(n-size(s)) }

func rule(n int) string { return paint(strings.Repeat("─", max(0, n)), "dim") }

// fold breaks plain text at spaces into rows of n characters.
func fold(s string, n int) (rows []string) {
	row := ""
	for _, word := range strings.Fields(s) {
		if row != "" && size(row)+1+size(word) <= n {
			row += " " + word
			continue
		}
		if room := n - size(row) - 1; row != "" && size(word) > n && room > 0 { // too long for any row, so start it here
			row, word = row+" "+first(word, room), string([]rune(word)[room:])
		}
		if row != "" {
			rows = append(rows, row)
		}
		for ; size(word) > n; word = string([]rune(word)[n:]) {
			rows = append(rows, first(word, n))
		}
		row = word
	}
	if row != "" {
		rows = append(rows, row)
	}
	return
}

// chunks cuts text into pieces of n characters; a full last piece is followed by an empty one, for the cursor.
func chunks(s string, n int) (rows []string) {
	r := []rune(s)
	for ; len(r) >= n; r = r[n:] {
		rows = append(rows, string(r[:n]))
	}
	return append(rows, string(r))
}

// columns says how wide a character is on screen: accents take none, East Asian ones two.
func columns(ch rune) int {
	if ch < 0x300 {
		return 1
	}
	if unicode.In(ch, unicode.Mn, unicode.Me) {
		return 0
	}
	if k := width.LookupRune(ch).Kind(); k == width.EastAsianWide || k == width.EastAsianFullwidth {
		return 2
	}
	return 1
}

// --- links

// owners maps a repo to its owner, learned from the checks; "" holds the most common one.
func owners(d string) map[string]string {
	known, count, best := map[string]string{}, map[string]int{}, 0
	for _, c := range checks(d) {
		for _, m := range repos.FindAllStringSubmatch(c.Cmd, -1) {
			known[m[2]] = m[1]
			count[m[1]]++
		}
	}
	for _, c := range checks(d) { // in order, so a draw goes to the first
		for _, m := range repos.FindAllStringSubmatch(c.Cmd, -1) {
			if count[m[1]] > best {
				best, known[""] = count[m[1]], m[1]
			}
		}
	}
	return known
}

type Segment struct{ Text, URL string }

// inWord says whether s ends in the middle of a word or a path.
func inWord(s string) bool {
	ch, n := utf8.DecodeLastRuneInString(s)
	return n > 0 && (unicode.IsLetter(ch) || unicode.IsNumber(ch) || strings.ContainsRune("_/.-", ch))
}

// segments splits text at its links: markdown links, bare URLs and repo#123.
func segments(text string, known map[string]string) (found []Segment) {
	if !strings.Contains(text, "#") && !strings.Contains(text, "http") {
		return []Segment{{text, ""}}
	}
	done := 0
	for at := 0; at < len(text); {
		m := links.FindStringSubmatchIndex(text[at:])
		if m == nil {
			break
		}
		part := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return text[at+m[2*i] : at+m[2*i+1]]
		}
		from, to := at+m[0], at+m[1]
		label, url := part(0), part(2)+part(3)
		if part(1) != "" {
			label = part(1)
		}
		if repo := part(5); repo != "" {
			if inWord(text[:from]) {
				at = from + len(first(text[from:], 1))
				continue
			}
			owner := part(4)
			if owner == "" {
				owner = known[repo]
			}
			if owner == "" {
				owner = known[""]
			}
			if owner != "" {
				url = fmt.Sprintf("https://github.com/%s/%s/pull/%s", owner, repo, part(6))
			}
		}
		found = append(found, Segment{text[done:from], ""}, Segment{label, url})
		at, done = to, to
	}
	return append(found, Segment{text[done:], ""})
}

// Cell is a character and the link it belongs to.
type Cell struct {
	ch  rune
	url string
}

func cells(text string, known map[string]string) (row []Cell) {
	for _, s := range segments(text, known) {
		for _, ch := range s.Text {
			row = append(row, Cell{ch, s.URL})
		}
	}
	return
}

// ink draws cells: coloured, with clickable links (OSC 8).
func ink(row []Cell, style string) string {
	var out strings.Builder
	for i := 0; i < len(row); {
		j, url := i, row[i].url
		var s strings.Builder
		for ; j < len(row) && row[j].url == url; j++ {
			s.WriteRune(row[j].ch)
		}
		text := s.String()
		if style != "" {
			text = paint(text, style)
		} else if url != "" {
			text = paint(text, "link")
		}
		if url != "" {
			text = "\033]8;;" + url + "\033\\\033[4m" + text + "\033[24m\033]8;;\033\\"
		}
		out.WriteString(text)
		i = j
	}
	return out.String()
}

// fit cuts to n visible characters.
func fit(text string, n int, known map[string]string, style string) string {
	row := cells(text, known)
	if len(row) > n {
		row = append(row[:max(0, n-1)], Cell{'…', ""})
	}
	return ink(row, style)
}

// wrap breaks at spaces into rows of n; rows after the first are indented by hang.
func wrap(text string, n int, known map[string]string, style string, hang int) (rows []string) {
	row, indent := cells(text, known), 0
	for {
		room := max(1, n-indent)
		at := min(room, len(row))
		if len(row) > room {
			for i := room; i > room/2; i-- {
				if row[i].ch == ' ' {
					at = i
					break
				}
			}
		}
		rows = append(rows, spaces(indent)+ink(row[:at], style))
		for row = row[at:]; len(row) > 0 && row[0].ch == ' '; row = row[1:] {
		}
		if len(row) == 0 {
			return
		}
		indent = hang
	}
}

// --- the pane's parts

func ago(secs float64) string {
	switch n := int(math.Max(0, secs)); {
	case n < 60:
		return fmt.Sprintf("%ds", n)
	case n < 3600:
		return fmt.Sprintf("%dm", n/60)
	default:
		return fmt.Sprintf("%dh", n/3600)
	}
}

// prCard is two lines: linked number and title, then the facts (wrapped between facts when the pane is narrow).
func prCard(e *Entry, ref string, n int, now float64, spin string) []string {
	m := prRef.FindStringSubmatch(ref)
	said := e.val()
	if said == "" {
		said = e.Error
	}
	if said == "" {
		said = "loading"
	}
	parts, styles := strings.Split(said, sep), []string{}
	for _, p := range parts {
		style := partStyle(p)
		if e.val() == "" || e.Code != 0 {
			style = "dim"
			if e.Error != "" || e.Code != 0 {
				style = "alarm"
			}
		}
		styles = append(styles, style)
	}
	c, icon := "dim", icons["dim"]
	for _, x := range [][2]string{{"alarm", "bad"}, {"warn", "warn"}, {"good", "good"}} {
		if contains(styles, x[0]) {
			c, icon = x[0], icons[x[1]]
			break
		}
	}
	if said == "merged" && e.Code == 0 && !(e.Since > 0 && now-e.Since < fresh) {
		return []string{mergedLine(e, m, n, now)}
	}
	line := fmt.Sprintf("%s \033]8;;https://github.com/%s/%s/pull/%s\033\\\033[4m%s\033[24m\033]8;;\033\\", paint(icon, c), m[1], m[2], m[3], paint(first(e.Label, n-2), "link"))
	if left := n - size(e.Label) - 3; left > 1 {
		line += " " + short(e.Extra, left)
	}
	lines, row, used := []string{line}, " ", 1
	add := func(drawn string, wide int) {
		wide = min(wide, n-2)
		if used > 1 && used+3+wide > n {
			lines, row, used = append(lines, row), " ", 1
		}
		if used > 1 {
			row, used = row+paint(sep, "dim")+drawn, used+wide+3
		} else {
			row, used = row+" "+drawn, used+wide+1
		}
	}
	for i, p := range parts {
		drawn, wide := p, size(p)
		if p == "checks running" {
			drawn, wide = spin+" "+p, wide+2
		}
		drawn = paint(drawn, styles[i])
		if e.Since > 0 && now-e.Since < fresh && e.Moved[p] {
			drawn = "\033[7m" + drawn + "\033[0m"
		}
		add(drawn, wide)
	}
	if e.Since > 0 {
		t := ago(now-e.Since) + " ago"
		add(paint(t, "dim"), size(t))
	}
	if e.Fails > 0 && e.val() != "" {
		add(paint("can't refresh", "dim"), 13)
	}
	return append(lines, row)
}

// mergedLine keeps a finished PR to one line.
func mergedLine(e *Entry, m []string, n int, now float64) string {
	facts := " merged"
	if e.Since > 0 {
		facts += sep + ago(now-e.Since) + " ago"
	}
	label := first(e.Label, n-2)
	line := paint(icons["good"], "good") + " " + fmt.Sprintf("\033]8;;https://github.com/%s/%s/pull/%s\033\\\033[4m%s\033[24m\033]8;;\033\\", m[1], m[2], m[3], paint(label, "dim"))
	if e.Extra != "" {
		facts += "  " + e.Extra
	}
	return line + paint(short(facts, max(0, n-2-size(label))), "dim")
}

const stale = 30 * 60 // seconds after which steps that nobody edited are worth a mention

// stepsAge gives the seconds since STATUS.md was edited, or 0 if no step is open.
func stepsAge(d string) float64 {
	at := filepath.Join(d, "STATUS.md")
	info, err := os.Stat(at)
	if done, all := marks(splitLines(read(at))); err != nil || done == all {
		return 0
	}
	return time.Since(info.ModTime()).Seconds()
}

// agentLine says which agent this belongs to, what it is doing, and whether a note would wake it.
func agentLine(who *Who, heard, blind bool, n int, spin, rest string) string {
	if who.New {
		return paint("○", "warn") + paint(first(" no agent yet; start one in the terminal you ran tldp in", n-1), "warn")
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

type Section struct {
	Name  string
	Lines []string
}

func marks(lines []string) (done, all int) {
	for _, l := range lines {
		if m := stepRow.FindStringSubmatch(l); m != nil {
			all++
			if m[1] == "x" {
				done++
			}
		}
	}
	return
}

// sections splits STATUS.md at its headings. The part above the first one counts only if it has steps.
func sections(status []string) (kept []Section) {
	found := []Section{{Name: "Steps"}}
	for _, l := range status {
		if strings.HasPrefix(l, "## ") {
			found = append(found, Section{Name: strings.TrimSpace(l[3:])})
		} else if !strings.HasPrefix(l, "# ") {
			s := &found[len(found)-1]
			s.Lines = append(s.Lines, l)
		}
	}
	used := map[string]bool{"All": true, "Now": true, "Live": true}
	for i, s := range found {
		if _, steps := marks(s.Lines); i == 0 && steps == 0 || strings.TrimSpace(strings.Join(s.Lines, "")) == "" {
			continue
		}
		s.Name = or(s.Name, "Untitled")
		name := s.Name
		for n := 2; used[name]; n++ { // each tab is found by its name
			name = fmt.Sprintf("%s %d", s.Name, n)
		}
		used[name] = true
		kept = append(kept, Section{name, s.Lines})
	}
	return
}

var logName = regexp.MustCompile(`(?i)^((work|activity|session|progress|change) ?)?(log|history)s?$`)

// cutLogs takes out what agents write for themselves: it has a tab, and is in no overview.
func cutLogs(status []string) (rest, logs []string) {
	in := false
	for _, l := range status {
		if strings.HasPrefix(l, "## ") {
			in = logName.MatchString(strings.TrimSpace(l[3:]))
		}
		if in {
			logs = append(logs, l)
		} else {
			rest = append(rest, l)
		}
	}
	return
}

// forYou counts what waits on the human.
func forYou(status []string) (n int) {
	for _, l := range status {
		if m := stepRow.FindStringSubmatch(l); strings.Contains(l, "(you)") && (m == nil || m[1] != "x") {
			n++
		}
	}
	return
}

// nowLines answers three questions: what waits on the human, what is broken, and what is being done or comes next.
func nowLines(parts []Section, live []*Entry, n int, known map[string]string, spin string) (body []string) {
	groups, touch := [4][]string{}, func(rows []string) []string { return rows }
	add := func(group int, icon, text, where, style string) {
		if size(text)+size(where)+5 <= n && where != "" {
			text += "  "
		} else {
			where = ""
		}
		rows := hung(icon, text, n-size(where), known, style)
		rows[0] += paint(where, "dim")
		groups[group] = append(groups[group], touch(rows)...)
	}
	for _, s := range parts {
		next := false
		for _, l := range s.Lines {
			l, touch = touchable(l)
			at := stepRow.FindStringSubmatchIndex(l)
			mark, text := byte(0), strings.TrimPrefix(strings.TrimSpace(l), "- ")
			if at != nil {
				mark, text = l[at[2]], strings.TrimSpace(l[at[1]:])
			}
			switch {
			case mark == 'x':
			case strings.Contains(l, "(you)"):
				add(0, paint("●", "warn"), text, "", "warn")
			case mark == '~':
				add(2, paint(spin, "warn"), text, s.Name, "title")
			case mark == ' ' && !next:
				next = true
				add(3, paint("○", "dim"), text, s.Name, "")
			}
		}
	}
	for _, e := range live {
		if e.bad() {
			facts := []string{}
			for _, p := range strings.Split(or(e.val(), e.Error), sep) {
				if !isPR(e.Cmd) || partStyle(p) == "alarm" {
					facts = append(facts, p)
				}
			}
			groups[1] = append(groups[1], paint("✗", "bad")+" "+fit(e.Label, n-2, known, "")+paint(short("  "+strings.Join(facts, sep), max(0, n-2-size(e.Label))), "bad"))
		}
	}
	for i, name := range []string{"Needs you", "Broken", "Doing", "Next"} {
		if len(groups[i]) > 0 {
			body = append(append(body, "", heading(name, 0, 0, n, known)), groups[i]...)
		}
	}
	return
}

// cutSection takes a "## name" section out of the lines.
func cutSection(status []string, name string) (kept, cut []string) {
	inside := false
	for _, l := range status {
		if strings.HasPrefix(l, "#") {
			if inside = strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(l, "## ")), name); inside {
				continue
			}
		}
		if inside && strings.TrimSpace(l) != "" {
			cut = append(cut, l)
		} else if !inside {
			kept = append(kept, l)
		}
	}
	return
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

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// steps draws STATUS.md below its title; done=false leaves finished steps out.
// Bright is still to do, yellow is moving or waits on the human, dim is done or background.
func steps(status []string, n int, known map[string]string, spin string, done bool) (body []string) {
	background := true // prose above the first heading, and sections that hold no steps
	for i, l := range status {
		l, touch := touchable(l)
		at := stepRow.FindStringSubmatchIndex(l)
		if strings.HasPrefix(l, "# ") || at != nil && l[at[2]] == 'x' && !done {
			continue
		}
		yours := strings.Contains(l, "(you)")
		switch {
		case at != nil:
			icon, style := paint("○", "dim"), ""
			switch l[at[2]] {
			case 'x':
				icon, style = paint("✓", "good"), "dim"
			case '~':
				icon, style = paint(spin, "warn"), "title"
			}
			if yours && l[at[2]] != 'x' {
				icon, style = paint("●", "warn"), "warn"
			}
			body = append(body, touch(hung(icon, strings.TrimLeft(l[at[1]:], " "), n, known, style))...)
		case strings.HasPrefix(l, "#"):
			name, rest := strings.TrimLeft(l, "# "), status[i+1:]
			for k, x := range rest {
				if strings.HasPrefix(x, "#") {
					rest = rest[:k]
					break
				}
			}
			ticked, all := marks(rest)
			background = all == 0 && !strings.HasPrefix(strings.ToLower(name), "wait")
			body = append(body, heading(name, ticked, all, n, known))
		case yours:
			body = append(body, touch(hung(paint("●", "warn"), strings.TrimPrefix(strings.TrimLeft(l, " "), "- "), n, known, "warn"))...)
		default:
			style, hang := "", len(l)-len(strings.TrimLeft(l, " "))
			if background {
				style = "dim"
			}
			if strings.HasPrefix(l, "- ") {
				hang = 2
			}
			body = append(body, wrap(l, n, known, style, hang)...)
		}
	}
	for len(body) > 0 && body[0] == "" {
		body = body[1:]
	}
	return
}

// hung wraps text beside an icon.
func hung(icon, text string, n int, known map[string]string, style string) (rows []string) {
	for i, row := range wrap(text, n-2, known, style, 0) {
		if i > 0 {
			icon = " "
		}
		rows = append(rows, icon+" "+row)
	}
	return
}

// heading draws a section's name on a line that ends in how far it is.
func heading(name string, done, all, n int, known map[string]string) string {
	count, style, tone := "", "title", "dim"
	switch {
	case all > 0 && done == all:
		count, style, tone = " ✓ done", "dim", "good"
	case all > 0:
		count, tone = fmt.Sprintf(" %d/%d", done, all), "title"
	}
	room := n - size(count) - 1
	if room < 12 {
		return fit(name, n, known, style)
	}
	name = short(name, room)
	return fit(name, room, known, style) + " " + rule(room-size(name)) + paint(count, tone)
}

// checkLine draws a check that isn't a PR.
func checkLine(e *Entry, pad, n int, known map[string]string, now float64, spin string) string {
	val, code := e.val(), e.Code
	if e.Val == nil {
		val, code = e.Error, 1
	}
	c := colour(val, code)
	icon, room, stale := icons[c], max(8, n-pad-10), e.Fails > 0 && e.Val != nil
	if c == "warn" && waiting.MatchString(val) {
		icon = spin
	}
	if stale {
		room = max(8, room-15)
	}
	line := paint(icon, c) + " " + fit(e.Label, n-2, known, "") + spaces(pad-size(e.Label)+2)
	if e.Since > 0 && now-e.Since < fresh {
		line += "\033[7m"
	}
	line += paint(short(val, room), c) + "\033[0m"
	if e.Since > 0 {
		line += paint("  "+ago(now-e.Since), "dim")
	}
	if stale {
		line += paint("  can't refresh", "dim")
	}
	return line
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
	Jobs          []Job
	Doing         string   // what the agent works on without having marked a step
	Asked         []string // the question the agent waits on
}

// draw gives one screen as a list of lines.
func (f Frame) draw() []string {
	var logs []string
	f.Status, logs = cutLogs(f.Status)
	n, spins, pulse := f.Width, []rune(spinner), []rune(resting)
	known, spin, view := owners(f.Dir), string(spins[f.Tick%len(spins)]), f.View
	if view == nil {
		view = &View{}
	}
	title := f.Name
	for _, l := range f.Status {
		if strings.HasPrefix(l, "# ") {
			title = strings.TrimLeft(l, "# ")
			break
		}
	}
	head := []string{fit(title, n, known, "title")}
	if f.Who != nil {
		who := *f.Who
		if f.Doing != "" {
			who.Msg = "" // it has its own line
		}
		head = append(head, zone("do:go", agentLine(&who, f.Heard, f.Blind, n, spin, string(pulse[f.Tick/2%len(pulse)]))))
	}
	done, all := marks(f.Status)
	if all > 0 {
		long := max(5, min(24, n-12))
		full := long * done / all
		head = append(head, paint(strings.Repeat("━", full), "good")+paint(strings.Repeat("━", long-full), "dim")+fmt.Sprintf(" %d/%d", done, all))
		if mine := forYou(f.Status); mine > 0 && long+20 < n {
			head[len(head)-1] += paint(sep, "dim") + paint(fmt.Sprintf("%d for you", mine), "warn")
			long += size(sep) + 9
		}
		if age := stepsAge(f.Dir); age >= stale {
			if text := sep + "updated " + ago(age) + " ago"; long+size(fmt.Sprintf(" %d/%d", done, all)+text) <= n {
				head[len(head)-1] += paint(text, "dim")
			}
		}
	}

	body, red := []string{}, false
	if len(f.Live) > 0 || f.Busy {
		line := heading("Live", 0, 0, n, known)
		if f.Busy {
			line = heading("Live", 0, 0, n-2, known) + paint(" "+spin, "warn")
		}
		body = append(body, "", line)
		pad, others, finished := 0, []*Entry{}, []string{}
		for _, e := range f.Live {
			red = red || e.bad()
			if ref := prOf(e.Cmd); ref != "" {
				if card := prCard(e, ref, n, f.Now, spin); len(card) == 1 {
					finished = append(finished, card...)
				} else {
					body = append(body, card...)
				}
			} else {
				others, pad = append(others, e), max(pad, size(e.Label))
			}
		}
		body = append(body, finished...)
		if len(others) > 0 && len(others) < len(f.Live) {
			body = append(body, "")
		}
		for _, e := range others {
			body = append(body, checkLine(e, pad, n, known, f.Now, spin))
		}
	}

	gone := f.Who != nil && f.Who.State == "gone"
	planned, mine := []string{}, false
	var own []string
	if len(f.Jobs) > 0 {
		planned = append([]string{"", heading("Scheduled", 0, 0, n, known)}, jobLines(f.Jobs, gone, n, time.UnixMilli(int64(f.Now*1000)))...)
		if f.Status, own = cutSection(f.Status, "Scheduled"); len(own) > 0 { // the agent's own words go under the same heading
			planned = append(append(planned, ""), steps(own, n, known, spin, true)...)
			mine = strings.Contains(strings.Join(own, "\n"), "(you)")
		}
	}

	foot := []string{""}
	if size, seen := unread(f.Dir); size > seen {
		foot = append(foot, paint("● unread note in the inbox", "warn"))
	}
	foot = append(foot, f.Footer...)

	parts, tabs, enough := sections(f.Status), []Tab{{Name: "All"}}, 3 // with fewer there is nothing to separate
	doing := []string{}
	if f.Doing != "" {
		doing = append(hung(paint(spin, "warn"), short(f.Doing, max(8, n-20)), n, nil, "title"), "")
		doing[0] += paint("  not in the list", "dim")
	}
	nowBody := nowLines(append(parts[:len(parts):len(parts)], Section{"", own}), f.Live, n, known, spin)
	if len(nowBody) > 0 {
		tabs, enough = append(tabs, Tab{Name: "Now"}), enough+1
	}
	if len(f.Live) > 0 {
		style := ""
		if red {
			style = "bad"
		}
		tabs = append(tabs, Tab{"Live", "", style})
	}
	if len(f.Jobs) > 0 {
		style := ""
		if gone {
			style = "bad"
		} else if mine {
			style = "warn"
		}
		tabs = append(tabs, Tab{"Scheduled", strconv.Itoa(len(f.Jobs)), style})
	}
	for _, s := range parts {
		t := Tab{Name: s.Name}
		if done, all := marks(s.Lines); all > 0 {
			t.Count = fmt.Sprintf("%d/%d", done, all)
		}
		if strings.Contains(strings.Join(s.Lines, "\n"), "(you)") {
			t.Style = "warn"
		}
		tabs = append(tabs, t)
	}
	if past := sections(logs); len(past) > 0 {
		enough = 0
		for _, s := range past {
			tabs = append(tabs, Tab{Name: s.Name, Style: "dim"})
		}
		parts = append(parts, past...)
	}
	view.Tabs = nil
	if len(tabs) >= enough && f.Height >= 14 { // a short pane has no room to spare
		for _, t := range tabs {
			view.Tabs = append(view.Tabs, t.Name)
		}
	}
	if !contains(view.Tabs, view.Tab) {
		view.Tab = "All"
	}
	if view.Tabs != nil {
		head = append(head, tabBar(tabs, index(view.Tabs, view.Tab), n)...)
	}
	if len(f.Asked) > 0 {
		head = append(append(head, ""), f.Asked...)
	}
	status := f.Status
	if view.Tab == "Now" {
		status, body, done = nil, append(doing, nowBody...), 0
	} else if view.Tab == "Live" {
		status, done = nil, 0
	} else if view.Tab == "Scheduled" && len(f.Jobs) > 0 {
		status, body, done = nil, planned, 0
	} else if view.Tab == "All" {
		if body = append(body, planned...); len(doing) > 0 {
			body = append(append(body, ""), doing[:len(doing)-1]...)
		}
	} else {
		for _, s := range parts {
			if s.Name == view.Tab {
				status, body = append([]string{"## " + s.Name}, s.Lines...), nil
				done, _ = marks(s.Lines)
			}
		}
	}

	head = head[:min(len(head), max(1, f.Height-len(foot)))] // the keys, a note being typed and the menu always show
	room := max(0, f.Height-len(head)-len(foot))
	top := append(body, "")
	body = append(top[:len(top):len(top)], steps(status, n, known, spin, true)...)
	if len(body) > room && done > 0 && !view.All {
		body = append(top[:len(top):len(top)], zone("do:done", paint(icons["good"], "good")+" "+paint(fmt.Sprintf("%d done", done), "dim")))
		body = append(body, steps(status, n, known, spin, false)...)
	}
	view.Steps, view.Rows = nil, nil
	end := 0
	for i, l := range body {
		k := stepOf(l)
		if k < 0 {
			continue
		}
		if len(view.Steps) == 0 || view.Steps[len(view.Steps)-1] != k {
			view.Steps, view.Rows = append(view.Steps, k), append(view.Rows, i)
		}
		if k == view.Step {
			end = i
			body[i] = tint(l+spaces(n-size(clean(l))), 0, n)
		}
	}
	if start := indexInt(view.Steps, view.Step); view.Follow && start >= 0 {
		view.Scroll = max(min(view.Scroll, view.Rows[start]), end-room+2)
	}
	view.Follow = false
	view.Most = 0
	if len(body) > room && room > 1 {
		view.Most = len(body) - room + 1
		at := max(0, min(view.Scroll, view.Most))
		view.Scroll = at
		more := []string{}
		if at > 0 {
			more = append(more, zone("do:page_up", paint(fmt.Sprintf("↑ %d above", at), "dim")))
		}
		if below := len(body) - at - room + 1; below > 0 {
			more = append(more, zone("do:page_down", paint(fmt.Sprintf("↓ %d more", below), "dim")))
		}
		body = append(body[at:at+room-1:at+room-1], strings.Join(more, "  "))
	}
	body = body[:min(len(body), room)]
	lines := append(head, body...)
	for len(lines) < len(head)+room {
		lines = append(lines, "")
	}
	lines = append(lines, foot...)
	return lines[max(0, len(lines)-f.Height):] // the footer keeps to the bottom
}

// Hint is a key and what it does, for the bar at the bottom.
type Hint struct{ Key, Does string }

// bar draws key hints on one line; what doesn't fit is left out, the right side last.
func bar(left, right []Hint, n int) string {
	wide := func(items []Hint) (n int) {
		for _, x := range items {
			n += size(x.Key) + size(x.Does) + 1
		}
		return n + 3*max(0, len(items)-1)
	}
	draw := func(items []Hint) string {
		out := []string{}
		for _, x := range items {
			text := paint(x.Key, "title") + " " + paint(x.Does, "dim")
			if canPress(x.Key) {
				text = zone("key:"+x.Key, text)
			}
			out = append(out, text)
		}
		return strings.Join(out, "   ")
	}
	gap := 0
	if len(right) > 0 {
		gap = 3
	}
	for len(left) > 0 && wide(left)+wide(right)+gap > n {
		left = left[:len(left)-1]
	}
	return draw(left) + spaces(n-wide(left)-wide(right)) + draw(right)
}

// inputBox shows text being typed, under a title.
func inputBox(title, text string, n, rows int) []string {
	title = first(" "+title+" ", n-4)
	lines := chunks(text, max(1, n-3))
	lines = lines[max(0, len(lines)-rows):]
	box := []string{paint("──", "accent") + paint(title, "title") + paint(strings.Repeat("─", max(0, n-2-size(title))), "accent")}
	for i, l := range lines {
		mark := " "
		if i == 0 {
			mark = paint("›", "accent")
		}
		box = append(box, mark+" "+l)
	}
	box[len(box)-1] += paint("▏", "accent")
	return box
}

func indexInt(list []int, x int) int {
	for i, y := range list {
		if x == y {
			return i
		}
	}
	return -1
}
