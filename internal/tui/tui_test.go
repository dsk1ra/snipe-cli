package tui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

func snap(rows map[int]state.Row, offers map[int]state.Offer) snapshot {
	s := snapshot{
		rows: rows, offers: offers,
		applied:  state.Marks{},
		skipped:  state.Marks{},
		declined: state.Marks{},
		labels:   map[int]string{},
	}
	for id := range rows {
		s.session = append(s.session, id)
		s.labels[id] = "Acme — Engineer"
	}
	// Map order is random and the session is chronological: ids are sequential.
	sort.Ints(s.session)
	return s
}

func TestRowInfo(t *testing.T) {
	link := map[int]state.Offer{1: {ID: 1, URL: "https://example.test/job"}}

	t.Run("a failed row can be retried and says where it died", func(t *testing.T) {
		s := snap(map[int]state.Row{1: {ID: 1, P2Status: state.P2Failed}}, link)
		info := describe(1, s)
		if info.Kind != kindFailed || !info.CanRetry {
			t.Errorf("kind %v canRetry %v, want a failed row that can be retried", info.Kind, info.CanRetry)
		}
		if got := stripANSI(info.note()); got != "failed in "+info.Phase || info.Phase == "" {
			t.Errorf("note %q for phase %q", got, info.Phase)
		}
	})

	t.Run("an unavailable posting cannot be retried", func(t *testing.T) {
		// The runner refuses expired postings, so a retry key could not work.
		s := snap(map[int]state.Row{1: {ID: 1, P1Status: state.P1Unavailable}}, link)
		info := describe(1, s)
		if info.Kind != kindFailed || info.CanRetry {
			t.Errorf("kind %v canRetry %v, want failed and not retryable", info.Kind, info.CanRetry)
		}
	})

	t.Run("evaled with no report number is a failed eval wearing a success label", func(t *testing.T) {
		s := snap(map[int]state.Row{1: {ID: 1, P1Status: state.P1Scored, P2Status: state.P2Evaled}}, link)
		info := describe(1, s)
		if info.Kind != kindFailed || info.Phase != "p2" {
			t.Errorf("kind %v phase %q, want failed/p2", info.Kind, info.Phase)
		}
	})

	t.Run("a gated row keeps its link and says it is gated", func(t *testing.T) {
		s := snap(map[int]state.Row{1: {ID: 1, P1Status: state.P1Scored, P1Score: "2.0", P2Status: state.P2Gated}}, link)
		info := describe(1, s)
		if info.Kind != kindGated || info.Link == "" {
			t.Errorf("kind %v link %q, want a gated row that still has its posting", info.Kind, info.Link)
		}
		if got := stripANSI(info.note()); got != "gated" {
			t.Errorf("note %q, want gated", got)
		}
		// How close it was is the whole input to the override decision, so the
		// pre-screen score takes the score column a gated row has nothing else
		// to put in.
		if got := stripANSI(info.scoreText()); got != "P1 2.0" {
			t.Errorf("score %q, want the labelled pre-screen score", got)
		}
	})

	t.Run("an eval that earned no CV is labelled in the score column", func(t *testing.T) {
		// The score is the reason the row stopped, so the score column is where
		// the reason belongs — "P2 2.8" against a completed row's bare "4.4".
		s := snap(map[int]state.Row{
			1: {ID: 1, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "078", P3Status: state.P3Completed},
			2: {ID: 2, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "079", P3Status: state.P3Skipped},
		}, nil)
		s.scores = map[int]float64{1: 4.4, 2: 2.8}

		if got := stripANSI(describe(1, s).scoreText()); got != "4.4" {
			t.Errorf("completed score %q, want a bare 4.4", got)
		}
		skipped := describe(2, s)
		if got := stripANSI(skipped.scoreText()); got != "P2 2.8" {
			t.Errorf("skipped score %q, want the labelled eval score", got)
		}
		// It is finished, so it keeps the finished glyph — dimmed, because the
		// score column already says on what terms.
		if got := stripANSI(skipped.marker()); got != "✓" {
			t.Errorf("marker %q, want the finished glyph", got)
		}
		if !describe(1, s).HasCV || skipped.HasCV {
			t.Error("HasCV should be true for the completed row only")
		}
	})

	t.Run("a declined row stops asking", func(t *testing.T) {
		s := snap(map[int]state.Row{1: {ID: 1, P1Status: state.P1Scored, P1Score: "2.0", P2Status: state.P2Gated}}, link)
		s.declined[1] = nowForTest()
		info := describe(1, s)
		if info.Kind == kindGated || info.note() != "" {
			t.Errorf("kind %v note %q, want a retired row with nothing to say", info.Kind, info.note())
		}
	})

	t.Run("a placeholder url is not a link", func(t *testing.T) {
		s := snap(map[int]state.Row{1: {ID: 1, P1Status: state.P1Scored}},
			map[int]state.Offer{1: {ID: 1, URL: "manual:snipe-1"}})
		if got := describe(1, s).Link; got != "" {
			t.Errorf("link %q, want none — an unopenable link should not be offered", got)
		}
	})

	t.Run("the note is what was decided about the row", func(t *testing.T) {
		s := snap(map[int]state.Row{
			1: {ID: 1, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "1", P3Status: state.P3Completed},
			2: {ID: 2, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "2", P3Status: state.P3Completed},
			3: {ID: 3, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "3"},
		}, nil)
		s.applied[1] = time.Date(2026, 11, 14, 9, 0, 0, 0, time.Local)
		s.skipped[2] = nowForTest()
		for id, want := range map[int]string{1: "applied 14 Nov", 2: "skipped", 3: "no CV yet"} {
			if got := stripANSI(describe(id, s).note()); got != want {
				t.Errorf("#%d note %q, want %q", id, got, want)
			}
		}
	})
}

