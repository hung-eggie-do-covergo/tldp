package checks

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

type Check struct{ Label, Cmd string }

func List(d string) (found []Check) {
	for _, l := range str.Lines(store.Read(filepath.Join(d, "checks.tsv"))) {
		if label, cmd, ok := strings.Cut(l, "\t"); ok {
			found = putCheck(found, Check{label, cmd})
		}
	}
	return
}

func putCheck(all []Check, c Check) []Check {
	for i := range all {
		if all[i].Label == c.Label {
			all[i].Cmd = c.Cmd
			return all
		}
	}
	return append(all, c)
}

// Change rewrites the checks. False if a check to drop wasn't there.
func Change(d, label string, cmd *string) (bool, error) {
	label = strings.Join(strings.Fields(label), " ")
	known, all := false, []Check{}
	err := store.Locked(d, func() error {
		for _, c := range List(d) {
			known = known || c.Label == label
			if cmd != nil || c.Label != label {
				all = append(all, c)
			}
		}
		if cmd != nil {
			all = putCheck(all, Check{label, strings.ReplaceAll(*cmd, "\n", " ")})
		}
		text := ""
		for _, c := range all {
			text += c.Label + "\t" + c.Cmd + "\n"
		}
		return store.Replace(filepath.Join(d, "checks.tsv"), text)
	})
	if err == nil && cmd != nil {
		err = store.Write(filepath.Join(d, ".path"), os.Getenv("PATH"))
	}
	return known, err
}

func setCheck(d, label, cmd string) error {
	_, err := Change(d, label, &cmd)
	return err
}
