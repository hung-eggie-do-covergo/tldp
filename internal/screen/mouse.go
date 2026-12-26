package screen

import (
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// mouse handles one report: keys and links here, the rest by the page.
func (s *Screen) mouse(button, x, y int, down bool) {
	s.Pointer = Pointer{x, y, time.Now()}
	e := ui.Mouse{X: x - 1}
	for _, z := range s.Zones {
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
		e.Kind, s.Near = "click", true
	case button == 0:
		e.Kind = "release"
	default: // other buttons, and clicks with a key held, which are the terminal's
		return
	}
	if e.Kind == "click" {
		if spec, ok := strings.CutPrefix(e.Does, "key:"); ok {
			for _, name := range strings.Fields(spec) {
				k := ui.Key{Name: name}
				if name == "space" {
					k.Char = " "
				} else if str.Size(name) == 1 {
					k.Char = name
				}
				s.Page.Typed([]ui.Key{k})
			}
			return
		}
	}
	if url, ok := strings.CutPrefix(e.Does, "open:"); ok && e.Kind == "click" && ui.Browse(url) == nil {
		return
	}
	s.Page.Pointed(e)
}

// Pointer is where the mouse was last seen, counted from 1; X is 0 when it is not over the screen.
type Pointer struct {
	X, Y int
	Seen time.Time
}

const hoverTime = time.Second

// Hover tints what a click would hit, in a pane with focus. Nothing reports the mouse leaving, so the tint ends by itself.
func (s *Screen) Hover(lines []string, width int) {
	if s.Pointer.X <= 1 || s.Pointer.X >= width { // a mouse just outside is reported in the outermost column
		return
	}
	if !s.Near || time.Since(s.Pointer.Seen) > hoverTime {
		return
	}
	for _, z := range s.Zones {
		if z.Row != s.Pointer.Y-1 || s.Pointer.X <= z.From || s.Pointer.X > z.To || !s.Page.Clickable(z.Does) {
			continue
		}
		for _, same := range s.Zones { // a row can take several lines
			if same == z || same.Does == z.Does && (strings.HasPrefix(z.Does, "row:") || strings.HasPrefix(z.Does, "step:")) {
				lines[same.Row] = ui.Tint(lines[same.Row], same.From, same.To)
			}
		}
		return
	}
}
