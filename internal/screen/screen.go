// Package screen is the loop that draws a page and hands it keys and clicks.
package screen

import (
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/config"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

var frameTime = 200 * time.Millisecond

// Screen owns the terminal: it draws what Page.Lines returns and hands keys to Page.Typed.
type Screen struct {
	Page interface {
		Typed(keys []ui.Key)
		Lines(width, height, tick int) []string
		Pointed(e ui.Mouse)
		Clickable(does string) bool
	}
	Mu      sync.Mutex // held while drawing, handling keys, and by background work that changes what is shown
	Over    bool
	held    string // the start of an answer from the terminal
	Focused bool
	Near    bool // focused, or clicked in a terminal that doesn't report focus
	Alerts  []string
	Zones   []ui.Zone // what can be clicked in the last frame
	Pointer Pointer
	Place   func(zones []ui.Zone) ui.Picture // the picture on the page, if it can have one
	Lent    []string                         // a command to give the terminal to
	Back    func(said string)                // gets its result
	Config  *config.Config
	Theme   string
	Dark    bool
	ground  []float64 // the terminal's background, once it has said
}

func (s *Screen) SetUp(c *config.Config) {
	look := strings.Split(os.Getenv("COLORFGBG"), ";")
	s.Dark = !slices.Contains([]string{"7", "15"}, look[len(look)-1])
	s.Config, s.Theme = c, c.Set.Theme
	s.Recolour()
}

func (s *Screen) IsDark() bool {
	if look := s.Config.Set.Appearance; look != "auto" {
		return look == "dark"
	}
	return s.Dark
}

func (s *Screen) Recolour() {
	s.Config.Themes.Use(s.Theme, s.IsDark())
	look := s.Config.Set.Look
	if s.Theme == "mono" {
		look = "plain"
	}
	ui.SetLook(look, s.ground)
}

var (
	background = regexp.MustCompile(`\x1b\]11;rgb:([0-9a-fA-F]+)/([0-9a-fA-F]+)/([0-9a-fA-F]+)(?:\x07|\x1b\\)`)
	focus      = regexp.MustCompile(`\x1b\[([IO])`)
)

func (s *Screen) Input(text string) {
	text, s.held = s.held+text, ""
	for _, m := range background.FindAllStringSubmatch(text, -1) { // the answer to "what is your background colour?"
		light, ground := 0.0, []float64{}
		for i, weight := range []float64{0.299, 0.587, 0.114} {
			v, _ := strconv.ParseUint(m[i+1], 16, 64)
			part := float64(v) / float64(uint64(1)<<(4*len(m[i+1]))-1)
			light += weight * part
			ground = append(ground, 255*part)
		}
		if !slices.Equal(ground, s.ground) {
			s.Dark, s.ground = light < 0.5, ground
			s.Recolour()
		}
	}
	text = background.ReplaceAllString(text, "")
	for _, m := range focus.FindAllStringSubmatch(text, -1) {
		if s.Focused = m[1] == "I"; !s.Focused {
			s.Pointer = Pointer{}
		}
		s.Near = s.Focused
	}
	text = focus.ReplaceAllString(text, "")
	events := ui.MouseEvent.FindAllStringSubmatch(text, -1)
	text = ui.MouseEvent.ReplaceAllString(text, "")
	for _, m := range events {
		button, _ := strconv.Atoi(m[1])
		x, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		if s.mouse(button, x, y, m[4] == "M"); s.Over {
			return
		}
	}
	if cut := ui.MouseStart.FindStringIndex(text); cut != nil {
		text, s.held = text[:cut[0]], text[cut[0]:]
	} else if cut := strings.Index(text, "\x1b]"); cut >= 0 {
		text, s.held = text[:cut], str.First(text[cut:], 64)
	}
	if text != "" {
		s.Pointer = Pointer{}
	}
	s.Page.Typed(ui.ReadKeys(text))
}

func (s *Screen) Loop() {
	term := ui.TakeTerminal()
	defer func() { proc.Restore() }()
	quit := make(chan os.Signal, 9)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(quit)
	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)
	defer signal.Stop(resized)

	tick, next := 0, time.Now().Add(frameTime)
	for {
		// Time alone moves the animation: input must neither stop it nor speed it up.
		if now := time.Now(); !now.Before(next) {
			tick, next = tick+1, now.Add(frameTime)
		}
		select {
		case <-quit:
			s.Config.Stop()
			proc.Restore()
			os.Exit(0)
		case <-resized:
			term.Redraw()
		default:
		}
		if tick%25 == 0 {
			term.AskBackground(tick)
		}

		s.Mu.Lock()
		if s.Over {
			s.Mu.Unlock()
			break
		}
		if cmd := s.Lent; cmd != nil {
			s.Lent, s.Pointer = nil, Pointer{}
			s.Mu.Unlock()
			proc.Restore()
			said := ui.Lend(cmd, quit)
			term = ui.TakeTerminal()
			s.Mu.Lock()
			s.Back(said)
			s.Mu.Unlock()
			continue
		}
		w, h := ui.TerminalSize()
		lines, alerts := s.frame(w, h, tick)
		picture := ui.Picture{}
		if s.Place != nil {
			picture = s.Place(s.Zones)
		}
		base := "\033[0;" + ui.BaseColour + "m"
		s.Mu.Unlock()

		term.WantMouse(s.Config.Set.Mouse)
		term.Show(lines, w, h, base, alerts, picture)
		if text := term.Read(next); text != "" {
			s.Mu.Lock()
			s.Input(text)
			s.Mu.Unlock()
		}
	}
	s.Config.Stop()
}

// frame draws the page, and gives the notifications to send with it.
func (s *Screen) frame(w, h, tick int) (lines []string, alerts string) {
	side := 0
	if !ui.Plain() {
		side = 1 // some terminals stretch the colour of the outer cells into their padding
	}
	lines = s.Page.Lines(max(w-2*side, 20), h, tick) // narrower than 20, the terminal cuts it off
	lines = lines[:min(len(lines), h)]
	for i := range lines {
		lines[i] = str.Spaces(side) + lines[i]
	}
	s.Zones = ui.FindZones(lines)
	s.Hover(lines, max(w, 20))
	alerts, s.Alerts = strings.Join(s.Alerts, ""), nil
	return
}
