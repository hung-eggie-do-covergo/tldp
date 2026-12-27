package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"golang.org/x/sys/unix"
)

func Attached(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd
}

// Editor is the command that edits a file for the human.
func Editor() string {
	nvim, _ := exec.LookPath("nvim")
	return str.Or(os.Getenv("VISUAL"), os.Getenv("EDITOR"), nvim, "vi")
}

const (
	// Alternate screen, no cursor, no wrap, and tell us about focus.
	enterScreen = "\033[?1049h\033[?25l\033[?7l\033[?1004h"
	leaveScreen = "\033[0m\033[?1003l\033[?1006l\033[?1004l\033[?7h\033[?25h\033[?1049l"
	mouseOn     = "\033[?1003h\033[?1006h"
	mouseOff    = "\033[?1003l\033[?1006l"
)

// Terminal is the one we run in, while we have it to ourselves.
type Terminal struct {
	keyboard bool     // it can be read
	shown    []string // the last frame
	w, h     int
	mouse    bool
	picture  Picture
	image    int    // which of two ids the picture has
	asked    int    // the tick at which it was last asked for its background colour
	partial  []byte // the start of a character
}

// TakeTerminal takes over the screen and the keyboard; restore gives them back.
func TakeTerminal() *Terminal {
	stdin := int(os.Stdin.Fd())
	before, _ := unix.IoctlGetTermios(stdin, getTermios)
	if before != nil {
		raw := *before
		raw.Lflag &^= unix.ECHO | unix.ICANON
		raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 1, 0
		unix.IoctlSetTermios(stdin, setTermios, &raw)
	}
	os.Stdout.WriteString(enterScreen)
	t := &Terminal{keyboard: before != nil, asked: -1}
	var once sync.Once
	proc.Restore = func() {
		once.Do(func() {
			os.Stdout.WriteString(t.removePicture() + leaveScreen)
			if before != nil {
				unix.IoctlSetTermios(stdin, setTermios, before)
			}
		})
	}
	return t
}

func (t *Terminal) AskBackground(tick int) {
	if t.keyboard && tick != t.asked {
		t.asked = tick
		os.Stdout.WriteString("\033]11;?\033\\")
	}
}

func (t *Terminal) WantMouse(on bool) {
	if on == t.mouse {
		return
	}
	t.mouse = on
	if on {
		os.Stdout.WriteString(mouseOn)
	} else {
		os.Stdout.WriteString(mouseOff)
	}
}

// Redraw makes the next frame a whole one. A terminal that was narrow for a moment has cut its lines,
// also when it is back at the size we knew.
func (t *Terminal) Redraw() { t.w = 0 }

// Show draws a frame. Only changed lines are written, so animation doesn't flicker.
func (t *Terminal) Show(lines []string, w, h int, base, alerts string, picture Picture) {
	var out strings.Builder
	if w != t.w || h != t.h {
		out.WriteString(t.removePicture() + "\033[2J")
		t.w, t.h, t.shown, t.picture = w, h, nil, Picture{}
	}
	for i := range lines {
		lines[i] = base + strings.ReplaceAll(lines[i], "\033[0m", base)
		if i >= len(t.shown) || t.shown[i] != lines[i] {
			fmt.Fprintf(&out, "\033[%d;1H%s\033[K%s\033[0m", i+1, base, lines[i])
		}
	}
	t.shown = lines
	out.WriteString(alerts)
	out.WriteString(t.replace(picture))
	if out.Len() > 0 {
		os.Stdout.WriteString(out.String())
	}
}

// Read waits for input until a time, and gives what was typed.
func (t *Terminal) Read(until time.Time) string {
	if !t.keyboard {
		time.Sleep(time.Until(until))
		return ""
	}
	stdin := int(os.Stdin.Fd())
	var ready unix.FdSet
	ready.Set(stdin)
	wait := unix.NsecToTimeval(max(0, time.Until(until)).Nanoseconds())
	if n, err := unix.Select(stdin+1, &ready, nil, nil, &wait); err != nil || n == 0 {
		return ""
	}
	buf := make([]byte, 4096)
	n, err := unix.Read(stdin, buf)
	if err == unix.EINTR || err == unix.EAGAIN {
		return ""
	}
	if n <= 0 { // closed
		t.keyboard = false
		return ""
	}
	return t.whole(buf[:n])
}

// whole gives the text so far, and keeps half a character for the next read.
func (t *Terminal) whole(got []byte) string {
	t.partial = append(t.partial, got...)
	cut := len(t.partial)
	for i := 1; i < 4 && i <= len(t.partial); i++ {
		if tail := t.partial[len(t.partial)-i:]; utf8.RuneStart(tail[0]) {
			if !utf8.FullRune(tail) {
				cut -= i
			}
			break
		}
	}
	text := strings.ToValidUTF8(string(t.partial[:cut]), "\uFFFD")
	t.partial = slices.Clone(t.partial[cut:])
	return text
}

func IsTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), getTermios)
	return err == nil
}

// CellShape is how wide a character is for its height.
func CellShape() float64 {
	if w, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ); err == nil && w.Col > 0 && w.Ypixel > 0 && w.Xpixel > 0 {
		return float64(w.Xpixel) / float64(w.Col) * float64(w.Row) / float64(w.Ypixel)
	}
	return 0.5
}

func TerminalSize() (int, int) {
	w, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || w.Col == 0 || w.Row == 0 {
		return 80, 24
	}
	return int(w.Col), int(w.Row)
}

// Lend gives the terminal to a command until it ends, and returns its result.
func Lend(cmd []string, quit chan os.Signal) string {
	tmp, err := os.MkdirTemp("", "tldp")
	if err != nil {
		return err.Error()
	}
	defer os.RemoveAll(tmp)
	f := filepath.Join(tmp, "result")
	os.Stdout.WriteString("\033[2J\033[H")
	c := Attached(cmd[0], cmd[1:]...)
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
	if said := store.Read(f); said != "" || err == nil {
		return said
	}
	return "that command stopped: " + err.Error()
}
