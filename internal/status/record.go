package status

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// record is the list that tldp keeps itself. STATUS.md is written from it.
type record struct {
	Last int   `json:"last"` // the number of the newest id; none is used twice
	Rows []row `json:"rows"`
}

// row is a step, or with no State a line of text: the title, a heading, prose.
type row struct {
	Text     string  `json:"text"`
	Indent   string  `json:"indent,omitempty"`
	ID       string  `json:"id,omitempty"`
	State    string  `json:"state,omitempty"`
	Yours    bool    `json:"you,omitempty"`
	Approved bool    `json:"approved,omitempty"`
	Since    float64 `json:"since,omitempty"` // when it got its state
}

var stateOf = map[string]string{" ": "open", "~": "doing", "?": "said", "x": "done", "X": "done"}
var markOf = map[string]string{"open": " ", "doing": "~", "said": "?", "done": "x"}

var (
	written  = regexp.MustCompile(`^(\s*)(?:[-*] )?\[([ x~?X])\]\s*(.*)$`)
	yours    = regexp.MustCompile(`\s*\(you(?::\s*([^)]*))?\)`)
	approved = regexp.MustCompile(`\s*\(approved\)`)
)

func recordFile(d string) string { return filepath.Join(d, "steps.json") }

// Kept says whether tldp keeps this list. An older one is a STATUS.md that the agent edits.
func Kept(d string) bool { return store.Exists(recordFile(d)) }

// How tells the agent the way to change such a list.
func How(d string) string {
	if !Kept(d) {
		return ""
	}
	name := filepath.Base(d)
	return fmt.Sprintf("(Change this list with `tldp step %[1]s start ID`, `tldp done %[1]s ID`, `tldp step %[1]s add TEXT` or `tldp plan %[1]s < FILE`, not by editing STATUS.md.\n"+
		"A step marked (you) that they answered in chat: `tldp answered %[1]s ID \"THEIR WORDS\"`.)\n", name)
}

func kept(d string) (r record) {
	store.Load(recordFile(d), &r)
	return
}

// parse reads Markdown. A line that waits for the user is a step, with or without a checkbox.
func parse(doc string) (rows []row) {
	for _, l := range strings.Split(strings.TrimRight(doc, "\n"), "\n") {
		l = strings.TrimRight(str.Clean(l), " \t\r")
		m := written.FindStringSubmatch(l)
		if m == nil && yours.MatchString(l) && !strings.HasPrefix(l, "#") {
			m = []string{l, l[:Indented(l)], " ", strings.TrimPrefix(strings.TrimSpace(l), "- ")}
		}
		if m == nil {
			rows = append(rows, row{Text: l})
			continue
		}
		r := row{Indent: m[1], State: stateOf[m[2]], Yours: yours.MatchString(m[3]), Approved: approved.MatchString(m[3])}
		text := approved.ReplaceAllString(yours.ReplaceAllString(m[3], " ($1)"), "")
		text, r.ID = CutID(strings.ReplaceAll(text, " ()", ""))
		r.Text = strings.TrimSpace(text)
		rows = append(rows, r)
	}
	return
}

func (r record) String() string { return r.doc(func(row) bool { return true }) }

func (x row) finished() bool { return x.State == "done" || x.State == "said" }

// doc gives the list with only these steps. A section goes with the last of its steps, and one without steps stays.
func (r record) doc(keep func(row) bool) (doc string) {
	part, top, steps, kept := "", true, 0, 0
	end := func() {
		if top || steps == 0 || kept > 0 {
			doc += part
		}
		part, top, steps, kept = "", false, 0, 0
	}
	for _, x := range r.Rows {
		if x.State == "" {
			if strings.HasPrefix(x.Text, "## ") {
				end()
			}
			part += x.Text + "\n"
			continue
		}
		if steps++; !keep(x) {
			continue
		}
		kept++
		part += x.Indent + "- [" + markOf[x.State] + "] " + x.Text + " ^" + x.ID
		if x.Yours {
			part += " (you)"
		}
		if x.Approved {
			part += " (approved)"
		}
		part += "\n"
	}
	end()
	return
}

// left is what STATUS.md says. An agent pays for every line it reads there, so what is finished is in DONE.md.
func (r record) left() string { return r.doc(func(x row) bool { return !x.finished() }) }

// file is what STATUS.md has to say now.
func (r record) file() string {
	if Short() {
		return r.left()
	}
	return r.String()
}

