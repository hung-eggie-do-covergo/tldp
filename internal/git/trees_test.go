package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/git/gittest"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func found(x *gittest.Repo) string {
	out := []string{}
	for _, t := range AgentTrees(x.D) {
		out = append(out, fmt.Sprintf("%s:%s:%s:%d", filepath.Base(t.Path), t.Name, t.Branch, t.Files))
	}
	return strings.Join(out, " ")
}

func TestEveryWayToNameAWorktree(t *testing.T) {
	x := gittest.New(t)
	x.Change(x.Wt, 0)
	for _, input := range []map[string]string{{"file_path": x.Wt + "/f"}, gittest.Bash("cd " + x.Wt + " && make"), gittest.Bash("git -C wt status"), gittest.Bash("W=" + x.Wt + "; sed -i s/a/b/ $W/f"), gittest.Bash(`cat "` + x.Wt + `/f"`)} {
		x.Did(x.Tmp, input)
		test.Equal(t, found(x), "wt:shop:export:1")
	}
	x.Did(x.Wt, gittest.Bash("ls"))
	test.Equal(t, found(x), "wt:shop:export:1")
}

func TestOnlyChangesMadeSinceTheAgentBegan(t *testing.T) {
	x := gittest.New(t)
	old, unchanged := gittest.Make(t, filepath.Join(x.Tmp, "old")), gittest.Make(t, filepath.Join(x.Tmp, "clean"))
	x.Change(x.Wt, 0)
	x.Change(old, time.Hour)
	x.Change(gittest.Make(t, filepath.Join(x.Tmp, "unnamed")), 0)
	x.Did(x.Tmp, gittest.Bash(fmt.Sprintf("cd %s; cd %s; cd %s; curl https://example.com/a; sed 's/x/y/' /nope", old, unchanged, x.Wt)))
	test.Equal(t, found(x), "wt:shop:export:1")
	os.Remove(filepath.Join(old, "f")) // deleting counts as a change too
	test.Has(t, found(x), "wt:shop", "old:old")
}

func TestSomeoneElsesChangesAreNotListed(t *testing.T) {
	x := gittest.New(t)
	x.Finished = true
	x.Change(x.Wt, 0) // long after the command that named it
	x.Did(x.Tmp, gittest.Bash("ls "+x.Wt))
	test.Equal(t, found(x), "")
	x.Change(x.Wt, 9*time.Minute) // while that command ran
	test.Equal(t, found(x), "wt:shop:export:1")
	x.Change(x.Wt, 0)
	x.Did(x.Tmp, map[string]string{"file_path": x.Wt + "/f", "new_string": "b"}) // its own edit, changed again since
	test.Equal(t, found(x), "wt:shop:export:1")
	x.Did(x.Wt, gittest.Bash("make")) // it works from there
	test.Equal(t, found(x), "wt:shop:export:1")
}

func TestLastUsedFirst(t *testing.T) {
	x := gittest.New(t)
	x.Change(x.Wt, 0)
	x.Change(x.Repo, 0)
	x.Did(x.Tmp, gittest.Bash("cd "+x.Repo), gittest.Bash("cd "+x.Wt))
	for i := 0; i < 3; i++ {
		test.Equal(t, found(x), "wt:shop:export:1 shop:shop:main:1")
	}
	x.Did(x.Tmp, gittest.Bash("cd "+x.Wt), gittest.Bash("cd "+x.Repo))
	test.Equal(t, found(x), "shop:shop:main:1 wt:shop:export:1")
}

func TestDeclaredWinsAndNoRecordFindsNothing(t *testing.T) {
	x := gittest.New(t)
	x.Change(x.Wt, 3*time.Hour)
	x.Change(x.Repo, 0)
	x.Did(x.Tmp, gittest.Bash("cd "+x.Repo))
	store.Save(filepath.Join(x.D, ".trees.json"), DeclaredTrees{[]string{x.Wt}})
	test.Equal(t, found(x), "wt:shop:export:1")
	os.Remove(filepath.Join(x.D, ".trees.json"))
	for _, session := range []string{"", "../s-1", "other"} {
		store.Save(filepath.Join(x.D, ".agent.json"), mux.Place{Mux: "rex", Pane: "1", Session: session})
		test.Equal(t, found(x), "")
	}
}

func TestPathsInACommand(t *testing.T) {
	test.Equal(t, commandPaths(`cd /a/b && cat "/c d/e" ~/f https://x.y/z x/y W=/q; git -C ../g log`), []string{"/a/b", "/c d/e", "~/f", "/q", "/a/b", "../g"})
}
