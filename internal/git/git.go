// Package git finds the agent's worktrees and reads their diffs.
package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Run gives a command's output, or "" if it failed. Exit code 1 is how git diff says there are differences.
func Run(cwd string, args ...string) string {
	cmd := exec.Command("git", append([]string{"-C", cwd}, args...)...)
	out, err := cmd.Output()
	if err != nil && (cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1) {
		return ""
	}
	return strings.ToValidUTF8(string(out), "\uFFFD")
}

// fileNames runs a command that ends each name with a zero byte.
func fileNames(cwd string, args ...string) []string {
	return strings.FieldsFunc(Run(cwd, args...), func(ch rune) bool { return ch == 0 })
}

func gitLine(cwd string, args ...string) string { return strings.TrimSpace(Run(cwd, args...)) }

func Top(cwd string) string { return gitLine(cwd, "rev-parse", "--show-toplevel") }

// Base is the commit where this branch left the main branch.
func Base(cwd string) string {
	for _, main := range []string{"origin/HEAD", "main", "master"} {
		if base := gitLine(cwd, "merge-base", "HEAD", main); base != "" {
			return base
		}
	}
	return "HEAD"
}

// Content names what the work tree holds, new files included. Committing that doesn't change it. "" outside a repository.
func Content(cwd string) string {
	tmp, err := os.MkdirTemp("", "tldp")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(tmp)
	path := func(what string) string {
		return gitLine(cwd, "rev-parse", "--path-format=absolute", "--git-path", what)
	}
	index := filepath.Join(tmp, "index")
	os.WriteFile(index, []byte(store.Read(path("index"))), 0o600) // so that git reads only the files that changed
	git := func(args ...string) (string, bool) {
		cmd := exec.Command("git", append([]string{"-C", cwd, "-c", "core.fsmonitor=false"}, args...)...)
		// Its objects go to the temporary folder, not into the user's repository.
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index, "GIT_OBJECT_DIRECTORY="+tmp, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+path("objects"))
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err == nil
	}
	if _, ok := git("add", "-A", "--", Top(cwd)); !ok {
		return ""
	}
	tree, _ := git("write-tree")
	return tree
}

// AgentDiff gives the branch's changes since it left the main branch, uncommitted and new files included.
var AgentDiff = func(cwd string, args []string) string {
	// Spelled out, because a user's git config can change the prefixes and colours we read.
	diff := func(a ...string) string {
		return Run(cwd, append([]string{"-c", "core.quotePath=false", "diff", "--no-ext-diff", "--no-color", "--src-prefix=a/", "--dst-prefix=b/"}, a...)...)
	}
	if len(args) > 0 {
		return diff(args...)
	}
	parts := proc.Each(fileNames(cwd, "ls-files", "-o", "--exclude-standard", "-z"), func(f string) string { return diff("--no-index", "--", "/dev/null", f) })
	return diff(Base(cwd)) + strings.Join(parts, "")
}

// TreeName gives (repository, branch): a worktree's folder is often named after its branch only.
func TreeName(top string) (string, string) {
	common := str.Or(gitLine(top, "rev-parse", "--git-common-dir"), ".git")
	if !filepath.IsAbs(common) {
		common = filepath.Join(top, common)
	}
	if real, err := filepath.EvalSymlinks(common); err == nil {
		common = real
	}
	name := strings.TrimSuffix(filepath.Base(common), ".git")
	if filepath.Base(common) == ".git" {
		name = filepath.Base(filepath.Dir(common))
	}
	return str.Clean(name), str.Clean(str.Or(gitLine(top, "branch", "--show-current"), "no branch"))
}
