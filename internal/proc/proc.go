// Package proc runs commands and work in the background.
package proc

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

func Now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// Run gives a command's output lines and exit code. Its children die with it on timeout.
func Run(argv, env []string, timeout time.Duration) ([]string, int) {
	cmd := exec.Command(argv[0], argv[1:]...)
	if at := LookPath(argv[0], env); at != "" {
		cmd = exec.Command(at, argv[1:]...)
	}
	var out, errs bytes.Buffer
	cmd.Env, cmd.Stdout, cmd.Stderr = env, &out, &errs
	cmd.SysProcAttr, cmd.WaitDelay = &syscall.SysProcAttr{Setsid: true}, time.Second
	if err := cmd.Start(); err != nil {
		return []string{str.Clean(err.Error())}, 1
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(timeout):
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		return []string{"timed out"}, 1
	}
	text := strings.TrimSpace(out.String())
	if text == "" {
		text = strings.TrimSpace(errs.String())
	}
	lines := str.Lines(text)
	for i, l := range lines {
		lines[i] = str.Clean(l)
	}
	return lines, cmd.ProcessState.ExitCode()
}

// LookPath finds a program on the PATH in env, which can differ from ours.
func LookPath(name string, env []string) string {
	if strings.Contains(name, "/") {
		return name
	}
	for i := len(env) - 1; i >= 0; i-- {
		if path, ok := strings.CutPrefix(env[i], "PATH="); ok {
			for _, dir := range filepath.SplitList(path) {
				if at, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
					return at
				}
			}
			return ""
		}
	}
	return ""
}

func Each[T, R any](items []T, do func(T) R) []R {
	out, slots, wg := make([]R, len(items)), make(chan bool, 8), sync.WaitGroup{}
	for i := range items {
		wg.Add(1)
		slots <- true
		go Guard(func() {
			defer func() { <-slots; wg.Done() }()
			out[i] = do(items[i])
		})
	}
	wg.Wait()
	return out
}

var Restore = func() {} // puts the terminal back

// Guard runs background work; if it crashes, the terminal is put back first so the message can be read.
func Guard(do func()) {
	defer func() {
		if r := recover(); r != nil {
			Restore()
			panic(r)
		}
	}()
	do()
}
