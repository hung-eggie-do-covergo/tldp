package pane

import (
	"os"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

var opened []string

func TestMain(m *testing.M) {
	test.CleanEnv()
	// never the real terminal or browser
	mux.Zoom = func(*mux.Place) bool { return true }
	mux.ReadAsk = func(*mux.Place) *mux.Ask { return nil }
	mux.Press = func(*mux.Place, string) bool { return false }
	mux.TypeIn = func(*mux.Place, string, string) (string, bool) { return "", true }
	ui.Browse = func(url string) error { opened = append(opened, url); return nil }
	os.Exit(m.Run())
}
