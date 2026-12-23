package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var noon = time.Date(2026, 3, 4, 12, 0, 0, 0, time.Local) // a Wednesday

func TestCronTimes(t *testing.T) {
	for cron, want := range map[string]string{
		"7 9 5 3 *": "2026-03-05 09:07", "*/15 * * * *": "2026-03-04 12:15", "0 12 * * *": "2026-03-05 12:00", "30 9 * * 1-5": "2026-03-05 09:30",
		"0 9 * * 0": "2026-03-08 09:00", "0 9 * * 7": "2026-03-08 09:00", "0 9 6 * 1": "2026-03-06 09:00", "5,40 13 * * *": "2026-03-04 13:05", "10/20 12 * * *": "2026-03-04 12:10",
		"0 0 29 2 *": "2028-02-29 00:00", "0 9 1 1 *": "2027-01-01 09:00", "0 0 31 2 *": "", "x * * * *": "", "61 * * * *": "", "* * * *": "", "*/0 * * * *": "",
	} {
		got := ""
		if at := cronNext(cron, noon); !at.IsZero() {
			got = at.Format("2006-01-02 15:04")
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", cron, got, want)
		}
	}
}

type record struct {
	*testing.T
	log string
	n   int
	s   Schedule
}

func newRecord(t *testing.T) *record {
	tmp := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", tmp)
	log := filepath.Join(tmp, "projects/x/s-1.jsonl")
	os.MkdirAll(filepath.Dir(log), 0o755)
	write(log, "not json\n")
	return &record{T: t, log: log}
}

func (r *record) add(text string) {
	f, _ := os.OpenFile(r.log, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString(text)
	f.Close()
}

// tool writes a tool call and its answer the way Claude Code does.
func (r *record) tool(name, input, answer string) {
	r.n++
	at := noon.UTC().Format("2006-01-02T15:04:05.000Z")
	r.add(fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"content":[{"type":"tool_use","id":"toolu_%d","name":%q,"input":%s}]}}`+"\n", at, r.n, name, input))
	r.add(fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"content":[{"type":"tool_result","tool_use_id":"toolu_%d","content":"x"}]},"toolUseResult":%s}`+"\n", at, r.n, answer))
}

func (r *record) create(id, cron, prompt string, recurring bool, next time.Time) {
	r.tool("CronCreate", fmt.Sprintf(`{"cron":%q,"prompt":%q,"recurring":%v}`, cron, prompt, recurring), fmt.Sprintf(`{"id":%q,"recurring":%v,"nextFireAt":%d}`, id, recurring, next.UnixMilli()))
}

func (r *record) planned(now time.Time) string {
	out := []string{}
	for _, j := range r.s.read("s-1", now) {
		out = append(out, j.ID+" "+j.Next.Format("2 15:04"))
	}
	return strings.Join(out, ", ")
}

func TestScheduleFollowsTheRecord(t *testing.T) {
	r := newRecord(t)
	equal(t, r.planned(noon), "")
	r.create("late", "7 9 5 3 *", "hand over", false, time.Date(2026, 3, 5, 9, 7, 0, 0, time.Local))
	r.create("soon", "30 13 4 3 *", "look", false, noon.Add(90*time.Minute))
	equal(t, r.planned(noon), "soon 4 13:30, late 5 09:07")
	r.tool("CronDelete", `{"id":"late"}`, `"Error: no such job"`)
	equal(t, r.planned(noon), "soon 4 13:30, late 5 09:07")
	r.tool("CronDelete", `{"id":"late"}`, `{"id":"late"}`)
	equal(t, r.planned(noon), "soon 4 13:30")
	r.add(`{"type":"system","subtype":"scheduled_task_fire","taskId":"soon","cron":"30 13 4 3 *"}` + "\n")
	equal(t, r.planned(noon), "")
}

func TestAHalfWrittenLineIsReadLater(t *testing.T) {
	r := newRecord(t)
	r.create("a", "0 13 4 3 *", "x", false, noon.Add(time.Hour))
	whole := read(r.log)
	write(r.log, whole[:len(whole)-9])
	equal(t, r.planned(noon), "")
	r.add(whole[len(whole)-9:])
	equal(t, r.planned(noon), "a 4 13:00")
}