func newTestQueue(t *testing.T, s snapshot) *queueTab {
	t.Helper()
	q := newQueueTab(paths.Layout{Home: t.TempDir(), Code: t.TempDir()}, state.NewCache(), config.DefaultGoals)
	q.setSize(100, 30)
	q.setSnapshot(s)
	return q
}

func press(q *queueTab, key string) (bool, tea.Cmd) {
	return q.Update(keyMsg(key))
}

// The delegation contract: a tab reports whether it consumed the key, and the
// root's globals are the fallback. Everything the ink version did with
// hand-written guards falls out of this.
func TestDelegation(t *testing.T) {
	s := snap(map[int]state.Row{
		1: {ID: 1, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "010", P3Status: state.P3Completed},
	}, map[int]state.Offer{1: {ID: 1, URL: "https://example.test/j"}})

	t.Run("q is not consumed outside a text field, so it still quits", func(t *testing.T) {
		q := newTestQueue(t, s)
		if handled, _ := press(q, "q"); handled {
			t.Error("the queue swallowed q — the root would never see the quit")
		}
	})

	t.Run("a focused field consumes q, with no typing() guard", func(t *testing.T) {
		q := newTestQueue(t, s)
		q.setFocus(fJD)
		if handled, _ := press(q, "q"); !handled {
			t.Fatal("a focused text field must claim printable keys")
		}
		if q.jd.Value() != "q" {
			t.Errorf("field holds %q, want \"q\"", q.jd.Value())
		}
	})

	t.Run("ctrl+c is never consumed, even by a focused field", func(t *testing.T) {
		q := newTestQueue(t, s)
		q.setFocus(fJD)
		if handled, _ := press(q, "ctrl+c"); handled {
			t.Error("a text field trapped the quit")
		}
	})
}

// The list never takes the arrows or h/l, whatever is under the cursor, so the
// root can always switch tabs.
func TestTheListNeverConsumesTheTabKeys(t *testing.T) {
	rows := map[int]state.Row{1: doneRow(1), 2: failedRow(2), 3: gatedRow(3), 4: {ID: 4}}
	for _, name := range []string{"with rows", "empty"} {
		s := snap(rows, nil)
		if name == "empty" {
			s = snap(nil, nil)
		}
		q := newTestQueue(t, s)
		for i := range max(1, len(q.visible)) {
			q.cursor = i
			for _, k := range []string{"left", "right", "h", "l"} {
				if handled, _ := press(q, k); handled {
					t.Errorf("%s, row %d: the list consumed %q — the tab switch is unreachable", name, i, k)
				}
			}
		}
	}
}

// y and n answer the gate, so they are the gated row's keys and nobody else's.
func TestYAndNAreOnlyForAGatedRow(t *testing.T) {
	q := newTestQueue(t, snap(map[int]state.Row{1: doneRow(1), 2: failedRow(2), 3: gatedRow(3)}, nil))

	for _, tc := range []struct {
		id   int
		want bool
	}{{1, false}, {2, false}, {3, true}} {
		q.cursor = tc.id - 1
		for _, k := range []string{"y", "n"} {
			if handled, _ := press(q, k); handled != tc.want {
				t.Errorf("#%d: %q consumed=%v, want %v", tc.id, k, handled, tc.want)
			}
		}
	}
	// n declined the gated row, in the temp layout.
	if _, ok := q.snap.declined[3]; !ok {
		t.Error("n did not decline the gated row")
	}
}

