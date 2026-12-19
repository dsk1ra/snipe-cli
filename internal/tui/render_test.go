package tui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// renderSizes are a wide terminal, a laptop one, a quarter screen, and the
// absurd. A quarter-screen terminal is the normal case here, not the edge case.
var renderSizes = [][2]int{{150, 38}, {80, 20}, {40, 10}, {20, 5}}

// boxChars are the frame the design no longer has.
const boxChars = "╭╮╰╯│"

// mixedSnapshot is one of everything, with a run active.
func mixedSnapshot() snapshot {
	rows := map[int]state.Row{
		1: {ID: 1, P1Status: state.P1Scored, P1Score: "4.4", P2Status: state.P2Evaled, ReportNum: "078", P3Status: state.P3Completed},
		2: {ID: 2, P1Status: state.P1Scored, P1Score: "2.0", P2Status: state.P2Gated, P3Status: state.P3Skipped},
		3: {ID: 3, P1Status: state.P1Scored, P2Status: state.P2Failed, Error: "ollama timeout"},
		4: {ID: 4, P1Status: state.P1Unavailable, Error: "HTTP 404 — posting expired"},
		5: {ID: 5},
	}
	offers := map[int]state.Offer{
		1: {ID: 1, URL: "https://example.test/a"},
		2: {ID: 2, URL: "https://example.test/b"},
		5: {ID: 5, URL: "manual:snipe-5"},
	}
	s := snap(rows, offers)
	s.running = true
	s.pid = 4242
	s.queue = []int{6, 7}
	s.stats = state.Lifetime(rows)
	s.avg, s.avgOK = 3.4, true
	return s
}

// A render pass over every tab at several sizes: the whole screen stays inside
// the terminal, the footer is its last line, and there is no frame. Most of what
// goes wrong in a terminal UI is an index off the end, a negative width in a
// repeat, or a division by a zero cell count.
func TestRenderEveryTabAtEverySize(t *testing.T) {
	m := New(paths.Layout{Home: t.TempDir(), Code: t.TempDir()})
	s := mixedSnapshot()

	for _, size := range renderSizes {
		w, h := size[0], size[1]
		m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		m.Update(snapshotMsg(s))
		for tab := 0; tab < 3; tab++ {
			m.setTab(tab)
			view := m.View().Content
			lines := strings.Split(view, "\n")
			if len(lines) != h {
				t.Errorf("%dx%d tab %d: %d lines, want %d", w, h, tab, len(lines), h)
				continue
			}
			for i, line := range lines {
				if got := lineWidth(line); got > w {
					t.Errorf("%dx%d tab %d line %d is %d cols wide: %q", w, h, tab, i, got, line)
				}
			}
			if strings.ContainsAny(view, boxChars) {
				t.Errorf("%dx%d tab %d: a box-drawing frame is back:\n%s", w, h, tab, view)
			}
			// Non-blank is the point: a stranded footer leaves blank rows below it.
			last := strings.TrimRight(lines[h-1], " ")
			if last == "" {
				t.Errorf("%dx%d tab %d: last row is blank", w, h, tab)
			}
			if foot := strings.TrimRight(m.footer(), " "); lipgloss.Width(foot) <= w && last != foot {
				t.Errorf("%dx%d tab %d: last row is not the footer:\n got %q\nwant %q", w, h, tab, last, foot)
			}
		}
	}
}

// The header is one line: the wordmark, the three titles with the active one
// marked, and the run on the right. A rule follows it only where there is room.
func TestTheHeaderNamesTheTabsAndTheRun(t *testing.T) {
	m := New(paths.Layout{Home: t.TempDir(), Code: t.TempDir()})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	head := func() string { return stripANSI(strings.Split(m.View().Content, "\n")[0]) }
	for _, want := range []string{"snipe", "Queue", "Activity", "Follow-ups", "idle"} {
		if !strings.Contains(head(), want) {
			t.Errorf("the idle header %q lacks %q", head(), want)
		}
	}
	m.Update(snapshotMsg(mixedSnapshot()))
	for _, want := range []string{"running", "2 queued"} {
		if !strings.Contains(head(), want) {
			t.Errorf("the busy header %q lacks %q", head(), want)
		}
	}
	if strings.Contains(head(), "idle") {
		t.Error("the header says idle while a run holds the lock")
	}

	rule := strings.Split(m.View().Content, "\n")[1]
	if strings.Trim(stripANSI(rule), "─") != "" {
		t.Errorf("line 2 is %q, want the rule under the header", rule)
	}
	m.Update(tea.WindowSizeMsg{Width: 20, Height: 5})
	if rule := strings.Split(m.View().Content, "\n")[1]; strings.Contains(rule, "─") {
		t.Errorf("a 5-row terminal spent a line on the rule: %q", rule)
	}
}

