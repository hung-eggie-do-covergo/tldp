package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/config"
	"github.com/hung-eggie-do-covergo/tldp/internal/git"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/pane"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/team"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// create makes the pane's folder if needed and links it to this terminal.
func create(name, title string) string {
	d := makeFolder(name, title)
	_, err := mux.Link(d)
	cli.Check(err)
	return d
}

// makeFolder leaves the steps and notes that are there.
func makeFolder(name, title string) string {
	d := store.Folder(name, false)
	cli.Check(os.MkdirAll(d, 0o755))
	if doc := filepath.Join(d, "STATUS.md"); !store.Exists(doc) {
		cli.Check(store.Write(doc, fmt.Sprintf("# %s\n\n%s\n", str.Or(title, name), status.NoSteps)))
	}
	f, err := store.OpenLock(filepath.Join(d, "INBOX.md"))
	cli.Check(err)
	f.Close()
	cli.Check(store.Write(filepath.Join(d, ".path"), os.Getenv("PATH")))
	return d
}

var gap = regexp.MustCompile(`\s+`)

// defaultName is the pane already linked to this terminal, else one named after the project folder.
func defaultName() string {
	at, name, newest := mux.Here(), "", time.Time{}
	links, _ := filepath.Glob(filepath.Join(store.Root, "*", ".agent.json"))
	for _, p := range links {
		if info, err := os.Stat(p); err == nil && at != nil && mux.LoadPlace(p).ID() == at.Pane && info.ModTime().After(newest) {
			name, newest = filepath.Base(filepath.Dir(p)), info.ModTime()
		}
	}
	if name != "" {
		return name
	}
	cwd, _ := os.Getwd()
	base := gap.ReplaceAllString(filepath.Base(str.Or(git.Top(cwd), cwd)), "-")
	if strings.Trim(base, "/.") == "" {
		base = "pane"
	}
	name = base
	for n := 2; ; n++ { // don't take the pane of another agent working in the same project
		other := mux.AgentAt(filepath.Join(store.Root, name))
		if other == nil || other.Mux == "" || other.Agent(nil).State == "gone" {
			return name
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
}

// panes gives every pane's folder, sorted.
func panes() (all []string) {
	found, _ := filepath.Glob(filepath.Join(store.Root, "*", "INBOX.md"))
	for _, p := range found {
		// Other tools may keep a STATUS.md here as well; only a tldp folder has an inbox.
		if d := filepath.Dir(p); store.Exists(filepath.Join(d, "STATUS.md")) {
			all = append(all, d)
		}
	}
	sort.Strings(all)
	return
}

// byLead puts agents right after the one that leads them.
func byLead(all []string) (out []string) {
	for _, d := range all {
		if team.Lead(d) != "" {
			continue
		}
		out = append(out, d)
		for _, w := range all {
			if team.Lead(w) == filepath.Base(d) {
				out = append(out, w)
			}
		}
	}
	for _, d := range all { // led by one that is itself led
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return
}

func list() {
	panes := byLead(panes())
	if len(panes) == 0 {
		fmt.Printf("no panes in %s; run tldp to open one\n", store.Root)
		return
	}
	table := append([][]string{{"NAME", "AGENT", "PANE", "INBOX", "TITLE"}}, proc.Each(panes, listed)...)
	wide := make([]int, len(table[0]))
	for _, row := range table {
		for i, v := range row {
			wide[i] = max(wide[i], str.Size(v))
		}
	}
	tty := ui.IsTerminal(os.Stdout)
	cols, _ := ui.TerminalSize()
	for _, row := range table {
		line := ""
		for i, v := range row {
			line += str.Padded(v, wide[i]) + "  "
		}
		if line = strings.TrimRight(line, " "); tty {
			line = str.Short(line, cols)
		}
		fmt.Println(line)
	}
	if tty {
		fmt.Printf("\nKept in %s, one folder each.\n", store.ShortHome(store.Root))
	}
}

// listed is a pane's row in tldp ls.
func listed(d string) []string {
	state, open, notes := "not linked", "", ""
	if at := mux.AgentAt(d); at != nil && at.Mux != "" {
		state = at.Agent(nil).State
		state = str.Or(map[string]string{"gone": "agent gone", "blocked": "needs you"}[state], state)
	}
	if mux.ViewAt(d).IsOpen() {
		open = "open"
	}
	if size, seen := store.Unread(d); size > seen {
		notes = "unread notes"
	}
	name := filepath.Base(d)
	if team.Lead(d) != "" {
		name = "└ " + name
	}
	return []string{name, state, open, notes, status.Title(status.Read(d), "")}
}

func showConfig() {
	c := config.New("")
	c.Stop()
	if store.Exists(c.Path) {
		fmt.Println(c.Path)
	} else {
		fmt.Println(c.Path, "(not there, using the defaults)")
	}
	for _, b := range c.Keys {
		fmt.Println(str.Padded(strings.Join(b.Keys, " "), 14), c.Title(b.Action, "a function"))
	}
	fmt.Println("themes: " + strings.Join(c.Themes.Names, ", "))
	if c.Error != "" {
		cli.Fail("ERROR %s", c.Error)
	}
}

func open(name string, rest []string) {
	tab, ratio := slices.Contains(rest, "--tab"), 35
	if i := slices.Index(rest, "--ratio"); i >= 0 {
		ratio = 0
		if i+1 < len(rest) && len(rest[i+1]) == 2 {
			ratio, _ = strconv.Atoi(rest[i+1])
		}
		if ratio < 10 {
			cli.Fail("--ratio is the pane's share of the width, from 10 to 99")
		}
	}
	d, at := create(name, ""), mux.Here()
	steps := filepath.Join(d, "STATUS.md")
	if mux.ViewAt(d).IsOpen() {
		fmt.Printf("%s is already open. Its steps: %s\n", name, steps)
		return
	}
	if at == nil {
		cli.Fail("not in Rex, tmux or herdr: run `tldp render %s` in another terminal yourself", name)
	}
	view, err := mux.Show(at, cli.OwnCommand("render", name), name, tab, ratio, false)
	cli.Check(err)
	cli.Check(store.Save(filepath.Join(d, ".view.json"), view))
	cli.Check(store.Write(filepath.Join(d, ".block"), view.Pane))
	fmt.Printf("opened %s in %s. Write the steps to %s\n", name, view.Pane, steps)
}

func closePane(name string) {
	d := store.Folder(name, true)
	view := mux.ViewAt(d)
	if view == nil {
		cli.Fail("'%s' has no pane that tldp opened; press q in it to close it", name)
	}
	if view.Pane == mux.AgentAt(d).ID() || view.Pane == mux.Here().ID() {
		cli.Fail("that is the agent's own terminal, not closing it")
	}
	out, ok := view.Close()
	cli.Check(os.Remove(filepath.Join(d, ".view.json")))
	if !ok {
		cli.Fail("%s", out)
	}
}

func trees(d string, rest []string) {
	declared := filepath.Join(d, ".trees.json")
	if len(rest) == 1 && rest[0] == "--auto" {
		os.Remove(declared)
	} else if len(rest) > 0 {
		var all git.DeclaredTrees
		for _, p := range rest {
			top := git.Top(p)
			if top == "" {
				cli.Fail("%s is not in a git repository", p)
			}
			all.Paths = append(all.Paths, top)
		}
		cli.Check(store.Save(declared, all))
	}
	for _, t := range git.AgentTrees(d) {
		fmt.Printf("%s\t%s\t%d changed\n", t.Path, t.Branch, t.Files)
	}
}

func render(name string) {
	p := pane.New(name)
	if ui.IsTerminal(os.Stdout) {
		p.Run()
		return
	}
	// Piped, so someone wants to read it once: running on would hang them.
	p.Took(checks.RunAll(p.D))
	lines := p.Lines(100, 200, 0)
	for i, l := range lines {
		lines[i] = strings.TrimRight(str.Clean(l), " ")
	}
	fmt.Println(strings.TrimRight(strings.Join(lines[:len(lines)-3], "\n"), "\n"))
	p.Config.Stop()
}

func linkHere(name string, _ []string) {
	at, err := mux.Link(store.Folder(name, true))
	cli.Check(err)
	if at == nil {
		cli.Fail("not in Rex, tmux or herdr")
	}
}