// The reader pane owns its keys while open — no global-hotkey guard, it simply
// returns before reaching them.
func TestDetailPaneOwnsKeys(t *testing.T) {
	s := snap(map[int]state.Row{1: {ID: 1, P1Status: state.P1Scored}}, nil)
	q := newTestQueue(t, s)

	for _, k := range []string{"q", "esc"} {
		q.detailOpen = true
		if handled, _ := press(q, k); !handled || q.detailOpen {
			t.Errorf("%s should close the pane, not quit the app (handled=%v open=%v)", k, handled, q.detailOpen)
		}
	}
	q.detailOpen = true
	if press(q, "v"); !q.detailOpen {
		t.Error("v closed the reader — it no longer toggles it")
	}
	if handled, _ := press(q, "ctrl+c"); handled {
		t.Error("the pane trapped ctrl+c — a modal must never block a quit")
	}
}

// The stale-cursor bug class: a poll that changes a row's kind must leave the
// cursor on the same offer, with the keys of what it is now.
func TestACursorSurvivesARowChangingKind(t *testing.T) {
	q := newTestQueue(t, snap(map[int]state.Row{1: doneRow(1), 2: failedRow(2)}, nil))
	q.cursor = 0
	q.setSnapshot(snap(map[int]state.Row{1: doneRow(1), 2: doneRow(2)}, nil))

	if q.cursor != 0 || q.current().ID != 1 {
		t.Errorf("cursor %d on #%d, want it to stay on #1", q.cursor, q.current().ID)
	}
	q.cursor = 1
	q.setSnapshot(snap(map[int]state.Row{1: doneRow(1), 2: failedRow(2)}, nil))
	if q.current().Kind != kindFailed {
		t.Errorf("the row under the cursor is %v, want the failed row it now is", q.current().Kind)
	}
}

func TestCursorClampsWhenTheListShrinks(t *testing.T) {
	big := snap(map[int]state.Row{1: {ID: 1}, 2: {ID: 2}, 3: {ID: 3}}, nil)
	q := newTestQueue(t, big)
	q.cursor = 1 // not the last row, or it would be following the tail

	q.setSnapshot(snap(map[int]state.Row{1: {ID: 1}}, nil))
	if q.cursor != 0 {
		t.Errorf("cursor %d, want 0 after the list shrank to one row", q.cursor)
	}
}

func TestEmptyListDoesNotPanic(t *testing.T) {
	q := newTestQueue(t, snap(nil, nil))
	for _, k := range []string{"down", "up", "pgup", "pgdown", "left", "right", "enter", "o", "a", "x", "y", "n", "t", "v", "tab", "shift+tab", "esc"} {
		press(q, k)
	}
	_ = q.View()
}

// Help is rendered from the same key.Binding values the handler matches on, so
// the footer cannot describe a key that does not work.
func TestHelpIsContextual(t *testing.T) {
	rows := map[int]state.Row{1: doneRow(1), 2: failedRow(2), 3: gatedRow(3)}
	q := newTestQueue(t, snap(rows, nil))

	q.cursor = 1
	if !hasHelp(q, "see the error") || hasHelp(q, "applied") {
		t.Error("a failed row should offer its error and no CV keys")
	}
	q.cursor = 2
	for _, want := range []string{"evaluate anyway", "dismiss the gate", "posting"} {
		if !hasHelp(q, want) {
			t.Errorf("a gated row does not offer %q", want)
		}
	}
	q.cursor = 0
	for _, want := range []string{"CV folder", "tailor", "posting", "applied", "skip", "filter", "find", "run"} {
		if !hasHelp(q, want) {
			t.Errorf("a row with a CV does not offer %q", want)
		}
	}
	if hasHelp(q, "evaluate anyway") {
		t.Error("y/n offered on a row that is not asking")
	}
	if hasHelp(q, "stop after this stage") {
		t.Error("stop offered with no run active")
	}

	q.snap.running = true
	if !hasHelp(q, "stop after this stage") || !hasHelp(q, "pause") || hasHelp(q, "run") {
		t.Error("while running the footer should offer stop and pause instead of run")
	}

	q.setFocus(fJD)
	if hasHelp(q, "applied") || !hasHelp(q, "add to the queue") {
		t.Error("the footer offered a row key while the composer had focus")
	}
}

func hasHelp(q *queueTab, desc string) bool {
	for _, b := range q.ShortHelp() {
		if b.Help().Desc == desc {
			return true
		}
	}
	return false
}

