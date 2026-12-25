package ui

import (
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

const ZoneMark = "tldp:"

// Clickable makes text clickable. The mark travels inside the line as a link and is taken out before the line is shown.
func Clickable(does, text string) string {
	return "\033]8;;" + ZoneMark + does + "\033\\" + text + "\033]8;;\033\\"
}

// Zone is a clickable part of the screen: a row, and columns from (included) to (not included).
type Zone struct {
	Row, From, To int
	Does          string
}

// Mouse is a click, its release, a drag or a turn of the wheel, and what is under it ("" for nothing).
type Mouse struct {
	Kind, Does string
	By, X      int // By: lines the wheel moved
}

// FindZones takes the marks out of the lines and says where they were. Real links stay, and are zones too.
func FindZones(lines []string) (zones []Zone) {
	for row, line := range lines {
		if !strings.Contains(line, "\033]8;;") {
			continue
		}
		var out strings.Builder
		at, from, does := 0, 0, ""
		for i := 0; i < len(line); {
			if rest, ok := strings.CutPrefix(line[i:], "\033]8;;"); ok {
				url, _, closed := strings.Cut(rest, "\033\\")
				if !closed {
					break
				}
				if does != "" && at > from {
					zones = append(zones, Zone{row, from, at, does})
				}
				code := line[i : i+len("\033]8;;")+len(url)+len("\033\\")]
				ours := strings.HasPrefix(url, ZoneMark) || url == "" && !strings.HasPrefix(does, "open:")
				if from, does = at, strings.TrimPrefix(url, ZoneMark); url != "" && !ours {
					does = "open:" + url
				}
				if !ours {
					out.WriteString(code)
				}
				i += len(code)
				continue
			}
			if line[i] == '\033' {
				if end := strings.IndexByte(line[i:], 'm'); end > 0 {
					out.WriteString(line[i : i+end+1])
					i += end + 1
					continue
				}
			}
			ch, n := utf8.DecodeRuneInString(line[i:])
			out.WriteString(line[i : i+n])
			at += str.Columns(ch)
			i += n
		}
		lines[row] = out.String()
	}
	return
}

var (
	MouseEvent = regexp.MustCompile(`\x1b\[<(\d+);(\d+);(\d+)([Mm])`)
	MouseStart = regexp.MustCompile(`\x1b\[<[\d;]*$`) // the rest comes with the next read
)

var parts = regexp.MustCompile(`\x1b\]8;;[^\x1b]*\x1b\\|\x1b\[[\d;]*m|[\s\S]`)

// Tint puts the hover colour behind columns from (included) to (not included). A shorter line grows to them.
func Tint(line string, from, to int) string {
	return behind(line, from, to, "\033["+InkOf["hover"]+"m")
}

func behind(line string, from, to int, code string) string {
	line += str.Spaces(to - str.Size(str.Clean(line)))
	var out strings.Builder
	at, on, style := 0, false, ""
	for _, p := range parts.FindAllString(line, -1) {
		if p[0] != '\033' {
			if in := from <= at && at < to; in != on {
				if on = in; on {
					out.WriteString(code)
				} else {
					out.WriteString("\033[0m" + style)
				}
			}
			ch, _ := utf8.DecodeRuneInString(p)
			at += str.Columns(ch)
		} else if p[1] == '[' {
			if style += p; p == "\033[0m" {
				style = ""
			}
			if on {
				p += code
			}
		}
		out.WriteString(p)
	}
	if on {
		out.WriteString("\033[0m")
	}
	return out.String()
}

// Always says whether a zone works in every mode: keys and links do.
func Always(does string) bool {
	return strings.HasPrefix(does, "key:") || strings.HasPrefix(does, "open:")
}

// Number gives the i of a zone such as "row:i", or -1.
func (e Mouse) Number(kind string) int {
	if text, ok := strings.CutPrefix(e.Does, kind+":"); ok {
		if n, err := strconv.Atoi(text); err == nil {
			return n
		}
	}
	return -1
}

// canPress says whether a key hint names keys, and not a group of them such as ↑↓.
func canPress(key string) bool {
	for _, k := range strings.Fields(key) {
		if _, err := ParseKeys(k, nil); err != nil {
			return false
		}
	}
	return key != ""
}

// Browse opens a page in the human's browser.
var Browse = func(url string) error {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	cmd := exec.Command(opener, url)
	err := cmd.Start()
	if err == nil {
		go cmd.Wait()
	}
	return err
}
