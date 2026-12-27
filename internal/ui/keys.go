package ui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Key is one key press: its name, and what it types ("" for keys that type nothing).
type Key struct{ Name, Char string }

var (
	codes = map[string]string{"\r": "enter", "\n": "enter", "\t": "tab", " ": "space", "\x7f": "backspace", "\x08": "backspace", "\x00": "ctrl+space", "\x1b": "esc"}
	csi   = map[string]string{"A": "up", "B": "down", "C": "right", "D": "left", "H": "home", "F": "end", "P": "f1", "Q": "f2", "R": "f3", "S": "f4"}
	tilde = map[int]string{1: "home", 2: "insert", 3: "delete", 4: "end", 5: "pageup", 6: "pagedown", 15: "f5", 17: "f6", 18: "f7", 19: "f8", 20: "f9", 21: "f10", 23: "f11", 24: "f12"}
	named = func() map[string]bool {
		all := map[string]bool{"plus": true, "greater": true}
		for _, k := range codes {
			all[k] = true
		}
		for _, k := range csi {
			all[k] = true
		}
		for _, k := range tilde {
			all[k] = true
		}
		return all
	}()
	token = regexp.MustCompile(`\x1b\[(\d*)(?:;(\d+))?([~A-Za-z])|\x1bO([A-Z])|\x1b([^\x1b])|([\s\S])`)
)

func oneKey(ch string) string {
	if k, ok := codes[ch]; ok {
		return k
	}
	if ch < " " {
		return "ctrl+" + string(rune(ch[0]+96))
	}
	switch ch {
	case "+":
		return "plus"
	case ">":
		return "greater"
	}
	if low := strings.ToLower(ch); low != ch {
		return "shift+" + low
	}
	return ch
}

// ReadKeys turns terminal input into key presses.
func ReadKeys(text string) (keys []Key) {
	for _, m := range token.FindAllStringSubmatch(text, -1) {
		num, mod, end, ss3, alt, ch := m[1], m[2], m[3], m[4], m[5], m[6]
		switch {
		case end != "" || ss3 != "":
			key := csi[end+ss3]
			if end == "Z" {
				key = "shift+tab"
			} else if end == "~" {
				n, _ := strconv.Atoi(num)
				key = tilde[n]
			}
			if key == "" {
				continue
			}
			bits, _ := strconv.Atoi(mod)
			bits = max(bits, 1) - 1
			for _, x := range []struct {
				name string
				bit  int
			}{{"shift+", 1}, {"alt+", 2}, {"ctrl+", 4}} {
				if bits&x.bit != 0 {
					key = x.name + key
				}
			}
			keys = append(keys, Key{key, ""})
		case alt != "":
			keys = append(keys, Key{"alt+" + oneKey(alt), ""})
		default:
			k := Key{Name: oneKey(ch)}
			if unicode.IsPrint([]rune(ch)[0]) {
				k.Char = ch
			}
			keys = append(keys, k)
		}
	}
	return
}

// ParseKeys turns "ctrl+b>n" or "prefix+n" into the keys to press in order.
func ParseKeys(spec string, prefix []string) ([]string, error) {
	keys := []string{}
	if strings.HasPrefix(spec, "prefix+") || strings.HasPrefix(spec, "prefix>") {
		keys, spec = append(keys, prefix...), spec[7:]
	}
	for _, chord := range strings.Split(spec, ">") {
		mods := strings.Split(chord, "+")
		key := mods[len(mods)-1]
		has := map[string]bool{}
		for _, m := range mods[:len(mods)-1] {
			has[strings.ToLower(m)] = true
		}
		low := strings.ToLower(key)
		if len(has) == 0 && len([]rune(key)) == 1 && low != key {
			has["shift"] = true
		}
		key = low
		if key == "escape" {
			key = "esc"
		} else if key == "return" {
			key = "enter"
		}
		if has["cmd"] || has["super"] {
			return nil, fmt.Errorf("unknown key '%s' (cmd and super never reach a terminal program)", chord)
		}
		name := ""
		for _, m := range []string{"ctrl", "alt", "shift"} {
			if has[m] {
				name += m + "+"
				delete(has, m)
			}
		}
		if key == "" || len(has) > 0 || (len([]rune(key)) > 1 && !named[key]) {
			return nil, fmt.Errorf("unknown key '%s'", chord)
		}
		keys = append(keys, name+key)
	}
	return keys, nil
}

// Action is something a key or the menu can do.
type Action struct{ Name, Group, Title, Detail string }

