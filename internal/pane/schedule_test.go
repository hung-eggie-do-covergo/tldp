package pane

import (
	"strings"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/session"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestScheduledIsOneTab(t *testing.T) {
	p := testPane(t)
	p.jobs = []session.Job{{ID: "1", Text: "check the deploy", Next: time.Now().Add(time.Hour)}}
	status := []string{"# T", "[ ] a", "## Scheduled", "- then tell QA (you)", "## Later", "- b"}
	screen := test.StripAll(p.draw(status, 60, 30, 0))
	test.Equal(t, strings.Count(screen, "Scheduled"), 2) // the tab and the heading
	test.Has(t, screen, "check the deploy")
	test.Has(t, screen, "then tell QA")
	p.view.Tab = "Scheduled"
	screen = test.StripAll(p.draw(status, 60, 30, 0))
	test.Has(t, screen, "then tell QA")
	test.HasNot(t, screen, "- b")
	p.jobs, p.view.Tab = nil, "Scheduled" // nothing planned: an ordinary section
	test.Has(t, test.StripAll(p.draw(status, 60, 30, 0)), "then tell QA")
}

func TestThePaneShowsTheSchedule(t *testing.T) {
	p := testPane(t)
	at := time.Now()
	p.jobs = []session.Job{{ID: "a", Text: "Update the ticket\n1. check that the server is up " + strings.Repeat("and more ", 30), Next: at.Add(26*time.Hour + time.Second)}, {ID: "b", Text: "poll", Cron: "* * * * *", Next: at.Add(27*time.Hour + time.Minute)}}
	p.who = &mux.Who{State: "idle", Name: "a"}
	page := p.see(t, 60, 30)
	test.Has(t, page, " Scheduled 2 ", "in 26h", "Update the ticket 1. check", "…", "in 27h · repeats")
	p.see(t, 60, 30)
	p.keys("3")
	test.HasNot(t, p.see(t, 60, 30), "○ a\n")
	test.Has(t, p.see(t, 60, 30), "Update the ticket")
	p.who.State = "gone"
	test.Has(t, p.see(t, 60, 30), "won't run: the agent has exited")
	p.jobs[0].Next, p.who.State = at.Add(-time.Minute), "working"
	test.Has(t, p.see(t, 60, 30), "runs when the agent is free")
	for w := 20; w < 90; w += 7 {
		for _, h := range []int{3, 9, 14, 40} {
			p.see(t, w, h)
		}
	}
}
