// Package str measures, cuts and cleans text.
package str

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

const Sep = " · "

func Plural(n int, what string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, what)
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// InWord says whether s ends in the middle of a word or a path.
func InWord(s string) bool {
	ch, n := utf8.DecodeLastRuneInString(s)
	return n > 0 && (unicode.IsLetter(ch) || unicode.IsNumber(ch) || strings.ContainsRune("_/.-", ch))
}

var escapes = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\[[0-?]*[ -/]*[@-~]|[\x00-\x08\x0b-\x1f\x{7f}-\x{9f}]`)

// Clean drops escape codes: command output and PR titles must not be able to drive the terminal.
func Clean(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\t", " ")
	return escapes.ReplaceAllString(s, "")
}

func Lines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// Text is counted in characters here, not in bytes.

func Size(s string) int { return len([]rune(s)) }

// First gives the first n characters.
func First(s string, n int) string {
	if n <= 0 {
		return ""
	}
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

func Last(s string, n int) string {
	r := []rune(s)
	return string(r[max(0, len(r)-max(0, n)):])
}

// Short cuts to n characters, the last one a … if something was lost.
func Short(s string, n int) string {
	if Size(s) <= n {
		return s
	}
	return First(s, n-1) + "…"
}

func Spaces(n int) string { return strings.Repeat(" ", max(0, n)) }

func Padded(s string, n int) string { return s + Spaces(n-Size(s)) }

// Or gives the first that isn't empty.
func Or(all ...string) string { return cmp.Or(all...) }

// Fold breaks plain text at spaces into rows of n characters.
func Fold(s string, n int) (rows []string) {
	row := ""
	for _, word := range strings.Fields(s) {
		if row != "" && Size(row)+1+Size(word) <= n {
			row += " " + word
			continue
		}
		if room := n - Size(row) - 1; row != "" && Size(word) > n && room > 0 { // too long for any row, so start it here
			row, word = row+" "+First(word, room), string([]rune(word)[room:])
		}
		if row != "" {
			rows = append(rows, row)
		}
		for ; Size(word) > n; word = string([]rune(word)[n:]) {
			rows = append(rows, First(word, n))
		}
		row = word
	}
	if row != "" {
		rows = append(rows, row)
	}
	return
}

// Chunks cuts text into pieces of n characters; a full last piece is followed by an empty one, for the cursor.
func Chunks(s string, n int) (rows []string) {
	r := []rune(s)
	for ; len(r) >= n; r = r[n:] {
		rows = append(rows, string(r[:n]))
	}
	return append(rows, string(r))
}

// Columns says how wide a character is on screen: accents take none, East Asian ones two.
func Columns(ch rune) int {
	if ch < 0x300 {
		return 1
	}
	if unicode.In(ch, unicode.Mn, unicode.Me) {
		return 0
	}
	if k := width.LookupRune(ch).Kind(); k == width.EastAsianWide || k == width.EastAsianFullwidth {
		return 2
	}
	return 1
}

func Ago(secs float64) string {
	switch n := int(math.Max(0, secs)); {
	case n < 60:
		return fmt.Sprintf("%ds", n)
	case n < 3600:
		return fmt.Sprintf("%dm", n/60)
	default:
		return fmt.Sprintf("%dh", n/3600)
	}
}
