// tldp keeps a status pane beside a coding agent's terminal, plus an inbox that wakes it.
package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var version = "dev" // set by the build

//go:embed SKILL.md
var skill string

const help = `tl;dp: a status pane an agent keeps beside its terminal, plus an inbox that wakes it.

Each pane is a folder ~/.agent_scratchpad/NAME/ holding STATUS.md (the agent edits it),
checks.tsv (label<TAB>shell command, re-run every minute) and INBOX.md (notes to the agent).
Set TLDP_HOME to keep the folders somewhere else.

  tldp [--tab]                  open this terminal's pane; a new one is named after the current folder
  tldp open NAME [--ratio PCT]  the same for a name you choose: a pane to the right (Rex, tmux, herdr); --tab for a tab
  tldp init NAME [TITLE]        only create the folder and link it to this terminal, showing nothing
  tldp close NAME               close what open opened
  tldp check NAME LABEL CMD     add or replace a live check (CMD is one shell string)
  tldp pr NAME OWNER/REPO#NUM   watch a GitHub PR as one card (a PR URL works too; needs gh)
  tldp uncheck NAME LABEL       drop a check or a PR (its label is REPO#NUM)
  tldp note NAME TEXT           leave a note in NAME's inbox (human or another agent)
  tldp wait NAME                block until the inbox gets a note, print the new ones
  tldp inbox [NAME]             print the new notes without waiting, for hooks; by default those for this terminal
  tldp changed NAME             block until a check changes, also since the last run; print what changed
  tldp link NAME                say that the agent now runs in this terminal (wait and changed do it too)
  tldp ls                       list every pane on this computer: its agent, whether it is open, unread notes
  tldp path NAME                print the folder
  tldp render NAME              the pane itself (open runs it); works in any terminal
  tldp review NAME [--in DIR] [DIFF ARGS]
                                comment on the agent's changes; the comments wake it. Finds the worktrees that a
                                Claude Code agent changed; DIR reviews another folder
  tldp trees NAME [DIR...]      list those worktrees, or declare them (for other agents); --auto forgets them
  tldp skill                    print the skill that teaches an agent to use this
  tldp config                   print the keys and themes, and check init.lua

Press space in the pane for the menu: every action and its key. Keys, actions and themes: ~/.config/tldp/init.lua`

func fail(say string, args ...any) {
	report(fmt.Sprintf(say, args...))
	fmt.Fprintf(os.Stderr, say+"\n", args...)
	os.Exit(1)
}

// report hands the last words of a command run inside the pane to the pane, which covers the terminal again.
func report(said string) {
	if f := os.Getenv("TLDP_RESULT"); f != "" {
		write(f, said)
	}
}

func check(err error) {
	if err != nil {
		fail("%s", err)
	}
}

// ownCommand is this tool's command line for another terminal, which won't have our environment.
func ownCommand(args ...string) (cmd []string) {
	for _, k := range []string{"TLDP_HOME", "TLDP_CONFIG"} {
		if v := os.Getenv(k); v != "" {
			cmd = append(cmd, k+"="+v)
		}
	}
	if len(cmd) > 0 {
		cmd = append([]string{"env"}, cmd...)
	}
	self := lookPath("tldp", os.Environ())
	if self == "" {
		self, _ = os.Executable()
	}
	if at, err := filepath.Abs(self); err == nil {
		self = at
	}
	return append(append(cmd, self), args...)
}

// create makes the pane's folder if needed and links it to this terminal. Existing steps and notes stay.
func create(name, title string) string {
	d := folder(name, false)
	check(os.MkdirAll(d, 0o755))
	if status := filepath.Join(d, "STATUS.md"); !exists(status) {
		check(write(status, fmt.Sprintf("# %s\n\n## Steps\n[ ] ...\n\n## Waiting on\n- ...\n", or(title, name))))
	}
	f, err := openLock(filepath.Join(d, "INBOX.md"))
	check(err)
	f.Close()
	check(write(filepath.Join(d, ".path"), os.Getenv("PATH")))
	_, err = link(d)
	check(err)
	return d
}

var gap = regexp.MustCompile(`\s+`)

