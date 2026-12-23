package main

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// git gives a command's output, or "" if it failed. Exit code 1 is how git diff says there are differences.
func git(cwd string, args ...string) string {
	cmd := exec.Command("git", append([]string{"-C", cwd}, args...)...)
	out, err := cmd.Output()
	if err != nil && (cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1) {
		return ""
	}
	return strings.ToValidUTF8(string(out), "\uFFFD")
}

func gitLine(cwd string, args ...string) string { return strings.TrimSpace(git(cwd, args...)) }

func topOf(cwd string) string { return gitLine(cwd, "rev-parse", "--show-toplevel") }

// branchBase is the commit where this branch left the main branch.
func branchBase(cwd string) string {
	for _, main := range []string{"origin/HEAD", "main", "master"} {
		if base := gitLine(cwd, "merge-base", "HEAD", main); base != "" {
			return base
		}
	}
	return "HEAD"
}

// agentDiff gives the branch's changes since it left the main branch, uncommitted and new files included.
var agentDiff = func(cwd string, args []string) string {
	// Spelled out, because a user's git config can change the prefixes and colours we read.
	diff := func(a ...string) string {
		return git(cwd, append([]string{"-c", "core.quotePath=false", "diff", "--no-ext-diff", "--no-color", "--src-prefix=a/", "--dst-prefix=b/"}, a...)...)
	}
	if len(args) > 0 {
		return diff(args...)
	}
	added := []string{}
	for _, f := range strings.Split(git(cwd, "ls-files", "-o", "--exclude-standard", "-z"), "\x00") {
		if f != "" {
			added = append(added, f)
		}
	}
	parts := each(added, func(f string) string { return diff("--no-index", "--", "/dev/null", f) })
	return diff(branchBase(cwd)) + strings.Join(parts, "")
}

// Change is one line of a diff. Kind: file, hunk, add, del, same, info or said (a >> line).
type Change struct {
	Kind, File, Place string
	Num               int
	Text              string
	Old               int // the line's number before the change, for an unchanged line
}

var hunkLine = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func readDiff(text string) (found []*Change) {
	name, old, new, place := "", 0, 0, ""
	left, right := 0, 0 // lines the current hunk still has, so a deleted "-- x" isn't taken for a file header
	number := func(s string) int {
		if s == "" {
			return 1
		}
		n, _ := strconv.Atoi(s)
		return n
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		var hunk []string
		if strings.HasPrefix(line, "@@ -") {
			hunk = hunkLine.FindStringSubmatch(line)
		}
		c := &Change{Kind: "info", Text: line}
		switch {
		case strings.HasPrefix(line, ">>"):
			c.Kind = "said"
		case hunk != nil:
			old, new, left, right = number(hunk[1]), number(hunk[3]), number(hunk[2]), number(hunk[4])
			c.Kind, place = "hunk", name+":"+hunk[3]
		case left <= 0 && right <= 0:
			if strings.HasPrefix(line, "diff --git") {
				c.Kind = "file"
				_, name, _ = strings.Cut(line, " b/")
			} else if strings.HasPrefix(line, "+++ ") && line != "+++ /dev/null" {
				name = strings.TrimPrefix(strings.TrimPrefix(line[4:], `"`), "b/")
				name = strings.TrimSuffix(strings.TrimSuffix(name, "\t"), `"`)
			}
			place = name
		case strings.HasPrefix(line, "-"):
			c.Kind, c.Num, place = "del", old, name+":"+strconv.Itoa(old)+" (deleted line)"
			old, left = old+1, left-1
		case strings.HasPrefix(line, "+"):
			c.Kind, c.Num, place = "add", new, name+":"+strconv.Itoa(new)
			new, right = new+1, right-1
		case !strings.HasPrefix(line, `\`):
			c.Kind, c.Num, c.Old, place = "same", new, old, name+":"+strconv.Itoa(new)
			old, new, left, right = old+1, new+1, left-1, right-1
		}
		c.File, c.Place = name, place
		found = append(found, c)
	}
	return
}

// Said is a comment and the place it is about.
type Said struct{ Place, Text string }

// diffComments reads an annotated diff: >> lines belong to the diff line above them.
func diffComments(text string) (found []Said) {
	all, follows := []Said{}, false
	for _, c := range readDiff(text) {
		if c.Kind == "said" {
			text := strings.TrimSpace(c.Text[2:])
			if follows {
				all[len(all)-1].Text += " " + text
			} else {
				all = append(all, Said{c.Place, text})
			}
		}
		follows = c.Kind == "said"
	}
	for _, s := range all {
		if s.Text != "" {
			found = append(found, s)
		}
	}
	return
}

// Pair is one row of the side by side view; an unchanged line is on both sides.
type Pair struct{ Left, Right *Change }

// Line is one row of the review: a line of the diff, a pair of them, or a comment.
type Line struct {
	Change  *Change
	Pair    *Pair
	Comment *Comment
}

func single(changes []*Change) (rows []Line) {
	for _, c := range changes {
		rows = append(rows, Line{Change: c})
	}
	return
}

// paired sets each run of deletions beside the additions that follow it.
func paired(changes []*Change) (rows []Line) {
	var cut, add []*Change
	flush := func() {
		for i := 0; i < max(len(cut), len(add)); i++ {
			p := &Pair{}
			if i < len(cut) {
				p.Left = cut[i]
			}
			if i < len(add) {
				p.Right = add[i]
			}
			rows = append(rows, Line{Pair: p})
		}
		cut, add = nil, nil
	}
	for _, c := range changes {
		switch {
		case c.Kind == "add":
			add = append(add, c)
		case c.Kind == "del":
			if len(add) > 0 {
				flush()
			}
			cut = append(cut, c)
		default:
			flush()
			if c.Kind == "same" {
				rows = append(rows, Line{Pair: &Pair{c, c}})
			} else {
				rows = append(rows, Line{Change: c})
			}
		}
	}
	flush()
	return
}

// treeName gives (repository, branch): a worktree's folder is often named after its branch only.
func treeName(top string) (string, string) {
	common := or(gitLine(top, "rev-parse", "--git-common-dir"), ".git")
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
	return clean(name), clean(or(gitLine(top, "branch", "--show-current"), "no branch"))
}
