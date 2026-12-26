package pane

import (
	"regexp"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

const fresh = 15 // seconds for which a change stands out

var waiting = regexp.MustCompile(`(?i)running|queued|progress|pending`)

// prCard is two lines: linked number and title, then the facts (wrapped between facts when the pane is narrow).
func prCard(e *checks.Entry, ref string, n int, now float64, spin string) []string {
	url := prURL(ref)
	recent := e.Since > 0 && now-e.Since < fresh
	if e.Value() == "merged" && e.Code == 0 && !recent {
		return []string{mergedLine(e, url, n, now)}
	}
	parts := strings.Split(str.Or(str.Or(e.Value(), e.Error), "loading"), str.Sep)
	styles := partStyles(e, parts)
	style, icon := "dim", ui.Icons["dim"] // of the worst one
	for _, x := range [][2]string{{"alarm", "bad"}, {"warn", "warn"}, {"good", "good"}} {
		if slices.Contains(styles, x[0]) {
			style, icon = x[0], ui.Icons[x[1]]
			break
		}
	}
	line := ui.Paint(icon, style) + " " + ui.Hyper(ui.Paint(str.First(e.Label, n-2), "link"), url)
	if left := n - str.Size(e.Label) - 3; left > 1 {
		line += " " + str.Short(e.Extra, left)
	}
	facts := factRows{n: n}
	for i, p := range parts {
		text := p
		if p == "checks running" {
			text = spin + " " + p
		}
		drawn := ui.Paint(text, styles[i])
		if recent && e.Moved[p] {
			drawn = "\033[7m" + drawn + "\033[0m"
		}
		facts.add(drawn, str.Size(text))
	}
	if e.Since > 0 {
		t := str.Ago(now-e.Since) + " ago"
		facts.add(ui.Paint(t, "dim"), str.Size(t))
	}
	if e.Fails > 0 && e.Value() != "" {
		facts.add(ui.Paint(cantRefresh, "dim"), str.Size(cantRefresh))
	}
	return append([]string{line}, facts.rows...)
}

func prURL(ref string) string {
	m := checks.PRRef.FindStringSubmatch(ref)
	return ui.PRURL(m[1], m[2], m[3])
}

const cantRefresh = "can't refresh"

// partStyles colours a PR's facts, or all of them alike when they couldn't be read.
func partStyles(e *checks.Entry, parts []string) (styles []string) {
	for _, p := range parts {
		switch {
		case e.Code != 0 || e.Value() == "" && e.Error != "":
			styles = append(styles, "alarm")
		case e.Value() == "":
			styles = append(styles, "dim")
		default:
			styles = append(styles, checks.PartStyle(p))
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
	if len(f.rows) == 0 || f.used+str.Size(str.Sep)+wide > f.n {
		f.rows, f.used = append(f.rows, "  "+drawn), 2+wide
		return
	}
	f.rows[len(f.rows)-1] += ui.Paint(str.Sep, "dim") + drawn
	f.used += str.Size(str.Sep) + wide
}

// mergedLine keeps a finished PR to one line.
func mergedLine(e *checks.Entry, url string, n int, now float64) string {
	facts := " merged"
	if e.Since > 0 {
		facts += str.Sep + str.Ago(now-e.Since) + " ago"
	}
	label := str.First(e.Label, n-2)
	line := ui.Paint(ui.Icons["good"], "good") + " " + ui.Hyper(ui.Paint(label, "dim"), url)
	if e.Extra != "" {
		facts += "  " + e.Extra
	}
	return line + ui.Paint(str.Short(facts, max(0, n-2-str.Size(label))), "dim")
}

// checkLine draws a check that isn't a PR.
func checkLine(e *checks.Entry, pad, n int, known map[string]string, now float64, spin string) string {
	val, code := e.Value(), e.Code
	if e.Val == nil {
		val, code = e.Error, 1
	}
	c := checks.Colour(e.Cmd, val, code)
	icon, room, stale := ui.Icons[c], max(8, n-pad-10), e.Fails > 0 && e.Val != nil
	if c == "warn" && waiting.MatchString(val) {
		icon = spin
	}
	if stale {
		room = max(8, room-15)
	}
	line := ui.Paint(icon, c) + " " + ui.Fit(e.Label, n-2, known, "") + str.Spaces(pad-str.Size(e.Label)+2)
	if e.Since > 0 && now-e.Since < fresh {
		line += "\033[7m"
	}
	line += ui.Paint(str.Short(val, room), c) + "\033[0m"
	if e.Since > 0 {
		line += ui.Paint("  "+str.Ago(now-e.Since), "dim")
	}
	if stale {
		line += ui.Paint("  "+cantRefresh, "dim")
	}
	return line
}