func (r record) write(d string) error {
	if err := store.Replace(filepath.Join(d, "DONE.md"), r.doc(row.finished)); err != nil {
		return err
	}
	return store.Replace(filepath.Join(d, "STATUS.md"), r.file())
}

// load gives the list as Markdown, and save takes it back.
func load(d string) string {
	if Kept(d) {
		return kept(d).String()
	}
	return store.Read(filepath.Join(d, "STATUS.md"))
}

func save(d, doc string) error {
	if !Kept(d) {
		return store.Replace(filepath.Join(d, "STATUS.md"), doc)
	}
	return kept(d).with(d, parse(doc))
}

// with stores these rows in place of the old ones. New steps get an id, and those in another state the time.
func (r record) with(d string, rows []row) error {
	old, used := map[string]row{}, map[string]bool{"": true}
	for _, x := range r.Rows {
		old[x.ID] = x
	}
	for _, x := range rows {
		used[x.ID] = true
	}
	seen := map[string]bool{"": true}
	for i := range rows {
		x := &rows[i]
		if x.State == "" {
			continue
		}
		for seen[x.ID] {
			r.Last++
			if id := fmt.Sprint("s", r.Last); !used[id] {
				x.ID = id
			}
		}
		seen[x.ID] = true
		if x.Since = old[x.ID].Since; old[x.ID].State != x.State && r.Rows != nil { // of a converted list nobody knows
			x.Since = proc.Now()
		}
	}
	r.Rows = rows
	if err := store.Save(recordFile(d), r); err != nil {
		return err
	}
	return r.write(d)
}

// Keep makes tldp keep this list from now on. Of what is ticked, only what was proved or was the user's part is done.
func Keep(d string) error {
	return store.Locked(d, func() error {
		rows, proofs := parse(load(d)), Proofs(d)
		for i := range rows {
			if x := &rows[i]; x.State == "done" && !x.Yours && proofs[x.ID].Passed == 0 {
				x.State = "said"
			}
		}
		return record{}.with(d, rows)
	})
}

// Convert is Keep for a list that an agent has edited until now. old: where it stays as it was. tell: what the agent has to know.
func Convert(d string) (said int, old, tell string, err error) {
	old = filepath.Join(d, "STATUS.old.md")
	if err = store.Write(old, store.Read(filepath.Join(d, "STATUS.md"))); err != nil {
		return
	}
	if err = Keep(d); err != nil {
		return
	}
	_, said, _ = Marks(Read(d))
	return said, old, fmt.Sprintf(`tldp keeps your list from now on. Your work stays the same, only how you change the list is different.
Don't edit STATUS.md any more: an edit is put back. It has the steps that are left, each with its id, the word after ^.
Before a step: tldp step %[1]s start ID. After it: tldp done %[1]s ID.
A new one: tldp step %[1]s add "..." [--section "..."] [--proof 'CMD'] [--you]. The whole list: tldp plan %[1]s < FILE.
A step without a proof is only "said done" until the user accepts it, so give it one where a command can show the result.
All of it: tldp skill`, filepath.Base(d)), nil
}

// Plan replaces the whole list with what the agent wrote. It can't tick, approve or take over a step that way. gone: what it left out.
func Plan(d, doc string) (gone []string, err error) {
	rows := parse(doc)
	ids, steps := map[string]bool{}, 0
	for _, x := range rows {
		if x.State != "" {
			steps++
		}
		if x.ID != "" && ids[x.ID] {
			return nil, fmt.Errorf("two steps end in ^%s", x.ID)
		}
		ids[x.ID] = true
	}
	if steps == 0 {
		return nil, errors.New("there are no steps in it: write each as \"- [ ] step\"")
	}
	err = store.Locked(d, func() error {
		was := kept(d)
		left, proofs := sectioned(was.Rows), Proofs(d)
		planned := sectioned(rows)
		take := func(same func(old, new placed) bool, new *placed) (old row) {
			if i := slices.IndexFunc(left, func(o placed) bool { return same(o, *new) }); i >= 0 {
				old = *left[i].row
				left = slices.Delete(left, i, i+1)
			}
			return
		}
		olds := make([]row, len(planned))
		for i := range planned { // by id first, so that a copy of its words can't take a step's place
			if planned[i].ID != "" {
				olds[i] = take(func(o, n placed) bool { return o.ID == n.ID }, &planned[i])
			}
		}
		for i := range planned {
			x, old := &planned[i], olds[i]
			if x.ID == "" {
				old = take(func(o, n placed) bool { return o.Text == n.Text && o.section == n.section && !ids[o.ID] }, x)
				x.ID = old.ID
			}
			if x.replaces(old); x.State == "said" && proofs[x.ID] != (Proof{}) { // only that can settle it
				x.State = "open"
			}
		}
		for _, o := range left {
			if o.finished() { // STATUS.md doesn't show those, so a plan made from it can't
				rows = back(rows, o)
			} else {
				gone = append(gone, o.Text)
			}
		}
		return was.with(d, rows)
	})
	return
}

