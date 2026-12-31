package pane

import (
	"image"
	"net/url"
	"os"
	"slices"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/browser"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// Browser is the agent's page in rex-browser. Both only exist in Rex, so elsewhere there is none.
type Browser struct {
	*browser.Page
	PNG        string
	Size       image.Point // of the picture in it
	Small      bool        // without the picture
	OpenKey    string      // shows the page on the human's device
	SmallKey   string
	CloseKey   string
	cols, rows int // of the picture in the last frame
}

// inRex gives the terminal of the agent if it and this pane are both in Rex, or "".
func (p *Pane) inRex() string {
	if at := mux.AgentAt(p.D); at != nil && at.Mux == "rex" && os.Getenv("REX_BLOCK") != "" {
		return at.Pane
	}
	return ""
}

// follow keeps up with the agent's page.
func (p *Pane) follow() {
	var seen image.Image
	var hand browser.Hand
	have, png := "", ""
	for ; ; time.Sleep(time.Second) {
		p.Mu.Lock()
		block, small := p.inRex(), p.page.Small
		p.Mu.Unlock()
		var page *browser.Page
		if block != "" {
			page = browser.Of(block)
		}
		if page == nil || small {
			have, png = "", ""
		} else {
			id, img := browser.Picture(block, have)
			moved := img != nil && (png == "" || !browser.Alike(seen, img))
			if moved {
				seen = img
			}
			if have = id; id == "" {
				png = ""
			} else if moved || page.Hand != hand {
				hand, png = page.Hand, browser.Draw(seen, page.Hand)
			}
		}
		p.Mu.Lock()
		if p.inRex() == block { // else the human went to another agent meanwhile
			if p.page.Page, p.page.PNG = page, png; png != "" {
				p.page.Size = seen.Bounds().Size()
			}
		}
		p.Mu.Unlock()
	}
}

var background = func(do func()) { go proc.Guard(do) }

// inBackground does what can take a while, and says it if that fails.
func (p *Pane) inBackground(do func() error) {
	background(func() {
		if err := do(); err != nil {
			p.Mu.Lock()
			p.say(err.Error(), 10)
			p.Mu.Unlock()
		}
	})
}

func (p *Pane) openBrowser() {
	block := p.inRex()
	p.say("opening the browser", 4)
	p.inBackground(func() error { return browser.Run("show", block) })
}

func (p *Pane) closeBrowser() {
	block := p.inRex()
	if p.page.Page == nil {
		p.say("the agent has no page open", 6)
		return
	}
	p.say("closing the agent's page", 4)
	p.inBackground(func() error { return browser.Run("close", block) })
}

func (p *Pane) answerBrowser(done bool) {
	block := p.inRex()
	if p.page.Page == nil || p.page.Ask == nil {
		p.say("the browser asks for nothing now", 6)
		return
	}
	p.page.Ask = nil
	p.say(map[bool]string{true: "done, the agent goes on", false: "the agent hears that you can't"}[done], 6)
	p.inBackground(func() error { return browser.Answer(block, done) })
}

// asksIn says whether the step is what the browser asks for.
func (p *Pane) asksIn(s *status.Step) bool {
	return s != nil && s.ID != "" && p.page.Page != nil && p.page.Ask != nil && p.page.Ask.Step == s.ID
}

// browser is the card of the page: its picture, and what the agent does there or needs.
func (f Frame) browser() (lines []string) {
	b := f.Browser
	if b.Page == nil || f.Height < 14 {
		return nil
	}
	n := f.Width - 4
	cols, rows := f.pictureSize(n)
	for range rows {
		lines = append(lines, ui.Clickable("do:browser_page", str.Spaces(cols)))
	}
	if beside := n - cols - 2; rows > 0 && beside >= 20 {
		for i, l := range slices.Insert(f.onPage(beside), 2, "") {
			if i >= rows {
				lines = append(lines, str.Spaces(cols))
			}
			lines[i] += "  " + l
		}
	} else {
		lines = append(lines, f.onPage(n)...)
	}
	lines = append(lines, f.otherTabs(n)...)
	return f.card("Browser", "do:browser_small", []ui.Hint{{b.CloseKey, "close"}, {b.SmallKey, map[bool]string{true: "picture", false: "hide"}[b.Small]}, {b.OpenKey, "open"}}, lines)
}

// onPage says in n columns where the agent is, and what it does or needs there.
func (f Frame) onPage(n int) (lines []string) {
	b := f.Browser
	site := siteOf(b.Tab.URL)
	title := str.Short(str.Or(str.Clean(b.Tab.Title), site), n)
	lines = []string{ui.Clickable("do:browser", ui.Paint(title, "title")), ui.Paint(str.Short(site, n), "dim")}
	switch {
	case b.Ask != nil:
		lines = append(lines, hung(ui.Paint("●", "warn"), str.Clean(b.Ask.Message), n, nil, "warn")...)
		lines = append(lines, ui.Clickable("do:browser_done", ui.Paint("[ Done ]", "good"))+"  "+ui.Clickable("do:browser_no", ui.Paint("[ Can't ]", "bad")))
	case b.Paused:
		lines = append(lines, ui.Paint(str.Short("you have it, the agent waits", n), "warn"))
	case b.Doing != "":
		lines = append(lines, ui.Paint(f.spin, "warn")+" "+str.Short(str.Clean(b.Doing), n-2))
	}
	return
}

// siteOf gives the host of an address, or all of it without one.
func siteOf(address string) string {
	if at, err := url.Parse(address); err == nil && at.Host != "" {
		address = at.Host
	}
	return str.Clean(address)
}

// otherTabs gives a line for each tab that is not in the picture, those that ask for the human first.
func (f Frame) otherTabs(n int) (lines []string) {
	main := ""
	for _, t := range f.Browser.Tabs {
		if t.Main {
			main = t.Agent
		}
	}
	for _, asks := range []bool{true, false} {
		for _, t := range f.Browser.Tabs {
			if t.Main || (t.Ask != "") != asks {
				continue
			}
			site := siteOf(t.URL)
			name := str.Or(str.Clean(t.Title), site)
			if asks { // the question says where, so the title would only repeat it
				name = str.Clean(t.Ask)
			}
			if t.Agent != main { // another agent in the same terminal
				name = str.Clean(t.Agent) + ": " + name
			}
			if asks {
				lines = append(lines, ui.Paint("● "+str.Short(name, n-2), "warn"))
				continue
			}
			line := "· " + str.Short(name, n-2)
			if room := n - str.Size(line) - 2; room >= 8 && site != name {
				line += "  " + ui.Paint(str.Short(site, room), "dim")
			}
			lines = append(lines, line)
		}
	}
	return
}

// pictureSize gives the columns and rows of the picture, at most a quarter of the pane high, since the steps go first. None: 0 rows.
func (f Frame) pictureSize(n int) (cols, rows int) {
	b := f.Browser
	if b.Small || b.PNG == "" || f.Height < 36 {
		return
	}
	if cols = n; n >= 50 {
		cols = min(n/2, 60)
	}
	tall := float64(b.Size.Y) / float64(b.Size.X) * ui.CellShape() // rows for a column
	if rows = int(float64(cols)*tall + 0.5); rows > f.Height/4 {
		rows = f.Height / 4
		cols = int(float64(rows)/tall + 0.5)
	}
	return
}

// place gives the picture for the terminal, if the frame has all of its place free: a menu may cover it.
func (p *Pane) place(zones []ui.Zone) (at ui.Picture) {
	for _, z := range zones {
		if z.Does == "do:browser_page" && z.To-z.From == p.page.cols {
			if at.Rows == 0 {
				at = ui.Picture{PNG: p.page.PNG, Row: z.Row, Col: z.From, Cols: p.page.cols}
			}
			at.Rows++
		}
	}
	if at.Rows != p.page.rows {
		return ui.Picture{}
	}
	return
}
