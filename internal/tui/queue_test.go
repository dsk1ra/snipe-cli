package tui

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

func TestFilterKeeps(t *testing.T) {
	cv := rowInfo{Kind: kindDone, HasCV: true}
	applied := rowInfo{Kind: kindDone, HasCV: true, Applied: true}
	skipped := rowInfo{Kind: kindDone, HasCV: true, Skipped: true}
	noCV := rowInfo{Kind: kindDone, NoCV: true}
	failed := rowInfo{Kind: kindFailed}
	gated := rowInfo{Kind: kindGated}
	declined := rowInfo{Kind: kindDone} // a declined gate retires the row
	running := rowInfo{Kind: kindRunning}
	awaiting := rowInfo{Kind: kindPending, AwaitingCV: true}
	untouched := rowInfo{Kind: kindPending}
	top := rowInfo{Kind: kindDone, HasCV: true, Recent: true, HasScore: true, Score: 4.0}
	nearly := rowInfo{Kind: kindDone, HasCV: true, Recent: true, HasScore: true, Score: 3.9}
	yesterday := rowInfo{Kind: kindDone, HasCV: true, HasScore: true, Score: 4.8}
	preScore := rowInfo{Kind: kindRunning, Recent: true, HasP1: true, P1Score: 4.5}

	for _, tc := range []struct {
		name string
		row  rowInfo
		live bool // a run holds the lock
		// which of All, Best, Applied, Attention keep it
		want [nFilters]bool
	}{
		{"a finished row with a CV", cv, false, [nFilters]bool{true, false, false, false}},
		{"an applied row", applied, false, [nFilters]bool{true, false, false, true}},
		{"a skipped row", skipped, false, [nFilters]bool{true, false, false, false}},
		{"an eval that earned no CV", noCV, false, [nFilters]bool{true, false, false, false}},
		{"a failed row", failed, false, [nFilters]bool{true, false, true, false}},
		{"a failed row with a run active", failed, true, [nFilters]bool{true, false, true, false}},
		{"a gated row", gated, false, [nFilters]bool{true, false, true, false}},
		{"a declined gate", declined, false, [nFilters]bool{true, false, false, false}},
		{"in flight with nothing running it", running, false, [nFilters]bool{true, false, true, false}},
		{"in flight with a run active", running, true, [nFilters]bool{true, false, false, false}},
		{"awaiting a CV with nothing running it", awaiting, false, [nFilters]bool{true, false, true, false}},
		{"awaiting a CV with a run active", awaiting, true, [nFilters]bool{true, false, false, false}},
		{"queued and untouched", untouched, false, [nFilters]bool{true, false, false, false}},
		{"last 48h, scored exactly 4.0", top, false, [nFilters]bool{true, true, false, false}},
		{"last 48h, scored 3.9", nearly, false, [nFilters]bool{true, false, false, false}},
		{"older than 48h, scored 4.8", yesterday, false, [nFilters]bool{true, false, false, false}},
		{"last 48h, only a P1 pre-score", preScore, true, [nFilters]bool{true, false, false, false}},
	} {
		for f := range nFilters {
			if got := f.keeps(tc.row, tc.live); got != tc.want[f] {
				t.Errorf("%s under %s: keeps=%v, want %v", tc.name, filterNames[f], got, tc.want[f])
			}
		}
	}
}

// filterQueue is one row of each kind: a CV scored 4.0 today, an applied CV
// scored 4.6 three days ago, a failure, a gate, and an offer nothing has touched.
func filterQueue(t *testing.T) *queueTab {
	t.Helper()
	s := snap(map[int]state.Row{1: doneRow(1), 2: doneRow(2), 3: failedRow(3), 4: gatedRow(4), 5: {ID: 5}}, nil)
	s.applied[2] = nowForTest()
	s.scores = map[int]float64{1: 4.0, 2: 4.6}
	s.days = map[int]time.Time{2: time.Now().AddDate(0, 0, -3)}
	return newTestQueue(t, s)
}

func TestTabCyclesTheFilterAndWraps(t *testing.T) {
	q := filterQueue(t)
	if want := [nFilters]int{5, 1, 2, 1}; q.counts != want {
		t.Fatalf("counts %v, want %v", q.counts, want)
	}

	for _, step := range []struct {
		key     string
		filter  qFilter
		visible []int
	}{
		{"tab", showBest, []int{1}},
		{"tab", showAttention, []int{3, 4}},
		{"tab", showApplied, []int{2}},
		{"tab", showAll, []int{1, 2, 3, 4, 5}},
		{"shift+tab", showApplied, []int{2}},
		{"shift+tab", showAttention, []int{3, 4}},
	} {
		if handled, _ := press(q, step.key); !handled {
			t.Fatalf("%s was not consumed", step.key)
		}
		if q.filter != step.filter || !slices.Equal(q.visible, step.visible) {
			t.Fatalf("after %s: filter %v rows %v, want %v %v", step.key, q.filter, q.visible, step.filter, step.visible)
		}
		// The chips count what each filter would show, not what is on screen.
		if want := [nFilters]int{5, 1, 2, 1}; q.counts != want {
			t.Errorf("after %s: counts %v, want %v", step.key, q.counts, want)
		}
	}
}

