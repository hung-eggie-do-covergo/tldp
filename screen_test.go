package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func testPane(t *testing.T) *Pane {
	swap(t, &root, t.TempDir())
	d := filepath.Join(root, "p")
	os.Mkdir(d, 0o755)
	write(filepath.Join(d, "STATUS.md"), "# T\n")
	t.Cleanup(func() { builtinThemes().use("terminal", true) })
	return newPane("p")
}

func (p *Pane) see(t *testing.T, w, h int, status ...string) string {
	t.Helper()
	if status == nil {
		status = []string{"# T", "[ ] a"}
	}
	lines := p.draw(status, w, h, 0)
	equal(t, len(lines), h)
	for _, l := range lines {
		if size(strip(l)) > w {
			t.Fatalf("wider than %d: %q", w, strip(l))
		}
	}
	return stripAll(lines)
}

func (p *Pane) keys(keys ...string) {
	for _, k := range keys {
		p.input(k)
	}
}

func TestNoteWithPasteAndEscape(t *testing.T) {
	p := testPane(t)
	inbox := filepath.Join(p.d, "INBOX.md")
	p.input("nab\x7fc\rd")
	equal(t, []string{p.mode, p.text, read(inbox)}, []string{"note", "ac d", ""})
	p.keys("\x1b")
	equal(t, p.mode, "")
	p.keys("n", "hé", "\r")
	matches(t, read(inbox), `\] hé\n$`)
}

func TestKeysStayOnTheLastLine(t *testing.T) {
	p := testPane(t)
	for _, h := range []int{6, 12, 40} {
		matches(t, p.see(t, 60, h), `\nn note.*space menu$`)
	}
	p.say(strings.Repeat("a message ", 9), 6)
	matches(t, p.see(t, 60, 30), `\nn note.*$`)
	p.keys("n", strings.Repeat("long ", 40))
	matches(t, p.see(t, 60, 30), `\nenter send.*$`)
}

func TestALongStatusScrolls(t *testing.T) {
	p, status := testPane(t), []string{"# T", "[x] first"}
	for i := 0; i < 40; i++ {
		status = append(status, fmt.Sprintf("[ ] step %d", i))
	}
	draw := func() string { p.see(t, 40, 16, status...); return p.see(t, 40, 16, status...) } // the hint appears one frame later
	has(t, draw(), "1 done", "↑↓ steps")
	matches(t, draw(), `↓ \d+ more`)
	seen := draw()
	for i := 0; i < 60; i++ {
		p.input("\x1b[B")
		seen += draw()
	}
	for i := 0; i < 40; i++ {
		matches(t, seen, fmt.Sprintf("step %d *\n", i))
	}
	hasNot(t, draw(), "more")
	matches(t, draw(), `↑ \d+ above`)
	p.input("\x1b[5~")
	has(t, draw(), "↓ 10 more")
	p.keys("\x1b[H", "d")
	has(t, draw(), "✓ first")
}

func TestMenuFitsFiltersAndRuns(t *testing.T) {
	p := testPane(t)
	card := entry("api#7", "tldp pr-state acme/api#7", "merged")
	card.Extra = strings.Repeat("T", 99)
	p.live = []*Entry{card}
	p.input(" ")
	for _, s := range [][2]int{{120, 50}, {60, 30}, {32, 12}, {24, 9}} {
		for i, row := range p.choices() {
			p.pick = i
			has(t, p.see(t, s[0], s[1]), first(row.Title, 8))
		}
	}
	p.input("open")
	equal(t, p.choices()[0].Title, "Open api#7")
	p.input("\r")
	equal(t, opened[len(opened)-1], "https://github.com/acme/api/pull/7")
	p.input(" ")
	p.input("zzz\r")
	equal(t, p.mode, "panel")
	has(t, p.see(t, 60, 30), "nothing matches")
	p.input("\x15write a\r")
	equal(t, p.mode, "note")
}

func TestMenuSaysWhyAnActionIsOff(t *testing.T) {
	p := testPane(t)
	p.keys(" ", "poke\r")
	has(t, p.said, "No agent is linked")
	p.who = &Who{State: "idle", Name: "a"}
	equal(t, p.unavailable("poke"), "")
	p.heard = true
	has(t, p.unavailable("poke"), "listening")
}

