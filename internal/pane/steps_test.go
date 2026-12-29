package pane

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

const plan = "# T\n\n## Build\n- [x] make it\n  - [x] small part\n  more about it\n- [~] try it\n- [ ] ship it\n\n## Docs\n- [ ] ship it\n\n## Waiting on\n- release: approve the push (you)\n"

func stepsPane(t *testing.T) (p *Pane, see func() string, file, inbox func() string) {
	p = testPane(t)
	f := filepath.Join(p.D, "STATUS.md")
	store.Write(f, plan)
	see = func() string { return test.StripAll(p.Lines(90, 40, 0)) }
	see()
	return p, see, func() string { return strings.Join(status.Read(p.D), "\n") + "\n" }, func() string { return store.Read(filepath.Join(p.D, "INBOX.md")) }
}

func TestUntickingAsksTheAgentToCheckAgain(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	p.keys("\x1b[B")
	test.Has(t, see(), "x untick", "a add after", "esc back")
	p.keys("x")
	test.Has(t, see(), `untick "make it"`, "what looks wrong?")
	test.Equal(t, file(), plan) // nothing happens before enter
	p.keys("\x1b")
	see()
	test.Equal(t, file(), plan)
	p.keys("x", "it crashes", "\r")
	test.Equal(t, file(), strings.Replace(plan, "[x] make", "[ ] make", 1))
	test.Has(t, inbox(), `I unticked "make it" (Build)`, "\n  What looks wrong: it crashes\n", "not your earlier answer")
	test.Has(t, see(), "○ make it", "x tick") // still on the same step
}

func TestOpeningWhatAStepIsAbout(t *testing.T) {
	p, see, _, _ := stepsPane(t)
	store.Write(filepath.Join(p.D, "STATUS.md"), "# T\n- [ ] Review the cut /a/b/v5.mp4 (you)\n- [ ] ship it\n")
	p.reread()
	opened = nil
	test.Has(t, see(), "Review the cut v5.mp4", "o open v5.mp4")
	p.keys("o", "j")
	test.Has(t, see(), "o open v5.mp4", "y approve")
	p.keys("o", "j")
	test.Equal(t, opened, []string{"file:///a/b/v5.mp4", "file:///a/b/v5.mp4"})
	test.HasNot(t, see(), "o open")
}

func TestTickingSaysItIsDone(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	p.keys("j", "j", "j")
	see()
	p.keys("\r", "\r")
	test.Equal(t, file(), strings.Replace(plan, "[~]", "[x]", 1))
	test.Has(t, inbox(), `I ticked "try it" (Build)`, "Don't do it again", "Stop working on it")
	test.HasNot(t, inbox(), "Details:")
}

func TestAddingBeforeAndAfter(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	p.keys("j", "a", "\r") // nothing typed, nothing added
	test.Equal(t, file(), plan)
	p.keys("a", "test it", "\r")
	see()
	p.keys("b", "design it", "\r")
	test.Has(t, file(), "## Build\n- [ ] design it\n- [x] make it\n  - [x] small part\n  more about it\n- [ ] test it\n- [~] try it")
	test.Has(t, inbox(), `I added "test it" right after "make it" (Build)`, `I added "design it" right before "make it"`, "whether the old one has to be redone")
}

func TestTheSameWordsInAnotherSectionAreAnotherStep(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	see()
	p.keys("j", "j", "j", "j", "j", "x", "\r")
	test.Equal(t, file(), strings.Replace(plan, "## Docs\n- [ ]", "## Docs\n- [x]", 1))
	test.Has(t, inbox(), "(Docs)")
}

func TestApprovingIsTypedIntoTheAgentsTerminal(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	typed, state := "", ""
	test.Swap(t, &mux.TypeIn, func(_ *mux.Place, s, text string) (string, bool) { typed, state = text, s; return "", s != "blocked" })
	screentest.Click(t, &p.Screen, p.Lines(90, 40, 0), "release: approve")
	test.Has(t, see(), "y approve", "x done")
	p.keys("y", "\r")
	test.Has(t, see(), "no agent linked")
	store.Write(filepath.Join(p.D, ".agent.json"), `{"mux":"tmux","pane":"%1"}`)
	p.who = &mux.Who{State: "blocked", Name: "a"}
	p.keys("y", "\r")
	test.Equal(t, []string{state, file(), inbox()}, []string{"blocked", plan, ""}) // enter could answer its question
	p.who.State = "idle"
	p.keys("y", "only main.", "\r")
	test.Has(t, typed, `I approve "release: approve the push" (Waiting on). Go ahead with that, and only that. My note: only main. If`)
	test.HasNot(t, typed, "\n")
	test.Equal(t, inbox(), "") // a note is no approval
	test.Equal(t, file(), strings.Replace(plan, "(you)", "(approved)", 1))
	p.keys("\x1b", "1")
	see()
	p.keys("j", "j", "j", "j", "y", "\r")
	test.Has(t, file(), "- [~] ship it\n\n## Docs") // approved, so it is being worked on
	test.HasNot(t, see(), "for you")
}

