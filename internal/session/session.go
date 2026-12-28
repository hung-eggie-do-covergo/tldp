// Package session reads what the agent planned from Claude Code's own record.
package session

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
)

var ID = regexp.MustCompile(`^[\w-]+$`)

func Files(session string) (files []string) {
	projects := filepath.Join(store.ClaudeDir(), "projects", "*")
	files, _ = filepath.Glob(filepath.Join(projects, session+".jsonl"))
	folders, _ := filepath.Glob(filepath.Join(projects, session, "subagents"))
	for _, d := range folders {
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.HasSuffix(p, ".jsonl") {
				files = append(files, p)
			}
			return nil
		})
	}
	return
}

// typed marks what the human wrote. Quotes inside a text are escaped, so no text can imitate it.
var typed = []byte(`"origin":{"kind":"human"}`)

// Said says whether the human typed these words to the agent after that moment.
func Said(session, words string, after time.Time) bool {
	words = strings.Join(strings.Fields(words), " ")
	if words == "" || !ID.MatchString(session) {
		return false
	}
	for _, name := range Files(session) {
		f, err := os.Open(name)
		if err != nil {
			continue
		}
		defer f.Close()
		lines := bufio.NewReaderSize(f, 1<<16)
		for {
			line, err := lines.ReadBytes('\n')
			if err != nil {
				break
			}
			if !bytes.Contains(line, typed) {
				continue
			}
			var row struct {
				Timestamp  time.Time
				Message    struct{ Content json.RawMessage }
				Attachment struct{ Prompt json.RawMessage } // written while the agent was working
			}
			if json.Unmarshal(line, &row) == nil && row.Timestamp.After(after) &&
				(strings.Contains(textOf(row.Message.Content), words) || strings.Contains(textOf(row.Attachment.Prompt), words)) {
				return true
			}
		}
	}
	return false
}

// LastTyped gives when the human last wrote to the agent. It reads from the end, since a record can be hundreds of megabytes.
func LastTyped(session string) (at time.Time) {
	files := []string{}
	if ID.MatchString(session) {
		files = Files(session)
	}
	if len(files) == 0 {
		return
	}
	f, err := os.Open(files[0])
	if err != nil {
		return
	}
	defer f.Close()
	size, _ := f.Seek(0, io.SeekEnd)
	for part := int64(1 << 20); ; part *= 4 {
		b := make([]byte, min(part, size))
		f.ReadAt(b, size-int64(len(b)))
		lines := bytes.Split(b, []byte("\n"))
		for i := len(lines) - 1; i >= 0; i-- { // the first may be cut off, and then doesn't parse
			var row struct{ Timestamp time.Time }
			if bytes.Contains(lines[i], typed) && json.Unmarshal(lines[i], &row) == nil {
				return row.Timestamp
			}
		}
		if part >= size {
			return
		}
	}
}

// textOf reads a message: plain text, or blocks when it came with a picture.
func textOf(raw json.RawMessage) (text string) {
	if json.Unmarshal(raw, &text) != nil {
		var blocks []struct{ Text string }
		json.Unmarshal(raw, &blocks)
		for _, b := range blocks {
			text += b.Text + " "
		}
	}
	return strings.Join(strings.Fields(text), " ")
}