func TestThemeListPreviewsAndGoesBack(t *testing.T) {
	p := testPane(t)
	p.keys("t", "\x1b[B")
	equal(t, p.theme, "tokyo-night")
	p.see(t, 60, 30)
	p.input("\x1b")
	equal(t, []string{p.theme, p.mode}, []string{"terminal", ""})
	p.keys("t", "gruv", "\r")
	equal(t, []string{p.theme, p.mode}, []string{"gruvbox", ""})
}

func TestPrefixWaitsShowsAndCancels(t *testing.T) {
	p := testPane(t)
	p.config.Keys = []Binding{{[]string{"ctrl+b", "n"}, "note", nil}}
	p.input("n")
	equal(t, p.mode, "")
	p.input("\x02")
	has(t, p.see(t, 60, 30), "n  Write a note")
	p.input("\x1b")
	equal(t, len(p.seq), 0)
	p.input("\x02n")
	equal(t, p.mode, "note")
}

func TestTerminalBackgroundSwitchesTheTheme(t *testing.T) {
	p := testPane(t)
	p.do("theme", map[string]any{"name": "gruvbox"})
	p.keys("\x1b]11;rgb:ffff/ff", "ff/ffff\x1b\\") // the answer can arrive in two reads
	equal(t, p.dark, false)
	light := inkOf["warn"]
	p.input("\x1b]11;rgb:1a1a/1b1b/2626\x07")
	equal(t, p.dark, true)
	equal(t, inkOf["warn"] != light, true)
	equal(t, p.mode, "")
}

func TestReloadKeepsWorking(t *testing.T) {
	p := testPane(t)
	at := filepath.Join(t.TempDir(), "init.lua")
	t.Setenv("TLDP_CONFIG", at)
	write(at, `tldp.bind("x", function(ctx) ctx:run("theme", { name = "mono" }) ctx:note("from lua") end)`)
	p.input("R")
	equal(t, p.said, "reloaded")
	p.input("x")
	for i := 0; i < 100 && !strings.Contains(read(filepath.Join(p.d, "INBOX.md")), "from lua"); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	p.mu.Lock()
	equal(t, p.theme, "mono")
	p.mu.Unlock()
	has(t, read(filepath.Join(p.d, "INBOX.md")), "from lua")
	write(at, "oops(")
	p.input("R")
	has(t, p.said, "init.lua:1")
	p.input("n")
	equal(t, p.mode, "note")
}

func TestThePaneSurvivesItsFolderBeingRemoved(t *testing.T) {
	p := testPane(t)
	os.RemoveAll(p.d)
	has(t, stripAll(p.lines(60, 20, 0)), "folder was removed. Press q")
	p.keys("n", "hello", "\r")
	has(t, p.said, "not saved")
}

// --- tabs

var tabbed = []string{"# T", "intro", "## Build: api", "[x] one", "[ ] two", "## Waiting on", "- you: say yes (you)", "## Live", "same name", "## Empty", ""}

func tabPane(t *testing.T) *Pane {
	p := testPane(t)
	e := entry("api", "x", "failed")
	e.Code = 1
	p.live = []*Entry{e}
	return p
}

func TestEachSectionIsATabAndAllShowsEverything(t *testing.T) {
	p := tabPane(t)
	has(t, p.see(t, 60, 30, tabbed...), " Build 1/2 ", "intro", "api", "two", "say yes", "same name")
	equal(t, p.view.Tabs, []string{"All", "Now", "Live", "Build: api", "Waiting on", "Live 2"})
}

func TestLogsStayOutOfEverythingButTheirOwnTab(t *testing.T) {
	p, status := testPane(t), []string{"# T", "[ ] ship", "## Log", "- old story (you)", "[x] x", "## Login", "[ ] form"}
	for i := 1; i < 3; i++ {
		page := p.see(t, 60, 30, status...)
		has(t, page, "ship", "form", " 0/2", " Log")
		hasNot(t, page, "old story")
		hasNot(t, page, "for you")
		p.input("2")
	}
	equal(t, p.view.Tabs, []string{"All", "Now", "Steps", "Login", "Log"})
	p.input("5")
	has(t, p.see(t, 60, 30, status...), "old story")
}

