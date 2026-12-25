package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/release"
)

//go:embed install.sh
var installer string

// upgrade replaces this program with the latest release. Open panes notice, and restart themselves.
func upgrade([]string) {
	if release.Number(version) == nil {
		cli.Fail("this tldp was built without a version: update its source, then run make install")
	}
	self, err := os.Executable()
	cli.Check(err)
	self, err = filepath.EvalSymlinks(self)
	cli.Check(err)
	bin := filepath.Dir(self)
	if filepath.Base(self) != "tldp" || filepath.Base(bin) != "bin" {
		cli.Fail("%s isn't where the installer puts tldp: upgrade it the way you installed it", self)
	}
	there := release.Latest()
	if there == "" {
		cli.Fail("could not ask GitHub for the latest release")
	}
	if !release.Newer(there) {
		said := fmt.Sprintf("tldp %s is up to date, the latest release is %s", version, there)
		fmt.Println(said)
		cli.Report(said)
		return
	}
	fmt.Printf("Upgrading tldp %s to %s...\n", version, there)
	install := exec.Command("sh", "-c", installer)
	install.Env = append(os.Environ(), "PREFIX="+filepath.Dir(bin))
	if out, err := install.CombinedOutput(); err != nil {
		cli.Fail("the upgrade failed: %s", strings.TrimSpace(string(out)))
	}
	said := "upgraded to " + there + "; open panes restart by themselves"
	fmt.Println(said)
	cli.Report(said)
}
