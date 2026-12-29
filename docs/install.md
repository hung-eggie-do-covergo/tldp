# Set up tldp for your agent

These are instructions for a coding agent. The user pasted a prompt that sent you here. Follow the steps in order, and ask
before you change any file that already exists.

## 1. The tool

Run `tldp --version`. If it isn't found, show the user this command and run it once they agree:

```bash
curl -fsSL https://raw.githubusercontent.com/hung-eggie-do-covergo/tldp/main/install.sh | sh
```

It downloads the latest release and checks it against the release's checksums. If `~/.local/bin` is not in the user's PATH,
tell them what to add to which file, and write `~/.local/bin/tldp` for `tldp` in every step below, the hook included.

## 2. The skill

Pick the folder that your harness reads skills from:

| Harness | Folder |
| --- | --- |
| Claude Code | `~/.claude/skills` |
| Codex, Cursor, Gemini CLI | `~/.agents/skills` |
| OpenCode | `~/.config/opencode/skills` |
| another | its own docs say; without skills, use its global instructions file, such as `AGENTS.md` |

Then, with that folder as `DIR`. An older `tldp/SKILL.md` there can be replaced without asking:

```bash
mkdir -p DIR/tldp && tldp skill > DIR/tldp/SKILL.md
```

Without skills, add this line to the instructions file instead: "For long tasks, or when the user wants a status pane, run
`tldp skill` and follow it."

## 3. A hook, only if you need one

`tldp wait` runs in the background, and its exit should wake you. **Claude Code and OpenCode do this, so they need no
hook.** If your harness also tells you when a background command ends, you are done. The hook below still helps there: it
delivers notes at the user's next message when no `wait` runs.

If not, or if you can't tell, offer the user a hook that shows you unread notes each time they send a message. It runs
`tldp inbox`, which prints new notes for this terminal's pane, or nothing, and never waits.

For Codex, merge this into `~/.codex/hooks.json`, keeping what is there. The user then has to trust it with `/hooks`.

```json
{
  "hooks": {
    "UserPromptSubmit": [{ "hooks": [{ "type": "command", "command": "tldp inbox" }] }]
  }
}
```

For another harness, read its hook docs and use the event that runs before a prompt and can add text to it. If there is none,
or its docs can't be read, skip this: the user can press `p` in the pane to poke you.

If your harness can run a hook after it compacts or resumes a session, offer `tldp recall` there too: it tells you which pane
you have and what is still open. For Claude Code, see [the guide](guide.md#after-a-compaction).

## 4. Check

- `tldp ls` runs without an error.
- `DIR/tldp/SKILL.md` is not empty, or the instructions file has the line.
- With a hook: `tldp inbox` exits without an error. It prints nothing yet, because there is no pane.

Tell the user what you installed and where, that a new session may be needed to load the skill, and that they can now say
"open a tldp pane for this". In tmux, Rex and herdr the pane opens
by itself; elsewhere the user runs the `tldp render NAME` you give them in a second terminal.

To undo it all, delete `DIR/tldp` and `~/.local/bin/tldp`, and take out only the lines you added to the hooks, instructions and
shell files.
