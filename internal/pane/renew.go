package pane

import (
	"os"
	"syscall"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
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

// atRest says whether a restart would take nothing away from the human.
func (p *Pane) atRest() bool {
	return p.mode == "" && p.said == "" && p.step == nil && p.member == "" && !p.view.All && p.home == "" && len(p.seq) == 0 && p.Lent == nil
}

// restart goes on as the new version, in the same terminal.
func (p *Pane) restart() error { return syscall.Exec(p.program.path, os.Args, os.Environ()) }

// Renew does the same for wait and changed, which run for days: left on the old version, they would undo what the new one writes.
func (p Program) Renew() {
	if p.replaced() {
		syscall.Exec(p.path, os.Args, os.Environ())
	}
}
