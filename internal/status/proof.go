package status

import (
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Proof is what has to be true before a step counts as done: a command that passes, or a check that says a value.
type Proof struct {
	Cmd     string  `json:"cmd,omitempty"`
	Dir     string  `json:"dir,omitempty"` // where the command runs
	Check   string  `json:"check,omitempty"`
	Value   string  `json:"value,omitempty"`
	Code    string  `json:"code,omitempty"`   // what the work tree held then
	Passed  float64 `json:"passed,omitempty"` // when; 0 is not yet
	ByHuman bool    `json:"by_human,omitempty"`
	Said    string  `json:"said,omitempty"`    // what the human answered in chat, which settled it
	Held    bool    `json:"held,omitempty"`    // the human unticked it, so the check may not tick it again
	Changed bool    `json:"changed,omitempty"` // it was another proof before
}

// stepID is at the end of a step, as in "- [ ] tests pass ^tests". Only a mark such as (you) can follow it.
var stepID = regexp.MustCompile(`\s\^([A-Za-z][\w-]*)((?:\s*\((?:you|approved)\))*)\s*$`)

// CutID takes the id off a line.
func CutID(line string) (rest, id string) {
	m := stepID.FindStringSubmatchIndex(line)
	if m == nil {
		return line, ""
	}
	return line[:m[0]] + line[m[4]:m[5]], line[m[2]:m[3]]
}

// ByID gives the step with this id. nil: there is none, or more than one.
func ByID(status []string, id string) (found *Step) {
	for i := range status {
		if s := StepAt(status, i); s != nil && s.ID == id {
			if found != nil {
				return nil
			}
			found = s
		}
	}
	return
}

func proofFile(d string) string { return filepath.Join(d, ".proofs.json") }

// Shot is where a proof can leave a picture of what it saw.
func Shot(d, id string) string { return filepath.Join(d, "proofs", id+".png") }

func Proofs(d string) map[string]Proof {
	all := map[string]Proof{}
	store.Load(proofFile(d), &all)
	return all
}

// Prove sets what a step needs. A pass of an earlier proof doesn't count for a new one.
func Prove(d, id string, p Proof) error {
	return store.Locked(d, func() error {
		all := Proofs(d)
		was, had := all[id]
		p.Changed = had && (was.Changed || was.Cmd != p.Cmd || was.Check != p.Check || was.Value != p.Value)
		all[id] = p
		return store.Save(proofFile(d), all)
	})
}

// Proven records the result of a step's command, and ticks or unticks the step.
func Proven(d, id string, ran Proof, passed bool) error {
	return store.Locked(d, func() error {
		all, s := Proofs(d), ByID(Read(d), id)
		p, has := all[id]
		if s == nil || p.Cmd != ran.Cmd {
			return errors.New("the step or its proof changed meanwhile, run it again")
		}
		if has {
			if p.Passed, p.ByHuman = 0, false; passed {
				p.Passed, p.Code = proc.Now(), ran.Code
			}
			all[id] = p
			if err := store.Save(proofFile(d), all); err != nil {
				return err
			}
		}
		if passed && !has && Kept(d) {
			return s.change(d, "say", "")
		} else if passed {
			return s.change(d, "tick", "")
		} else if s.Done() { // an open one may be marked as being worked on
			return s.change(d, "untick", "")
		}
		return nil
	})
}

// AskedAt gives when a step got its state: since then it waits for the human.
func AskedAt(d, id string) time.Time {
	for _, x := range kept(d).Rows {
		if x.ID == id {
			return time.UnixMilli(int64(x.Since * 1000))
		}
	}
	return time.Time{}
}

// Answered settles a step with what the human said in chat.
func Answered(d, id, words string) error {
	return store.Locked(d, func() error {
		s := ByID(Read(d), id)
		if s == nil {
			return errors.New("the step changed meanwhile, look again")
		}
		if err := s.change(d, "tick", ""); err != nil {
			return err
		}
		all := Proofs(d)
		all[id] = Proof{Said: words, Passed: proc.Now()}
		return store.Save(proofFile(d), all)
	})
}

// byHuman keeps the human's word on a step: it counts without the proof.
func (s *Step) byHuman(d string, ticked bool) error {
	all := Proofs(d)
	p, ok := all[s.ID]
	if !ok {
		return nil
	}
	if p.Said != "" {
		delete(all, s.ID)
		return store.Save(proofFile(d), all)
	}
	if p.Passed, p.ByHuman, p.Held = 0, ticked, !ticked; ticked {
		p.Passed = proc.Now()
	}
	all[s.ID] = p
	return store.Save(proofFile(d), all)
}

// Enforce unticks steps that nothing proved, and ticks those whose check says so. values: what the checks say, if known.
func Enforce(d string, values map[string]string) error {
	if err := putBack(d); err != nil {
		return err
	}
	if !store.Exists(proofFile(d)) {
		return nil
	}
	return store.Locked(d, func() error {
		all, moved := Proofs(d), false
		for id, p := range all {
			s := ByID(Read(d), id)
			if s == nil {
				continue
			}
			says := p.Check != "" && !p.Held && slices.Contains(strings.Split(values[p.Check], str.Sep), p.Value)
			switch {
			case p.Said != "" && !s.Done(): // asked again
				delete(all, id)
				moved = true
				continue
			case says && (!s.Done() || p.Passed == 0):
				if p.Passed, moved = proc.Now(), true; !s.Done() {
					if err := s.change(d, "tick", ""); err != nil {
						return err
					}
				}
			case (s.Done() || s.Said()) && p.Passed == 0:
				if err := s.change(d, "untick", ""); err != nil {
					return err
				}
				if err := store.AddNote(d, "tldp", s.unproven(filepath.Base(d), p)); err != nil {
					return err
				}
			case !s.Done() && p.Passed > 0: // reopened, so it has to be proved again
				p.Passed, p.ByHuman, moved = 0, false, true
			}
			all[id] = p
		}
		if !moved {
			return nil
		}
		return store.Save(proofFile(d), all)
	})
}

func (s *Step) unproven(name string, p Proof) string {
	how := "Run `tldp done " + name + " " + s.ID + "`: it runs the proof, and ticks the step if that passes."
	if p.Check != "" {
		how = `It ticks itself when "` + p.Check + `" says "` + p.Value + `".`
	}
	return `I unticked "` + s.Text + `", because nothing has proved it. ` + how
}

// Text says in a few words what a step needs, or what settled it. now: what its work tree holds, or "".
func (p Proof) Text(done bool, now string) string {
	switch {
	case done && p.Passed == 0:
		return "not proved"
	case done && p.Said != "":
		return `you said "` + str.Short(p.Said, 60) + `"`
	case done && p.ByHuman:
		return "your word"
	case done:
		text := "proved " + str.Ago(proc.Now()-p.Passed) + " ago"
		if p.Code != "" && now != "" && p.Code != now {
			text += ", code changed since"
		}
		return text
	case p.Held:
		return "you unticked it"
	}
	text := "proof: " + str.Short(p.Cmd, 60)
	if p.Check != "" {
		text = "when " + p.Check + " is " + p.Value
	}
	if p.Changed {
		text = "changed " + text
	}
	return text
}
