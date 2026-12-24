package str

import (
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestEscapeCodesAreDropped(t *testing.T) {
	test.Equal(t, Clean("\033]52;c;ZXZpbA==\007a\033[31mb\033[0m\033c\r"), "abc")
	test.Equal(t, Clean("a\xffb\tc"), "a\uFFFDb c")
}

func TestFoldAndChunks(t *testing.T) {
	test.Equal(t, Fold("one two  three", 7), []string{"one two", "three"})
	test.Equal(t, Fold("ab "+strings.Repeat("x", 12), 6), []string{"ab xxx", "xxxxxx", "xxx"})
	test.Equal(t, Chunks("abcdef", 3), []string{"abc", "def", ""})
}