// lineWidth measures printable columns independently of lipgloss, so the test
// checks the layout rather than agreeing with the library about it.
//
// OSC and CSI have to be told apart by their introducer. Terminating both on
// the first "m" — the CSI final byte for SGR — walks straight into any URL
// containing that letter, and "example" does.
func lineWidth(s string) int {
	n, i := 0, 0
	for i < len(s) {
		if s[i] == 0x1b && i+1 < len(s) {
			switch s[i+1] {
			case ']': // OSC: ends at BEL or ST (ESC \)
				j := i + 2
				for j < len(s) && s[j] != 0x07 && !(s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\') {
					j++
				}
				if j < len(s) && s[j] == 0x1b {
					j++
				}
				i = j + 1
				continue
			case '[': // CSI: ends at a final byte in @ through ~
				j := i + 2
				for j < len(s) && (s[j] < '@' || s[j] > '~') {
					j++
				}
				i = j + 1
				continue
			}
		}
		r := []rune(s[i:])[0]
		n += lipgloss.Width(string(r))
		i += len(string(r))
	}
	return n
}

// Every row key on every kind of row must not panic — the side effects are all
// guarded by "does this exist" checks rather than by the caller happening to be
// on a valid row. The commands are built and dropped: running them would open a
// browser or spawn a run.
func TestEveryRowKeyOnEveryKindOfRow(t *testing.T) {
	rows := map[int]state.Row{1: doneRow(1), 2: gatedRow(2), 3: failedRow(3), 4: {ID: 4, P1Status: state.P1Unavailable}, 5: flightRow(5), 6: {ID: 6}}
	q := newTestQueue(t, snap(rows, map[int]state.Offer{1: {ID: 1, URL: "https://example.test/a"}}))
	for i := range q.visible {
		for _, k := range []string{"enter", "o", "t", "c", "v", "a", "x", "y", "n", "r", "g"} {
			q.cursor = i
			q.detailOpen, q.review, q.tailor, q.ledger = false, nil, nil, nil
			press(q, k)
		}
	}
}

// The frame fills the screen and the footer is its last row.
//
// An empty queue draws three lines of body, and without the pad the hints
// rendered directly under them — stranded mid-screen with thirty blank rows
// below. The tab a body comes from cannot fix that: only the root knows how much
// height there was to fill.
func TestFrameFillsTheScreenWithTheFooterLast(t *testing.T) {
	m := New(paths.Layout{Home: t.TempDir(), Code: t.TempDir()})

	for _, size := range []struct{ w, h int }{{120, 40}, {80, 24}, {60, 8}, {40, 4}} {
		m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
		for tab := 0; tab < 3; tab++ {
			m.active = tab
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) != size.h {
				t.Errorf("%dx%d tab %d: %d lines, want %d", size.w, size.h, tab, len(lines), size.h)
				continue
			}
			// At a comfortable size it must be the footer verbatim; at a cramped
			// one clampWidth has had to shorten the padded row, so only the
			// invariant survives.
			last := strings.TrimRight(lines[len(lines)-1], " ")
			if last == "" {
				t.Errorf("%dx%d tab %d: last row is blank", size.w, size.h, tab)
			}
			if size.w == 120 && size.h == 40 && last != strings.TrimRight(m.footer(), " ") {
				t.Errorf("%dx%d tab %d: last row is not the footer:\n got %q\nwant %q",
					size.w, size.h, tab, last, m.footer())
			}
			// The rule and the side padding are spent only where there is room.
			if rule := strings.Contains(lines[1], "─"); rule != (m.gutter() == 1) {
				t.Errorf("%dx%d tab %d: rule=%v with gutter %d", size.w, size.h, tab, rule, m.gutter())
			}
		}
	}
}

