package ui

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestZonesAreFoundAndTakenOut(t *testing.T) {
	lines := []string{"漢 " + Clickable("a", Paint("one", "good")) + Clickable("b", "two") + " " + "\033]8;;https://x.y/z\033\\link\033]8;;\033\\" + " end"}
	zones := FindZones(lines)
	test.Equal(t, zones, []Zone{{0, 3, 6, "a"}, {0, 6, 9, "b"}, {0, 10, 14, "open:https://x.y/z"}})
	test.HasNot(t, lines[0], ZoneMark)
	test.Has(t, lines[0], "https://x.y/z")
	test.Equal(t, test.Strip(lines[0]), "漢 onetwo link end")
}

func TestTintKeepsTheStyleAround(t *testing.T) {
	test.Swap(t, &InkOf, map[string]string{"hover": "44"})
	test.Equal(t, Tint("a\033[1mbcd\033[0me", 2, 3), "a\033[1mb\033[44mc\033[0m\033[1md\033[0me")
	test.Equal(t, Tint("\033[1mb\033[0mc", 0, 2), "\033[1m\033[44mb\033[0m\033[44mc\033[0m")
}

// --- drawing

var known = map[string]string{"api": "acme", "": "acme"}

func TestLinks(t *testing.T) {
	urls := func(text string, known map[string]string) (found []string) {
		for _, s := range segments(text, known) {
			if s.URL != "" {
				found = append(found, s.URL)
			}
		}
		return
	}
	test.Equal(t, urls("see api#38.", known), []string{"https://github.com/acme/api/pull/38"})
	test.Equal(t, urls("web#2 and foo/bar#2", known), []string{"https://github.com/acme/web/pull/2", "https://github.com/foo/bar/pull/2"})
	test.Equal(t, urls("[T](https://x.y/z) https://x.y/a#b", known), []string{"https://x.y/z", "https://x.y/a#b"})
	test.Equal(t, urls("a#1", nil), []string(nil))
	test.Equal(t, urls("Review /a/b/v5.mp4, [notes](/a/my notes.md) or `/a/c.md`", nil), []string{"file:///a/b/v5.mp4", "file:///a/my%20notes.md", "file:///a/c.md"})
	test.Equal(t, urls("and/or/else 1/2/3 docs/a/b.md /compact ./x/y", known), []string(nil))
	test.Equal(t, test.Strip(Fit("see /a/b/v5.mp4.", 40, nil, "")), "see v5.mp4.")
	test.Equal(t, test.Strip(Fit("abc web#2106 tail", 10, known, "")), "abc web#2…")
}

func TestOpeningOnTheComputerThatShowsThePane(t *testing.T) {
	d, _ := filepath.EvalSymlinks(t.TempDir())
	os.WriteFile(filepath.Join(d, "rex"), []byte("#!/bin/sh\necho \"$@\" >> "+d+"/said\ncase $2 in *bad*) echo no client >&2; exit 1 ;; esac\n"), 0o755)
	for _, name := range []string{"my cut.mp4", "run.command"} {
		os.WriteFile(filepath.Join(d, name), nil, 0o755)
	}
	os.Symlink(filepath.Join(d, "run.command"), filepath.Join(d, "notes.txt"))
	t.Setenv("PATH", d+":"+os.Getenv("PATH"))
	t.Setenv("REX_BLOCK", "block:1")
	fails := func(url, why string) {
		t.Helper()
		if err := Browse(url); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", url, err)
		}
	}
	test.Equal(t, Browse(fileURL(d+"/my cut.mp4")), nil)
	test.Equal(t, Browse("https://x.y/z"), nil)
	fails(fileURL(d+"/run.command"), "only pictures")
	fails(fileURL(d+"/notes.txt"), "only pictures") // it leads to the script
	fails(fileURL(d+"/gone.mp4"), "there is no")
	said, _ := os.ReadFile(d + "/said")
	test.Equal(t, string(said), "open "+d+"/my cut.mp4\nopen https://x.y/z\n")
	fails("https://bad", "no client")
	t.Setenv("REX_BLOCK", "")
	t.Setenv("TMUX", "/none,1,0")
	os.WriteFile(filepath.Join(d, "tmux"), []byte("#!/bin/sh\necho \"$@\" >> "+d+"/said\necho SSH_CONNECTION=1\n"), 0o755)
	fails(fileURL(d+"/my cut.mp4"), "another computer")
	said, _ = os.ReadFile(d + "/said")
	test.Has(t, string(said), "set-buffer -w -- "+d+"/my cut.mp4\n")
}

