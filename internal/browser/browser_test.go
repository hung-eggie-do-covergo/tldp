package browser

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestTalkingToTheBrowser(t *testing.T) {
	dir, _ := os.MkdirTemp("/tmp", "tldp") // a socket's path has to be short
	defer os.RemoveAll(dir)
	Socket = func() string { return filepath.Join(dir, "s") }
	test.Equal(t, Of("block:1") == nil, true) // not running

	var photo bytes.Buffer
	jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 80, 50)), nil)
	at, err := net.Listen("unix", Socket())
	test.Equal(t, err, nil)
	defer at.Close()
	go http.Serve(at, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got struct {
			Command, Block string
			Words          []string
		}
		json.NewDecoder(r.Body).Decode(&got)
		switch fmt.Sprint(got) {
		case "{state block:1 []}":
			fmt.Fprintln(w, `{"ok":{"tab":{"title":"Settings","url":"https://a.b/c"},"ask":{"message":"Sign in","step":"s1"},"hand":{"x":0.5,"y":0.25},"tabs":[{"title":"Settings","main":true,"active":true},{"title":"Sign in","url":"https://c.d/","agent":"two","ask":"Sign in here"}]}}`)
		case "{state block:2 []}":
			fmt.Fprintln(w, `{"ok":{}}`)
		case "{picture block:1 []}", "{picture block:1 [old]}":
			fmt.Fprintf(w, `{"ok":{"id":"new","data":"%s"}}`, base64.StdEncoding.EncodeToString(photo.Bytes()))
		case "{picture block:1 [new]}":
			fmt.Fprintln(w, `{"ok":{"id":"new"}}`)
		case "{answer block:1 [done]}":
			fmt.Fprintln(w, `{"ok":"Done."}`)
		default:
			fmt.Fprintln(w, `{"error":"nothing is asked"}`)
		}
	}))
	page := Of("block:1")
	test.Equal(t, []string{page.Tab.Title, page.Ask.Message, page.Ask.Step, fmt.Sprint(page.Hand)}, []string{"Settings", "Sign in", "s1", "{0.5 0.25}"})
	test.Equal(t, page.Tabs, []Tab{{Title: "Settings", Main: true}, {Title: "Sign in", URL: "https://c.d/", Agent: "two", Ask: "Sign in here"}})
	test.Equal(t, Of("block:2") == nil, true)
	id, img := Picture("block:1", "old")
	test.Equal(t, id+fmt.Sprint(img.Bounds()), "new(0,0)-(80,50)")
	id, img = Picture("block:1", "new")
	test.Equal(t, id == "new" && img == nil, true)
	test.Equal(t, Answer("block:1", true), nil)
	test.Equal(t, Answer("block:1", false).Error(), "nothing is asked")
}

func TestThePictureIsSmallWithTheCursorOnIt(t *testing.T) {
	page := image.NewRGBA(image.Rect(0, 0, 1600, 1000))
	got, err := png.Decode(strings.NewReader(Draw(page, Hand{0.5, 0.5})))
	test.Equal(t, err, nil)
	test.Equal(t, got.Bounds(), image.Rect(0, 0, 800, 500))
	test.Equal(t, color.RGBAModel.Convert(got.At(400, 250)), color.Color(color.RGBA{245, 158, 11, 255}))
	test.Equal(t, color.RGBAModel.Convert(got.At(10, 10)), color.Color(color.RGBA{0, 0, 0, 255}))
}

func TestABlinkingCursorIsNoNewPicture(t *testing.T) {
	was, blink, word := image.NewRGBA(image.Rect(0, 0, 80, 50)), image.NewRGBA(image.Rect(0, 0, 80, 50)), image.NewRGBA(image.Rect(0, 0, 80, 50))
	draw.Draw(blink, image.Rect(5, 5, 6, 20), image.White, image.Point{}, draw.Src)
	draw.Draw(word, image.Rect(5, 5, 25, 10), image.White, image.Point{}, draw.Src)
	test.Equal(t, []bool{Alike(was, blink), Alike(was, word)}, []bool{true, false})
}
