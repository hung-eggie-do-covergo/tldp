package main

import "strings"

func rule(n int) string { return paint(strings.Repeat("─", max(0, n)), "dim") }

// Hint is a key and what it does, for the bar at the bottom.
type Hint struct{ Key, Does string }

// bar draws key hints on one line; what doesn't fit is left out, the right side last.
func bar(left, right []Hint, n int) string {
	wide := func(items []Hint) (n int) {
		for _, x := range items {
			n += size(x.Key) + size(x.Does) + 1
		}
		return n + 3*max(0, len(items)-1)
	}
	draw := func(items []Hint) string {
		out := []string{}
		for _, x := range items {
			text := paint(x.Key, "title") + " " + paint(x.Does, "dim")
			if canPress(x.Key) {
				text = zone("key:"+x.Key, text)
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
	return draw(left) + spaces(n-wide(left)-wide(right)) + draw(right)
}

// inputBox shows text being typed, under a title.
func inputBox(title, text string, n, rows int) []string {
	title = first(" "+title+" ", n-4)
	lines := chunks(text, max(1, n-3))
	lines = lines[max(0, len(lines)-rows):]
	box := []string{paint("──", "accent") + paint(title, "title") + paint(strings.Repeat("─", max(0, n-2-size(title))), "accent")}
	for i, l := range lines {
		mark := " "
		if i == 0 {
			mark = paint("›", "accent")
		}
		box = append(box, mark+" "+l)
	}
	box[len(box)-1] += paint("▏", "accent")
	return box
}
