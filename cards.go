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
	url := prURL(m[1], m[2], m[3])
	recent := e.Since > 0 && now-e.Since < fresh
	if e.val() == "merged" && e.Code == 0 && !recent {
		return []string{mergedLine(e, url, n, now)}
	}
	parts := strings.Split(or(or(e.val(), e.Error), "loading"), sep)
	styles := partStyles(e, parts)
	style, icon := "dim", icons["dim"] // of the worst one
	for _, x := range [][2]string{{"alarm", "bad"}, {"warn", "warn"}, {"good", "good"}} {
		if slices.Contains(styles, x[0]) {
			style, icon = x[0], icons[x[1]]
			break
		}
	}
	line := paint(icon, style) + " " + hyper(paint(first(e.Label, n-2), "link"), url)
	if left := n - size(e.Label) - 3; left > 1 {
		line += " " + short(e.Extra, left)
	}
	facts := factRows{n: n}
	for i, p := range parts {
		text := p
		if p == "checks running" {
			text = spin + " " + p
		}
		drawn := paint(text, styles[i])
		if recent && e.Moved[p] {
			drawn = "\033[7m" + drawn + "\033[0m"
		}
		facts.add(drawn, size(text))
	}
	if e.Since > 0 {
		t := ago(now-e.Since) + " ago"
		facts.add(paint(t, "dim"), size(t))
	}
	if e.Fails > 0 && e.val() != "" {
		facts.add(paint(cantRefresh, "dim"), size(cantRefresh))
	}
	return append([]string{line}, facts.rows...)
}

const cantRefresh = "can't refresh"

// partStyles colours a PR's facts, or all of them alike when they couldn't be read.
func partStyles(e *Entry, parts []string) (styles []string) {
	for _, p := range parts {
		switch {
		case e.Code != 0 || e.val() == "" && e.Error != "":
			styles = append(styles, "alarm")
		case e.val() == "":
			styles = append(styles, "dim")
		default:
			styles = append(styles, partStyle(p))
		}
	}
	return
}

// factRows puts facts side by side in rows of n characters.
type factRows struct {
	n, used int
	rows    []string
}

func (f *factRows) add(drawn string, wide int) {
	wide = min(wide, f.n-2)
	if len(f.rows) == 0 || f.used+size(sep)+wide > f.n {
		f.rows, f.used = append(f.rows, "  "+drawn), 2+wide
		return
	}
	f.rows[len(f.rows)-1] += paint(sep, "dim") + drawn
	f.used += size(sep) + wide
}

// mergedLine keeps a finished PR to one line.
func mergedLine(e *Entry, url string, n int, now float64) string {
	facts := " merged"
	if e.Since > 0 {
		facts += sep + ago(now-e.Since) + " ago"
	}
	label := first(e.Label, n-2)
	line := paint(icons["good"], "good") + " " + hyper(paint(label, "dim"), url)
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
		line += paint("  "+cantRefresh, "dim")
	}
	return line
}
