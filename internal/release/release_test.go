package release

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestNumbers(t *testing.T) {
	test.Equal(t, Number("v0.4.10-3-g1a2b3c-dirty"), []int{0, 4, 10})
	for _, v := range []string{"dev", "1a2b3c4", ""} {
		test.Equal(t, Number(v) == nil, true)
	}
}

func TestAskingOnceADay(t *testing.T) {
	dir := t.TempDir()
	test.Swap(t, &store.Root, dir)
	test.Swap(t, &Version, "v0.9.0")
	os.WriteFile(filepath.Join(dir, "curl"), []byte("#!/bin/sh\necho asked >> "+dir+"/log\necho https://x.y/tag/v0.10.0\n"), 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	asked := func() int { return len(store.Read(filepath.Join(dir, "log"))) / len("asked\n") }
	test.Equal(t, []string{News(), News()}, []string{"v0.10.0", "v0.10.0"})
	test.Equal(t, asked(), 1)
	old := time.Now().Add(-25 * time.Hour)
	os.Chtimes(filepath.Join(dir, ".latest"), old, old)
	News()
	test.Equal(t, asked(), 2)
	Version = "v0.10.0-1-gabc"
	test.Equal(t, News(), "")
	Version = "dev"
	test.Equal(t, News(), "")
}
