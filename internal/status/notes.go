package status

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
)

// TakeNotes prints the notes after from, a place in the inbox, and marks them read.
func TakeNotes(d string, from int64) (found bool, err error) {
	err = store.Locked(d, func() error {
		size, _ := store.Unread(d)
		if from > size { // someone cleared the inbox
			from = 0
		}
		if size <= from {
			return nil
		}
		b, err := os.ReadFile(filepath.Join(d, "INBOX.md"))
		if err != nil || int64(len(b)) <= from {
			return err
		}
		if _, err := os.Stdout.WriteString(strings.ToValidUTF8(string(b[from:]), "\uFFFD")); err != nil { // before the mark: better twice than never
			return err
		}
		if Unmarked(Read(d)) {
			os.Stdout.WriteString(MarkIt + How(d))
		}
		found = true
		return store.Write(filepath.Join(d, ".inbox_read"), strconv.Itoa(len(b)))
	})
	return
}
