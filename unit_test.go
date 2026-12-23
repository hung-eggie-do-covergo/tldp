package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

var codesRe = regexp.MustCompile(`\x1b\]8;;.*?\x1b\\|\x1b\[[0-9;]*m`)

func strip(s string) string { return codesRe.ReplaceAllString(s, "") }

func stripAll(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strip(l)
	}
	return strings.Join(out, "\n")
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %#v\nwant %#v", got, want)
	}
}

func has(t *testing.T, text string, wanted ...string) {
	t.Helper()
	for _, w := range wanted {
		if !strings.Contains(text, w) {
			t.Fatalf("no %q in:\n%s", w, text)
		}
	}
}

func hasNot(t *testing.T, text, unwanted string) {
	t.Helper()
	if strings.Contains(text, unwanted) {
		t.Fatalf("%q is in:\n%s", unwanted, text)
	}
}

func matches(t *testing.T, text, pattern string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(text) {
		t.Fatalf("no match for %q in:\n%s", pattern, text)
	}
}

func swap[T any](t *testing.T, at *T, with T) {
	old := *at
	*at = with
	t.Cleanup(func() { *at = old })
}

const prA = "tldp pr-state acme/api#38"

func entry(label, cmd, val string) *Entry { return &Entry{Label: label, Cmd: cmd, Val: &val} }

func result(val string, code int) Result { return Result{Check{"l", "x"}, val, "", code} }

// --- checks

func TestOneFailureKeepsTheLastValue(t *testing.T) {
	e := settle(entry("l", "x", "OPEN"), result("could not resolve host", 1))
	equal(t, []any{e.val(), e.Fails}, []any{"OPEN", 1})
	e = settle(e, result("OPEN", 0))
	equal(t, []any{e.val(), e.Fails}, []any{"OPEN", 0})
}

func TestALastingFailureIsNews(t *testing.T) {
	e := entry("l", "x", "OPEN")
	for i := 0; i < tries; i++ {
		e = settle(e, result("no such repo", 1))
	}
	equal(t, []any{e.val(), e.Code}, []any{"no such repo", 1})
}

func TestEmptyOutputIsAFailureOnlyAfterAValue(t *testing.T) {
	equal(t, settle(entry("l", "x", "5"), result("", 0)).val(), "5")
	equal(t, settle(nil, result("", 0)).Val != nil, true)
}

// pull is GitHub's answer about a PR. runs: name, conclusion, started, status.
func pull(fields string, runs ...[4]string) string {
	nodes := []string{}
	if runs == nil {
		runs = [][4]string{{"unit", "SUCCESS", "1", "COMPLETED"}}
	}
	for _, r := range runs {
		nodes = append(nodes, fmt.Sprintf(`{"__typename":"CheckRun","name":%q,"conclusion":%q,"startedAt":%q,"status":%q,"checkSuite":null}`, r[0], r[1], r[2], r[3]))
	}
	base := fmt.Sprintf(`{"title":"Add export","state":"OPEN","isDraft":false,"reviewDecision":"REVIEW_REQUIRED","mergeable":"MERGEABLE","mergeStateStatus":"BLOCKED","reviewThreads":{"nodes":[]},
"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"SUCCESS","contexts":{"totalCount":%d,"nodes":[%s]}}}}]}%s}`, len(nodes), strings.Join(nodes, ","), fields)
	return strings.ReplaceAll(base, "\n", "")
}

func partsOf(t *testing.T, reply string) []string {
	var pr PR
	if err := json.Unmarshal([]byte(reply), &pr); err != nil {
		t.Fatal(err)
	}
	return pr.parts()
}

func TestAPRInPlainWords(t *testing.T) {
	equal(t, partsOf(t, pull(`,"state":"MERGED"`)), []string{"merged"})
	equal(t, partsOf(t, pull(`,"isDraft":true,"reviewDecision":"","mergeable":"CONFLICTING","reviewThreads":{"nodes":[{"isResolved":false},{"isResolved":true}]}`)),
		[]string{"draft", "no review required", "merge conflicts", "checks passed", "1 open thread"})
	has(t, strings.Join(partsOf(t, pull(`,"commits":{"nodes":[{"commit":{"statusCheckRollup":null}}]}`)), sep), "no checks")
}

