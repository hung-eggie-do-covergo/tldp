package status

import (
	"path/filepath"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
)

// ClearDone takes the finished steps out of STATUS.md, and gives how many and what undoes it.
func ClearDone(d string) (n int, undo func() bool, err error) {
	f := filepath.Join(d, "STATUS.md")
	old := store.Read(f)
	now, n := withoutDone(old)
	if n == 0 {
		return
	}
	undo = func() bool { return store.Read(f) == now && store.Replace(f, old) == nil } // unless someone wrote it since
	return n, undo, store.Replace(f, now)
}

// withoutDone keeps a finished step while something under it is open, and drops a heading that loses all it had.
func withoutDone(doc string) (string, int) {
	lines, kept, n := strings.Split(doc, "\n"), []string{}, 0
	heading, cleared := -1, false // where the section starts in kept, and whether it lost a step
	endSection := func() {
		if heading >= 0 && cleared && strings.TrimSpace(strings.Join(kept[heading+1:], "")) == "" {
			kept = kept[:heading]
		}
	}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if strings.HasPrefix(l, "#") {
			endSection()
			heading, cleared = -1, false
			if strings.HasPrefix(l, "## ") {
				heading = len(kept)
			}
		}
		end, count := finished(lines, i)
		if count == 0 {
			kept = append(kept, l)
			continue
		}
		n, cleared, i = n+count, true, end-1
	}
	endSection()
	return strings.TrimRight(strings.Join(kept, "\n"), "\n") + "\n", n
}

// finished gives where a done step ends, with what is indented under it, and how many steps that is: 0 if any is open.
func finished(lines []string, i int) (end, n int) {
	for end = i; end < len(lines) && (end == i || strings.TrimSpace(lines[end]) != "" && Indented(lines[end]) > Indented(lines[i])); end++ {
		m := StepRow.FindStringSubmatch(lines[end])
		switch {
		case m != nil && m[1] == "x":
			n++
		case m != nil || end == i || strings.Contains(lines[end], "(you)"):
			return end, 0
		}
	}
	return
}
