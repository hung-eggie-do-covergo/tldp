// Package session reads what the agent planned from Claude Code's own record.
package session

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

var ID = regexp.MustCompile(`^[\w-]+$`)

func Files(session string) (files []string) {
	base := str.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(store.Home(), ".claude"))
	projects := filepath.Join(base, "projects", "*")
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