// An action's effect must be on the next frame, not the next poll. Everything
// the list draws comes from the snapshot, and the snapshot was only re-read on
// the one-second tick — so a submitted JD sat invisible for up to a second
// while navigation, which is pure in-memory, was instant.
func TestAnActionLandsWithoutWaitingForThePoll(t *testing.T) {
	home := t.TempDir()
	l := paths.Layout{Home: home, Code: home}
	if err := os.MkdirAll(l.StateDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	m := New(l)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.Update(pollCmd(l, m.cache, m.watch)())

	q := m.tabs[0].(*queueTab)
	// With a run holding the lock the submit queues instead of spawning, which
	// is the path the complaint named and the one that forks nothing.
	m.snap.running = true
	q.snap.running = true
	q.setFocus(fJD)
	q.jd.SetValue(strings.Repeat("a serious job description. ", 8))

	// Update, then whatever it asks for, then whatever THAT asks for — the loop
	// the runtime runs, without the tick that would hide the bug by refreshing
	// anyway.
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	for i := 0; cmd != nil && i < 4; i++ {
		out := cmd()
		if out == nil {
			break
		}
		_, cmd = m.Update(out)
	}

	if _, err := os.Stat(filepath.Join(l.JDs(), "1.txt")); err != nil {
		t.Fatalf("the JD never reached disk: %v", err)
	}
	// The empty-state line, not the row text: the footer note also carries the
	// id, and matching that passed against the bug.
	if view := stripANSI(m.View().Content); strings.Contains(view, "Nothing yet") {
		t.Errorf("the list is still a poll behind the action it just took:\n%s", view)
	}
}

// The header shows a spinner when a run holds the lock, and the child takes that
// lock some milliseconds after Start() returns — it has a config load and a
// cv.md read to get through first. Without a watch the glyph sat unchanged
// until the next one-second tick, so launching read as a keypress that did
// nothing.
func TestTheSpinnerDoesNotWaitForTheTick(t *testing.T) {
	l := paths.Layout{Home: t.TempDir(), Code: t.TempDir()}
	if err := os.MkdirAll(l.StateDir(), 0o755); err != nil {
		t.Fatal(err)
	}

	done := make(chan tea.Msg, 1)
	go func() { done <- awaitRunning(l)() }()

	select {
	case got := <-done:
		t.Fatalf("reported %T before anything held the lock", got)
	case <-time.After(60 * time.Millisecond):
	}

	lock, err := state.Acquire(l.Lock())
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()

	select {
	case got := <-done:
		if _, ok := got.(refreshMsg); !ok {
			t.Errorf("got %T, want a refresh once the lock changed hands", got)
		}
	case <-time.After(2 * time.Second):
		t.Error("the run took the lock and nothing asked for a re-read")
	}
}

// A paste is filed by what it is, wherever the cursor is. Filing by focus alone
// put a 1,884-character posting on a one-line URL field; the other way round, a
// link would have been submitted as the job description itself.
func TestPasteGoesToTheFieldItBelongsIn(t *testing.T) {
	const link = "https://www.linkedin.com/jobs/view/4457808322/?refId=abc&trackingId=xyz"
	jd := strings.Repeat("We are seeking a driven Junior Software Developer. ", 30)

	cases := []struct {
		name    string
		focus   qFocus
		paste   string
		wantJD  string
		wantURL string
	}{
		{"a link from the list is the link", fList, link, "", link},
		{"prose from the list is the description", fList, jd, jd, ""},
		{"a link in the composer is still the link", fJD, link, "", link},
		// One token that net/url reads as a relative path. A person reads it as
		// a link, so guessing either way is a guess — it stays put.
		{"a bare host is not moved", fList, "linkedin.com/jobs/123", "linkedin.com/jobs/123", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			q := newTestQueue(t, snap(map[int]state.Row{}, nil))
			q.setFocus(c.focus)
			q.Update(tea.PasteMsg{Content: c.paste})

			if q.jd.Value() != c.wantJD {
				t.Errorf("JD got %.40q…, want %.40q…", q.jd.Value(), c.wantJD)
			}
			if q.link != c.wantURL {
				t.Errorf("link got %.60q, want %.60q", q.link, c.wantURL)
			}
			if q.focus != fJD {
				t.Errorf("focus %v, want the composer to take the keyboard", q.focus)
			}
		})
	}

	t.Run("a second link replaces the first", func(t *testing.T) {
		q := newTestQueue(t, snap(nil, nil))
		q.Update(tea.PasteMsg{Content: link})
		q.Update(tea.PasteMsg{Content: link + "2"})
		if q.link != link+"2" {
			t.Errorf("link %q, want the second paste alone", q.link)
		}
	})

	t.Run("a paste while find is focused is text for find", func(t *testing.T) {
		q := newTestQueue(t, snap(nil, nil))
		q.setFocus(fFind)
		q.Update(tea.PasteMsg{Content: "cisco"})
		if q.find.Value() != "cisco" || q.jd.Value() != "" || q.focus != fFind {
			t.Errorf("find %q jd %q focus %v, want the paste in find alone", q.find.Value(), q.jd.Value(), q.focus)
		}
	})

	t.Run("a paste while the palette is focused is text for the palette", func(t *testing.T) {
		q := newTestQueue(t, snap(nil, nil))
		q.setFocus(fCmd)
		q.Update(tea.PasteMsg{Content: link})
		if q.cmd.Value() != link || q.link != "" || q.focus != fCmd {
			t.Errorf("cmd %q link %q focus %v, want the paste in the palette alone", q.cmd.Value(), q.link, q.focus)
		}
	})
}