func TestNowSaysWhatNeedsYouWhatBrokeAndWhatIsNext(t *testing.T) {
	p := tabPane(t)
	status := []string{"# T", "## Build", "[x] one", "[~] two", "[ ] three", "[ ] four", "## Waiting on", "- the bot", "- say yes (you)"}
	has(t, p.see(t, 60, 30, status...), "1 for you")
	equal(t, p.view.Tab, "All")
	p.input("2")
	page := p.see(t, 60, 30, status...)
	last := 0
	for _, x := range []string{"Needs you ─", "say yes", "Broken ─", "failed", "Doing ─", "two", "Next ─", "three"} {
		at := strings.Index(page, x)
		equal(t, at > last, true)
		last = at
	}
	for _, x := range []string{"one", "four", "the bot"} {
		hasNot(t, page, x)
	}
}

func TestMovingBetweenTabs(t *testing.T) {
	p := tabPane(t)
	p.keys("\x1b[D", "\x1b[Z", "3") // before anything was drawn there are no tabs
	p.see(t, 60, 30, tabbed...)
	for _, x := range [][3]string{{"3", "failed", "two"}, {"\t", "two", "failed"}, {"5", "say yes", "two"}, {"\x1b[D", "two", "say yes"}, {"6", "same name", "failed"},
		{"\x1b[C", "intro", "nothing"}, {"\x1b[Z", "same name", "intro"}, {"9", "same name", "intro"}, {"1", "intro", "nothing"}} {
		p.input(x[0])
		out := p.see(t, 60, 30, tabbed...)
		has(t, out, x[1])
		hasNot(t, out, x[2])
	}
}

func TestOverallProgressStaysWhileTheTabHasItsOwnCount(t *testing.T) {
	p, status := tabPane(t), []string{"# T", "## A", "[x] a", "## B", "[x] b", "[ ] c"}
	has(t, p.see(t, 60, 30, status...), "━ 2/3")
	p.input("5")
	has(t, p.see(t, 60, 30, status...), "━ 2/3", " B 1/2 ")
}

func TestAnIdleAgentStillMoves(t *testing.T) {
	p, seen := testPane(t), map[string]bool{}
	p.who = &Who{State: "idle", Name: "a"}
	for tick := 0; tick < 12; tick++ {
		seen[stripAll(p.draw([]string{"# T"}, 60, 20, tick))] = true
	}
	equal(t, len(seen), 3)
}

func TestATabThatDisappearsFallsBackToAll(t *testing.T) {
	p := tabPane(t)
	p.see(t, 60, 30, tabbed...)
	p.input("5")
	has(t, p.see(t, 60, 30, "# T", "intro", "## Build: api", "[ ] two"), "intro")
}

func TestNoTabsWhenThereIsNothingToSeparateOrNoRoom(t *testing.T) {
	p := testPane(t)
	p.see(t, 60, 30, "# T", "[ ] a", "[x] b")
	equal(t, len(p.view.Tabs), 0)
	p.see(t, 60, 10, tabbed...)
	equal(t, len(p.view.Tabs), 0)
}

func TestManyLongTabsStayOnTwoLinesThatFit(t *testing.T) {
	tabs := []Tab{}
	for i := 0; i < 20; i++ {
		tabs = append(tabs, Tab{fmt.Sprintf("A rather long heading %d", i), "1/2", ""})
	}
	for _, w := range []int{20, 34, 60} {
		rows := tabBar(tabs, 0, w)
		equal(t, len(rows), 2)
		for _, l := range rows {
			equal(t, size(strip(l)) <= w, true)
		}
	}
}

// --- what reaches the human

func alertPane(t *testing.T) (*Pane, *[]string, func(states ...string)) {
	p, sent := testPane(t), &[]string{}
	swap(t, &alert, func(_ *Place, _, text string) string { *sent = append(*sent, text); return "" })
	return p, sent, func(states ...string) {
		for _, state := range states {
			who := &Who{State: state, Name: "a"}
			p.agentChanged(p.who, who)
			p.who = who
		}
	}
}

func TestTheAgentsStateReachesTheHuman(t *testing.T) {
	p, sent, agent := alertPane(t)
	agent("idle", "working", "idle")
	equal(t, len(*sent), 0) // a short turn
	agent("working")
	p.busySince = p.busySince.Add(-(long + 1) * time.Second)
	agent("blocked", "working", "blocked", "working", "idle", "gone")
	equal(t, *sent, []string{"the agent needs your answer", "the agent has stopped working", "the agent has exited"})
}

