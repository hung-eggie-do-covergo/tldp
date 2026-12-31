// Package browser asks rex-browser about the page an agent is on, and answers it for the human.
package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
)

const command = "rex-browser-do"

// Page is where an agent is in the browser.
type Page struct {
	Tab *struct{ Title, URL string }
	Ask *struct {
		Message string
		Step    string // the step in the pane that says the same
	}
	Paused bool
	Doing  string
	Hand   Hand  // the agent's cursor
	Tabs   []Tab // every tab of that terminal; none from an older rex-browser
}

// Tab is one tab of an agent. Main is the one in Page.Tab and the picture.
type Tab struct {
	Title, URL, Agent string
	Main              bool
	Ask               string // what its agent waits for the human to do there
}

// Hand is a place on the page, as a part of its width and height.
// At 0, 0 there is none yet.
type Hand struct{ X, Y float64 }

// Socket is where a running rex-browser listens.
var Socket = func() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library/Application Support/rex-browser/profile/agents.sock")
}

var client = http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
	DisableKeepAlives: true,
	DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", Socket())
	},
}}

// ask sends one command about the agent in that terminal, and reads the answer into ok.
func ask(ok any, command, block string, words ...string) error {
	body, _ := json.Marshal(map[string]any{"command": command, "block": block, "words": words})
	got, err := client.Post("http://rex-browser/", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer got.Body.Close()
	var said struct {
		OK    json.RawMessage
		Error string
	}
	if err := json.NewDecoder(got.Body).Decode(&said); err != nil {
		return err
	}
	if said.Error != "" {
		return errors.New(said.Error)
	}
	return json.Unmarshal(said.OK, ok)
}

// Of gives the page of the agent in that terminal, or nil without one.
func Of(block string) *Page {
	var p Page
	if ask(&p, "state", block) != nil || p.Tab == nil {
		return nil
	}
	return &p
}

// Picture gives what the page looks like, or nil if it still is the one called have.
func Picture(block, have string) (id string, img image.Image) {
	var got struct {
		ID   string
		Data []byte
	}
	if ask(&got, "picture", block, have) != nil {
		return "", nil
	}
	img, _, _ = image.Decode(bytes.NewReader(got.Data))
	return got.ID, img
}

// Answer says that the human did what the agent asked for in the browser, or can't.
var Answer = func(block string, done bool) error {
	var said any
	return ask(&said, "answer", block, map[bool]string{true: "done", false: "no"}[done])
}

func Installed() bool { return proc.LookPath(command, os.Environ()) != "" }

// Run does "show" or "close" as the agent in that terminal: its page opens on the human's device, or its tabs close.
var Run = func(what, block string) error {
	if out, code := proc.Run([]string{command, what}, append(os.Environ(), "REX_BLOCK="+block), 30*time.Second); code != 0 {
		return errors.New(strings.Join(out, " "))
	}
	return nil
}
