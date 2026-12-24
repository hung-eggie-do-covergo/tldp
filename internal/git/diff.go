package git

import (
	"regexp"
	"strconv"
	"strings"
)

// Change is one line of a diff. Kind: file, hunk, add, del, same, info or said (a >> line).
type Change struct {
	Kind, File, Place string
	Num               int
	Text              string
	Old               int // the line's number before the change, for an unchanged line
}

var hunkLine = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func ReadDiff(text string) (found []*Change) {
	name, old, new, place := "", 0, 0, ""
	left, right := 0, 0 // lines the current hunk still has, so a deleted "-- x" isn't taken for a file header
	number := func(s string) int {
		if s == "" {
			return 1
		}
		n, _ := strconv.Atoi(s)
		return n
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		var hunk []string
		if strings.HasPrefix(line, "@@ -") {
			hunk = hunkLine.FindStringSubmatch(line)
		}
		c := &Change{Kind: "info", Text: line}
		switch {
		case strings.HasPrefix(line, ">>"):
			c.Kind = "said"
		case hunk != nil:
			old, new, left, right = number(hunk[1]), number(hunk[3]), number(hunk[2]), number(hunk[4])
			c.Kind, place = "hunk", name+":"+hunk[3]
		case left <= 0 && right <= 0:
			if strings.HasPrefix(line, "diff --git") {
				c.Kind = "file"
				_, name, _ = strings.Cut(line, " b/")
			} else if strings.HasPrefix(line, "+++ ") && line != "+++ /dev/null" {
				name = strings.TrimPrefix(strings.TrimPrefix(line[4:], `"`), "b/")
				name = strings.TrimSuffix(strings.TrimSuffix(name, "\t"), `"`)
			}
			place = name
		case strings.HasPrefix(line, "-"):
			c.Kind, c.Num, place = "del", old, name+":"+strconv.Itoa(old)+" (deleted line)"
			old, left = old+1, left-1
		case strings.HasPrefix(line, "+"):
			c.Kind, c.Num, place = "add", new, name+":"+strconv.Itoa(new)
			new, right = new+1, right-1
		case !strings.HasPrefix(line, `\`):
			c.Kind, c.Num, c.Old, place = "same", new, old, name+":"+strconv.Itoa(new)
			old, new, left, right = old+1, new+1, left-1, right-1
		}
		c.File, c.Place = name, place
		found = append(found, c)
	}
	return
}

// Said is a comment and the place it is about.
type Said struct{ Place, Text string }

// DiffComments reads an annotated diff: >> lines belong to the diff line above them.
func DiffComments(text string) (found []Said) {
	all, follows := []Said{}, false
	for _, c := range ReadDiff(text) {
		if c.Kind == "said" {
			text := strings.TrimSpace(c.Text[2:])
			if follows {
				all[len(all)-1].Text += " " + text
			} else {
				all = append(all, Said{c.Place, text})
			}
		}
		follows = c.Kind == "said"
	}
	for _, s := range all {
		if s.Text != "" {
			found = append(found, s)
		}
	}
	return
}
