package review

import (
	"os"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestMain(m *testing.M) {
	test.CleanEnv()
	mux.Zoom = func(*mux.Place) bool { return true } // never the real terminal
	os.Exit(m.Run())
}