func TestQuietWhenLookingOrSwitchedOff(t *testing.T) {
	p, sent, agent := alertPane(t)
	p.input("\x1b[I")
	agent("working", "blocked")
	p.input("\x1b[O")
	p.config.Set.Notify = false
	agent("working", "blocked")
	equal(t, len(*sent), 0)
	equal(t, p.mode, "")
	p.config.Set.Notify = true
	agent("working", "blocked")
	equal(t, len(*sent), 1)
}

func TestChangedChecksStandOut(t *testing.T) {
	p, sent, _ := alertPane(t)
	round := func(val string) { p.took([]Result{{Check{"ci", "x"}, val, "", 0}}) }
	round("running")
	equal(t, p.live[0].Since, 0.0)
	round("failed: unit")
	equal(t, *sent, []string{"ci: failed: unit"})
	equal(t, p.live[0].Since > 0, true)
	since := p.live[0].Since
	round("failed: unit")
	equal(t, p.live[0].Since, since)
}

// --- review

const (
	one = "diff --git a/f.py b/f.py\n--- a/f.py\n+++ b/f.py\n@@ -1,4 +1,5 @@\n a\n-b\n+c\n+\tif x:\x1b[31m\n d\n-e\n+f\n"
	two = "diff --git a/g.py b/g.py\nnew file mode 100644\n--- /dev/null\n+++ b/g.py\n@@ -0,0 +1,2 @@\n+one\n+two\n"
)

func testReview(t *testing.T, diff *string) (*Reviewer, func() *Reviewer) {
	p := testPane(t)
	swap(t, &agentDiff, func(string, []string) string { return *diff })
	open := func() *Reviewer { return newReviewer(p.d, "/x/repo", nil, false) }
	return open(), open
}

func (r *Reviewer) see(t *testing.T, w, h int) string {
	t.Helper()
	lines := r.lines(w, h, 0)
	equal(t, len(lines), h)
	for _, l := range lines {
		if size(strip(l)) > w {
			t.Fatalf("wider than %d: %q", w, strip(l))
		}
	}
	return stripAll(lines)
}

func (r *Reviewer) on(text string) {
	for i, x := range r.rows {
		if x.Change != nil && x.Change.Text == text {
			r.at = i
			return
		}
	}
	panic("no line " + text)
}

func TestPlaces(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	for _, line := range []string{"-b", "+c", " d"} {
		r.on(line)
		r.input("cabout " + line + "\r")
	}
	r.on(" a")
	r.input("vjjjcthese\r")
	r.on("-b")
	r.input("k")
	r.input("ghello\x15")
	r.input("acall\x7f\x7f\x7f\x7fwhole\r")
	r.on("diff --git a/g.py b/g.py")
	r.input("cfile\r")
	r.input("s")
	equal(t, r.over, true)
	equal(t, r.sent, []Said{{"", "whole"}, {"f.py:2 (deleted line)", "about -b"}, {"f.py:2", "about +c"}, {"f.py:1-2", "these"}, {"f.py:4", "about  d"}, {"g.py", "file"}})
}

func TestReviewDrawing(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	page := r.see(t, 70, 30)
	hasNot(t, page, "\x1b")
	has(t, page, "Review of repo", "0/2 files reviewed · 0 comments", "f.py  +3 -2", "    2 -b", "    3 +    if x:", "g.py  +2 -0", "c comment")
	r.on("+c")
	r.input("cwhy?\r")
	has(t, r.see(t, 70, 30), "▎why?")
	r.lines(12, 5, 0)
	r.lines(30, 9, 0)
	r.see(t, 200, 60)
	r.input("?")
	has(t, r.see(t, 100, 30), "mark the file reviewed")
	r.see(t, 40, 30)
}

func TestSideBySide(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.on("+c")
	r.input("t")
	page := r.see(t, 90, 30)
	matches(t, page, `(?m)^▌    2 -b +│    2 \+c +$`)
	matches(t, page, `    3  d +│    4  d `) // each side has its own number
	matches(t, page, `\n +│    3 \+    if x:`)
	r.input("cnew\r")
	r.input("hcold\r")
	for _, l := range strings.Split(r.see(t, 90, 30), "\n") {
		if at := strings.Index(l, "▎"); at >= 0 {
			equal(t, size(l[:at]) > 45, strings.Contains(l, "new"))
		}
	}
	r.input("lvjjcrange\r")
	r.input("t")
	hasNot(t, r.see(t, 90, 30), "│")
	r.input("s")
	equal(t, r.sent, []Said{{"f.py:2 (deleted line)", "old"}, {"f.py:2", "new"}, {"f.py:2", "range"}})
}

