package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func Home() string {
	at, _ := os.UserHomeDir()
	return at
}

func ShortHome(p string) string {
	if rest, ok := strings.CutPrefix(p, Home()+"/"); ok && Home() != "" {
		return "~/" + rest
	}
	return p
}

func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		return Home() + p[1:]
	}
	return p
}

func Exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func Read(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

func Write(p, text string) error { return os.WriteFile(p, []byte(text), 0o644) }

// Replace writes a file in one step, so nobody reads half of it.
func Replace(p, text string) error {
	tmp := fmt.Sprintf("%s.%d", p, os.Getpid())
	if err := Write(tmp, text); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Load fills into from a JSON file; false if the file isn't there or isn't readable.
func Load(p string, into any) bool {
	b, err := os.ReadFile(p)
	return err == nil && json.Unmarshal(b, into) == nil
}

func Save(p string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return Replace(p, string(b))
}

func flock(f *os.File, how int) error {
	for {
		if err := syscall.Flock(int(f.Fd()), how); err != syscall.EINTR {
			return err
		}
	}
}

func OpenLock(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
}

// Locked lets one process at a time take notes or change the checks.
func Locked(d string, do func() error) error {
	f, err := OpenLock(filepath.Join(d, ".lock"))
	if err != nil {
		return err
	}
	defer f.Close()
	if err := flock(f, syscall.LOCK_EX); err != nil {
		return err
	}
	return do()
}

// Hold takes a shared lock that says someone listens, for as long as this process lives.
func Hold(p string) (*os.File, error) {
	f, err := OpenLock(p)
	if err == nil {
		err = flock(f, syscall.LOCK_SH)
	}
	return f, err
}

func held(p string) bool {
	f, err := OpenLock(p)
	if err != nil {
		return false
	}
	defer f.Close()
	return flock(f, syscall.LOCK_EX|syscall.LOCK_NB) != nil
}
