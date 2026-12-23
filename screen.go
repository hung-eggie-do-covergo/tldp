package main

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
)

var frameTime = 200 * time.Millisecond

// Screen owns the terminal: it draws what page.lines returns and hands keys to page.typed.
type Screen struct {
	page interface {
		typed(keys []Key)
		lines(width, height, tick int) []string
		pointed(e Mouse)
		clickable(does string) bool
	}
	mu      sync.Mutex // held while drawing, handling keys, and by background work that changes what is shown
	over    bool
	held    string // the start of an answer from the terminal
	focused bool
	near    bool // focused, or clicked in a terminal that doesn't report focus
	alerts  []string
	zones   []Zone // what can be clicked in the last frame
	pointer Pointer
	lent    []string          // a command to give the terminal to
	back    func(said string) // gets its result
	config  *Config
	theme   string
	dark    bool
}

func (s *Screen) setUp(c *Config) {
	look := strings.Split(os.Getenv("COLORFGBG"), ";")
	s.dark = !slices.Contains([]string{"7", "15"}, look[len(look)-1])
	s.config, s.theme = c, c.Set.Theme
	s.recolour()
}

func (s *Screen) isDark() bool {
	if look := s.config.Set.Appearance; look != "auto" {
		return look == "dark"
	}
	return s.dark
}

func (s *Screen) recolour() { s.config.Themes.use(s.theme, s.isDark()) }

var (
	background = regexp.MustCompile(`\x1b\]11;rgb:([0-9a-fA-F]+)/([0-9a-fA-F]+)/([0-9a-fA-F]+)(?:\x07|\x1b\\)`)
	focus      = regexp.MustCompile(`\x1b\[([IO])`)
)

func (s *Screen) input(text string) {
	text, s.held = s.held+text, ""
	for _, m := range background.FindAllStringSubmatch(text, -1) { // the answer to "what is your background colour?"
		light := 0.0
		for i, weight := range []float64{0.299, 0.587, 0.114} {
			v, _ := strconv.ParseUint(m[i+1], 16, 64)
			light += weight * float64(v) / float64(uint64(1)<<(4*len(m[i+1]))-1)
		}
		if dark := light < 0.5; dark != s.dark {
			s.dark = dark
			s.recolour()
		}
	}
	text = background.ReplaceAllString(text, "")
	for _, m := range focus.FindAllStringSubmatch(text, -1) {
		if s.focused = m[1] == "I"; !s.focused {
			s.pointer = Pointer{}
		}
		s.near = s.focused
	}
	text = focus.ReplaceAllString(text, "")
	events := mouseEvent.FindAllStringSubmatch(text, -1)
	text = mouseEvent.ReplaceAllString(text, "")
	for _, m := range events {
		button, _ := strconv.Atoi(m[1])
		x, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		if s.mouse(button, x, y, m[4] == "M"); s.over {
			return
		}
	}
	if cut := mouseStart.FindStringIndex(text); cut != nil {
		text, s.held = text[:cut[0]], text[cut[0]:]
	} else if cut := strings.Index(text, "\x1b]"); cut >= 0 {
		text, s.held = text[:cut], first(text[cut:], 64)
	}
	if text != "" {
		s.pointer = Pointer{}
	}
	s.page.typed(readKeys(text))
}

func (s *Screen) loop() {
	term := takeTerminal()
	defer func() { restore() }()
	quit := make(chan os.Signal, 9)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(quit)

	tick, next := 0, time.Now().Add(frameTime)
	for {
		// Time alone moves the animation: input must neither stop it nor speed it up.
		if now := time.Now(); !now.Before(next) {
			tick, next = tick+1, now.Add(frameTime)
		}
		select {
		case <-quit:
			s.config.stop()
			restore()
			os.Exit(0)
		default:
		}
		if tick%25 == 0 {
			term.askBackground(tick)
		}

		s.mu.Lock()
		if s.over {
			s.mu.Unlock()
			break
		}
		if cmd := s.lent; cmd != nil {
			s.lent, s.pointer = nil, Pointer{}
			s.mu.Unlock()
			restore()
			said := lend(cmd, quit)
			term = takeTerminal()
			s.mu.Lock()
			s.back(said)
			s.mu.Unlock()
			continue
		}
		w, h := terminalSize()
		lines, alerts := s.frame(w, h, tick)
		base := "\033[0;" + baseColour + "m"
		s.mu.Unlock()

		term.wantMouse(s.config.Set.Mouse)
		term.show(lines, w, h, base, alerts)
		if text := term.read(next); text != "" {
			s.mu.Lock()
			s.input(text)
			s.mu.Unlock()
		}
	}
	s.config.stop()
}

// frame draws the page, and gives the notifications to send with it.
func (s *Screen) frame(w, h, tick int) (lines []string, alerts string) {
	lines = s.page.lines(max(w, 20), h, tick) // narrower than 20, the terminal cuts it off
	lines = lines[:min(len(lines), h)]
	s.zones = findZones(lines)
	s.hover(lines)
	alerts, s.alerts = strings.Join(s.alerts, ""), nil
	return
}
