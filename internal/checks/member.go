package checks

import (
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"regexp"
	"strings"
)

var memberCmd = regexp.MustCompile(`^tldp team-state (\w[\w.-]*)$`)

// MemberOf gives the agent that a check is about, or "".
func MemberOf(cmd string) string {
	if m := memberCmd.FindStringSubmatch(cmd); m != nil {
		return m[1]
	}
	return ""
}

var stepCmd = regexp.MustCompile(`^tldp step-state (\w[\w.-]*) ([A-Za-z][\w-]*)$`)

// IsStep says whether a check is on a step of another agent.
func IsStep(cmd string) bool { return stepCmd.MatchString(cmd) }

func StepCmd(name, id string) string { return "tldp step-state " + name + " " + id }

// NoStep is said of a step that its agent hasn't written yet, or took out.
const NoStep = "not in its list"

// Settled says whether nothing more is expected of a check.
func (e *Entry) Settled() bool { return e.Value() == "merged" || IsStep(e.Cmd) && finished(e.Value()) }

// finished: a step can be "done", or only "said done".
func finished(step string) bool { return strings.HasSuffix(step, "done") }

// Enforce settles the steps that wait for one of these results.
func Enforce(d string, results []Result) error {
	values := map[string]string{}
	for _, r := range results {
		if r.Code == 0 {
			values[r.Label] = r.Val
		}
	}
	return status.Enforce(d, values)
}

func MemberCmd(name string) string { return "tldp team-state " + name }

var digits = regexp.MustCompile(`\d+`)

// memberNews: a delegated agent that works, or waits for something that will wake it, needs nobody.
func memberNews(was, is string) bool {
	for _, quiet := range []string{"working", "waiting", "not started"} {
		if strings.HasPrefix(is, quiet) {
			return false
		}
	}
	return digits.ReplaceAllString(was, "") != digits.ReplaceAllString(is, "")
}
