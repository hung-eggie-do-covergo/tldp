// Package status reads and changes STATUS.md.
package status

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

var StepRow = regexp.MustCompile(`^\s*(?:[-*] )?\[([ x~?])\]`)

type Section struct {
	Name  string
	Lines []string
}

// Marks counts the steps. said: the agent says that they are done, and nothing proves it.
func Marks(lines []string) (done, said, all int) {
	for _, l := range lines {
		if m := StepRow.FindStringSubmatch(l); m != nil {
			all++
			switch m[1] {
			case "x":
				done++
			case "?":
				said++
			}
		}
	}
	return
}

func Read(d string) []string {
	lines := str.Lines(load(d))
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

var listed = regexp.MustCompile(`^\s*(?:[-*+] |\d+[.)] |\||>|\[[ x~?]\])`)

// CutAbout takes out what the agent wrote right under the title, up to the first heading or list: what the work is about.
func CutAbout(status []string) (rest []string, about string) {
	from := slices.IndexFunc(status, func(l string) bool { return strings.HasPrefix(l, "# ") }) + 1
	to := from
	for to < len(status) && !strings.HasPrefix(status[to], "#") && !listed.MatchString(status[to]) && status[to] != NoSteps {
		to++
	}
	about = strings.Join(strings.Fields(strings.Join(status[from:to], " ")), " ")
	return slices.Concat(status[:from], status[to:]), about
}

// NoAbout asks the agent for it, if there are steps but nothing says what they are for.
func NoAbout(status []string) string {
	_, about := CutAbout(status)
	if _, _, steps := Marks(status); about != "" || steps == 0 {
		return ""
	}
	return "(STATUS.md doesn't say what this work is about: add one or two sentences right under its title, for the user.)\n"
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
		if _, _, steps := Marks(s.Lines); i == 0 && steps == 0 || strings.TrimSpace(strings.Join(s.Lines, "")) == "" {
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

// Finished says whether nothing is left of a section that had steps, for the agent or the human.
func (s Section) Finished() bool {
	done, said, all := Marks(s.Lines)
	return all > 0 && done+said == all && ForYou(s.Lines) == 0
}

// CutFinished takes those sections out, and says how many there were.
func CutFinished(status []string) (rest []string, n int) {
	for len(status) > 0 {
		end := 1
		for end < len(status) && !strings.HasPrefix(status[end], "## ") {
			end++
		}
		if strings.HasPrefix(status[0], "## ") && (Section{Lines: status[1:end]}).Finished() {
			n++
		} else {
			rest = append(rest, status[:end]...)
		}
		status = status[end:]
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
	if done, said, all := Marks(Read(d)); err != nil || done+said == all {
		return 0
	}
	return time.Since(info.ModTime()).Seconds()
}
