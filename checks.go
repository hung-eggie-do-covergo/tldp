package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	sep   = " · "
	tries = 5 // failed runs in a row before a check counts as broken; one network error is not news
)

// Entry is what is known about one check. Val holds the last trusted value (nil: none yet), Fails the bad runs since.
type Entry struct {
	Label string          `json:"-"`
	Cmd   string          `json:"cmd"`
	Val   *string         `json:"val"`
	Extra string          `json:"extra"`
	Code  int             `json:"code"`
	Fails int             `json:"fails"`
	Error string          `json:"error,omitempty"`
	Since float64         `json:"-"` // when it last changed
	Moved map[string]bool `json:"-"` // the parts that did
}

func (e *Entry) val() string {
	if e.Val == nil {
		return ""
	}
	return *e.Val
}

type Result struct {
	Check
	Val, Extra string
	Code       int
}

func now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// run gives a command's output lines and exit code. Its children die with it on timeout.
func run(argv, env []string, timeout time.Duration) ([]string, int) {
	cmd := exec.Command(argv[0], argv[1:]...)
	if at := lookPath(argv[0], env); at != "" {
		cmd = exec.Command(at, argv[1:]...)
	}
	var out, errs bytes.Buffer
	cmd.Env, cmd.Stdout, cmd.Stderr = env, &out, &errs
	cmd.SysProcAttr, cmd.WaitDelay = &syscall.SysProcAttr{Setsid: true}, time.Second
	if err := cmd.Start(); err != nil {
		return []string{clean(err.Error())}, 1
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(timeout):
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		return []string{"timed out"}, 1
	}
	text := strings.TrimSpace(out.String())
	if text == "" {
		text = strings.TrimSpace(errs.String())
	}
	lines := splitLines(text)
	for i, l := range lines {
		lines[i] = clean(l)
	}
	return lines, cmd.ProcessState.ExitCode()
}

// lookPath finds a program on the PATH in env, which can differ from ours.
func lookPath(name string, env []string) string {
	if strings.Contains(name, "/") {
		return name
	}
	for i := len(env) - 1; i >= 0; i-- {
		if path, ok := strings.CutPrefix(env[i], "PATH="); ok {
			for _, dir := range filepath.SplitList(path) {
				if at, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
					return at
				}
			}
			return ""
		}
	}
	return ""
}

func each[T, R any](items []T, do func(T) R) []R {
	out, slots, wg := make([]R, len(items)), make(chan bool, 8), sync.WaitGroup{}
	for i := range items {
		wg.Add(1)
		slots <- true
		go guard(func() {
			defer func() { <-slots; wg.Done() }()
			out[i] = do(items[i])
		})
	}
	wg.Wait()
	return out
}

var merged sync.Map // PR -> title; merged is final, so GitHub is not asked again

func runChecks(d string) []Result {
	env := checkEnv(d)
	return each(checks(d), func(c Check) Result { return runCheck(c, env) })
}

// checkEnv has the agent's PATH, saved by init: panes start with a login shell's, where gh may be missing.
func checkEnv(d string) []string {
	env := os.Environ()
	if path := strings.TrimSpace(read(filepath.Join(d, ".path"))); path != "" {
		env = append(env, "PATH="+path)
	}
	return env
}

func runCheck(c Check, env []string) Result {
	var lines []string
	var code int
	ref := prOf(c.Cmd)
	if ref != "" {
		if title, ok := merged.Load(ref); ok {
			return Result{c, "merged", title.(string), 0}
		}
		lines, code = prState(ref, env)
	} else {
		lines, code = run([]string{"/bin/sh", "-c", c.Cmd}, env, 45*time.Second)
	}
	lines = append(lines, "", "")
	if ref != "" && code == 0 && lines[0] == "merged" {
		merged.Store(ref, lines[1])
	}
	return Result{c, lines[0], lines[1], code}
}

// startCheck adds a check and gives its state. What happens from now on is a change, also before changed runs.
func startCheck(d, label, cmd string) (*Entry, error) {
	e := settle(nil, runCheck(Check{label, cmd}, checkEnv(d)))
	if err := remember(d, map[string]*Entry{label: e}); err != nil { // first, or a running changed could miss it
		return nil, err
	}
	return e, setCheck(d, label, cmd)
}

// told gives the values the agent knows about.
func told(d string) map[string]*Entry {
	known := map[string]*Entry{}
	load(filepath.Join(d, ".seen.json"), &known)
	return known
}

// remember updates those of these checks, and leaves the others alone.
func remember(d string, new map[string]*Entry) error {
	return locked(d, func() error {
		known := told(d)
		maps.Copy(known, new)
		return save(filepath.Join(d, ".seen.json"), known)
	})
}

