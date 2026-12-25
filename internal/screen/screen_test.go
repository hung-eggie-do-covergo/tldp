package screen

import (
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

type card struct{}

func (card) Typed([]ui.Key)        {}
func (card) Pointed(ui.Mouse)      {}
func (card) Clickable(string) bool { return true }
func (card) Lines(w, h, tick int) []string {
	return []string{ui.On(ui.Clickable("x", "ab"), w, ui.Card)}
}

func TestSurfacesStayOffTheOuterColumns(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	ui.SetLook("glass", []float64{20, 20, 30})
	t.Cleanup(func() { ui.Look = "plain" })
	s := &Screen{Page: card{}}
	lines, _ := s.frame(30, 5, 0)
	test.Matches(t, lines[0], `^ \x1b\[48;`)
	test.Equal(t, len(test.Strip(lines[0])), 29)
	test.Equal(t, s.Zones, []ui.Zone{{Row: 0, From: 1, To: 3, Does: "x"}})
}
