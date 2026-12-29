package pane

import (
	"encoding/json"
	"os"
	"syscall"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
)

// Program is the file this process runs from, as it was at the start.
type Program struct {
	path string
	was  os.FileInfo
}

func Self() (p Program) {
	p.path, _ = os.Executable()
	p.was, _ = os.Stat(p.path)
	return
}

// replaced says whether there is another version there now, and it works.
func (p Program) replaced() bool {
	now, err := os.Stat(p.path)
	if err != nil || p.was == nil || os.SameFile(now, p.was) && now.ModTime().Equal(p.was.ModTime()) {
		return false
	}
	_, code := proc.Run([]string{p.path, "--version"}, os.Environ(), 10*time.Second)
	return code == 0
}

// atRest says whether a restart would take nothing away from the human: not what they type, nor the program they are in.
func (p *Pane) atRest() bool {
	return p.mode == "" && p.said == "" && len(p.seq) == 0 && p.Lent == nil
}

// spot is where the human is in the pane. A pane left on a step would otherwise stay on the old version for days.
type spot struct {
	Show, Tab, Member string
	Scroll, Step      int
	All, Past         bool
}

const spotIn = "TLDP_SPOT"

func (p *Pane) spot() string {
	at := spot{Tab: p.view.Tab, Scroll: p.view.Scroll, All: p.view.All, Member: p.member, Past: p.past, Step: -1}
	if p.home != "" {
		at.Show = p.name
	}
	if p.step != nil {
		at.Step = p.step.At
	}
	text, _ := json.Marshal(at)
	return string(text)
}

// goBack puts the pane where the version before left it.
func (p *Pane) goBack(text string) {
	at := spot{}
	if json.Unmarshal([]byte(text), &at) != nil {
		return
	}
	if at.Show != "" {
		p.show(at.Show)
	}
	p.reread()
	p.view.Tab, p.view.Scroll, p.view.All, p.member, p.past = at.Tab, at.Scroll, at.All, at.Member, at.Past
	p.step = status.StepAt(p.status, at.Step)
}

// restart goes on as the new version, in the same terminal.
func (p *Pane) restart() error {
	os.Setenv(spotIn, p.spot())
	return syscall.Exec(p.program.path, os.Args, os.Environ())
}

// Renew does the same for wait and changed, which run for days: left on the old version, they would undo what the new one writes.
func (p Program) Renew() {
	if p.replaced() {
		syscall.Exec(p.path, os.Args, os.Environ())
	}
}
