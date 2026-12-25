package ui

import (
	"fmt"
	"os"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Surfaces are shades of the terminal's own background, so they fit any colours. Higher is nearer to the light.
const (
	Card   = 0.055
	Chip   = 0.075
	Raised = 0.085
	Top    = 0.12
	Cap    = 0.16
	Track  = 0.22
)

// Look is how screens are drawn: glass, quiet, or plain where there is nothing to mix shades from.
var Look = "plain"

var ground [3]float64

// SetLook chooses the look. from is the terminal's background, nil if it hasn't said; a theme's own comes first.
func SetLook(look string, from []float64) {
	var r, g, b float64
	if n, _ := fmt.Sscanf(InkOf["bg"], "48;2;%f;%f;%f", &r, &g, &b); n == 3 {
		from = []float64{r, g, b}
	}
	deep := os.Getenv("COLORTERM") == "truecolor" || os.Getenv("COLORTERM") == "24bit"
	if Look = look; from == nil || !deep {
		Look = "plain"
		return
	}
	copy(ground[:], from)
}

func Plain() bool { return Look == "plain" }

func mixed(to [3]float64, t float64) string {
	rgb := [3]int{}
	for i := range rgb {
		rgb[i] = int(ground[i] + (to[i]-ground[i])*t + 0.5)
	}
	return fmt.Sprintf("2;%d;%d;%d", rgb[0], rgb[1], rgb[2])
}

func light() bool { return ground[0]*0.299+ground[1]*0.587+ground[2]*0.114 >= 128 }

func shade(height float64) string {
	if light() {
		return mixed([3]float64{}, height*0.5)
	}
	return mixed([3]float64{255, 255, 255}, height)
}

// On puts a line on a surface n wide.
func On(line string, n int, height float64) string {
	return behind(line+str.Spaces(n-str.Size(str.Clean(line))), 0, n, "\033[48;"+shade(height)+"m")
}

// Lit is On in amber, with an edge, for what waits on the human. Amber text would be faint on a light one.
func Lit(line string, n int) string {
	if light() {
		line = strings.ReplaceAll(line, "\033["+InkOf["warn"]+"m", "")
	}
	line = Paint("▎", "warn") + line
	return behind(line+str.Spaces(n-str.Size(str.Clean(line))), 0, n, "\033[48;"+mixed([3]float64{226, 170, 60}, 0.17)+"m")
}

// Edge draws with a surface's colour: ▄ and ▀ are its upper and lower edge.
func Edge(glyph string, n int, height float64) string {
	return "\033[38;" + shade(height) + "m" + strings.Repeat(glyph, max(0, n)) + "\033[0m"
}
