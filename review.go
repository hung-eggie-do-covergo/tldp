package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func review(name string, args []string) {
	d, c := folder(name, true), newConfig("")
	how := c.Set.Review
	c.stop()
	if _, err := exec.LookPath("tuicr"); how == "tuicr" && err != nil {
		fail("tuicr is not installed")
	}
	trees, args := treesToReview(d, args)
	top, found, done := "", []Said(nil), false
	for !done {
		tree := pick(d, trees)
		if tree == nil {
			return
		}
		if top = topOf(tree.Path); top == "" {
			fail("%s is not a git repository", tree.Path)
		}
		found, done = reviewWith(how, d, top, args, len(trees) > 1)
	}
	if len(found) == 0 {
		report("")
		fmt.Println("no comments, nothing sent")
		return
	}
	heard, err := deliver(d, userName("human"), reviewNote(top, found))
	check(err)
	if draft, ok := drafts(d)[top]; ok && how == "builtin" { // only now that they are in the inbox
		check(saveDraft(d, top, Draft{Seen: draft.Seen}))
	}
	said := fmt.Sprintf("sent %d", len(found))
	if !heard {
		said += ", but the agent isn't listening; it reads them at its next tldp wait"
	}
	report(said)
	fmt.Println(said)
}

// treesToReview gives the folder named with --in, the worktrees the agent changed, or where it runs; and the arguments left.
func treesToReview(d string, args []string) ([]*Tree, []string) {
	if len(args) > 0 && args[0] == "--in" {
		if len(args) < 2 {
			fail("--in needs a folder")
		}
		return []*Tree{{Path: args[1]}}, args[2:]
	}
	if isTerminal(os.Stdout) {
		fmt.Println("Finding the agent's changes...")
	}
	if trees := agentTrees(d); len(trees) > 0 {
		return trees, args
	}
	cwd, _ := os.Getwd()
	if at := agentAt(d); at != nil && at.Cwd != "" {
		cwd = at.Cwd
	}
	return []*Tree{{Path: cwd}}, args
}

// pick asks which worktree to review, if there are more. nil: none.
func pick(d string, trees []*Tree) *Tree {
	if len(trees) == 1 {
		return trees[0]
	}
	needTerminal()
	p := newPicker(d, trees)
	p.loop()
	return p.picked
}

// reviewWith gives the comments. done=false goes back to the list of worktrees.
func reviewWith(how, d, top string, args []string, many bool) (found []Said, done bool) {
	switch how {
	case "editor":
		return editorReview(top, args), true
	case "tuicr":
		return tuicrReview(top, args), true
	}
	needTerminal()
	r := newReviewer(d, top, args, many)
	r.loop()
	if r.zoomed {
		zoom(here())
	}
	return r.sent, !r.leave
}

func reviewNote(top string, found []Said) string {
	text := fmt.Sprintf("Review of %s, %s:", top, plural(len(found), "comment"))
	for _, s := range found {
		text += "\n"
		if s.Place != "" {
			text += s.Place + ": "
		}
		text += s.Text
	}
	return text
}

const editorHelp = "# Type a comment under any line, starting with >>. Save and quit to send them; no comments sends nothing.\n"

func editorReview(cwd string, args []string) []Said {
	diff := agentDiff(cwd, args)
	if strings.TrimSpace(diff) == "" {
		fail("nothing to review in %s", cwd)
	}
	tmp, err := os.MkdirTemp("", "tldp")
	check(err)
	defer os.RemoveAll(tmp)
	f := filepath.Join(tmp, "review.diff")
	check(write(f, editorHelp+diff))
	editor := or(os.Getenv("VISUAL"), or(os.Getenv("EDITOR"), "vi"))
	if attached("/bin/sh", "-c", editor+" "+quote(f)).Run() != nil {
		os.RemoveAll(tmp)
		fail("the editor failed, nothing sent")
	}
	return diffComments(strings.ToValidUTF8(read(f), "\uFFFD"))
}

func attached(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd
}

type tuicrComment struct {
	ID       any
	Content  string
	Location string
	Side     string
	Type     string `json:"comment_type"`
}

func tuicrComments(cwd string) (found []tuicrComment) {
	ask := func(into any, args ...string) {
		out, _ := exec.Command("tuicr", append(append([]string{"review"}, args...), "--repo", cwd)...).Output()
		json.Unmarshal(out, into)
	}
	var sessions []struct {
		Slug  string
		Count int `json:"comment_count"`
	}
	ask(&sessions, "list")
	for _, s := range sessions {
		if s.Count > 0 {
			var all []tuicrComment
			ask(&all, "comments", "--session", s.Slug)
			found = append(found, all...)
		}
	}
	return
}

func tuicrReview(cwd string, args []string) (found []Said) {
	key := func(c tuicrComment) string { return fmt.Sprint(c.ID, "\x00", c.Content) }
	before := map[string]bool{}
	for _, c := range tuicrComments(cwd) {
		before[key(c)] = true
	}
	if len(args) == 0 { // the same changes the editor would show
		if base := branchBase(cwd); git(cwd, "rev-list", base+"..HEAD") != "" {
			args = []string{"-r", base + "..HEAD"}
		}
		args = append(args, "-w")
	}
	cmd := attached("tuicr", args...)
	cmd.Dir = cwd
	cmd.Run()
	for _, c := range tuicrComments(cwd) {
		if before[key(c)] {
			continue
		}
		if c.Side == "old" {
			c.Location += " (deleted line)"
		}
		if c.Type != "" && c.Type != "none" {
			c.Content = "[" + c.Type + "] " + c.Content
		}
		found = append(found, Said{c.Location, c.Content})
	}
	return
}

func needTerminal() {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		fail("this needs a terminal")
	}
}