// Every column lands at the same screen offset on every row.
//
// This is the whole of what turns twenty rows into a table rather than a wall:
// a score that moves left and right with the length of the company name has to
// be re-found on each line.
func TestColumnsLineUp(t *testing.T) {
	// Sentinels, so a match cannot be part of a label. The markers are
	// deliberately multi-byte — an offset counted in bytes rather than display
	// columns reports a false misalignment for exactly these rows.
	cells := []rowCells{
		{marker: "✓", mark: "  ", label: "x", score: "S", note: "N"},
		{marker: "·", mark: " >", label: strings.Repeat("y", 40), score: "SSSSS", note: "NNNN"},
		{marker: "✗", mark: " -", label: strings.Repeat("z", 200), score: "S", note: "N"},
	}
	const w = 100
	lines := layoutRows(cells, w, false)
	show := func() string { return "\n" + strings.Join(lines, "\n") }

	// The score is right-aligned, so it is its RIGHT edge that lines up; the
	// note is left-aligned, so its start does.
	edges := []struct {
		name     string
		sentinel string
		content  func(rowCells) string // non-nil for a right-aligned column
	}{
		{"score", "S", func(c rowCells) string { return c.score }},
		{"note", "N", nil},
	}

	for _, e := range edges {
		want := -1
		for i, l := range lines {
			at := columnOf(l, e.sentinel)
			if at < 0 {
				continue // this row does not use the column
			}
			if e.content != nil {
				at += lipgloss.Width(e.content(cells[i]))
			}
			if want < 0 {
				want = at
				continue
			}
			if at != want {
				t.Errorf("%s column: row %d at %d, row 0 at %d%s", e.name, i, at, want, show())
			}
		}
	}
	for i, l := range lines {
		if lipgloss.Width(l) > w {
			t.Errorf("row %d is %d wide, want <= %d%s", i, lipgloss.Width(l), w, show())
		}
	}
}

// A column no row uses costs nothing, and the space goes to the label — which
// is the field that actually wants it, since it is the one being truncated.
// A wide terminal must not carry the score a hundred columns away from the
// company it belongs to.
func TestTheLabelColumnStopsGrowing(t *testing.T) {
	row := stripANSI(layoutRows([]rowCells{
		{marker: "✓", mark: "  ", label: "Acme — Engineer", score: "4.8"},
	}, 200, true)[0])
	if at := lipgloss.Width(row[:strings.Index(row, "4.8")]); at > 5+maxLabelW+2 {
		t.Errorf("the score starts at column %d, want it within %d", at, 5+maxLabelW+2)
	}
}

func TestAnUnusedColumnWidensTheLabel(t *testing.T) {
	// Long enough that it is still truncated with the score column GONE —
	// otherwise the ellipsis this measures is not there to find.
	long := strings.Repeat("a company name far too long for any sensible column ", 3)
	row := func(score string) string {
		return stripANSI(layoutRows([]rowCells{
			{marker: "✓", mark: "  ", label: long, score: score, note: "gated"},
		}, 60, false)[0]) // narrow enough that neither label reaches maxLabelW
	}
	// The label is what gets truncated, so the ellipsis is where the extra room
	// shows up.
	shown := func(line string) int { return strings.Index(line, "…") }

	with, without := row("P2 4.8"), row("")
	if shown(without) <= shown(with) {
		t.Errorf("dropping the score column did not widen the label:\n%s\n%s", with, without)
	}
	if got, want := shown(without)-shown(with), len("P2 4.8")+2; got != want {
		t.Errorf("label gained %d columns, want the score column and its gap (%d)", got, want)
	}
}

// columnOf is where a substring starts, measured in DISPLAY columns. strings.Index
// returns a byte offset, and a row whose marker is "✓" is two bytes wider than
// its own left edge.
func columnOf(line, sentinel string) int {
	plain := stripANSI(line)
	i := strings.Index(plain, sentinel)
	if i < 0 {
		return -1
	}
	return lipgloss.Width(plain[:i])
}

