package pane

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/checks"
	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/screen/screentest"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/team"
	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

// leadPane is p leading api and web, as if watch had looked at them.
func leadPane(t *testing.T) (*Pane, func() string) {
	p := testPane(t)
	store.Write(filepath.Join(p.D, "STATUS.md"), "# Checkout\n- [~] plan it\n")
	rows := ""
	for name, doc := range map[string]string{"api": "# Endpoint\n- [x] schema\n- [~] handler\n- [ ] tests\n", "web": "# Page\n- [ ] deploy it (you)\n"} {
		os.Mkdir(store.Dir(name), 0o755)
		store.Write(filepath.Join(store.Dir(name), "STATUS.md"), doc)
		store.Write(filepath.Join(store.Dir(name), ".lead"), "p\n")
		rows += name + "\t" + checks.MemberCmd(name) + "\n"
	}
	store.Write(filepath.Join(p.D, "checks.tsv"), rows)
	p.team = []team.Member{team.Look("api", nil), team.Look("web", nil)}
	p.team[0].Who, p.team[1].Who = &mux.Who{State: "working"}, &mux.Who{State: "idle"}
	return p, func() string { return test.StripAll(p.Lines(90, 30, 0)) }
}

func TestALeadSeesItsAgents(t *testing.T) {
	p, see := leadPane(t)
	test.Has(t, see(), "Agents", "⠋ api  1/3  handler", "● web  0/1  needs you: deploy it", "f find agent")
	p.team[1].Who.State = "working"
	test.Has(t, see(), "⠋ web  0/1  needs you: deploy it")
	p.view.Tab = "Now"
	test.Has(t, see(), "● web: deploy it")
	for _, w := range []int{20, 40, 60} {
		p.see(t, w, 20)
	}
}

func TestOpeningAnAgentHereAndGoingBack(t *testing.T) {
	p, see := leadPane(t)
	see()
	p.keys("j")
	test.Has(t, see(), "enter see its steps", "g go to it")
	p.keys("\r")
	test.Has(t, see(), "‹ p / api", "Endpoint", "tests", "esc back to p")
	p.keys("j", "j", "a", "docs", "\r") // the same keys as in its own pane
	test.Has(t, store.Read(filepath.Join(store.Dir("api"), "STATUS.md")), "- [~] handler\n- [ ] docs\n")
	test.Has(t, store.Read(filepath.Join(store.Dir("api"), "INBOX.md")), `I added "docs" right after "handler"`)
	test.Has(t, store.Read(filepath.Join(store.Dir("p"), "INBOX.md")), "About your agent api", `I added "docs"`)
	see()
	p.keys("\x1b", "\x1b")
	test.Equal(t, []string{p.name, p.home}, []string{"p", ""})
	test.Has(t, see(), "Checkout")
	p.keys("n", "hi", "\r") // a note to the lead itself is told to nobody else
	test.Equal(t, strings.Count(store.Read(filepath.Join(store.Dir("p"), "INBOX.md")), "About your agent"), 1)
}

func TestFindingAnAgent(t *testing.T) {
	p, see := leadPane(t)
	went := ""
	test.Swap(t, &mux.GoTo, func(at *mux.Place) string { went = at.Pane; return "" })
	store.Save(filepath.Join(store.Dir("web"), ".agent.json"), mux.Place{Mux: "rex", Pane: "w-1"})
	see()
	p.keys("f")
	test.Has(t, see(), "Agents", "api", "web", "enter go to it", "tab see it here")
	p.keys("web", "\r")
	test.Equal(t, []string{went, p.mode}, []string{"w-1", ""})
	p.keys("f", "api", "\t")
	test.Equal(t, p.name, "api")
	p.keys("f")
	test.Has(t, see(), "Leads. Checkout", "web") // the lead and the others, from any of them
	p.keys("\x1b", "\x1b")
	test.Equal(t, p.name, "p")
	screentest.Click(t, &p.Screen, p.Lines(90, 30, 0), "web")
	test.Equal(t, p.name, "web")
	screentest.Click(t, &p.Screen, p.Lines(90, 30, 0), "‹ p / web")
	test.Equal(t, p.name, "p")
}

func TestNoAgentsToFind(t *testing.T) {
	p := testPane(t)
	p.keys("f")
	test.Equal(t, p.mode, "")
	test.Has(t, p.see(t, 90, 20), "no delegated agents")
}

func TestRemovingAStep(t *testing.T) {
	p, see, file, inbox := stepsPane(t)
	p.keys("j", "j", "j")
	test.Has(t, see(), "x tick", "shift+x remove")
	p.keys("k", "k")
	p.keys("X", "not needed", "\r")
	test.Equal(t, file(), strings.Replace(plan, "- [x] make it\n  - [x] small part\n  more about it\n", "", 1))
	test.Has(t, inbox(), `I removed "make it" (Build)`, "Why: not needed", "leave the result as it is")
}

func TestTheLeadsChecksKeepTheirAgeMeanwhile(t *testing.T) {
	p, _ := leadPane(t)
	round := func(val string) []checks.Result { return []checks.Result{{checks.Check{"ci", "x"}, val, "", 0}} }
	p.Took(round("running"))
	p.Took(round("passed"))
	since := p.live[0].Since
	p.show("api")
	p.homeLive = p.settle(p.home, p.homeLive, round("passed"))
	p.show("p")
	test.Equal(t, since > 0 && p.live[0].Since == since, true)
}
