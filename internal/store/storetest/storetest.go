// Package storetest makes throwaway panes for tests.
package storetest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// Folder makes a throwaway root with one pane's folder in it, and gives that folder.
func Folder(t *testing.T) string {
	test.Swap(t, &store.Root, t.TempDir())
	d := filepath.Join(store.Root, "p")
	os.Mkdir(d, 0o755)
	store.Write(filepath.Join(d, "STATUS.md"), "# T\n")
	return d
}
