package main

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const zoneMark = "tldp:"

// zone makes text clickable. The mark travels inside the line as a link and is taken out before the line is shown.
func zone(does, text string) string {
	return "\033]8;;" + zoneMark + does + "\033\\" + text + "\033]8;;\033\\"
}

// Zone is a clickable part of the screen: a row, and columns from (included) to (not included).
type Zone struct {
	Row, From, To int
	Does          string
}

// Mouse is a click, its release, a drag or a turn of the wheel, and what is under it ("" for nothing).
type Mouse struct {
	Kind, Does string
	By, X      int // By: lines the wheel moved
}

// findZones takes the marks out of the lines and says where they were. Real links stay, and are zones too.
func findZones(lines []string) (zones []Zone) {
	for row, line := range lines {
		if !strings.Contains(line, "\033]8;;") {
			continue
		}
		var out strings.Builder
		at, from, does := 0, 0, ""
		for i := 0; i < len(line); {
			if rest, ok := strings.CutPrefix(line[i:], "\033]8;;"); ok {
				url, _, closed := strings.Cut(rest, "\033\\")
				if !closed {
					break
				}
				if does != "" && at > from {
					zones = append(zones, Zone{row, from, at, does})
				}
				code := line[i : i+len("\033]8;;")+len(url)+len("\033\\")]
				ours := strings.HasPrefix(url, zoneMark) || url == "" && !strings.HasPrefix(does, "open:")
				if from, does = at, strings.TrimPrefix(url, zoneMark); url != "" && !ours {
					does = "open:" + url
				}
				if !ours {
					out.WriteString(code)
				}
				i += len(code)
				continue
			}
			if line[i] == '\033' {
				if end := strings.IndexByte(line[i:], 'm'); end > 0 {
					out.WriteString(line[i : i+end+1])
					i += end + 1
					continue
				}
			}
			ch, n := utf8.DecodeRuneInString(line[i:])
			out.WriteString(line[i : i+n])
			at += columns(ch)
			i += n
		}
		lines[row] = out.String()
	}
	return
}

var (
	mouseEvent = regexp.MustCompile(`\x1b\[<(\d+);(\d+);(\d+)([Mm])`)
	mouseStart = regexp.MustCompile(`\x1b\[<[\d;]*$`) // the rest comes with the next read
)

// mouse handles one report: keys and links here, the rest by the page.
func (s *Screen) mouse(button, x, y int, down bool) {
	s.pointer = Pointer{x, y, time.Now()}
	e := Mouse{X: x - 1}
	for _, z := range s.zones {
		if z.Row == y-1 && z.From <= e.X && e.X < z.To {
			e.Does = z.Does
		}
	}
	switch {
	case button&^1 == 64:
		e.Kind, e.By = "wheel", 6*(button&1)-3
	case button == 32:
		e.Kind = "drag"
	case button == 0 && down:
		e.Kind, s.near = "click", true
	case button == 0:
		e.Kind = "release"
	default: // other buttons, and clicks with a key held, which are the terminal's
		return
	}
	if e.Kind == "click" {
		if spec, ok := strings.CutPrefix(e.Does, "key:"); ok {
			for _, name := range strings.Fields(spec) {
				k := Key{Name: name}
				if name == "space" {
					k.Char = " "
				} else if size(name) == 1 {
					k.Char = name
				}
				s.page.typed([]Key{k})
			}
			return
		}
		if url, ok := strings.CutPrefix(e.Does, "open:"); ok {
			browse(url)
			return
		}
	}
	s.page.pointed(e)
}

// Pointer is where the mouse was last seen, counted from 1; X is 0 when it is not over the screen.
type Pointer struct {
	X, Y int
	Seen time.Time
}

// hover tints what a click would hit.
func (s *Screen) hover(lines []string) {
	// Nothing reports the mouse leaving, so without focus the tint fades by itself.
	if s.pointer.X == 0 || !s.near && time.Since(s.pointer.Seen) > 2*time.Second {
		return
	}
	for _, z := range s.zones {
		if z.Row != s.pointer.Y-1 || s.pointer.X <= z.From || s.pointer.X > z.To || !s.page.clickable(z.Does) {
			continue
		}
		for _, same := range s.zones { // a row can take several lines
			if same == z || same.Does == z.Does && (strings.HasPrefix(z.Does, "row:") || strings.HasPrefix(z.Does, "step:")) {
				lines[same.Row] = tint(lines[same.Row], same.From, same.To)
			}
		}
		return
	}
}

var parts = regexp.MustCompile(`\x1b\]8;;[^\x1b]*\x1b\\|\x1b\[[\d;]*m|[\s\S]`)

