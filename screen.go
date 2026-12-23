package main

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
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

func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), getTermios)
	return err == nil
}

func terminalSize() (int, int) {
	w, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || w.Col == 0 || w.Row == 0 {
		return 80, 24
	}
	return int(w.Col), int(w.Row)
}

var restore = func() {} // puts the terminal back

// guard runs background work; if it crashes, the terminal is put back first so the message can be read.
func guard(do func()) {
	defer func() {
		if r := recover(); r != nil {
			restore()
			panic(r)
		}
	}()
	do()
}

// lend gives the terminal to a command until it ends, and returns its result.
func lend(cmd []string, quit chan os.Signal) string {
	tmp, err := os.MkdirTemp("", "tldp")
	if err != nil {
		return err.Error()
	}
	defer os.RemoveAll(tmp)
	f := filepath.Join(tmp, "result")
	os.Stdout.WriteString("\033[2J\033[H")
	c := attached(cmd[0], cmd[1:]...)
	c.Env = append(os.Environ(), "TLDP_RESULT="+f)
	if err = c.Start(); err == nil {
		ended := make(chan error, 1)
		go func() { ended <- c.Wait() }()
		for running := true; running; {
			select {
			case err = <-ended:
				running = false
			case sig := <-quit:
				if sig != syscall.SIGINT { // ctrl+c was meant for the command
					c.Process.Signal(sig)
					defer func() { quit <- sig }()
				}
			}
		}
	}
	if said := read(f); said != "" || err == nil {
		return said
	}
	return cmd[len(cmd)-2] + " stopped: " + err.Error()
}

func (s *Screen) loop() {
	stdin := int(os.Stdin.Fd())
	before, _ := unix.IoctlGetTermios(stdin, getTermios)
	takeOver := func() {
		if before != nil {
			raw := *before
			raw.Lflag &^= unix.ECHO | unix.ICANON
			raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 1, 0
			unix.IoctlSetTermios(stdin, setTermios, &raw)
		}
		// Alternate screen, no cursor, no wrap; only changed lines are redrawn so animation doesn't flicker.
		os.Stdout.WriteString("\033[?1049h\033[?25l\033[?7l\033[?1004h")
		var once sync.Once
		restore = func() {
			once.Do(func() {
				os.Stdout.WriteString("\033[0m\033[?1003l\033[?1006l\033[?1004l\033[?7h\033[?25h\033[?1049l")
				if before != nil {
					unix.IoctlSetTermios(stdin, setTermios, before)
				}
			})
		}
	}
	takeOver()
	defer func() { restore() }()
	quit := make(chan os.Signal, 9)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(quit)

	var prev []string
	var pending []byte
	oldW, oldH, listen, mouse := 0, 0, before != nil, false
	tick, asked, next := 0, -1, time.Now().Add(frameTime)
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
		if tick%25 == 0 && tick != asked && before != nil {
			asked = tick
			os.Stdout.WriteString("\033]11;?\033\\")
		}
		w, h := terminalSize()
		var out strings.Builder
		if w != oldW || h != oldH {
			oldW, oldH, prev = w, h, nil
			out.WriteString("\033[2J")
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
			takeOver()
			mouse, oldW = false, 0
			s.mu.Lock()
			s.back(said)
			s.mu.Unlock()
			continue
		}
		lines := s.page.lines(max(w, 20), h, tick) // narrower than 20, the terminal cuts it off
		lines = lines[:min(len(lines), h)]
		s.zones = findZones(lines)
		s.hover(lines)
		base := "\033[0;" + baseColour + "m"
		alerts := strings.Join(s.alerts, "")
		s.alerts = nil
		s.mu.Unlock()
		if on := s.config.Set.Mouse; on != mouse {
			mouse = on
			out.WriteString(map[bool]string{true: "\033[?1003h\033[?1006h", false: "\033[?1003l\033[?1006l"}[on])
		}
		for i := range lines {
			lines[i] = base + strings.ReplaceAll(lines[i], "\033[0m", base)
			if i >= len(prev) || prev[i] != lines[i] {
				fmt.Fprintf(&out, "\033[%d;1H%s\033[K%s\033[0m", i+1, base, lines[i])
			}
		}
		out.WriteString(alerts)
		if out.Len() > 0 {
			os.Stdout.WriteString(out.String())
		}
		prev = lines

		if !listen {
			time.Sleep(time.Until(next))
			continue
		}
		var ready unix.FdSet
		ready.Set(stdin)
		wait := unix.NsecToTimeval(max(0, time.Until(next)).Nanoseconds())
		if n, err := unix.Select(stdin+1, &ready, nil, nil, &wait); err != nil || n == 0 {
			continue
		}
		buf := make([]byte, 4096)
		n, err := unix.Read(stdin, buf)
		if err == unix.EINTR || err == unix.EAGAIN {
			continue
		}
		if n <= 0 {
			listen = false
			continue
		}
		pending = append(pending, buf[:n]...)
		cut := len(pending)
		for i := 1; i < 4 && i <= len(pending); i++ { // keep half a character for the next read
			if utf8.RuneStart(pending[len(pending)-i]) {
				if !utf8.FullRune(pending[len(pending)-i:]) {
					cut -= i
				}
				break
			}
		}
		text := strings.ToValidUTF8(string(pending[:cut]), "\uFFFD")
		pending = append([]byte{}, pending[cut:]...)
		s.mu.Lock()
		s.input(text)
		s.mu.Unlock()
	}
	s.config.stop()
}