// The label column does not resize as the cursor moves: the bar is a column of
// its own, and the cursor's label is bold, not wider.
func TestTheColumnsHoldStillWhileNavigating(t *testing.T) {
	const w = 64
	rows := []rowCells{
		{marker: "✓", mark: "  ", label: "a done row with a long enough name", score: "4.8", note: "applied 14 Nov"},
		{marker: "·", mark: "  ", label: "a gated row with a long enough name", score: "P1 2.4", note: "gated"},
	}

	widths := map[int]bool{}
	for focus := range rows {
		cells := append([]rowCells{}, rows...)
		cells[focus].focused = true
		lines := layoutRows(cells, w, true)
		// Where the score ends is where the label column ends.
		widths[columnOf(lines[0], "4.8")] = true
	}
	if len(widths) != 1 {
		t.Errorf("the label column moved as focus changed: score seen at %v", widths)
	}
}

// Narrow enough, and the note gives way to the label. A company name truncated
// to nothing is not recoverable by any keystroke; the glyph already says what
// the note does.
func TestTheNoteYieldsToTheLabel(t *testing.T) {
	rows := []rowCells{
		{marker: "✗", mark: "  ", label: "Information Tech Consultants Ltd — Java Developer", score: "4.8", note: "failed in p2"},
	}
	wide := stripANSI(layoutRows(rows, 120, false)[0])
	narrow := stripANSI(layoutRows(rows, 50, false)[0])

	if !strings.Contains(wide, "failed in p2") {
		t.Errorf("a wide window dropped the note:\n%s", wide)
	}
	if strings.Contains(narrow, "failed in p2") {
		t.Errorf("a narrow window kept it at the label's expense:\n%s", narrow)
	}
}

// Exactly one row on the whole list carries the cursor bar, and it is the row
// under the cursor — at every size, for every position.
func TestOnlyTheCursorsRowCarriesTheBar(t *testing.T) {
	q := newDatedQueue(t, []int{2, 2, 1, 0, 0}, 12)
	for _, at := range []int{0, 2, 4} {
		q.cursor = at
		bars := 0
		for _, line := range strings.Split(stripANSI(q.View()), "\n") {
			if strings.Contains(line, "▌") {
				bars++
				if !strings.Contains(line, "Company "+strconv.Itoa(at+1)+" ") {
					t.Errorf("cursor %d: the bar is on %q", at, line)
				}
			}
		}
		if bars != 1 {
			t.Errorf("cursor %d: %d rows carry the bar, want exactly one", at, bars)
		}
	}
}

// In the rendered list, every row's score starts at the same display column.
func TestTheScoreColumnLinesUpInTheRenderedList(t *testing.T) {
	q := newDatedQueue(t, []int{2, 2, 1, 0, 0}, 12)
	for _, lines := range [][]string{strings.Split(stripANSI(q.View()), "\n")} {
		want := -1
		for _, l := range lines {
			if !strings.Contains(l, "Company ") {
				continue
			}
			at := columnOf(l, "4.0")
			if at < 0 {
				t.Fatalf("a row without its score: %q", l)
			}
			if want < 0 {
				want = at
			}
			if at != want {
				t.Errorf("score at column %d, other rows at %d: %q", at, want, l)
			}
		}
		if want < 0 {
			t.Fatal("no rows rendered")
		}
	}
}

// A pasted job link is 400 columns of tracking parameters. The queue pane is
// rendered at a Width that WRAPS rather than cuts, so an untruncated one added
// rows to a pane whose height was already spent — and what MaxHeight then
// clipped off the bottom was the composer.
func TestALongURLDoesNotPushTheComposerOffTheScreen(t *testing.T) {
	long := "https://www.linkedin.com/jobs/search-results/?currentJobId=4457808322&eBP=" +
		strings.Repeat("CwEAAAGgKV1HLNRHRwdqGmIq5aWol", 12)

	for _, w := range []int{28, 60, 80, 120, 200} {
		m := New(paths.Layout{Home: t.TempDir(), Code: t.TempDir()})
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		q := m.tabs[0].(*queueTab)
		q.link = long
		q.jd.SetValue(strings.Repeat("x", 1884))

		if got := lipgloss.Height(q.View()); got > q.height {
			t.Errorf("w=%d: the pane is %d lines in a %d-line budget — the overflow is clipped off the bottom",
				w, got, q.height)
		}
		frame := stripANSI(m.View().Content)
		if lipgloss.Height(frame) > 30 {
			t.Errorf("w=%d: the frame is %d lines on a 30-line terminal", w, lipgloss.Height(frame))
		}
		// The composer is the last line of the body: the line above the footer.
		lines := strings.Split(frame, "\n")
		if w >= 60 && !strings.Contains(lines[len(lines)-2], "1,884 chars") {
			t.Errorf("w=%d: the composer is not on the line above the footer:\n%s", w, frame)
		}
	}
}

