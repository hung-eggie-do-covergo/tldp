package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"
)

type Settings struct {
	Prefix, Theme, Appearance, Review string
	SideBySide, Notify, Mouse         bool
	OldAfter                          float64 // minutes without an edit; 0 is never
}

// Binding is a key sequence and what it does. A Lua function's action is "lua:" and its number.
type Binding struct {
	Keys   []string
	Action string
	Args   map[string]any
}

// Config is the keys, actions, themes and settings: the built-in ones plus what init.lua says.
type Config struct {
	Path    string
	Set     Settings
	Themes  *Themes
	Actions []Action
	Keys    []Binding
	Error   string // "" when all is well

	calls  []func() error // binds and unbinds, applied once the prefix is known
	runs   map[string]int // an action's Lua function
	funcs  []*lua.LFunction
	script *lua.LState
	lock   sync.Mutex
}

func newConfig(path string) *Config {
	if path == "" {
		path = os.Getenv("TLDP_CONFIG")
	}
	if path == "" {
		base := os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			base = filepath.Join(home(), ".config")
		}
		path = filepath.Join(base, "tldp", "init.lua")
	}
	c := &Config{Path: expandHome(path)}
	c.defaults()
	if !exists(c.Path) {
		c.bindDefaults(nil)
		return c
	}
	err := c.start()
	if err == nil {
		err = c.apply()
	}
	if err != nil {
		c.stop()
		c.defaults()
		c.bindDefaults(nil)
		c.Error = err.Error()
		if name := filepath.Base(c.Path); !strings.HasPrefix(c.Error, name) {
			c.Error = name + ": " + c.Error
		}
	}
	return c
}

func (c *Config) defaults() {
	c.Set = Settings{Theme: "terminal", Appearance: "auto", Review: "builtin", Notify: true, Mouse: true, OldAfter: 10}
	c.Themes, c.Actions, c.Keys = builtinThemes(), append([]Action{}, actions...), nil
	c.calls, c.runs, c.funcs = nil, map[string]int{}, nil
}

func (c *Config) bindDefaults(prefix []string) {
	for _, k := range defaultKeys {
		keys, _ := parseKeys(k[0], nil)
		c.bind(append(append([]string{}, prefix...), keys...), k[1], nil)
	}
}

func (c *Config) bind(keys []string, action string, args map[string]any) {
	for i := range c.Keys {
		if slices.Equal(c.Keys[i].Keys, keys) {
			c.Keys[i].Action, c.Keys[i].Args = action, args
			return
		}
	}
	c.Keys = append(c.Keys, Binding{keys, action, args})
}

func (c *Config) unbind(keys []string) {
	for i := range c.Keys {
		if slices.Equal(c.Keys[i].Keys, keys) {
			c.Keys = append(c.Keys[:i], c.Keys[i+1:]...)
			return
		}
	}
}

func (c *Config) binding(keys []string) *Binding {
	for i := range c.Keys {
		if slices.Equal(c.Keys[i].Keys, keys) {
			return &c.Keys[i]
		}
	}
	return nil
}

func (c *Config) keyOf(action string) string {
	for _, b := range c.Keys {
		if b.Action == action && len(b.Args) == 0 {
			return strings.Join(b.Keys, " ")
		}
	}
	return ""
}

func (c *Config) action(name string) *Action {
	for i := range c.Actions {
		if c.Actions[i].Name == name {
			return &c.Actions[i]
		}
	}
	return nil
}

func (c *Config) known(name string) bool { return c.action(name) != nil || moveTitle(name) != "" }

// title says what a binding does.
func (c *Config) title(action, other string) string {
	if a := c.action(action); a != nil {
		return a.Title
	}
	if t := moveTitle(action); t != "" {
		return t
	}
	return other
}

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
		if !strings.HasPrefix(action, "lua:") && !c.known(action) {
			names := []string{}
			for _, a := range c.Actions {
				names = append(names, a.Name)
			}
			return fmt.Errorf("no action '%s'; there are %s", action, strings.Join(append(names, moves...), ", "))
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
	a := Action{string(name), "Yours", string(name), ""}
	if title, ok := t.RawGetString("title").(lua.LString); ok {
		a.Title = clean(string(title))
	}
	if detail, ok := t.RawGetString("detail").(lua.LString); ok {
		a.Detail = clean(string(detail))
	}
	c.runs[a.Name] = c.keep(f)
	if old := c.action(a.Name); old != nil {
		*old = a
	} else {
		c.Actions = append(c.Actions, a)
	}
	return 0
}

