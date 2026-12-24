package git

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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

// use is what the agent's record says about a place.
type use struct {
	last float64
	sure bool   // it edited a file there, or worked from there
	runs []*run // the tool calls that named it
}

// run is how long a tool call took. It has no end until its result is in, nor in the background.
type run struct{ from, to float64 }

func (u *use) add(o *use) {
	u.last, u.sure, u.runs = max(u.last, o.last), u.sure || o.sure, append(u.runs, o.runs...)
}

// explains says whether the agent can have made a change at that time.
func (u *use) explains(at float64) bool {
	return u.sure || slices.ContainsFunc(u.runs, func(r *run) bool { return at >= r.from && at <= r.to })
}

var editors = []string{"Edit", "MultiEdit", "Write", "NotebookEdit"}

// agentPaths gives every place that Claude Code's own record of the session names, and when the session began.
func agentPaths(id string) (map[string]*use, float64) {
	found, began := map[string]*use{}, 0.0
	if !session.ID.MatchString(id) {
		return found, began
	}
	type tool struct {
		Type, Name, ID string
		Answers        string `json:"tool_use_id"`
		Input          struct {
			File     string `json:"file_path"`
			Notebook string `json:"notebook_path"`
			Command  any
			Behind   any `json:"run_in_background"`
		}
	}
	for _, name := range session.Files(id) {
		f, err := os.Open(name)
		if err != nil {
			continue
		}
		waiting := map[string]*run{}
		lines := bufio.NewReaderSize(f, 1<<20)
		for err == nil {
			var line []byte
			line, err = lines.ReadBytes('\n')
			if err != nil && err != io.EOF || began > 0 && !bytes.Contains(line, []byte(`"tool_use"`)) && !bytes.Contains(line, []byte(`"tool_result"`)) {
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
				if json.Unmarshal(raw, &b) != nil {
					continue
				}
				if r := waiting[b.Answers]; b.Type == "tool_result" && r != nil {
					r.to = when + 2 // both times are cut to whole seconds
				}
				if b.Type != "tool_use" {
					continue
				}
				took := &run{when, math.Inf(1)}
				if b.Input.Behind != true {
					waiting[b.ID] = took
				}
				cwd := str.Or(row.Cwd, "/")
				paths := []string{cwd, b.Input.File, b.Input.Notebook}
				if cmd, ok := b.Input.Command.(string); ok {
					paths = append(paths, commandPaths(cmd)...)
				}
				for i, p := range paths {
					if p == "" {
						continue
					}
					if p = store.ExpandHome(p); !filepath.IsAbs(p) {
						p = filepath.Join(cwd, p)
					}
					p = filepath.Clean(p)
					if found[p] == nil {
						found[p] = &use{}
					}
					found[p].add(&use{when, i == 0 || i < 3 && slices.Contains(editors, b.Name), []*run{took}})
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

// lookAt gives a Tree, or nil when it has no changes, or none the agent can have made since it began.
func lookAt(top string, u *use, began float64) *Tree {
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
			if at, err := strconv.ParseFloat(t, 64); err == nil && at >= began && u.explains(at) {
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
			if err == nil && modified(info) >= began && u.explains(modified(info)) {
				return true
			}
		}
		return false
	}
	if began > 0 && !moved() {
		return nil
	}
	repo, branch := TreeName(top)
	return &Tree{top, repo, branch, len(names), u.last}
}

type DeclaredTrees struct {
	Paths []string `json:"paths"`
}

// AgentTrees gives the worktrees the agent has changed, last used first. Facts only: what it declared, or else
// what its record names and git shows as changed while it was at work there.
func AgentTrees(d string) (trees []*Tree) {
	var declared DeclaredTrees
	store.Load(filepath.Join(d, ".trees.json"), &declared)
	paths, began := map[string]*use{}, 0.0
	for _, p := range declared.Paths {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			paths[p] = &use{sure: true}
		}
	}
	if at := mux.AgentAt(d); len(paths) == 0 && at != nil {
		paths, began = agentPaths(at.Session)
	}
	used, tops := map[string]*use{}, []string{}
	for p, when := range paths {
		if top := treeOf(p); top != "" {
			if _, ok := used[top]; !ok {
				tops, used[top] = append(tops, top), &use{}
			}
			used[top].add(when)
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
