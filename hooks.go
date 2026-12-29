package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
)

// What Claude Code runs for tldp: an agent that forgot its pane or its listener is told at the next chance.
var claudeHooks = []struct{ event, matcher, command string }{
	{"SessionStart", "resume|clear|compact", "tldp recall"},
	{"UserPromptSubmit", "", "tldp inbox"},
}

// hooks adds those to Claude Code's settings, or takes only those out, and leaves the rest of the file as it is.
func hooks(args []string) {
	remove := slices.Equal(args, []string{"--remove"})
	if len(args) > 0 && !remove {
		usage("hooks")
	}
	file, all := filepath.Join(store.ClaudeDir(), "settings.json"), map[string]any{}
	if text := store.Read(file); strings.TrimSpace(text) != "" {
		if err := json.Unmarshal([]byte(text), &all); err != nil {
			cli.Fail("%s isn't valid JSON (%v): nothing changed", file, err)
		}
	}
	events, _ := all["hooks"].(map[string]any)
	if events == nil {
		events = map[string]any{}
	}
	changed := false
	for _, h := range claudeHooks {
		groups, _ := events[h.event].([]any)
		kept, has := []any{}, false
		for _, g := range groups { // a group can hold other people's commands beside ours
			group, _ := g.(map[string]any)
			list, _ := group["hooks"].([]any)
			rest := slices.DeleteFunc(slices.Clone(list), func(c any) bool { return strings.Contains(fmt.Sprint(c), h.command) })
			if has = has || len(rest) < len(list); len(rest) == len(list) {
				kept = append(kept, g)
			} else if len(rest) > 0 {
				group["hooks"] = rest
				kept = append(kept, group)
			}
		}
		if has != remove {
			continue
		}
		if changed = true; !remove {
			group := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": h.command}}}
			if h.matcher != "" {
				group["matcher"] = h.matcher
			}
			kept = append(kept, group)
		}
		if events[h.event] = kept; len(kept) == 0 {
			delete(events, h.event)
		}
	}
	if !changed {
		return
	}
	if all["hooks"] = events; len(events) == 0 {
		delete(all, "hooks")
	}
	var text bytes.Buffer
	to := json.NewEncoder(&text)
	to.SetEscapeHTML(false)
	to.SetIndent("", "  ")
	cli.Check(to.Encode(all))
	mode := os.FileMode(0o600) // it can hold secrets, so a new one is as closed as the old
	if was, err := os.Stat(file); err == nil {
		mode = was.Mode().Perm()
	}
	cli.Check(os.WriteFile(file+".new", text.Bytes(), mode))
	cli.Check(os.Rename(file+".new", file))
}
