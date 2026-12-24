package pane

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// askPane is a pane whose agent shows screens[0], and the next one after each key.
func askPane(t *testing.T, on *int, pressed *[]string, screen func() *mux.Ask) *Pane {
	p := testPane(t)
	store.Write(filepath.Join(p.D, ".agent.json"), `{"mux":"tmux","pane":"%1"}`)
	p.who, p.asked = &mux.Who{State: "blocked", Name: "a"}, screen()
	test.Swap(t, &mux.ReadAsk, func(*mux.Place) *mux.Ask { return screen() })
	test.Swap(t, &mux.Press, func(_ *mux.Place, key string) bool {
		*pressed = append(*pressed, key)
		*on += map[string]int{"down": 1, "up": -1}[key]
		return true
	})
	return p
}

func TestAnsweringMovesTheAgentsCursor(t *testing.T) {
	on, pressed := 0, []string{}
	p := askPane(t, &on, &pressed, func() *mux.Ask { a := mux.ParseAsk(test.Permission); a.On = on; return a })
	page := p.see(t, 60, 40)
	test.Has(t, page, "The agent asks ─", "Bash command", "make clean", "Do you want to proceed?", "1 Yes", "3 No", "y answer")
	p.keys("2")
	test.Equal(t, len(pressed), 0) // digits alone answer nothing
	p.keys("y")
	test.Has(t, p.see(t, 60, 40), "› 1 Yes", "enter answer")
	p.keys("3", "\x1b", "y", "3")
	test.Has(t, p.see(t, 60, 40), "› 3 No")
	test.Equal(t, mux.Reply(&mux.Place{}, p.asked, 2), "answered: No")
	test.Equal(t, pressed, []string{"down", "down", "enter"})
}

func TestAChangedQuestionIsNotAnswered(t *testing.T) {
	on, pressed, text := 0, []string{}, test.Permission
	p := askPane(t, &on, &pressed, func() *mux.Ask { return mux.ParseAsk(text) })
	asked := p.asked
	text = strings.Replace(test.Permission, "make clean", "make wipe", 1)
	test.Has(t, mux.Reply(&mux.Place{}, asked, 0), "nothing was answered")
	test.Equal(t, len(pressed), 0)
}

func TestClickingAnAnswerTakesTwoClicks(t *testing.T) {
	on, pressed := 0, []string{}
	p := askPane(t, &on, &pressed, func() *mux.Ask { a := mux.ParseAsk(test.Permission); a.Options[2] = "Type something"; return a })
	went := 0
	test.Swap(t, &mux.GoTo, func(*mux.Place) string { went++; return "" })
	screentest.Click(t, &p.Screen, p.draw([]string{"# T"}, 60, 40, 0), "Type something")
	test.Equal(t, []any{p.mode, p.pick, went}, []any{"ask", 2, 0})
	screentest.Click(t, &p.Screen, p.draw([]string{"# T"}, 60, 40, 0), "Type something")
	test.Equal(t, []any{p.mode, went, len(pressed)}, []any{"", 1, 0}) // that one needs typing
}

func TestALongPromptSaysWhatIsLeftOut(t *testing.T) {
	on, pressed := 0, []string{}
	p := askPane(t, &on, &pressed, func() *mux.Ask {
		return mux.ParseAsk(strings.Replace(test.Permission, "make clean", strings.Repeat("line\n │ ", 60), 1))
	})
	for _, h := range []int{8, 14, 30, 80} {
		for _, key := range []string{"y", "\x1b"} {
			page := p.see(t, 40, h, "# T", "[ ] a")
			if h > 14 {
				test.Has(t, page, "3 No")
			}
			if h == 30 {
				test.Has(t, page, "more lines, g shows them")
			}
			p.keys(key)
		}
	}
}
