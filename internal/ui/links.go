package ui

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

var links = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+|~?/[^)]+)\)|(https?://[^\s)>\]]+)|(~/[^\s)>\]\x60"']+|/[^\s/)>\]\x60"']+/[^\s)>\]\x60"']+)|(?:([\p{L}\p{N}_.-]+)/)?([\p{L}\p{N}_.-]+)#(\d+)`)

type Segment struct{ Text, URL string }

// segments splits text at its links: markdown links, bare URLs, full paths of files and repo#123.
func segments(text string, known map[string]string) (found []Segment) {
	if !strings.ContainsAny(text, "#/") {
		return []Segment{{text, ""}}
	}
	done := 0
	for at := 0; at < len(text); {
		m := links.FindStringSubmatchIndex(text[at:])
		if m == nil {
			break
		}
		part := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return text[at+m[2*i] : at+m[2*i+1]]
		}
		from, to := at+m[0], at+m[1]
		label, url, repo := part(0), part(2)+part(3), part(6)
		if part(1) != "" {
			label = part(1)
		}
		if (repo != "" || part(4) != "") && str.InWord(text[:from]) {
			at = from + len(str.First(text[from:], 1))
			continue
		}
		if path := strings.TrimRight(part(4), ".,;:!?"); path != "" { // its name is enough to read, and leaves room
			label, url, to = filepath.Base(path), path, from+len(path)
		}
		if strings.HasPrefix(url, "/") || strings.HasPrefix(url, "~") {
			url = fileURL(url)
		}
		if repo != "" {
			owner := part(5)
			if owner == "" {
				owner = known[repo]
			}
			if owner == "" {
				owner = known[""]
			}
			if owner != "" {
				url = PRURL(owner, repo, part(7))
			}
		}
		found = append(found, Segment{text[done:from], ""}, Segment{label, url})
		at, done = to, to
	}
	return append(found, Segment{text[done:], ""})
}

// Cell is a character and the link it belongs to.
type Cell struct {
	ch  rune
	url string
}

func cells(text string, known map[string]string) (row []Cell) {
	for _, s := range segments(text, known) {
		for _, ch := range s.Text {
			row = append(row, Cell{ch, s.URL})
		}
	}
	return
}

func PRURL(owner, repo, number string) string {
	return fmt.Sprintf("https://github.com/%s/%s/pull/%s", owner, repo, number)
}

func fileURL(path string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, rest)
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// FirstLink gives the first link in a text, or an empty one.
func FirstLink(text string, known map[string]string) (none Segment) {
	for _, s := range segments(text, known) {
		if s.URL != "" {
			return s
		}
	}
	return
}

// Opening one of these shows it. Opening anything else could run it.
var viewable = regexp.MustCompile(`(?i)\.(mp4|mov|m4v|webm|mp3|wav|m4a|png|jpe?g|gif|webp|heic|svg|pdf|html?|md|txt|csv|json|log)$`)

// Browse opens a page or a file on the computer the human sits at, which need not be this one.
var Browse = func(address string) error {
	if at, err := url.Parse(address); err == nil && at.Scheme == "file" {
		if address, err = filepath.EvalSymlinks(at.Path); err != nil {
			return errors.New("there is no " + at.Path)
		}
		if !viewable.MatchString(address) {
			return errors.New("only pictures, video, sound and documents open from here, not " + address)
		}
	}
	opener := "xdg-open"
	switch {
	case os.Getenv("REX_BLOCK") != "": // it sends it to the computer that shows this pane
		if out, code := proc.Run([]string{"rex", "open", address}, os.Environ(), 10*time.Second); code != 0 {
			return errors.New(strings.Join(out, " "))
		}
		return nil
	case overSSH():
		copyOut(address)
		return errors.New("it is on another computer than yours. Copied for you to paste: " + address)
	case runtime.GOOS == "darwin":
		opener = "open"
	}
	cmd := exec.Command(opener, address)
	err := cmd.Start()
	if err == nil {
		go cmd.Wait()
	}
	return err
}

// overSSH asks tmux, as a session can outlive the connection it was started from.
func overSSH() bool {
	if os.Getenv("TMUX") == "" {
		return os.Getenv("SSH_CONNECTION") != ""
	}
	out, _ := proc.Run([]string{"tmux", "show-environment", "SSH_CONNECTION"}, os.Environ(), 5*time.Second)
	return strings.HasPrefix(strings.Join(out, ""), "SSH_CONNECTION=")
}

// copyOut puts text on the clipboard of the computer that shows the terminal. tmux ignores the usual code for it from a program.
func copyOut(text string) {
	if os.Getenv("TMUX") != "" {
		proc.Run([]string{"tmux", "set-buffer", "-w", "--", text}, os.Environ(), 5*time.Second)
		return
	}
	os.Stdout.WriteString("\033]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a")
}

// Hyper makes text a clickable link (OSC 8).
func Hyper(text, url string) string {
	return "\033]8;;" + url + "\033\\\033[4m" + text + "\033[24m\033]8;;\033\\"
}

// ink draws cells: coloured, with their links.
func ink(row []Cell, style string) string {
	var out strings.Builder
	for i := 0; i < len(row); {
		j, url := i, row[i].url
		var s strings.Builder
		for ; j < len(row) && row[j].url == url; j++ {
			s.WriteRune(row[j].ch)
		}
		text := s.String()
		if style != "" {
			text = Paint(text, style)
		} else if url != "" {
			text = Paint(text, "link")
		}
		if url != "" {
			text = Hyper(text, url)
		}
		out.WriteString(text)
		i = j
	}
	return out.String()
}

// Fit cuts to n visible characters.
func Fit(text string, n int, known map[string]string, style string) string {
	row := cells(text, known)
	if len(row) > n {
		row = append(row[:max(0, n-1)], Cell{'…', ""})
	}
	return ink(row, style)
}

// Wrap breaks at spaces into rows of n; rows after the first are indented by hang.
func Wrap(text string, n int, known map[string]string, style string, hang int) (rows []string) {
	row, indent := cells(text, known), 0
	for {
		room := max(1, n-indent)
		at := min(room, len(row))
		if len(row) > room {
			for i := room; i > room/2; i-- {
				if row[i].ch == ' ' {
					at = i
					break
				}
			}
		}
		rows = append(rows, str.Spaces(indent)+ink(row[:at], style))
		for row = row[at:]; len(row) > 0 && row[0].ch == ' '; row = row[1:] {
		}
		if len(row) == 0 {
			return
		}
		indent = hang
	}
}
