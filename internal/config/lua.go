package config

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
	"github.com/yuin/gopher-lua"
)

// quiet keeps init.lua from printing over the pane or ending it.
const quiet = `
local null = io.open("/dev/null", "w")
io.output(null) io.stdout, io.stderr = null, null
print = function() end
os.exit = function() error("stopped: it called os.exit", 0) end
`

// start runs init.lua, with the tldp functions it can call.
func (c *Config) start() error {
	c.script = lua.NewState()
	L := c.script
	if err := L.DoString(quiet); err != nil {
		return err
	}
	L.SetGlobal("tldp", L.SetFuncs(L.NewTable(), map[string]lua.LGFunction{
		"set": c.luaSet, "bind": c.luaBind, "unbind": c.luaUnbind, "unbind_all": c.luaUnbindAll, "action": c.luaAction, "theme": c.luaTheme,
	}))
	if pack, ok := L.GetGlobal("package").(*lua.LTable); ok {
		pack.RawSetString("path", lua.LString(filepath.Join(filepath.Dir(c.Path), "?.lua")+";"+pack.RawGetString("path").String()))
	}
	return c.within(5, func() error {
		f, err := L.LoadFile(c.Path)
		if err != nil {
			return err
		}
		return L.CallByParam(lua.P{Fn: f, Protect: true})
	})
}

// keep remembers a function of the script, and gives its number.
func (c *Config) keep(f *lua.LFunction) int {
	c.funcs = append(c.funcs, f)
	return len(c.funcs)
}

func (c *Config) luaSet(L *lua.LState) int {
	var wrong error
	L.CheckTable(1).ForEach(func(k, v lua.LValue) {
		if err := c.set(k.String(), v); err != nil && wrong == nil {
			wrong = err
		}
	})
	if wrong != nil {
		L.RaiseError("%s", wrong)
	}
	return 0
}

// luaBind only takes note: the prefix and the actions may come later in the script.
func (c *Config) luaBind(L *lua.LState) int {
	key, action, args := text(L, 1, "the key"), "", map[string]any(nil)
	if f, ok := L.Get(2).(*lua.LFunction); ok {
		action = fmt.Sprintf("lua:%d", c.keep(f))
	} else {
		action = text(L, 2, "the action")
	}
	if t, ok := L.Get(3).(*lua.LTable); ok {
		args, _ = toGo(t).(map[string]any)
	}
	c.calls = append(c.calls, func() error {
		keys, err := c.parse(key)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(action, "lua:") && !c.Known(action) {
			names := []string{}
			for _, a := range c.Actions {
				names = append(names, a.Name)
			}
			return fmt.Errorf("no action '%s'; there are %s", action, strings.Join(append(names, ui.Moves...), ", "))
		}
		c.bind(keys, action, args)
		return nil
	})
	return 0
}

func (c *Config) luaUnbind(L *lua.LState) int {
	key := text(L, 1, "the key")
	c.calls = append(c.calls, func() error {
		keys, err := c.parse(key)
		if err == nil {
			c.unbind(keys)
		}
		return err
	})
	return 0
}

func (c *Config) luaUnbindAll(L *lua.LState) int {
	c.calls = append(c.calls, func() error { c.Keys = nil; return nil })
	return 0
}

func (c *Config) luaAction(L *lua.LState) int {
	t := L.CheckTable(1)
	name, ok := t.RawGetString("name").(lua.LString)
	f, runs := t.RawGetString("run").(*lua.LFunction)
	if !ok || !runs {
		L.RaiseError("an action needs a name (a string) and run (a function)")
	}
	a := ui.Action{string(name), "Yours", string(name), ""}
	if title, ok := t.RawGetString("title").(lua.LString); ok {
		a.Title = str.Clean(string(title))
	}
	if detail, ok := t.RawGetString("detail").(lua.LString); ok {
		a.Detail = str.Clean(string(detail))
	}
	c.Runs[a.Name] = c.keep(f)
	if old := c.action(a.Name); old != nil {
		*old = a
	} else {
		c.Actions = append(c.Actions, a)
	}
	return 0
}

func (c *Config) luaTheme(L *lua.LState) int {
	name := str.Clean(text(L, 1, "the theme name"))
	theme, err := toTheme(L.CheckTable(2))
	if err != nil {
		L.RaiseError("theme '%s': %s", name, err)
	}
	c.Themes.Add(name, theme)
	return 0
}

func text(L *lua.LState, n int, what string) string {
	s, ok := L.Get(n).(lua.LString)
	if !ok {
		L.RaiseError("%s must be a string, got %s", what, L.Get(n).Type())
	}
	return string(s)
}

