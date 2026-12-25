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
}
