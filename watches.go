package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
)

// These are the checks that need no shell command from the agent. Each has a hidden command that prints its state.

// repoIn reads OWNER/REPO and what follows it, or stops with how to use the command.
func repoIn(cmd string, rest []string, most int) (owner, repo string, left []string) {
	if len(rest) > 0 && len(rest) <= most {
		if m := checks.RepoRef.FindStringSubmatch(rest[0]); m != nil {
			return m[1], m[2], rest[1:]
		}
	}
	usage(cmd)
	return
}

func addCI(name string, rest []string) {
	owner, repo, left := repoIn("ci", rest, 2)
	label, cmd := repo+" CI", "tldp ci-state "+owner+"/"+repo
	if len(left) > 0 {
		label, cmd = label+" "+left[0], cmd+" "+mux.Quote(left[0])
	}
	watch(name, label, cmd)
}

func addDeploy(name string, rest []string) {
	owner, repo, left := repoIn("deploy", rest, 2)
	if len(left) == 0 {
		usage("deploy")
	}
	watch(name, repo+" on "+left[0], "tldp deploy-state "+owner+"/"+repo+" "+mux.Quote(left[0]))
}

func addURL(name string, rest []string) {
	if len(rest) != 1 || !strings.HasPrefix(rest[0], "http://") && !strings.HasPrefix(rest[0], "https://") {
		usage("url")
	}
	_, label, _ := strings.Cut(rest[0], "://")
	watch(name, strings.TrimSuffix(label, "/"), "tldp url-state "+mux.Quote(rest[0]))
}

func show(state string, code int) {
	if code != 0 {
		cli.Fail("%s", state)
	}
	fmt.Println(state)
}

func showCI(rest []string) {
	owner, repo, left := repoIn("ci", rest, 2)
	show(checks.CIState(owner, repo, append(left, "HEAD")[0], os.Environ()))
}

func showDeploy(rest []string) {
	owner, repo, left := repoIn("deploy", rest, 2)
	if len(left) == 0 {
		usage("deploy")
	}
	show(checks.DeployState(owner, repo, left[0], os.Environ()))
}

func showURL(rest []string) {
	if len(rest) != 1 {
		usage("url")
	}
	show(checks.URLState(rest[0], os.Environ()))
}
