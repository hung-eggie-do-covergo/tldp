package checks

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// --- pull requests

var (
	prCmd = regexp.MustCompile(`^tldp pr-state (\S+)$`)
	PRRef = regexp.MustCompile(`^(?:https?://github\.com/)?([\w.-]+)/([\w.-]+)(?:#|/pull/)(\d+)(?:[/?#].*)?$`)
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

func IsPR(cmd string) bool { return prCmd.MatchString(cmd) }

// PROf gives the PR a check's command watches, or "".
func PROf(cmd string) string {
	if m := prCmd.FindStringSubmatch(cmd); m != nil && PRRef.MatchString(m[1]) {
		return m[1]
	}
	return ""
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
		return str.Plural(failed, "check") + " failed"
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
		threads = str.Plural(open, "open thread")
	}
	return append(parts, checksPart(rollup), threads)
}

// PRState asks GitHub about a PR: its facts, then its title.
func PRState(ref string, env []string) ([]string, int) {
	m := PRRef.FindStringSubmatch(ref)
	if m == nil {
		return []string{"not a pull request: " + ref}, 1
	}
	gh := proc.LookPath("gh", env)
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
			said := str.Lines(strings.TrimSpace(errs.String()))
			if len(said) == 0 {
				said = []string{"gh failed"}
			}
			return []string{str.Clean(said[0])}, 1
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
			return []string{strings.Join(pr.parts(), str.Sep), str.Clean(pr.Title)}, 0
		}
		time.Sleep(3 * time.Second)
	}
}

var openThreads = regexp.MustCompile(`^\d+ open`)

func PartStyle(part string) string {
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

var repos = regexp.MustCompile(`(?:-R |--repo |repos/|pr-state )([\w.-]+)/([\w.-]+)`)

// Owners maps a repo to its owner, learned from the checks; "" holds the most common one.
func Owners(d string) map[string]string {
	known, count, best := map[string]string{}, map[string]int{}, 0
	for _, c := range List(d) {
		for _, m := range repos.FindAllStringSubmatch(c.Cmd, -1) {
			known[m[2]] = m[1]
			count[m[1]]++
		}
	}
	for _, c := range List(d) { // in order, so a draw goes to the first
		for _, m := range repos.FindAllStringSubmatch(c.Cmd, -1) {
			if count[m[1]] > best {
				best, known[""] = count[m[1]], m[1]
			}
		}
	}
	return known
}
