package pane

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/browser"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func somePage() Browser {
	return Browser{Page: &browser.Page{Tab: &struct{ Title, URL string }{"Settings", "https://a.b/c"}, Doing: "Clicking Save"}, PNG: "png", Size: image.Pt(80, 50)}
}

func browsing(t *testing.T) *Pane {
	p := testPane(t)
	t.Setenv("REX_BLOCK", "block:pane")
	store.Save(filepath.Join(p.D, ".agent.json"), mux.Place{Mux: "rex", Pane: "block:agent"})
	p.page = somePage()
	return p
}

func TestThePageOfTheAgent(t *testing.T) {
	p := browsing(t)
	shown := ""
	test.Swap(t, &browser.Run, func(what, block string) error { shown = what + block; return nil })
	at := func(w, h int) ui.Picture {
		lines := p.draw([]string{"# T", "- [ ] a"}, w, h, 0)
		p.Zones = ui.FindZones(lines)
		return p.place(p.Zones)
	}
	test.Has(t, p.see(t, 80, 50), "Browser", "Settings", "a.b", "Clicking Save", "w open")
	wide := at(80, 50)
	test.Equal(t, []any{wide.PNG, wide.Cols, wide.Rows}, []any{"png", 38, 12})
	test.Equal(t, at(40, 50).Cols > 20, true)
	test.Equal(t, at(80, 30).Rows, 0) // the steps need the room
	p.keys(" ")
	test.Equal(t, at(80, 36).Rows, 0) // the menu covers it
	p.keys("\x1b", "W")
	test.Equal(t, at(80, 50).Rows, 0)
	p.keys("w")
	test.Equal(t, shown, "showblock:agent")
	p.keys("Q")
	test.Equal(t, shown, "closeblock:agent")
	p.show(Everyone) // another agent has another page
	test.HasNot(t, p.see(t, 80, 50), "Settings")
}

func TestAnsweringTheBrowser(t *testing.T) {
	p, sent := browsing(t), []string{}
	test.Swap(t, &browser.Answer, func(block string, done bool) error {
		sent = append(sent, fmt.Sprint(block, done))
		return nil
	})
	ask := func() {
		p.page.Ask = &struct{ Message, Step string }{"Sign in to a.b", "s1"}
	}
	doc := []string{"# T", "- [ ] In the browser: Sign in to a.b (you) ^s1"}
	ask()
	test.Has(t, p.see(t, 80, 50, doc...), "● Sign in to a.b", "[ Done ]  [ Can't ]")
	screentest.Click(t, &p.Screen, p.draw(doc, 80, 50, 0), "[ Done ]")
	test.Equal(t, p.said, "done, the agent goes on")
	test.Equal(t, sent, []string{"block:agenttrue"})

	ask() // ticking its step is the same, and needs no note
	store.Write(filepath.Join(p.D, "STATUS.md"), strings.Join(doc, "\n")+"\n")
	p.reread()
	p.see(t, 80, 50, p.status...)
	p.keys("\x1b[B", "x", "\r")
	test.Equal(t, len(sent), 2)
	test.Has(t, store.Read(filepath.Join(p.D, "STATUS.md")), "- [x] In the browser")
	test.HasNot(t, store.Read(filepath.Join(p.D, "INBOX.md")), "done my part")
}

func TestTheOtherTabs(t *testing.T) {
	p := browsing(t)
	test.HasNot(t, p.see(t, 80, 50), "·") // an older rex-browser sends none, and one tab is as before
	p.page.Tabs = []browser.Tab{
		{Title: "Settings", URL: "https://a.b/c", Agent: "claude", Main: true},
		{Title: "Docs", URL: "https://b.example/x", Agent: "claude"},
		{Title: "Login", URL: "https://c.example/login", Agent: "two", Ask: "Sign in here"},
	}
	seen := p.see(t, 80, 50)
	test.Has(t, seen, "● two: Sign in here", "· Docs  b.example")
	test.Equal(t, strings.Index(seen, "● two") < strings.Index(seen, "· Docs"), true)
	test.Equal(t, strings.Count(seen, "Settings"), 1)
	test.HasNot(t, seen, "Login")
}

func TestNoBrowserOutsideRex(t *testing.T) {
	p := browsing(t)
	t.Setenv("REX_BLOCK", "")
	p.page = Browser{}
	p.keys(" ", "browser")
	test.HasNot(t, p.see(t, 80, 50), "Open the browser")
}
