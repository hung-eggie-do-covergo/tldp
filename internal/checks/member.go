package checks

import (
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
