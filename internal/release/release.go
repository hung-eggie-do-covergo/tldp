// Package release knows which version this is, and whether there is a newer one.
package release

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
)

var Version = "dev" // main sets it

const page = "https://github.com/hung-eggie-do-covergo/tldp/releases/latest" // leads to the page of that release

var pattern = regexp.MustCompile(`v(\d+)\.(\d+)\.(\d+)`)

// Number reads a version such as v0.4.0, or v0.4.0-3-g1a2b3c for a build made after it. nil: it isn't one.
func Number(version string) (parts []int) {
	m := pattern.FindStringSubmatch(version)
	for _, s := range m[min(1, len(m)):] {
		n, _ := strconv.Atoi(s)
		parts = append(parts, n)
	}
	return
}

// Newer says whether a release is newer than this build. A build without a version can't tell.
func Newer(than string) bool {
	mine := Number(Version)
	return mine != nil && slices.Compare(Number(than), mine) > 0
}

// Latest asks GitHub for the newest release, or gives "".
func Latest() string {
	out, code := proc.Run([]string{"curl", "-fsSLI", "--max-time", "20", "-o", os.DevNull, "-w", "%{url_effective}", page}, os.Environ(), 25*time.Second)
	if code != 0 {
		return ""
	}
	return pattern.FindString(strings.Join(out, ""))
}

// News gives a newer release, or "". It asks once a day, for all panes together.
func News() string {
	if Number(Version) == nil {
		return ""
	}
	f := filepath.Join(store.Root, ".latest")
	known := strings.TrimSpace(store.Read(f))
	if info, err := os.Stat(f); err != nil || time.Since(info.ModTime()) > 24*time.Hour {
		store.Write(f, known) // first, so the other panes don't ask as well
		if found := Latest(); found != "" {
			known = found
			store.Write(f, known)
		}
	}
	if Newer(known) {
		return known
	}
	return ""
}