func TestSideBySideEdges(t *testing.T) {
	diff := one + two
	r, open := testReview(t, &diff)
	r.input("t")
	for _, keys := range []string{"G", "/two\r", "g", "}]", "r", " ", "vjjj", "\x1b", "x"} {
		r.input(keys)
		r.see(t, 80, 12)
	}
	has(t, r.see(t, 60, 12), "Too narrow")
	equal(t, r.split, false)
	diff = "diff --git a/w b/w\n--- a/w\n+++ b/w\n@@ -1,2 +1,1 @@\n-" + strings.Repeat("漢字", 160) + "\n-gone\n+" + strings.Repeat("y", 900) + "\n"
	r = open()
	r.input("tjj")
	for _, w := range []int{80, 81, 133} {
		cut := 0
		for _, l := range r.lines(w, 30, 0) {
			if l = strip(l); strings.Contains(l, "│") {
				wide := 0
				for _, ch := range l {
					wide += columns(ch)
				}
				equal(t, wide == w || wide == w-1, true)
				cut += strings.Count(l, "…")
			}
		}
		equal(t, cut, 2) // both sides say that they were cut
	}
}

func TestALineThatJustFitsIsNotMarkedAsCut(t *testing.T) {
	diff := "diff --git a/w b/w\n--- a/w\n+++ b/w\n@@ -0,0 +1 @@\n+" + strings.Repeat("y", 6*31) + "\n"
	r, _ := testReview(t, &diff)
	hasNot(t, r.see(t, 40, 30), "…")
}

func TestLongDiffKeepsTheCursorInView(t *testing.T) {
	diff := "diff --git a/l b/l\n--- a/l\n+++ b/l\n@@ -0,0 +1,400 @@\n"
	for i := 0; i < 400; i++ {
		diff += fmt.Sprintf("+line %d %s\n", i, strings.Repeat("x", i%150))
	}
	r, _ := testReview(t, &diff)
	for _, keys := range []string{"G", "\x15", "g", "\x04\x04", strings.Repeat("k", 9), strings.Repeat("j", 30), "/line 333\r", "N"} {
		r.input(keys)
		has(t, r.see(t, 60, 20), "▌")
	}
	has(t, r.see(t, 60, 20), "line 333 ")
}

func TestDraftSurvivesAndReviewedComesBack(t *testing.T) {
	diff := one + two
	r, open := testReview(t, &diff)
	r.on("+c")
	r.input("cwhy?\r")
	r.input("q")
	has(t, r.see(t, 70, 30), "Send 1 comment to the agent?")
	r.input("n")
	equal(t, r.over && len(r.sent) == 0, true)
	r = open()
	has(t, r.see(t, 70, 30), "▎why?")
	r.on("+c")
	r.input("r")
	has(t, r.see(t, 70, 30), "1/2 files")
	hasNot(t, r.see(t, 70, 30), "+c")
	equal(t, r.file(), "g.py")
	diff = strings.Replace(one, "+c", "+changed", 1) + two
	r = open()
	has(t, r.see(t, 70, 30), "0/2 files", "f.py:2, changed since: why?")
	r.input("s")
	equal(t, r.sent, []Said{{"f.py:2 (it was: c)", "why?"}})
}

func TestCommentsInAFoldedFileAreSent(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.on("+c")
	r.input("cwhy?\r")
	r.input("r")
	has(t, r.see(t, 70, 30), "✓ f.py  +3 -2  1 comment")
	r.input("s")
	equal(t, r.sent, []Said{{"f.py:2", "why?"}})
}

func TestEditDeleteAndNothingToSend(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.on("+one")
	r.input("cfirst\r")
	r.input("jc second\r")
	has(t, r.see(t, 70, 30), "▎first second")
	r.input("x")
	r.input("s")
	equal(t, r.over || len(r.comments) > 0, false)
	has(t, r.see(t, 70, 30), "No comments yet")
	r.input("q")
	equal(t, r.over, true)
}

