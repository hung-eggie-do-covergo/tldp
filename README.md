<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/banner-dark.svg">
  <img src="docs/banner-light.svg" alt="tl;dp: too long; didn't poke. The humane agent interface" width="100%">
</picture>

# tl;dp

**Too long; didn't poke. Your agent writes a wall of text, and tl;dp pokes you with the one line that matters.**

It is a status pane for Claude Code and other coding agents, in tmux, herdr or Rex. It also wakes the agent when CI
finishes, a PR gets reviewed or you leave a note.

![A hotfix with four tickets and three PRs. CI fails and tl;dp wakes the agent, which fixes the test. A typed note wakes it too. PRs merge, staging updates, and the steps tick off. Then the mouse opens Now, which says what needs you and what comes next, the schedule and the tickets.](docs/demo.gif)

## Why

Ever had your agent come at you with a wall of text, and all you could think was "tl;dr"?

You asked for one small change. You got a plan, a play-by-play, a summary and a summary of the summary. Somewhere in there
was a question for you. You scrolled past it, and the agent sat waiting while you got a coffee.

It's not just you. People working with coding agents [tune out as the task goes on](https://arxiv.org/abs/2603.14225), and
[longer answers only feel more convincing](https://arxiv.org/abs/2401.13835).

So tl;dp shows what is done, what is running and what needs you, and gives you a poke when it's your turn.

Hence the name: too long; didn't poke.

## What you get

- **An agent that wakes itself** when CI, a PR or any command you watch changes.
- **A poke for you** when it needs an answer, or your PR has news.
- **Everything at a glance:** steps, PRs, checks and scheduled tasks.
- **Answer its questions** and permission prompts from the pane.
- **A checklist you can answer:** untick a step to have it checked again, add one, or approve one.
- **Notes** to the agent, from you or from another agent.
- **Code review** in the terminal. Your comments go straight to the agent.

![Choosing a worktree, commenting on a line and on a selection, viewing side by side, marking files reviewed and sending. The agent wakes, fixes both, and the second review opens only the file that changed.](docs/review.gif)

![Unticking a step with a reason, and the agent finds the bug. Adding a step after another. Approving the step that waits for you, which types your yes into the agent's terminal.](docs/steps.gif)

## Install

On macOS or Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/hung-eggie-do-covergo/tldp/main/install.sh | sh
```

Or download it from the [releases](https://github.com/hung-eggie-do-covergo/tldp/releases), or build it with
[Go](https://go.dev/dl/) 1.21 or newer: clone this repo and run `make install`.

This puts `tldp` in `~/.local/bin`, and teaches Claude Code to use it, if you have that.

### Set up your agent

For Codex, Cursor, Gemini CLI, OpenCode or any other, paste this into it. It installs the skill, a hook if that agent needs
one, and `tldp` itself if it's missing:

```text
Fetch and follow the instructions from https://raw.githubusercontent.com/hung-eggie-do-covergo/tldp/main/docs/install.md
```

PR cards also need GitHub's [`gh`](https://cli.github.com).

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
tldp check NAME deploy 'any shell command'   # anything else
tldp ls                                      # every pane and its agent
```

## Make it yours

Keys, themes and your own actions, in a small Lua file. See the [example](examples/init.lua).

![Listing every pane, running your own action from the menu, and trying themes](docs/yours.gif)

## More

**[The guide](docs/guide.md)** covers review, tabs, configuration, what works in which terminal, and safety.

<sub>The GIFs show the real tool with a scripted agent and faster checks. [Apache 2.0](LICENSE) licence.</sub>
