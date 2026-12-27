package pane

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hung-eggie-do-covergo/tldp/internal/mux"
	"github.com/hung-eggie-do-covergo/tldp/internal/store"
	"github.com/hung-eggie-do-covergo/tldp/internal/str"
	"github.com/hung-eggie-do-covergo/tldp/internal/ui"
)

// toggleScratch opens or closes the scratch pad. An empty one has nothing to show, so that goes straight to writing.
func (p *Pane) toggleScratch() {
	if len(p.facts.Scratch) == 0 {
		p.editScratch()
		return
	}
	p.scratch = !p.scratch
}

func (p *Pane) editScratch() {
	p.Lent = []string{"/bin/sh", "-c", ui.Editor() + " " + mux.Quote(filepath.Join(p.D, store.Scratch))}
	p.Back = func(said string) {
		p.look()
		p.scratch = true
		p.say(said, 6)
	}
}

// scratch is the pad at the bottom: one line, and what is in it when it is open.
func (f Frame) scratch() (lines []string) {
	if f.Everyone || len(f.Facts.Scratch) == 0 && f.Height < 20 {
		return nil
	}
	hints := []ui.Hint{{f.EditKey, "edit"}, {f.ScratchKey, "close"}}
	if !f.ScratchOpen {
		hints = []ui.Hint{{f.ScratchKey, "open"}}
	}
	if len(f.Facts.Scratch) == 0 {
		hints = []ui.Hint{{f.ScratchKey, "write"}}
	}
	return f.card("Scratch pad", "do:scratch", hints, f.sheet())
}

// card is a place at the bottom that a click on its top line opens and closes.
func (f Frame) card(name, does string, hints []ui.Hint, body []string) (lines []string) {
	name, n := str.Short(name, f.Width-6), f.Width-4
	keys, wide := fitting(hints, n-6-str.Size(name))
	title := ui.Paint(name, "title")
	bar := title + str.Spaces(n-str.Size(name)-wide) + keys
	switch {
	case !f.surfaces():
		lines = box(title, keys, body, f.Width)
		lines[0] = ui.Clickable(does, lines[0])
	case ui.Look == "glass":
		lines = f.lit(append([]string{bar}, body...))
		lines[1] = ui.Clickable(does, lines[1])
	default:
		lines = []string{ui.Clickable(does, ui.On("  "+bar, f.Width, ui.Top))}
		for _, l := range body {
			lines = append(lines, ui.Paint("▎", "dim")+" "+l)
		}
	}
	return
}

// sheet is what is on the open pad, or as much of it as leaves room for the steps.
func (f Frame) sheet() (lines []string) {
	if !f.ScratchOpen {
		return nil
	}
	for _, l := range f.Facts.Scratch {
		lines = append(lines, ui.Wrap(l, f.Width-4, f.Known, "", 0)...)
	}
	if most := max(2, f.Height/3-1); len(lines) > most {
		more := fmt.Sprintf("… %d more", len(lines)-most+1)
		lines = append(lines[:most-1], ui.Clickable("do:scratch_edit", ui.Paint(more, "dim")))
	}
	return
}

func readScratch(d string) (lines []string) {
	text := strings.ReplaceAll(store.Read(filepath.Join(d, store.Scratch)), "\t", "    ")
	if text = strings.Trim(text, "\n"); text != "" {
		lines = strings.Split(text, "\n")
	}
	for i, l := range lines {
		lines[i] = str.Clean(l)
	}
	return
}