// The JD field appends rather than replaces, so two pastes build one posting.
//
// It pins the newline as a SPACE deliberately. onPaste joins with "\n" and the
// field is a textinput, whose sanitizer replaces every newline with a space —
// so a pasted posting reaches batch/jds/<id>.txt as one paragraph, with
// "Requirements: - Go - Linux" where the source had a list. Byte-for-byte the
// same length, which is why nothing downstream noticed. Asserting what actually
// happens is what makes the day someone swaps in a textarea show up here.
func TestASecondJDPasteAppends(t *testing.T) {
	q := newTestQueue(t, snap(map[int]state.Row{}, nil))
	q.onPaste("first half")
	q.onPaste("second half")
	if got := q.jd.Value(); got != "first half second half" {
		t.Errorf("got %q, want the two joined — by a space, since textinput flattens the newline", got)
	}
}

// A row is done when Phase 3 has run, not when the eval landed.
//
// Done as soon as P2 evaled put the finished ✓ on rows whose CV had not been
// generated yet, and `o` then answered "no result folder" on them — correctly,
// because there was not one. It also had the list claiming more finished rows
// than the Completed counter beside it.
func TestARowIsDoneOnlyOncePhaseThreeHasRun(t *testing.T) {
	rows := map[int]state.Row{
		1: {ID: 1, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "301", P3Status: state.P3Completed},
		2: {ID: 2, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "302", P3Status: state.P3Skipped},
		3: {ID: 3, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "303", P3Status: state.None},
	}
	s := snap(rows, map[int]state.Offer{})

	for id, want := range map[int]rowKind{1: kindDone, 2: kindDone, 3: kindPending} {
		if got := describe(id, s).Kind; got != want {
			t.Errorf("#%d is kind %d, want %d", id, got, want)
		}
	}
	// Skipped is finished without a CV; awaiting Phase 3 is not finished at all.
	if !describe(2, s).NoCV {
		t.Error("#2 skipped Phase 3 but does not say it made no CV")
	}
	if describe(3, s).NoCV {
		t.Error("#3 is still waiting for Phase 3, not refused by the gate")
	}
	if got := stripANSI(describe(3, s).note()); got != "no CV yet" {
		t.Errorf("#3 note %q, want it to say the CV is missing", got)
	}

	// A row awaiting Phase 3 is OPEN, and stays open whether or not a runner
	// holds the lock. A run works the queue; these rows are not in it, and
	// reading the lock as "this row is moving" lit four abandoned rows up as
	// in-flight.
	if !describe(3, s).inFlight() {
		t.Error("#3 is evaluated with no Phase 3 behind it — that is unfinished")
	}
	if got := stripANSI(describe(3, s).marker()); got != "!" {
		t.Errorf("#3 shows %q, want the glyph for open and unattended", got)
	}
	s.running = true
	if got := describe(3, s).Kind; got == kindRunning {
		t.Error("#3 reads as running because something else holds the lock")
	}
	if got := stripANSI(describe(3, s).marker()); got != "!" {
		t.Errorf("#3 shows %q while a run is active, want the same still glyph — "+
			"the spinner is the render's call, not the row's", got)
	}
}

