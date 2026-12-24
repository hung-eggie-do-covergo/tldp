// Package cli is how the commands end and how they start each other.
package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
)

func Fail(say string, args ...any) {
	Report(fmt.Sprintf(say, args...))
	fmt.Fprintf(os.Stderr, say+"\n", args...)
	os.Exit(1)
}

// Report hands the last words of a command run inside the pane to the pane, which covers the terminal again.
func Report(said string) {
	if f := os.Getenv("TLDP_RESULT"); f != "" {
		os.WriteFile(f, []byte(said), 0o644)
	}
}

func Check(err error) {
	if err != nil {
		Fail("%s", err)
	}
}

// OwnCommand is this tool's command line for another terminal, which won't have our environment.
func OwnCommand(args ...string) (cmd []string) {
	for _, k := range []string{"TLDP_HOME", "TLDP_CONFIG"} {
		if v := os.Getenv(k); v != "" {
			cmd = append(cmd, k+"="+v)
		}
	}
	if len(cmd) > 0 {
		cmd = append([]string{"env"}, cmd...)
	}
	self := proc.LookPath("tldp", os.Environ())
	if self == "" {
		self, _ = os.Executable()
	}
	if at, err := filepath.Abs(self); err == nil {
		self = at
	}
	return append(append(cmd, self), args...)
}
