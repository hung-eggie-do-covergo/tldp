package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var stepRow = regexp.MustCompile(`^\s*(?:[-*] )?\[([ x~])\]`)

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

func readStatus(d string) []string {
	lines := splitLines(read(filepath.Join(d, "STATUS.md")))
	for i := range lines {
		lines[i] = clean(lines[i])
	}
	return lines
}

func titleOf(status []string, other string) string {
	for _, l := range status {
		if strings.HasPrefix(l, "# ") {
			return strings.TrimLeft(l, "# ")
		}
	}
	return other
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

// forYou counts what waits on the human.
func forYou(status []string) (n int) {
	for _, l := range status {
		if m := stepRow.FindStringSubmatch(l); strings.Contains(l, "(you)") && (m == nil || m[1] != "x") {
			n++
		}
	}
	return
}

const stale = 30 * 60 // seconds after which steps that nobody edited are worth a mention

// stepsAge gives the seconds since STATUS.md was edited, or 0 if no step is open.
func stepsAge(d string) float64 {
	info, err := os.Stat(filepath.Join(d, "STATUS.md"))
	if done, all := marks(readStatus(d)); err != nil || done == all {
		return 0
	}
	return time.Since(info.ModTime()).Seconds()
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
