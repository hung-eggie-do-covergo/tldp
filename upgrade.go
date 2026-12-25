package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
)

//go:embed install.sh
var installer string

const latest = "https://github.com/hung-eggie-do-covergo/tldp/releases/latest" // leads to the page of that release

var release = regexp.MustCompile(`v(\d+)\.(\d+)\.(\d+)`)

// number reads a version such as v0.4.0, or v0.4.0-3-g1a2b3c for a build made after it. nil: it isn't one.
func number(version string) (parts []int) {
	m := release.FindStringSubmatch(version)
	for _, s := range m[min(1, len(m)):] {
		n, _ := strconv.Atoi(s)
		parts = append(parts, n)
	}
	return
}

// upgrade replaces this program with the latest release. Open panes notice, and restart themselves.
func upgrade([]string) {
	mine := number(version)
	if mine == nil {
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
	page, err := exec.Command("curl", "-fsSLI", "--max-time", "20", "-o", os.DevNull, "-w", "%{url_effective}", latest).Output()
	there := release.FindString(string(page))
	if err != nil || there == "" {
		cli.Fail("could not ask GitHub for the latest release")
	}
	if slices.Compare(mine, number(there)) >= 0 {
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
