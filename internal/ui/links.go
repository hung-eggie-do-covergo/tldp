package ui

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

var links = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)|(https?://[^\s)>\]]+)|(?:([\p{L}\p{N}_.-]+)/)?([\p{L}\p{N}_.-]+)#(\d+)`)

type Segment struct{ Text, URL string }

// segments splits text at its links: markdown links, bare URLs and repo#123.
func segments(text string, known map[string]string) (found []Segment) {
	if !strings.Contains(text, "#") && !strings.Contains(text, "http") {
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
		label, url := part(0), part(2)+part(3)
		if part(1) != "" {
			label = part(1)
		}
		if repo := part(5); repo != "" {
			if str.InWord(text[:from]) {
				at = from + len(str.First(text[from:], 1))
				continue
			}
			owner := part(4)
			if owner == "" {
				owner = known[repo]
			}
			if owner == "" {
				owner = known[""]
			}
			if owner != "" {
				url = PRURL(owner, repo, part(6))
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
