package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const permission = `
 some earlier talk
 1. not this
 2. nor this

────────────────────────────────────────────
 Bash command
 Remove the old build

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 │ make clean
 │   && make
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 ⚠ This will be blocked in 1:48

 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and don't ask again
      for make commands
   3. No

 tab to amend · esc to cancel
`

func TestReadingAPrompt(t *testing.T) {
	a := parseAsk(permission)
	equal(t, a.Text, "Do you want to proceed?")
	equal(t, a.Options, []string{"Yes", "Yes, and don't ask again", "No"})
	equal(t, strings.TrimSpace(strings.Join(a.About, "|")), "Bash command|Remove the old build||make clean|  && make||⚠ This will be blocked in 1:48")
	equal(t, []any{a.On, a.Multi}, []any{0, false})
	later := parseAsk(strings.Replace(strings.Replace(permission, "1:48", "0:03", 1), "❯ 1. Yes\n   2.", "  1. Yes\n ❯ 2.", 1))
	equal(t, []any{later.On, a.same(later)}, []any{1, true})
	equal(t, a.same(parseAsk(strings.Replace(permission, "make clean", "make wipe", 1))), false)
	equal(t, parseAsk(strings.Replace(permission, "❯ 1. Yes", "❯ 1. [ ] Yes", 1)).Multi, true)
	for _, no := range []string{"", "just text", "a list\n1. one\n2. two\n", "❯ 1. only one\n", permission + strings.Repeat("later talk\n", 9)} {
		if parseAsk(no) != nil {
			t.Fatalf("a question in %q", no)
		}
	}
}

// askPane is a pane whose agent shows screens[0], and the next one after each key.
func askPane(t *testing.T, on *int, pressed *[]string, screen func() *Ask) *Pane {
	p := testPane(t)
	write(filepath.Join(p.d, ".agent.json"), `{"mux":"tmux","pane":"%1"}`)
	p.who, p.asked = &Who{State: "blocked", Name: "a"}, screen()
	swap(t, &asks, func(*Place) *Ask { return screen() })
	swap(t, &press, func(_ *Place, key string) bool {
		*pressed = append(*pressed, key)
		*on += map[string]int{"down": 1, "up": -1}[key]
		return true
	})
	return p
}

func TestAnsweringMovesTheAgentsCursor(t *testing.T) {
	on, pressed := 0, []string{}
	p := askPane(t, &on, &pressed, func() *Ask { a := parseAsk(permission); a.On = on; return a })
	page := p.see(t, 60, 40)
	has(t, page, "The agent asks ─", "Bash command", "make clean", "Do you want to proceed?", "1 Yes", "3 No", "y answer")
	p.keys("2")
	equal(t, len(pressed), 0) // digits alone answer nothing
	p.keys("y")
	has(t, p.see(t, 60, 40), "› 1 Yes", "enter answer")
	p.keys("3", "\x1b", "y", "3")
	has(t, p.see(t, 60, 40), "› 3 No")
	equal(t, reply(&Place{}, p.asked, 2), "answered: No")
	equal(t, pressed, []string{"down", "down", "enter"})
}

func TestAChangedQuestionIsNotAnswered(t *testing.T) {
	on, pressed, text := 0, []string{}, permission
	p := askPane(t, &on, &pressed, func() *Ask { return parseAsk(text) })
	asked := p.asked
	text = strings.Replace(permission, "make clean", "make wipe", 1)
	has(t, reply(&Place{}, asked, 0), "nothing was answered")
	equal(t, len(pressed), 0)
}

func TestClickingAnAnswerTakesTwoClicks(t *testing.T) {
	on, pressed := 0, []string{}
	p := askPane(t, &on, &pressed, func() *Ask { a := parseAsk(permission); a.Options[2] = "Type something"; return a })
	went := 0
	swap(t, &goTo, func(*Place) string { went++; return "" })
	click(t, &p.Screen, p.draw([]string{"# T"}, 60, 40, 0), "Type something")
	equal(t, []any{p.mode, p.pick, went}, []any{"ask", 2, 0})
	click(t, &p.Screen, p.draw([]string{"# T"}, 60, 40, 0), "Type something")
	equal(t, []any{p.mode, went, len(pressed)}, []any{"", 1, 0}) // that one needs typing
}

func TestALongPromptSaysWhatIsLeftOut(t *testing.T) {
	on, pressed := 0, []string{}
	p := askPane(t, &on, &pressed, func() *Ask {
		return parseAsk(strings.Replace(permission, "make clean", strings.Repeat("line\n │ ", 60), 1))
	})
	for _, h := range []int{8, 14, 30, 80} {
		for _, key := range []string{"y", "\x1b"} {
			page := p.see(t, 40, h, "# T", "[ ] a")
			if h > 14 {
				has(t, page, "3 No")
			}
			if h == 30 {
				has(t, page, "more lines, g shows them")
			}
			p.keys(key)
		}
	}
}

// fakePrompt is an agent's prompt: arrows move, enter answers.
func fakePrompt() {
	for _, flag := range []string{"-F", "-f"} { // Linux, macOS
		exec.Command("stty", flag, "/dev/tty", "raw", "-echo").Run()
	}
	on, buf := 0, make([]byte, 9)
	for {
		fmt.Print("\033[2J\033[H" + strings.Repeat("─", 30) + "\r\n Bash command\r\n rm old\r\n\r\n Go on?\r\n")
		for i := range 3 {
			fmt.Printf(" %s %d. pick %d\r\n", map[bool]string{true: "❯", false: " "}[i == on], i+1, i+1)
		}
		n, _ := os.Stdin.Read(buf)
		switch key := string(buf[:n]); {
		case key == "\r":
			fmt.Printf("\033[2J\033[Hpicked %d\r\n", on+1)
			time.Sleep(99 * time.Second)
		case strings.HasSuffix(key, "B"):
			on++
		case strings.HasSuffix(key, "A"):
			on--
		}
	}
}

func TestTmuxAnsweringAPrompt(t *testing.T) {
	x := newTmux(t)
	self, _ := os.Executable()
	x.tmux("respawn-pane", "-k", "-t", x.agent, "TLDP_PROMPT=1 exec "+quote(self))
	x.run("open", "p")
	view := x.view("p")
	x.shows(view, "Go on?")
	x.tmux("send-keys", "-t", view, "y")
	x.shows(view, "› 1 pick 1")
	x.tmux("send-keys", "-t", view, "3")
	x.shows(view, "› 3 pick 3")
	x.tmux("send-keys", "-t", view, "Enter")
	x.shows(x.agent, "picked 3")
	x.shows(view, "answered: pick 3")
}

func TestTheWarningAndHintsOfARealPermissionPrompt(t *testing.T) {
	a := parseAsk(strings.Repeat("─", 90) + "\n  Bash command\n  Switch the licence\n\n" + strings.Repeat("─", 90) + "\n   cp a LICENSE\n   make dist\n" + strings.Repeat("─", 90) +
		"\n\n   Dangerous rm operation not ruled out\n ⚠ Claude Code will automatically block this request in 1:48\n\n\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n\n tab to amend · ctrl+x r to report unwanted prompt · esc to cancel\n")
	about := strings.Join(a.About, "\n")
	has(t, about, "Bash command", "make dist", "Dangerous rm") // whatever kind of line is between them
	equal(t, a.Options, []string{"Yes", "No"})
}
