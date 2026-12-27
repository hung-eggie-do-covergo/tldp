package pane

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func TestTheScratchPad(t *testing.T) {
	p := testPane(t)
	look := func(w, h int) string {
		p.look()
		return p.see(t, w, h)
	}
	test.Has(t, look(60, 24), "╭─ Scratch pad ─", " s write ─╮\n╰──")
	test.HasNot(t, look(60, 12), "Scratch pad")
	p.keys("s")
	test.Has(t, strings.Join(p.Lent, " "), filepath.Join(p.D, store.Scratch))
	p.Lent = nil

	test.Equal(t, store.AddScratch(p.D, "port 8080"), nil)
	test.Equal(t, store.AddScratch(p.D, "\tsee https://example.com/a\x1b[31m\n"), nil)
	test.Equal(t, store.Read(filepath.Join(p.D, store.Scratch)), "port 8080\nsee https://example.com/a\x1b[31m\n")
	closed := look(60, 24)
	test.Has(t, closed, "s open")
	test.HasNot(t, closed, "8080")
	p.keys("s")
	test.Has(t, look(60, 24), "port 8080", "see https://example.com/a ", "e edit   s close")
	test.Has(t, look(60, 12), "port 8080")

	store.AddScratch(p.D, strings.Repeat("more\n", 40))
	test.Has(t, look(60, 24), "… 36 more")
	p.keys("s")
	test.HasNot(t, look(60, 24), "8080")
}

func TestTheScratchPadFollowsTheLook(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	p := testPane(t)
	t.Cleanup(func() { ui.Look = "plain" })
	p.Input(darkGround)
	test.Equal(t, store.AddScratch(p.D, "port 8080"), nil)
	p.look()
	p.scratch = true
	for look, want := range map[string]string{
		"glass": `▄{60}\n  Scratch pad +e edit   s close  \n  port 8080 +\n▀{60}\n`,
		"quiet": `\n  Scratch pad +e edit   s close  \n▎ port 8080\n`,
		"plain": `╭─ Scratch pad ─+ e edit   s close ─╮\n│ port 8080 +│\n╰─{58}╯\n`,
	} {
		p.Config.Set.Look = look
		p.Recolour()
		test.Matches(t, p.see(t, 60, 30), want)
	}
}