// The glyph is the whole status column now, so each state has to be its own.
func TestMarkerVocabulary(t *testing.T) {
	rows := map[int]state.Row{
		1: {ID: 1, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "301", P3Status: state.P3Completed},
		2: {ID: 2, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "302", P3Status: state.P3Skipped},
		3: {ID: 3, P1Status: state.P1Scored, P2Status: state.P2Evaled, ReportNum: "303", P3Status: state.None},
		4: {ID: 4, P1Status: state.P1Scored, P1Score: "1.9", P2Status: state.P2Gated, P3Status: state.P3Skipped},
		5: {ID: 5, P1Status: state.P1Scored, P2Status: state.P2Failed},
		6: {ID: 6}, // queued, untouched
	}
	s := snap(rows, map[int]state.Offer{})
	want := map[int]string{1: "✓", 2: "✓", 3: "!", 4: "?", 5: "✗", 6: "·"}
	seen := map[string][]int{}
	for id, glyph := range want {
		got := stripANSI(describe(id, s).marker())
		if got != glyph {
			t.Errorf("#%d shows %q, want %q", id, got, glyph)
		}
		seen[got] = append(seen[got], id)
	}
	// #1 and #2 share the tick on purpose — both are finished, and the colour
	// and the score column carry the difference. Nothing else may share.
	for glyph, ids := range seen {
		if len(ids) > 1 && glyph != "✓" {
			t.Errorf("%q is used by %v — two states that read the same", glyph, ids)
		}
	}
}

// There are three reasons a row has no output folder and only one of them is a
// fault. "No result folder yet" covered all three and distinguished none.
func TestOpenResultSaysWhyThereIsNoFolder(t *testing.T) {
	l := paths.Layout{Home: t.TempDir(), Code: t.TempDir()}
	q := newQueueTab(l, state.NewCache(), config.DefaultGoals)

	for _, tc := range []struct {
		name string
		info rowInfo
		want string
	}{
		{"turned back by the gate", rowInfo{ID: 1, Kind: kindDone, NoCV: true, Report: "1"}, "did not clear the gate"},
		{"phase 3 never ran", rowInfo{ID: 2, Kind: kindPending, AwaitingCV: true, Report: "2"}, "phase 3 never ran"},
		{"not evaluated at all", rowInfo{ID: 4, Kind: kindPending, Report: "4"}, "not been evaluated"},
		{"folder genuinely missing", rowInfo{ID: 3, Kind: kindDone, Report: "3"}, "output/ has no folder"},
	} {
		m, ok := q.openResult(tc.info)().(msg)
		if !ok || !m.isErr {
			t.Errorf("%s: did not report a problem", tc.name)
			continue
		}
		if !strings.Contains(m.text, tc.want) {
			t.Errorf("%s: said %q, want it to mention %q", tc.name, m.text, tc.want)
		}
	}
}

// The / palette: a named set of this binary's own subcommands, reachable from
// the list, or from an empty composer.
func TestPalette(t *testing.T) {
	s := snap(map[int]state.Row{1: doneRow(1)}, nil)

	t.Run("/ opens it from the list", func(t *testing.T) {
		q := newTestQueue(t, s)
		if handled, _ := press(q, "/"); !handled || q.focus != fCmd {
			t.Fatalf("focus is %v, want fCmd", q.focus)
		}
	})

	t.Run("a slash typed into an empty composer opens it", func(t *testing.T) {
		q := newTestQueue(t, s)
		press(q, "i")
		if q.focus != fJD {
			t.Fatalf("i left focus at %v, want the composer", q.focus)
		}
		press(q, "/")
		if q.focus != fCmd || q.jd.Value() != "" {
			t.Errorf("focus %v, jd %q — a slash into an empty composer is a command", q.focus, q.jd.Value())
		}
	})

	t.Run("a slash typed into a description is a slash", func(t *testing.T) {
		q := newTestQueue(t, s)
		q.setFocus(fJD)
		q.jd.SetValue("a/b")
		press(q, "/")
		if q.focus != fJD || q.jd.Value() != "a/b/" {
			t.Errorf("focus %v, jd %q — a slash in a job description is a slash", q.focus, q.jd.Value())
		}
	})

	t.Run("backspace over the empty command closes it", func(t *testing.T) {
		q := newTestQueue(t, s)
		press(q, "/")
		press(q, "backspace")
		if q.focus != fList {
			t.Errorf("focus is %v, want the list", q.focus)
		}
	})

	t.Run("the composer line lists the commands that still match", func(t *testing.T) {
		q := newTestQueue(t, s)
		press(q, "/")
		press(q, "s")
		out := stripANSI(q.composer(100))
		if !strings.Contains(out, "scan") || !strings.Contains(out, "status") || strings.Contains(out, "doctor") {
			t.Errorf("after s, the line is %q, want scan and status only", out)
		}
		press(q, "c")
		if out := stripANSI(q.composer(100)); strings.Contains(out, "status") || !strings.Contains(out, "scan") {
			t.Errorf("after sc, the line is %q, want scan only", out)
		}
		press(q, "x")
		if out := stripANSI(q.composer(100)); !strings.Contains(out, "no such command") {
			t.Errorf("after scx, the line is %q, want it to say nothing matches", out)
		}
	})

	t.Run("esc cancels and leaves nothing behind", func(t *testing.T) {
		q := newTestQueue(t, s)
		press(q, "/")
		for _, k := range []string{"s", "c", "a", "n"} {
			press(q, k)
		}
		if q.cmd.Value() != "scan" {
			t.Fatalf("palette holds %q, want \"scan\"", q.cmd.Value())
		}
		press(q, "esc")
		if q.focus != fList || q.cmd.Value() != "" {
			t.Errorf("focus %v, palette %q — esc must clear both", q.focus, q.cmd.Value())
		}
	})

	t.Run("enter runs a unique prefix", func(t *testing.T) {
		q := newTestQueue(t, s)
		press(q, "/")
		press(q, "s")
		press(q, "c")
		_, cmd := press(q, "enter")
		// The command is not executed — that would spawn this binary — but
		// building it is what names the run.
		if cmd == nil || q.busy != "scan…" || q.focus != fList || q.cmd.Value() != "" {
			t.Errorf("cmd %v busy %q focus %v cmd field %q, want a scan started and the palette closed",
				cmd != nil, q.busy, q.focus, q.cmd.Value())
		}
	})

	t.Run("a name that does not parse stays put, to be fixed", func(t *testing.T) {
		q := newTestQueue(t, s)
		press(q, "/")
		for _, k := range []string{"s", "c", "n", "a"} {
			press(q, k)
		}
		_, cmd := press(q, "enter")
		if q.cmd.Value() != "scna" || q.focus != fCmd {
			t.Errorf("the palette holds %q at focus %v — a typo should be correctable, not retyped", q.cmd.Value(), q.focus)
		}
		if m, ok := cmd().(msg); !ok || !m.isErr {
			t.Errorf("a typo reported %v, want an error note", m)
		}
		if q.busy != "" {
			t.Errorf("it ran %q anyway", q.busy)
		}
	})
}

