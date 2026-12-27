package ui

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// Picture is an image over the text of a frame, sent the way kitty made up and Rex takes: as a PNG.
type Picture struct {
	PNG                  string
	Row, Col, Cols, Rows int
}

func (t *Terminal) removePicture() string {
	if t.picture.Rows == 0 {
		return ""
	}
	return fmt.Sprintf("\033_Ga=d,d=I,i=%d,q=2\033\\", 1+t.image)
}

// replace gives what turns the picture on screen into this one. The old one goes last, so that nothing flickers.
func (t *Terminal) replace(now Picture) string {
	if now == t.picture {
		return ""
	}
	old := t.removePicture()
	if t.picture = now; now.Rows == 0 {
		return old
	}
	t.image ^= 1
	var out strings.Builder
	fmt.Fprintf(&out, "\033[%d;%dH", now.Row+1, now.Col+1)
	head, text := fmt.Sprintf("a=T,f=100,i=%d,c=%d,r=%d,C=1,q=2,", 1+t.image, now.Cols, now.Rows), base64.StdEncoding.EncodeToString([]byte(now.PNG))
	for text != "" {
		part, more := text[:min(4096, len(text))], 0
		if text = text[len(part):]; text != "" {
			more = 1
		}
		fmt.Fprintf(&out, "\033_G%sm=%d;%s\033\\", head, more, part)
		head = ""
	}
	return out.String() + old
}
