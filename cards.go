package main

import (
	"regexp"
	"slices"
	"strings"
)

const fresh = 15 // seconds for which a change stands out

var (
	icons   = map[string]string{"bad": "✗", "warn": "●", "good": "✓", "dim": "·"}
	waiting = regexp.MustCompile(`(?i)running|queued|progress|pending`)
)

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
		if slices.Contains(styles, x[0]) {
			c, icon = x[0], icons[x[1]]
			break
		}
	}
	if said == "merged" && e.Code == 0 && !(e.Since > 0 && now-e.Since < fresh) {
		return []string{mergedLine(e, m, n, now)}
	}
	line := paint(icon, c) + " " + hyper(paint(first(e.Label, n-2), "link"), prURL(m[1], m[2], m[3]))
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
	line := paint(icons["good"], "good") + " " + hyper(paint(label, "dim"), prURL(m[1], m[2], m[3]))
	if e.Extra != "" {
		facts += "  " + e.Extra
	}
	return line + paint(short(facts, max(0, n-2-size(label))), "dim")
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