func TestAFilterChangeLandsOnTheNewestRowOfTheNewSet(t *testing.T) {
	q := filterQueue(t)
	q.cursor = 0
	press(q, "tab")
	press(q, "tab") // Attention: #3 and #4
	if got := q.current().ID; got != 4 {
		t.Errorf("cursor on #%d, want #4 — the newest of the new set", got)
	}
}

func TestChipsShowTheCounts(t *testing.T) {
	q := filterQueue(t)
	got := stripANSI(strings.Split(q.View(), "\n")[0])
	for _, want := range []string{"All 5", "Best 1", "Attention 2", "Applied 1"} {
		if !strings.Contains(got, want) {
			t.Errorf("the chips say %q, want %q", got, want)
		}
	}
}

// esc undoes one narrowing at a time: what was typed, then the status filter,
// and then it is not this tab's key.
func TestEscUndoesTheNarrowestFirst(t *testing.T) {
	q := filterQueue(t)
	press(q, "tab")
	press(q, "tab")
	press(q, "tab") // Applied
	press(q, "f")
	press(q, "a") // every label is "Acme — Engineer"
	press(q, "enter")
	if q.find.Value() != "a" || q.filter != showApplied || q.focus != fList {
		t.Fatalf("setup: find %q filter %v focus %v", q.find.Value(), q.filter, q.focus)
	}

	if handled, _ := press(q, "esc"); !handled || q.find.Value() != "" || q.filter != showApplied {
		t.Errorf("first esc: find %q filter %v, want the text gone and the filter kept", q.find.Value(), q.filter)
	}
	if handled, _ := press(q, "esc"); !handled || q.filter != showAll {
		t.Errorf("second esc: filter %v, want All", q.filter)
	}
	if handled, _ := press(q, "esc"); handled {
		t.Error("esc with nothing narrowed was consumed — the root never sees it")
	}
}

func TestTheCursorStartsOnTheNewestRow(t *testing.T) {
	q := newTestQueue(t, snap(map[int]state.Row{1: doneRow(1), 2: doneRow(2), 3: doneRow(3)}, nil))
	if q.cursor != 2 || q.current().ID != 3 {
		t.Errorf("cursor %d on #%d, want the last row, #3", q.cursor, q.current().ID)
	}
}

func TestACursorOnTheLastRowFollowsTheTail(t *testing.T) {
	q := newTestQueue(t, snap(map[int]state.Row{1: doneRow(1), 2: doneRow(2)}, nil))
	q.setSnapshot(snap(map[int]state.Row{1: doneRow(1), 2: doneRow(2), 3: doneRow(3)}, nil))
	if q.current().ID != 3 {
		t.Errorf("cursor on #%d, want it to follow the new row", q.current().ID)
	}
}

func TestACursorHigherUpStaysOnItsOffer(t *testing.T) {
	q := newTestQueue(t, snap(map[int]state.Row{1: doneRow(1), 2: doneRow(2), 3: doneRow(3)}, nil))
	q.cursor = 1
	q.setSnapshot(snap(map[int]state.Row{1: doneRow(1), 2: doneRow(2), 3: doneRow(3), 4: doneRow(4)}, nil))
	if q.current().ID != 2 {
		t.Errorf("cursor on #%d, want it to stay on #2", q.current().ID)
	}
}

func TestPageKeysMoveByAPageAndClamp(t *testing.T) {
	rows := map[int]state.Row{}
	for id := 1; id <= 40; id++ {
		rows[id] = doneRow(id)
	}
	q := newTestQueue(t, snap(rows, nil))
	q.setSize(100, 14)
	q.View() // sets the window the page is measured against
	if q.listWindow < 5 {
		t.Fatalf("window of %d rows is too small to mean anything", q.listWindow)
	}

	start := q.cursor
	press(q, "pgup")
	if moved := start - q.cursor; moved < 2 {
		t.Errorf("pgup moved %d rows, want a page", moved)
	}
	for range 10 {
		press(q, "pgup")
	}
	if q.cursor != 0 {
		t.Errorf("pgup clamped at %d, want 0", q.cursor)
	}
	press(q, "pgdown")
	if q.cursor < 2 {
		t.Errorf("pgdown moved to %d, want a page", q.cursor)
	}
	for range 10 {
		press(q, "pgdown")
	}
	if q.cursor != 39 {
		t.Errorf("pgdown clamped at %d, want the last row", q.cursor)
	}
}

