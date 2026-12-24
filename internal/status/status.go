// Package status reads and changes STATUS.md.
package status

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

var StepRow = regexp.MustCompile(`^\s*(?:[-*] )?\[([ x~])\]`)

type Section struct {
	Name  string
	Lines []string
}

func Marks(lines []string) (done, all int) {
	for _, l := range lines {
		if m := StepRow.FindStringSubmatch(l); m != nil {
			all++
			if m[1] == "x" {
				done++
			}
		}
	}
	return
}

func Read(d string) []string {
	lines := str.Lines(store.Read(filepath.Join(d, "STATUS.md")))
	for i := range lines {
		lines[i] = str.Clean(lines[i])
	}
	return lines
}

func Title(status []string, other string) string {
	for _, l := range status {
		if strings.HasPrefix(l, "# ") {
			return strings.TrimLeft(l, "# ")
		}
	}
	return other
}

// Sections splits STATUS.md at its headings. The part above the first one counts only if it has steps.
func Sections(status []string) (kept []Section) {
	found := []Section{{Name: "Steps"}}
	for _, l := range status {
		if strings.HasPrefix(l, "## ") {
			found = append(found, Section{Name: strings.TrimSpace(l[3:])})
		} else if !strings.HasPrefix(l, "# ") {
			s := &found[len(found)-1]
			s.Lines = append(s.Lines, l)
		}
	}
	used := map[string]bool{"All": true, "Now": true, "Live": true}
	for i, s := range found {
		if _, steps := Marks(s.Lines); i == 0 && steps == 0 || strings.TrimSpace(strings.Join(s.Lines, "")) == "" {
			continue
		}
		s.Name = str.Or(s.Name, "Untitled")
		name := s.Name
		for n := 2; used[name]; n++ { // each tab is found by its name
			name = fmt.Sprintf("%s %d", s.Name, n)
		}
		used[name] = true
		kept = append(kept, Section{name, s.Lines})
	}
	return
}

var logName = regexp.MustCompile(`(?i)^((work|activity|session|progress|change) ?)?(log|history)s?$`)

// CutLogs takes out what agents write for themselves: it has a tab, and is in no overview.
func CutLogs(status []string) (rest, logs []string) {
	in := false
	for _, l := range status {
		if strings.HasPrefix(l, "## ") {
			in = logName.MatchString(strings.TrimSpace(l[3:]))
		}
		if in {
			logs = append(logs, l)
		} else {
			rest = append(rest, l)
		}
	}
	return
}

// CutSection takes a "## name" section out of the lines.
func CutSection(status []string, name string) (kept, cut []string) {
	inside := false
	for _, l := range status {
		if strings.HasPrefix(l, "#") {
			if inside = strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(l, "## ")), name); inside {
				continue
			}
		}
		if inside && strings.TrimSpace(l) != "" {
			cut = append(cut, l)
		} else if !inside {
			kept = append(kept, l)
		}
	}
	return
}

// ForYou counts what waits on the human.
func ForYou(status []string) (n int) {
	for _, l := range status {
		if m := StepRow.FindStringSubmatch(l); strings.Contains(l, "(you)") && (m == nil || m[1] != "x") {
			n++
		}
	}
	return
}

const Stale = 30 * 60 // seconds after which the agent is told that its steps are old

// StepsAge gives the seconds since STATUS.md was edited, or 0 if no step is open.
func StepsAge(d string) float64 {
	info, err := os.Stat(filepath.Join(d, "STATUS.md"))
	if done, all := Marks(Read(d)); err != nil || done == all {
		return 0
	}
	return time.Since(info.ModTime()).Seconds()
}
