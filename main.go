package main

import (
	_ "embed"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/pane"
	"github.com/hung-eggie-do-covergo/tldp/internal/release"
	"github.com/hung-eggie-do-covergo/tldp/internal/review"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/team"
)

var version = "dev" // set by the build

//go:embed SKILL.md
var skill string

const help = `tl;dp: a status pane an agent keeps beside its terminal, plus an inbox that wakes it.

Each pane is a folder ~/.agent_scratchpad/NAME/ holding STATUS.md (the steps that are left; tldp writes it),
checks.tsv (label<TAB>shell command, re-run every minute) and INBOX.md (notes to the agent).
Set TLDP_HOME to keep the folders somewhere else.

  tldp [--tab]                  open this terminal's pane; a new one is named after the current folder
  tldp open NAME [--ratio PCT]  the same for a name you choose: a pane to the right (Rex, tmux, herdr); --tab for a tab
  tldp init NAME [TITLE]        only create the folder and link it to this terminal, showing nothing
  tldp close NAME               close what open opened
  tldp check NAME LABEL CMD     add or replace a live check (CMD is one shell string)
  tldp pr NAME OWNER/REPO#NUM   watch a GitHub PR as one card (a PR URL works too; needs gh)
  tldp ci NAME OWNER/REPO [BRANCH]
                                watch the checks of a branch's last commit, by default the main one
  tldp deploy NAME OWNER/REPO ENVIRONMENT
                                watch the last GitHub deployment to an environment
  tldp url NAME URL             watch whether an address answers
  tldp uncheck NAME LABEL       drop a check or a PR (its label is REPO#NUM)
  tldp note NAME TEXT           leave a note in NAME's inbox (human or another agent); exit code 3: saved, but nothing listens
  tldp scratch NAME [TEXT]      add TEXT to the scratch pad at the bottom of the pane; without it, print the pad
  tldp wait NAME                block until the inbox gets a note, print the new ones
  tldp sent NAME                what became of your last notes to NAME: picked up, and whether its list changed or it replied since
  tldp inbox [NAME]             print the new notes without waiting, for hooks; by default those for this terminal
  tldp recall                   for a hook that runs when an agent lost its context: tells it of its pane and open steps
  tldp hooks [--remove]         add those two hooks to Claude Code's settings.json, or take them out
  tldp changed NAME             block until a check changes, also since the last run; print what changed
  tldp link NAME                say that the agent now runs in this terminal (wait and changed do it too)
  tldp orchestrate NAME [TITLE] for an agent that is about to delegate: opens its pane and prints what its agents must run
  tldp join LEAD NAME [TITLE]   for a delegated agent: gives it its own steps and inbox, and LEAD the news about it
  tldp team LEAD                how the agents that LEAD delegated to are doing, for LEAD to read
  tldp team LEAD add NAME [--pane ID] [--cwd DIR] [TITLE]
                                the same as join, but run by LEAD for an agent in terminal ID. drop NAME lets go of it
  tldp plan NAME < FILE         make this Markdown the agent's steps: "- [ ] step" lines under "## " headings; prints the ids of new ones
  tldp step NAME add TEXT [--after STEP] [--section S] [--proof CMD | --check LABEL VALUE] [--you] [--open FILE] [--done]
                                add a step, and tell the agent if someone else does; --you: it waits for the user
  tldp step NAME start ID       the agent is on that step now; remove ID takes one out
  tldp convert NAME             let tldp keep a list that an agent edited in STATUS.md until now
  tldp prove NAME ID CMD        the step that ends in ^ID is done when CMD passes, and not before (CMD is one shell string)
  tldp prove NAME ID --check LABEL VALUE
                                the same for a check: the step ticks itself when it says VALUE, such as merged
  tldp done NAME ID             run that step's proof here; the step is done if it passes. Without a proof it is only said done
  tldp answered NAME ID WORDS   that step waited for the user, and they typed these words to the agent: it is done
  tldp state NAME | --at TERMINAL
                                as JSON, for other programs: what the agent is on, what is next, and what waits for the user
  tldp after NAME OTHER ID      wake NAME, through changed, when the agent OTHER is done with its step ^ID
  tldp all                      every agent in one view, those that need you first; enter opens one, g goes to its terminal
  tldp ls                       list every pane on this computer: its agent, whether it is open, unread notes
  tldp list [NAME]              print the steps that are left, by default those of this terminal's agent
  tldp path NAME                print the folder
  tldp render NAME              the pane itself (open runs it); works in any terminal
  tldp review NAME [--in DIR] [DIFF ARGS]
                                comment on the agent's changes; the comments wake it. Finds the worktrees that a
                                Claude Code agent changed; DIR reviews another folder
  tldp trees NAME [DIR...]      list those worktrees, or declare them (for other agents); --auto forgets them
  tldp skill                    print the skill that teaches an agent to use this
  tldp badge [NAME] [--icon FILE | --logo FILE] [--color #RRGGBB] [--material glass|leather] [--out FILE]
                                make a "Built with tl;dp" badge (SVG) for your project's README
  tldp upgrade                  install the latest release over this one; open panes restart as that by themselves
  tldp config                   print the keys and themes, and check init.lua

Press space in the pane for the menu: every action and its key. Keys, actions and themes: ~/.config/tldp/init.lua`