func TestARerunReplacesTheFailedCheck(t *testing.T) {
	has(t, strings.Join(partsOf(t, pull("", [4]string{"unit", "SUCCESS", "2", "COMPLETED"}, [4]string{"unit", "FAILURE", "1", "COMPLETED"})), sep), "checks passed")
	has(t, strings.Join(partsOf(t, pull("", [4]string{"unit", "FAILURE", "1", "COMPLETED"}, [4]string{"lint", "TIMED_OUT", "1", "COMPLETED"}, [4]string{"e2e", "", "1", "QUEUED"})), sep), "2 checks failed")
}

func TestWhatReachesTheHuman(t *testing.T) {
	const pr, base = "tldp pr-state a/b#1", "needs review · checks running · no open threads"
	news := func(cmd, a, b string, code int) string {
		e := entry("l", cmd, b)
		e.Code = code
		return alertNews(entry("l", cmd, a), e)
	}
	equal(t, news(pr, base, strings.Replace(base, "running", "passed", 1), 0), "")
	equal(t, news(pr, base, "changes requested · 2 checks failed · 1 open thread", 0), "changes requested, 2 checks failed, new review comments")
	equal(t, news(pr, base, "merged", 0), "merged")
	equal(t, news(pr, base, "gh: no network", 1), "")
	equal(t, news("x", "running", "failed: x", 0), "failed: x")
	equal(t, news("x", "running", "success", 0), "")
	equal(t, alertNews(nil, entry("l", pr, "merged")), "")
}

func TestTheNewRexBlockIsNotTheAnchor(t *testing.T) {
	equal(t, created(`{"anchor_id":"block:agent","block_ids":["block:new"]}`, "block_ids", 0), "block:new")
	equal(t, created(`{"block_ids":[]}`, "block_ids", 0), "")
	equal(t, created("oops", "block_ids", 0), "")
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
	equal(t, urls("see api#38.", known), []string{"https://github.com/acme/api/pull/38"})
	equal(t, urls("web#2 and foo/bar#2", known), []string{"https://github.com/acme/web/pull/2", "https://github.com/foo/bar/pull/2"})
	equal(t, urls("[T](https://x.y/z) https://x.y/a#b", known), []string{"https://x.y/z", "https://x.y/a#b"})
	equal(t, urls("a#1", nil), []string(nil))
	equal(t, urls("/a/b/api#1 x", known), []string(nil))
	equal(t, strip(fit("abc web#2106 tail", 10, known, "")), "abc web#2…")
}

func TestWrapKeepsEveryWordAndLink(t *testing.T) {
	rows := wrap("one two api#38 "+strings.Repeat("x", 12), 8, known, "", 2)
	equal(t, stripAll(rows), "one two\n  api#38\n  xxxxxx\n  xxxxxx")
	has(t, rows[1], "pull/38")
}

func TestTheFooterSurvivesAFullPane(t *testing.T) {
	live := []*Entry{}
	for i := 0; i < 20; i++ {
		live = append(live, entry(fmt.Sprint(i), "x", "x"))
	}
	for h := 3; h < 30; h++ {
		f := Frame{Name: "n", Dir: t.TempDir(), Status: []string{"# T", "[ ] a"}, Live: live, Width: 40, Height: h, Footer: []string{"p1", "p2"}}.draw()
		equal(t, f[len(f)-2:], []string{"p1", "p2"})
		equal(t, len(f) <= h, true)
	}
}

func TestAShortPaneFoldsFinishedStepsFirst(t *testing.T) {
	f := Frame{Name: "n", Dir: t.TempDir(), Status: []string{"# T", "[x] one", "[x] two", "[ ] three", "## Waiting on", "- you"}, Width: 40, Height: 8}.draw()
	equal(t, stripAll(f[3:7]), "✓ 2 done\n○ three\nWaiting on "+strings.Repeat("─", 29)+"\n- you")
}

func TestEscapeCodesAreDropped(t *testing.T) {
	equal(t, clean("\033]52;c;ZXZpbA==\007a\033[31mb\033[0m\033c\r"), "abc")
	equal(t, clean("a\xffb\tc"), "a\uFFFDb c")
}

