package main

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"golang.org/x/text/width"
)

// Text is counted in characters here, not in bytes.

func size(s string) int { return len([]rune(s)) }

// first gives the first n characters.
func first(s string, n int) string {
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

func last(s string, n int) string {
	r := []rune(s)
	return string(r[max(0, len(r)-max(0, n)):])
}

// short cuts to n characters, the last one a … if something was lost.
func short(s string, n int) string {
	if size(s) <= n {
		return s
	}
	return first(s, n-1) + "…"
}

func spaces(n int) string { return strings.Repeat(" ", max(0, n)) }

func padded(s string, n int) string { return s + spaces(n-size(s)) }

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// fold breaks plain text at spaces into rows of n characters.
func fold(s string, n int) (rows []string) {
	row := ""
	for _, word := range strings.Fields(s) {
		if row != "" && size(row)+1+size(word) <= n {
			row += " " + word
			continue
		}
		if room := n - size(row) - 1; row != "" && size(word) > n && room > 0 { // too long for any row, so start it here
			row, word = row+" "+first(word, room), string([]rune(word)[room:])
		}
		if row != "" {
			rows = append(rows, row)
		}
		for ; size(word) > n; word = string([]rune(word)[n:]) {
			rows = append(rows, first(word, n))
		}
		row = word
	}
	if row != "" {
		rows = append(rows, row)
	}
	return
}

// chunks cuts text into pieces of n characters; a full last piece is followed by an empty one, for the cursor.
func chunks(s string, n int) (rows []string) {
	r := []rune(s)
	for ; len(r) >= n; r = r[n:] {
		rows = append(rows, string(r[:n]))
	}
	return append(rows, string(r))
}

// columns says how wide a character is on screen: accents take none, East Asian ones two.
func columns(ch rune) int {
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

func ago(secs float64) string {
	switch n := int(math.Max(0, secs)); {
	case n < 60:
		return fmt.Sprintf("%ds", n)
	case n < 3600:
		return fmt.Sprintf("%dm", n/60)
	default:
		return fmt.Sprintf("%dh", n/3600)
	}
}
