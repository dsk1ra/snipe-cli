package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/cover"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// The letter screen: empty, then holding a letter with what the checks left to
// say, then following a running `snipe cover` and reading its result from disk.
func TestLetterScreen(t *testing.T) {
	home := t.TempDir()
	l := paths.Layout{Home: home, Code: home}
	for path, text := range map[string]string{
		filepath.Join(l.JDs(), "7.txt"): "Acme wants an engineer.",
		l.CV():                          "**Sam Reed**\n",
		l.ProfileYML():                  "candidate:\n  full_name: Sam Reed\ncover_letter:\n  web: false\n",
	} {
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte(text), 0o644)
	}
	q := newQueueTab(l, state.NewCache(), config.Goals{})
	q.setSize(100, 30)
	open := func() { q.Update(openLetter(l, q.cache, rowInfo{ID: 7, Label: "Acme — Engineer"})()) }
	open()
	if q.letter == nil {
		t.Fatal("the screen did not open")
	}
	if v := stripANSI(q.View()); !strings.Contains(v, "No letter yet") || !strings.Contains(v, "the local model, no web research") {
		t.Errorf("empty screen:\n%s", v)
	}
	q.Update(keyMsg("w"))
	q.Update(keyMsg("b"))
	if v := stripANSI(q.View()); !strings.Contains(v, "Claude, which is sent your CV, with web research") {
		t.Errorf("w and b did not show:\n%s", v)
	}
	if _, cmd := q.Update(keyMsg("e")); cmd != nil {
		t.Error("there is no letter to edit")
	}

	// A step shows, and the keys that would start a second one do nothing.
	q.letter.busy = "starting"
	q.Update(letterStepMsg{id: 7, line: "writing draft 1 of 3"})
	if v := stripANSI(q.View()); !strings.Contains(v, "writing draft 1 of 3…") {
		t.Errorf("the step is not shown:\n%s", v)
	}
	if _, cmd := q.Update(keyMsg("g")); cmd != nil {
		t.Error("g started a second letter over a running one")
	}

	rec := &cover.Letter{ID: 7, Date: "2026-12-19", Backend: cover.Local, Model: "snipe-x", Paragraphs: []string{"Acme ships on Fridays."},
		Research: cover.Research{Company: "Acme", Quotes: []cover.Quote{{ID: "W1", Text: "We ship every Friday.", URL: "https://acme.example/blog"}}},
		Cut:      []string{"I invented Fridays."}, Issues: []cover.Issue{{Problem: "the letter is short"}}}
	rec.Plan.Opening.Quote = "W1"
	if err := cover.Save(q.letter.paths, rec, "Sam Reed"); err != nil {
		t.Fatal(err)
	}
	q.Update(letterDoneMsg{id: 7, note: "ready"})
	v := stripANSI(q.View())
	for _, want := range []string{"Acme ships on Fridays.", "Sam Reed", "written 2026-12-19 with snipe-x", "https://acme.example/blog", "I invented Fridays.", "the letter is short"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}

	// Closing the screen does not orphan a running letter: its lines are still
	// read, and its end is still reported.
	q.Update(keyMsg("c"))
	if q.letter != nil {
		t.Fatal("c, the key that opened it, did not close the screen")
	}
	if handled, _ := q.Update(letterStepMsg{id: 7, line: "x"}); !handled {
		t.Error("a step with the screen closed was not handled")
	}
	if _, cmd := q.Update(letterDoneMsg{id: 7, note: "ready"}); cmd == nil {
		t.Error("a letter finished with the screen closed says nothing")
	}
}
