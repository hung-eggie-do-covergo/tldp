package git

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/session"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Tree is a git worktree with changes to review.
type Tree struct {
	Path, Name, Branch string
	Files              int
	Used               float64 // when the agent last named it
}

var pathInCommand = regexp.MustCompile("[\"']([~/][^\"'$\n]*)[\"']|([~/][^\\s\"'`;&|()<>:,*?\\[\\]{}$\\\\=]*)")

var intoDir = regexp.MustCompile(`(?:^|[\s;&|(])(?:cd|git\s+-C)\s+["']?([^\s"';&|()$]+)`)

// commandPaths finds the paths a shell command names.
func commandPaths(cmd string) (found []string) {
	for at := 0; at < len(cmd); {
		m := pathInCommand.FindStringSubmatchIndex(cmd[at:])
		if m == nil {
			break
		}
		if m[2] >= 0 {
			found = append(found, cmd[at+m[2]:at+m[3]])
		} else if from := at + m[0]; from > 0 && (str.InWord(cmd[:from]) || strings.ContainsRune("$}~:", rune(cmd[from-1]))) {
			at = from + 1 // the middle of a longer word, such as a URL
			continue
		} else {
			found = append(found, cmd[at+m[4]:at+m[5]])
		}
		at += m[1]
	}
	for _, m := range intoDir.FindAllStringSubmatch(cmd, -1) {
		found = append(found, m[1])
	}
	return
}

// agentPaths gives every place that Claude Code's own record of the session names, and when the session began.
func agentPaths(id string) (map[string]float64, float64) {
	found, began := map[string]float64{}, 0.0
	if !session.ID.MatchString(id) {
		return found, began
	}
	type tool struct {
		Type  string
		Input struct {
			File     string `json:"file_path"`
			Notebook string `json:"notebook_path"`
			Command  any
		}
	}
	for _, name := range session.Files(id) {
		f, err := os.Open(name)
		if err != nil {
			continue
		}
		lines := bufio.NewReaderSize(f, 1<<20)
		for err == nil {
			var line []byte
			line, err = lines.ReadBytes('\n')
			if err != nil && err != io.EOF || began > 0 && !bytes.Contains(line, []byte(`"tool_use"`)) {
				continue
			}
			var row struct {
				Timestamp, Cwd string
				Message        struct{ Content json.RawMessage }
			}
			if json.Unmarshal(line, &row) != nil || len(row.Timestamp) < 19 {
				continue
			}
			at, bad := time.Parse("2006-01-02T15:04:05", row.Timestamp[:19])
			if bad != nil {
				continue
			}
			when := float64(at.Unix())
			if began == 0 || when < began {
				began = when
			}
			var blocks []json.RawMessage
			json.Unmarshal(row.Message.Content, &blocks)
			for _, raw := range blocks {
				var b tool
				if json.Unmarshal(raw, &b) != nil || b.Type != "tool_use" {
					continue
				}
				cwd := str.Or(row.Cwd, "/")
				paths := []string{cwd, b.Input.File, b.Input.Notebook}
				if cmd, ok := b.Input.Command.(string); ok {
					paths = append(paths, commandPaths(cmd)...)
				}
				for _, p := range paths {
					if p == "" {
						continue
					}
					if p = store.ExpandHome(p); !filepath.IsAbs(p) {
						p = filepath.Join(cwd, p)
					}
					p = filepath.Clean(p)
					found[p] = max(found[p], when)
				}
			}
		}
		f.Close()
	}
	return found, began
}

// treeOf gives the worktree a path is in, or "".
func treeOf(p string) string {
	for ; ; p = filepath.Dir(p) {
		if store.Exists(filepath.Join(p, ".git")) {
			return p
		}
		if p == filepath.Dir(p) {
			return ""
		}
	}
}

func modified(info fs.FileInfo) float64 { return float64(info.ModTime().UnixNano()) / 1e9 }

// lookAt gives a Tree, or nil when it has no changes, or none made since the agent began.
func lookAt(top string, used, began float64) *Tree {
	base := Base(top)
	lists := proc.Each([][]string{{"diff", "--name-only", "-z", base}, {"ls-files", "-o", "--exclude-standard", "-z"}}, func(a []string) string { return Run(top, a...) })
	names := []string{}
	for _, n := range strings.Split(strings.Join(lists, ""), "\x00") {
		if n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return nil
	}
	moved := func() bool {
		for _, t := range strings.Fields(Run(top, "log", "--format=%ct", base+"..HEAD")) {
			if at, err := strconv.ParseFloat(t, 64); err == nil && at >= began {
				return true
			}
		}
		for _, n := range names {
			p := filepath.Join(top, n)
			info, err := os.Lstat(p)
			if err != nil { // deleted, which changes its folder
				info, err = os.Stat(filepath.Dir(p))
			} else if info.IsDir() {
				continue
			}
			if err == nil && modified(info) >= began {
				return true
			}
		}
		return false
	}
	if began > 0 && !moved() {
		return nil
	}
	repo, branch := TreeName(top)
	return &Tree{top, repo, branch, len(names), used}
}

type DeclaredTrees struct {
	Paths []string `json:"paths"`
}

// AgentTrees gives the worktrees the agent has changed, last used first. Facts only: what it declared, or else
// what its record names and git shows as changed since it began.
func AgentTrees(d string) (trees []*Tree) {
	var declared DeclaredTrees
	store.Load(filepath.Join(d, ".trees.json"), &declared)
	paths, began := map[string]float64{}, 0.0
	for _, p := range declared.Paths {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			paths[p] = 0
		}
	}
	if at := mux.AgentAt(d); len(paths) == 0 && at != nil {
		paths, began = agentPaths(at.Session)
	}
	used, tops := map[string]float64{}, []string{}
	for p, when := range paths {
		if top := treeOf(p); top != "" {
			if _, ok := used[top]; !ok {
				tops = append(tops, top)
			}
			used[top] = max(used[top], when)
		}
	}
	for _, t := range proc.Each(tops, func(top string) *Tree { return lookAt(top, used[top], began) }) {
		if t != nil {
			trees = append(trees, t)
		}
	}
	sort.Slice(trees, func(i, j int) bool {
		if trees[i].Used != trees[j].Used {
			return trees[i].Used > trees[j].Used
		}
		return trees[i].Path < trees[j].Path
	})
	return
}
