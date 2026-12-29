package status

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
)

// Short says whether STATUS.md may leave out what is finished. A tldp from before that takes the shorter file for an edit and
// puts it back, so not while one still runs: wait and changed can run for days.
func Short() bool {
	sure, news := filepath.Join(store.Root, ".short"), filepath.Join(store.Root, ".short-by")
	if store.Exists(sure) {
		return true
	}
	// A pane that restarts as a new version keeps its start time, so it leaves its number. Anything started later is new anyway.
	first := filepath.Join(news, "first")
	if os.MkdirAll(news, 0o755); !store.Exists(first) && store.Write(first, "") != nil {
		return false
	}
	since, err := os.Stat(first)
	lines, code := proc.Run([]string{"ps", "-U", strconv.Itoa(os.Getuid()), "-o", "pid=,etime=,comm="}, os.Environ(), 5*time.Second)
	if err != nil || code != 0 {
		return false
	}
	old := false
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) < 3 || filepath.Base(f[len(f)-1]) != "tldp" || !time.Now().Add(-ran(f[1])).Before(since.ModTime()) {
			continue
		}
		if f[0] == strconv.Itoa(os.Getpid()) {
			store.Write(filepath.Join(news, f[0]), "")
		} else if !store.Exists(filepath.Join(news, f[0])) {
			old = true
		}
	}
	if old {
		return false
	}
	os.RemoveAll(news)
	return store.Write(sure, "") == nil
}

// ran reads how long a process has run, as ps says it: [[days-]hours:]minutes:seconds.
func ran(etime string) time.Duration {
	days, clock, found := strings.Cut(etime, "-")
	if !found {
		days, clock = "0", etime
	}
	n := 0
	for _, part := range strings.Split(clock, ":") {
		m, _ := strconv.Atoi(part)
		n = n*60 + m
	}
	d, _ := strconv.Atoi(days)
	return time.Duration(d)*24*time.Hour + time.Duration(n)*time.Second
}