func TestFramesFitEverySize(t *testing.T) {
	d, at := t.TempDir(), now()
	write(filepath.Join(d, "checks.tsv"), "api#38\t"+prA+"\n")
	card := entry("api#38", prA, "changes requested · merge conflicts · 12 checks failed · 3 open threads")
	card.Extra, card.Since, card.Moved = strings.Repeat("T", 90), at-5, map[string]bool{"3 open threads": true}
	running, failed, stale := entry("ci", "x", "running"), entry("bad", "x", "failed "+strings.Repeat("y", 90)), entry("old", "x", strings.Repeat("y", 90))
	running.Since, failed.Code, stale.Fails, stale.Since = at-5, 1, 2, at-5
	live := []*Entry{card, {Label: "web#1", Cmd: "tldp pr-state acme/api#1", Error: "gh: could not resolve host", Fails: 1}, running, failed, stale, {Label: "new", Cmd: "x", Error: "boom", Fails: 1}}
	status := []string{"# T [P](https://x.y)", "", "- [x] done a#1", "[~] doing", "- [ ] todo", "## Waiting on", "- " + strings.Repeat("z", 200)}
	for _, s := range [][2]int{{100, 50}, {45, 40}, {30, 14}, {20, 5}} {
		f := Frame{Name: "n", Dir: d, Status: status, Live: live, Busy: true, Width: s[0], Height: s[1], Now: at, Tick: 1}.draw()
		equal(t, len(f) <= s[1], true)
		for _, l := range f {
			if n := size(strip(l)); n > s[0] && (s[0] >= 40 || n > s[0]+20) {
				t.Fatalf("%d wide at %v: %q", n, s, strip(l))
			}
		}
	}
	f := Frame{Name: "n", Dir: d, Status: status, Live: live, Busy: true, Width: 100, Height: 50, Now: at, Tick: 1}.draw()
	matches(t, strip(f[1]), " 1/3$")
	has(t, stripAll(f), "\n  changes requested · merge conflicts · 12 checks failed · 3 open threads · 5s ago\n")
	Frame{Name: "n", Dir: d, Width: 40, Height: 20}.draw()
}

func TestFoldAndChunks(t *testing.T) {
	equal(t, fold("one two  three", 7), []string{"one two", "three"})
	equal(t, fold("ab "+strings.Repeat("x", 12), 6), []string{"ab xxx", "xxxxxx", "xxx"})
	equal(t, chunks("abcdef", 3), []string{"abc", "def", ""})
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
	themes := builtinThemes()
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
	themes := builtinThemes()
	themes.add("mine", Theme{Extends: "gruvbox", Both: map[string]string{"warn": "bold #123456"}, Dark: map[string]string{"bg": "#000000"}})
	light, _ := themes.look("mine", false, 0)
	dark, _ := themes.look("mine", true, 0)
	equal(t, []string{light["warn"], light["bg"], dark["bg"]}, []string{"bold #123456", "none", "#000000"})
	equal(t, light["good"], themes.ByID["gruvbox"].Light["good"])
	for _, bad := range []Theme{{Both: map[string]string{"wran": "red"}}, {Extends: "nope"}, {Extends: "mine"}} {
		themes.add("mine", bad)
		if _, err := themes.look("mine", true, 0); err == nil {
			t.Error("accepted", bad)
		}
	}
	if _, err := sgr("#12345", false); err == nil {
		t.Error("accepted a short colour")
	}
	t.Setenv("COLORTERM", "")
	code, _ := sgr("bold #ff8800 bright-red", false)
	equal(t, code, "1;38;5;208;91")
}

func TestTerminalInput(t *testing.T) {
	names := []string{}
	for _, k := range readKeys("aR\x02\x1b[A\x1b[1;5C\x1bx\x1b[Z \r\x1b") {
		names = append(names, k.Name)
	}
	equal(t, names, []string{"a", "shift+r", "ctrl+b", "up", "ctrl+right", "alt+x", "shift+tab", "space", "enter", "esc"})
}

