// Package config reads init.lua and runs the user's own actions.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
	"github.com/yuin/gopher-lua"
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
	Themes  *ui.Themes
	Actions []ui.Action
	Keys    []Binding
	Error   string // "" when all is well

	calls  []func() error // binds and unbinds, applied once the prefix is known
	Runs   map[string]int // an action's Lua function
	funcs  []*lua.LFunction
	script *lua.LState
	lock   sync.Mutex
}

func New(path string) *Config {
	if path == "" {
		path = os.Getenv("TLDP_CONFIG")
	}
	if path == "" {
		base := os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			base = filepath.Join(store.Home(), ".config")
		}
		path = filepath.Join(base, "tldp", "init.lua")
	}
	c := &Config{Path: store.ExpandHome(path)}
	c.defaults()
	if !store.Exists(c.Path) {
		c.bindDefaults(nil)
		return c
	}
	err := c.start()
	if err == nil {
		err = c.apply()
	}
	if err != nil {
		c.Stop()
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
	c.Themes, c.Actions, c.Keys = ui.BuiltinThemes(), append([]ui.Action{}, ui.Actions...), nil
	c.calls, c.Runs, c.funcs = nil, map[string]int{}, nil
}

func (c *Config) bindDefaults(prefix []string) {
	for _, k := range ui.DefaultKeys {
		keys, _ := ui.ParseKeys(k[0], nil)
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

func (c *Config) Binding(keys []string) *Binding {
	for i := range c.Keys {
		if slices.Equal(c.Keys[i].Keys, keys) {
			return &c.Keys[i]
		}
	}
	return nil
}

func (c *Config) KeyOf(action string) string {
	for _, b := range c.Keys {
		if b.Action == action && len(b.Args) == 0 {
			return strings.Join(b.Keys, " ")
		}
	}
	return ""
}

func (c *Config) action(name string) *ui.Action {
	for i := range c.Actions {
		if c.Actions[i].Name == name {
			return &c.Actions[i]
		}
	}
	return nil
}

func (c *Config) Known(name string) bool { return c.action(name) != nil || ui.MoveTitle(name) != "" }

// Title says what a binding does.
func (c *Config) Title(action, other string) string {
	if a := c.action(action); a != nil {
		return a.Title
	}
	if t := ui.MoveTitle(action); t != "" {
		return t
	}
	return other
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

func (c *Config) parse(key string) ([]string, error) {
	prefix, err := c.prefix()
	if err != nil {
		return nil, err
	}
	return ui.ParseKeys(key, prefix)
}

func (c *Config) prefix() ([]string, error) {
	if c.Set.Prefix == "" {
		return nil, nil
	}
	return ui.ParseKeys(c.Set.Prefix, nil)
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
			look, err := c.Themes.Look(name, dark, 0)
			if err != nil {
				return err
			}
			for _, spec := range look {
				if _, err := ui.Sgr(spec, false); err != nil {
					return err
				}
			}
		}
	}
	if _, err := c.Themes.Look(c.Set.Theme, true, 0); err != nil {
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
