package status

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
)

// Step is a line of STATUS.md the human can answer: a checklist item, or anything marked "(you)".
type Step struct {
	Line    string // as it stands in the file, without control characters
	At      int
	Mark    byte   // x, ?, ~, a space, or 0 without a checkbox
	Text    string // without its id
	ID      string // what follows ^, or ""
	Section string
	Yours   bool
}

var youMark = regexp.MustCompile(`\s*\(you\)`)

// StepAt reads line i of the status, or gives nil if it isn't a step.
func StepAt(status []string, i int) *Step {
	if i < 0 || i >= len(status) {
		return nil
	}
	s := &Step{Line: status[i], At: i, Yours: strings.Contains(status[i], "(you)")}
	at := StepRow.FindStringSubmatchIndex(s.Line)
	switch {
	case at != nil:
		s.Mark, s.Text = s.Line[at[2]], s.Line[at[1]:]
	case s.Yours && !strings.HasPrefix(s.Line, "#"):
		s.Text = strings.TrimPrefix(strings.TrimSpace(s.Line), "- ")
	default:
		return nil
	}
	s.Text, s.ID = CutID(s.Text)
	s.Text = strings.TrimSpace(youMark.ReplaceAllString(s.Text, ""))
	for j := i; j >= 0 && s.Section == ""; j-- {
		if name, ok := strings.CutPrefix(status[j], "## "); ok {
			s.Section = strings.TrimSpace(name)
		}
	}
	return s
}

func (s *Step) Done() bool { return s.Mark == 'x' }

// Said is done by the agent's word alone.
func (s *Step) Said() bool { return s.Mark == '?' }

// Find looks for the step in a newer status: nearest first, since two sections can hold the same words.
func (s *Step) Find(status []string) *Step {
	for off := 0; off <= len(status); off++ {
		for _, i := range []int{s.At + off, s.At - off} {
			if now := StepAt(status, i); now != nil && now.Text == s.Text && now.Section == s.Section {
				return now
			}
		}
	}
	return nil
}

// --- what the agent is told

const readAgain = "STATUS.md already shows this, so read it again before you edit it."

// Answer is the message for the agent. what: tick, untick, after, before, comment or approve, or "after approved".
func (s *Step) Answer(what, text string) string {
	name := `"` + s.Text + `"`
	if s.Section != "" {
		name += " (" + s.Section + ")"
	}
	lines := []string{}
	add := func(l string) { lines = append(lines, l) }
	mine := func(before string) {
		if text != "" {
			add(before + text)
		}
	}
	switch what {
	case "approve": // typed into the terminal, where a line break would send it half-done
		said := "I approve " + name + ". Go ahead with that, and only that."
		if text != "" {
			said += " My note: " + strings.TrimRight(text, ". ") + "."
		}
		return said + " If it has changed since you wrote it, or takes more than it says, ask me first. (Sent with the approve key in my tl;dp pane.)"
	case "after approved", "before approved": // one line, for the same reason
		return `I added "` + text + `" right ` + strings.Fields(what)[0] + " " + name + ", and I approve it: when its turn comes, go ahead with that, and only that, " +
			"without asking me again. If it isn't clear what I mean, or takes more than it says, ask me first. " + readAgain + " (Sent with the approve key in my tl;dp pane.)"
	case "comment":
		state := map[byte]string{'x': "ticked as done", '?': "done, you say", '~': "in progress", ' ': "still open"}[s.Mark]
		return "About " + name + str.Or(map[bool]string{true: ", " + state}[state != ""], "") + ": " + text
	case "untick":
		if s.Yours {
			add("I unticked " + name + ": my part isn't done after all.")
			mine("Why: ")
			add("Hold off on whatever depends on it until I tick it. If you already built on it, tell me what is affected.")
			break
		}
		add("I unticked " + name + ". I don't think it was done, or not properly.")
		mine("What looks wrong: ")
		add("Check the real result again, not your earlier answer or your memory of it. Fix what is missing, and look at later steps that built on it.")
		add("Tick it once you have seen it work, and tell me what you checked and what you found. If it was right all along, say so and show me why.")
	case "tick":
		if s.Yours {
			add("I've done my part: " + name + ".")
			mine("Details: ")
			add("Check that it's there, then carry on with what was waiting for it.")
			break
		}
		if s.Said() {
			add("I accept " + name + " as done.")
			mine("But note: ")
			break
		}
		add("I ticked " + name + ": it's already done, by me or somewhere else. Don't do it again.")
		mine("Details: ")
		if s.Mark == '~' {
			add("Stop working on it. If you have unfinished changes for it, tell me before you throw them away.")
		}
		add("Take a quick look at what is there, since later steps may build on it, then go on. If you can't find it, ask me instead of redoing it.")
	case "remove":
		add("I removed " + name + " from the list, with what was indented under it.")
		mine("Why: ")
		if s.Done() || s.Said() {
			add("It was done, so leave the result as it is unless I say otherwise.")
			break
		}
		add("Don't do it. If you have started, stop, and tell me about unfinished changes before you throw them away.")
		add("If a later step can't be done without it, say so.")
	case "after":
		add(`There is still something to do. I added "` + text + `" right after ` + name + ".")
		add("Do it in that order. If you are already past that point, do it next, and check whether it changes anything you did since.")
		add("If it isn't clear what I mean, ask before you start.")
	case "before":
		add(`Something has to come first. I added "` + text + `" right before ` + name + ".")
		switch s.Mark {
		case 'x', '?':
			add("That step is already done, so do the new one next, then check whether the old one has to be redone.")
		case '~':
			add("You are on that step now. Pause it and do the new one first, unless stopping halfway would break something.")
		default:
			add("Don't start that step until the new one is done.")
		}
		add("If it isn't clear what I mean, ask before you start.")
	}
	add(readAgain)
	return strings.Join(lines, "\n")
}

