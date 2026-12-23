package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Step is a line of STATUS.md the human can answer: a checklist item, or anything marked "(you)".
type Step struct {
	Line    string // as it stands in the file, without control characters
	At      int
	Mark    byte // x, ~, a space, or 0 without a checkbox
	Text    string
	Section string
	Yours   bool
}

var (
	stepMark = regexp.MustCompile(zoneMark + `step:(\d+)\x1b`)
	youMark  = regexp.MustCompile(`\s*\(you\)`)
)

// stepAt reads line i of the status, or gives nil if it isn't a step.
func stepAt(status []string, i int) *Step {
	if i < 0 || i >= len(status) {
		return nil
	}
	s := &Step{Line: status[i], At: i, Yours: strings.Contains(status[i], "(you)")}
	at := stepRow.FindStringSubmatchIndex(s.Line)
	switch {
	case at != nil:
		s.Mark, s.Text = s.Line[at[2]], s.Line[at[1]:]
	case s.Yours && !strings.HasPrefix(s.Line, "#"):
		s.Text = strings.TrimPrefix(strings.TrimSpace(s.Line), "- ")
	default:
		return nil
	}
	s.Text = strings.TrimSpace(youMark.ReplaceAllString(s.Text, ""))
	for j := i; j >= 0 && s.Section == ""; j-- {
		if name, ok := strings.CutPrefix(status[j], "## "); ok {
			s.Section = strings.TrimSpace(name)
		}
	}
	return s
}

func (s *Step) done() bool { return s.Mark == 'x' }

// find looks for the step in a newer status: nearest first, since two sections can hold the same words.
func (s *Step) find(status []string) *Step {
	for off := 0; off <= len(status); off++ {
		for _, i := range []int{s.At + off, s.At - off} {
			if now := stepAt(status, i); now != nil && now.Text == s.Text && now.Section == s.Section {
				return now
			}
		}
	}
	return nil
}

// numbered marks each step with its line number, which clean text can't contain, so that drawing can say which is which.
func numbered(status []string) []string {
	out := append([]string{}, status...)
	for i := range out {
		if stepAt(status, i) != nil {
			out[i] += "\x00" + strconv.Itoa(i)
		}
	}
	return out
}

// touchable takes the number off a line, and gives what makes its drawn rows clickable.
func touchable(l string) (string, func([]string) []string) {
	l, id, ok := strings.Cut(l, "\x00")
	return l, func(rows []string) []string {
		if ok {
			on, off := "\033]8;;"+zoneMark+"step:"+id+"\033\\", "\033]8;;\033\\"
			for i, r := range rows {
				rows[i] = on + strings.ReplaceAll(r, off, off+on) + off // a link inside ends the zone, so start it again
			}
		}
		return rows
	}
}

func stepOf(row string) int {
	if m := stepMark.FindStringSubmatch(row); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return -1
}

// --- what the agent is told

// answer is the message for the agent. what: tick, untick, after, before, comment or approve.
func (s *Step) answer(what, text string) string {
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
	const file = "STATUS.md already shows this, so read it again before you edit it."
	switch what {
	case "approve": // typed into the terminal, where a line break would send it half-done
		said := "I approve " + name + ". Go ahead with that, and only that."
		if text != "" {
			said += " My note: " + strings.TrimRight(text, ". ") + "."
		}
		return said + " If it has changed since you wrote it, or takes more than it says, ask me first. (Sent with the approve key in my tl;dp pane.)"
	case "comment":
		state := map[byte]string{'x': "ticked as done", '~': "in progress", ' ': "still open"}[s.Mark]
		return "About " + name + or(map[bool]string{true: ", " + state}[state != ""], "") + ": " + text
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
		add("I ticked " + name + ": it's already done, by me or somewhere else. Don't do it again.")
		mine("Details: ")
		if s.Mark == '~' {
			add("Stop working on it. If you have unfinished changes for it, tell me before you throw them away.")
		}
		add("Take a quick look at what is there, since later steps may build on it, then go on. If you can't find it, ask me instead of redoing it.")
	case "after":
		add(`There is still something to do. I added "` + text + `" right after ` + name + ".")
		add("Do it in that order. If you are already past that point, do it next, and check whether it changes anything you did since.")
		add("If it isn't clear what I mean, ask before you start.")
	case "before":
		add(`Something has to come first. I added "` + text + `" right before ` + name + ".")
		switch s.Mark {
		case 'x':
			add("That step is already done, so do the new one next, then check whether the old one has to be redone.")
		case '~':
			add("You are on that step now. Pause it and do the new one first, unless stopping halfway would break something.")
		default:
			add("Don't start that step until the new one is done.")
		}
		add("If it isn't clear what I mean, ask before you start.")
	}
	add(file)
	return strings.Join(lines, "\n")
}

