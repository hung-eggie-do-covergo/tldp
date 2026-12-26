package main

import (
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestABadgeIsOneValidFileInTheProjectsColours(t *testing.T) {
	x := newTool(t)
	logo, out := filepath.Join(x.tmp, "logo.png"), filepath.Join(x.tmp, "b.svg")
	picture := image.NewNRGBA(image.Rect(0, 0, 400, 400)) // a 200 x 50 wordmark in empty margins
	for y := 100; y < 150; y++ {
		for px := 100; px < 300; px++ {
			picture.Set(px, y, color.White)
		}
	}
	f, _ := os.Create(logo)
	png.Encode(f, picture)
	f.Close()

	said := x.run("badge", "Fish & Chips", "--logo", logo, "--color", "#a9652e", "--material", "leather", "--out", out)
	svg, _ := os.ReadFile(out)
	for d := xml.NewDecoder(strings.NewReader(string(svg))); ; {
		if _, err := d.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"Fish &amp; Chips, built with tl;dp", `width="120" height="30"`, "#a9652e", `id="grain"`} {
		if !strings.Contains(string(svg), want) {
			t.Errorf("no %s in the badge", want)
		}
	}
	if !strings.Contains(said, `alt="Fish &amp; Chips, built with tl;dp"`) {
		t.Error(said)
	}
}
