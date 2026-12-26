package pane

import (
	"fmt"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/session"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// jobLines draws the schedule: when, then what in at most two lines.
func jobLines(jobs []session.Job, gone bool, n int, now time.Time) (lines []string) {
	for _, j := range jobs {
		when, note, tone := session.DayAndTime(j.Next, now), session.In(j.Next.Sub(now)), "dim"
		if !j.Next.After(now) {
			note, tone = "due, runs when the agent is free", "warn"
		}
		if j.Cron != "" {
			note += str.Sep + "repeats"
		}
		if gone {
			note, tone = "won't run: the agent has exited", "bad"
		}
		when = str.Short(when, n)
		line := ui.Paint(when, "accent")
		if room := n - str.Size(when) - 2; room > 3 {
			line += "  " + ui.Paint(str.Short(note, room), tone)
		}
		lines = append(lines, line)
		text := str.Fold(strings.Join(strings.Fields(str.Clean(strings.ReplaceAll(j.Text, "\n", " "))), " "), max(6, n-2))
		for i, l := range text {
			if i == 1 && len(text) > 2 {
				l = str.Short(l+" …", max(6, n-2))
			}
			if i < 2 {
				lines = append(lines, "  "+l)
			}
		}
	}
	return
}

// nowLines answers three questions: what waits on the human, what is broken, and what is being done or comes next.
func nowLines(parts []status.Section, live []*checks.Entry, n int, known map[string]string, spin string) (body []string) {
	groups, touch := [4][]string{}, func(rows []string) []string { return rows }
	add := func(group int, icon, text, where, style string) {
		if str.Size(text)+str.Size(where)+5 <= n && where != "" {
			text += "  "
		} else {
			where = ""
		}
		rows := hung(icon, text, n-str.Size(where), known, style)
		rows[0] += ui.Paint(where, "dim")
		groups[group] = append(groups[group], touch(rows)...)
	}
	for _, s := range parts {
		next := false
		for _, l := range s.Lines {
			l, touch = touchable(l)
			at := status.StepRow.FindStringSubmatchIndex(l)
			mark, text := byte(0), strings.TrimPrefix(strings.TrimSpace(l), "- ")
			if at != nil {
				mark, text = l[at[2]], strings.TrimSpace(l[at[1]:])
			}
			switch {
			case mark == 'x', mark == '?':
			case strings.Contains(l, "(you)"):
				add(0, yoursMark+ui.Paint("●", "warn"), spoken(text), "", "warn")
			case mark == '~':
				add(2, ui.Paint(spin, "warn"), text, s.Name, "title")
			case mark == ' ' && !next:
				next = true
				add(3, ui.Paint("○", "dim"), text, s.Name, "")
			}
		}
	}
	for _, e := range live {
		if e.Bad() {
			facts := []string{}
			for _, p := range strings.Split(str.Or(e.Value(), e.Error), str.Sep) {
				if !checks.IsPR(e.Cmd) || checks.PartStyle(p) == "alarm" {
					facts = append(facts, p)
				}
			}
			groups[1] = append(groups[1], ui.Paint("✗", "bad")+" "+ui.Fit(e.Label, n-2, known, "")+ui.Paint(str.Short("  "+strings.Join(facts, str.Sep), max(0, n-2-str.Size(e.Label))), "bad"))
		}
	}
	for i, name := range []string{"Needs you", "Broken", "Doing", "Next"} {
		if len(groups[i]) > 0 {
			body = append(append(body, "", heading(name, 0, 0, 0, n, known)), groups[i]...)
		}
	}
	return
}

// steps draws STATUS.md below its title. fold leaves out the finished ones.
// Bright is still to do, yellow is moving or waits on the human, dim is done or background.
func steps(doc []string, n int, known map[string]string, spin string, fold bool) (body []string) {
	background := true // prose above the first heading, and sections that hold no steps
	for i, l := range doc {
		l, touch := touchable(l)
		at := status.StepRow.FindStringSubmatchIndex(l)
		if strings.HasPrefix(l, "# ") || at != nil && (l[at[2]] == 'x' || l[at[2]] == '?') && fold {
			continue
		}
		yours := strings.Contains(l, "(you)")
		switch {
		case at != nil:
			icon, style := ui.Paint("○", "dim"), ""
			switch l[at[2]] {
			case 'x':
				icon, style = ui.Paint("✓", "good"), "dim"
			case '?':
				icon, style = ui.Paint(saidIcon, "accent"), "dim"
			case '~':
				icon, style = ui.Paint(spin, "warn"), "title"
			}
			text := strings.TrimLeft(l[at[1]:], " ")
			if yours && l[at[2]] != 'x' {
				icon, text, style = yoursMark+ui.Paint("●", "warn"), spoken(text), "warn"
			}
			body = append(body, touch(hung(icon, text, n, known, style))...)
		case strings.HasPrefix(l, "#"):
			name, rest := strings.TrimLeft(l, "# "), doc[i+1:]
			for k, x := range rest {
				if strings.HasPrefix(x, "#") {
					rest = rest[:k]
					break
				}
			}
			ticked, said, all := status.Marks(rest)
			background = all == 0 && !strings.HasPrefix(strings.ToLower(name), "wait")
			body = append(body, heading(name, ticked, said, all, n, known))
		case yours:
			body = append(body, touch(hung(yoursMark+ui.Paint("●", "warn"), spoken(strings.TrimPrefix(strings.TrimLeft(l, " "), "- ")), n, known, "warn"))...)
		default:
			style, hang := "", len(l)-len(strings.TrimLeft(l, " "))
			if background {
				style = "dim"
			}
			if strings.HasPrefix(l, "- ") {
				hang = 2
			}
			body = append(body, ui.Wrap(l, n, known, style, hang)...)
		}
	}
	for len(body) > 0 && body[0] == "" {
		body = body[1:]
	}
	return
}

// hung wraps text beside an icon.
func hung(icon, text string, n int, known map[string]string, style string) (rows []string) {
	proof := false // from its mark on, the text is the step's proof
	for i, row := range ui.Wrap(text, n-2, known, style, 0) {
		before, after, here := strings.Cut(row, proofMark)
		if proof {
			row = ui.Paint(str.Clean(row), "dim")
		} else if here {
			proof, row = true, before+"\033[0m "+ui.Paint(str.Clean(after), "dim")
		}
		if i > 0 {
			icon = strings.Repeat(yoursMark, strings.Count(icon, yoursMark)) + " "
		}
		rows = append(rows, icon+" "+row)
	}
	return
}

// heading draws a section's name on a line that ends in how far it is.
func heading(name string, done, said, all, n int, known map[string]string) string {
	count, style, tone := "", "title", "dim"
	switch {
	case all > 0 && done == all:
		count, style, tone = " ✓ done", "dim", "good"
	case all > 0 && done+said == all:
		count, style, tone = " "+saidIcon+" said done", "dim", "accent"
	case all > 0:
		count, tone = fmt.Sprintf(" %d/%d", done+said, all), "title"
	}
	room := n - str.Size(count) - 1
	if room < 12 {
		return headMark + ui.Fit(name, n, known, style)
	}
	name = str.Short(name, room)
	return headMark + ui.Fit(name, room, known, style) + " " + ui.Rule(room-str.Size(name)) + ui.Paint(count, tone)
}