func TestRepeatingJobsMoveOnAndExpire(t *testing.T) {
	r := newRecord(t)
	r.create("r", "0 * * * *", "poll", true, noon.Add(time.Hour+7*time.Minute)) // runs 7 minutes late each time
	equal(t, r.planned(noon), "r 4 13:07")
	r.add(`{"type":"system","subtype":"scheduled_task_fire","taskId":"r"}` + "\n")
	equal(t, r.planned(noon.Add(65*time.Minute)), "r 4 13:07")
	equal(t, r.planned(noon.Add(70*time.Minute)), "r 4 14:07")
	equal(t, r.planned(noon.Add(31*24*time.Hour)), "")
}

func TestWakeupsReplaceEachOther(t *testing.T) {
	r := newRecord(t)
	wake := func(at time.Time) {
		r.tool("ScheduleWakeup", `{"reason":"watch CI","prompt":"go on"}`, fmt.Sprintf(`{"scheduledFor":%d}`, at.UnixMilli()))
	}
	wake(noon.Add(10 * time.Minute))
	wake(noon.Add(20 * time.Minute))
	equal(t, r.planned(noon), "wakeup 4 12:20")
	equal(t, r.s.read("s-1", noon)[0].Text, "watch CI")
	r.tool("ScheduleWakeup", `{"stop":true}`, `{"scheduledFor":0,"stopped":true}`)
	equal(t, r.planned(noon), "")
	wake(noon.Add(30 * time.Minute))
	r.add(`{"type":"system","subtype":"scheduled_task_fire","taskId":"zz","taskKind":"loop"}` + "\n")
	equal(t, r.planned(noon), "")
}

func TestAListLeavesOutWhatIsGone(t *testing.T) {
	r := newRecord(t)
	r.create("a", "0 13 4 3 *", "x", false, noon.Add(time.Hour))
	r.create("b", "0 14 4 3 *", "y", false, noon.Add(2*time.Hour))
	r.tool("CronList", `{}`, `{"jobs":[{"id":"b"}]}`)
	equal(t, r.planned(noon), "b 4 14:00")
	r.tool("CronList", `{}`, `{"jobs":[]}`)
	equal(t, r.planned(noon), "")
	equal(t, len(r.s.read("../s-1", noon))+len(r.s.read("other", noon)), 0)
}

func TestPastJobs(t *testing.T) {
	jobs := []Job{{ID: "a", Next: noon}}
	for _, x := range []struct {
		state string
		late  time.Duration
		left  int
	}{{"idle", time.Minute, 1}, {"idle", time.Hour, 0}, {"working", time.Hour, 1}, {"gone", time.Hour, 0}, {"working", 25 * time.Hour, 0}} {
		equal(t, len(stillPlanned(jobs, &Who{State: x.state}, noon.Add(x.late))), x.left)
	}
}

func TestThePaneShowsTheSchedule(t *testing.T) {
	p := testPane(t)
	at := time.Now()
	p.jobs = []Job{{ID: "a", Text: "Update the ticket\n1. check that the server is up " + strings.Repeat("and more ", 30), Next: at.Add(26*time.Hour + time.Second)}, {ID: "b", Text: "poll", Cron: "* * * * *", Next: at.Add(27*time.Hour + time.Minute)}}
	p.who = &Who{State: "idle", Name: "a"}
	page := p.see(t, 60, 30)
	has(t, page, " Scheduled 2 ", "in 26h", "Update the ticket 1. check", "…", "in 27h · repeats")
	p.see(t, 60, 30)
	p.keys("3")
	hasNot(t, p.see(t, 60, 30), "○ a\n")
	has(t, p.see(t, 60, 30), "Update the ticket")
	p.who.State = "gone"
	has(t, p.see(t, 60, 30), "won't run: the agent has exited")
	p.jobs[0].Next, p.who.State = at.Add(-time.Minute), "working"
	has(t, p.see(t, 60, 30), "runs when the agent is free")
	for w := 20; w < 90; w += 7 {
		for _, h := range []int{3, 9, 14, 40} {
			p.see(t, w, h)
		}
	}
}

func TestDaysInWords(t *testing.T) {
	for add, want := range map[time.Duration]string{time.Hour: "today 13:00", 13 * time.Hour: "tomorrow 01:00", 72 * time.Hour: "Sat 12:00", 240 * time.Hour: "14 Mar 12:00"} {
		equal(t, dayAndTime(noon.Add(add), noon), want)
	}
}