func TestEmptyAndVanished(t *testing.T) {
	diff := one + two
	r, open := testReview(t, &diff)
	r.on("+one")
	r.input("ckeep me\r")
	diff = ""
	r = open()
	has(t, r.see(t, 70, 30), "keep me")
	r.input("gGjk[]{}vcxrn")
	os.Remove(filepath.Join(r.d, ".review.json"))
	r = open()
	r.input("gGjk[]{}vcxr n")
	has(t, r.see(t, 70, 30), "Nothing to review")
}

func TestPasteDoesNotSaveEarly(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.on("+c")
	r.input("c")
	r.input("two\rlines")
	equal(t, []string{r.mode, r.text}, []string{"write", "two lines"})
}

func TestNoKeyAtAnySizeBreaksAScreen(t *testing.T) {
	diff := one + two
	r, open := testReview(t, &diff)
	swap(t, &show, func(*Place, []string, string, bool, int, bool) (*Place, error) { return nil, nil })
	swap(t, &poke, func(*Place, string, string) string { return "" })
	swap(t, &goTo, func(*Place) string { return "" })
	write(filepath.Join(r.d, ".agent.json"), `{"mux":"tmux","pane":"%1"}`)
	keys := append(strings.Split("zjkhlgGnNcvxartRsqw/?{}[] :pdmy12", ""), "\r", "\x1b", "\x7f", "\x15", "\x17", "\x04", "\t", "\x1b[A", "\x1b[C", "\x1b[Z", "\x1b[6~", "\x1b[I", "漢", "word", "\x1b]")
	rnd := rand.New(rand.NewSource(1))
	for n := 0; n < 400; n++ {
		p := newPane("p")
		p.live = []*Entry{entry("c", "x", strings.Repeat("漢", n%200))}
		s, lines := &p.Screen, func(w, h int) []string { return p.draw(tabbed, w, h, 0) }
		if n%2 == 0 {
			r := open()
			s, lines = &r.Screen, func(w, h int) []string { return r.lines(w, h, 0) }
		}
		typed := ""
		func() {
			defer func() {
				if x := recover(); x != nil {
					t.Fatalf("after %s: %v", typed, x)
				}
			}()
			for i := 0; i < 40 && !s.over; i++ {
				key, w, h := keys[rnd.Intn(len(keys))], 20+rnd.Intn(130), 1+rnd.Intn(50)
				typed += fmt.Sprintf(" %q", key)
				s.input(key)
				if !s.over && len(lines(w, h)) > h {
					t.Fatalf("too tall for %dx%d after %s", w, h, typed)
				}
			}
		}()
	}
}

// --- worktrees

type repoTest struct {
	*testing.T
	d, tmp, repo, wt string
	start            time.Time
}

func gitDo(t *testing.T, at string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", at, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
}

func makeRepo(t *testing.T, at string) string {
	os.MkdirAll(at, 0o755)
	gitDo(t, at, "init", "-q", "-b", "main")
	write(filepath.Join(at, "f"), "a\n")
	gitDo(t, at, "add", ".")
	gitDo(t, at, "commit", "-qm", "x")
	return at
}

func newRepoTest(t *testing.T) *repoTest {
	p := testPane(t)
	tmp, _ := filepath.EvalSymlinks(root)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(tmp, "claude"))
	x := &repoTest{t, p.d, tmp, makeRepo(t, filepath.Join(tmp, "shop")), filepath.Join(tmp, "wt"), time.Now().Add(-10 * time.Minute)}
	save(filepath.Join(p.d, ".agent.json"), Place{Pane: "1", Cwd: tmp, Session: "s-1"})
	gitDo(t, x.repo, "worktree", "add", "-q", "-b", "export", x.wt)
	return x
}

func (x *repoTest) change(repo string, age time.Duration) {
	write(filepath.Join(repo, "f"), "b\n")
	at := time.Now().Add(-age)
	os.Chtimes(filepath.Join(repo, "f"), at, at)
}

// did writes the session record: one tool input a minute.
func (x *repoTest) did(cwd string, inputs ...map[string]string) {
	at := func(n int) string {
		return x.start.Add(time.Duration(n) * time.Minute).UTC().Format("2006-01-02T15:04:05.000Z")
	}
	text := "not json\n" + fmt.Sprintf(`{"timestamp":%q,"message":{"content":"hello"}}`, at(0)) + "\n"
	for i, input := range inputs {
		b, _ := json.Marshal(input)
		text += fmt.Sprintf(`{"timestamp":%q,"cwd":%q,"message":{"content":[{"type":"tool_use","name":"X","input":%s}]}}`, at(i+1), cwd, b) + "\n"
	}
	log := filepath.Join(x.tmp, "claude/projects/x/s-1.jsonl")
	os.MkdirAll(filepath.Dir(log), 0o755)
	write(log, text)
}