func (c *Config) luaTheme(L *lua.LState) int {
	name := clean(text(L, 1, "the theme name"))
	theme, err := toTheme(L.CheckTable(2))
	if err != nil {
		L.RaiseError("theme '%s': %s", name, err)
	}
	c.Themes.add(name, theme)
	return 0
}

func text(L *lua.LState, n int, what string) string {
	s, ok := L.Get(n).(lua.LString)
	if !ok {
		L.RaiseError("%s must be a string, got %s", what, L.Get(n).Type())
	}
	return string(s)
}

func (c *Config) set(key string, v lua.LValue) error {
	texts := map[string]*string{"prefix": &c.Set.Prefix, "theme": &c.Set.Theme, "appearance": &c.Set.Appearance, "review": &c.Set.Review}
	flags := map[string]*bool{"side_by_side": &c.Set.SideBySide, "notify": &c.Set.Notify, "mouse": &c.Set.Mouse}
	if at, ok := texts[key]; ok {
		s, ok := v.(lua.LString)
		if !ok {
			return fmt.Errorf("%s must be a string", key)
		}
		*at = string(s)
	} else if at, ok := flags[key]; ok {
		b, ok := v.(lua.LBool)
		if !ok {
			return fmt.Errorf("%s must be true or false", key)
		}
		*at = bool(b)
	} else if key == "old_after" {
		n, ok := v.(lua.LNumber)
		if !ok || !(n >= 0) {
			return fmt.Errorf("old_after must be a number of minutes, or 0 for never")
		}
		c.Set.OldAfter = float64(n)
	} else {
		return fmt.Errorf("unknown setting %s; there are prefix, theme, appearance, review, side_by_side, notify, mouse, old_after", key)
	}
	return nil
}

func toTheme(t *lua.LTable) (theme Theme, wrong error) {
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

func (c *Config) parse(key string) ([]string, error) {
	prefix, err := c.prefix()
	if err != nil {
		return nil, err
	}
	return parseKeys(key, prefix)
}

func (c *Config) prefix() ([]string, error) {
	if c.Set.Prefix == "" {
		return nil, nil
	}
	return parseKeys(c.Set.Prefix, nil)
}

func (c *Config) apply() error {
	for _, x := range []struct {
		name, value string
		allowed     []string
	}{{"appearance", c.Set.Appearance, []string{"auto", "light", "dark"}}, {"review", c.Set.Review, []string{"builtin", "editor", "tuicr"}}} {
		if !slices.Contains(x.allowed, x.value) {
			return fmt.Errorf("%s must be one of %s", x.name, strings.Join(x.allowed, ", "))
		}
	}
	for _, name := range c.Themes.Names {
		for _, dark := range []bool{false, true} {
			look, err := c.Themes.look(name, dark, 0)
			if err != nil {
				return err
			}
			for _, spec := range look {
				if _, err := sgr(spec, false); err != nil {
					return err
				}
			}
		}
	}
	if _, err := c.Themes.look(c.Set.Theme, true, 0); err != nil {
		return err
	}
	prefix, err := c.prefix()
	if err != nil {
		return err
	}
	c.bindDefaults(prefix)
	for _, call := range c.calls {
		if err := call(); err != nil {
			return err
		}
	}
	return nil
}

var syntaxError = regexp.MustCompile(`(?s)^(.*?) line:(\d+)\(column:\d+\) near '(.*?)':\s*(.*)$`)

// within runs Lua code, but not for longer than it may take.
func (c *Config) within(seconds int, do func() error) error {
	name, L := filepath.Base(c.Path), c.script
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	L.SetContext(ctx)
	done := make(chan error, 1)
	go guard(func() {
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
		msg := strings.Replace(said.Object.String(), " at EOF:", " line:"+strconv.Itoa(1+strings.Count(strings.TrimSpace(read(c.Path)), "\n"))+"(column:0) near 'end of file':", 1)
		if m := syntaxError.FindStringSubmatch(strings.TrimSpace(msg)); m != nil {
			msg = fmt.Sprintf("%s:%s: %s near '%s'", m[1], m[2], strings.TrimSpace(m[4]), m[3])
		}
		return errors.New(strings.TrimSpace(clean(strings.ReplaceAll(msg, c.Path, name))))
	}
	return err
}

func (c *Config) stop() {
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

// call runs one of init.lua's functions and returns what it asked for.
func (c *Config) call(number int, about map[string]any, args map[string]any) (todo []Todo, err error) {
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
