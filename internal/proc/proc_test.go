package proc

import (
	"os"
	"testing"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestAHangingCheckIsStopped(t *testing.T) {
	began := time.Now()
	out, code := Run([]string{"/bin/sh", "-c", "sleep 30 & sleep 30"}, os.Environ(), 300*time.Millisecond)
	test.Equal(t, []any{out, code}, []any{[]string{"timed out"}, 1})
	test.Equal(t, time.Since(began) < 5*time.Second, true)
}
