package main

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// A Theme maps roles to colours, for a light and a dark terminal. "terminal" keeps the terminal's own palette.
type Theme struct {
	Extends           string
	Both, Light, Dark map[string]string
}

// Themes keeps the order they were added in, for the menu.
type Themes struct {
	Names []string
	ByID  map[string]Theme
}

func (t *Themes) add(name string, theme Theme) {
	if _, ok := t.ByID[name]; !ok {
		t.Names = append(t.Names, name)
	}
	t.ByID[name] = theme
}

func palette(text, dim, good, warn, bad, accent, hover string) map[string]string {
	return map[string]string{"text": text, "title": "bold " + text, "dim": dim, "good": good, "warn": warn, "bad": bad, "alarm": "bold " + bad, "accent": accent, "link": accent, "hover": hover}
}

var roles = []string{"text", "title", "dim", "good", "warn", "bad", "alarm", "accent", "link", "bg", "hover"}

var ansi = map[string]string{"text": "none", "title": "bold", "dim": "dim", "good": "green", "warn": "yellow", "bad": "red", "alarm": "bold red", "accent": "yellow", "link": "none", "bg": "none"}

func builtinThemes() *Themes {
	t := &Themes{ByID: map[string]Theme{}}
	t.add("terminal", Theme{Light: map[string]string{"hover": "#dadada"}, Dark: map[string]string{"hover": "#3a3a3a"}})
	t.add("tokyo-night", Theme{Light: palette("#3760bf", "#6172b0", "#4c6a2e", "#7d5f34", "#b3323a", "#2563c4", "#d3d7e6"),
		Dark: palette("#c0caf5", "#737aa2", "#9ece6a", "#e0af68", "#f7768e", "#7aa2f7", "#292e42")})
	t.add("catppuccin", Theme{Light: palette("#4c4f69", "#6c6f85", "#2f7a1f", "#945c0c", "#d20f39", "#1e66f5", "#ccd0da"),
		Dark: palette("#cdd6f4", "#7f849c", "#a6e3a1", "#f9e2af", "#f38ba8", "#89b4fa", "#313244")})
	t.add("gruvbox", Theme{Light: palette("#3c3836", "#7c6f64", "#6a660c", "#8f5902", "#9d0006", "#076678", "#ebdbb2"),
		Dark: palette("#ebdbb2", "#a89984", "#b8bb26", "#fabd2f", "#fb4934", "#83a598", "#3c3836")})
	t.add("mono", Theme{Both: map[string]string{"good": "none", "warn": "bold", "bad": "bold", "alarm": "reverse bold", "accent": "bold"}})
	return t
}

var (
	attrs      = map[string]string{"none": "", "bold": "1", "dim": "2", "italic": "3", "underline": "4", "reverse": "7"}
	colours    = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}
	hexColour  = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	inkOf      = map[string]string{} // role -> SGR codes; useTheme fills it
	baseColour string
)

func index(all []string, x string) int {
	for i, y := range all {
		if x == y {
			return i
		}
	}
	return -1
}

// sgr turns "bold #ff8800" into SGR codes.
func sgr(spec string, back bool) (string, error) {
	codes, layer := []string{}, 0
	if back {
		layer = 10
	}
	for _, word := range strings.Fields(strings.ToLower(spec)) {
		base, bright := strings.CutPrefix(word, "bright-")
		if code, ok := attrs[word]; ok {
			if code != "" {
				codes = append(codes, code)
			}
		} else if i := index(colours, base); i >= 0 {
			first := 30
			if bright {
				first = 90
			}
			codes = append(codes, strconv.Itoa(first+layer+i))
		} else if hexColour.MatchString(word) {
			n, _ := strconv.ParseUint(word[1:], 16, 32)
			rgb := [3]int{int(n >> 16), int(n >> 8 & 255), int(n & 255)}
			if depth := os.Getenv("COLORTERM"); depth == "truecolor" || depth == "24bit" {
				codes = append(codes, fmt.Sprintf("%d;2;%d;%d;%d", 38+layer, rgb[0], rgb[1], rgb[2]))
			} else {
				codes = append(codes, fmt.Sprintf("%d;5;%d", 38+layer, 16+36*cube(rgb[0])+6*cube(rgb[1])+cube(rgb[2])))
			}
		} else {
			return "", fmt.Errorf("'%s' is not a colour: use #rrggbb, a colour name, or bold, dim, italic, underline, reverse, none", word)
		}
	}
	return strings.Join(codes, ";"), nil
}

// cube gives the nearest step of the terminal's 6x6x6 colours.
func cube(v int) (best int) {
	off := v
	for k := 1; k < 6; k++ {
		d := 55 + 40*k - v
		if d < 0 {
			d = -d
		}
		if d < off {
			best, off = k, d
		}
	}
	return
}

// look gives all roles of a theme: its own, then those it extends, then the terminal theme's.
func (t *Themes) look(name string, dark bool, depth int) (map[string]string, error) {
	theme, ok := t.ByID[name]
	if !ok {
		return nil, fmt.Errorf("no theme '%s'", name)
	}
	if depth > 9 {
		return nil, fmt.Errorf("theme '%s' extends itself", name)
	}
	base := ansi
	if name != "terminal" {
		from := theme.Extends
		if from == "" {
			from = "terminal"
		}
		var err error
		if base, err = t.look(from, dark, depth+1); err != nil {
			return nil, err
		}
	}
	all, side, unknown := map[string]string{}, theme.Light, []string{}
	if dark {
		side = theme.Dark
	}
	for _, from := range []map[string]string{base, theme.Both, side} {
		for role, spec := range from {
			if index(roles, role) < 0 {
				unknown = append(unknown, role)
			}
			all[role] = spec
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("theme '%s': unknown role %s; roles are %s", name, strings.Join(unknown, ", "), strings.Join(roles, ", "))
	}
	return all, nil
}

func (t *Themes) use(name string, dark bool) error {
	look, err := t.look(name, dark, 0)
	if err != nil {
		return err
	}
	codes := map[string]string{}
	for role, spec := range look {
		if codes[role], err = sgr(spec, role == "bg" || role == "hover"); err != nil {
			return err
		}
	}
	inkOf, baseColour = codes, codes["text"]
	if codes["bg"] != "" {
		baseColour = strings.TrimPrefix(baseColour+";"+codes["bg"], ";")
	}
	return nil
}

func paint(s, role string) string {
	if code := inkOf[role]; code != "" {
		return "\033[" + code + "m" + s + "\033[0m"
	}
	return s
}