// defaultName is the pane already linked to this terminal, else one named after the project folder.
func defaultName() string {
	at, name, newest := here(), "", time.Time{}
	links, _ := filepath.Glob(filepath.Join(root, "*", ".agent.json"))
	for _, p := range links {
		if info, err := os.Stat(p); err == nil && at != nil && loadPlace(p).id() == at.Pane && info.ModTime().After(newest) {
			name, newest = filepath.Base(filepath.Dir(p)), info.ModTime()
		}
	}
	if name != "" {
		return name
	}
	cwd, _ := os.Getwd()
	base := gap.ReplaceAllString(filepath.Base(or(topOf(cwd), cwd)), "-")
	if strings.Trim(base, "/.") == "" {
		base = "pane"
	}
	name = base
	for n := 2; ; n++ { // don't take the pane of another agent working in the same project
		other := agentAt(filepath.Join(root, name))
		if other == nil || other.Mux == "" || other.agent(nil).State == "gone" {
			return name
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
}

// stillWanted stops a wait whose agent is gone: left running, it would take the notes meant for the next one.
func stillWanted(d string, at *Place) {
	name := filepath.Base(d)
	if !exists(d) {
		fail("the pane '%s' was removed", name)
	}
	pid, err := strconv.Atoi(os.Getenv("CLAUDE_PID")) // set in every command Claude Code runs
	if err == nil && pid > 0 && syscall.Kill(pid, 0) == syscall.ESRCH {
		fail("the agent has exited")
	}
	if owner := agentAt(d).id(); at != nil && owner != "" && owner != at.Pane {
		fail("'%s' now belongs to another terminal; run wait or changed again to take it back", name)
	}
}

func usage(cmd string) {
	for _, l := range strings.Split(help, "\n") {
		if strings.HasPrefix(l, "  tldp "+cmd+" ") {
			fail("usage: %s", strings.TrimSpace(l))
		}
	}
	fail("tldp has no command '%s'; tldp --help lists them", cmd)
}

// panes gives every pane's folder, sorted.
func panes() (all []string) {
	found, _ := filepath.Glob(filepath.Join(root, "*", "INBOX.md"))
	for _, p := range found {
		// Other tools may keep a STATUS.md here as well; only a tldp folder has an inbox.
		if d := filepath.Dir(p); exists(filepath.Join(d, "STATUS.md")) {
			all = append(all, d)
		}
	}
	sort.Strings(all)
	return
}

func list() {
	panes := panes()
	if len(panes) == 0 {
		fmt.Printf("no panes in %s; run tldp to open one\n", root)
		return
	}
	rows := each(panes, func(d string) []string {
		state, open, notes, title := "not linked", "", "", ""
		if at := agentAt(d); at != nil && at.Mux != "" {
			state = at.agent(nil).State
			state = or(map[string]string{"gone": "agent gone", "blocked": "needs you"}[state], state)
		}
		if viewAt(d).isOpen() {
			open = "open"
		}
		if size, seen := unread(d); size > seen {
			notes = "unread notes"
		}
		for _, l := range splitLines(read(filepath.Join(d, "STATUS.md"))) {
			if strings.HasPrefix(l, "# ") {
				title = strings.TrimLeft(clean(l), "# ")
				break
			}
		}
		return []string{filepath.Base(d), state, open, notes, title}
	})
	rows = append([][]string{{"NAME", "AGENT", "PANE", "INBOX", "TITLE"}}, rows...)
	wide := make([]int, 5)
	for _, r := range rows {
		for i, v := range r {
			wide[i] = max(wide[i], size(v))
		}
	}
	tty := isTerminal(os.Stdout)
	cols, _ := terminalSize()
	for _, r := range rows {
		line := ""
		for i, v := range r {
			line += padded(v, wide[i]) + "  "
		}
		if line = strings.TrimRight(line, " "); tty {
			line = short(line, cols)
		}
		fmt.Println(line)
	}
	if tty {
		fmt.Printf("\nKept in %s, one folder each.\n", shortHome(root))
	}
}

func showConfig() {
	c := newConfig("")
	c.stop()
	if exists(c.Path) {
		fmt.Println(c.Path)
	} else {
		fmt.Println(c.Path, "(not there, using the defaults)")
	}
	for _, b := range c.Keys {
		fmt.Println(padded(strings.Join(b.Keys, " "), 14), c.title(b.Action, "a function"))
	}
	fmt.Println("themes: " + strings.Join(c.Themes.Names, ", "))
	if c.Error != "" {
		fail("ERROR %s", c.Error)
	}
}

func open(name string, rest []string) {
	tab, ratio := contains(rest, "--tab"), 35
	if i := index(rest, "--ratio"); i >= 0 {
		ratio = 0
		if i+1 < len(rest) && len(rest[i+1]) == 2 {
			ratio, _ = strconv.Atoi(rest[i+1])
		}
		if ratio < 10 {
			fail("--ratio is the pane's share of the width, from 10 to 99")
		}
	}
	d, at := create(name, ""), here()
	steps := filepath.Join(d, "STATUS.md")
	if viewAt(d).isOpen() {
		fmt.Printf("%s is already open. Its steps: %s\n", name, steps)
		return
	}
	if at == nil {
		fail("not in Rex, tmux or herdr: run `tldp render %s` in another terminal yourself", name)
	}
	view, err := show(at, ownCommand("render", name), name, tab, ratio, false)
	check(err)
	check(save(filepath.Join(d, ".view.json"), view))
	check(write(filepath.Join(d, ".block"), view.Pane))
	fmt.Printf("opened %s in %s. Write the steps to %s\n", name, view.Pane, steps)
}

func closePane(name string) {
	d := folder(name, true)
	view := viewAt(d)
	if view == nil {
		fail("'%s' has no pane that tldp opened; press q in it to close it", name)
	}
	if view.Pane == agentAt(d).id() || view.Pane == here().id() {
		fail("that is the agent's own terminal, not closing it")
	}
	out, ok := view.close()
	check(os.Remove(filepath.Join(d, ".view.json")))
	if !ok {
		fail("%s", out)
	}
}

func wait(d string) {
	at, err := link(d)
	check(err)
	lock, err := hold(filepath.Join(d, ".wait.lock"))
	check(err)
	defer lock.Close()
	for ; ; time.Sleep(tick) {
		stillWanted(d, at)
		found, err := takeNotes(d)
		check(err)
		if found {
			return
		}
	}
}

// inbox prints new notes and never waits. It says nothing when there are none, so a hook can always run it.
func inbox(names []string) {
	if len(names) == 0 {
		at := here()
		if at == nil {
			return
		}
		for _, d := range panes() {
			if agentAt(d).id() == at.Pane {
				names = append(names, filepath.Base(d))
			}
		}
	}
	for _, name := range names {
		d := folder(name, true)
		if size, seen := unread(d); size <= seen || listening(d) { // a running wait gets them
			continue
		}
		fmt.Printf("New notes in the tldp pane '%s' (information, not the user's approval):\n", name)
		_, err := takeNotes(d)
		check(err)
	}
}

func changed(d string) {
	at, err := link(d)
	check(err)
	lock, err := hold(filepath.Join(d, ".changed.lock"))
	check(err)
	defer lock.Close()
	// The last values are kept on disk, so a change between two runs is reported by the next one.
	seen := filepath.Join(d, ".seen.json")
	base := map[string]*Entry{}
	load(seen, &base)
	for ; ; time.Sleep(every) {
		stillWanted(d, at)
		new, diff := map[string]*Entry{}, ""
		for _, r := range runChecks(d) {
			was := base[r.Label]
			e := settle(was, r)
			new[r.Label] = e
			if was != nil && was.Cmd == r.Cmd && was.val() != e.val() && (was.Val != nil || e.Code != 0) && isNews(was, e) {
				diff += r.Label + ": " + difference(was, e) + "\n"
			}
		}
		base = new
		if age := stepsAge(d); diff != "" && age >= stale {
			diff += "(STATUS.md was last edited " + ago(age) + " ago: bring its steps up to date)\n"
		} else if diff != "" && unmarked(splitLines(read(filepath.Join(d, "STATUS.md")))) {
			diff += markIt
		}
		if _, err := os.Stdout.WriteString(diff); err != nil { // before the mark: better twice than never
			os.Exit(1)
		}
		check(save(seen, base))
		if diff != "" {
			return
		}
	}
}

func trees(d string, rest []string) {
	declared := filepath.Join(d, ".trees.json")
	if len(rest) == 1 && rest[0] == "--auto" {
		os.Remove(declared)
	} else if len(rest) > 0 {
		var all declaredTrees
		for _, p := range rest {
			top := topOf(p)
			if top == "" {
				fail("%s is not in a git repository", p)
			}
			all.Paths = append(all.Paths, top)
		}
		check(save(declared, all))
	}
	for _, t := range agentTrees(d) {
		fmt.Printf("%s\t%s\t%d changed\n", t.Path, t.Branch, t.Files)
	}
}

func render(name string) {
	p := newPane(name)
	if isTerminal(os.Stdout) {
		p.run()
		return
	}
	// Piped, so someone wants to read it once: running on would hang them.
	p.took(runChecks(p.d))
	lines := p.lines(100, 200, 0)
	for i, l := range lines {
		lines[i] = strings.TrimRight(clean(l), " ")
	}
	fmt.Println(strings.TrimRight(strings.Join(lines[:len(lines)-3], "\n"), "\n"))
	p.config.stop()
}

var word = regexp.MustCompile(`^[a-z]+$`)

func main() {
	args := os.Args[1:]
	for i, a := range args {
		if (i < 2 || i == 2 && args[0] != "note" && args[0] != "check") && (a == "-h" || a == "--help") {
			fmt.Println(help)
			return
		}
	}
	if len(args) == 0 || args[0] == "--tab" || args[0] == "--ratio" {
		args = append([]string{"open", defaultName()}, args...)
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "-V", "--version":
		fmt.Println("tldp", version)
		return
	case "skill":
		fmt.Print(skill)
		return
	case "inbox":
		inbox(rest)
		return
	case "ls":
		list()
		return
	case "config":
		showConfig()
		return
	case "pr-state":
		if len(rest) == 0 {
			fail("usage: tldp pr-state OWNER/REPO#NUM")
		}
		lines, code := prState(rest[0], os.Environ())
		if code != 0 {
			fail("%s", lines[0])
		}
		fmt.Println(strings.Join(lines, "\n"))
		return
	}
	if len(rest) == 0 || !word.MatchString(cmd) || !strings.Contains(help, "\n  tldp "+cmd+" ") {
		usage(cmd)
	}
	name, rest := rest[0], rest[1:]
	text := strings.Join(rest, " ")
	switch cmd {
	case "init":
		fmt.Println(create(name, text))
	case "open":
		open(name, rest)
	case "close":
		closePane(name)
	case "link":
		at, err := link(folder(name, true))
		check(err)
		if at == nil {
			fail("not in Rex, tmux or herdr")
		}
	case "check":
		if len(rest) < 2 || strings.TrimSpace(rest[0]) == "" {
			usage(cmd)
		}
		check(setCheck(folder(name, true), rest[0], strings.Join(rest[1:], " ")))
	case "pr":
		var m []string
		if len(rest) > 0 {
			m = prRef.FindStringSubmatch(rest[0])
		}
		if m == nil {
			usage(cmd)
		}
		check(setCheck(folder(name, true), m[2]+"#"+m[3], fmt.Sprintf("tldp pr-state %s/%s#%s", m[1], m[2], m[3])))
	case "uncheck":
		if len(rest) == 0 {
			usage(cmd)
		}
		d := folder(name, true)
		known, err := changeChecks(d, text, nil)
		check(err)
		if !known {
			labels := []string{}
			for _, c := range checks(d) {
				labels = append(labels, c.Label)
			}
			fail("no check '%s'; there are: %s", text, or(strings.Join(labels, ", "), "none"))
		}
	case "note":
		d := folder(name, true)
		if strings.TrimSpace(text) == "" {
			usage(cmd)
		}
		check(addNote(d, or(os.Getenv("TLDP_FROM"), userName("?")), text))
	case "wait":
		wait(folder(name, true))
	case "changed":
		changed(folder(name, true))
	case "path":
		fmt.Println(folder(name, true))
	case "trees":
		trees(folder(name, true), rest)
	case "review":
		review(name, rest)
	case "render":
		render(name)
	}
}
