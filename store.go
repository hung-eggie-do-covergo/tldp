package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Each pane is a folder; these are its files.
var root = func() string {
	if at := os.Getenv("TLDP_HOME"); at != "" {
		return expandHome(at)
	}
	return filepath.Join(home(), ".agent_scratchpad")
}()

func home() string {
	at, _ := os.UserHomeDir()
	return at
}

func shortHome(p string) string {
	if rest, ok := strings.CutPrefix(p, home()+"/"); ok && home() != "" {
		return "~/" + rest
	}
	return p
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		return home() + p[1:]
	}
	return p
}

var escapes = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\[[0-?]*[ -/]*[@-~]|[\x00-\x08\x0b-\x1f\x{7f}-\x{9f}]`)

// clean drops escape codes: command output and PR titles must not be able to drive the terminal.
func clean(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\t", " ")
	return escapes.ReplaceAllString(s, "")
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func read(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

func write(p, text string) error { return os.WriteFile(p, []byte(text), 0o644) }

// replace writes a file in one step, so nobody reads half of it.
func replace(p, text string) error {
	tmp := fmt.Sprintf("%s.%d", p, os.Getpid())
	if err := write(tmp, text); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// load fills into from a JSON file; false if the file isn't there or isn't readable.
func load(p string, into any) bool {
	b, err := os.ReadFile(p)
	return err == nil && json.Unmarshal(b, into) == nil
}

func save(p string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return replace(p, string(b))
}

func folder(name string, must bool) string {
	if strings.Contains(name, "/") || name == "" || name == "." || name == ".." {
		fail("bad pane name '%s'", name)
	}
	d := filepath.Join(root, name)
	if must && !exists(filepath.Join(d, "STATUS.md")) {
		fail("no pane '%s': run tldp init %s", name, name)
	}
	return d
}

type Check struct{ Label, Cmd string }

func checks(d string) (found []Check) {
	for _, l := range splitLines(read(filepath.Join(d, "checks.tsv"))) {
		if label, cmd, ok := strings.Cut(l, "\t"); ok {
			found = putCheck(found, Check{label, cmd})
		}
	}
	return
}

func putCheck(all []Check, c Check) []Check {
	for i := range all {
		if all[i].Label == c.Label {
			all[i].Cmd = c.Cmd
			return all
		}
	}
	return append(all, c)
}

// changeChecks rewrites the checks. False if a check to drop wasn't there.
func changeChecks(d, label string, cmd *string) (bool, error) {
	label = strings.Join(strings.Fields(label), " ")
	known, all := false, []Check{}
	err := locked(d, func() error {
		for _, c := range checks(d) {
			known = known || c.Label == label
			if cmd != nil || c.Label != label {
				all = append(all, c)
			}
		}
		if cmd != nil {
			all = putCheck(all, Check{label, strings.ReplaceAll(*cmd, "\n", " ")})
		}
		text := ""
		for _, c := range all {
			text += c.Label + "\t" + c.Cmd + "\n"
		}
		return replace(filepath.Join(d, "checks.tsv"), text)
	})
	if err == nil && cmd != nil {
		err = write(filepath.Join(d, ".path"), os.Getenv("PATH"))
	}
	return known, err
}

func setCheck(d, label, cmd string) error {
	_, err := changeChecks(d, label, &cmd)
	return err
}

// unread gives the inbox's size and how much of it was read. The mark is a byte offset that wait advances,
// so two waits never return the same note.
func unread(d string) (size, seen int64) {
	if info, err := os.Stat(filepath.Join(d, "INBOX.md")); err == nil {
		size = info.Size()
	}
	seen, _ = strconv.ParseInt(strings.TrimSpace(read(filepath.Join(d, ".inbox_read"))), 10, 64)
	if seen > size { // someone cleared the inbox, so all of it is new
		seen = 0
	}
	return
}

func flock(f *os.File, how int) error {
	for {
		if err := syscall.Flock(int(f.Fd()), how); err != syscall.EINTR {
			return err
		}
	}
}

func openLock(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
}

// locked lets one process at a time take notes or change the checks.
func locked(d string, do func() error) error {
	f, err := openLock(filepath.Join(d, ".lock"))
	if err != nil {
		return err
	}
	defer f.Close()
	if err := flock(f, syscall.LOCK_EX); err != nil {
		return err
	}
	return do()
}

// listening says whether a wait is running, and watching the same of a changed.
func listening(d string) bool { return held(filepath.Join(d, ".wait.lock")) }
func watching(d string) bool  { return held(filepath.Join(d, ".changed.lock")) }

// hold takes a shared lock that says someone listens, for as long as this process lives.
func hold(p string) (*os.File, error) {
	f, err := openLock(p)
	if err == nil {
		err = flock(f, syscall.LOCK_SH)
	}
	return f, err
}

func held(p string) bool {
	f, err := openLock(p)
	if err != nil {
		return false
	}
	defer f.Close()
	return flock(f, syscall.LOCK_EX|syscall.LOCK_NB) != nil
}

// deliver adds a note and says whether it wakes the agent. Asked first, because a woken agent no longer listens.
func deliver(d, who, text string) (heard bool, err error) {
	heard = listening(d)
	return heard, addNote(d, who, text)
}

func addNote(d, who, text string) error {
	lines := splitLines(strings.TrimSpace(text))
	for i, l := range lines {
		lines[i] = clean(l)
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

// takeNotes prints the new notes and marks them read.
func takeNotes(d string) (found bool, err error) {
	err = locked(d, func() error {
		size, seen := unread(d)
		if size <= seen {
			return nil
		}
		b, err := os.ReadFile(filepath.Join(d, "INBOX.md"))
		if err != nil || int64(len(b)) <= seen {
			return err
		}
		if _, err := os.Stdout.WriteString(strings.ToValidUTF8(string(b[seen:]), "\uFFFD")); err != nil { // before the mark: better twice than never
			return err
		}
		if unmarked(splitLines(read(filepath.Join(d, "STATUS.md")))) {
			os.Stdout.WriteString(markIt)
		}
		found = true
		return write(filepath.Join(d, ".inbox_read"), strconv.Itoa(len(b)))
	})
	return
}

func userName(fallback string) string {
	if who := os.Getenv("USER"); who != "" {
		return who
	}
	return fallback
}