func TestParseCommand(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"scan", []string{"scan"}},
		{"/scan", []string{"scan"}}, // the prompt already draws one
		{"  scan  ", []string{"scan"}},
		// Flags are passed through untouched: the palette knows the names, not
		// the flags, and `snipe scan -h` stays the documentation for both.
		{"scan -company acme", []string{"scan", "-company", "acme"}},
		// A prefix only one command starts with is that command.
		{"sc", []string{"scan"}},
		{"d", []string{"doctor"}},
		{"st -v", []string{"status", "-v"}},
		{"", nil},
	} {
		got, err := parseCommand(tc.in)
		if err != nil {
			t.Errorf("parseCommand(%q): %v", tc.in, err)
			continue
		}
		if strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("parseCommand(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	// An unknown name, or a prefix two commands share, must name the set: the
	// palette has no other way to say what it can do.
	for _, in := range []string{"drain", "s"} {
		_, err := parseCommand(in)
		if err == nil {
			t.Fatalf("parseCommand(%q) = nil error, want one", in)
		}
		for _, name := range paletteCmds {
			if !strings.Contains(err.Error(), "/"+name) {
				t.Errorf("%q does not offer /%s", err, name)
			}
		}
	}
}

// The reader pane lives on the queue tab and every tab can open one: the
// follow-ups board reads its reports there. Update only reaches
// the ACTIVE tab, so a detailMsg raised anywhere else has to be routed by the
// root — without that, `o` on the follow-ups board opened nothing at all.
func TestReaderIsBorrowedByOtherTabs(t *testing.T) {
	m := New(paths.Layout{Home: t.TempDir(), Code: t.TempDir()})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.setTab(2)

	m.Update(detailMsg{title: "Acme — Engineer", body: "# report\n\nbody"})
	if !m.queue.detailOpen {
		t.Fatal("the reader stayed shut — the message went nowhere")
	}
	if m.active != 0 {
		t.Fatalf("active tab %d, want the queue: the pane it opened is drawn there", m.active)
	}

	m.Update(keyMsg("esc"))
	if m.queue.detailOpen {
		t.Error("esc did not close the reader")
	}
	if m.active != 2 {
		t.Errorf("active tab %d, want 2 — closing a borrowed reader goes back", m.active)
	}
}

// Overruling the Phase 1 gate has to take the question off the row.
//
// It did not: nothing wrote P2Evaluating, so for the whole minutes-long eval
// the row on disk still read `p1-gated` — wearing "?" and still asking
// y or n on an offer that was already being evaluated. The runner now marks
// it in flight before the call; see run.evalOne.
func TestAnOverruledGateStopsAsking(t *testing.T) {
	gated := state.Row{ID: 1, P1Status: state.P1Scored, P1Score: "1.9",
		P2Status: state.P2Gated, P3Status: state.P3Skipped}
	overruled := gated
	overruled.P2Status = state.P2Evaluating // what evalOne writes

	s := snap(map[int]state.Row{1: overruled}, map[int]state.Offer{})
	s.running = true
	info := describe(1, s)

	if got := stripANSI(info.marker()); got != "!" {
		t.Errorf("the still glyph is %q, want the open one — the spinner is the render's call", got)
	}
	if !info.inFlight() {
		t.Fatal("an eval under way does not read as in flight, so the render cannot spin it")
	}
	q := newTestQueue(t, s)
	if got := stripANSI(q.rowCells(info, false).marker); got == "?" || got == "!" {
		t.Errorf("the row renders %q while a run holds the lock, want a spinner frame", got)
	}
	if info.Kind == kindGated || stripANSI(info.note()) == "gated" {
		t.Error("the row still says it is gated on an eval that is already running")
	}
	if handled, _ := press(q, "y"); handled {
		t.Error("y is still taken on a row that is no longer asking")
	}
	// Stopping the run puts the question back, so the override can be retried
	// rather than leaving the row on a stage nothing is working on.
	if got := stripANSI(describe(1, snap(map[int]state.Row{1: gated}, nil)).marker()); got != "?" {
		t.Errorf("a gated row shows %q, want the question back", got)
	}
}

// Adding a JD queues it and stops there. It used to launch the runner whenever
// no run held the lock, so a paste was also a spend. Now every add lands in
// queue.txt and waits for r.
func TestAddingAJDDoesNotStartTheRun(t *testing.T) {
	q := newTestQueue(t, snap(map[int]state.Row{}, nil))
	if err := os.MkdirAll(filepath.Dir(q.l.Queue()), 0o755); err != nil {
		t.Fatal(err)
	}
	q.jd.SetValue(strings.Repeat("We are seeking a driven Junior Software Developer. ", 4))

	cmd := q.enqueue()
	if cmd == nil {
		t.Fatal("adding said nothing")
	}
	if m, ok := cmd().(msg); !ok || m.isErr || !strings.Contains(m.text, "r runs it") {
		t.Errorf("said %+v, want a note that r runs it", m)
	}
	// The queue file IS the assertion: on the old path this stayed empty and a
	// `snipe run --only-id` was spawned instead.
	b, err := os.ReadFile(q.l.Queue())
	if err != nil {
		t.Fatalf("nothing was queued: %v", err)
	}
	if strings.TrimSpace(string(b)) != "1" {
		t.Errorf("queue.txt holds %q, want the new id", strings.TrimSpace(string(b)))
	}
}

// The footer answers the last keypress without losing the way to the key list,
// and at no width does it run past the edge.
func TestTheFooterKeepsTheNoteAndTheHelpKey(t *testing.T) {
	m := New(paths.Layout{Home: t.TempDir(), Code: t.TempDir()})
	const note = "#12 marked applied — a again takes it back"
	for _, w := range []int{200, 100, 60, 30} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 20})
		m.note = msg{}
		if got := stripANSI(m.footer()); !strings.HasSuffix(got, "? keys") || lipgloss.Width(got) > w {
			t.Errorf("width %d, no note: %q", w, got)
		}
		m.note = msg{text: note}
		got := stripANSI(m.footer())
		if lipgloss.Width(got) > w {
			t.Errorf("width %d: the footer is %d wide: %q", w, lipgloss.Width(got), got)
		}
		if w >= 60 && (!strings.Contains(got, "? keys") || !strings.HasSuffix(got, note)) {
			t.Errorf("width %d: %q, want the note and ? keys both", w, got)
		}
	}
}

// Caps Lock and a Ukrainian layout are accidents, not new keys: the shortcut
// under the finger still fires. A text field is the exception — there a й is
// typed as a й.
func TestCapsAndLayoutStillDriveShortcuts(t *testing.T) {
	m := New(paths.Layout{Home: t.TempDir(), Code: t.TempDir()})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	press := func(r rune) { m.Update(tea.KeyPressMsg{Code: r, Text: string(r)}) }

	for _, r := range []rune{'L', 'д', 'Д'} { // the l key: next tab
		m.setTab(0)
		press(r)
		if m.active != 1 {
			t.Errorf("%q: active tab %d, want 1", r, m.active)
		}
	}

	m.setTab(0)
	press('а') // the f key: find
	press('й')
	if got := m.queue.find.Value(); got != "й" {
		t.Errorf("find field holds %q, want й: a text field takes the layout as typed", got)
	}
}
