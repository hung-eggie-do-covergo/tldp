# tl;dp guide

[How waking works](#how-waking-works) · [What it is about](#what-it-is-about) · [Tabs](#tabs) · [Steps](#steps) · [Leading agents](#leading-agents) · [Review](#review) · [Configuration](#configuration) ·
[Terminals](#terminals) · [Safety](#safety) · [Tests](#tests)

[The reference](reference.md) lists every command, key, setting and file. `tldp --help` is the short version.
[How it works](design.md) explains the design.

## How waking works

The agent runs two commands in the background. Each one ends when something happens, and that wakes an agent that is told
when its background commands end, such as Claude Code.

- `tldp wait NAME` ends when a note arrives. It also ends once if the agent has been idle for 5 minutes with steps left and
  nothing that will wake it, when none is marked `[~]`, or none `(you)` so that you may not know it waits for you. The agent gets the lines that are still open, so it can tick what it
  forgot. It is reminded again only after it has ticked something else. This needs a terminal that shows whether the agent is
  idle: tmux, herdr or Rex.
  With Claude Code, an agent that hasn't changed its steps 5 minutes after you wrote to it is told so with its next note or
  `tldp` command, so new requests end up in the list. It isn't woken for that.
- `tldp changed NAME` ends when a check changes. After a merge, or when the steps look old, it lists the open lines too.

A note that is saved while nothing listens gives `tldp note` exit code 3, so the sender knows. The pane counts the unread ones.
`tldp sent NAME` tells the sender what became of its notes: picked up, and whether the agent's list changed or it replied since. If neither
happened within 5 minutes, the agent's pane says so too. `tl;dp` can't know whether a change was about the note.

Apart from PRs and your own commands, tl;dp can watch a branch (`tldp ci`), a GitHub deployment (`tldp deploy`) and whether an
address answers (`tldp url`).

Checks run every minute, and the first line of output is the value. Another exit code than 0 makes it red. A single failed run, such as a network error, is ignored.

If the agent isn't listening, `p` pokes it: that types a line into its terminal. It never does so while the agent is asking
you something or has exited.

An agent restarted in a new terminal links itself the next time it runs either command.

When the agent exits, or its terminal closes, its pane closes too. `tldp NAME` opens it again to read what it did, and that one
stays.

### After a compaction

When Claude Code compacts, clears or resumes a session, the agent can forget that it has a pane: its list goes stale, or it opens
a second one. `tldp recall` tells it which pane it has, what is still open and what it has to start again. `tldp hooks` adds this hook and the
next one to `~/.claude/settings.json` for you, and `tldp hooks --remove` takes them out. By hand, merge this in, keeping what is there:

```json
{
  "hooks": {
    "SessionStart": [
      { "matcher": "resume|clear|compact", "hooks": [{ "type": "command", "command": "tldp recall" }] }
    ]
  }
}
```

It prints nothing when that terminal has no open pane.

### Notes while nothing listens

An agent that forgot to start `tldp wait` again doesn't hear its notes. With this second hook it reads them at your next message
instead. `tldp inbox` prints nothing while a `wait` runs, or when there is no new note:

```json
{
  "hooks": {
    "UserPromptSubmit": [{ "hooks": [{ "type": "command", "command": "tldp inbox" }] }]
  }
}
```

## What it is about

The text right under the title in `STATUS.md`, up to the first list or heading, stays in a box at the top on every tab:

```markdown
# Save cards

Cards can be saved without a charge. Three PRs, one per service, then a test on staging.

- [x] Payment service
```

The agent writes it, and is reminded when it's missing. The box holds four lines; longer text is shown in full in **All**. A
pane of fewer than 20 lines has no box. `tldp all` shows the first line of it under each agent, or else its title.

## Tabs

- Each `## heading` in `STATUS.md` gets a tab. The first tab shows everything that isn't finished.
- **Now** is the short version: what needs you, what is broken, what is being done and what comes next.
- A section called Log or History stays out of the overview. It only has a tab, at the end.
- Switch with left and right, `Tab`, or `1` to `9`.
- Red means a check fails. Yellow means a line is marked `(you)`. The top line counts those as "for you".
- **Scheduled** comes from Claude Code's own record, so the agent does nothing for it. It warns you if the session has
  exited, because then the task won't run.

### Finished work

A section whose steps are all done, or said done, leaves the list and the tabs. One line at the bottom of the pane counts those sections, always in the
same place. In a section that still goes on, finished steps stay until there is no room for them; the line then counts them too.

Press `d` or click the line, and a list opens of every section with finished work. Type to search it, also for a step.
`Enter` or a click opens a section with all its steps, where every key works as usual: `x` on one brings it back to the list. `Esc`
goes back.

### Scratch pad

A place at the bottom of the pane for what you or the agent want at hand: an address, a command, an id. `s` or a click opens and closes it,
and `e` edits it in your `$EDITOR`, or else in Neovim or vi. Links in it can be clicked. When it is longer than a third of the pane, the rest is
in the editor.

The agent adds a line with `tldp scratch NAME TEXT`, and you can do the same from any terminal. It wakes nobody: to tell the
agent something, write it a [note](#how-waking-works). It is a plain file, so don't keep passwords in it.

## The browser

This is for [Rex](https://www.superlogical.com/rex) only. [rex-browser](https://github.com/hung-eggie-do-covergo/rex-browser)
gives your agents a real browser that you can take over from an iPad or another Mac, and the two know each other. While your
agent has a page open there, the pane shows it:

![An agent books a table on a website, and the pane shows the page live with the agent's cursor. The page asks for a sign-in. You press Done in the pane, and the agent goes on and books the table.](browser.gif)

- **A live picture of the page**, with the agent's cursor on it and what it is doing. Click it, or press `w`, and the page opens
  on the device you are at. `W` hides the picture, and `Q` closes the page when it's no
  longer needed.
- **What the agent needs from you there**, such as a sign-in, with **Done** and **Can't**. They do the same as the buttons in the
  browser, and so does ticking the step.
- **Pictures as proof.** A step that `rex-browser-do check URL TEXT` proves keeps a picture of that moment. `o` on the step opens it.

There is nothing to set up: install both, and run the agent in Rex. The live picture stays in memory and is never saved. A page with
a filled-in password field isn't shown.

## Steps

Choose a step with up and down, or click it. Each key opens a line where you can say more, `Enter` sends, `Esc` cancels.

| Key | | The agent is told |
| --- | --- | --- |
| `x` | untick | you doubt it: check the real result again, fix it, and say what it found |
| `x` | accept, on a step said done | nothing, unless you type a remark |
| `x` | tick | it's done already, by you or elsewhere: don't redo it |
| `x` | done, on a step marked `(you)` | you did your part: carry on |
| `y` | approve | go ahead with this and nothing more |
| `a` `b` | add a step after or before | there is more to do, and where it belongs |
| `a` `b`, then `Tab` to send | add and approve | the same, and it needn't ask you again when it gets there |
| `X` | remove | don't do it, and say so if work on it had started |
| `c` | comment | what you typed, and which step it is about |
| `o` | open the link or file in it | nothing |

A URL, a PR such as `api#12` or the full path of a file in a line is a link: click it, or press `o`. With no
step chosen, `o` opens the first one that waits for you, and the bar at the bottom names it. Videos, pictures, sound,
PDFs, web pages and text open. No other file does, since opening it could run it.

In Rex it opens on the computer you are looking at, also when the pane runs on another one: Rex sends the file over. It does the
same for a page on `localhost`. tmux and herdr can't send anything over: over SSH, `o` copies the address to the clipboard of
the computer you are at, if your terminal allows that.

`STATUS.md` changes at once, and the agent gets a note. An approval, `Tab` included, is different: it is typed into the
agent's own terminal, because any program can write a note, so agents don't take one as a yes. In tmux you press Enter there
yourself. It isn't sent while the agent is asking you something else: a step you add with `Tab` is then still
added, just not approved, and the pane says so.

`C` clears all finished steps out of the list; `C` again puts them back, as long as nobody has changed the list since. The
agent isn't told, since there is nothing for it to do. A finished step stays while something under it is still open.

**When the agent asks you something**, such as permission to run a command, the pane shows the question and what it is about.
Press `y`, choose with the arrows or a number, and `Enter` answers it in the agent's terminal. tl;dp first checks that the
same question is still there. Answers that need typing take you to the agent instead. In a long one, check the count of
lines left out: `g` shows them all.

When nobody has edited the steps for 10 minutes (`old_after` changes that), the progress line says how old they are. It turns yellow while the agent is
working, because then they should have moved.

### Proof

The agent can't make a step done by saying so. A step is done when its proof passes, or when you tick it. What the agent only calls done is
*said done*: it has a `◇` instead of a `✓`, and the top line counts it apart. `x` accepts one such step, `A` all of them.
A step you leave said done for an hour with its pane open is accepted by itself: you had that long to doubt it. `accept_after`
changes the hour, and `0` leaves every such step to you.

A proof belongs to the id at the end of a step, which the pane hides:

```markdown
- [ ] Tests pass ^tests
- [ ] The PR is merged ^merged
```

```bash
tldp prove NAME tests 'go test ./...'            # a command: exit code 0 is a pass
tldp prove NAME merged --check 'api#7' merged    # a check: the step ticks itself when it says this
tldp done NAME tests                             # runs the command, and ticks the step if it passes
```

- The pane shows the proof next to the step, and when it passed. A proof that was replaced says "changed".
- Your own tick or untick with `x` outweighs the proof. The step then says "your word" or "you unticked it".
- You can answer a step marked `(you)` in the chat too. The agent then runs `tldp answered NAME ID "your words"`, and the step
  says `you said "your words"`. It is refused if you didn't type them since the step was added. This needs Claude Code.
- When the agent changes its list, it is told once about each `(you)` step that is older than your last message, so that it
  settles those you answered.
- A command runs only when someone runs `tldp done`, in the folder where `tldp prove` was run. It isn't run again when
  the code changes, but in a git repository the pane then says "code changed since".
- The agent picks the command, so look at it: `true` would pass too.

### Panes from before v0.8

There the agent edits `STATUS.md` itself, so a step is done when it says so. An upgrade leaves such a list alone. A line at the
bottom of the pane then offers to let tl;dp keep the steps: click it, or choose **Let tldp keep the steps** in the menu
(`space`). `tldp convert NAME` does the same. You don't have to explain anything to the agent:

- It gets a note with the new commands, and goes on with its work.
- Its finished steps without a proof become *said done*. `A` accepts them all, if you trust them.
- The list as it was stays in the pane's folder, as `STATUS.old.md`.

A new pane needs none of this.

## Leading agents

For an agent that delegates to others, each in its own terminal. Any agent that can run a command can do both parts, and the
skill tells it to:

```bash
tldp orchestrate LEAD "the whole task"      # the lead, before it starts the others: opens its pane
tldp join LEAD NAME "what it is for"        # each of the others, first thing: gets its own steps and inbox
```

The lead can also register one that can't join:

```bash
tldp team LEAD add NAME --pane ID --cwd DIR "what it is for"
```

The lead's pane then lists its agents with their progress, what they are on and what they need from you.

- Choose one and press `Enter`, or click it: its steps open in place, and every key works on that agent. `Esc` goes back.
- `g` on a chosen agent goes to its terminal.
- `f` finds an agent by name, from the lead's pane or any of its agents': `Enter` goes to its terminal, `Tab` shows it here.

**What the lead hears.** `tldp changed` wakes it when an agent finishes, stops with steps left, exits or needs you, and not for
ordinary progress. When you change an agent's steps, or send it a note or a review, the lead gets a note about that too.
`tldp team LEAD` prints how all of them are doing.

**When one needs another.** `tldp after WEB API endpoint` wakes the agent WEB when API's step ending in `^endpoint` is done. If
that step has a proof, done means proved.

**All of them.** `tldp all` shows every agent on this machine, whoever leads it: first those that need you, then those with a
broken check, then those with unread notes. It works like a lead's pane, and `space` has the same menu. Agents that have exited
with nothing left open are left out. In tmux, "seems to ask you something" is read off the agent's screen; Rex and herdr report it.

Agents that Claude Code runs inside its own session have no terminal, so they aren't listed.

## Mouse

What you can click lights up under the pointer. Steps, tabs, PRs, links, menu rows and the keys at the bottom can be clicked, and the wheel scrolls. In a review, click a line to go to it and again to comment, drag to select lines, and click a file name to fold it.

To select text to copy, hold Shift while dragging (Option in some Mac terminals), or set `mouse = false`.

## Review

Press `r` in the pane. The review opens in its place, and `z` gives it the whole window. You see everything changed since the branch left main, new and uncommitted files included.

| Key | |
| --- | --- |
| `c` | comment on a line; `v` first to select several |
| `t` | side by side |
| `z` | whole window, or back to the pane |
| `r` | mark the file reviewed |
| `Tab` | next file; `Shift+Tab` goes back |
| `f` | find a file: type a few letters of its name, then `Enter` |
| `b` | files as a tree at the left, or back on top |
| `s` | send the comments |
| `?` | every key |

- The bar or the tree lists the files: click one to open it, or a folder to close it. tl;dp remembers which of the two you
  use. The tree needs 70 columns; below that you get the bar.
- `f` then `Enter` goes back to the file you were in before.
- In both, `✓` is reviewed, and a number is how many comments it has.
- Unsent comments are kept if you close it.
- A reviewed file comes back only if the agent changes it again.
- Lock files and other generated files start folded.
- `tldp review NAME main..HEAD` reviews something else. It takes what `git diff` takes.

**Worktrees.** tl;dp lists every worktree that Claude Code edited or worked in, or that changed while one of its commands was
using it. With several, you choose, and `w` goes back to the list. A repository it only looked at is left out. Other agents can declare theirs with `tldp trees NAME DIR...`.

**Other review tools.** `tldp.set{ review = "tuicr" }` opens [tuicr](https://github.com/agavra/tuicr). `"editor"` opens the
diff in your `$EDITOR`: type under any line, starting with `>>`, then save and quit.

## Configuration

`~/.config/tldp/init.lua`, in Lua 5.1 (built in). `tldp config` checks it.

```lua
tldp.set{ prefix = "ctrl+a", theme = "tokyo-night" }
tldp.bind("prefix+enter", "note")
tldp.theme("mine", { extends = "gruvbox", dark = { bg = "#101014" } })
```

| Setting | |
| --- | --- |
| `theme` | `terminal` (your terminal's own colours, the default), `tokyo-night`, `catppuccin`, `gruvbox`, `mono` |
| `look` | `glass` (each section on its own card, the default), `quiet` (shaded headings only, fits more), `plain` (lines) |
| `appearance` | light or dark, if your terminal doesn't report its background |
| `side_by_side = true` | start reviews side by side |
| `notify = false` | no notifications |
| `old_after = 20` | show how old the steps are after 20 minutes, not 10; `0` never does |
| `accept_after = 0` | never accept a step that is only said to be done by itself; a number is minutes, not the usual 60 |
| `mouse = false` | leave the mouse to the terminal |
| `updates = false` | don't ask GitHub once a day for a newer release |

The cards are shades of your terminal's own background, so they fit any colours. A terminal that doesn't report its background
or has no full colour gets `plain`, and so does the `mono` theme. **Change look** in the menu shows each of them on your own pane, as **Change theme** does for
themes. What you choose there lasts until the pane closes; the setting keeps it.

`TLDP_HOME` moves the task folders (default `~/.agent_scratchpad`), and `TLDP_CONFIG` the config file.

## Terminals

| | Opens beside the agent | Agent state | Poke |
| --- | --- | --- | --- |
| Rex | yes | from the agent | yes |
| herdr | yes | from herdr | yes |
| tmux | yes | guessed: a screen that keeps changing is "working" | types the text, you press Enter |
| anything else | run `tldp render NAME` yourself | no | no |

**Notifications.** Rex, iTerm2, Ghostty, WezTerm and kitty show them on the desktop, and herdr shows its own. tmux shows a
message and rings the bell; with `allow-passthrough on` it also passes them to your terminal. None appear while you are
looking at the pane.

## Safety

- **Checks are shell commands**, run every minute as you. Only add ones you would run yourself.
- **Notes are not authenticated.** Any process running as you can write one. Agents should treat a note as information, not
  as your approval for something risky. The bundled skill says so.
- **`init.lua` is a program** and runs with your permissions.

## Tests

```bash
go test ./...
```

The tmux tests use a private server and are skipped without tmux. Rex and herdr are checked by hand.
