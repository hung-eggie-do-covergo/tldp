# How tl;dp works

The design of the tool, for whoever wants to change it, or to know what it does on their computer. To use it, read
[the guide](guide.md); to look something up, [the reference](reference.md).

[In short](#in-short) · [Principles](#principles) · [The folder](#the-folder) · [Waking an agent](#waking-an-agent) · [Checks](#checks) · [Proof](#proof) ·
[Terminals](#terminals) · [Your answers](#your-answers) · [Leading agents](#leading-agents) · [Claude Code's record](#claude-codes-record) ·
[Review](#review) · [Drawing](#drawing) · [init.lua](#initlua) · [Upgrades](#upgrades) · [The code](#the-code) · [Limits](#limits)

## In short

tl;dp is one program without a server. Everything it knows about a task is in a folder of plain files. The agent, the pane and you
each run `tldp`, and they meet in that folder.

```mermaid
flowchart LR
  agent["Agent's terminal"] -- "tldp plan, step, done" --> status["steps.json"]
  status --> pane["Pane"]
  you["You"] -- "keys" --> pane
  pane -- "ticks, adds, removes" --> status
  pane -- "notes" --> inbox["INBOX.md"]
  inbox --> wait["tldp wait"]
  checks["checks.tsv"] --> pane
  checks --> changed["tldp changed"]
  wait -- "ends, which wakes it" --> agent
  changed -- "ends, which wakes it" --> agent
  pane -- "approvals and answers, typed" --> agent
```

The central idea is how an agent is woken. A coding agent can't be called, but some, such as Claude Code, are told when a command
they run in the background ends. So `tldp wait` does nothing until there is a note, prints it, and ends.

## Principles

- **Facts, not guesses.** What the pane shows comes from exit codes, files, GitHub and the terminal. No language model is asked.
  Where tl;dp has to infer something, as in tmux, the pane says "seems".
- **Files you can read.** An agent needs no library: it edits Markdown. Without tl;dp, the folder is still a readable list.
- **No server.** Nothing has to be started first or kept running: there are only the panes you open and the commands your agents wait on.
- **Better twice than never.** Text is printed before it is marked as read. If a program dies between the two, the agent gets the
  note again instead of missing it.
- **Quiet unless it matters.** An agent is woken for what it has to act on, not for what it caused itself.
- **Only you can approve.** Any program can write a file. So a note is information, and a yes is typed into the agent's terminal.

## The folder

`~/.agent_scratchpad/NAME/`, or in `TLDP_HOME`. A folder with an `INBOX.md` and a `STATUS.md` is a pane; there is no other list.

| File | |
| --- | --- |
| `steps.json` | the steps: words, id, state, whose it is, and since when |
| `STATUS.md` | the steps that are left, as Markdown, written from it |
| `DONE.md` | the finished steps, written from it |
| `INBOX.md` | the notes, only ever added to |
| `SCRATCH.txt` | the scratch pad, written by the user and the agent |
| `checks.tsv` | a label, a tab and a shell command per line |
| `.inbox_read` | how many bytes of the inbox were read |
| `.agent.json` | the agent's terminal, its folder and its Claude Code session |
| `.view.json` | the terminal that the pane was opened in; `.block` has only its id |
| `.path` | the agent's `PATH`, so that checks find the same programs |
| `.seen.json` | what each check said when the agent last heard |
| `.broken.json` | which checks fail, for other panes that show this agent |
| `.proofs.json` | what proves each step, and when that passed |
| `.review.json` | comments you haven't sent, and which files you reviewed |
| `.trees.json` | worktrees that an agent declared |
| `.lead` | the agent that leads this one |
| `.reminded` | how far the list was at the last reminder |
| `.lock`, `.wait.lock`, `.changed.lock` | see below |

**Writing.** Changes to the steps, the inbox mark, checks and proofs take a lock on `.lock` (`flock`), one program at a time. The files that
others read while they change, such as `STATUS.md` and `checks.tsv`, are written under another name and then renamed, so nobody reads half a file.

**Changing a step.** The agent can change the list at the same moment as you. So a key doesn't write back what the pane had read: it reads
the list again, finds the step by its words and its section, nearest to where it was, and changes only that. If the step is gone, or was ticked
meanwhile, the pane says so and changes nothing.

**Listening.** `wait` and `changed` hold a shared lock for as long as they run. To know whether an agent listens, the pane tries
to take that lock. The system frees it when a program ends, however it ends, so the answer is never out of date.

## Saying little

What an agent prints stays in its context, and every later turn pays for it again. So a command that works says nothing, or only a new id. A proof's
output shows only when it fails, and then its end. A step can be named by a few of its words, so that nobody prints the list to find an id, and
`tldp list` gives only what is left, and so does `STATUS.md`: an agent that prints the file anyway pays for the open steps, not for all it ever did.
The reminder is one line.

A `tldp` from before `STATUS.md` got shorter would take the shorter file for an edit by hand and put it back, and `wait` and `changed` can run for
days. So after an upgrade the file stays whole until no such process is left: `tldp` asks `ps`, and the ones that know the shorter file leave their
number in `.short-by`. Once that is so, an empty `.short` says it for good.

The same goes for what an agent writes. A step that is open already isn't added a second time, and `step add --done` records finished work in one
command, so that it doesn't stay in the list as open.

## Knowing the terminal

An agent's terminal is known from what Rex, tmux or herdr put in its environment. A Claude Code session that was moved to the background is an
exception: it has the environment of its helper, which another agent may have started. For those, `tldp` finds the session that shows it in
Claude Code's records, and reads that one's environment. If there is none, the terminal is unknown: nothing is linked to it, and a note is
signed "an agent". An approval is typed into a terminal, so a guess could give it to the wrong agent.

A terminal holds one agent. When an agent starts to listen as one pane, any other pane that was linked to its terminal lets go, and shows that its
agent is gone.

## Waking an agent

`tldp wait` looks every 5 seconds. It ends when `INBOX.md` is longer than what was read. The mark is a position in the file and moves
under the lock, so the next `wait` goes on where the last one ended. A running `wait` goes by the place where it started, not by the mark: if
something else takes a note meanwhile, the agent still hears it. Two of them can both return a note, since twice is better than never.

`.inbox_taken` keeps when each part of the inbox was taken. "Picked up" means that a `wait` or `inbox` printed it. What follows is worked out from
the time of `STATUS.md` and from notes going back, so it says "list changed since" and not "done".

It also ends, with a reason, if the pane was removed, if its agent has exited (Claude Code puts its process number in `CLAUDE_PID`), or if the
agent now runs in another terminal. Otherwise an abandoned `wait` could take a note that was meant for the next one.

`wait` can remind the agent as well:

- **It has been idle for 5 minutes with steps left**, no `changed` is running, and nothing is marked `[~]` or nothing `(you)`.

A second reminder doesn't wake it: **you wrote to it, and 5 minutes later it hasn't changed its steps.** When you wrote comes from Claude Code's
record. A wake-up costs a whole turn with the whole conversation, so this line comes with what the agent reads anyway: its next note, or what its
next `tldp` command prints.

`.reminded` keeps what was ticked at that moment. The next reminder comes only after that has changed, so an agent that leaves
something open on purpose isn't asked over and over.

A compaction can make an agent forget that it has a pane. `tldp recall`, run by a hook, finds the open pane that belongs to this terminal and prints what is open.

## Checks

A check is a shell command, and the first line it prints is its value. `tldp pr`, `ci`, `deploy`, `url`, `after` and a led agent are checks too:
each writes a line into `checks.tsv` that runs a hidden command, such as `tldp pr-state acme/api#7`. So there is one way to run, store,
show and report all of them.

Up to 8 run at once, every minute. A command of yours gets 45 seconds; then it is stopped with everything it started. GitHub is asked through `gh`,
so tl;dp never sees a token. A merged PR is final and isn't asked about again.

**Errors.** One failed run proves little: the network may have been away. The last good value stays until 5 runs in a row fail.

**News.** `tldp changed` compares each value with `.seen.json`, which is on disk so that a change between two runs isn't lost. Not every
change is worth waking for:

| | Wakes the agent | Doesn't |
| --- | --- | --- |
| PR | approved, changes requested, new comments, checks passed or failed, conflicts, merged | checks that start, which a push causes; threads being resolved |
| CI, deployment | the result | that it is running |
| your command | any other value | one kind of "still running" after another |
| led agent | finished, stopped, exited, needs you | progress |

Your own notifications about checks are fewer: what is broken, approved or merged, and new comments. None come while you are looking at the pane.

The pane and `changed` each run the checks for themselves, because either can be there without the other.

## Proof

A step ends in an id, such as `^tests`, and `.proofs.json` says what proves it. `tldp done` runs the command and records the time if its exit
code is 0. A proof that is a check is recorded when the check says the right value.

An open pane accepts a step that has been "said done" for an hour (`accept_after`): half of all finished steps had no proof and no tick, and a
list that stays half unsettled tells you nothing. Only the pane does it, so it never happens while nobody could have looked.

There is no command that lets an agent call an unproved step done: `tldp done` makes it "said done", and `tldp plan` reads `[x]` as that. A plan
also can't approve a step, or take over one that is yours. When you answer such a step in the chat, `tldp answered` settles it with your words, which
have to be in a message that Claude Code recorded as typed by you after the step was added. Whether they answer that step is the agent's
reading, so the pane shows them. It records an answer and approves nothing. A step that is opened again loses its pass.

With a pass goes the id of the git tree that the folder held, new files included, built with a temporary index and object folder. The
pane builds it again every minute. Another id means "code changed since". A commit alone doesn't change it.

The pane, `wait`, `changed` and `team` compare `STATUS.md` with `steps.json` when they look, and put an edited file back.

**Older panes.** Without a `steps.json`, `STATUS.md` is the list, and the agent edits it. There a step that is ticked without a pass is
unticked afterwards, and an agent's tick on a step without a proof counts. `tldp convert` ends that.

Your own tick is recorded as yours and needs no proof, and a check can't tick again what you unticked. If the agent replaces a proof, the old pass
no longer counts, and the pane says that it changed.

It shows that a command passed, not that the command is a good one. That is why the pane shows the command.

## Terminals

tl;dp drives the terminal through the program that is already there: `tmux`, `rex` or `herdr`. Each tells its panes who they are in environment
variables, and that is how a command knows where it runs. If several do, tmux wins, since it is the one that runs inside the others.

| | Rex | herdr | tmux |
| --- | --- | --- | --- |
| Is it working? | the agent reports it to Rex | herdr reports it | guessed: the screen changed since the last look |
| Is it asking something? | reported | reported | read off its screen |
| Has it exited? | nothing reported, and a shell in front | no agent there | a shell in front |
| Typing | with Enter | with Enter | without Enter |

**Questions.** When an agent asks, its screen is read from the bottom up: numbered answers, with a cursor on one of them, below some text. That is
shown in the pane. To answer, tl;dp moves the agent's own cursor with arrow keys, and reads the screen again after each. It presses Enter only
if it is still the same question and the cursor is on the answer you chose.

**Links.** Rex sends a page or file to the computer that shows the pane. Elsewhere, over SSH, the address goes to your clipboard through the terminal
(OSC 52). Only file types that are for viewing are opened.

## Your answers

| | How it reaches the agent | Why |
| --- | --- | --- |
| tick, untick, add, remove, comment, review | the list changes, and a note says what is expected | it is information |
| approve | typed into the agent's terminal | the agent can take it as yours |
| answer to a question | keys, pressed in its terminal | it is the agent's own dialog |

Each note says what to do, not only what changed. After an untick, for example: check the real result again, not your memory of it.

Nothing is typed while the agent is asking something, since Enter could accept it, or after it has exited, since a shell would run the text.

## Leading agents

An agent that is led has a normal pane with a `.lead` file, and is a check of its lead. So a lead hears of its agents through the same
`tldp changed` as of a PR. Checks on agents cost nothing to run, and are looked at every 5 seconds instead of every minute.

The state is worked out from facts: whether its terminal is busy, how many steps are ticked, whether something listens. "Stopped with 2 steps
open" means idle, steps left, and nothing that will wake it.

`tldp all` is the same view, with every pane on the computer in it.

## Claude Code's record

Claude Code writes each session to a file on your disk. tl;dp reads it, never changes it, and sends it nowhere. Three things come from it:

- **what is scheduled**, from the results of its scheduling tools;
- **when you last wrote**, for the reminder;
- **which worktrees it changed**, for a review.

A worktree counts if the agent edited a file there or worked from there, or if something in it changed during a command that named it. One that
it only looked at is left out. For the schedule, only what was added since the last look is read.

This format isn't documented and can change. Without the record these three are missing, and the rest works.

## Review

The diff is what `git diff` gives from where the branch left main, plus new files. A comment keeps the text of its line, so that it stays
with the line when the agent changes the file, or says that its line is gone. A file counts as reviewed by a hash of its diff, so it comes
back only if that diff changes. Your comments go out as one note, with file and line numbers.

## Drawing

The pane has no user interface library. A frame is a list of lines, made from what is known at that moment, up to 5 times a second or at once after a key.
Only lines that differ from the last frame are sent to the terminal.

Two loops run in the background: one runs the checks every minute, the other looks at the agent and the files every 5 seconds. A lock keeps
them from changing anything during a frame.

What you can click is marked in the lines with invisible codes. They are read back from the finished frame, so what lights up is
exactly what was drawn.

The live picture of the agent's browser is a real image over the text (kitty's graphics codes, which Rex takes). The frame leaves its place
empty, and the picture only shows while all of that place is free, so a menu is never covered. The pane asks rex-browser for the page
once a second over its private socket, and only sends a picture that changed.

Colours are mixed from the background that your terminal reports (OSC 11).

Control characters are taken out of all text from outside, such as notes, screens and command output, so none of it can control your terminal.

## init.lua

Lua runs inside tl;dp ([gopher-lua](https://github.com/yuin/gopher-lua)), so there is nothing to install. The file gets 5 seconds. If it has a mistake, all
of it is left out: the pane uses its defaults and shows the error. Keys are bound after the whole file has run, so the
prefix can be anywhere in it.

It is a program, not a sandbox: it can run commands as you.

## Upgrades

Once a day, for all panes together, tl;dp asks GitHub which release is the latest. That request says nothing about you beyond what any
download does. The answer is kept in `.latest`, next to the panes' folders. `updates = false` stops it. Your checks and `tldp upgrade` are the only other things that use the network.

`tldp upgrade` runs the installer that is built into the program, which compares the download with the release's checksums. Open panes notice that their file was replaced, and that the new one
runs. They then start it in their own place (`exec`), in the same terminal, once you aren't in the middle of something.

## The code

Go, with three modules from others: Lua, `x/sys` and `x/text`. Commands are in the main folder; what they share is in `internal/`:

| Package | |
| --- | --- |
| `store` | the folder: files, notes and locks |
| `status` | keeps the steps, writes `STATUS.md`, and enforces proofs |
| `checks` | runs the checks, and tells news from noise |
| `mux` | Rex, tmux and herdr, and the agent in a terminal |
| `team` | agents that lead and are led |
| `session` | Claude Code's record |
| `browser` | the agent's page in rex-browser |
| `git` | worktrees and diffs |
| `pane` | the pane |
| `review` | the review |
| `screen` | the loop that draws, and handles keys and clicks |
| `ui` | keys, mouse, colours, links and what both screens draw |
| `config` | `init.lua` |
| `release` | which version is the latest |
| `proc`, `cli`, `str` | running commands, ending them, and text |

`go test ./...` runs the real commands in temporary folders, and drives a private tmux server with a pretend agent in it. GitHub, Rex and herdr aren't
called. A release is built and published by GitHub Actions when a version is tagged.

## Limits

- **One computer.** The agent and its pane share a disk and a multiplexer.
- **Your user account is the only barrier.** Any program that runs as you can write notes, and could type into your terminals too. Proofs and typed approvals keep an
  honest agent honest; they don't stop a hostile program.
- **An edit can be lost in an older pane.** An agent's editor doesn't take the lock. If it saves `STATUS.md` in the instant between tl;dp reading and writing it, one
  of the two changes is lost.
- **Up to 5 seconds late.** Files are looked at, not watched, and checks on the outside up to a minute late.
- **tmux is a guess.** A still screen counts as idle, and a question is recognised by its shape.
- **macOS and Linux only.**
