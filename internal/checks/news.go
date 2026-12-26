package checks

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

func Without(a, b []string) (left []string) {
	for _, x := range a {
		if !slices.Contains(b, x) {
			left = append(left, x)
		}
	}
	return
}

// threads counts a PR's open review threads.
func threads(parts []string) (n int) {
	for _, p := range parts {
		if openThreads.MatchString(p) {
			fmt.Sscan(p, &n)
		}
	}
	return
}

var underway = regexp.MustCompile(`(?i)\b(running|queued|in[ _-]?progress|pending|waiting)\b`)

// commitCmd is a check on a commit: a new one that is still under way is no news, its result is.
var commitCmd = regexp.MustCompile(`^tldp (ci|deploy)-state `)

// IsNews says whether a change is worth waking the agent for. What it caused itself, such as checks that start, is not.
func IsNews(old, new *Entry) bool {
	a, b := old.Value(), new.Value()
	if new.Code != 0 || old.Code != 0 || a == "" || b == "" {
		return true
	}
	if MemberOf(new.Cmd) != "" {
		return memberNews(a, b)
	}
	if IsStep(new.Cmd) {
		return finished(a) != finished(b) || b == NoStep
	}
	if commitCmd.MatchString(new.Cmd) {
		return !strings.HasPrefix(b, "checks running") && !strings.HasPrefix(b, "deploying")
	}
	if !IsPR(new.Cmd) {
		return !underway.MatchString(a) || !underway.MatchString(b) || underway.ReplaceAllString(a, "") != underway.ReplaceAllString(b, "")
	}
	was, is := strings.Split(a, str.Sep), strings.Split(b, str.Sep)
	for _, p := range Without(is, was) {
		switch {
		case p == "checks running", p == "no checks":
		case p == "no open threads" && slices.Contains(is, "checks running"): // a push; the checks' result comes next
		case p == "needs review" && slices.Contains(was, "no review required"):
		case openThreads.MatchString(p) && threads(is) < threads(was):
		default:
			return true
		}
	}
	return slices.Contains(was, "draft") && !slices.Contains(is, "draft")
}

// Difference says what to tell the agent about one check. A PR names only the parts that moved.
func Difference(old, new *Entry) string {
	if IsPR(new.Cmd) && old.Value() != "" {
		a, b := strings.Split(old.Value(), str.Sep), strings.Split(new.Value(), str.Sep)
		moved := Without(b, a)
		text := strings.Join(Without(a, b), str.Sep) + " -> " + strings.Join(moved, str.Sep)
		if len(moved) < len(b) {
			text += " (now: " + new.Value() + ")"
		}
		return text
	}
	return old.Value() + " -> " + new.Value()
}

// AlertNews says what a check's change means to the human, or "". Quiet progress is left out; it is on the pane.
func AlertNews(old, new *Entry) string {
	if old == nil || new.Val == nil || old.Val == nil || *old.Val == *new.Val {
		return ""
	}
	if MemberOf(new.Cmd) != "" {
		if new.Code == 0 && memberNews(*old.Val, *new.Val) {
			return *new.Val
		}
		return ""
	}
	if !IsPR(new.Cmd) {
		if Colour(new.Cmd, *new.Val, new.Code) == "bad" {
			return *new.Val
		}
		return ""
	}
	if new.Code != 0 {
		return ""
	}
	news := []string{}
	was, is := strings.Split(*old.Val, str.Sep), strings.Split(*new.Val, str.Sep)
	for _, p := range Without(is, was) {
		if PartStyle(p) == "alarm" || p == "approved" || p == "merged" {
			news = append(news, p)
		}
	}
	if threads(is) > threads(was) {
		news = append(news, "new review comments")
	}
	return strings.Join(news, ", ")
}
