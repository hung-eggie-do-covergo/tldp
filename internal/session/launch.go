package session

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"slices"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
)

// Launch is a command of the agent that can have started another one.
type Launch struct {
	from, to time.Time
	names    bool     // it names an agent's program
	ids      []string // the terminals in its output
}

// Started says whether this command started an agent: that began while it ran, and the command names it or its terminal.
func (l *Launch) Started(a mux.Found) bool {
	return !a.Began.Before(l.from.Truncate(time.Second)) && !a.Began.After(l.to) && (l.names || slices.Contains(l.ids, a.Pane))
}

// EndsAfter says whether it was still running at that time, or ends later.
func (l *Launch) EndsAfter(when time.Time) bool { return l.to.After(when) }

// Launches follows Claude Code's record of a session for such commands.
type Launches struct {
	session, file string
	at            int64
	open          map[string]*Launch
	All           []*Launch
}

var (
	terminalID  = regexp.MustCompile(`block:[0-9a-f-]{36}|%\d+`)
	background  = 2 * time.Minute // how long a background command may take to start an agent
	stillToCome = 24 * time.Hour
)

// Read takes in what was added since last time.
func (s *Launches) Read(id string) {
	if !ID.MatchString(id) {
		return
	}
	if info, err := os.Stat(s.file); id != s.session || err != nil || info.Size() < s.at {
		files := Files(id)
		if len(files) == 0 {
			return
		}
		*s = Launches{session: id, file: files[0], open: map[string]*Launch{}}
	}
	f, err := os.Open(s.file)
	if err != nil {
		return
	}
	defer f.Close()
	f.Seek(s.at, io.SeekStart)
	lines := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil { // a half-written line is read next time
			return
		}
		s.at += int64(len(line))
		if bytes.Contains(line, []byte(`"tool_use"`)) || bytes.Contains(line, []byte(`"tool_result"`)) {
			s.line(line)
		}
	}
}

func (s *Launches) line(line []byte) {
	var row struct {
		Timestamp string
		Message   struct{ Content json.RawMessage }
	}
	if json.Unmarshal(line, &row) != nil {
		return
	}
	when, err := time.Parse(time.RFC3339, row.Timestamp)
	var blocks []json.RawMessage
	if json.Unmarshal(row.Message.Content, &blocks) != nil || err != nil {
		return
	}
	for _, raw := range blocks {
		var b struct {
			Type, ID string
			Answers  string `json:"tool_use_id"`
			Content  json.RawMessage
			Input    struct {
				Command any
				Behind  any `json:"run_in_background"`
			}
		}
		if json.Unmarshal(raw, &b) != nil {
			continue
		}
		if cmd, ok := b.Input.Command.(string); ok && b.Type == "tool_use" {
			l := &Launch{from: when, to: when.Add(stillToCome), names: mux.NamesAgent(cmd)}
			if b.Input.Behind == true {
				l.to = when.Add(background)
			} else {
				s.open[b.ID] = l
			}
			if l.names {
				s.All = append(s.All, l)
			}
		} else if l := s.open[b.Answers]; b.Type == "tool_result" && l != nil {
			delete(s.open, b.Answers)
			l.to, l.ids = when.Add(2*time.Second), terminalID.FindAllString(string(b.Content), -1)
			if !l.names && len(l.ids) > 0 {
				s.All = append(s.All, l)
			}
		}
	}
}
