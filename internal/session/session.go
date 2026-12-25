// Package session reads what the agent planned from Claude Code's own record.
package session

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

var ID = regexp.MustCompile(`^[\w-]+$`)

func Files(session string) (files []string) {
	base := str.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(store.Home(), ".claude"))
	projects := filepath.Join(base, "projects", "*")
	files, _ = filepath.Glob(filepath.Join(projects, session+".jsonl"))
	folders, _ := filepath.Glob(filepath.Join(projects, session, "subagents"))
	for _, d := range folders {
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.HasSuffix(p, ".jsonl") {
				files = append(files, p)
			}
			return nil
		})
	}
	return
}
