package checks

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// RepoRef is OWNER/REPO, or the address of one.
var RepoRef = regexp.MustCompile(`^(?:https?://github\.com/)?([\w.-]+)/([\w.-]+?)(?:\.git)?/?$`)

const contexts = `statusCheckRollup{state contexts(first:100){totalCount nodes{__typename
...on CheckRun{name status conclusion startedAt checkSuite{workflowRun{event workflow{name}}}}
...on StatusContext{context state createdAt}}}}`

const ciQuery = `query($owner:String!,$repo:String!,$rev:String!){repository(owner:$owner,name:$repo){object(expression:$rev){
...on Commit{abbreviatedOid ` + contexts + `}}}}`

const deployQuery = `query($owner:String!,$repo:String!,$env:String!){repository(owner:$owner,name:$repo){
deployments(first:1,environments:[$env],orderBy:{field:CREATED_AT,direction:DESC}){nodes{state commitOid}}}}`

// askGitHub fills into from the repository in the answer to a query. problem is "" when all is well.
func askGitHub(env []string, into any, query string, vars ...string) (problem string) {
	gh := proc.LookPath("gh", env)
	if gh == "" {
		return "needs GitHub's gh: https://cli.github.com"
	}
	args := []string{"api", "graphql", "-f", "query=" + query}
	for _, v := range vars {
		how := "-f"
		if strings.HasPrefix(v, "num=") {
			how = "-F" // a number
		}
		args = append(args, how, v)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, gh, args...)
	cmd.Dir = "/" // a version manager may refuse to run gh in a folder it doesn't trust
	cmd.Env, cmd.WaitDelay = env, time.Second
	out, err := cmd.Output()
	if err != nil {
		said := ""
		if e, ok := err.(*exec.ExitError); ok {
			said, _, _ = strings.Cut(strings.TrimSpace(string(e.Stderr)), "\n")
		}
		return str.Clean(str.Or(said, "gh failed"))
	}
	reply := struct{ Data struct{ Repository any } }{}
	reply.Data.Repository = into
	if json.Unmarshal(out, &reply) != nil {
		return "GitHub sent no such repository"
	}
	return ""
}

// CIState says how the checks of a branch's last commit are. rev: a branch, or HEAD for the main one.
func CIState(owner, repo, rev string, env []string) (string, int) {
	var got struct {
		Object *struct {
			AbbreviatedOid    string
			StatusCheckRollup *Rollup
		}
	}
	if problem := askGitHub(env, &got, ciQuery, "owner="+owner, "repo="+repo, "rev="+rev); problem != "" {
		return problem, 1
	}
	if got.Object == nil || got.Object.AbbreviatedOid == "" {
		return "no such branch: " + rev, 1
	}
	return checksPart(got.Object.StatusCheckRollup) + " at " + got.Object.AbbreviatedOid, 0
}

// DeployState says how the last deployment to an environment went.
func DeployState(owner, repo, to string, env []string) (string, int) {
	var got struct {
		Deployments struct {
			Nodes []struct{ State, CommitOid string }
		}
	}
	if problem := askGitHub(env, &got, deployQuery, "owner="+owner, "repo="+repo, "env="+to); problem != "" {
		return problem, 1
	}
	if len(got.Deployments.Nodes) == 0 {
		return "none yet", 0
	}
	last := got.Deployments.Nodes[0]
	state := strings.ToLower(last.State)
	switch last.State {
	case "ACTIVE", "SUCCESS":
		state = "deployed"
	case "FAILURE", "ERROR":
		state = "failed"
	case "PENDING", "QUEUED", "IN_PROGRESS", "WAITING":
		state = "deploying"
	}
	return state + " at " + str.First(last.CommitOid, 7), 0
}

// URLState says whether an address answers. No answer at all is an error, which counts once it lasts.
func URLState(url string, env []string) (string, int) {
	lines, code := proc.Run([]string{"curl", "-sSL", "-o", os.DevNull, "-w", "%{http_code}", "--max-time", "20", "--", url}, env, 25*time.Second)
	said := strings.TrimSpace(strings.Join(lines, " "))
	switch {
	case code != 0 || said == "":
		return "down: no answer", 1
	case said[0] == '2' || said[0] == '3':
		return "up", 0
	}
	return "down: HTTP " + said, 0
}