// noSteps is what a new STATUS.md says.
const noSteps = "No steps yet. The agent writes them here."

// unmarked says whether steps are left, or not written yet, and none is marked as the one being worked on.
func unmarked(status []string) bool {
	open := false
	for _, l := range status {
		if m := stepRow.FindStringSubmatch(l); m != nil {
			if m[1] == "~" {
				return false
			}
			open = open || m[1] == " "
		}
		open = open || l == noSteps
	}
	return open
}

const markIt = "(No step in STATUS.md is marked [~]: mark the one you start on, or add it.)\n"

// unlisted is what a busy agent does while it has marked no step, or "".
func (p *Pane) unlisted() string {
	if p.who == nil || p.who.State != "working" || p.busySince.IsZero() || time.Since(p.busySince) < 10*time.Second {
		return ""
	}
	steps, _ := cutLogs(p.status)
	for _, l := range steps {
		if m := stepRow.FindStringSubmatch(l); m != nil && m[1] == "~" {
			return ""
		}
	}
	return or(p.who.Msg, "Working on something")
}

var indented = func(l string) int { return len(l) - len(strings.TrimLeft(l, " \t")) }

// change makes the edit in STATUS.md. It works on the file as it is now, since the agent writes it too.
func (s *Step) change(d, what, text string) error {
	f := filepath.Join(d, "STATUS.md")
	lines := strings.Split(read(f), "\n")
	plain := make([]string, len(lines))
	for i, l := range lines {
		plain[i] = clean(strings.TrimSuffix(l, "\r"))
	}
	now := s.find(plain)
	if now == nil || (what == "tick" || what == "untick") && now.Mark != s.Mark {
		return fmt.Errorf("the agent just changed that step, look again")
	}
	i, l := now.At, lines[now.At]
	at := stepRow.FindStringSubmatchIndex(l)
	switch what {
	case "tick", "untick":
		mark := map[string]string{"tick": "x", "untick": " "}[what]
		if at != nil {
			lines[i] = l[:at[2]] + mark + l[at[3]:]
		} else {
			lines[i] = l[:indented(l)] + "- [" + mark + "] " + strings.TrimPrefix(strings.TrimLeft(l, " \t"), "- ")
		}
	case "approve":
		if at != nil {
			l = l[:at[2]] + "~" + l[at[3]:]
		}
		lines[i] = strings.Replace(l, "(you)", "(approved)", 1)
	case "after", "before":
		head := l[:indented(l)] + "- ["
		if at != nil {
			head = l[:at[2]]
		}
		if what == "after" { // past what belongs to the step: its wrapped text and sub-steps
			for i++; i < len(lines) && strings.TrimSpace(lines[i]) != "" && indented(lines[i]) > indented(l); i++ {
			}
		}
		lines = append(lines[:i:i], append([]string{head + " ] " + text}, lines[i:]...)...)
	default:
		return nil
	}
	return replace(f, strings.Join(lines, "\n"))
}

// --- in the pane

// stepKeys are the actions on the chosen step, and the mode each one types in.
var stepKeys = map[string]string{"step_tick": "tick", "step_approve": "approve", "step_after": "after", "step_before": "before", "step_comment": "comment"}

func (p *Pane) typing() bool {
	return p.mode != "" && p.mode != "panel" && p.mode != "theme" && p.mode != "ask"
}

// chosen is the step the human is on, as it is now.
func (p *Pane) chosen() *Step {
	if p.step != nil {
		p.step = p.step.find(p.status)
	}
	return p.step
}

