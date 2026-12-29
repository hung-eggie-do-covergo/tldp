# tl;dp reference

Every command, key, setting and file. [The guide](guide.md) explains how they work together.

[Features](#features) · [Commands](#commands) · [Keys in the pane](#keys-in-the-pane) · [Keys in a review](#keys-in-a-review) · [STATUS.md](#statusmd) ·
[init.lua](#initlua) · [Environment](#environment) · [Files](#files) · [Exit codes](#exit-codes)

## Features

| | Start with | More |
| --- | --- | --- |
| A pane with the agent's steps beside its terminal | `tldp` | [Steps](guide.md#steps) |
| Answer in the pane: tick, untick, approve, add, comment | `↑` `↓`, then a key | [Steps](guide.md#steps) |
| Look back at finished work | `d` | [Finished work](guide.md#finished-work) |
| Keep something at hand, for you and the agent | `s`, `tldp scratch` | [Scratch pad](guide.md#scratch-pad) |
| See and open the page your agent is on, in Rex | `w`, with [rex-browser](https://github.com/hung-eggie-do-covergo/rex-browser) | [The browser](guide.md#the-browser) |
| Open the link or file that a step is about | `o` | [Steps](guide.md#steps) |
| Wake the agent with a note | `n`, `tldp note` | [How waking works](guide.md#how-waking-works) |
| Wake it when a PR, CI, a deployment, an address or any command changes | `tldp pr`, `ci`, `deploy`, `url`, `check` | [Watching](#watching) |
| Review its changes line by line | `r` | [Review](guide.md#review) |
| Steps that need proof before they count as done | `tldp prove` | [Proof](guide.md#proof) |
| Follow agents that lead other agents | `tldp orchestrate`, `join` | [Leading agents](guide.md#leading-agents) |
| One agent waits for another's step | `tldp after` | [Leading agents](guide.md#leading-agents) |
| Every agent on this computer in one view | `tldp all` | [Leading agents](guide.md#leading-agents) |
| Answer the agent's questions, such as a permission | `y` | [Steps](guide.md#steps) |
| See what Claude Code has scheduled | nothing to do | [Tabs](guide.md#tabs) |
| Remind an agent whose steps are out of date | nothing to do | [How waking works](guide.md#how-waking-works) |
| Tell an agent about its pane after a compaction | `tldp recall`, in a hook | [After a compaction](guide.md#after-a-compaction) |
| Your own keys, actions and themes | `init.lua` | [init.lua](#initlua) |
| A "Built with tl;dp" badge | `tldp badge` | [Badges](badges/README.md) |

## Commands

`NAME` is the name of a pane, which is also the name of its folder. `tldp ls` lists them. `tldp --help` is the short version of
this page.

### The pane

| Command | |
| --- | --- |
| `tldp [--tab] [--ratio PCT]` | Opens this terminal's pane. A new one is named after the project's folder. |
| `tldp open NAME [--tab] [--ratio PCT]` | The same for a name you choose. It opens on the right with 35% of the width; `--ratio` takes 10 to 99, `--tab` opens a tab instead. An agent that already has an open pane is told to use that one. |
| `tldp close NAME` | Closes a pane that `open` opened. The folder stays. |
| `tldp init NAME [TITLE]` | Only makes the folder and links it to this terminal. |
| `tldp link NAME` | Says that the agent now runs in this terminal. `wait` and `changed` do this too. |
| `tldp render NAME` | Runs the pane right here, in any terminal. Piped into another program, it prints the pane once as text. |
| `tldp all` | Every agent in one view, those that need you first. `Enter` opens one, `g` goes to its terminal. |
| `tldp list [NAME]` | Prints the steps that are left. Without a name: those of this terminal's agent. |
| `tldp ls` | Lists every pane: its agent, whether it is open, and its unread notes. |
| `tldp path NAME` | Prints the folder. |

### Notes

| Command | |
| --- | --- |
| `tldp note NAME TEXT` | Leaves a note for the agent. It is signed with the pane of the terminal you send it from, else with your user name. |
| `tldp wait NAME` | For the agent, in the background: ends when there are new notes, and prints them. It can also end with a [reminder](guide.md#how-waking-works). |
| `tldp sent NAME` | What became of your last 10 notes to that agent: unread or picked up, and whether its list changed or it replied since. |
| `tldp inbox [NAME]` | Prints the new notes, or nothing, and never waits. Without a name: for the pane of this terminal. Made for hooks. |
| `tldp recall` | For a hook that runs when the agent lost its context: prints which pane it has and what is still open. |
| `tldp hooks [--remove]` | Adds those two hooks to Claude Code's `settings.json`, or takes only those out. The rest of the file keeps its content; its keys end up in alphabetical order. |

### Watching

Each of these adds a check, or replaces the one with the same label. It prints the state now, and then runs every minute.

| Command | It says |
| --- | --- |
| `tldp pr NAME OWNER/REPO#NUM` | The state of a pull request, in parts: its review (`needs review`, `approved`, `changes requested`, `no review required`), `checks running`, `checks passed` or, for example, `2 checks failed`, open threads, and `draft`, `merge conflicts` or `behind base`. At the end `merged` or `closed`. A URL works too. |
| `tldp ci NAME OWNER/REPO [BRANCH]` | `checks passed`, `checks running`, `no checks` or, for example, `2 checks failed`, then `at` and the commit. Without a branch: the main one. |
| `tldp deploy NAME OWNER/REPO ENVIRONMENT` | `deployed`, `deploying` or `failed`, then `at` and the commit. `none yet` if there was none. |
| `tldp url NAME URL` | `up`, or `down` with the reason. |
| `tldp check NAME LABEL CMD` | The first line that your shell command prints. It is red when the command ends with another exit code than 0. Quote `CMD` as one argument. |
| `tldp uncheck NAME LABEL` | Drops a check. The label of a PR is `REPO#NUM`. |
| `tldp changed NAME` | For the agent, in the background: ends when a check changes, also if that was since its last run, and prints what changed. |

`pr`, `ci` and `deploy` need GitHub's [`gh`](https://cli.github.com), logged in.

```bash
tldp pr cards acme/api#7
tldp ci cards acme/api release
tldp check cards "version on staging" 'curl -fsS https://staging.example.com/version'
```

### Steps and proof

`ID` is the word after `^` at the end of a step, as in `- [ ] Tests pass ^tests`.

| Command | |
| --- | --- |
| `tldp prove NAME ID CMD` | The step is done when `CMD` ends with exit code 0, and not before. It runs in the folder where you ran `prove`. |
| `tldp prove NAME ID --check LABEL VALUE` | The step ticks itself when that check says `VALUE`, such as `merged`. |
| `tldp done NAME ID` | Runs the proof, and the step is done if it passes. It prints only what goes wrong. Without a proof it is only *said done*, until you accept it. A step marked `(you)` is refused. |
| `tldp answered NAME ID "WORDS"` | You answered a step marked `(you)` in the chat instead of the pane. It is done if you typed these words to the agent since the step was added, which `tldp` looks up in Claude Code's record of the session. |
| `tldp state NAME`, `tldp state --at TERMINAL` | Prints JSON for other programs: what the agent is on, what is next, and what waits for you. `TERMINAL` is the agent's, such as `$REX_BLOCK`. |
| `tldp after NAME OTHER ID` | Wakes `NAME`, through `changed`, when the agent `OTHER` is done with its step. |
| `tldp plan NAME < FILE` | Makes this Markdown the agent's list, and prints it with an id for each step. What was done stays done, if its words are the same. `[x]` counts as said done. |
| `tldp step NAME add TEXT` | Adds a step at the end, prints its id, and tells the agent if someone else adds it. If an open step says the same already, it only prints that one's id. `--done`: the work is over already, so the step is said done at once. `--after STEP` or `--section NAME` says where, `--proof CMD` or `--check LABEL VALUE` what proves it. `--you`: it waits for you, and `--open FILE` is what you have to look at. |
| `tldp step NAME start ID` | The agent is on that step now. |
| `tldp step NAME remove STEP` | Takes a step out, and tells the agent if someone else does. `STEP` is an id or words from it. |
| `tldp convert NAME` | For a pane from before v0.8: tl;dp keeps its list from now on, and the agent is told how to change it. A finished step without a proof becomes said done. The old file stays as `STATUS.old.md`. |

### Scratch pad

| Command | |
| --- | --- |
| `tldp scratch NAME TEXT` | Adds `TEXT` to the end of the [scratch pad](guide.md#scratch-pad). Nobody is woken. |
| `tldp scratch NAME` | Prints the pad. |

### Agents that lead others

| Command | |
| --- | --- |
| `tldp orchestrate NAME [TITLE]` | For the lead, before it starts the others: opens its pane and prints the line to put in their prompts. |
| `tldp join LEAD NAME [TITLE]` | For each of the others, first thing: gives it its own steps and inbox, and `LEAD` the news about it. |
| `tldp team LEAD` | Prints how they are all doing. |
| `tldp team LEAD add NAME [--pane ID] [--cwd DIR] [TITLE]` | The same as `join`, run by the lead for an agent in the terminal `ID`. |
| `tldp team LEAD drop NAME` | Lets go of one. |

### Review

| Command | |
| --- | --- |
| `tldp review NAME [--in DIR] [DIFF ARGS]` | Comment on the agent's changes. `--in` reviews another folder, and the rest goes to `git diff`, such as `main..HEAD`. |
| `tldp trees NAME [DIR...]` | Lists the worktrees that a review offers, or declares them, for agents other than Claude Code. |
| `tldp trees NAME --auto` | Forgets the declared ones. |

### The tool itself

| Command | |
| --- | --- |
| `tldp upgrade` | Installs the latest release over this one. Open panes restart by themselves and come back to the step, tab or agent you were on; one waits while you type or have a menu open. `wait` and `changed` go on as the new version too. |
| `tldp config` | Prints the keys and themes, and says what is wrong with `init.lua`. |
| `tldp skill` | Prints the skill that teaches an agent to use tl;dp. |
| `tldp badge [NAME] [--icon FILE \| --logo FILE] [--color #RRGGBB] [--material glass\|leather] [--out FILE]` | Makes a "Built with tl;dp" badge. See [Badges](badges/README.md). |
| `tldp --version`, `tldp -V` | Prints the version. |
| `tldp --help`, `tldp -h` | Prints the short help. |

## Keys in the pane

`space` shows them in the pane, with what each does now. The name is what [`tldp.bind`](#initlua) takes.

| Key | Name | |
| --- | --- | --- |
| `n` | `note` | write the agent a note |
| `r` | `review` | review its changes |
| `g` | `go` | go to the agent's terminal |
| `p` | `poke` | type a line into its terminal, when it isn't listening |
| `f` | `agents` | find an agent of the same team |
| `x` or `enter` | `step_tick` | tick or untick the chosen step |
| `y` | `step_approve` | approve the chosen step, or answer the agent's question |
| `a` | `step_after` | add a step after it |
| `b` | `step_before` | add a step before it |
| `c` | `step_comment` | tell the agent something about it |
| `o` | `step_open` | open the link or file in it. With no step chosen: in the first one that waits for you |
| `X` | `step_remove` | take it out |
| `A` | `accept_done` | accept every step that is only said to be done; `x` accepts one |
| `C` | `clear_done` | clear all finished steps; again to undo |
| `d` | `done` | show finished work, by section |
| `s` | `scratch` | open or close the scratch pad |
| `e` | `scratch_edit` | edit it |
| `w` | `browser` | in Rex: open rex-browser on your device, on the agent's page |
| `W` | `browser_small` | show or hide the live picture of that page |
| `Q` | `browser_close` | close the agent's page |
| `space`, `:` or `?` | `panel` | the menu |
| `t` | `theme` | try the themes |
| `R` | `reload` | read `init.lua` again |
| `q` | `quit` | close the pane |
| `down` or `j` | `next_step` | next step |
| `up` or `k` | `previous_step` | previous step |
| `right` or `tab` | `next_tab` | next tab |
| `left` or `shift+tab` | `previous_tab` | previous tab |
| `1` to `9` | `tab_1` to `tab_9` | that tab |
| `pagedown` | `page_down` | scroll down |
| `pageup` | `page_up` | scroll up |
| `home` | `top` | to the top |
| `end` | `bottom` | to the bottom |
| none | `look` | try the looks: `glass`, `quiet` and `plain` |
| none | `browser_done`, `browser_no` | say in the pane that you did what the agent asked for in the browser, or can't |
| none | `refresh` | run every check now |
| none | `convert` | let tl;dp keep the steps, in a pane from before v0.8 |
| none | `upgrade` | install the latest release |
| none | `down`, `up` | scroll one line |

`Esc` goes back from everything. The mouse works too: see [Mouse](guide.md#mouse).

## Keys in a review

| Key | |
| --- | --- |
| `j` `k` `↑` `↓` | move |
| `ctrl+d` `ctrl+u` | half a page |
| `g` `G` | top, bottom |
| `[` `]` | previous, next change |
| `tab` `shift+tab` | next, previous file, and unfold it |
| `{` `}` | previous, next file, as it is |
| `f` or `ctrl+p` | find a file by a few letters of its name |
| `/`, then `n` `N` | search, next, previous |
| `c` | comment on the line, file or selection; on a comment, edit it |
| `v` | select lines, then `c` |
| `a` | comment on the whole change |
| `x` | delete the comment |
| `r` | mark the file reviewed; it comes back if the agent changes it |
| `space` | fold or unfold the file |
| `b` | files as a tree at the left, or on top |
| `t` | side by side, or one column |
| `←` `→` | side by side: which side `c` comments on |
| `z` | use the whole window, or go back to the pane |
| `w` | choose another worktree |
| `R` | read the changes again |
| `s` | send the comments and close |
| `q` | close; asks what to do with unsent comments |
| `?` | these keys |

## STATUS.md

The agent's list, in Markdown. tl;dp writes it from `steps.json`. If someone edits the file, tl;dp puts it back, keeps that version as
`STATUS.edited.md` and tells the agent. `tldp plan` reads the same Markdown.

In a pane from before v0.8, without a `steps.json`, the agent edits the file itself, and so can you.

| Written | Means |
| --- | --- |
| `# Title`, then plain text | what the work is about, in a box at the top |
| `## Heading` | a section, with its own tab |
| `- [ ] step`, `- [~] step`, `- [?] step`, `- [x] step` | open, being worked on, said done, done. Indent one to put it under another |
| `(you)` in a line | it waits for you: shown in yellow, counted as "for you", and first in **Now** |
| `^id` at the end of a step | its name for the commands; the pane hides it. A step without one gets `^s1`, `^s2` and so on |
| `## Waiting on` | what the work waits for |
| `## Scheduled` | what is planned; what Claude Code schedules is added by itself |
| `## Log`, `## History` | left out of the overview |
| `api#12`, `owner/api#12`, a URL, `[text](URL)` | a link |
| `/full/path/cut.mp4`, `~/cut.mp4`, `[cut](/full/path/my cut.mp4)` | a link to a file |

## init.lua

`~/.config/tldp/init.lua`. `tldp config` checks it, and `R` in the pane reads it again. Start from
[the example](../examples/init.lua).

| Setting in `tldp.set{ }` | Values | Default |
| --- | --- | --- |
| `prefix` | a key that the built-in keys move behind, such as `"ctrl+a"` | none |
| `theme` | `terminal`, `tokyo-night`, `catppuccin`, `gruvbox`, `mono` or your own | `terminal` |
| `look` | `glass`, `quiet`, `plain` | `glass` |
| `appearance` | `auto`, `light`, `dark` | `auto` |
| `review` | `builtin`, `editor`, `tuicr` | `builtin` |
| `side_by_side` | `true` opens reviews side by side | `false` |
| `notify` | `false` turns notifications off | `true` |
| `mouse` | `false` leaves the mouse to the terminal | `true` |
| `updates` | `false` stops asking GitHub once a day for a newer release | `true` |
| `old_after` | minutes until the pane shows how old the steps are; `0` never does | `10` |
| `accept_after` | minutes until an open pane accepts a step that is only said to be done; `0` never does | `60` |

| Function | |
| --- | --- |
| `tldp.set{ ... }` | changes settings |
| `tldp.bind(key, action, args)` | binds a key to an action's name or to a function. Keys look like `"ctrl+t"`, `"R"`, `"f5"` or `"prefix+g>g"` |
| `tldp.unbind(key)` | frees a key |
| `tldp.unbind_all()` | frees all of them, to start from nothing |
| `tldp.action{ name, title, detail, run }` | adds an action of your own to the menu |
| `tldp.theme(name, { ... })` | adds a theme. `extends` names the one it starts from; `light` and `dark` hold what differs. Roles: `text` `title` `dim` `good` `warn` `bad` `alarm` `accent` `link` `bg` `hover` |

`run`, and a function given to `bind`, gets a `ctx`:

| | |
| --- | --- |
| `ctx.name`, `ctx.dir` | the pane and its folder |
| `ctx.cwd` | the agent's folder |
| `ctx.agent`, `ctx.state` | which agent it is, and its state, such as `idle`, `working` or `blocked` |
| `ctx.listening` | whether a note wakes it now |
| `ctx:note(text)` | sends the agent a note |
| `ctx:say(text)` | shows a message in the pane |
| `ctx:run(action, args)` | does another action |

## Environment

| Variable | |
| --- | --- |
| `TLDP_HOME` | where the folders of the panes are, instead of `~/.agent_scratchpad` |
| `TLDP_CONFIG` | the config file, instead of `~/.config/tldp/init.lua` |
| `TLDP_FROM` | who a note or a changed step is from |
| `TLDP_PROOF` | set for the command of a proof: where it can leave a PNG of what it saw. `o` on the step then opens that |
| `VISUAL`, `EDITOR` | the editor for the scratch pad and `review = "editor"`; without them Neovim, or else vi |

## Files

A pane is a folder, `~/.agent_scratchpad/NAME/`:

| File | |
| --- | --- |
| `steps.json` | the steps, as tl;dp keeps them |
| `STATUS.md` | the steps that are left, to read |
| `DONE.md` | the finished steps, to read |
| `INBOX.md` | every note, oldest first |
| `SCRATCH.txt` | the scratch pad |
| `checks.tsv` | the checks: a label, a tab and a shell command per line |

What starts with a dot there is tl;dp's own. To remove a pane for good, close it and delete its folder.

## Exit codes

| Code | |
| --- | --- |
| `0` | it worked |
| `1` | it didn't, and the reason is printed |
| `3` | from `note` and `step`: it is saved, but nothing is listening, so the agent sees it later |
