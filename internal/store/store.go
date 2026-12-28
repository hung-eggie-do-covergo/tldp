// Package store keeps each pane's folder: its files, notes and locks.
package store

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Each pane is a folder; these are its files.
var Root = func() string {
	if at := os.Getenv("TLDP_HOME"); at != "" {
		return ExpandHome(at)
	}
	return filepath.Join(Home(), ".agent_scratchpad")
}()

// ClaudeDir is where Claude Code keeps its records.
func ClaudeDir() string {
	return str.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(Home(), ".claude"))
}

func Dir(name string) string { return filepath.Join(Root, name) }

// Panes gives every pane's folder, sorted. Other tools may keep a STATUS.md here as well; only ours has an inbox.
func Panes() (all []string) {
	found, _ := filepath.Glob(filepath.Join(Root, "*", "INBOX.md"))
	for _, p := range found {
		if d := filepath.Dir(p); Exists(filepath.Join(d, "STATUS.md")) {
			all = append(all, d)
		}
	}
	return
}

func Folder(name string, must bool) string {
	if strings.Contains(name, "/") || name == "" || name == "." || name == ".." {
		cli.Fail("bad pane name '%s'", name)
	}
	d := Dir(name)
	if must && !Exists(filepath.Join(d, "STATUS.md")) {
		cli.Fail("no pane '%s': run tldp init %s", name, name)
	}
	return d
}

// Unread gives the inbox's size and how much of it was read. The mark is a byte offset that wait advances.
func Unread(d string) (size, seen int64) {
	if info, err := os.Stat(filepath.Join(d, "INBOX.md")); err == nil {
		size = info.Size()
	}
	seen, _ = strconv.ParseInt(strings.TrimSpace(Read(filepath.Join(d, ".inbox_read"))), 10, 64)
	if seen > size { // someone cleared the inbox, so all of it is new
		seen = 0
	}
	return
}

func HasUnread(d string) bool {
	size, seen := Unread(d)
	return size > seen
}

var noteStart = regexp.MustCompile(`(?m)^- \d\d-\d\d \d\d:\d\d \[`)

// UnreadNotes counts them.
func UnreadNotes(d string) int {
	size, seen := Unread(d)
	if size <= seen {
		return 0
	}
	text := Read(filepath.Join(d, "INBOX.md"))
	return max(1, len(noteStart.FindAllString(text[min(int(seen), len(text)):], -1)))
}

// Listening says whether a wait is running, and watching the same of a changed.
func Listening(d string) bool { return held(filepath.Join(d, ".wait.lock")) }

func Watching(d string) bool { return held(filepath.Join(d, ".changed.lock")) }

// Deliver adds a note and says whether it wakes the agent. Asked first, because a woken agent no longer listens.
func Deliver(d, who, text string) (heard bool, err error) {
	heard = Listening(d)
	return heard, AddNote(d, who, text)
}

func AddNote(d, who, text string) error {
	lines := str.Lines(strings.TrimSpace(text))
	for i, l := range lines {
		lines[i] = str.Clean(l)
	}
	f, err := os.OpenFile(filepath.Join(d, "INBOX.md"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	// Indented, so a note can't pass off its second line as someone else's.
	_, err = fmt.Fprintf(f, "- %s [%s] %s\n", time.Now().Format("01-02 15:04"), who, strings.Join(lines, "\n  "))
	return err
}

// Scratch is the file that the human and the agent both write in.
const Scratch = "SCRATCH.txt"

// AddScratch puts text at the end of it.
func AddScratch(d, text string) error {
	return Locked(d, func() error {
		f := filepath.Join(d, Scratch)
		return Replace(f, strings.TrimLeft(strings.TrimRight(Read(f), "\n")+"\n"+strings.TrimSpace(text)+"\n", "\n"))
	})
}

func UserName(fallback string) string { return str.Or(os.Getenv("USER"), fallback) }