// back puts a finished step under its heading again, below the other finished ones.
func back(rows []row, o placed) []row {
	at := 0
	if o.section != "" {
		if at = slices.IndexFunc(rows, func(x row) bool { return x.State == "" && x.Text == o.section }) + 1; at == 0 {
			rows = append(rows, row{}, row{Text: o.section})
			at = len(rows)
		}
	}
	for at < len(rows) && (rows[at].finished() || rows[at].State == "" && rows[at].Text != "" && !strings.HasPrefix(rows[at].Text, "## ")) {
		at++
	}
	return slices.Insert(rows, at, *o.row)
}

type placed struct {
	*row
	section string
}

// sectioned gives the steps, each with the heading it is under.
func sectioned(rows []row) (steps []placed) {
	section := ""
	for i := range rows {
		if x := &rows[i]; x.State != "" {
			steps = append(steps, placed{x, section})
		} else if strings.HasPrefix(x.Text, "## ") {
			section = x.Text
		}
	}
	return
}

// replaces takes from the old step what only a proof or the user can give.
func (x *row) replaces(old row) {
	x.Yours = x.Yours || old.Yours
	same := x.Text == old.Text
	x.Approved = same && old.Approved
	if x.State != "done" && x.State != "said" {
		return
	}
	switch {
	case same && old.State == "done":
		x.State = "done"
	case x.Yours:
		x.State = "open"
	default:
		x.State = "said"
	}
}

// putBack undoes an edit of STATUS.md itself, keeps it beside, and says what to do instead.
func putBack(d string) error {
	f, edited := filepath.Join(d, "STATUS.md"), filepath.Join(d, "STATUS.edited.md")
	if !Kept(d) || store.Read(f) == kept(d).file() {
		return nil
	}
	return store.Locked(d, func() error {
		now, r := store.Read(f), kept(d)
		if now == r.file() {
			return nil
		}
		if now == r.String() || now == r.left() { // written before STATUS.md could leave out what is finished
			return r.write(d)
		}
		if err := store.Write(edited, now); err != nil {
			return err
		}
		if err := r.write(d); err != nil {
			return err
		}
		return store.AddNote(d, "tldp", "STATUS.md was edited by hand. tldp writes that file, so I put it back. Your version is in "+edited+
			": `tldp plan "+filepath.Base(d)+" < "+edited+"` makes it the list.\n"+strings.TrimSpace(How(d)))
	})
}

// Add puts a step after another, or at the end of a section, or after the last one. It gives the id, if tldp keeps the list.
// there: an open step says the same already, so nothing was added.
func Add(d, section string, after *Step, text string) (id string, there bool, err error) {
	text = approved.ReplaceAllString(text, "") // only the user's key gives that
	err = store.Locked(d, func() error {
		for _, x := range parse(load(d)) {
			if x.State != "" && !x.finished() && x.Text == parse("- [ ] " + text)[0].Text {
				id, there = x.ID, true
				return nil
			}
		}
		had := map[string]bool{}
		for _, x := range kept(d).Rows {
			had[x.ID] = true
		}
		var err error
		if after != nil {
			err = after.change(d, "after", text)
		} else {
			err = add(d, section, text)
		}
		for _, x := range kept(d).Rows {
			if !had[x.ID] {
				id = x.ID
			}
		}
		return err
	})
	return
}

// Accept takes the agent's word for all it said was done by then, and gives how many steps that is.
func Accept(d string, by float64) (n int, err error) {
	err = store.Locked(d, func() error {
		r := kept(d)
		rows := slices.Clone(r.Rows)
		for i := range rows {
			if rows[i].State == "said" && rows[i].Since <= by {
				rows[i].State = "done"
				n++
			}
		}
		if n == 0 {
			return nil
		}
		return r.with(d, rows)
	})
	return
}

// Settled says when each step was done, or said to be.
func Settled(d string) map[string]float64 {
	at := map[string]float64{}
	for _, x := range kept(d).Rows {
		if x.State == "said" || x.State == "done" {
			at[x.ID] = x.Since
		}
	}
	return at
}
