package checks

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
)

func brokenFile(d string) string { return filepath.Join(d, ".broken.json") }

// Publish says which checks are broken, for whoever looks at this agent from elsewhere.
func Publish(d string, entries []*Entry) {
	broken := []string{}
	for _, e := range entries {
		if e.Bad() && MemberOf(e.Cmd) == "" {
			broken = append(broken, e.Label)
		}
	}
	slices.Sort(broken)
	store.Save(brokenFile(d), broken)
}

// Broken gives them, unless nobody has looked for three minutes.
func Broken(d string) (labels []string) {
	if info, err := os.Stat(brokenFile(d)); err == nil && time.Since(info.ModTime()) < 3*time.Minute {
		store.Load(brokenFile(d), &labels)
	}
	return
}