func bash(cmd string) map[string]string { return map[string]string{"command": cmd} }

func (x *repoTest) found() string {
	out := []string{}
	for _, t := range agentTrees(x.d) {
		out = append(out, fmt.Sprintf("%s:%s:%s:%d", filepath.Base(t.Path), t.Name, t.Branch, t.Files))
	}
	return strings.Join(out, " ")
}

func TestEveryWayToNameAWorktree(t *testing.T) {
	x := newRepoTest(t)
	x.change(x.wt, 0)
	for _, input := range []map[string]string{{"file_path": x.wt + "/f"}, bash("cd " + x.wt + " && make"), bash("git -C wt status"), bash("W=" + x.wt + "; sed -i s/a/b/ $W/f"), bash(`cat "` + x.wt + `/f"`)} {
		x.did(x.tmp, input)
		equal(t, x.found(), "wt:shop:export:1")
	}
	x.did(x.wt, bash("ls"))
	equal(t, x.found(), "wt:shop:export:1")
}

func TestOnlyChangesMadeSinceTheAgentBegan(t *testing.T) {
	x := newRepoTest(t)
	old, unchanged := makeRepo(t, filepath.Join(x.tmp, "old")), makeRepo(t, filepath.Join(x.tmp, "clean"))
	x.change(x.wt, 0)
	x.change(old, time.Hour)
	x.change(makeRepo(t, filepath.Join(x.tmp, "unnamed")), 0)
	x.did(x.tmp, bash(fmt.Sprintf("cd %s; cd %s; cd %s; curl https://example.com/a; sed 's/x/y/' /nope", old, unchanged, x.wt)))
	equal(t, x.found(), "wt:shop:export:1")
	os.Remove(filepath.Join(old, "f")) // deleting counts as a change too
	has(t, x.found(), "wt:shop", "old:old")
}

func TestLastUsedFirst(t *testing.T) {
	x := newRepoTest(t)
	x.change(x.wt, 0)
	x.change(x.repo, 0)
	x.did(x.tmp, bash("cd "+x.repo), bash("cd "+x.wt))
	for i := 0; i < 3; i++ {
		equal(t, x.found(), "wt:shop:export:1 shop:shop:main:1")
	}
	x.did(x.tmp, bash("cd "+x.wt), bash("cd "+x.repo))
	equal(t, x.found(), "shop:shop:main:1 wt:shop:export:1")
}

func TestDeclaredWinsAndNoRecordFindsNothing(t *testing.T) {
	x := newRepoTest(t)
	x.change(x.wt, 3*time.Hour)
	x.change(x.repo, 0)
	x.did(x.tmp, bash("cd "+x.repo))
	save(filepath.Join(x.d, ".trees.json"), declaredTrees{[]string{x.wt}})
	equal(t, x.found(), "wt:shop:export:1")
	os.Remove(filepath.Join(x.d, ".trees.json"))
	for _, session := range []string{"", "../s-1", "other"} {
		save(filepath.Join(x.d, ".agent.json"), Place{Pane: "1", Session: session})
		equal(t, x.found(), "")
	}
}

func TestPickerAndDraftsPerWorktree(t *testing.T) {
	x := newRepoTest(t)
	x.change(x.wt, 0)
	x.change(x.repo, 0)
	x.did(x.tmp, bash("cd "+x.repo), bash("cd "+x.wt))
	for _, top := range []string{x.repo, x.wt} {
		r := newReviewer(x.d, top, nil, true)
		has(t, stripAll(r.lines(80, 20, 0)), "Review of shop · ")
		r.input("ca note\r")
		r.input("w")
		equal(t, r.leave, true)
	}
	kept := drafts(x.d)
	equal(t, []int{len(kept), len(kept[x.wt].Comments), len(kept[x.repo].Comments)}, []int{2, 1, 1})
	p := newPicker(x.d, agentTrees(x.d))
	for _, s := range [][2]int{{70, 20}, {40, 8}} {
		page := p.lines(s[0], s[1], 0)
		equal(t, len(page), s[1])
		has(t, stripAll(page), "1  shop · export")
	}
	matches(t, stripAll(p.lines(70, 20, 0)), regexp.QuoteMeta("1 file changed · last used 8m ago · 1 unsent comment"))
	p.input("jj\r")
	equal(t, p.picked.Path, x.repo)
}