// datedSession builds a session of scored, evaluated offers whose days are the
// given whole-day offsets back from now — one entry per row, oldest first, the
// order Timeline hands them over in.
func datedSession(offsets []int) snapshot {
	s := snapshot{
		rows: map[int]state.Row{}, offers: map[int]state.Offer{},
		labels: map[int]string{}, scores: map[int]float64{}, days: map[int]time.Time{},
		applied: state.Marks{}, skipped: state.Marks{}, declined: state.Marks{},
	}
	for i, off := range offsets {
		id := i + 1
		s.rows[id] = state.Row{ID: id, P1Status: state.P1Scored, P1Score: "4.0",
			P2Status: state.P2Evaled, ReportNum: "078", P3Status: state.P3Completed}
		s.offers[id] = state.Offer{ID: id, URL: "https://example.test/x"}
		s.labels[id] = "Company " + strconv.Itoa(id) + " — Some Role"
		s.scores[id] = 4.0
		s.days[id] = time.Now().AddDate(0, 0, -off)
		s.session = append(s.session, id)
	}
	return s
}

func newDatedQueue(t *testing.T, offsets []int, window int) *queueTab {
	t.Helper()
	q := newQueueTab(paths.Layout{Home: t.TempDir(), Code: t.TempDir()}, state.NewCache(), config.DefaultGoals)
	q.setSize(90, window+chromeH)
	q.setSnapshot(datedSession(offsets))
	// listView windows against this, and View normally sets it.
	q.listWindow = window
	return q
}

// The list is a log grouped by day and filled from the BOTTOM: a dated heading
// opens each run of same-day rows, the newest row ends up nearest the composer,
// and the whole thing fits the window it was given.
//
// The window has to count LINES, not rows, because a heading is a line too and
// how many headings fall inside a window depends on where that window starts.
// Filling upward from a known end is what makes that answerable in one pass;
// forward from a guessed start, every row added can change whether the row above
// it still needed a heading.
func TestListGroupsByDayFillingFromTheBottom(t *testing.T) {
	// Three groups. A window of 9 is two indicator rows plus seven lines, which
	// buys three headings and four rows — so the oldest two rows fall off the
	// top, not the newest.
	q := newDatedQueue(t, []int{5, 5, 5, 2, 2, 0}, 9)

	lines := strings.Split(q.listView(90), "\n")
	if len(lines) != 9 {
		t.Fatalf("rendered %d lines into a window of 9:\n%s", len(lines), strings.Join(lines, "\n"))
	}

	var heads, rows []string
	for _, l := range lines[1 : len(lines)-1] { // between the two indicators
		if plain := stripANSI(l); strings.HasPrefix(plain, "── ") {
			heads = append(heads, plain)
		} else {
			rows = append(rows, plain)
		}
	}
	if len(heads) != 3 {
		t.Errorf("got %d day headings, want one per group: %q", len(heads), heads)
	}
	if !strings.HasPrefix(heads[2], "── today ") {
		t.Errorf("last heading is %q, want today's", heads[2])
	}
	for i, want := range []string{"Company 3", "Company 4", "Company 5", "Company 6"} {
		if i >= len(rows) || !strings.Contains(rows[i], want) {
			t.Fatalf("row %d is %q, want %s — the window kept the wrong end", i, rows, want)
		}
	}
	// The newest row sits on the composer, with only the blank ↓ indicator
	// between: that is the whole point of anchoring to the bottom.
	if !strings.Contains(rows[len(rows)-1], "Company 6") {
		t.Errorf("last row is %q, want the newest", rows[len(rows)-1])
	}
	if got := strings.TrimSpace(stripANSI(lines[0])); got != "↑ 2 more" {
		t.Errorf("top indicator says %q, want the two rows that fell off", got)
	}
}