func TestEnterInTheComposerEnqueuesAndNeverStartsARun(t *testing.T) {
	q := newTestQueue(t, snap(nil, nil))
	if err := os.MkdirAll(q.l.StateDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	const link = "https://example.test/jobs/42"
	q.Update(tea.PasteMsg{Content: strings.Repeat("We are seeking a driven Junior Software Developer. ", 4)})
	q.Update(tea.PasteMsg{Content: link})
	if q.focus != fJD {
		t.Fatalf("a paste left focus at %v, want the composer", q.focus)
	}

	_, cmd := press(q, "enter")
	if m, ok := cmd().(msg); !ok || m.isErr {
		t.Fatalf("enter said %+v, want a note that it was queued", m)
	}
	if q.focus != fList || q.jd.Value() != "" || q.link != "" {
		t.Errorf("focus %v jd %q link %q, want the composer cleared and the list back", q.focus, q.jd.Value(), q.link)
	}
	if b, _ := os.ReadFile(q.l.Queue()); strings.TrimSpace(string(b)) != "1" {
		t.Errorf("queue.txt holds %q, want the new id", b)
	}
	offers, err := state.LoadOffers(q.l.Input())
	if err != nil || len(offers) != 1 || offers[1].URL != link {
		t.Errorf("offers %v (%v), want one with the pasted link", offers, err)
	}
	// A run would have taken the lock, and written its own state.
	if _, err := os.Stat(q.l.State()); err == nil {
		t.Error("the run's state file exists — enter started the pipeline")
	}
}

func TestEscInTheComposerClearsBothAndReturnsToTheList(t *testing.T) {
	q := newTestQueue(t, snap(nil, nil))
	q.Update(tea.PasteMsg{Content: "a job description"})
	q.Update(tea.PasteMsg{Content: "https://example.test/jobs/42"})
	if q.jd.Value() == "" || q.link == "" {
		t.Fatal("setup: nothing staged")
	}
	press(q, "esc")
	if q.focus != fList || q.jd.Value() != "" || q.link != "" {
		t.Errorf("focus %v jd %q link %q, want everything cleared", q.focus, q.jd.Value(), q.link)
	}
}

// Enter on a failed row opens its error in the reader, and the reader knows
// which offer it is the error of — that is what r and d act on.
func TestTheReaderOfAFailedRowRetries(t *testing.T) {
	q := newTestQueue(t, snap(map[int]state.Row{1: failedRow(1), 2: {ID: 2, P1Status: state.P1Unavailable}}, nil))

	open := func(id int) {
		t.Helper()
		q.cursor = id - 1
		_, cmd := press(q, "enter")
		d, ok := cmd().(detailMsg)
		if !ok || d.row != id {
			t.Fatalf("enter on #%d gave %#v, want a detailMsg for that row", id, cmd())
		}
		q.Update(d)
		if !q.detailOpen {
			t.Fatal("the reader did not open")
		}
	}

	open(1)
	if !hasHelp(q, "retry") {
		t.Error("a retryable failure does not offer r")
	}
	if handled, cmd := press(q, "r"); !handled || q.detailOpen || cmd == nil {
		t.Errorf("r: handled=%v open=%v cmd=%v, want the reader closed and a retry started", handled, q.detailOpen, cmd != nil)
	}

	open(2)
	if hasHelp(q, "retry") {
		t.Error("an expired posting offers r, which the runner would refuse")
	}
	if _, cmd := press(q, "r"); !q.detailOpen || cmd != nil {
		t.Errorf("r closed the reader of an expired posting (open=%v) or ran something", q.detailOpen)
	}
	if !hasHelp(q, "open its input") {
		t.Error("the reader does not offer d")
	}
}

// s and p are the queue's keys: from another tab they are nobody's, and a stray
// press must not signal the run.
func TestStopAndPauseReachTheRunnerOnlyFromTheQueue(t *testing.T) {
	m := New(paths.Layout{Home: t.TempDir(), Code: t.TempDir()})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	for _, k := range []string{"s", "p"} {
		m.setTab(0)
		if _, cmd := m.Update(keyMsg(k)); cmd == nil {
			t.Errorf("%s on the queue produced nothing", k)
		}
		// Activity does not claim the key and the root has no global for it.
		m.setTab(1)
		if _, cmd := m.Update(keyMsg(k)); cmd != nil {
			t.Errorf("%s on the activity tab produced a command", k)
		}
	}
}
