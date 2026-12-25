// Package gittest makes throwaway repositories and session records for tests.
package gittest

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/store/storetest"
)

// --- worktrees

type Repo struct {
	*testing.T
	D, Tmp, Repo, Wt string
	start            time.Time
	Finished         bool // whether the record has the results too
}

func Do(t *testing.T, at string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", at, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
}

func Make(t *testing.T, at string) string {
	os.MkdirAll(at, 0o755)
	Do(t, at, "init", "-q", "-b", "main")
	store.Write(filepath.Join(at, "f"), "a\n")
	Do(t, at, "add", ".")
	Do(t, at, "commit", "-qm", "x")
	return at
}

func New(t *testing.T) *Repo {
	d := storetest.Folder(t)
	tmp, _ := filepath.EvalSymlinks(store.Root)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(tmp, "claude"))
	x := &Repo{t, d, tmp, Make(t, filepath.Join(tmp, "shop")), filepath.Join(tmp, "wt"), time.Now().Add(-10 * time.Minute), false}
	store.Save(filepath.Join(d, ".agent.json"), mux.Place{Mux: "rex", Pane: "1", Cwd: tmp, Session: "s-1"})
	Do(t, x.Repo, "worktree", "add", "-q", "-b", "export", x.Wt)
	return x
}

func (x *Repo) Change(repo string, age time.Duration) {
	store.Write(filepath.Join(repo, "f"), "b\n")
	at := time.Now().Add(-age)
	os.Chtimes(filepath.Join(repo, "f"), at, at)
}

// Did writes the session record: one tool input a minute.
func (x *Repo) Did(cwd string, inputs ...map[string]string) {
	at := func(n int) string {
		return x.start.Add(time.Duration(n) * time.Minute).UTC().Format("2006-01-02T15:04:05.000Z")
	}
	text := "not json\n" + fmt.Sprintf(`{"timestamp":%q,"message":{"content":"hello"}}`, at(0)) + "\n"
	for i, input := range inputs {
		b, _ := json.Marshal(input)
		name := "Bash"
		if input["new_string"] != "" {
			name = "Edit"
		}
		text += fmt.Sprintf(`{"timestamp":%q,"cwd":%q,"message":{"content":[{"type":"tool_use","id":"t%d","name":%q,"input":%s}]}}`, at(i+1), cwd, i, name, b) + "\n"
		if x.Finished {
			text += fmt.Sprintf(`{"timestamp":%q,"cwd":%q,"message":{"content":[{"type":"tool_result","tool_use_id":"t%d"}]}}`, at(i+1), cwd, i) + "\n"
		}
	}
	log := filepath.Join(x.Tmp, "claude/projects/x/s-1.jsonl")
	os.MkdirAll(filepath.Dir(log), 0o755)
	store.Write(log, text)
}

func Bash(cmd string) map[string]string { return map[string]string{"command": cmd} }
