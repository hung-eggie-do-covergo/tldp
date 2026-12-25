-- Copy to ~/.config/tldp/init.lua and keep what you like.
-- `tldp config` checks it; R in the pane reloads it.

tldp.set{
  prefix = "ctrl+a",        -- the built-in keys move behind it: ctrl+a, then n
  theme = "gruvbox",        -- terminal, tokyo-night, catppuccin, gruvbox, mono, or your own
  look = "glass",           -- cards; or quiet, plain
  appearance = "auto",      -- auto follows the terminal's background; or light, dark
  notify = true,            -- tell you when the agent needs you or a PR has news
  mouse = true,             -- click and scroll; false leaves the mouse to the terminal
  updates = true,           -- ask GitHub once a day for a newer release, and show it
  review = "builtin",       -- or editor (type in your $EDITOR), or tuicr
  side_by_side = false,     -- true opens reviews side by side
  old_after = 10,           -- show the age of the steps after this many minutes; 0 never does
}

-- Keys: "ctrl+t", "alt+left", "R", "f5", or a sequence such as "prefix+g>g".
tldp.bind("prefix+enter", "note")
tldp.bind("ctrl+t", "theme", { name = "mono" })
tldp.unbind("prefix+t")

-- Your own actions show up in the command panel.
tldp.action{
  name = "ship",
  title = "Tell the agent to ship it",
  run = function(ctx)
    if ctx.state == "blocked" then return ctx:say("it is waiting for an answer first") end
    ctx:note("Looks good. Commit, push and open the PR.")
  end,
}
tldp.bind("prefix+s", "ship")

-- A function works too. ctx has name, dir, cwd, agent, state and listening,
-- and the methods note(text), say(text) and run(action, args).
tldp.bind("prefix+b", function(ctx)
  local p = io.popen("git -C '" .. ctx.cwd:gsub("'", "'\\''") .. "' branch --show-current")
  ctx:say(p:read("*l") or "no branch")
  p:close()
end)

-- A theme names only what it changes. Roles: text title dim good warn bad alarm accent link bg hover.
tldp.theme("mine", {
  extends = "catppuccin",
  title = "bold magenta",
  light = { warn = "#8a4b00" },
  dark = { warn = "#ffb86c", bg = "#101014" },
})
