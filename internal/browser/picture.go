package browser

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
)

// Draw makes the PNG of a page at most 800 pixels wide, with the agent's cursor on it.
func Draw(page image.Image, hand Hand) string {
	from := image.NewRGBA(image.Rect(0, 0, page.Bounds().Dx(), page.Bounds().Dy()))
	draw.Draw(from, from.Rect, page, page.Bounds().Min, draw.Src)
	w := min(800, from.Rect.Dx())
	to := image.NewRGBA(image.Rect(0, 0, w, max(1, from.Rect.Dy()*w/from.Rect.Dx())))
	for y := range to.Rect.Dy() {
		for x := range w {
			to.SetRGBA(x, y, average(from, x, y, to.Rect))
		}
	}
	if hand != (Hand{}) {
		dot(to, hand.X*float64(w), hand.Y*float64(to.Rect.Dy()))
	}
	var out bytes.Buffer
	png.Encode(&out, to)
	return out.String()
}

// Alike says whether only a cursor blinks or something fades between two pictures: not worth sending a new one.
func Alike(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	n := 0
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			was, now := color.GrayModel.Convert(a.At(x, y)).(color.Gray), color.GrayModel.Convert(b.At(x, y)).(color.Gray)
			if max(was.Y, now.Y)-min(was.Y, now.Y) > 48 {
				n++
			}
		}
	}
	return n < 20
}

// average is the colour of all that lands on one pixel, so that small text stays a grey line and not noise.
func average(from *image.RGBA, x, y int, to image.Rectangle) color.RGBA {
	fw, fh := from.Rect.Dx(), from.Rect.Dy()
	x0, x1, y0, y1 := x*fw/to.Dx(), (x+1)*fw/to.Dx(), y*fh/to.Dy(), (y+1)*fh/to.Dy()
	var sum [3]int
	n := 0
	for j := y0; j < max(y1, y0+1); j++ {
		for i := x0; i < max(x1, x0+1); i++ {
			c := from.RGBAAt(i, j)
			sum[0], sum[1], sum[2], n = sum[0]+int(c.R), sum[1]+int(c.G), sum[2]+int(c.B), n+1
		}
	}
	return color.RGBA{uint8(sum[0] / n), uint8(sum[1] / n), uint8(sum[2] / n), 255}
}

// dot is the cursor: amber in a white ring, so it shows on any page.
func dot(to *image.RGBA, x, y float64) {
	size := float64(to.Rect.Dx()) / 60
	for j := to.Rect.Min.Y; j < to.Rect.Max.Y; j++ {
		for i := range to.Rect.Dx() {
			switch away := math.Hypot(float64(i)-x, float64(j)-y); {
			case away < size:
				to.SetRGBA(i, j, color.RGBA{245, 158, 11, 255})
			case away < size*1.5:
				to.SetRGBA(i, j, color.RGBA{255, 255, 255, 255})
			}
		}
	}
}