// settle gives a check's next entry.
func settle(old *Entry, r Result) *Entry {
	if old == nil || old.Cmd != r.Cmd {
		old = &Entry{Cmd: r.Cmd}
	}
	bad := r.Code != 0 || (r.Val == "" && old.Val != nil)
	if bad && (old.Val == nil || *old.Val != r.Val) && old.Fails+1 < tries {
		e := *old
		e.Label, e.Fails, e.Error = r.Label, old.Fails+1, r.Val
		return &e
	}
	return &Entry{Label: r.Label, Cmd: r.Cmd, Val: &r.Val, Extra: r.Extra, Code: r.Code}
}

func without(a, b []string) (left []string) {
	for _, x := range a {
		if !slices.Contains(b, x) {
			left = append(left, x)
		}
	}
	return
}

var underway = regexp.MustCompile(`(?i)\b(running|queued|in[ _-]?progress|pending|waiting)\b`)

// isNews says whether a change is worth waking the agent for. What it caused itself, such as checks that start, is not.
func isNews(old, new *Entry) bool {
	a, b := old.val(), new.val()
	if new.Code != 0 || old.Code != 0 || a == "" || b == "" {
		return true
	}
	if !isPR(new.Cmd) {
		return !underway.MatchString(a) || !underway.MatchString(b) || underway.ReplaceAllString(a, "") != underway.ReplaceAllString(b, "")
	}
	was, is := strings.Split(a, sep), strings.Split(b, sep)
	threads := func(parts []string) (n int) {
		for _, p := range parts {
			if openThreads.MatchString(p) {
				fmt.Sscan(p, &n)
			}
		}
		return
	}
	for _, p := range without(is, was) {
		switch {
		case p == "checks running", p == "no checks":
		case p == "no open threads" && slices.Contains(is, "checks running"): // a push; the checks' result comes next
		case p == "needs review" && slices.Contains(was, "no review required"):
		case openThreads.MatchString(p) && threads(is) < threads(was):
		default:
			return true
		}
	}
	return slices.Contains(was, "draft") && !slices.Contains(is, "draft")
}

// difference says what to tell the agent about one check. A PR names only the parts that moved.
func difference(old, new *Entry) string {
	if isPR(new.Cmd) && old.val() != "" {
		a, b := strings.Split(old.val(), sep), strings.Split(new.val(), sep)
		moved := without(b, a)
		text := strings.Join(without(a, b), sep) + " -> " + strings.Join(moved, sep)
		if len(moved) < len(b) {
			text += " (now: " + new.val() + ")"
		}
		return text
	}
	return old.val() + " -> " + new.val()
}

// --- pull requests

var (
	prCmd = regexp.MustCompile(`^tldp pr-state (\S+)$`)
	prRef = regexp.MustCompile(`^(?:https?://github\.com/)?([\w.-]+)/([\w.-]+)(?:#|/pull/)(\d+)(?:[/?#].*)?$`)
)

const prQuery = `query($owner:String!,$repo:String!,$num:Int!){repository(owner:$owner,name:$repo){pullRequest(number:$num){
title state isDraft reviewDecision mergeable mergeStateStatus
reviewThreads(last:100){nodes{isResolved}}
commits(last:1){nodes{commit{statusCheckRollup{state contexts(first:100){totalCount nodes{__typename
...on CheckRun{name status conclusion startedAt checkSuite{workflowRun{event workflow{name}}}}
...on StatusContext{context state createdAt}}}}}}}}}}`

type PR struct {
	Title, State, ReviewDecision, Mergeable, MergeStateStatus string

	IsDraft       bool
	ReviewThreads struct{ Nodes []struct{ IsResolved bool } }
	Commits       struct {
		Nodes []struct {
			Commit struct{ StatusCheckRollup *Rollup }
		}
	}
}

type Rollup struct {
	State    string
	Contexts struct {
		TotalCount int
		Nodes      []Run
	}
}

type Run struct {
	Typename                            string `json:"__typename"`
	Name, Status, Conclusion, StartedAt string
	Context, State, CreatedAt           string
	CheckSuite                          struct {
		WorkflowRun struct {
			Event    string
			Workflow struct{ Name string }
		}
	}
}

func isPR(cmd string) bool { return prCmd.MatchString(cmd) }

// prOf gives the PR a check's command watches, or "".
func prOf(cmd string) string {
	if m := prCmd.FindStringSubmatch(cmd); m != nil && prRef.MatchString(m[1]) {
		return m[1]
	}
	return ""
}

func plural(n int, what string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, what)
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func checksPart(r *Rollup) string {
	if r == nil {
		return "no checks"
	}
	if r.Contexts.TotalCount > 100 {
		switch r.State {
		case "SUCCESS":
			return "checks passed"
		case "FAILURE", "ERROR":
			return "checks failed"
		}
		return "checks running"
	}
	latest := map[[3]string][2]string{} // a re-run leaves the old result in the list; only the newest one counts
	for _, c := range r.Contexts.Nodes {
		key, at, result := [3]string{c.Context}, c.CreatedAt, c.State
		if c.Typename == "CheckRun" {
			flow := c.CheckSuite.WorkflowRun
			key, at, result = [3]string{c.Name, flow.Event, flow.Workflow.Name}, c.StartedAt, "PENDING"
			if c.Status == "COMPLETED" {
				result = c.Conclusion
			}
		}
		if was, ok := latest[key]; !ok || at >= was[0] {
			latest[key] = [2]string{at, result}
		}
	}
	failed, running := 0, false
	for _, x := range latest {
		switch x[1] {
		case "PENDING", "EXPECTED":
			running = true
		case "SUCCESS", "NEUTRAL", "SKIPPED", "STALE":
		default:
			failed++
		}
	}
	if failed > 0 {
		return plural(failed, "check") + " failed"
	}
	if running {
		return "checks running"
	}
	return "checks passed"
}