func toTheme(t *lua.LTable) (theme ui.Theme, wrong error) {
	var fill func(t *lua.LTable, into map[string]string, top bool)
	theme.Both, theme.Light, theme.Dark = map[string]string{}, map[string]string{}, map[string]string{}
	fill = func(t *lua.LTable, into map[string]string, top bool) {
		t.ForEach(func(k, v lua.LValue) {
			key := k.String()
			if side, ok := v.(*lua.LTable); ok && top && (key == "light" || key == "dark") {
				fill(side, map[string]map[string]string{"light": theme.Light, "dark": theme.Dark}[key], false)
			} else if s, ok := v.(lua.LString); !ok {
				wrong = fmt.Errorf("%s must be a string", key)
			} else if top && key == "extends" {
				theme.Extends = string(s)
			} else {
				into[key] = string(s)
			}
		})
	}
	fill(t, theme.Both, true)
	return
}

var syntaxError = regexp.MustCompile(`(?s)^(.*?) line:(\d+)\(column:\d+\) near '(.*?)':\s*(.*)$`)

// within runs Lua code, but not for longer than it may take.
func (c *Config) within(seconds int, do func() error) error {
	name, L := filepath.Base(c.Path), c.script
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	L.SetContext(ctx)
	done := make(chan error, 1)
	go proc.Guard(func() {
		defer func() {
			if r := recover(); r != nil { // the Lua library's own trouble with a strange script
				done <- fmt.Errorf("%s: %v", name, r)
			}
		}()
		done <- do()
	})
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		select { // it stops by itself, unless a command it started keeps it waiting
		case err = <-done:
		case <-time.After(300 * time.Millisecond):
			err = ctx.Err()
		}
	}
	if err != nil && ctx.Err() != nil {
		c.script = nil // it may still be busy, so it is left alone
		return fmt.Errorf("%s took longer than %ds", name, seconds)
	}
	var said *lua.ApiError
	if errors.As(err, &said) {
		msg := strings.Replace(said.Object.String(), " at EOF:", " line:"+strconv.Itoa(1+strings.Count(strings.TrimSpace(store.Read(c.Path)), "\n"))+"(column:0) near 'end of file':", 1)
		if m := syntaxError.FindStringSubmatch(strings.TrimSpace(msg)); m != nil {
			msg = fmt.Sprintf("%s:%s: %s near '%s'", m[1], m[2], strings.TrimSpace(m[4]), m[3])
		}
		return errors.New(strings.TrimSpace(str.Clean(strings.ReplaceAll(msg, c.Path, name))))
	}
	return err
}

func (c *Config) Stop() {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.script != nil {
		c.script.Close()
	}
	c.script = nil
}

// Todo is something a Lua function asked for: a note, a message or an action.
type Todo struct {
	Op, Text string
	Args     map[string]any
}

// Call runs one of init.lua's functions and returns what it asked for.
func (c *Config) Call(number int, about map[string]any, args map[string]any) (todo []Todo, err error) {
	c.lock.Lock()
	defer c.lock.Unlock()
	L := c.script
	if L == nil {
		return nil, errors.New("init.lua stopped, reload it (R)")
	}
	ctx := toLua(L, about).(*lua.LTable)
	first := func(L *lua.LState) int { // works as ctx.say(x) and as ctx:say(x)
		if L.Get(1) == ctx {
			return 2
		}
		return 1
	}
	for _, op := range []string{"note", "say", "run"} {
		ctx.RawSetString(op, L.NewFunction(func(L *lua.LState) int {
			n := first(L)
			x := Todo{Op: op, Text: L.ToStringMeta(L.Get(n)).String()}
			if t, ok := L.Get(n + 1).(*lua.LTable); ok {
				x.Args, _ = toGo(t).(map[string]any)
			}
			todo = append(todo, x)
			return 0
		}))
	}
	var given lua.LValue = lua.LNil
	if args != nil {
		given = toLua(L, args)
	}
	err = c.within(20, func() error {
		return L.CallByParam(lua.P{Fn: c.funcs[number-1], Protect: true}, ctx, given)
	})
	if err != nil {
		return nil, err
	}
	return todo, nil
}

func toGo(v lua.LValue) any {
	switch x := v.(type) {
	case lua.LString:
		return string(x)
	case lua.LNumber:
		return float64(x)
	case lua.LBool:
		return bool(x)
	case *lua.LTable:
		if n := x.Len(); n > 0 {
			list := make([]any, n)
			for i := range list {
				list[i] = toGo(x.RawGetInt(i + 1))
			}
			return list
		}
		m := map[string]any{}
		x.ForEach(func(k, v lua.LValue) { m[k.String()] = toGo(v) })
		return m
	}
	return nil
}

func toLua(L *lua.LState, v any) lua.LValue {
	switch x := v.(type) {
	case string:
		return lua.LString(x)
	case float64:
		return lua.LNumber(x)
	case bool:
		return lua.LBool(x)
	case []any:
		t := L.NewTable()
		for _, item := range x {
			t.Append(toLua(L, item))
		}
		return t
	case map[string]any:
		t, keys := L.NewTable(), []string{}
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			t.RawSetString(k, toLua(L, x[k]))
		}
		return t
	}
	return lua.LNil
}