func TestMergedPRsStepAside(t *testing.T) {
	p := testPane(t)
	done, open := entry("api#7", "tldp pr-state acme/api#7", "merged"), entry("web#8", "tldp pr-state acme/web#8", "approved · checks passed")
	done.Extra, done.Since, open.Extra = "Add export", now()-7200, "Show it"
	p.live = []*Entry{done, open}
	matches(t, stripAll(p.draw([]string{"# T"}, 60, 30, 0)), `web#8 Show it\n +approved · checks passed\n✓ api#7 merged · 2h ago  Add export\n`)
	p.see(t, 24, 12)
	done.Since, done.Moved = now(), map[string]bool{"merged": true} // stands out at first
	matches(t, stripAll(p.draw([]string{"# T"}, 60, 30, 0)), `api#7 Add export\n +merged`)
}

func TestScheduledIsOneTab(t *testing.T) {
	p := testPane(t)
	p.jobs = []Job{{ID: "1", Text: "check the deploy", Next: time.Now().Add(time.Hour)}}
	status := []string{"# T", "[ ] a", "## Scheduled", "- then tell QA (you)", "## Later", "- b"}
	screen := stripAll(p.draw(status, 60, 30, 0))
	equal(t, strings.Count(screen, "Scheduled"), 2) // the tab and the heading
	has(t, screen, "check the deploy")
	has(t, screen, "then tell QA")
	p.view.Tab = "Scheduled"
	screen = stripAll(p.draw(status, 60, 30, 0))
	has(t, screen, "then tell QA")
	hasNot(t, screen, "- b")
	p.jobs, p.view.Tab = nil, "Scheduled" // nothing planned: an ordinary section
	has(t, stripAll(p.draw(status, 60, 30, 0)), "then tell QA")
}

func TestStaleStepsAndMissedChecksShow(t *testing.T) {
	p := testPane(t)
	at := filepath.Join(p.d, "STATUS.md")
	draw := func() string { return stripAll(p.draw(splitLines(read(at)), 60, 30, 0)) }
	write(at, "# T\n[~] a\n")
	hasNot(t, draw(), "updated")
	old := time.Now().Add(-3 * time.Hour)
	os.Chtimes(at, old, old)
	has(t, draw(), "0/1 · updated 3h ago")
	raw := func() string { return strings.Join(p.draw(splitLines(read(at)), 60, 30, 0), "\n") }
	hasNot(t, raw(), paint("updated 3h ago", "warn"))
	p.who = &Who{State: "working", Name: "a"}
	has(t, raw(), paint("updated 3h ago", "warn"))
	write(at, "# T\n[~] a\n[ ] b (you)\n")
	recent := time.Now().Add(-12 * time.Minute)
	os.Chtimes(at, recent, recent)
	has(t, stripAll(p.draw(splitLines(read(at)), 50, 30, 0)), "0/2 · 1 for you · 12m old") // no room for more
	for minutes, shown := range map[float64]bool{0: false, 5: true, 20: false} {
		p.config.Set.OldAfter = minutes
		equal(t, strings.Contains(draw(), "updated 12m ago"), shown)
	}
	p.config.Set.OldAfter = 10
	write(at, "# T\n[x] a\n")
	os.Chtimes(at, old, old)
	hasNot(t, draw(), "updated")
	p.who, p.heard, p.blind = &Who{State: "idle", Name: "a"}, true, true
	has(t, draw(), "hears notes, not checks")
}

func TestANarrowReviewStillSaysHowToCommentAndSend(t *testing.T) {
	diff := one + two
	r, _ := testReview(t, &diff)
	r.many = true
	has(t, r.see(t, 48, 20), "c comment")
	has(t, r.see(t, 48, 20), "z zoom")
	r.on("+c")
	r.input("c")
	r.input("why\r")
	r.input("jj")
	for _, key := range []string{"c comment", "s send 1", "q close"} {
		has(t, r.see(t, 48, 20), key)
	}
	has(t, r.see(t, 130, 20), "w worktrees")
}
