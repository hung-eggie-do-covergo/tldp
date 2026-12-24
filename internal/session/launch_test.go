package session

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestWhichAgentsACommandStarted(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	os.MkdirAll(filepath.Join(dir, "projects/x"), 0o755)
	log, _ := os.Create(filepath.Join(dir, "projects/x/s-1.jsonl"))
	at := func(sec int) time.Time { return time.Date(2026, 1, 1, 10, 0, sec, 0, time.UTC) }
	row := func(sec int, block string) {
		fmt.Fprintf(log, `{"timestamp":%q,"message":{"content":[%s]}}`+"\n", at(sec).Format(time.RFC3339), block)
	}
	started := func(pane string, sec int) bool {
		s := &Launches{}
		s.Read("s-1")
		for _, l := range s.All {
			if l.Started(mux.Found{Pane: pane, Began: at(sec)}) {
				return true
			}
		}
		return false
	}
	row(10, `{"type":"tool_use","id":"a","input":{"command":"tmux new-window claude 'build it'"}}`)
	test.Equal(t, started("%1", 40), true) // it still runs
	row(20, `{"type":"tool_result","tool_use_id":"a","content":"ok"}`)
	test.Equal(t, []bool{started("%1", 9), started("%1", 10), started("%1", 22), started("%1", 23)}, []bool{false, true, true, false})
	row(30, `{"type":"tool_use","id":"b","input":{"command":"./fan-out.sh ~/.claude/plan"}}`)
	row(40, `{"type":"tool_result","tool_use_id":"b","content":"made %7"}`)
	test.Equal(t, []bool{started("%7", 35), started("%8", 35)}, []bool{true, false}) // a script says which terminal
	row(50, `{"type":"tool_use","id":"c","input":{"command":"codex exec x","run_in_background":true}}`)
	row(50, `{"type":"tool_result","tool_use_id":"c","content":"in the background"}`)
	test.Equal(t, started("%9", 59), true)
}

func TestNamingAnAgent(t *testing.T) {
	for cmd, is := range map[string]bool{"claude -p x": true, "/opt/bin/claude": true, "cat ~/.claude/x": false, "grep claude-md x": false, "x && opencode": true, "claudette": false} {
		if mux.NamesAgent(cmd) != is {
			t.Errorf("%s: want %v", cmd, is)
		}
	}
}
