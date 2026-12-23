package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	links = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)|(https?://[^\s)>\]]+)|(?:([\p{L}\p{N}_.-]+)/)?([\p{L}\p{N}_.-]+)#(\d+)`)
	repos = regexp.MustCompile(`(?:-R |--repo |repos/|pr-state )([\w.-]+)/([\w.-]+)`)
)

// owners maps a repo to its owner, learned from the checks; "" holds the most common one.
func owners(d string) map[string]string {
	known, count, best := map[string]string{}, map[string]int{}, 0
	for _, c := range checks(d) {
		for _, m := range repos.FindAllStringSubmatch(c.Cmd, -1) {
			known[m[2]] = m[1]
			count[m[1]]++
		}
	}
	for _, c := range checks(d) { // in order, so a draw goes to the first
		for _, m := range repos.FindAllStringSubmatch(c.Cmd, -1) {
			if count[m[1]] > best {
				best, known[""] = count[m[1]], m[1]
			}
		}
	}
	return known
}

type Segment struct{ Text, URL string }

// inWord says whether s ends in the middle of a word or a path.
func inWord(s string) bool {
	ch, n := utf8.DecodeLastRuneInString(s)
	return n > 0 && (unicode.IsLetter(ch) || unicode.IsNumber(ch) || strings.ContainsRune("_/.-", ch))
}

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
			if inWord(text[:from]) {
				at = from + len(first(text[from:], 1))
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
				url = prURL(owner, repo, part(6))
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

func prURL(owner, repo, number string) string {
	return fmt.Sprintf("https://github.com/%s/%s/pull/%s", owner, repo, number)
}

// hyper makes text a clickable link (OSC 8).
func hyper(text, url string) string {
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
			text = paint(text, style)
		} else if url != "" {
			text = paint(text, "link")
		}
		if url != "" {
			text = hyper(text, url)
		}
		out.WriteString(text)
		i = j
	}
	return out.String()
}

// fit cuts to n visible characters.
func fit(text string, n int, known map[string]string, style string) string {
	row := cells(text, known)
	if len(row) > n {
		row = append(row[:max(0, n-1)], Cell{'…', ""})
	}
	return ink(row, style)
}

// wrap breaks at spaces into rows of n; rows after the first are indented by hang.
func wrap(text string, n int, known map[string]string, style string, hang int) (rows []string) {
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
		rows = append(rows, spaces(indent)+ink(row[:at], style))
		for row = row[at:]; len(row) > 0 && row[0].ch == ' '; row = row[1:] {
		}
		if len(row) == 0 {
			return
		}
		indent = hang
	}
}
