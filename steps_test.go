package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const plan = "# T\n\n## Build\n- [x] make it\n  - [x] small part\n  more about it\n- [~] try it\n- [ ] ship it\n\n## Docs\n- [ ] ship it\n\n## Waiting on\n- release: approve the push (you)\n"

func stepsPane(t *testing.T) (p *Pane, see func() string, file, inbox func() string) {
	p = testPane(t)
	f := filepath.Join(p.d, "STATUS.md")
	write(f, plan)
	see = func() string { return stripAll(p.lines(90, 40, 0)) }
	see()
	return p, see, func() string { return read(f) }, func() string { return read(filepath.Join(p.d, "INBOX.md")) }
}

func TestUntickingAsksTheAgentToCheckAgain(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	p.keys("\x1b[B")
	has(t, see(), "x untick", "a add after", "esc back")
	p.keys("x")
	has(t, see(), `untick "make it"`, "what looks wrong?")
	equal(t, file(), plan) // nothing happens before enter
	p.keys("\x1b")
	see()
	equal(t, file(), plan)
	p.keys("x", "it crashes", "\r")
	equal(t, file(), strings.Replace(plan, "[x] make", "[ ] make", 1))
	has(t, inbox(), `I unticked "make it" (Build)`, "\n  What looks wrong: it crashes\n", "not your earlier answer")
	has(t, see(), "○ make it", "x tick") // still on the same step
}

func TestTickingSaysItIsDone(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	p.keys("j", "j", "j")
	see()
	p.keys("\r", "\r")
	equal(t, file(), strings.Replace(plan, "[~]", "[x]", 1))
	has(t, inbox(), `I ticked "try it" (Build)`, "Don't do it again", "Stop working on it")
	hasNot(t, inbox(), "Details:")
}

func TestAddingBeforeAndAfter(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	p.keys("j", "a", "\r") // nothing typed, nothing added
	equal(t, file(), plan)
	p.keys("a", "test it", "\r")
	see()
	p.keys("b", "design it", "\r")
	has(t, file(), "## Build\n- [ ] design it\n- [x] make it\n  - [x] small part\n  more about it\n- [ ] test it\n- [~] try it")
	has(t, inbox(), `I added "test it" right after "make it" (Build)`, `I added "design it" right before "make it"`, "whether the old one has to be redone")
}

func TestTheSameWordsInAnotherSectionAreAnotherStep(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	see()
	p.keys("j", "j", "j", "j", "j", "x", "\r")
	equal(t, file(), strings.Replace(plan, "## Docs\n- [ ]", "## Docs\n- [x]", 1))
	has(t, inbox(), "(Docs)")
}

func TestApprovingIsTypedIntoTheAgentsTerminal(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	typed, state := "", ""
	swap(t, &typeIn, func(_ *Place, s, text string) (string, bool) { typed, state = text, s; return "", s != "blocked" })
	click(t, &p.Screen, p.lines(90, 40, 0), "release: approve")
	has(t, see(), "y approve", "x done")
	p.keys("y", "\r")
	has(t, see(), "no agent linked")
	write(filepath.Join(p.d, ".agent.json"), `{"mux":"tmux","pane":"%1"}`)
	p.who = &Who{State: "blocked", Name: "a"}
	p.keys("y", "\r")
	equal(t, []string{state, file(), inbox()}, []string{"blocked", plan, ""}) // enter could answer its question
	p.who.State = "idle"
	p.keys("y", "only main.", "\r")
	has(t, typed, `I approve "release: approve the push" (Waiting on). Go ahead with that, and only that. My note: only main. If`)
	hasNot(t, typed, "\n")
	equal(t, inbox(), "") // a note is no approval
	equal(t, file(), strings.Replace(plan, "(you)", "(approved)", 1))
	p.keys("\x1b", "1")
	see()
	p.keys("j", "j", "j", "j", "y", "\r")
	has(t, file(), "- [~] ship it\n\n## Docs") // approved, so it is being worked on
	hasNot(t, see(), "for you")
}

func TestDoingMyPart(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	click(t, &p.Screen, p.lines(90, 40, 0), "release: approve")
	click(t, &p.Screen, p.lines(90, 40, 0), "release: approve") // the second click opens the line
	has(t, see(), `done "release`)
	p.keys("\r")
	has(t, file(), "- [x] release: approve the push (you)")
	has(t, inbox(), "I've done my part")
	p.keys("c", "why though", "\r")
	has(t, inbox(), `About "release: approve the push" (Waiting on), ticked as done: why though`)
}

func TestAStepTheAgentChangedMeanwhile(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	p.keys("j", "x")
	now := strings.Replace(plan, "# T\n", "# T\nnew line\n", 1)
	write(filepath.Join(p.d, "STATUS.md"), now) // it moved
	p.keys("\r")
	equal(t, file(), strings.Replace(now, "[x] make", "[ ] make", 1))
	write(filepath.Join(p.d, "INBOX.md"), "")
	p.keys("x")
	write(filepath.Join(p.d, "STATUS.md"), now) // it was ticked
	p.keys("\r")
	equal(t, []string{file(), inbox()}, []string{now, ""})
	has(t, see(), "just changed that step")
	p.keys("x")
	write(filepath.Join(p.d, "STATUS.md"), "# T\n[ ] other\n") // it is gone
	hasNot(t, see(), "untick")
	equal(t, p.mode, "")
}

func TestEscapeAndTabsLeaveTheStep(t *testing.T) {
	p, see, _, _ := stepsPane(t)
	for _, leave := range []string{"\x1b", "2"} {
		p.keys("1")
		see()
		p.keys("j")
		has(t, see(), "x untick")
		p.keys(leave)
		has(t, see(), "n note")
	}
	p.keys("j") // in Now, too
	has(t, see(), "y approve")
	p.keys("1", "a")
	has(t, see(), "choose a step first")
	hasNot(t, stripAll(p.lines(90, 40, 0)), "\x00")
}

func TestTheChosenStepStaysInView(t *testing.T) {
	p, status := testPane(t), []string{"# T"}
	for i := 0; i < 30; i++ {
		status = append(status, "[ ] step "+string(rune('A'+i))+" with a link https://a.b/c and more words that wrap onto the next line")
	}
	for _, x := range []struct {
		key string
		by  int
	}{{"j", 1}, {"k", -1}} {
		for i := 0; i < 32; i++ {
			p.see(t, 50, 14, status...)
			p.input(x.key)
			page := p.see(t, 50, 14, status...)
			has(t, page, strings.SplitN(p.step.Text, " with", 2)[0]+" with")
		}
	}
}

func TestABusyAgentThatMarkedNoStep(t *testing.T) {
	p, status := testPane(t), []string{"# T", "[x] a", "[ ] b"}
	p.who = &Who{State: "working", Name: "x", Msg: "Pushing it"}
	hasNot(t, p.see(t, 60, 20, status...), "not in the list") // a short turn needs no line
	p.busySince = time.Now().Add(-time.Minute)
	page := p.see(t, 60, 20, status...)
	has(t, page, "Pushing it  not in the list\n\n✓ a")
	equal(t, strings.Count(page, "Pushing it"), 1)
	hasNot(t, p.see(t, 60, 20, "# T", "[~] b"), "not in the list")
	p.who.State = "idle"
	hasNot(t, p.see(t, 60, 20, status...), "not in the list")
	equal(t, []bool{unmarked(status), unmarked([]string{"[~] a", "[ ] b"}), unmarked([]string{"[x] a"})}, []bool{true, false, false})
}
