package status

import (
	"path/filepath"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
)

// ClearDone takes the finished steps out of STATUS.md, and gives how many and what undoes it.
func ClearDone(d string) (n int, undo func() bool, err error) {
	f := filepath.Join(d, "STATUS.md")
	var old, now, was string
	err = store.Locked(d, func() error {
		old, was = load(d), store.Read(recordFile(d))
		if now, n = withoutDone(old); n == 0 {
			return nil
		}
		err := save(d, now)
		now = load(d)
		return err
	})
	undo = func() (ok bool) { // unless someone wrote it since
		store.Locked(d, func() error {
			if ok = load(d) == now; ok && Kept(d) { // as it was, times included
				ok = store.Replace(recordFile(d), was) == nil && kept(d).write(d) == nil
			} else if ok {
				ok = store.Replace(f, old) == nil
			}
			return nil
		})
		return
	}
	return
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

// finished gives where a done step ends, and how many steps that is: 0 if any is open.
func finished(lines []string, i int) (end, n int) {
	end = under(lines, i)
	for j, l := range lines[i:end] {
		m := StepRow.FindStringSubmatch(l)
		switch {
		case m != nil && m[1] == "x":
			n++
		case m != nil || j == 0 || strings.Contains(l, "(you)"):
			return end, 0
		}
	}
	return
}
