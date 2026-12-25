// Package ui is the terminal: keys, mouse, colours, links and the parts both screens draw.
package ui

import (
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Rule separates. Surfaces do that by themselves, so with them it is only space.
func Rule(n int) string {
	if !Plain() {
		return str.Spaces(n)
	}
	return Paint(strings.Repeat("─", max(0, n)), "dim")
}

// Hint is a key and what it does, for the bar at the bottom.
type Hint struct{ Key, Does string }

// Bar draws key hints on one line; what doesn't fit is left out, the right side last.
func Bar(left, right []Hint, n int) string {
	pad := 2 // around a key that looks like one
	if Plain() {
		pad = 0
	}
	wide := func(items []Hint) (n int) {
		for _, x := range items {
			n += str.Size(x.Key) + pad + str.Size(x.Does) + 1
		}
		return n + 3*max(0, len(items)-1)
	}
	draw := func(items []Hint) string {
		out := []string{}
		for _, x := range items {
			key := Paint(x.Key, "title")
			if !Plain() {
				key = On(" "+key+" ", str.Size(x.Key)+pad, Cap)
			}
			text := key + " " + Paint(x.Does, "dim")
			if canPress(x.Key) {
				text = Clickable("key:"+x.Key, text)
			}
			out = append(out, text)
		}
		return strings.Join(out, "   ")
	}
	gap := 0
	if len(right) > 0 {
		gap = 3
	}
	for len(left) > 0 && wide(left)+wide(right)+gap > n {
		left = left[:len(left)-1]
	}
	return draw(left) + str.Spaces(n-wide(left)-wide(right)) + draw(right)
}

// InputBox shows text being typed, under a title.
func InputBox(title, text string, n, rows int) []string {
	title = str.First(" "+title+" ", n-4)
	lines := str.Chunks(text, max(1, n-3))
	lines = lines[max(0, len(lines)-rows):]
	box := []string{Paint("──", "accent") + Paint(title, "title") + Paint(strings.Repeat("─", max(0, n-2-str.Size(title))), "accent")}
	for i, l := range lines {
		mark := " "
		if i == 0 {
			mark = Paint("›", "accent")
		}
		box = append(box, mark+" "+l)
	}
	box[len(box)-1] += Paint("▏", "accent")
	return box
}

var Icons = map[string]string{"bad": "✗", "warn": "●", "good": "✓", "dim": "·"}
