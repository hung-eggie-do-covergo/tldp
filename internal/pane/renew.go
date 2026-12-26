package pane

import (
	"os"
	"syscall"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
)

// program is the file this pane runs from, as it was at the start.
type program struct {
	path string
	was  os.FileInfo
}

func thisProgram() (p program) {
	p.path, _ = os.Executable()
	p.was, _ = os.Stat(p.path)
	return
}

// replaced says whether there is another version there now, and it works.
func (p program) replaced() bool {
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
