package status

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

var (
	waitingName = regexp.MustCompile(`(?i)^## +waiting\b`)
	nothing     = regexp.MustCompile(`(?i)^[-* ]*\(?(none|nothing|n/a)?\)?\.?$`)
)

// open gives the lines that still want something from the agent. What waits on the human is left out.
func open(status []string) (rows, waits []string) {
	status, _ = CutLogs(status)
	waiting := false
	for _, l := range status {
		if strings.HasPrefix(l, "#") {
			waiting = waitingName.MatchString(l)
			continue
		}
		m := StepRow.FindStringSubmatch(l)
		switch {
		case strings.Contains(l, "(you)") || nothing.MatchString(l) || m != nil && (m[1] == "x" || m[1] == "?"):
		case m != nil:
			rows = append(rows, strings.TrimSpace(l))
		case waiting && Indented(l) == 0:
			waits = append(waits, "Waiting on: "+strings.TrimPrefix(strings.TrimSpace(l), "- "))
		}
	}
	return
}

// StillOpen lists those lines for the agent, or gives "" when there are none.
func StillOpen(status []string) (text string) {
	const most = 8
	rows, waits := open(status)
	lines := append(rows, waits...)
	for _, l := range lines[:min(most, len(lines))] {
		text += "  " + str.Short(l, 120) + "\n"
	}
	if len(lines) > most {
		text += fmt.Sprintf("  and %d more\n", len(lines)-most)
	}
	return
}

// Unowned says that steps are left and none is marked as the one being worked on.
func Unowned(status []string) bool {
	rows, _ := open(status)
	return len(rows) > 0 && Unmarked(status)
}

// Ticked gives the steps that are done, which tells whether the agent got on since.
func Ticked(status []string) (text string) {
	for _, l := range status {
		if m := StepRow.FindStringSubmatch(l); m != nil && (m[1] == "x" || m[1] == "?") {
			text += l + "\n"
		}
	}
	return
}
