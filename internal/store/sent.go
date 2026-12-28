package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Note is one note in an inbox, and what is known to have happened to it.
type Note struct {
	Who, Text string
	Read      bool
	Taken     time.Time // zero: not yet, or before tldp kept this
	Changed   bool      // the list, after it was taken
	Replied   bool      // with a note to who sent it
}

// Quiet says that the agent took a note some time ago, and nothing shows that it did anything with it.
func (n Note) Quiet() bool {
	return !n.Taken.IsZero() && !n.Changed && !n.Replied && time.Since(n.Taken) > 5*time.Minute
}

func takenFile(d string) string { return filepath.Join(d, ".inbox_taken") }

// Took marks the inbox read up to a place, and keeps when.
func Took(d string, upTo int) error {
	past := Read(takenFile(d))
	if _, seen := Unread(d); seen == 0 { // a new or cleared inbox
		past = ""
	}
	if err := Write(takenFile(d), past+fmt.Sprintf("%d %d\n", upTo, time.Now().Unix())); err != nil {
		return err
	}
	return Write(filepath.Join(d, ".inbox_read"), strconv.Itoa(upTo))
}

// Notes gives the notes of an inbox, oldest first.
func Notes(d string) (all []Note) {
	text := Read(filepath.Join(d, "INBOX.md"))
	_, seen := Unread(d)
	taken := strings.Fields(Read(takenFile(d)))
	edited := time.Time{}
	if info, err := os.Stat(filepath.Join(d, "STATUS.md")); err == nil {
		edited = info.ModTime()
	}
	starts := noteStart.FindAllStringIndex(text, -1)
	for i, at := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		who, said, _ := strings.Cut(text[at[1]:end], "] ")
		n := Note{Who: who, Text: strings.Join(strings.Fields(said), " "), Read: int64(end) <= seen}
		for j := 0; n.Read && j+1 < len(taken); j += 2 {
			if upTo, _ := strconv.Atoi(taken[j]); upTo >= end {
				secs, _ := strconv.ParseInt(taken[j+1], 10, 64)
				n.Taken = time.Unix(secs, 0)
				break
			}
		}
		if !n.Taken.IsZero() {
			n.Changed = edited.After(n.Taken)
			n.Replied = wrote(filepath.Base(d), who, n.Taken)
		}
		all = append(all, n)
	}
	return
}

// wrote says whether one agent left the other a note since then. A note's time has no seconds, so the same minute counts.
func wrote(from, to string, since time.Time) bool {
	if to == "" || strings.ContainsAny(to, "/.") {
		return false
	}
	for _, l := range str.Lines(Read(filepath.Join(Dir(to), "INBOX.md"))) {
		if noteStart.MatchString(l) && strings.HasPrefix(l[14:], "["+from+"] ") {
			at, err := time.ParseInLocation("2006 01-02 15:04", since.Format("2006 ")+l[2:13], time.Local)
			if err == nil && !at.Before(since.Truncate(time.Minute)) {
				return true
			}
		}
	}
	return false
}