func TestDoingMyPart(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	screentest.Click(t, &p.Screen, p.Lines(90, 40, 0), "release: approve")
	screentest.Click(t, &p.Screen, p.Lines(90, 40, 0), "release: approve") // the second click opens the line
	test.Has(t, see(), `done "release`)
	p.keys("\r")
	test.Has(t, file(), "- [x] release: approve the push (you)")
	test.Has(t, inbox(), "I've done my part")
	p.keys("c", "why though", "\r")
	test.Has(t, inbox(), `About "release: approve the push" (Waiting on), ticked as done: why though`)
}

func TestAStepTheAgentChangedMeanwhile(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	p.keys("j", "x")
	now := strings.Replace(plan, "# T\n", "# T\nnew line\n", 1)
	store.Write(filepath.Join(p.D, "STATUS.md"), now) // it moved
	p.keys("\r")
	test.Equal(t, file(), strings.Replace(now, "[x] make", "[ ] make", 1))
	store.Write(filepath.Join(p.D, "INBOX.md"), "")
	p.keys("x")
	store.Write(filepath.Join(p.D, "STATUS.md"), now) // it was ticked
	p.keys("\r")
	test.Equal(t, []string{file(), inbox()}, []string{now, ""})
	test.Has(t, see(), "just changed that step")
	p.keys("x")
	store.Write(filepath.Join(p.D, "STATUS.md"), "# T\n[ ] other\n") // it is gone
	test.HasNot(t, see(), "untick")
	test.Equal(t, p.mode, "")
}

func TestEscapeAndTabsLeaveTheStep(t *testing.T) {
	p, see, _, _ := stepsPane(t)
	for _, leave := range []string{"\x1b", "2"} {
		p.keys("1")
		see()
		p.keys("j")
		test.Has(t, see(), "x untick")
		p.keys(leave)
		test.Has(t, see(), "n note")
	}
	p.keys("j") // in Now, too
	test.Has(t, see(), "y approve")
	p.keys("1", "a")
	test.Has(t, see(), "choose a step first")
	test.HasNot(t, test.StripAll(p.Lines(90, 40, 0)), "\x00")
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
			p.Input(x.key)
			page := p.see(t, 50, 14, status...)
			test.Has(t, page, strings.SplitN(p.step.Text, " with", 2)[0]+" with")
		}
	}
}

func TestABusyAgentThatMarkedNoStep(t *testing.T) {
	p, doc := testPane(t), []string{"# T", "[x] a", "[ ] b"}
	p.who = &mux.Who{State: "working", Name: "x", Msg: "Pushing it"}
	test.HasNot(t, p.see(t, 60, 20, doc...), "not in the list") // a short turn needs no line
	p.busySince = time.Now().Add(-time.Minute)
	page := p.see(t, 60, 20, doc...)
	test.Has(t, page, "Pushing it  not in the list\n\n✓ a")
	test.Equal(t, strings.Count(page, "Pushing it"), 1)
	test.HasNot(t, p.see(t, 60, 20, "# T", "[~] b"), "not in the list")
	p.who.State = "idle"
	test.HasNot(t, p.see(t, 60, 20, doc...), "not in the list")
	test.Equal(t, []bool{status.Unmarked(doc), status.Unmarked([]string{"[~] a", "[ ] b"}), status.Unmarked([]string{"[x] a"})}, []bool{true, false, false})
}