func TestKeyNames(t *testing.T) {
	prefix, _ := parseKeys("Ctrl+B", nil)
	for spec, want := range map[string][]string{"prefix+n": {"ctrl+b", "n"}, "ctrl+b>R": {"ctrl+b", "shift+r"}, "alt+ctrl+Up": {"ctrl+alt+up"}} {
		got, err := parseKeys(spec, prefix)
		equal(t, err, nil)
		equal(t, got, want)
	}
	for _, bad := range []string{"cmd+n", "nope", "ctrl+", ""} {
		if _, err := parseKeys(bad, nil); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// --- init.lua

func config(t *testing.T, text string) *Config {
	p := filepath.Join(t.TempDir(), "init.lua")
	write(p, text)
	c := newConfig(p)
	t.Cleanup(c.stop)
	return c
}

func TestEverythingInInitLua(t *testing.T) {
	c := config(t, `
		print("noise") io.write("noise") io.stdout:write("noise")
		tldp.set{ prefix = "ctrl+a", theme = "mine" }
		tldp.theme("mine", { extends = "gruvbox", light = { warn = "#101010" } })
		tldp.unbind("prefix+p")
		tldp.bind("ctrl+t", "theme", { name = "mono" })
		tldp.bind("prefix+x>y", function(ctx) ctx:say(ctx.name .. " " .. ctx.state) end)
		tldp.action{ name = "hi", title = "Say hi", run = function(ctx, args)
		  ctx:note('a "quoted"\n' .. args.x) ctx:run("theme", { name = "mono" }) ctx.say("done") end }
	`)
	equal(t, c.Error, "")
	equal(t, c.Set.Theme, "mine")
	equal(t, c.binding([]string{"ctrl+a", "n"}).Action, "note")
	equal(t, c.binding([]string{"n"}) == nil, true)
	equal(t, c.binding([]string{"ctrl+a", "p"}) == nil, true)
	equal(t, *c.binding([]string{"ctrl+t"}), Binding{[]string{"ctrl+t"}, "theme", map[string]any{"name": "mono"}})
	fn, _ := strconv.Atoi(c.binding([]string{"ctrl+a", "x", "y"}).Action[4:])
	todo, err := c.call(fn, map[string]any{"name": `é"]]..os.exit()..[["`, "state": "idle"}, nil)
	equal(t, err, nil)
	equal(t, todo, []Todo{{Op: "say", Text: `é"]]..os.exit()..[[" idle`}})
	todo, err = c.call(c.runs["hi"], map[string]any{}, map[string]any{"x": "z"})
	equal(t, err, nil)
	equal(t, todo, []Todo{{Op: "note", Text: "a \"quoted\"\nz"}, {Op: "run", Text: "theme", Args: map[string]any{"name": "mono"}}, {Op: "say", Text: "done"}})
	_, err = c.call(c.runs["hi"], map[string]any{}, nil)
	has(t, fmt.Sprint(err), "init.lua:9")
	todo, _ = c.call(fn, map[string]any{"name": "still", "state": "up"}, nil)
	equal(t, todo[0].Text, "still up")
}

func TestMistakesKeepTheDefaultsAndSayWhatIsWrong(t *testing.T) {
	for text, why := range map[string]string{"x x": "init.lua:1", "tldp.bind('cmd+n', 'note')": "cmd and super", "tldp.bind('n', 'nope')": "no action 'nope'",
		"tldp.set{ them = 'x' }": "unknown setting them", "tldp.set{ theme = 'x' }": "no theme 'x'", "tldp.set{ notify = 'x' }": "true or false", "tldp.set{ old_after = 'x' }": "number of minutes", "tldp.set{ old_after = -1 }": "number of minutes",
		"tldp.theme('a', { warn = 'purplish' })": "not a colour", "tldp.bind(1, 'note')": "must be a string", "tldp.theme('a', { warn = 1 })": "must be a string",
		"os.exit()": "stopped", "tldp.set{ prefix = {} }": "init.lua", "tldp.set{ review = 'x' }": "must be one of", "tldp.action{}": "needs a name", "error('oh')": "init.lua:1: oh"} {
		c := config(t, text)
		has(t, c.Error, why)
		has(t, c.Error, "init.lua")
		equal(t, c.binding([]string{"n"}).Action, "note")
	}
}

func TestAScriptThatNeverEnds(t *testing.T) {
	t.Parallel()
	began := time.Now()
	c := config(t, "while true do end")
	has(t, c.Error, "init.lua took longer than 5s")
	equal(t, time.Since(began) < 8*time.Second, true)
	equal(t, c.binding([]string{"n"}).Action, "note")
}

func TestExampleConfigWorks(t *testing.T) {
	c := newConfig("examples/init.lua")
	defer c.stop()
	equal(t, c.Error, "")
	todo, err := c.call(c.runs["ship"], map[string]any{"state": "idle"}, nil)
	equal(t, err, nil)
	equal(t, todo[0].Op, "note")
	n, _ := strconv.Atoi(c.binding([]string{"ctrl+a", "b"}).Action[4:])
	todo, err = c.call(n, map[string]any{"cwd": t.TempDir() + "/it's"}, nil)
	equal(t, err, nil)
	equal(t, todo, []Todo{{Op: "say", Text: "no branch"}})
}

// --- diffs

const annotated = `# help
>> all of it
diff --git a/a b.py b/a b.py
--- a/a b.py
+++ b/a b.py
@@ -10,3 +10,3 @@ def f():
 x
--- y
>> why drop this?
+++ z
>> rename
>> this too
 w
\ No newline at end of file
>>
diff --git a/new.py b/new.py
new file mode 100644
--- /dev/null
+++ b/new.py
@@ -0,0 +1 @@
+hello
>> hi
`

func TestCommentsFindTheirLine(t *testing.T) {
	equal(t, diffComments(annotated), []Said{{"", "all of it"}, {"a b.py:11 (deleted line)", "why drop this?"}, {"a b.py:11", "rename this too"}, {"new.py:1", "hi"}})
}

func TestPathsInACommand(t *testing.T) {
	equal(t, commandPaths(`cd /a/b && cat "/c d/e" ~/f https://x.y/z x/y W=/q; git -C ../g log`), []string{"/a/b", "/c d/e", "~/f", "/q", "/a/b", "../g"})
}

var opened []string

func TestMain(m *testing.M) {
	if os.Getenv("TLDP_PROMPT") != "" {
		fakePrompt()
	}
	if os.Getenv("TLDP_RUN") != "" { // the command tests run this same file as the tool, with fast polling
		every, tick = 50*time.Millisecond, 50*time.Millisecond
		main()
		os.Exit(0)
	}
	for _, k := range []string{"REX_BLOCK", "TMUX", "TMUX_PANE", "HERDR_ENV", "HERDR_PANE_ID", "CLAUDE_CODE_SESSION_ID", "CLAUDE_PID", "TLDP_FROM", "COLORFGBG"} {
		os.Unsetenv(k)
	}
	os.Setenv("TLDP_CONFIG", "/none")
	zoom = func(*Place) bool { return true } // never the real terminal
	asks = func(*Place) *Ask { return nil }
	press = func(*Place, string) bool { return false }
	typeIn = func(*Place, string, string) (string, bool) { return "", true }
	browse = func(url string) error { opened = append(opened, url); return nil } // never the real browser
	os.Exit(m.Run())
}

func TestOnlyNewsWakesTheAgent(t *testing.T) {
	const pr = "tldp pr-state acme/api#7"
	for _, x := range []struct {
		cmd, old, new string
		news          bool
	}{
		{pr, "needs review · checks passed · 2 open threads", "needs review · checks running · no open threads", false},
		{pr, "needs review · behind base · checks passed · no open threads", "needs review · checks passed · no open threads", false},
		{pr, "no review required · checks passed · no open threads", "needs review · checks passed · no open threads", false},
		{pr, "needs review · checks passed · 2 open threads", "needs review · checks passed · 1 open thread", false},
		{pr, "needs review · checks passed · 1 open thread", "needs review · checks passed · no open threads", true},
		{pr, "needs review · checks passed · 1 open thread", "needs review · checks running · 2 open threads", true},
		{pr, "needs review · checks running · no open threads", "needs review · checks passed · no open threads", true},
		{pr, "approved · checks passed · no open threads", "needs review · checks running · no open threads", true},
		{pr, "draft · needs review · checks passed · no open threads", "needs review · checks passed · no open threads", true},
		{pr, "approved · checks passed · no open threads", "merged", true},
		{"x", "queued", "in_progress", false},
		{"x", "#303 pending", "#304 pending", true},
		{"x", "running", "completed success", true},
		{"x", "2.1", "2.2", true},
	} {
		if isNews(entry("l", x.cmd, x.old), entry("l", x.cmd, x.new)) != x.news {
			t.Errorf("%s -> %s: want %v", x.old, x.new, x.news)
		}
	}
}

func TestMergedIsNotAskedAgain(t *testing.T) {
	d := t.TempDir()
	write(d+"/checks.tsv", "z#1\ttldp pr-state acme/z#1\n")
	merged.Store("acme/z#1", "A title")
	got := runChecks(d)[0]
	equal(t, []string{got.Val, got.Extra}, []string{"merged", "A title"})
}

func TestANoteThatWokeTheAgentSaysSo(t *testing.T) {
	d := t.TempDir()
	lock, _ := hold(filepath.Join(d, ".wait.lock"))
	heard, err := deliver(d, "a", "hi")
	equal(t, []any{heard, err}, []any{true, nil})
	lock.Close() // it woke, and listens no more
	heard, _ = deliver(d, "a", "hi")
	equal(t, heard, false)
}
