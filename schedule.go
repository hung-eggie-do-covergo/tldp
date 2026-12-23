package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Job is something the agent has planned for later.
type Job struct {
	ID, Text  string
	Cron      string // empty for a job that runs once
	Next      time.Time
	late      time.Duration // how long after its cron time it runs
	expiresAt time.Time
}

// Schedule follows Claude Code's record of a session, reading only what was added since last time.
type Schedule struct {
	session, file string
	at            int64
	asked         map[string]askedJob
	jobs          map[string]*Job
}

type askedJob struct {
	Name  string
	Input struct {
		Cron, Prompt, Reason string
		Recurring            *bool
	}
}

const wakeup = "wakeup" // a session has at most one of these

type planned struct {
	ID, Cron, Prompt string
	Recurring        *bool
	NextFireAt       int64
	ScheduledFor     *int64
	Jobs             *[]planned
}

func isTrue(b *bool, otherwise bool) bool {
	if b == nil {
		return otherwise
	}
	return *b
}

// read brings the schedule up to date and gives the jobs, soonest first.
func (s *Schedule) read(session string, now time.Time) []Job {
	if !sessionID.MatchString(session) {
		return nil
	}
	info, err := os.Stat(s.file)
	if session != s.session || err != nil || info.Size() < s.at {
		files := sessionFiles(session)
		if len(files) == 0 {
			return nil
		}
		*s = Schedule{session, files[0], 0, map[string]askedJob{}, map[string]*Job{}}
	}
	if f, err := os.Open(s.file); err == nil {
		f.Seek(s.at, io.SeekStart)
		lines := bufio.NewReaderSize(f, 1<<20)
		for {
			line, err := lines.ReadBytes('\n')
			if err != nil { // a half-written line is read next time
				break
			}
			s.at += int64(len(line))
			s.line(line)
		}
		f.Close()
	}
	found := []Job{}
	for id, j := range s.jobs {
		if j.Cron != "" {
			if !j.Next.After(now) {
				j.Next = cronNext(j.Cron, now.Add(-j.late)).Add(j.late)
			}
			if j.Next.IsZero() || j.Next.After(j.expiresAt) {
				delete(s.jobs, id)
				continue
			}
		}
		found = append(found, *j)
	}
	sort.Slice(found, func(a, b int) bool {
		if !found[a].Next.Equal(found[b].Next) {
			return found[a].Next.Before(found[b].Next)
		}
		return found[a].ID < found[b].ID
	})
	return found
}

func (s *Schedule) line(line []byte) {
	wanted := bytes.Contains(line, []byte(`"scheduled_task_fire"`)) || bytes.Contains(line, []byte(`"Cron`)) || bytes.Contains(line, []byte(`"ScheduleWakeup"`))
	for id := range s.asked {
		wanted = wanted || bytes.Contains(line, []byte(id))
	}
	if !wanted {
		return
	}
	var row struct {
		Type, Subtype, TaskID, TaskKind, Timestamp string
		Message                                    struct{ Content json.RawMessage }
		ToolUseResult                              json.RawMessage
	}
	if json.Unmarshal(line, &row) != nil {
		return
	}
	at, _ := time.Parse(time.RFC3339, row.Timestamp)
	if row.Subtype == "scheduled_task_fire" {
		if row.TaskKind == "loop" {
			delete(s.jobs, wakeup)
		} else if j := s.jobs[row.TaskID]; j != nil && j.Cron == "" {
			delete(s.jobs, row.TaskID)
		}
		return
	}
	var blocks []json.RawMessage
	json.Unmarshal(row.Message.Content, &blocks)
	for _, raw := range blocks {
		var b struct {
			Type, ID, Name string
			Use            string `json:"tool_use_id"`
		}
		if json.Unmarshal(raw, &b) != nil {
			continue
		}
		if b.Type == "tool_use" && slices.Contains([]string{"CronCreate", "CronDelete", "CronList", "ScheduleWakeup"}, b.Name) {
			var a askedJob
			json.Unmarshal(raw, &a)
			s.asked[b.ID] = a
		} else if a, ok := s.asked[b.Use]; ok && b.Type == "tool_result" {
			delete(s.asked, b.Use)
			var got planned
			if json.Unmarshal(row.ToolUseResult, &got) == nil { // an error is plain text
				s.answered(a, got, at)
			}
		}
	}
}

func (s *Schedule) answered(a askedJob, got planned, at time.Time) {
	switch {
	case a.Name == "CronCreate" && got.ID != "" && got.NextFireAt > 0:
		j := &Job{ID: got.ID, Text: a.Input.Prompt, Next: time.UnixMilli(got.NextFireAt)}
		if isTrue(got.Recurring, isTrue(a.Input.Recurring, true)) {
			j.Cron, j.expiresAt = a.Input.Cron, at.Add(30*24*time.Hour)
			if on := cronNext(j.Cron, at); !on.IsZero() {
				j.late = j.Next.Sub(on)
			}
		}
		s.jobs[got.ID] = j
	case a.Name == "CronDelete":
		delete(s.jobs, got.ID)
	case a.Name == "CronList" && got.Jobs != nil: // the full truth: what it leaves out is gone
		listed := map[string]bool{wakeup: true}
		for _, x := range *got.Jobs {
			listed[x.ID] = true
		}
		for id := range s.jobs {
			if !listed[id] {
				delete(s.jobs, id)
			}
		}
	case a.Name == "ScheduleWakeup" && got.ScheduledFor != nil:
		delete(s.jobs, wakeup)
		if *got.ScheduledFor > 0 {
			s.jobs[wakeup] = &Job{ID: wakeup, Text: or(a.Input.Reason, a.Input.Prompt), Next: time.UnixMilli(*got.ScheduledFor)}
		}
	}
}

