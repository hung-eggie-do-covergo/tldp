// Package checks runs what a pane watches, and tells news from noise.
package checks

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

const tries = 5 // failed runs in a row before a check counts as broken; one network error is not news

// Entry is what is known about one check. Val holds the last trusted value (nil: none yet), Fails the bad runs since.
type Entry struct {
	Label string          `json:"-"`
	Cmd   string          `json:"cmd"`
	Val   *string         `json:"val"`
	Extra string          `json:"extra"`
	Code  int             `json:"code"`
	Fails int             `json:"fails"`
	Error string          `json:"error,omitempty"`
	Since float64         `json:"-"` // when it last changed
	Moved map[string]bool `json:"-"` // the parts that did
}

func (e *Entry) Value() string {
	if e.Val == nil {
		return ""
	}
	return *e.Val
}

type Result struct {
	Check
	Val, Extra string
	Code       int
}

var merged sync.Map // PR -> title; merged is final, so GitHub is not asked again

// Results runs a pane's checks, or only those on agents: they are cheap, and can change and change back within a minute.
func Results(d string, onlyAgents bool) []Result {
	env := checkEnv(d)
	list := slices.DeleteFunc(List(d), func(c Check) bool { return onlyAgents && MemberOf(c.Cmd) == "" && !IsStep(c.Cmd) })
	return proc.Each(list, func(c Check) Result { return runCheck(c, env) })
}

// checkEnv has the agent's PATH, saved by init: panes start with a login shell's, where gh may be missing.
func checkEnv(d string) []string {
	env := os.Environ()
	if path := strings.TrimSpace(store.Read(filepath.Join(d, ".path"))); path != "" {
		env = append(env, "PATH="+path)
	}
	return env
}

func runCheck(c Check, env []string) Result {
	var lines []string
	var code int
	ref := PROf(c.Cmd)
	if ref != "" {
		if title, ok := merged.Load(ref); ok {
			return Result{c, "merged", title.(string), 0}
		}
		lines, code = PRState(ref, env)
	} else {
		lines, code = proc.Run([]string{"/bin/sh", "-c", c.Cmd}, env, 45*time.Second)
	}
	lines = append(lines, "", "")
	if ref != "" && code == 0 && lines[0] == "merged" {
		merged.Store(ref, lines[1])
	}
	return Result{c, lines[0], lines[1], code}
}

// Start adds a check and gives its state. What happens from now on is a change, also before changed runs.
func Start(d, label, cmd string) (*Entry, error) {
	e := Settle(nil, runCheck(Check{label, cmd}, checkEnv(d)))
	if err := Remember(d, map[string]*Entry{label: e}); err != nil { // first, or a running changed could miss it
		return nil, err
	}
	_, err := Change(d, label, &cmd)
	return e, err
}

// Told gives the values the agent knows about.
func Told(d string) map[string]*Entry {
	known := map[string]*Entry{}
	store.Load(filepath.Join(d, ".seen.json"), &known)
	return known
}

// Remember updates those of these checks, and leaves the others alone.
func Remember(d string, new map[string]*Entry) error {
	return store.Locked(d, func() error {
		known := Told(d)
		maps.Copy(known, new)
		return store.Save(filepath.Join(d, ".seen.json"), known)
	})
}

// Settle gives a check's next entry.
func Settle(old *Entry, r Result) *Entry {
	if old == nil || old.Cmd != r.Cmd {
		old = &Entry{Cmd: r.Cmd}
	}
	bad := r.Code != 0 || (r.Val == "" && old.Val != nil)
	if bad && (old.Val == nil || *old.Val != r.Val) && old.Fails+1 < tries {
		e := *old
		e.Label, e.Fails, e.Error = r.Label, old.Fails+1, r.Val
		return &e
	}
	return &Entry{Label: r.Label, Cmd: r.Cmd, Val: &r.Val, Extra: r.Extra, Code: r.Code}
}

var tones = []struct {
	words *regexp.Regexp
	tone  string
}{{regexp.MustCompile(`(?i)fail|error|changes_requested|closed|^down\b`), "bad"}, {regexp.MustCompile(`(?i)success|merged|approved|done|passed|^deployed|^up$`), "good"},
	{regexp.MustCompile(`(?i)running|queued|progress|pending|required|open|^deploying`), "warn"}}

// ours are the checks whose words we choose. Only of these does a word say that something is wrong: of others the exit code does.
var ours = regexp.MustCompile(`^tldp \w+-state `)

func Colour(cmd, val string, code int) string {
	if code != 0 {
		return "bad"
	}
	for _, t := range tones {
		if t.words.MatchString(val) && (t.tone != "bad" || ours.MatchString(cmd)) {
			return t.tone
		}
	}
	return "dim"
}

// Bad says whether a check needs attention.
func (e *Entry) Bad() bool {
	if e.Val == nil {
		return e.Error != ""
	}
	if MemberOf(e.Cmd) != "" {
		return e.Code != 0 || strings.HasPrefix(*e.Val, "exited with")
	}
	if !IsPR(e.Cmd) {
		return Colour(e.Cmd, *e.Val, e.Code) == "bad"
	}
	for _, p := range strings.Split(*e.Val, str.Sep) {
		if PartStyle(p) == "alarm" {
			return true
		}
	}
	return e.Code != 0
}
