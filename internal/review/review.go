// Package review is the code review.
package review

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/config"
	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/team"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func Run(name string, args []string) {
	d, c := store.Folder(name, true), config.New("")
	how := c.Set.Review
	c.Stop()
	if _, err := exec.LookPath("tuicr"); how == "tuicr" && err != nil {
		cli.Fail("tuicr is not installed")
	}
	trees, args := treesToReview(d, args)
	top, found, done := "", []git.Said(nil), false
	for !done {
		tree := pick(d, trees)
		if tree == nil {
			return
		}
		if top = git.Top(tree.Path); top == "" {
			cli.Fail("%s is not a git repository", tree.Path)
		}
		found, done = reviewWith(how, d, top, args, len(trees) > 1)
	}
	if len(found) == 0 {
		cli.Report("")
		fmt.Println("no comments, nothing sent")
		return
	}
	heard, err := store.Deliver(d, store.UserName("human"), reviewNote(top, found))
	cli.Check(err)
	team.Tell(d, fmt.Sprintf("I sent it a review of %s, %s.", top, str.Plural(len(found), "comment")))
	if draft, ok := Drafts(d)[top]; ok && how == "builtin" { // only now that they are in the inbox
		cli.Check(saveDraft(d, top, Draft{Seen: draft.Seen}))
	}
	said := fmt.Sprintf("sent %d", len(found))
	if !heard {
		said += ", but the agent isn't listening; it reads them at its next tldp wait"
	}
	cli.Report(said)
	fmt.Println(said)
}

// treesToReview gives the folder named with --in, the worktrees the agent changed, or where it runs; and the arguments left.
func treesToReview(d string, args []string) ([]*git.Tree, []string) {
	if len(args) > 0 && args[0] == "--in" {
		if len(args) < 2 {
			cli.Fail("--in needs a folder")
		}
		return []*git.Tree{{Path: args[1]}}, args[2:]
	}
	if ui.IsTerminal(os.Stdout) {
		fmt.Println("Finding the agent's changes...")
	}
	if trees := git.AgentTrees(d); len(trees) > 0 {
		return trees, args
	}
	cwd, _ := os.Getwd()
	if at := mux.AgentAt(d); at != nil && at.Cwd != "" {
		cwd = at.Cwd
	}
	return []*git.Tree{{Path: cwd}}, args
}

// pick asks which worktree to review, if there are more. nil: none.
func pick(d string, trees []*git.Tree) *git.Tree {
	if len(trees) == 1 {
		return trees[0]
	}
	needTerminal()
	p := newPicker(d, trees)
	p.Loop()
	return p.picked
}

// reviewWith gives the comments. done=false goes back to the list of worktrees.
func reviewWith(how, d, top string, args []string, many bool) (found []git.Said, done bool) {
	switch how {
	case "editor":
		return editorReview(top, args), true
	case "tuicr":
		return tuicrReview(top, args), true
	}
	needTerminal()
	r := newReviewer(d, top, args, many)
	r.Loop()
	if r.zoomed {
		mux.Zoom(mux.Here())
	}
	return r.sent, !r.leave
}

func reviewNote(top string, found []git.Said) string {
	text := fmt.Sprintf("Review of %s, %s:", top, str.Plural(len(found), "comment"))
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

func editorReview(cwd string, args []string) []git.Said {
	diff := git.AgentDiff(cwd, args)
	if strings.TrimSpace(diff) == "" {
		cli.Fail("nothing to review in %s", cwd)
	}
	tmp, err := os.MkdirTemp("", "tldp")
	cli.Check(err)
	defer os.RemoveAll(tmp)
	f := filepath.Join(tmp, "review.diff")
	cli.Check(store.Write(f, editorHelp+diff))
	editor := str.Or(os.Getenv("VISUAL"), str.Or(os.Getenv("EDITOR"), "vi"))
	if ui.Attached("/bin/sh", "-c", editor+" "+mux.Quote(f)).Run() != nil {
		os.RemoveAll(tmp)
		cli.Fail("the editor failed, nothing sent")
	}
	return git.DiffComments(strings.ToValidUTF8(store.Read(f), "\uFFFD"))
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

func tuicrReview(cwd string, args []string) (found []git.Said) {
	key := func(c tuicrComment) string { return fmt.Sprint(c.ID, "\x00", c.Content) }
	before := map[string]bool{}
	for _, c := range tuicrComments(cwd) {
		before[key(c)] = true
	}
	if len(args) == 0 { // the same changes the editor would show
		if base := git.Base(cwd); git.Run(cwd, "rev-list", base+"..HEAD") != "" {
			args = []string{"-r", base + "..HEAD"}
		}
		args = append(args, "-w")
	}
	cmd := ui.Attached("tuicr", args...)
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
		found = append(found, git.Said{c.Location, c.Content})
	}
	return
}

func needTerminal() {
	if !ui.IsTerminal(os.Stdin) || !ui.IsTerminal(os.Stdout) {
		cli.Fail("this needs a terminal")
	}
}