// tint puts the hover colour behind columns from (included) to (not included).
func tint(line string, from, to int) string {
	var out strings.Builder
	at, on, style, code := 0, false, "", "\033["+inkOf["hover"]+"m"
	for _, p := range parts.FindAllString(line, -1) {
		if p[0] != '\033' {
			if in := from <= at && at < to; in != on {
				if on = in; on {
					out.WriteString(code)
				} else {
					out.WriteString("\033[0m" + style)
				}
			}
			ch, _ := utf8.DecodeRuneInString(p)
			at += columns(ch)
		} else if p[1] == '[' {
			if style += p; p == "\033[0m" {
				style = ""
			}
			if on {
				p += code
			}
		}
		out.WriteString(p)
	}
	if on {
		out.WriteString("\033[0m")
	}
	return out.String()
}

// always says whether a zone works in every mode: keys and links do.
func always(does string) bool {
	return strings.HasPrefix(does, "key:") || strings.HasPrefix(does, "open:")
}

func (p *Pane) clickable(does string) bool {
	menu := p.mode == "panel" || p.mode == "theme"
	return always(does) || p.mode == "" || p.mode == "ask" && strings.HasPrefix(does, "ask:") || menu && strings.HasPrefix(does, "row:")
}

func (p *Picker) clickable(string) bool { return true }

func (r *Reviewer) clickable(does string) bool { return always(does) || r.mode == "" }

// number gives the i of a zone such as "row:i", or -1.
func (e Mouse) number(kind string) int {
	if text, ok := strings.CutPrefix(e.Does, kind+":"); ok {
		if n, err := strconv.Atoi(text); err == nil {
			return n
		}
	}
	return -1
}

// canPress says whether a key hint names keys, and not a group of them such as ↑↓.
func canPress(key string) bool {
	for _, k := range strings.Fields(key) {
		if _, err := parseKeys(k, nil); err != nil {
			return false
		}
	}
	return key != ""
}

func (p *Pane) pointed(e Mouse) {
	row, tab, step := e.number("row"), e.number("tab"), e.number("step")
	answer := e.number("ask")
	action, does := strings.CutPrefix(e.Does, "do:")
	switch {
	case p.mode == "panel" || p.mode == "theme":
		switch {
		case e.Kind == "wheel" && e.By < 0:
			p.write(Key{Name: "up"}, false)
		case e.Kind == "wheel":
			p.write(Key{Name: "down"}, false)
		case e.Kind != "click" || e.Does == "none":
		case row < 0:
			p.write(Key{Name: "esc"}, false)
		case p.mode == "theme" && row != p.pick: // shows it; a second click keeps it
			if found := p.choices(); row < len(found) {
				p.pick = row
				p.preview(arg(found[row].Args, "name"))
			}
		default:
			p.pick = row
			p.write(Key{Name: "enter"}, false)
		}
	case e.Kind == "click" && answer >= 0 && p.asked != nil && !p.typing():
		again := p.mode == "ask" && p.pick == answer
		if p.enter("ask"); again {
			p.pick = answer
			p.answer()
		} else {
			p.pick = answer
		}
	case e.Kind == "wheel":
		p.view.Scroll = max(0, min(p.view.Scroll+e.By, p.view.Most))
	case e.Kind != "click" || p.mode != "":
	case tab >= 0 && tab < len(p.view.Tabs):
		p.view.Tab, p.view.Scroll, p.step = p.view.Tabs[tab], 0, nil
	case does:
		p.do(action, nil)
	case step >= 0:
		again := p.step != nil && p.step.At == step
		if p.step = stepAt(p.status, step); again || e.X < 2 { // the box itself, or a second click
			p.ask("tick")
		}
	default:
		p.step = nil
	}
}

func (p *Picker) pointed(e Mouse) {
	if e.Kind == "wheel" {
		p.at = max(0, min(p.at+e.By/3, len(p.trees)-1))
	} else if row := e.number("row"); e.Kind == "click" && row >= 0 && row < len(p.trees) {
		p.over, p.picked = true, p.trees[row]
	}
}

func (r *Reviewer) pointed(e Mouse) {
	if r.mode == "help" && e.Kind == "click" {
		r.mode = ""
		return
	}
	if r.mode != "" || len(r.rows) == 0 {
		return
	}
	if e.Kind == "release" {
		r.from = -1
		return
	}
	r.said = ""
	if e.Kind == "wheel" {
		r.at = max(0, min(r.at+e.By, len(r.rows)-1))
		return
	}
	row := e.number("row")
	if row < 0 || row >= len(r.rows) {
		return
	}
	if e.Kind == "drag" {
		if r.from >= 0 && (row != r.from || r.mark >= 0) {
			r.mark, r.at = r.from, row
		}
		return
	}
	again := row == r.at && r.mark < 0
	if r.rows[row].Pair != nil {
		left := e.X <= (r.width-2)/2
		again, r.onLeft = again && left == r.onLeft, left
	}
	r.at, r.from, r.mark = row, row, -1
	if isFile(r.rows[row]) {
		r.from = -1
		r.press("space")
	} else if again {
		r.press("c")
	}
}