// News is the same in one line, for the agent that leads this one.
func (s *Step) News(what, text string) string {
	if what == "approve" || strings.HasSuffix(what, " approved") {
		said := `I approved "` + s.Text + `".`
		if what != "approve" {
			said = `I added "` + text + `" and approved it.`
		} else if text != "" {
			said += " " + text
		}
		return said
	}
	line, _, _ := strings.Cut(s.Answer(what, text), "\n")
	if text != "" && !strings.Contains(line, text) {
		line += " " + text
	}
	return line
}

// FindStep gives the only open step with these words, or the one that is exactly this.
func FindStep(status []string, words string) (found *Step) {
	n := 0
	for i := range status {
		s := StepAt(status, i)
		if s == nil {
			continue
		}
		if s.Text == words || s.ID != "" && s.ID == strings.TrimPrefix(words, "^") {
			return s
		}
		if !s.Done() && !s.Said() && strings.Contains(strings.ToLower(s.Text), strings.ToLower(words)) {
			found, n = s, n+1
		}
	}
	if n != 1 {
		return nil
	}
	return
}

// add puts a step at the end of the section, or with none after the last step, or as the first.
func add(d, section, text string) error {
	old, line := load(d), "- [ ] "+text
	if section != "" {
		lines := strings.Split(strings.TrimRight(old, "\n"), "\n")
		i := slices.Index(lines, "## "+section)
		if i < 0 {
			return save(d, strings.Join(slices.Insert(lines, len(lines), "", "## "+section, line), "\n")+"\n")
		}
		for i++; i < len(lines) && !strings.HasPrefix(lines[i], "## "); {
			i++
		}
		for lines[i-1] == "" {
			i--
		}
		return save(d, strings.Join(slices.Insert(lines, i, line), "\n")+"\n")
	}
	doc := Read(d)
	rest, _ := CutLogs(doc)
	for i := len(rest) - 1; i >= 0; i-- {
		if s := StepAt(rest, i); s != nil && s.Mark != 0 && Indented(s.Line) == 0 && !s.Yours && !waitingName.MatchString("## "+s.Section) {
			return s.change(d, "after", text)
		}
	}
	if strings.Contains(old, NoSteps) {
		return save(d, strings.Replace(old, NoSteps, line, 1))
	}
	return save(d, strings.TrimRight(old, "\n")+"\n\n## Steps\n"+line+"\n")
}

func Added(text string) string {
	return `I added "` + text + `" to your steps. Do it when you get there. If it isn't clear what I mean, ask before you start.
` + readAgain
}

// NoSteps is what a new STATUS.md says.
const NoSteps = "No steps yet. The agent writes them here."

// Unmarked says whether steps are left, or not written yet, and none is marked as the one being worked on.
func Unmarked(status []string) bool {
	open := false
	for _, l := range status {
		if m := StepRow.FindStringSubmatch(l); m != nil {
			if m[1] == "~" {
				return false
			}
			open = open || m[1] == " "
		}
		open = open || l == NoSteps
	}
	return open
}

const MarkIt = "(No step in STATUS.md is marked [~]: mark the one you start on, or add it.)\n"

var Indented = func(l string) int { return len(l) - len(strings.TrimLeft(l, " \t")) }

// under gives where a step ends, with what belongs to it: its wrapped text and sub-steps.
func under(lines []string, i int) int {
	end := i + 1
	for end < len(lines) && strings.TrimSpace(lines[end]) != "" && Indented(lines[end]) > Indented(lines[i]) {
		end++
	}
	return end
}

// Change makes the human's edit in STATUS.md. Their tick or untick outweighs a proof.
func (s *Step) Change(d, what, text string) error {
	return store.Locked(d, func() error {
		if err := s.change(d, what, text); err != nil || what != "tick" && what != "untick" {
			return err
		}
		return s.byHuman(d, what == "tick")
	})
}

// change works on the list as it is now, since the agent changes it too.
func (s *Step) change(d, what, text string) error {
	lines := strings.Split(load(d), "\n")
	plain := make([]string, len(lines))
	for i, l := range lines {
		plain[i] = str.Clean(strings.TrimSuffix(l, "\r"))
	}
	now := s.Find(plain)
	if now == nil || (what == "tick" || what == "untick") && now.Mark != s.Mark {
		return fmt.Errorf("the agent just changed that step, look again")
	}
	i, l := now.At, lines[now.At]
	at := StepRow.FindStringSubmatchIndex(l)
	switch what {
	case "tick", "untick", "say", "start":
		mark := map[string]string{"tick": "x", "untick": " ", "say": "?", "start": "~"}[what]
		if at != nil {
			lines[i] = l[:at[2]] + mark + l[at[3]:]
		} else {
			lines[i] = l[:Indented(l)] + "- [" + mark + "] " + strings.TrimPrefix(strings.TrimLeft(l, " \t"), "- ")
		}
	case "approve":
		if at != nil {
			l = l[:at[2]] + "~" + l[at[3]:]
		}
		lines[i] = strings.Replace(l, "(you)", "(approved)", 1)
	case "approved": // ahead of its turn, so it isn't being worked on yet
		lines[i] = strings.TrimRight(l, " \t\r") + " (approved)"
	case "remove":
		lines = append(lines[:i:i], lines[under(lines, i):]...)
	case "after", "before":
		head := l[:Indented(l)] + "- ["
		if at != nil {
			head = l[:at[2]]
		}
		if what == "after" {
			i = under(lines, i)
		}
		lines = append(lines[:i:i], append([]string{head + " ] " + text}, lines[i:]...)...)
	default:
		return nil
	}
	return save(d, strings.Join(lines, "\n"))
}