// parts gives a PR in plain words, one part per fact.
func (pr *PR) parts() (parts []string) {
	if pr.State != "OPEN" {
		return []string{strings.ToLower(pr.State)}
	}
	if pr.IsDraft {
		parts = append(parts, "draft")
	}
	review := map[string]string{"CHANGES_REQUESTED": "changes requested", "APPROVED": "approved", "REVIEW_REQUIRED": "needs review"}[pr.ReviewDecision]
	if review == "" {
		review = "no review required"
	}
	parts = append(parts, review)
	if pr.Mergeable == "CONFLICTING" {
		parts = append(parts, "merge conflicts")
	} else if pr.MergeStateStatus == "BEHIND" {
		parts = append(parts, "behind base")
	}
	var rollup *Rollup
	if len(pr.Commits.Nodes) > 0 {
		rollup = pr.Commits.Nodes[0].Commit.StatusCheckRollup
	}
	open := 0
	for _, t := range pr.ReviewThreads.Nodes {
		if !t.IsResolved {
			open++
		}
	}
	threads := "no open threads"
	if open > 0 {
		threads = plural(open, "open thread")
	}
	return append(parts, checksPart(rollup), threads)
}

// prState asks GitHub about a PR: its facts, then its title.
func prState(ref string, env []string) ([]string, int) {
	m := prRef.FindStringSubmatch(ref)
	if m == nil {
		return []string{"not a pull request: " + ref}, 1
	}
	gh := lookPath("gh", env)
	if gh == "" {
		return []string{"needs GitHub's gh: https://cli.github.com"}, 1
	}
	for last := false; ; last = true {
		cmd := exec.Command(gh, "api", "graphql", "-f", "query="+prQuery, "-f", "owner="+m[1], "-f", "repo="+m[2], "-F", "num="+m[3])
		cmd.Dir = "/" // a version manager may refuse to run gh in a folder it doesn't trust
		var out, errs bytes.Buffer
		cmd.Env, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = env, &out, &errs, time.Second
		stop := time.AfterFunc(20*time.Second, func() {
			if cmd.Process != nil {
				cmd.Process.Kill()
			}
		})
		err := cmd.Run()
		stop.Stop()
		if err != nil {
			said := splitLines(strings.TrimSpace(errs.String()))
			if len(said) == 0 {
				said = []string{"gh failed"}
			}
			return []string{clean(said[0])}, 1
		}
		var reply struct {
			Data struct{ Repository struct{ PullRequest *PR } }
		}
		if json.Unmarshal(out.Bytes(), &reply) != nil || reply.Data.Repository.PullRequest == nil {
			return []string{"GitHub sent no such pull request"}, 1
		}
		pr := reply.Data.Repository.PullRequest
		// GitHub works out conflicts lazily; without a second look they would blink off and wake the agent.
		if last || pr.State != "OPEN" || pr.Mergeable != "UNKNOWN" {
			return []string{strings.Join(pr.parts(), sep), clean(pr.Title)}, 0
		}
		time.Sleep(3 * time.Second)
	}
}

var openThreads = regexp.MustCompile(`^\d+ open`)

func partStyle(part string) string {
	switch {
	case part == "changes requested", part == "merge conflicts", part == "closed", strings.HasSuffix(part, "failed"):
		return "alarm"
	case part == "needs review", part == "behind base", part == "checks running", openThreads.MatchString(part):
		return "warn"
	case part == "approved", part == "merged":
		return "good"
	}
	return "dim"
}

func hasAny(text string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

func colour(val string, code int) string {
	low := strings.ToLower(val)
	switch {
	case code != 0, hasAny(low, "fail", "error", "changes_requested", "closed"):
		return "bad"
	case hasAny(low, "success", "merged", "approved", "done"):
		return "good"
	case hasAny(low, "running", "queued", "progress", "pending", "required", "open"):
		return "warn"
	}
	return "dim"
}

// bad says whether a check needs attention.
func (e *Entry) bad() bool {
	if e.Val == nil {
		return e.Error != ""
	}
	if !isPR(e.Cmd) {
		return colour(*e.Val, e.Code) == "bad"
	}
	for _, p := range strings.Split(*e.Val, sep) {
		if partStyle(p) == "alarm" {
			return true
		}
	}
	return e.Code != 0
}
