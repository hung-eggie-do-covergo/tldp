package pane

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/proc"
	"github.com/hung-eggie-do-covergo/tldp/internal/status"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/team"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

var stepMark = regexp.MustCompile(ui.ZoneMark + `step:(\d+)\x1b`)

// numbered marks each step with its line number, which clean text can't contain, so that drawing can say which is which.
// A step's id gives way to its proof, if it has one.
// Finished work without a proof says when, if ago is set.
func numbered(doc []string, f Facts, ago bool) []string {
	out := append([]string{}, doc...)
	for i := range out {
		s := status.StepAt(doc, i)
		if s == nil {
			continue
		}
		out[i], _ = status.CutID(out[i])
		if p, ok := f.Proofs[s.ID]; ok {
			out[i] = strings.TrimRight(out[i], " ") + proofMark + "· " + p.Text(s.Done(), f.Code[p.Dir])
		} else if at := f.Settled[s.ID]; at > 0 && ago {
			out[i] = strings.TrimRight(out[i], " ") + proofMark + "· " + map[bool]string{true: "said ", false: ""}[s.Said()] + str.Ago(proc.Now()-at) + " ago"
		}
		out[i] += "\x00" + strconv.Itoa(i)
	}
	return out
}

// touchable takes the number off a line, and gives what makes its drawn rows clickable.
func touchable(l string) (string, func([]string) []string) {
	l, id, ok := strings.Cut(l, "\x00")
	return l, func(rows []string) []string {
		if ok {
			on, off := "\033]8;;"+ui.ZoneMark+"step:"+id+"\033\\", "\033]8;;\033\\"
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

// unlisted is what a busy agent does while it has marked no step, or "".
func (p *Pane) unlisted() string {
	if p.who == nil || p.who.State != "working" || p.busySince.IsZero() || time.Since(p.busySince) < 10*time.Second {
		return ""
	}
	steps, _ := status.CutLogs(p.status)
	for _, l := range steps {
		if m := status.StepRow.FindStringSubmatch(l); m != nil && m[1] == "~" {
			return ""
		}
	}
	return str.Or(p.who.Msg, "Working on something")
}

// --- in the pane

// stepKeys are the actions on the chosen step, and the mode each one types in.
var stepKeys = map[string]string{"step_tick": "tick", "step_approve": "approve", "step_after": "after", "step_before": "before", "step_comment": "comment", "step_remove": "remove"}

func (p *Pane) typing() bool {
	return p.mode != "" && p.mode != "ask" && !p.inMenu()
}

func (p *Pane) inMenu() bool {
	return p.mode == "panel" || p.mode == "past" || p.trying() || p.mode == "agents"
}

// chosen is the step the human is on, as it is now.
func (p *Pane) chosen() *status.Step {
	if p.step != nil {
		p.step = p.step.Find(p.status)
	}
	return p.step
}

func (p *Pane) unchoose() { p.step, p.member, p.past = nil, "", false }

// choose moves to the next step on screen (by 1 or -1), or scrolls when there is none that way.
func (p *Pane) choose(by int) {
	at, s := -1, p.chosen()
	for i, n := range p.view.Steps {
		if s != nil && n == s.At || s == nil && p.member != "" && n == members+p.memberAt() || p.past && n == pastLine {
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
	id := p.view.Steps[to]
	p.unchoose()
	if p.view.Follow = true; id == pastLine {
		p.past = true
	} else if id < members {
		p.step = status.StepAt(p.status, id)
	} else if id -= members; id < len(p.team) {
		p.member = p.team[id].Name
	}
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
	case what == "approve" && (s.Done() || s.Said()):
		p.say("that step is done already", 6)
	default:
		if what == "tick" && s.Done() {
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
	if err := s.Change(p.D, what, text); err != nil {
		p.say(err.Error(), 6)
		return
	}
	p.reread()
	if p.asksIn(s) && (what == "tick" || what == "remove") {
		p.answerBrowser(what == "tick")
		if text == "" { // the agent waits in the browser, so it hears it there
			return
		}
	}
	if what == "tick" && s.Said() && text == "" { // nothing changes for the agent
		return
	}
	p.send(s.Answer(what, text))
	team.Tell(p.D, s.News(what, text))
}

// accept is the same for all of those steps.
func (p *Pane) accept() {
	n, err := status.Accept(p.D, proc.Now())
	p.reread()
	switch {
	case err != nil:
		p.say(err.Error(), 6)
	case n == 0:
		p.say("no step is waiting for that: none is only said to be done", 6)
	default:
		p.say("accepted "+str.Plural(n, "step")+" as done", 6)
	}
}

// clearDone needs no note: the agent has nothing to do about it.
func (p *Pane) clearDone() {
	defer p.reread()
	key := str.Or(p.Config.KeyOf("clear_done"), "the same")
	if undo := p.unclear; undo != nil {
		if p.unclear = nil; undo() {
			p.say("the finished steps are back", 6)
			return
		}
	}
	n, undo, err := status.ClearDone(p.D)
	switch {
	case err != nil:
		p.say(err.Error(), 6)
	case n == 0:
		p.say("no finished steps to clear", 6)
	default:
		p.unclear = undo
		p.say(fmt.Sprintf("cleared %s · %s undoes it", str.Plural(n, "finished step"), key), 10)
	}
}

// convert ends that the agent edits its list itself.
func (p *Pane) convert() {
	if off := p.unavailable("convert"); off != "" {
		p.say(off, 6)
		return
	}
	said, _, tell, err := status.Convert(p.D)
	if err != nil {
		p.say(err.Error(), 6)
		return
	}
	p.reread()
	p.look()
	p.send(tell)
	if said > 0 {
		p.say(str.Plural(said, "step")+" only said to be done · "+str.Or(p.Config.KeyOf("accept_done"), "the menu")+" accepts all", 10)
	}
}

// addApproved adds a step the agent need not ask about. If the yes can't reach it, the step is added as any other.
func (p *Pane) addApproved(what, text string) {
	s, text := p.step, strings.TrimSpace(text)
	if s == nil || text == "" {
		return
	}
	if err := s.Change(p.D, what, text); err != nil {
		p.say(err.Error(), 6)
		return
	}
	said, ok := p.typeIn(s.Answer(what+" approved", text))
	if !ok {
		p.reread()
		p.send(s.Answer(what, text))
		p.say("added, but not approved: "+said, 10)
		team.Tell(p.D, s.News(what, text))
		return
	}
	added := &status.Step{Text: text, Section: s.Section, At: s.At}
	added.Change(p.D, "approved", "")
	p.reread()
	team.Tell(p.D, s.News(what+" approved", text))
	p.say(str.Or(said, "added and approved, the agent has it"), 6)
}

// typeIn says something as the human, in the agent's own terminal.
func (p *Pane) typeIn(text string) (said string, ok bool) {
	at := mux.AgentAt(p.D)
	if at == nil || p.who == nil {
		return "no agent linked: approve it in the agent's terminal", false
	}
	return mux.TypeIn(at, p.who.State, text)
}

// approve types into the agent's terminal: any program can write a note, so agents don't take one as a yes.
func (p *Pane) approve(s *status.Step, text string) {
	said, ok := p.typeIn(s.Answer("approve", text))
	if ok {
		if said == "" {
			said = "approved, the agent has it"
		}
		if err := s.Change(p.D, "approve", ""); err == nil {
			p.reread()
		}
		team.Tell(p.D, s.News("approve", text))
	}
	p.say(said, 6)
}

// toOpen is the link in the chosen step. With none chosen, it is the first that waits for the human.
func (p *Pane) toOpen() (link ui.Segment) {
	if p.step != nil {
		link = ui.FirstLink(p.step.Line, p.facts.Known)
		if shot := status.Shot(p.D, p.step.ID); link.URL == "" && p.step.Done() && store.Exists(shot) {
			link = ui.Segment{Text: "what proved it", URL: (&url.URL{Scheme: "file", Path: shot}).String()}
		}
		return
	}
	for i := range p.status {
		if s := status.StepAt(p.status, i); s != nil && s.Yours && !s.Done() && link.URL == "" {
			link = ui.FirstLink(s.Line, p.facts.Known)
		}
	}
	return
}

// stepHints are the keys for the chosen step.
func (p *Pane) stepHints(s *status.Step) []ui.Hint {
	tick := map[bool]string{true: "untick", false: "tick"}[s.Done()]
	if s.Said() {
		tick = "accept"
	}
	list := [][2]string{{"step_tick", tick}, {"step_after", "add after"}, {"step_before", "add before"}, {"step_comment", "comment"}, {"step_remove", "remove"}}
	if s.Yours && !s.Done() {
		list = append([][2]string{{"step_approve", "approve"}, {"step_tick", "done"}}, list[1:]...)
	} else if !s.Done() && !s.Said() && !strings.Contains(s.Line, "(approved)") {
		list = append(list, [2]string{"step_approve", "approve"})
	}
	if link := p.toOpen(); link.URL != "" {
		list = append([][2]string{{"step_open", "open " + str.Short(link.Text, 24)}}, list...)
	} else if p.asksIn(s) {
		list = append([][2]string{{"step_open", "open the browser"}}, list...)
	}
	if s.Said() {
		list = slices.Insert(list, 1, [2]string{"accept_done", "accept all"})
	}
	if s.Done() {
		list = slices.Insert(list, 2, [2]string{"clear_done", "clear all done"})
	}
	return p.keysFor(list)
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
		} else if s.Said() {
			title, hint, does = "accept", "a remark for the agent, if you have one", "accept"
		}
	case "approve":
		title, hint, does = "approve", "any condition? the agent goes ahead with this", "approve"
	case "after":
		title, hint, does = "after", "what still has to be done?", "add"
	case "before":
		title, hint, does = "before", "what has to come first?", "add"
	case "remove":
		title, hint, does = "remove", "why? the agent hears not to do it", "remove"
	case "comment":
		title, hint, does = "about", "tell the agent", "send"
	}
	box := ui.InputBox(title+` "`+str.Short(s.Text, max(4, n-str.Size(title)-10))+`"`, p.text, n, rows)
	if p.text == "" {
		box[len(box)-1] += ui.Paint(str.Short(hint, max(1, n-4)), "dim")
	}
	hints := []ui.Hint{{"enter", does}, {"esc", "cancel"}}
	if does == "add" {
		hints = []ui.Hint{{"enter", "add"}, {"tab", "add and approve"}, {"esc", "cancel"}}
	}
	return append(box, ui.Bar(hints, nil, n))
}