// stillPlanned leaves out jobs whose time passed while nothing could run them; a busy agent runs its job later.
func stillPlanned(jobs []Job, who *Who, now time.Time) (left []Job) {
	for _, j := range jobs {
		late := now.Sub(j.Next)
		busy := who != nil && (who.State == "working" || who.State == "blocked" || who.State == "running")
		if late < 10*time.Minute || busy && late < 24*time.Hour {
			left = append(left, j)
		}
	}
	return
}

// cronField gives the values that one cron field allows, or nil when it can't be read.
func cronField(spec string, low, high int) map[int]bool {
	found := map[int]bool{}
	for _, part := range strings.Split(spec, ",") {
		span, by, stepped := strings.Cut(part, "/")
		step, from, to := 1, low, high
		var err error
		if stepped {
			if step, err = strconv.Atoi(by); err != nil || step < 1 {
				return nil
			}
		}
		if span != "*" {
			a, b, ranged := strings.Cut(span, "-")
			if from, err = strconv.Atoi(a); err != nil {
				return nil
			}
			if ranged {
				if to, err = strconv.Atoi(b); err != nil {
					return nil
				}
			} else if !stepped {
				to = from
			}
		}
		if from < low || to > high {
			return nil
		}
		for n := from; n <= to; n += step {
			found[n] = true
		}
	}
	return found
}

// cronNext gives the first time after a moment that a cron line matches, or the zero time.
func cronNext(cron string, after time.Time) time.Time {
	f := strings.Fields(cron)
	if len(f) != 5 {
		return time.Time{}
	}
	minutes, hours, days, months, week := cronField(f[0], 0, 59), cronField(f[1], 0, 23), cronField(f[2], 1, 31), cronField(f[3], 1, 12), cronField(f[4], 0, 7)
	if minutes == nil || hours == nil || days == nil || months == nil || week == nil {
		return time.Time{}
	}
	week[0] = week[0] || week[7]
	y, m, d := after.Date()
	for i := 0; i <= 366*4+1; i++ {
		day := time.Date(y, m, d+i, 12, 0, 0, 0, after.Location())
		onDay, onWeek := days[day.Day()], week[int(day.Weekday())]
		on := onDay && onWeek
		if !strings.HasPrefix(f[2], "*") && !strings.HasPrefix(f[4], "*") { // cron's own rule: either will do
			on = onDay || onWeek
		}
		if !on || !months[int(day.Month())] {
			continue
		}
		for h := 0; h < 24; h++ {
			for n := 0; hours[h] && n < 60; n++ {
				if !minutes[n] {
					continue
				}
				if t := time.Date(y, m, d+i, h, n, 0, 0, after.Location()); t.After(after) && t.Hour() == h {
					return t
				}
			}
		}
	}
	return time.Time{}
}

// dayAndTime says when something is, as a person would.
func dayAndTime(t, now time.Time) string {
	midnight := func(t time.Time) time.Time {
		y, m, d := t.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	switch days := int(midnight(t).Sub(midnight(now)).Hours() / 24); {
	case days == 0:
		return "today " + t.Format("15:04")
	case days == 1:
		return "tomorrow " + t.Format("15:04")
	case days > 1 && days < 7:
		return t.Format("Mon 15:04")
	}
	return t.Format("2 Jan 15:04")
}

func in(d time.Duration) string {
	switch m := int(d.Minutes()); {
	case m < 1:
		return "in under a minute"
	case m < 60:
		return "in " + strconv.Itoa(m) + "m"
	case m < 48*60:
		return "in " + strconv.Itoa(m/60) + "h"
	default:
		return "in " + strconv.Itoa(m/60/24) + "d"
	}
}

// jobLines draws the schedule: when, then what in at most two lines.
func jobLines(jobs []Job, gone bool, n int, now time.Time) (lines []string) {
	for _, j := range jobs {
		when, note, tone := dayAndTime(j.Next, now), in(j.Next.Sub(now)), "dim"
		if !j.Next.After(now) {
			note, tone = "due, runs when the agent is free", "warn"
		}
		if j.Cron != "" {
			note += sep + "repeats"
		}
		if gone {
			note, tone = "won't run: the agent has exited", "bad"
		}
		when = short(when, n)
		line := paint(when, "accent")
		if room := n - size(when) - 2; room > 3 {
			line += "  " + paint(short(note, room), tone)
		}
		lines = append(lines, line)
		text := fold(strings.Join(strings.Fields(clean(strings.ReplaceAll(j.Text, "\n", " "))), " "), max(6, n-2))
		for i, l := range text {
			if i == 1 && len(text) > 2 {
				l = short(l+" …", max(6, n-2))
			}
			if i < 2 {
				lines = append(lines, "  "+l)
			}
		}
	}
	return
}
