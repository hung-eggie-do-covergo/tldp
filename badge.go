package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/hung-eggie-do-covergo/tldp/internal/cli"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

//go:embed docs/logo.svg
var logo []byte

//go:embed badge.svg.tmpl
var badgeText string

type badgeParts struct {
	Name, Small, Alt, Icon, Logo, Font, Ink, Color, Light, Dark string
	Leather                                                     bool
	Left, LogoWidth, W, Inner, Rim, Half                        int
}

const sans, serif = "-apple-system, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif", "ui-serif, 'New York', Georgia, serif"

// badge writes a "Built with tl;dp" badge in a project's own colours, and prints the line that shows it.
func badge(rest []string) {
	icon, wordmark, material := flag(&rest, "--icon"), flag(&rest, "--logo"), str.Or(flag(&rest, "--material"), "glass")
	out := str.Or(flag(&rest, "--out"), "built-with-tldp.svg")
	b := badgeParts{Color: str.Or(flag(&rest, "--color"), "#2b3470"), Left: 24, Font: sans, Ink: "#ffffff", Small: "Built with tl;dp"}
	b.Name, b.Leather = html.EscapeString(strings.Join(rest, " ")), material == "leather"
	b.Alt = b.Name + ", built with tl;dp"
	var red, green, blue int
	if n, _ := fmt.Sscanf(b.Color, "#%02x%02x%02x", &red, &green, &blue); n != 3 || len(b.Color) != 7 {
		cli.Fail("--color is written like #a9652e, not '%s'", b.Color)
	}
	if material != "glass" && !b.Leather {
		cli.Fail("--material is glass or leather, not '%s'", material)
	}
	shade := func(by float64) string {
		at := func(c int) int { return min(255, int(float64(c)*by)) }
		return fmt.Sprintf("#%02x%02x%02x", at(red), at(green), at(blue))
	}
	b.Light, b.Dark = shade(1.3), shade(.6)
	if 299*red+587*green+114*blue > 160_000 {
		b.Ink = "#14161c"
	}
	if b.Leather {
		b.Font = serif
	}
	if b.Name == "" {
		b.Name, b.Small, b.Alt = "tl;dp", "Built with", "Built with tl;dp"
		b.Icon = inline("image/svg+xml", logo)
	}
	if icon != "" {
		b.Icon, _ = picture(icon)
	}
	if b.Icon != "" {
		b.Left = 90
	}
	long := 25 * textWidth(b.Name)
	if wordmark != "" {
		shape := 0.0
		b.Logo, shape = picture(wordmark)
		b.LogoWidth = int(30 * shape)
		long = float64(b.LogoWidth)
	}
	b.W = b.Left + int(max(long, 13*textWidth(b.Small))) + 26
	b.Inner, b.Rim, b.Half = b.W-12, b.W-2, b.W/2
	f, err := os.Create(out)
	cli.Check(err)
	cli.Check(template.Must(template.New("").Parse(badgeText)).Execute(f, b))
	cli.Check(f.Close())
	fmt.Printf("wrote %s. Keep it in your repo, and put this in the README:\n\n"+
		`<a href="https://github.com/hung-eggie-do-covergo/tldp"><img src="%s" alt="%s" height="66"></a>`+"\n", out, html.EscapeString(filepath.ToSlash(out)), b.Alt)
}

func inline(kind string, data []byte) string {
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// picture puts a PNG, JPEG or SVG into the badge, since GitHub loads nothing from outside it. It also gives width / height.
func picture(path string) (string, float64) {
	data, err := os.ReadFile(path)
	cli.Check(err)
	if strings.EqualFold(filepath.Ext(path), ".svg") {
		var x, y, w, h float64
		_, box, _ := strings.Cut(string(data), `viewBox="`)
		if n, _ := fmt.Sscan(box, &x, &y, &w); n == 3 {
			fmt.Sscanf(strings.Fields(box)[3], "%g", &h)
		}
		if h == 0 {
			cli.Fail("%s has no viewBox=\"0 0 WIDTH HEIGHT\", so its shape is unknown", path)
		}
		return inline("image/svg+xml", data), w / h
	}
	from, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		cli.Fail("%s: use a PNG, JPEG or SVG (%v)", path, err)
	}
	size := visible(from)
	if size.Empty() {
		cli.Fail("%s is empty", path)
	}
	shape := float64(size.Dx()) / float64(size.Dy())
	high := min(size.Dy(), 176) // sharp at three times its size
	small := image.NewNRGBA(image.Rect(0, 0, int(float64(high)*shape), high))
	for y := range high {
		for x := range small.Rect.Dx() {
			small.Set(x, y, average(from, image.Rect(x*size.Dx()/small.Rect.Dx(), y*size.Dy()/high, (x+1)*size.Dx()/small.Rect.Dx(), (y+1)*size.Dy()/high).Add(size.Min)))
		}
	}
	var out bytes.Buffer
	cli.Check(png.Encode(&out, small))
	return inline("image/png", out.Bytes()), shape
}

// visible leaves out a picture's empty margins, which would make it small and off-centre.
func visible(from image.Image) (in image.Rectangle) {
	all := from.Bounds()
	for y := all.Min.Y; y < all.Max.Y; y++ {
		for x := all.Min.X; x < all.Max.X; x++ {
			if _, _, _, a := from.At(x, y).RGBA(); a > 0x1000 {
				in = in.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return
}

func average(from image.Image, in image.Rectangle) color.Color {
	var r, g, b, a, n uint64
	for y := in.Min.Y; y < in.Max.Y; y++ {
		for x := in.Min.X; x < in.Max.X; x++ {
			cr, cg, cb, ca := from.At(x, y).RGBA()
			r, g, b, a, n = r+uint64(cr), g+uint64(cg), b+uint64(cb), a+uint64(ca), n+1
		}
	}
	return color.RGBA64{uint16(r / n), uint16(g / n), uint16(b / n), uint16(a / n)}
}

// textWidth is about how wide text is at size 1. A badge has no font to measure, as each reader's computer picks its own.
func textWidth(text string) (w float64) {
	for _, c := range html.UnescapeString(text) {
		switch {
		case strings.ContainsRune("ijlItfr.,;:'|!()[] ", c):
			w += .34
		case strings.ContainsRune("mwMW@%", c):
			w += .92
		case c > 0x2e80:
			w += 1.05
		case c >= 'A' && c <= 'Z':
			w += .71
		default:
			w += .59
		}
	}
	return
}
