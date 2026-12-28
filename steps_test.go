package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/git/gittest"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// keptPane is a new one, whose list tldp keeps from the start.
func keptPane(t *testing.T) *tool {
	x := newTool(t)
	x.run("init", "k", "Title")
	x.d = filepath.Join(x.tmp, "root", "k")
	x.set("TLDP_FROM", "k")
	return x
}

func (x *tool) plan(doc string) string {
	x.Helper()
	p := exec.Command(filepath.Join(x.tmp, "tldp"), "plan", "k")
	p.Env = append(os.Environ(), x.env...)
	in, _ := p.StdinPipe()
	go func() { in.Write([]byte(doc)); in.Close() }()
	out, _ := p.CombinedOutput()
	return string(out)
}

func TestTheAgentsWordIsNotDone(t *testing.T) {
	x := keptPane(t)
	test.Equal(t, x.plan("# Cards\nSave cards.\n\n## Build\n- [ ] write it\n- [x] tests pass ^tests (approved)\n- [ ] pick a picture (you)\n"),
		"^s1 write it\n^s2 pick a picture\n") // the agent wrote the third itself
	test.Equal(t, x.doc(), "# Cards\nSave cards.\n\n## Build\n- [ ] write it ^s1\n- [?] tests pass ^tests\n- [ ] pick a picture ^s2 (you)\n")
	x.run("prove", "k", "tests", "test -f "+x.tmp+"/ok")
	test.Has(t, x.doc(), "- [ ] tests pass ^tests\n")
	x.run("step", "k", "start", "s1")
	test.Has(t, x.doc(), "- [~] write it ^s1\n")
	test.Equal(t, x.run("done", "k", "Write"), "")
	test.Has(t, x.run("done", "k", "s2"), "only they can tick it")
	test.Has(t, x.run("done", "k", "tests"), "stays open")
	store.Write(x.tmp+"/ok", "")
	test.Equal(t, x.run("done", "k", "tests"), "")
	test.Has(t, x.doc(), "- [?] write it ^s1\n- [x] tests pass ^tests\n")
	test.Has(t, x.run("render", "k"), "1/3 ◇ 1 said done", "◇ write it", "✓ tests pass · proved")

	// a new plan keeps what was earned, and can't add to it
	test.Equal(t, x.plan("# Cards\n## Build\n- [x] write it well ^s1\n- [x] tests pass ^tests\n- [x] pick a picture ^s2\n"), "")
	test.Has(t, x.doc(), "- [?] write it well ^s1\n- [x] tests pass ^tests\n- [ ] pick a picture ^s2 (you)\n")
	test.Has(t, x.plan("# Cards\n## Build\n- [x] all tests pass ^tests\n"), "left out: write it well")
	test.Has(t, x.doc(), "- [ ] all tests pass ^tests\n")
	test.Has(t, x.plan("nothing"), "there are no steps in it")
	test.Has(t, x.plan("- [ ] a ^a\n- [ ] b ^a\n"), "two steps end in ^a")
}

func TestAddingSteps(t *testing.T) {
	x := keptPane(t)
	test.Equal(t, x.run("step", "k", "add", "build it", "--section", "Build"), "^s1\n")
	test.Has(t, x.run("step", "k", "add", "tests pass (approved)", "--section", "Build", "--proof", "true"), "^s2\n")
	test.Has(t, x.run("step", "k", "add", "look", "--you", "--open", x.tmp+"/nope"), "there is no file")
	store.Write(x.tmp+"/a b.png", "")
	x.run("step", "k", "add", "look", "--you", "--open", x.tmp+"/a b.png", "--section", "Waiting on")
	x.run("step", "k", "add", "lint", "--after", "^s1")
	test.Has(t, x.run("step", "k", "add", "merged", "--check", "pr", "merged"), "has no check 'pr'")
	test.Has(t, x.doc(), "## Build\n- [ ] build it ^s1\n- [ ] lint ^s4\n- [ ] tests pass ^s2\n\n## Waiting on\n- [ ] look [a b.png]("+x.tmp+"/a b.png) ^s3 (you)\n")
	test.Equal(t, status.Proofs(x.d)["s2"].Cmd, "true")
	test.Equal(t, store.HasUnread(x.d), false) // it did this itself

	x.set("TLDP_FROM", "lead")
	x.run("step", "k", "remove", "s4")
	test.HasNot(t, x.doc(), "lint")
	test.Has(t, x.run("inbox", "k"), `I removed "lint" (Build)`)
	x.run("step", "k", "add", "docs", "--after", "s1")
	test.Has(t, x.doc(), "- [ ] docs ^s5\n") // an id is never used twice
}

func TestAnEditOfTheFileIsPutBack(t *testing.T) {
	x := keptPane(t)
	x.plan("# T\n- [ ] a\n")
	was := x.doc()
	store.Replace(filepath.Join(x.d, "STATUS.md"), "# T\n- [x] a\n- [ ] b\n")
	test.Has(t, x.run("wait", "k"), "I put it back", "tldp plan k < "+x.d+"/STATUS.edited.md", "tldp done k ID")
	test.Equal(t, x.doc(), was)
	x.plan(store.Read(x.d + "/STATUS.edited.md"))
	test.Has(t, x.doc(), "- [?] a ^s1\n- [ ] b ^s2\n")
}

func TestConvertingAList(t *testing.T) {
	x := newTool(t)
	old := "# T\n- [ ] tests pass ^tests\n- [x] wrote it\n- [x] looked (you)\n- set the picture (you: yes)\n\n## Waiting on\n- a review\n"
	x.steps(old)
	x.run("prove", "p", "tests", "true")
	x.run("done", "p", "tests")
	test.Has(t, x.run("step", "p", "start", "tests"), "tldp convert p")
	test.Has(t, x.run("convert", "p"), "1 of its finished steps have no proof", "isn't listening")
	test.Has(t, x.run("inbox", "p"), "Don't edit STATUS.md any more", "tldp done p ID")
	test.Equal(t, x.doc(), "# T\n- [x] tests pass ^tests\n- [?] wrote it ^s1\n- [x] looked ^s2 (you)\n- [ ] set the picture (yes) ^s3 (you)\n\n## Waiting on\n- a review\n")
	test.HasNot(t, x.run("render", "p"), "said 0s ago")
	test.Has(t, store.Read(x.d+"/STATUS.old.md"), "- [x] wrote it\n")
	test.Has(t, x.run("convert", "p"), "keeps the list of p already")
}

func TestAProofSaysWhenTheCodeChangedSince(t *testing.T) {
	x := keptPane(t)
	repo := t.TempDir()
	gittest.Make(t, repo)
	store.Write(repo+"/a", "1")
	x.plan("# T\n- [ ] tests pass ^tests\n")
	x.end(x.startIn(repo, "prove", "k", "tests", "true"))
	x.run("done", "k", "tests")
	proved := regexp.MustCompile(`tests pass · proved \S+ ago\n`)
	gittest.Do(t, repo, "add", "a")
	gittest.Do(t, repo, "commit", "-qm", "a") // the same code, now committed
	if seen := x.run("render", "k"); !proved.MatchString(seen) {
		t.Fatal(seen)
	}
	store.Write(repo+"/b", "")
	test.Has(t, x.run("render", "k"), "ago, code changed since")
}