func TestWrapKeepsEveryWordAndLink(t *testing.T) {
	rows := Wrap("one two api#38 "+strings.Repeat("x", 12), 8, known, "", 2)
	test.Equal(t, test.StripAll(rows), "one two\n  api#38\n  xxxxxx\n  xxxxxx")
	test.Has(t, rows[1], "pull/38")
}

// --- themes and keys

func TestBuiltInColoursAreReadable(t *testing.T) {
	light := func(c string) (sum float64) {
		for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
			n, _ := strconv.ParseUint(c[1+2*i:3+2*i], 16, 8)
			v := float64(n) / 255
			if v <= 0.04045 {
				v /= 12.92
			} else {
				v = math.Pow((v+0.055)/1.055, 2.4)
			}
			sum += weight * v
		}
		return
	}
	themes := BuiltinThemes()
	for name, paper := range map[string][2]string{"tokyo-night": {"#e1e2e7", "#1a1b26"}, "catppuccin": {"#eff1f5", "#1e1e2e"}, "gruvbox": {"#fbf1c7", "#282828"}} {
		for i, look := range []map[string]string{themes.ByID[name].Light, themes.ByID[name].Dark} {
			for role, spec := range look {
				behind := paper[i]
				if role == "hover" { // a background: text must stay readable on it
					behind, role, spec = spec, "text on hover", look["text"]
				}
				a, b := light(spec[strings.Index(spec, "#"):]), light(behind)
				least := 4.0
				if role == "dim" {
					least = 3
				}
				if (max(a, b)+0.05)/(min(a, b)+0.05) < least {
					t.Errorf("%s %d %s is hard to read", name, i, role)
				}
			}
		}
	}
}

func TestCustomThemes(t *testing.T) {
	themes := BuiltinThemes()
	themes.Add("mine", Theme{Extends: "gruvbox", Both: map[string]string{"warn": "bold #123456"}, Dark: map[string]string{"bg": "#000000"}})
	light, _ := themes.Look("mine", false, 0)
	dark, _ := themes.Look("mine", true, 0)
	test.Equal(t, []string{light["warn"], light["bg"], dark["bg"]}, []string{"bold #123456", "none", "#000000"})
	test.Equal(t, light["good"], themes.ByID["gruvbox"].Light["good"])
	for _, bad := range []Theme{{Both: map[string]string{"wran": "red"}}, {Extends: "nope"}, {Extends: "mine"}} {
		themes.Add("mine", bad)
		if _, err := themes.Look("mine", true, 0); err == nil {
			t.Error("accepted", bad)
		}
	}
	if _, err := Sgr("#12345", false); err == nil {
		t.Error("accepted a short colour")
	}
	t.Setenv("COLORTERM", "")
	code, _ := Sgr("bold #ff8800 bright-red", false)
	test.Equal(t, code, "1;38;5;208;91")
}

func TestTerminalInput(t *testing.T) {
	names := []string{}
	for _, k := range ReadKeys("aR\x02\x1b[A\x1b[1;5C\x1bx\x1b[Z \r\x1b") {
		names = append(names, k.Name)
	}
	test.Equal(t, names, []string{"a", "shift+r", "ctrl+b", "up", "ctrl+right", "alt+x", "shift+tab", "space", "enter", "esc"})
}

func TestKeyNames(t *testing.T) {
	prefix, _ := ParseKeys("Ctrl+B", nil)
	for spec, want := range map[string][]string{"prefix+n": {"ctrl+b", "n"}, "ctrl+b>R": {"ctrl+b", "shift+r"}, "alt+ctrl+Up": {"ctrl+alt+up"}} {
		got, err := ParseKeys(spec, prefix)
		test.Equal(t, err, nil)
		test.Equal(t, got, want)
	}
	for _, bad := range []string{"cmd+n", "nope", "ctrl+", ""} {
		if _, err := ParseKeys(bad, nil); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
