package main

import (
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/config"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

func TestTheReferenceIsComplete(t *testing.T) {
	doc := store.Read("docs/reference.md")
	part := func(heading string) string {
		_, rest, _ := strings.Cut(doc, "\n## "+heading+"\n")
		text, _, _ := strings.Cut(rest, "\n## ")
		return text
	}
	has := func(where, what string) {
		if !strings.Contains(part(where), what) {
			t.Errorf("docs/reference.md, %s: no %s", where, what)
		}
	}
	for cmd := range alone {
		if !strings.HasSuffix(cmd, "-state") { // these are run by checks, not by people
			has("Commands", "`tldp "+cmd)
		}
	}
	for cmd := range onPane {
		has("Commands", "`tldp "+cmd+" ")
	}
	for _, a := range ui.Actions {
		has("Keys in the pane", "`"+a.Name+"`")
	}
	for _, k := range ui.DefaultKeys {
		if !strings.HasPrefix(k[1], "tab_") {
			has("Keys in the pane", "`"+k[0]+"`")
			has("Keys in the pane", "`"+k[1]+"`")
		}
	}
	for _, s := range config.SettingNames {
		has("init.lua", "| `"+s+"` |")
	}
}
