package pane

import (
	"os"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/browser"
	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/store/storetest"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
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
	browser.Socket = func() string { return "/nonexistent" }
	browser.Run = func(string, string) error { return nil }
	browser.Answer = func(string, bool) error { return nil }
	background = func(do func()) { do() }
	os.Exit(m.Run())
}

func testPane(t *testing.T) *Pane {
	storetest.Folder(t)
	t.Cleanup(func() { ui.BuiltinThemes().Use("terminal", true) })
	return New("p")
}

func (p *Pane) see(t *testing.T, w, h int, status ...string) string {
	t.Helper()
	if status == nil {
		status = []string{"# T", "[ ] a"}
	}
	lines := p.draw(status, w, h, 0)
	test.Equal(t, len(lines), h)
	for _, l := range lines {
		if str.Size(test.Strip(l)) > w {
			t.Fatalf("wider than %d: %q", w, test.Strip(l))
		}
	}
	return test.StripAll(lines)
}

func (p *Pane) keys(keys ...string) {
	for _, k := range keys {
		p.Input(k)
	}
}

func entry(label, cmd, val string) *checks.Entry {
	return &checks.Entry{Label: label, Cmd: cmd, Val: &val}
}