func TestAddingAStepWithItsApproval(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	typed, works := "", true
	test.Swap(t, &mux.TypeIn, func(_ *mux.Place, _, text string) (string, bool) { typed = text; return "it is asking", works })
	see()
	p.keys("j", "a")
	test.Has(t, see(), "enter add", "tab add and approve")
	p.keys("\t") // nothing typed, nothing added
	test.Equal(t, file(), plan)
	p.keys("a", "post it", "\t")
	test.Has(t, see(), "added, but not approved: no agent linked")
	test.Has(t, file(), "\n- [ ] post it\n")
	test.Has(t, inbox(), `I added "post it" right after "make it"`)
	test.HasNot(t, inbox()+typed, "I approve")

	store.Write(filepath.Join(p.D, ".agent.json"), `{"mux":"tmux","pane":"%1"}`)
	p.who = &mux.Who{State: "idle", Name: "a"}
	store.Write(filepath.Join(p.D, "INBOX.md"), "")
	p.keys("b", "one\tstill pasted", "\x1b")
	test.Equal(t, typed, "") // a tab inside a paste is no yes
	p.keys("b", "deploy it", "\t")
	test.Has(t, typed, `I added "deploy it" right before "make it" (Build), and I approve it`, "only that")
	test.HasNot(t, typed, "\n")
	test.Has(t, file(), "- [ ] deploy it (approved)\n- [x] make it\n") // its turn comes later
	test.Equal(t, inbox(), "")

	works = false
	p.keys("a", "tell them", "\t")
	test.Has(t, see(), "not approved: it is asking")
	test.Has(t, file(), "- [ ] tell them\n")
	test.Has(t, inbox(), `I added "tell them"`)
	test.HasNot(t, inbox(), "I approve")
}

func TestClearingFinishedStepsAndUndoing(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	p.keys("j")
	test.Has(t, see(), "clear all done")
	p.keys("C")
	test.Equal(t, file(), strings.Replace(plan, "- [x] make it\n  - [x] small part\n  more about it\n", "", 1))
	test.Has(t, see(), "cleared 2 finished steps", "ship it")
	test.Equal(t, inbox(), "")
	p.keys("C")
	test.Equal(t, file(), plan)
	p.keys("C")
	store.Write(filepath.Join(p.D, "STATUS.md"), "# T\n- [ ] new\n") // the agent wrote since
	p.keys("C")
	test.Equal(t, file(), "# T\n- [ ] new\n")
	test.Has(t, see(), "no finished steps to clear")
}

func TestAcceptingWhatTheAgentSaysIsDone(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	store.Write(filepath.Join(p.D, "STATUS.md"), "# T\n- [ ] a\n- [ ] b\n- [ ] c\n")
	status.Keep(p.D)
	status.Plan(p.D, "# T\n- [x] a\n- [x] b\n- [x] c\n- [ ] d\n- [ ] look (you)\n")
	test.Has(t, see(), "0/5 ◇ 3 said done · 1 for you", "◇ a")
	narrow := test.StripAll(p.Lines(44, 6, 0))
	test.Has(t, narrow, "1 for you")
	test.HasNot(t, narrow, "3 said done")
	test.Has(t, test.StripAll(p.Lines(60, 6, 0)), "◇ 3 steps done or said done", "shift+a accept all   d open")
	see()
	p.keys("j")
	test.Has(t, see(), "x accept", "shift+a accept all")
	p.keys("x", "\r")
	test.Has(t, file(), "- [x] a ^s1\n- [?] b ^s2\n")
	early, _ := status.Accept(p.D, proc.Now()-60) // what the pane does by itself, once accept_after has passed
	test.Equal(t, early, 0)
	p.keys("A")
	test.Has(t, see(), "3/5", "accepted 2 steps as done")
	test.Has(t, file(), "- [x] c ^s3\n- [ ] d ^s4\n")
	test.Equal(t, inbox(), "") // nothing for the agent to do
	p.keys("C")
	test.Equal(t, file(), "# T\n- [ ] d ^s4\n- [ ] look ^s5 (you)\n")
	p.keys("C")
	test.Has(t, file(), "- [x] c ^s3\n")
}

func TestLettingTldpKeepTheSteps(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	test.Has(t, see(), "tldp can keep these steps")
	p.do("convert", nil)
	test.HasNot(t, see(), "tldp can keep these steps")
	test.Has(t, see(), "2 steps only said to be done · shift+a accepts all")
	test.Has(t, file(), "- [?] make it ^s1\n")
	test.Has(t, inbox(), "tldp keeps your list from now on")
	p.do("convert", nil)
	test.Has(t, see(), "tldp keeps these steps already")
}

func TestANewVersionComesBackToWhereYouWere(t *testing.T) {
	p, see, _, _ := stepsPane(t)
	p.keys("\x1b[B")
	test.Equal(t, p.atRest(), true) // a chosen step no longer keeps the pane on the old version
	was := see()
	test.Has(t, was, "x untick")
	next := testPane(t)
	next.name, next.D = p.name, p.D
	next.goBack(p.spot())
	test.Equal(t, test.StripAll(next.Lines(90, 40, 0)), was)
	p.keys("x")
	test.Equal(t, p.atRest(), false) // but what they type does
}
