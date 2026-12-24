package git

import (
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// --- diffs

const annotated = `# help
>> all of it
diff --git a/a b.py b/a b.py
--- a/a b.py
+++ b/a b.py
@@ -10,3 +10,3 @@ def f():
 x
--- y
>> why drop this?
+++ z
>> rename
>> this too
 w
\ No newline at end of file
>>
diff --git a/new.py b/new.py
new file mode 100644
--- /dev/null
+++ b/new.py
@@ -0,0 +1 @@
+hello
>> hi
`

func TestCommentsFindTheirLine(t *testing.T) {
	test.Equal(t, DiffComments(annotated), []Said{{"", "all of it"}, {"a b.py:11 (deleted line)", "why drop this?"}, {"a b.py:11", "rename this too"}, {"new.py:1", "hi"}})
}
