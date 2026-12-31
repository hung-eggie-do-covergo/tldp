<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/banner-dark.svg">
  <img src="docs/banner-light.svg" alt="tl;dp: too long; didn't poke. The humane agent interface" width="100%">
</picture>

# tl;dp

**A side pane for your coding agent. It wakes the agent when CI or a review comes in, and pokes you when it's your turn.**

It sits beside Claude Code, or another coding agent, in tmux, herdr or Rex. You keep working with the agent as you do now.

![Claude Code on the left, tl;dp beside it on the right. Claude pushes a PR and stops. CI fails, tl;dp wakes Claude, and it finds the cause, fixes it and pushes. CI passes, and tl;dp shows the one thing left for you: merge it.](docs/demo.gif)

## Why

**The model has never been the bottleneck.**

As LLMs get better and better, the bottleneck keeps moving away from the strength of the model, and toward how much a human
mind can take in during review.

Ever had your agent come at you with a wall of text, and all you could think was "tl;dr"?

You asked for one small change. You got a plan, a play-by-play, a summary and a summary of the summary. Somewhere in there
was a question for you. You scrolled past it, and the agent sat waiting while you got a coffee.

People working with coding agents [tune out as the task goes on](https://arxiv.org/abs/2603.14225), and
[longer answers only feel more convincing](https://arxiv.org/abs/2401.13835).

So tl;dp shows what is done, what is running and what needs you, and gives you a poke when it's your turn.

Hence the name: too long; didn't poke.

## Poke, not cron

A long task is mostly waiting: for CI, a review, a deploy. So you keep coming back to type "continue". Or you put the agent on
a timer, and it spends a turn every few minutes to find out that nothing happened.

With tl;dp, you hand over the whole job once:

```text
Open a tldp pane and list the steps. Move these six services to the new logger, one PR each: get CI green,
answer the review, then start the next one. Ask me before you merge.
```

The agent works down its list, and stops when it has to wait. Waiting costs no tokens. When CI finishes or a review comes in,
it gets a poke, deals with it and goes on to the next step. You get a poke only when a step needs you.

Think of it as a pipeline for information: CI, reviews and notes go in, the agent deals with what it can, and only what needs
you comes out.

One real run, for a change across three repos with a PR in each:

| | |
| --- | --- |
| 13:02 | CI passes on the last PR. The agent wakes, and asks to request review. |
| 13:06 | **You press `y`.** It marks the PRs ready and posts the review requests. |
| 13:11 | Two review comments on one PR. It wakes, fixes one, answers the other and pushes. |
| 13:13 | Six more on the other two. It fixes four, and explains why it left two alone. |
| 13:16 | Everything is pushed and answered. It waits for CI and the reviewers again. |

Eight review comments in five minutes, for one key press.

## The list outlives the context

A long session gets compacted, or you clear it to start fresh. The agent forgets; the pane doesn't. Its steps, checks, notes
and scratch pad are files on disk, and the moment Claude Code compacts, clears or resumes, tl;dp tells the agent which pane is
its own and what is still open. It picks up at the next step, and you don't explain the job twice.

So clear as often as you like: a fresh context for the agent, the same list for you.

## What you get

- **An agent that wakes itself** when CI, a PR or any command you watch changes.
- **A poke for you** when it needs an answer, or your PR has news.
- **Everything at a glance:** what the work is about, steps, PRs, checks and scheduled tasks.
- **A list that survives `/clear`** and compaction: the agent is told its open steps again and goes on.
- **Answer its questions** and permission prompts from the pane.
- **Notes** to the agent, from you or from another agent.
- **A scratch pad** you share with it, for the links and commands you keep looking up.
- **Agents that lead agents.** One pane shows every agent yours delegated to. Open one to change its steps, or jump to its
  terminal. The lead hears when one finishes or gets stuck, and one agent can wait for another's step.

### A checklist you can answer

Untick a step to have it checked again, add one, or approve one. Give a step a command, and it is done when that passes. What the
agent only says is done is shown as just that.

![Unticking a step with a reason, and the agent finds the bug. Adding a step after another. Approving the step that waits for you, which types your yes into the agent's terminal.](docs/steps.gif)

### Code review in the terminal

Comment on a line or a selection. Your comments go straight to the agent, and the next review opens only what changed.

![Choosing a worktree, commenting on a line and on a selection, viewing side by side, marking files reviewed and sending. The agent wakes, fixes both, and the second review opens only the file that changed.](docs/review.gif)

### Your agent's browser, live in the pane

Watch the page it works on, open it on your iPad with a click, and answer when it needs you to sign in. Only in Rex, with
[rex-browser](https://github.com/hung-eggie-do-covergo/rex-browser). [How they work together](docs/guide.md#the-browser)

![An agent books a table on a website, and the pane shows the page live with the agent's cursor. The page asks for a sign-in. You press Done in the pane, and the agent goes on and books the table.](docs/browser.gif)

## Install

On macOS or Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/hung-eggie-do-covergo/tldp/main/install.sh | sh
```

Or download it from the [releases](https://github.com/hung-eggie-do-covergo/tldp/releases), or build it with
[Go](https://go.dev/dl/) 1.21 or newer: clone this repo and run `make install`.

This puts `tldp` in `~/.local/bin`, and teaches Claude Code to use it, if you have that. The pane says when there is a newer
release; `tldp upgrade` or a click installs it, and open panes restart as that by themselves.

To have the agent [keep its list across a clear or a compaction](#the-list-outlives-the-context), and keep listening for
notes, run `tldp hooks`. It adds two hooks to your Claude Code settings ([what they do](docs/guide.md#after-a-compaction)).

### Set up your agent

For Codex, Cursor, Gemini CLI, OpenCode or any other, paste this into it. It installs the skill, a hook if that agent needs
one, and `tldp` itself if it's missing:

```text
Fetch and follow the instructions from https://raw.githubusercontent.com/hung-eggie-do-covergo/tldp/main/docs/install.md
```

PR, branch and deployment checks also need GitHub's [`gh`](https://cli.github.com).

## Use

In Claude Code, type `! tldp`, or ask the agent to open a pane. Then, in the pane:

| Key | |
| --- | --- |
| `n` | write the agent a note |
| `r` | review its changes |
| `g` | go to the agent |
| `↑` `↓` | choose a step, then tick, untick, approve, comment or add one |
| `←` `→` | switch tabs |
| `space` | menu with everything else |

To watch something, tell the agent, or do it yourself:

```bash
tldp pr NAME owner/repo#123                  # a pull request
tldp ci NAME owner/repo main                 # a branch
tldp check NAME deploy 'any shell command'   # anything else
tldp all                                     # every agent, those that need you first
```

It follows you to wherever your terminal goes. Here an agent on a Mac, with its pane, in Rex on an iPad:

<img src="docs/ipad.jpg" alt="An iPad with a keyboard. On the left Claude Code edits a script. On the right tl;dp lists the steps, with four of them highlighted because they wait for the user. Beside it a handheld console, behind it a Kirby plush with a snorkel." width="100%">

## Make it yours

Keys, themes and your own actions, in a small Lua file. See the [example](examples/init.lua).

Already use [tuicr](https://github.com/agavra/tuicr) for reviews? `tldp.set{ review = "tuicr" }` opens it instead, and your
comments still wake the agent. `"editor"` opens the diff in your `$EDITOR`.

![Listing every pane, running your own action from the menu, and trying themes](docs/yours.gif)

## More

- **[The guide](docs/guide.md)** explains how it works: waking, steps, review, leading agents, terminals and safety.
- **[The reference](docs/reference.md)** lists every command, key, setting and file.
- **[How it works](docs/design.md)** explains the design: the files, waking, checks, proof and limits.

## Built with tl;dp

<a href="https://satchelmd.app/?from=tldp"><img src="docs/badges/satchel.svg" alt="satchel.md, built with tl;dp" height="66"></a>
<a href="https://pcaptr.com/?from=tldp"><img src="docs/badges/pcaptr.svg" alt="PCaptr, built with tl;dp" height="66"></a>

Built something with it too? [Make a badge](docs/badges/README.md) in your project's own colours.

<a href="https://github.com/hung-eggie-do-covergo/rex-browser"><img src="docs/rex-browser.png" alt="Better with Rex Browser. See the page your agent is on, and step in when it needs you. The pane shows a live picture of a sign-in page, with Done and Can't beside it." width="100%"></a>

<sub>The first GIF is a real Claude Code session, sped up, on a made-up project with a stand-in for GitHub. The others show the
real tool with a scripted agent, and the browser one a made-up website. Checks run more often than they normally do. The last picture is drawn from the real pane and browser, on a made-up website. [Apache 2.0](LICENSE) licence.</sub>
