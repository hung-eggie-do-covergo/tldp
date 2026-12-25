package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func ci(commit, state string) string {
	return `{"data":{"repository":{"object":{"abbreviatedOid":"` + commit + `","statusCheckRollup":{"contexts":{"totalCount":1,"nodes":[{"context":"ci","state":"` + state + `"}]}}}}}}`
}

func TestWatchingABranch(t *testing.T) {
	x := newTool(t)
	script(filepath.Join(x.tmp, "gh"), "#!/bin/sh\necho \"$@\" >> "+x.tmp+"/calls\ncat "+x.tmp+"/value\n")
	x.value(ci("aaa1111", "SUCCESS"))
	test.Has(t, x.run("ci", "p", "acme/api", "main"), "api CI main now: checks passed at aaa1111")
	test.Has(t, store.Read(filepath.Join(x.tmp, "calls")), "owner=acme", "repo=api", "rev=main")
	p := x.start("changed", "p")
	x.settled()
	x.value(ci("bbb2222", "PENDING")) // a push: its result is the news
	x.until("a look at the new commit", func() bool {
		return strings.Contains(store.Read(filepath.Join(x.d, ".seen.json")), "checks running at bbb2222")
	})
	test.Equal(t, p.alive(), true)
	x.value(ci("bbb2222", "FAILURE"))
	test.Has(t, x.end(p), "checks running at bbb2222 -> 1 check failed at bbb2222")
	x.value(`{"data":{"repository":{"object":null}}}`)
	test.Has(t, x.run("ci-state", "acme/api", "nope"), "no such branch: nope")
	test.Has(t, x.run("ci", "p", "acme"), "usage: tldp ci")
}

func TestWatchingADeployment(t *testing.T) {
	x := newTool(t)
	script(filepath.Join(x.tmp, "gh"), "#!/bin/sh\ncat "+x.tmp+"/value\n")
	for state, says := range map[string]string{"ACTIVE": "deployed", "IN_PROGRESS": "deploying", "FAILURE": "failed", "INACTIVE": "inactive"} {
		x.value(`{"data":{"repository":{"deployments":{"nodes":[{"state":"` + state + `","commitOid":"abcdef0123"}]}}}}`)
		test.Equal(t, x.run("deploy-state", "acme/api", "prod"), says+" at abcdef0\n")
	}
	x.value(`{"data":{"repository":{"deployments":{"nodes":[]}}}}`)
	test.Has(t, x.run("deploy", "p", "acme/api", "prod"), "api on prod now: none yet")
	test.Has(t, x.run("deploy", "p", "acme/api"), "usage: tldp deploy")
}

func TestWatchingAnAddress(t *testing.T) {
	x := newTool(t)
	script(filepath.Join(x.tmp, "curl"), "#!/bin/sh\ncat "+x.tmp+"/value\n[ -s "+x.tmp+"/value ]\n")
	for code, says := range map[string]string{"204": "up\n", "503": "down: HTTP 503\n", "": "down: no answer\n"} {
		x.value(code)
		test.Equal(t, x.run("url-state", "https://x.y"), says)
	}
	x.value("200")
	test.Has(t, x.run("url", "p", "https://x.y/health?a=1&b=2"), "x.y/health?a=1&b=2 now: up")
	test.Has(t, x.run("url", "p", "x.y"), "usage: tldp url")
}

func TestEveryAgentInOneView(t *testing.T) {
	x := newTool(t)
	script(filepath.Join(x.tmp, "herdr"), "#!/bin/sh\necho '{\"result\":{\"pane\":{\"agent\":\"a\",\"agent_status\":\"idle\"}}}'\n")
	for name, doc := range map[string]string{"calm": "# C\n- [x] a\n", "hot": "# H\nHeating the house.\n- [x] a\n- say yes (you)\n", "red": "# R\n- [ ] a\n", "over": "# O\n- [x] a\n", "p": "# P\n- [x] a\n"} {
		x.run("init", name)
		d := filepath.Join(x.tmp, "root", name)
		store.Write(filepath.Join(d, "STATUS.md"), doc)
		if name != "over" && name != "p" {
			store.Write(filepath.Join(d, ".agent.json"), `{"mux":"herdr","pane":"`+name+`"}`)
		}
	}
	x.run("check", "red", "ci", "echo failed")
	x.d = filepath.Join(x.tmp, "root", "red")
	x.start("changed", "red")
	x.until("the broken check", func() bool { return strings.Contains(store.Read(filepath.Join(x.d, ".broken.json")), "ci") })
	out := x.run("all")
	test.Matches(t, out, `(?s)● hot +1/1 +needs you: say yes\n +Heating the house\..*◎ red +0/1 +broken: ci.*✓ calm`)
	test.HasNot(t, out, "over")
	test.Equal(t, store.Exists(filepath.Join(x.tmp, "root", ".wait.lock")), false)
}