// choose moves to the next step on screen (by 1 or -1), or scrolls when there is none that way.
func (p *Pane) choose(by int) {
	at, s := -1, p.chosen()
	for i, n := range p.view.Steps {
		if s != nil && n == s.At {
			at = i
		}
	}
	to := at + by
	if at < 0 {
		to = 0
		for to < len(p.view.Rows)-1 && p.view.Rows[to] < p.view.Scroll {
			to++
		}
	}
	if to < 0 || to >= len(p.view.Steps) {
		p.view.Scroll = max(0, min(p.view.Scroll+by, p.view.Most))
		return
	}
	p.step, p.view.Follow = stepAt(p.status, p.view.Steps[to]), true
}

// ask opens the line where the human can say more about the step.
func (p *Pane) ask(what string) {
	s := p.chosen()
	switch {
	case what == "approve" && p.asked != nil: // it can't go on before that
		p.enter("ask")
		p.pick = p.asked.On
	case s == nil:
		p.say("choose a step first, with ↑ ↓ or a click", 6)
	case what == "approve" && s.done():
		p.say("that step is done already", 6)
	default:
		if what == "tick" && s.done() {
			what = "untick"
		}
		p.enter(what)
		p.view.Follow = true
	}
}

// tell sends what the human decided about the step.
func (p *Pane) tell(what, text string) {
	s, text := p.step, strings.TrimSpace(text)
	if s == nil || text == "" && (what == "after" || what == "before" || what == "comment") {
		return
	}
	if what == "approve" {
		p.approve(s, text)
		return
	}
	if err := s.change(p.d, what, text); err != nil {
		p.say(err.Error(), 6)
		return
	}
	p.reread()
	p.send(s.answer(what, text))
}

// approve types into the agent's terminal: any program can write a note, so agents don't take one as a yes.
func (p *Pane) approve(s *Step, text string) {
	at := agentAt(p.d)
	if at == nil || at.Mux == "" || p.who == nil {
		p.say("no agent linked: approve it in the agent's terminal", 6)
		return
	}
	said, ok := typeIn(at, p.who.State, s.answer("approve", text))
	if ok {
		if said == "" {
			said = "approved, the agent has it"
		}
		if err := s.change(p.d, "approve", ""); err == nil {
			p.reread()
		}
	}
	p.say(said, 6)
}

// stepHints are the keys for the chosen step.
func (p *Pane) stepHints(s *Step) (hints []Hint) {
	tick := map[bool]string{true: "untick", false: "tick"}[s.done()]
	list := [][2]string{{"step_tick", tick}, {"step_after", "add after"}, {"step_before", "add before"}, {"step_comment", "comment"}}
	if s.Yours && !s.done() {
		list = append([][2]string{{"step_approve", "approve"}, {"step_tick", "done"}}, list[1:]...)
	} else if !s.done() && !strings.Contains(s.Line, "(approved)") {
		list = append(list, [2]string{"step_approve", "approve"})
	}
	for _, x := range list {
		if key := p.config.keyOf(x[0]); key != "" {
			hints = append(hints, Hint{key, x[1]})
		}
	}
	return
}

// stepBox is the input line, which says what will happen and what is worth adding.
func (p *Pane) stepBox(n, rows int) []string {
	s := p.step
	if s == nil {
		return nil
	}
	title, hint, does := "tick", "how or where it was done, if it helps", "tick"
	switch p.mode {
	case "untick":
		title, hint, does = "untick", "what looks wrong? the agent will check it again", "untick"
		if s.Yours {
			hint = "why? the agent will hold off"
		}
	case "tick":
		if s.Yours {
			title, hint, does = "done", "anything the agent should know", "send"
		}
	case "approve":
		title, hint, does = "approve", "any condition? the agent goes ahead with this", "approve"
	case "after":
		title, hint, does = "after", "what still has to be done?", "add"
	case "before":
		title, hint, does = "before", "what has to come first?", "add"
	case "comment":
		title, hint, does = "about", "tell the agent", "send"
	}
	box := inputBox(title+` "`+short(s.Text, max(4, n-size(title)-10))+`"`, p.text, n, rows)
	if p.text == "" {
		box[len(box)-1] += paint(short(hint, max(1, n-4)), "dim")
	}
	return append(box, bar([]Hint{{"enter", does}, {"esc", "cancel"}}, nil, n))
}
