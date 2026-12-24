package store

import (
	"path/filepath"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestANoteThatWokeTheAgentSaysSo(t *testing.T) {
	d := t.TempDir()
	lock, _ := Hold(filepath.Join(d, ".wait.lock"))
	heard, err := Deliver(d, "a", "hi")
	test.Equal(t, []any{heard, err}, []any{true, nil})
	lock.Close() // it woke, and listens no more
	heard, _ = Deliver(d, "a", "hi")
	test.Equal(t, heard, false)
}