var Actions = []Action{
	{"step_tick", "Step", "Tick or untick", "Tick: it's done already. Untick: the agent checks it again."},
	{"step_approve", "Step", "Approve", "Tells the agent, in its own terminal, to go ahead with this. While it asks you something: answer that."},
	{"step_after", "Step", "Add a step after", "Goes into the list, and the agent hears there is more to do."},
	{"step_before", "Step", "Add a step before", "Goes into the list, and the agent hears what has to come first."},
	{"step_comment", "Step", "Comment", "A note to the agent about this step."},
	{"step_open", "Step", "Open its link or file", "The first one in the step. With no step chosen: of what waits for you. You can also click a link."},
	{"step_remove", "Step", "Remove the step", "Takes it out of the list, and the agent hears not to do it."},
	{"agents", "Agent", "Find an agent", "The agents this one leads, or the lead and the others: go to their terminals, or see their steps here."},
	{"note", "Agent", "Write a note", "Goes to the agent's inbox and wakes it if it is listening."},
	{"review", "Agent", "Review the changes", "Comment on the agent's diff, line by line. Sending your comments wakes it."},
	{"go", "Agent", "Go to the agent", "Switches to the terminal the agent runs in."},
	{"poke", "Agent", "Poke", "Types a line into the agent's terminal, for when it isn't listening."},
	{"browser", "Browser", "Open the browser", "Shows rex-browser on your device, on the agent's page."},
	{"browser_close", "Browser", "Close the agent's page", "Its tabs in rex-browser. The browser stays open for other agents, and logins stay."},
	{"browser_small", "Browser", "Show or hide the picture", "The live picture of the agent's page, in the pane."},
	{"browser_done", "Browser", "Done in the browser", "You did what the agent asked for there, so it goes on."},
	{"browser_no", "Browser", "Can't do that in the browser", "The agent hears that you couldn't do what it asked for there."},
	{"refresh", "Pane", "Check again now", "Runs every check without waiting for the next minute."},
	{"done", "Pane", "Show finished work", "Each section with what is done in it. Choose one to see it. You can also search for a step."},
	{"accept_done", "Pane", "Accept what is said to be done", "Every step that the agent calls done and nothing proves. One at a time: tick it."},
	{"scratch", "Pane", "Scratch pad", "Opens and closes it, at the bottom. For what you or the agent want at hand: a link, a command, an id."},
	{"scratch_edit", "Pane", "Edit the scratch pad", "In your $EDITOR. The agent isn't told, but can read it."},
	{"clear_done", "Pane", "Clear finished steps", "Takes them out of the list for good. The same key again undoes it."},
	{"theme", "Pane", "Change theme", "Shows each theme as you move through the list."},
	{"look", "Pane", "Change look", "Cards, shaded headings or lines. Shows each as you move through the list. Needs full colour, and not the mono theme."},
	{"reload", "Pane", "Reload init.lua", "Picks up changes to your keys, actions and themes."},
	{"convert", "Pane", "Let tldp keep the steps", "For a list that the agent still edits itself. The agent hears what changes for it, and the old list is kept."},
	{"upgrade", "Pane", "Upgrade tldp", "Installs the latest release, if there is a newer one. Every open pane then restarts as that."},
	{"panel", "Pane", "Menu", "This menu."},
	{"quit", "Pane", "Close", "Closes the pane. Its steps, checks and notes stay."},
}

var DefaultKeys = [][2]string{{"n", "note"}, {"g", "go"}, {"p", "poke"}, {"r", "review"}, {"space", "panel"}, {":", "panel"}, {"?", "panel"}, {"t", "theme"}, {"R", "reload"}, {"q", "quit"}, {"d", "done"},
	{"x", "step_tick"}, {"enter", "step_tick"}, {"y", "step_approve"}, {"a", "step_after"}, {"b", "step_before"}, {"c", "step_comment"}, {"o", "step_open"}, {"X", "step_remove"}, {"C", "clear_done"}, {"A", "accept_done"}, {"s", "scratch"}, {"e", "scratch_edit"}, {"w", "browser"}, {"W", "browser_small"}, {"Q", "browser_close"}, {"f", "agents"},
	{"down", "next_step"}, {"up", "previous_step"}, {"j", "next_step"}, {"k", "previous_step"}, {"pagedown", "page_down"}, {"pageup", "page_up"}, {"home", "top"}, {"end", "bottom"},
	{"right", "next_tab"}, {"left", "previous_tab"}, {"tab", "next_tab"}, {"shift+tab", "previous_tab"},
	{"1", "tab_1"}, {"2", "tab_2"}, {"3", "tab_3"}, {"4", "tab_4"}, {"5", "tab_5"}, {"6", "tab_6"}, {"7", "tab_7"}, {"8", "tab_8"}, {"9", "tab_9"}}

// Moves are actions too, but not worth a menu row.
var (
	Scrolls = map[string]int{"down": 1, "up": -1, "page_down": 10, "page_up": -10, "top": -9999, "bottom": 9999}
	TabKeys = map[string]int{"next_tab": 1, "previous_tab": -1, "tab_1": 0, "tab_2": 1, "tab_3": 2, "tab_4": 3, "tab_5": 4, "tab_6": 5, "tab_7": 6, "tab_8": 7, "tab_9": 8}
	Moves   = []string{"next_step", "previous_step", "down", "up", "page_down", "page_up", "top", "bottom", "next_tab", "previous_tab", "tab_1", "tab_2", "tab_3", "tab_4", "tab_5", "tab_6", "tab_7", "tab_8", "tab_9"}
)

// MoveTitle describes a move, or gives "".
func MoveTitle(name string) string {
	words := strings.ReplaceAll(name, "_", " ")
	if _, ok := Scrolls[name]; ok {
		return "Scroll: " + words
	}
	if _, ok := TabKeys[name]; ok || strings.HasSuffix(name, "_step") {
		return strings.ToUpper(words[:1]) + words[1:]
	}
	return ""
}