// Scrolling up carries the window with the cursor, and the cursor's row is drawn
// wherever it lands.
//
// The window is derived on every frame from the cursor rather than nudged by the
// movement keys, so this is also what stops a cursor moved by a poll and a
// cursor moved by a key from disagreeing.
func TestCursorStaysInsideTheWindow(t *testing.T) {
	q := newDatedQueue(t, []int{5, 5, 5, 2, 2, 0}, 9) // lands on the newest row

	for range 5 { // and now to the oldest
		press(q, "up")
	}
	if q.cursor != 0 {
		t.Fatalf("cursor is at %d, want the top of the session", q.cursor)
	}
	out := stripANSI(q.listView(90))
	if !strings.Contains(out, "Company 1") {
		t.Errorf("the cursor's own row is not in the window:\n%s", out)
	}
	if strings.Contains(out, "Company 6") {
		t.Errorf("the window did not move with the cursor:\n%s", out)
	}
}

// A window with no room for both drops the heading, not the row.
//
// Reserving the two indicator rows leaves a four-row pane one line for content.
// Spending it on a dated rule renders a date over nothing, which is strictly
// less than the row it displaced.
func TestATinyWindowKeepsTheRowOverTheHeading(t *testing.T) {
	q := newDatedQueue(t, []int{5, 5, 2, 0}, 2)

	out := stripANSI(q.listView(90))
	if strings.Contains(out, "── ") {
		t.Errorf("drew a day heading with no room for it:\n%s", out)
	}
	if !strings.Contains(out, "Company 4") {
		t.Errorf("drew no row at all:\n%s", out)
	}
}

// ↑ off the newest row walks back through history, and ↓ comes home again.
func TestUpAndDownWalkTheList(t *testing.T) {
	q := newDatedQueue(t, []int{5, 5, 2, 0}, 12)
	last := len(q.snap.session) - 1
	if q.cursor != last {
		t.Fatalf("cursor at %d, want the newest row (%d)", q.cursor, last)
	}
	for _, k := range []string{"up", "k"} {
		press(q, k)
	}
	if q.cursor != last-2 {
		t.Errorf("cursor at %d, want %d", q.cursor, last-2)
	}
	for _, k := range []string{"down", "j", "down"} {
		press(q, k)
	}
	if q.cursor != last {
		t.Errorf("cursor at %d, want it clamped at the newest row (%d)", q.cursor, last)
	}
}

// A bar lights at least one cell for any progress at all, and bands the same way
// the score column does.
func TestTheGoalBarNeverRoundsProgressToNothing(t *testing.T) {
	if got := stripANSI(bar(1, 20, 10)); !strings.HasPrefix(got, "▓") {
		t.Errorf("one of twenty drew %q, want a lit cell", got)
	}
	if got := stripANSI(bar(0, 10, 10)); strings.Contains(got, "▓") {
		t.Errorf("nothing done drew %q, want an empty bar", got)
	}
	if got := stripANSI(bar(99, 10, 10)); strings.Contains(got, "░") {
		t.Errorf("target beaten drew %q, want it full", got)
	}
	if bar(5, 0, 10) != "" {
		t.Error("an unset target still drew a bar")
	}
}

// A pasted job description must not cost the frame it lands on.
//
// truncate used to drop one rune and re-measure the whole string, so showing
// the first 90 columns of an 8 KB paste walked 8,000 × 8,000 cells. Every
// frame paid it, which is why a paste appeared to arrive about a second late:
// the render was still drawing the frame before it. 780 ms then, ~1.5 ms now.
//
// The budget is deliberately loose — this catches an order of magnitude, not a
// slow machine.
func TestAPastedJDDoesNotCostTheFrame(t *testing.T) {
	q := newTestQueue(t, snap(map[int]state.Row{}, nil))
	q.setFocus(fJD)
	q.onPaste(strings.Repeat("Senior Go engineer, remote, Linux tooling. ", 500)) // ~21 KB

	start := time.Now()
	q.View()
	if d := time.Since(start); d > 100*time.Millisecond {
		t.Errorf("one frame took %v — truncate is walking the whole paste again", d)
	}
	if !strings.Contains(stripANSI(q.View()), "21,500 chars") {
		t.Error("the field stopped reporting what it holds")
	}
}