func usage(cmd string) {
	for _, l := range strings.Split(help, "\n") {
		if strings.HasPrefix(l, "  tldp "+cmd+" ") {
			cli.Fail("usage: %s", strings.TrimSpace(l))
		}
	}
	cli.Fail("tldp has no command '%s'; tldp --help lists them", cmd)
}

// alone are the commands that need no pane's name.
var alone = map[string]func(rest []string){
	"-V":           func([]string) { fmt.Println("tldp", version) },
	"--version":    func([]string) { fmt.Println("tldp", version) },
	"skill":        func([]string) { fmt.Print(skill) },
	"upgrade":      upgrade,
	"badge":        badge,
	"inbox":        inbox,
	"recall":       recall,
	"hooks":        hooks,
	"ls":           func([]string) { list() },
	"list":         showSteps,
	"all":          func([]string) { render(pane.New(pane.Everyone)) },
	"config":       func([]string) { showConfig() },
	"pr-state":     showPR,
	"ci-state":     showCI,
	"deploy-state": showDeploy,
	"url-state":    showURL,
	"step-state":   stepState,
	"team-state": func(rest []string) {
		if len(rest) != 1 {
			usage("team")
		}
		store.Folder(rest[0], true)
		fmt.Println(team.StateOf(rest[0]))
	},
}

// onPane are the commands about one pane.
var onPane = map[string]func(name string, rest []string){
	"init":        func(name string, rest []string) { fmt.Println(create(name, strings.Join(rest, " "))) },
	"open":        open,
	"close":       func(name string, _ []string) { closePane(name) },
	"link":        linkHere,
	"check":       addCheck,
	"pr":          addPR,
	"ci":          addCI,
	"deploy":      addDeploy,
	"url":         addURL,
	"uncheck":     dropCheck,
	"note":        note,
	"sent":        sent,
	"scratch":     scratch,
	"wait":        func(name string, _ []string) { wait(store.Folder(name, true)) },
	"changed":     func(name string, _ []string) { changed(store.Folder(name, true)) },
	"path":        func(name string, _ []string) { fmt.Println(store.Folder(name, true)) },
	"trees":       func(name string, rest []string) { trees(store.Folder(name, true), rest) },
	"review":      review.Run,
	"team":        teamCmd,
	"join":        join,
	"orchestrate": orchestrate,
	"step":        step,
	"plan":        plan,
	"convert":     convert,
	"prove":       prove,
	"done":        done,
	"answered":    answered,
	"after":       after,
	"state":       state,
	"render":      func(name string, _ []string) { render(pane.New(name)) },
}

// wantsHelp looks only where a flag can be: a note or a check may well contain --help.
func wantsHelp(args []string) bool {
	for i, a := range args[:min(3, len(args))] {
		if (a == "-h" || a == "--help") && (i < 2 || args[0] != "note" && args[0] != "scratch" && args[0] != "check" && args[0] != "step") {
			return true
		}
	}
	return false
}

func main() {
	args := os.Args[1:]
	release.Version = version
	if wantsHelp(args) {
		fmt.Println(help)
		return
	}
	if len(args) == 0 || args[0] == "--tab" || args[0] == "--ratio" {
		args = append([]string{"open", defaultName()}, args...)
	}
	cmd, rest := args[0], args[1:]
	if do := alone[cmd]; do != nil {
		do(rest)
		return
	}
	do := onPane[cmd]
	if do == nil || len(rest) == 0 {
		usage(cmd)
	}
	do(rest[0], rest[1:])
	fmt.Print(behind(store.Dir(rest[0])))
	if slices.Contains([]string{"step", "done", "answered", "plan"}, cmd) {
		maybeAnswered(store.Dir(rest[0]))
	}
}
