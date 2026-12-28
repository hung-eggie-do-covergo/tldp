package mux

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestTheNewRexBlockIsNotTheAnchor(t *testing.T) {
	test.Equal(t, created(`{"anchor_id":"block:agent","block_ids":["block:new"]}`, "block_ids", 0), "block:new")
	test.Equal(t, created(`{"block_ids":[]}`, "block_ids", 0), "")
	test.Equal(t, created("oops", "block_ids", 0), "")
}

func TestBeShown(t *testing.T) {
	if os.Getenv("BE_SHOWN") != "" {
		time.Sleep(time.Minute)
	}
}

func TestASessionInTheBackgroundIsWhereItIsShown(t *testing.T) {
	tmp := t.TempDir()
	for k, v := range map[string]string{"TMUX": "", "HERDR_PANE_ID": "", "REX_BLOCK": "block:other", "CLAUDE_CONFIG_DIR": tmp, "CLAUDE_JOB_DIR": tmp + "/jobs/j1"} {
		t.Setenv(k, v)
	}
	if at := Here(); at != nil { // nobody shows it, so it isn't known
		t.Fatal(at)
	}
	self, _ := os.Executable() // macOS hides the environment of its own programs, such as sleep
	shows := exec.Command(self, "-test.run=TestBeShown")
	shows.Env = []string{"BE_SHOWN=1", "REX_BLOCK=block:mine", "REX_SERVER=unix:///a%20b"}
	if err := shows.Start(); err != nil {
		t.Fatal(err)
	}
	defer shows.Process.Kill()
	os.MkdirAll(tmp+"/sessions", 0o755)
	store.Save(tmp+"/sessions/1.json", map[string]any{"pid": 1, "parkedJobId": "j2"})
	store.Save(tmp+"/sessions/2.json", map[string]any{"pid": shows.Process.Pid, "parkedJobId": "j1"})
	test.Equal(t, *Here(), Place{Mux: "rex", Pane: "block:mine", Server: "unix:///a%20b"})
}
