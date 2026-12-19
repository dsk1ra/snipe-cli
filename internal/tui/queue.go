package tui

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
	"github.com/dsk1ra/snipe-cli/internal/store/tracker"
)

// qFocus is who has the keyboard. The list has it unless something is being
// typed: the tab opens on the newest row and every row key works from there.
type qFocus int

const (
	fList qFocus = iota
	fJD          // the composer
	fCmd         // the / palette
	fFind
)

// typing is "this focus owns the keyboard": every printable key goes to its
// text input, and the root never sees them.
func (f qFocus) typing() bool { return f != fList }

// typing is whether a text field owns the next key, where a й is a й and not a
// q. It follows onKey's order: a modal screen takes the key before the field
// underneath it does.
func (q *queueTab) typing() bool {
	switch {
	case q.review != nil:
		return false
	case q.ledger != nil:
		return q.ledger.edit != nil
	case q.tailor != nil, q.letter != nil, q.detailOpen:
		return false
	}
	return q.focus.typing()
}

// qFilter is which rows the list shows. The list is a log of every offer ever
// queued, and the question asked of it most days is narrower than that: what is
// worth applying to today, what is applied, and what is stuck.
type qFilter int

const (
	showAll qFilter = iota
	showBest
	showAttention
	showApplied
	nFilters
)

// BestWindow is how far back the Best filter looks.
const BestWindow = 48 * time.Hour

var filterNames = [nFilters]string{"All", "Best", "Attention", "Applied"}

// keeps reports whether a row belongs under the filter. A row a live run has
// open is not asking for attention; the same row with nothing working on it is.
func (f qFilter) keeps(r rowInfo, running bool) bool {
	switch f {
	case showBest:
		// The green band of scoreStyle, on the eval score only: a P1 pre-score
		// is a guess the eval has not checked yet.
		return r.Recent && r.HasScore && r.Score >= 4
	case showApplied:
		return r.Applied
	case showAttention:
		return r.Kind == kindFailed || r.Kind == kindGated || r.inFlight() && !running
	}
	return true
}

type queueTab struct {
	l     paths.Layout
	cache *state.Cache
	keys  queueKeys
	snap  snapshot
	goals config.Goals

	focus  qFocus
	filter qFilter
	counts [nFilters]int

	// jd and link are what the composer has staged. The link is only ever
	// pasted, so it is a string rather than a second field to walk to.
	jd   textinput.Model
	link string
	// cmd is the / palette: the CLI subcommands that have no key because they
	// are not about a row. busy names the one in flight — a scan is the one
	// action here that takes long enough to wonder about.
	cmd  textinput.Model
	busy string
	// find is the fuzzy filter over the list: type the letters you remember, in
	// the order you remember them, and every row whose label contains them as a
	// subsequence survives — "cco" finds Cisco.
	//
	// visible is what it and the status filter leave, and it is what every index
	// in this tab means: cursor, scroll and day() are all offsets into it, never
	// into the session. One slice rather than a filter applied at render time,
	// because a cursor and a list that disagree about which row is row 3 is the
	// whole bug class.
	find    textinput.Model
	visible []int

	cursor int // index into visible
	// scroll is the row one PAST the last visible one. The list is anchored to
	// the bottom, so what stays put as it scrolls is the end of the window, not
	// its start — and the start cannot be the anchor anyway, since how many rows
	// fit depends on how many day headings fall between them.
	scroll int

	width, height int
	listWindow    int
	frame         int

	// review is the skills screen, open over the list when non-nil.
	review *skillsReview
	// tailor is the tailored-text screen, open over the list when non-nil.
	tailor *tailorScreen
	// letter is the cover-letter screen, open over the list when non-nil.
	letter *letterScreen
	// ledger is the fact-ledger review, open over the list when non-nil.
	ledger *ledgerScreen

	detail      viewport.Model
	detailOpen  bool
	detailTitle string
	// detailBody is the text as it was read off disk. Kept because the laid out
	// version is only true at one width, and the window resizes.
	detailBody string
	// detailRow is the failed offer whose error the reader is showing, or 0. It
	// is what r and d act on in there.
	detailRow int
}

// detailMsg carries text into the reader pane.
type detailMsg struct {
	title string
	body  string
	row   int // the failed offer this is the error of, or 0
	err   error
}

func newQueueTab(l paths.Layout, c *state.Cache, g config.Goals) *queueTab {
	jd, cmd, find := textinput.New(), textinput.New(), textinput.New()
	jd.Prompt, cmd.Prompt, find.Prompt = "", "", ""
	return &queueTab{
		l: l, cache: c, keys: newQueueKeys(), goals: g,
		jd: jd, cmd: cmd, find: find,
		detail: viewport.New(),
	}
}

func (q *queueTab) setSize(w, h int) {
	q.width, q.height = w, h
	q.detail.SetWidth(w)
	q.detail.SetHeight(h - 2)
	// The text was wrapped to the old width, so it is wrong at the new one.
	// Re-laid rather than re-read: the file has not changed, only the pane.
	q.layOutDetail()
}

// layOutDetail wraps the open report to the reader's current width, tables and
// all. The scroll position is left alone — the viewport clamps it on render, so
// a resize lands near where the reader was rather than back at the top.
func (q *queueTab) layOutDetail() {
	if q.detailBody == "" {
		return
	}
	q.detail.SetContent(renderReport(q.detailBody, q.detail.Width()))
}

// setSnapshot takes a poll. A cursor resting on the newest row is following the
// tail, and keeps following it when the poll brings a row in.
func (q *queueTab) setSnapshot(s snapshot) {
	tail := q.cursor >= len(q.visible)-1
	q.snap = s
	q.refilter()
	if tail {
		q.cursor = max(0, len(q.visible)-1)
	}
}

// refilter rebuilds the visible rows from the status filter and whatever find
// holds, and counts what each filter would show. Called from everywhere either
// can move — a poll, a keystroke — so there is one expression deciding what is
// on screen.
//
// The cursor goes back on the offer it was on, which is what makes find a way
// to get somewhere: clear it and the row it found is still under the cursor,
// now with its neighbours around it. An offer the new set no longer holds
// leaves the cursor at the same index, clamped.
func (q *queueTab) refilter() {
	was := 0
	if q.cursor < len(q.visible) {
		was = q.visible[q.cursor]
	}

	pat := strings.TrimSpace(q.find.Value())
	q.counts = [nFilters]int{}
	// A fresh slice, never session re-sliced: they alias, and filtering in place
	// would truncate the snapshot the other tabs are reading.
	out := make([]int, 0, len(q.snap.session))
	for _, id := range q.snap.session {
		info := describe(id, q.snap)
		for f := range nFilters {
			if f.keeps(info, q.snap.running) {
				q.counts[f]++
			}
		}
		if q.filter.keeps(info, q.snap.running) && subseq(info.Label, pat) {
			out = append(out, id)
		}
	}
	q.visible = out

	if at := slices.Index(out, was); at >= 0 {
		q.cursor = at
	}
	q.cursor = max(0, min(q.cursor, len(out)-1))
}

// subseq is the match: every rune of pat appears in s, in order, case-folded.
//
// ponytail: no scoring, no ranking. The list is grouped by day and reads
// chronologically, and re-ordering it by match quality would cost the grouping
// to save a keystroke. Reach for a ranked matcher when the filter routinely
// leaves more rows than fit.
func subseq(s, pat string) bool {
	s, pat = strings.ToLower(s), strings.ToLower(pat)
	for _, r := range pat {
		i := strings.IndexRune(s, r)
		if i < 0 {
			return false
		}
		s = s[i+utf8.RuneLen(r):]
	}
	return true
}

func (q *queueTab) setFilter(f qFilter) {
	q.filter = (f + nFilters) % nFilters
	// Past the end, so refilter lands on the newest row of the new set rather
	// than on whatever happens to sit at the old index.
	q.cursor = len(q.snap.session)
	q.refilter()
}

func (q *queueTab) current() rowInfo {
	if len(q.visible) == 0 {
		return rowInfo{}
	}
	return describe(q.visible[q.cursor], q.snap)
}

// Update reports whether it consumed the message. Returning false is real
// delegation: the root then gets its shot at the same key, which is how ←→
// switch tabs and how `q` still quits from everywhere the tab is not typing.
func (q *queueTab) Update(m tea.Msg) (bool, tea.Cmd) {
	switch m := m.(type) {
	case tea.PasteMsg:
		return true, q.onPaste(m.Content)

	case reviewMsg:
		if m.err != nil {
			return true, failf("%v", m.err)
		}
		q.review = m.r
		if m.rebuild != nil {
			return true, failf("skills queue is from before the cv.md edit, could not rebuild: %v", m.rebuild)
		}
		return true, nil

	case tailorMsg:
		if m.err != nil {
			return true, failf("%v", m.err)
		}
		q.tailor = m.s
		return true, nil

	case letterMsg:
		if m.err != nil {
			return true, failf("%v", m.err)
		}
		q.letter = m.s
		return true, nil

	case letterStepMsg:
		// Keep reading even with the screen closed, or the child blocks on a
		// full pipe and never finishes the letter.
		if q.letter == nil {
			return true, m.next
		}
		return true, q.letter.step(m)

	case letterDoneMsg:
		if q.letter == nil || q.letter.id != m.id {
			if m.err != nil {
				return true, failf("#%d letter: %v", m.id, m.err)
			}
			return true, notef("%s", m.note)
		}
		return true, q.letter.done(m)

	case ledgerMsg:
		if m.err != nil {
			return true, failf("%v", m.err)
		}
		q.ledger = m.s
		return true, nil

	case tailorOpMsg:
		if q.tailor == nil {
			return true, nil
		}
		return true, q.tailor.done(m)

	case reviewDoneMsg:
		if q.review == nil {
			return true, nil
		}
		if m.err != nil {
			return true, failf("%v", m.err)
		}
		q.review.done(m)
		return true, notef("%s", m.note)

	case detailMsg:
		q.busy = ""
		if m.err != nil {
			return true, failf("%v", m.err)
		}
		q.detailOpen = true
		q.detailTitle = m.title
		q.detailBody = m.body
		q.detailRow = m.row
		q.layOutDetail()
		q.detail.GotoTop()
		return true, nil

	case tea.KeyPressMsg:
		return q.onKey(m)
	}
	return false, nil
}

// onPaste files a paste by what it is: one token with a scheme and a host is
// the posting's link, anything else is the job description. Either way the
// composer takes the keyboard, so Enter is what adds it.
//
// Filing by focus alone once put a 1,884-character posting on a one-line URL
// field, and would have submitted a pasted link as the description itself.
func (q *queueTab) onPaste(text string) tea.Cmd {
	// The palette and the filter are fields in their own right; a paste into
	// one is text for it.
	if q.focus == fCmd || q.focus == fFind {
		var cmd tea.Cmd
		*q.field(), cmd = q.field().Update(tea.PasteMsg{Content: text})
		q.refilter()
		return cmd
	}
	q.setFocus(fJD)
	if isLink(text) {
		// Replaced, not appended: a whole link arrived, and two of them
		// concatenated is neither.
		q.link = strings.TrimSpace(text)
		return nil
	}
	if v := q.jd.Value(); v != "" {
		text = v + "\n" + text
	}
	q.jd.SetValue(text)
	return nil
}

// isLink is one token that parses with a scheme and a host.
//
// Strict on purpose: a bare "linkedin.com/jobs/123" reads as a link to a person
// and as a relative path to net/url, and it stays in the description rather
// than being moved on a guess. The one-token test is what does the real work —
// a job description is never one token.
func isLink(text string) bool {
	f := strings.Fields(text)
	if len(f) != 1 {
		return false
	}
	u, err := url.Parse(f[0])
	return err == nil && u.Scheme != "" && u.Host != ""
}

func (q *queueTab) onKey(k tea.KeyPressMsg) (bool, tea.Cmd) {
	// The skills screen is modal like the reader pane, and closes the same way.
	if q.review != nil {
		switch k.String() {
		case "ctrl+c":
			return false, nil
		case "esc", "q", "v":
			q.review = nil
			return true, nil
		}
		return true, q.review.key(k)
	}
	if q.ledger != nil {
		switch k.String() {
		case "ctrl+c":
			return false, nil
		case "esc", "q":
			if !q.ledger.capturing() {
				q.ledger = nil
				return true, nil
			}
		}
		return true, q.ledger.key(k)
	}
	if q.tailor != nil {
		switch k.String() {
		case "ctrl+c":
			return false, nil
		case "esc", "q", "t":
			// A subcommand in flight finishes into nothing; its files land
			// either way.
			q.tailor = nil
			return true, nil
		}
		return true, q.tailor.key(k)
	}
	if q.letter != nil {
		switch k.String() {
		case "ctrl+c":
			return false, nil
		case "esc", "q", "c":
			// c as well, like t on the tailored text: a key pressed twice must
			// not start anything. A letter being written carries on, and says
			// when it is ready.
			q.letter = nil
			return true, nil
		}
		return true, q.letter.key(k)
	}
	// The reader pane owns every key while it is open, bar the ones that close
	// it. ctrl+c is the exception: a modal must never trap a quit.
	if q.detailOpen {
		switch k.String() {
		case "ctrl+c":
			return false, nil
		case "esc", "q":
			q.detailOpen = false
			return true, nil
		}
		if info := describe(q.detailRow, q.snap); q.detailRow != 0 && info.Kind == kindFailed {
			switch {
			case info.CanRetry && key.Matches(k, q.keys.Retry):
				q.detailOpen = false
				return true, q.retry(info)
			case key.Matches(k, q.keys.Debug):
				return true, q.openDebug(info)
			}
		}
		var cmd tea.Cmd
		q.detail, cmd = q.detail.Update(k)
		return true, cmd
	}

	// A focused text field claims every printable key. This is delegation, not
	// a guard: the root never sees these, so `q` still quits from everywhere
	// else without a typing() test.
	if q.focus.typing() {
		if k.String() == "ctrl+c" {
			return false, nil
		}
		return true, q.typingKey(k)
	}

	switch {
	case key.Matches(k, q.keys.Filter):
		q.setFilter(q.filter + 1)
	case key.Matches(k, q.keys.FilterBack):
		q.setFilter(q.filter - 1)
	case key.Matches(k, q.keys.Slash):
		q.setFocus(fCmd)
	case key.Matches(k, q.keys.Find):
		q.setFocus(fFind)
	case key.Matches(k, q.keys.Compose):
		q.setFocus(fJD)
	case key.Matches(k, q.keys.Down):
		q.move(1)
	case key.Matches(k, q.keys.Up):
		q.move(-1)
	case key.Matches(k, q.keys.PageDown):
		q.move(max(1, q.listWindow-2))
	case key.Matches(k, q.keys.PageUp):
		q.move(-max(1, q.listWindow-2))
	case key.Matches(k, q.keys.Out):
		// Esc undoes one narrowing at a time, the typed one first. With nothing
		// narrowed it is not this tab's key.
		switch {
		case q.find.Value() != "":
			q.find.SetValue("")
			q.refilter()
		case q.filter != showAll:
			q.setFilter(showAll)
		default:
			return false, nil
		}
	case key.Matches(k, q.keys.Ledger):
		return true, openLedger(q.l)
	case key.Matches(k, q.keys.Run):
		return true, q.start()
	case key.Matches(k, q.keys.Stop):
		return true, stopRunner(q.l)
	case key.Matches(k, q.keys.Pause):
		return true, pauseRunner(q.l)
	default:
		return q.rowKey(k)
	}
	return true, nil
}

// rowKey is the keys that act on the row under the cursor.
func (q *queueTab) rowKey(k tea.KeyPressMsg) (bool, tea.Cmd) {
	if len(q.visible) == 0 {
		return false, nil
	}
	info := q.current()
	switch {
	case key.Matches(k, q.keys.Fire):
		return true, q.fire(info)
	case key.Matches(k, q.keys.Open):
		if info.Link == "" {
			return true, failf("#%d has no link — it was pasted as text", info.ID)
		}
		return true, openExternal(info.Link)
	case key.Matches(k, q.keys.Skills):
		return true, openSkills(q.l, info)
	case key.Matches(k, q.keys.Tailor):
		return true, q.openTailor(info)
	case key.Matches(k, q.keys.Letter):
		return true, openLetter(q.l, q.cache, info)
	case key.Matches(k, q.keys.Applied):
		return true, q.markApplied(info)
	case key.Matches(k, q.keys.Skip):
		return true, q.mark(q.l.Skipped(), q.snap.skipped, info.ID, "skipped")
	// The gate is a question, and only a gated row takes an answer: y and n are
	// nobody's keys anywhere else.
	case info.Kind == kindGated && key.Matches(k, q.keys.Yes):
		return true, q.proceed(info)
	case info.Kind == kindGated && key.Matches(k, q.keys.No):
		return true, q.decline(info)
	}
	return false, nil
}

func (q *queueTab) move(d int) {
	q.cursor = max(0, min(q.cursor+d, len(q.visible)-1))
}

// fire is Enter on a row: what the row made, or why it made nothing.
func (q *queueTab) fire(info rowInfo) tea.Cmd {
	switch info.Kind {
	case kindFailed:
		return q.openError(info)
	case kindGated:
		return notef("#%d stopped at the P1 gate — y evaluates it anyway, n dismisses it", info.ID)
	}
	return q.openResult(info)
}

func (q *queueTab) typingKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "enter":
		switch q.focus {
		case fCmd:
			return q.runCommand()
		case fFind:
			// The filter stays on; Enter is "now let me act on these".
			q.setFocus(fList)
			return nil
		}
		return q.enqueue()
	case "esc":
		q.field().SetValue("")
		if q.focus == fJD {
			q.link = ""
		}
		q.setFocus(fList)
		q.refilter()
		return nil
	case "backspace":
		// The / that opens the palette is drawn, not stored, so backspace over
		// an empty command has nothing to erase but the palette itself. The
		// filter closes the same way.
		if q.focus != fJD && q.field().Value() == "" {
			q.setFocus(fList)
			return nil
		}
	case "/":
		// A slash into an empty composer is a command, not a job description.
		if q.focus == fJD && q.jd.Value() == "" {
			q.setFocus(fCmd)
			return nil
		}
	}
	var cmd tea.Cmd
	*q.field(), cmd = q.field().Update(k)
	if q.focus == fFind {
		q.refilter()
	}
	return cmd
}

// field is whichever input currently owns the keyboard.
func (q *queueTab) field() *textinput.Model {
	switch q.focus {
	case fCmd:
		return &q.cmd
	case fFind:
		return &q.find
	}
	return &q.jd
}

func (q *queueTab) setFocus(f qFocus) {
	q.jd.Blur()
	q.cmd.Blur()
	q.find.Blur()
	q.focus = f
	if f.typing() {
		q.field().Focus()
	}
}

func (q *queueTab) enqueue() tea.Cmd {
	id, err := enqueueJD(q.l, q.jd.Value(), q.link)
	if err != nil {
		return failf("%v", err)
	}
	q.jd.SetValue("")
	q.link = ""
	q.setFocus(fList)

	// Adding never starts anything. The pipeline runs only when somebody asks
	// for it — r, or the run already holding the lock, which drains the queue
	// when its current offer finishes.
	if err := appendQueue(q.l.Queue(), id); err != nil {
		return failf("queueing #%d: %v", id, err)
	}
	if q.snap.running {
		return notef("queued #%d — the active run picks it up", id)
	}
	return notef("queued #%d — r runs it", id)
}

// paletteCmds is what / can reach: this binary's own subcommands that have no
// key, because they are not about a row.
//
// A named set rather than a shell. Everything after the name is passed straight
// through, so a subcommand's own flags work — `/scan -company acme`,
// `/scan -dry-run` — without the palette knowing any of them.
var paletteCmds = []string{"scan", "doctor", "status"}

// parseCommand maps a typed line onto that argv, or says why it cannot. A
// prefix only one command starts with is that command: the palette lists what
// matches as you type, and Enter takes what is left.
func parseCommand(line string) ([]string, error) {
	f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "/"))
	if len(f) == 0 {
		return nil, nil // nothing typed: Enter is a cancel
	}
	name := strings.TrimPrefix(f[0], "/")
	var hits []string
	for _, c := range paletteCmds {
		if c == name {
			hits = []string{c}
			break
		}
		if strings.HasPrefix(c, name) {
			hits = append(hits, c)
		}
	}
	if len(hits) != 1 {
		return nil, fmt.Errorf("no command %q — try /%s", name, strings.Join(paletteCmds, ", /"))
	}
	return append(hits, f[1:]...), nil
}

// runCommand fires what the palette holds. A line that does not parse stays
// where it was typed, to be corrected rather than retyped.
//
// The output comes back into the reader pane rather than the footer: these are
// commands whose whole point is what they print, and a scan that says "3 new"
// and nothing about the 200 it dropped is a scan you have to run again in a
// terminal to understand.
func (q *queueTab) runCommand() tea.Cmd {
	argv, err := parseCommand(q.cmd.Value())
	if err != nil {
		return failf("%v", err)
	}
	q.cmd.SetValue("")
	q.setFocus(fList)
	if argv == nil {
		return nil
	}
	q.busy = argv[0] + "…"
	// Sequenced, not batched: the re-read has to happen after the command has
	// written whatever it queued, not alongside it.
	return tea.Sequence(runSubcommand(q.l, argv), refresh())
}

// start is both start and resume: the checkpoints decide where the work picks
// up, so there is no separate resume command and nothing to get wrong.
func (q *queueTab) start() tea.Cmd {
	if q.snap.running {
		return failf("already running (PID %d) — s stops it", q.snap.pid)
	}
	if len(q.snap.queue) == 0 {
		return startRunner(q.l, runnerArgs{note: "running the pipeline"})
	}
	return startRunner(q.l, runnerArgs{
		args: []string{"--drain"},
		note: fmt.Sprintf("draining %d queued", len(q.snap.queue)),
	})
}

// retry re-runs a failed offer. --retry-failed is what overrides all three
// phase guards: without it a row that is scored+evaled with no report skips
// Phases 1–2 and fails Phase 3 forever.
func (q *queueTab) retry(info rowInfo) tea.Cmd {
	if q.snap.running {
		return failf("a run is active — s stops it first")
	}
	return startRunner(q.l, runnerArgs{
		args: []string{"--only-id", strconv.Itoa(info.ID), "--retry-failed"},
		note: fmt.Sprintf("retrying #%d from %s", info.ID, info.Phase),
	})
}

// proceed overrules the Phase 1 cost gate. Nothing is re-scored: the cached
// score and JD are reused and the run starts at Phase 2.
func (q *queueTab) proceed(info rowInfo) tea.Cmd {
	if q.snap.running {
		return failf("a run is active — s stops it first")
	}
	return startRunner(q.l, runnerArgs{
		args: []string{"--only-id", strconv.Itoa(info.ID), "--p1-threshold", "0"},
		note: fmt.Sprintf("evaluating #%d despite the gate", info.ID),
	})
}

// decline answers the gate "no". Nothing on the pipeline changes — the row was
// already finished; it just stops asking. Undo is deleting the line.
func (q *queueTab) decline(info rowInfo) tea.Cmd {
	q.snap.declined[info.ID] = time.Now()
	if err := q.snap.declined.Save(q.l.Declined()); err != nil {
		return failf("%v", err)
	}
	return notef("#%d dismissed", info.ID)
}

// markApplied toggles the mark AND the tracker row behind it. The mark file is
// a queue-local flag; data/applications.md's Status cell is what the follow-up
// cadence reads, and it stayed "Evaluated" — so an offer marked applied here
// never entered the follow-up list at all.
//
// Only the Evaluated↔Applied pair moves. A row that has already progressed
// (Responded, Interview, Rejected) is not walked backwards by a toggle here,
// and an offer with no tracker row yet just keeps its mark.
func (q *queueTab) markApplied(info rowInfo) tea.Cmd {
	on, err := toggleMark(q.l.Applied(), q.snap.applied, info.ID)
	if err != nil {
		return failf("%v", err)
	}
	known, err := q.syncTracker(info.Report, on)
	if err != nil {
		return failf("%v", err)
	}
	switch {
	case !on:
		return notef("#%d unmarked", info.ID)
	case !known:
		// Below-threshold rows never reach Phase 3, so the merge never wrote
		// them a row. Applying to one by hand is legitimate; silently leaving
		// it out of the cadence is not.
		return notef("#%d marked applied — no tracker row, so no follow-ups for it", info.ID)
	}
	return notef("#%d marked applied — a again takes it back", info.ID)
}

// syncTracker reports whether the tracker knows this offer at all.
func (q *queueTab) syncTracker(report string, applied bool) (bool, error) {
	apps, err := tracker.LoadApplications(q.l.Tracker())
	if err != nil {
		return false, err
	}
	a, ok := tracker.ByReport(apps, report)
	if !ok {
		return false, nil
	}
	switch {
	case applied && a.Status == tracker.StatusEvaluated:
		return true, tracker.SetStatus(q.l.Tracker(), a.Num, "Applied")
	case !applied && a.Status == tracker.StatusApplied:
		return true, tracker.SetStatus(q.l.Tracker(), a.Num, "Evaluated")
	}
	return true, nil
}

func (q *queueTab) mark(path string, marks state.Marks, id int, what string) tea.Cmd {
	on, err := toggleMark(path, marks, id)
	if err != nil {
		return failf("%v", err)
	}
	if on {
		return notef("#%d marked %s", id, what)
	}
	return notef("#%d unmarked", id)
}

// openResult opens the row's output folder — the tailored CV, its source and the
// job description — in the desktop file manager.
//
// There are three separate reasons a row may not have one: a gate that turned
// the score back, a Phase 3 that has not run, and a folder that should be on
// disk and is not. Only the last is a fault, and only the first two are worth
// telling somebody about without alarming them.
func (q *queueTab) openResult(info rowInfo) tea.Cmd {
	if dir, ok := q.cache.ResultDir(q.l.Output(), info.Report); ok {
		return openExternal(dir)
	}
	switch {
	case info.Kind == kindFailed:
		return failf("#%d failed in %s — enter shows the error", info.ID, info.Phase)
	case info.NoCV:
		return failf("#%d made no CV — the score did not clear the gate", info.ID)
	case info.AwaitingCV:
		return failf("#%d has no CV: phase 3 never ran for it", info.ID)
	case info.Kind != kindDone:
		return failf("#%d has no CV yet — it has not been evaluated", info.ID)
	}
	return failf("#%d says it made a CV, but output/ has no folder for it", info.ID)
}

func (q *queueTab) openTailor(info rowInfo) tea.Cmd {
	if _, ok := q.cache.ResultDir(q.l.Output(), info.Report); !ok {
		return q.openResult(info) // says why there is no CV
	}
	return openTailor(q.l, q.cache, info)
}

func (q *queueTab) openError(info rowInfo) tea.Cmd {
	r := q.snap.rows[info.ID]
	body := q.cache.ErrorText(q.l.Scores(), q.l.Evals(), q.l.Logs(), info.ID, r)
	return func() tea.Msg {
		return detailMsg{
			title: fmt.Sprintf("#%d %s — failed in %s", info.ID, info.Label, info.Phase),
			body:  body, row: info.ID,
		}
	}
}

func (q *queueTab) openDebug(info rowInfo) tea.Cmd {
	target, ok := debugTarget(q.l, q.cache, info.ID, q.snap.rows[info.ID])
	if !ok {
		return failf("#%d: nothing landed to debug — the input never arrived", info.ID)
	}
	// The debug target is meant to be *edited* before the retry reads it back,
	// so this one hands off to the desktop rather than opening read-only.
	return openExternal(target)
}

// hint is a binding that exists only to be shown: the key is handled where the
// state it belongs to is handled.
func hint(k, does string) key.Binding {
	return key.NewBinding(key.WithKeys(k), key.WithHelp(k, does))
}

// ShortHelp answers for whatever is focused right now, and for the row under
// the cursor: a failed row and a finished one are not offered the same keys.
func (q *queueTab) ShortHelp() []key.Binding {
	switch {
	case q.review != nil:
		return q.review.help()
	case q.tailor != nil:
		return q.tailor.help()
	case q.letter != nil:
		return q.letter.help()
	case q.ledger != nil:
		return q.ledger.help()
	case q.detailOpen:
		b := []key.Binding{hint("↑↓", "scroll"), hint("esc", "close")}
		if info := describe(q.detailRow, q.snap); q.detailRow != 0 && info.Kind == kindFailed {
			if info.CanRetry {
				b = append(b, q.keys.Retry)
			}
			b = append(b, q.keys.Debug)
		}
		return b
	case q.focus == fCmd:
		return []key.Binding{hint("enter", "run it"), hint("esc", "cancel")}
	case q.focus == fFind:
		return []key.Binding{hint("enter", "to the results"), hint("esc", "clear")}
	case q.focus == fJD:
		return []key.Binding{hint("enter", "add to the queue"), hint("esc", "clear")}
	}

	var b []key.Binding
	if q.jd.Value() != "" || q.link != "" {
		b = append(b, hint("i", "back to the JD")) // staged and walked away from
	}
	if info := q.current(); len(q.visible) > 0 {
		switch {
		case info.Kind == kindFailed:
			b = append(b, hint("enter", "see the error"), q.keys.Open)
		case info.Kind == kindGated:
			b = append(b, q.keys.Yes, q.keys.No, q.keys.Open)
		case info.HasCV:
			b = append(b, q.keys.Fire, q.keys.Tailor, q.keys.Letter, q.keys.Open, q.keys.Applied, q.keys.Skip)
		default:
			b = append(b, q.keys.Letter, q.keys.Open, q.keys.Applied, q.keys.Skip)
		}
	}
	b = append(b, q.keys.Filter, q.keys.Find)
	if q.snap.running {
		return append(b, q.keys.Stop, q.keys.Pause)
	}
	return append(b, q.keys.Run)
}

func (q *queueTab) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{q.keys.Up, q.keys.Down, q.keys.PageUp, q.keys.PageDown, q.keys.Filter, q.keys.FilterBack, q.keys.Find, q.keys.Out},
		{q.keys.Fire, q.keys.Open, q.keys.Tailor, q.keys.Letter, q.keys.Skills, q.keys.Applied, q.keys.Skip, q.keys.Yes, q.keys.No},
		{q.keys.Compose, q.keys.Run, q.keys.Stop, q.keys.Pause, q.keys.Slash, q.keys.Ledger},
	}
}

// chromeH is what the tab spends around the list: the filter row above it, the
// rule and the composer below.
const chromeH = 3

// View is the filters, the windowed list, and the composer pinned under it.
//
// The composer sits at the BOTTOM, under the rows it adds to, and the list is
// anchored to the bottom with it: a row lands directly above the line it was
// pasted into rather than a screen away, and the gap a short list leaves opens
// overhead instead of between the two things the eye is moving between.
func (q *queueTab) View() string {
	if q.review != nil {
		return q.review.view(q.width, q.height)
	}
	if q.tailor != nil {
		return q.tailor.view(q.width, q.height)
	}
	if q.letter != nil {
		return q.letter.view(q.width, q.height)
	}
	if q.ledger != nil {
		return q.ledger.view(q.width, q.height)
	}
	if q.detailOpen {
		return lipgloss.JoinVertical(lipgloss.Left,
			styHeading.Render(truncate(q.detailTitle, q.width)),
			q.detail.View(),
		)
	}

	w := q.width
	q.listWindow = max(1, q.height-chromeH)
	list := lipgloss.NewStyle().Height(q.listWindow).MaxHeight(q.listWindow).
		AlignVertical(lipgloss.Bottom).Render(q.listView(w))
	return lipgloss.NewStyle().Width(w).MaxWidth(w).Render(
		lipgloss.JoinVertical(lipgloss.Left,
			q.chips(w), list,
			styDim.Render(strings.Repeat("─", max(0, w))), q.composer(w)))
}

// chips is the filter row: what the list is showing and how many rows each
// filter would show, the find text beside them while there is any, and the day
// against its targets on the right.
//
// Find shares this row rather than taking one of its own. It has to stay
// visible after Enter hands the keyboard back to the list, and a row that came
// and went with it would be the list jumping under the cursor.
func (q *queueTab) chips(w int) string {
	parts := make([]string, nFilters)
	for f := range nFilters {
		name, num := styFaint, styDim
		if f == q.filter {
			name, num = styTabOn, lipgloss.NewStyle()
		}
		if f == showAttention && q.counts[f] > 0 {
			num = styWarn
		}
		parts[f] = name.Render(filterNames[f]) + " " + num.Render(strconv.Itoa(q.counts[f]))
	}
	left := strings.Join(parts, "   ")
	if find := q.findText(); find != "" {
		if lipgloss.Width(left)+4+lipgloss.Width(find) > w {
			// What is being typed outranks the chips it is narrowing.
			return truncate(find, w)
		}
		left += "    " + find
	}

	right := q.goalsLine()
	if q.busy != "" {
		// A command runs in its own goroutine and can take a minute. The
		// footer's note is swept after five seconds, so it cannot be what says
		// this is still going.
		right = styAccent.Render(q.busy)
	}
	if lipgloss.Width(left)+2+lipgloss.Width(right) > w {
		return truncate(left, w)
	}
	return spread(left, right, w)
}

// goalsLine is the day against its targets in one line. The bars, the streak
// and the lifetime counters are on the activity tab; this is only "am I done
// for today".
func (q *queueTab) goalsLine() string {
	act := q.cache.Activity(q.l.Evals(), q.l.Applied())
	now := time.Now()
	today := state.DayKey(now)
	goal := func(label string, n, target int) string {
		v, sty := strconv.Itoa(n), lipgloss.NewStyle()
		if target > 0 {
			v += "/" + strconv.Itoa(target)
			if n >= target {
				sty = styOK
			}
		}
		return styDim.Render(label+" ") + sty.Render(v)
	}
	return strings.Join([]string{
		goal("scans", act.Scans.Days[today], q.goals.DailyScans),
		goal("apps", act.Apps.Days[today], q.goals.DailyApplied),
		goal("week", weekTotal(act.Apps, now), q.goals.WeeklyApplied),
	}, styDim.Render(" · "))
}

// findText is the filter, shown whenever it is doing something — being typed
// into, or holding rows back.
func (q *queueTab) findText() string {
	if q.focus != fFind && q.find.Value() == "" {
		return ""
	}
	line := styDim.Render("find ") + q.find.Value()
	if q.focus == fFind {
		line += styAccent.Render("▏")
	}
	if q.find.Value() != "" {
		line += styDim.Render(fmt.Sprintf("  %d of %d", len(q.visible), q.counts[q.filter]))
	}
	return line
}

// composer is the one line a job description is added through: what is staged
// on the left, the posting's link on the right. A paste files itself by what it
// is, so there is nothing here to walk between.
//
// The palette borrows the same line rather than taking a row of its own, with
// the commands that still match listed beside what is typed.
func (q *queueTab) composer(w int) string {
	caret, prompt := "", styDim.Render("› ")
	if q.focus == fJD || q.focus == fCmd {
		caret, prompt = styAccent.Render("▏"), styAccent.Render("› ")
	}
	if q.focus == fCmd {
		name, _, _ := strings.Cut(q.cmd.Value(), " ")
		var hits []string
		for _, c := range paletteCmds {
			if strings.HasPrefix(c, name) {
				hits = append(hits, c)
			}
		}
		list := styErr.Render("no such command")
		if len(hits) > 0 {
			list = styDim.Render(strings.Join(hits, " · "))
		}
		return truncate(prompt+styAccent.Render("/")+q.cmd.Value()+caret+"   "+list, w)
	}

	jd := q.jd.Value()
	if jd == "" && q.link == "" {
		return truncate(prompt+caret+styDim.Render("paste a job description or its link · / for a command"), w)
	}
	link := styDim.Render("no link")
	if q.link != "" {
		// The head is what survives the cut: the domain and the job id say
		// which posting this is, and everything after is what the site appends
		// for itself.
		_, bare, _ := strings.Cut(q.link, "://")
		link = styDim.Render("link ") + truncate(bare, max(8, w/3))
	}
	// The prompt, a gap before the link, and the caret's own column.
	room := w - 2 - lipgloss.Width(link) - 3
	text := styDim.Render(truncate("now paste the job description", room))
	if jd != "" {
		text = truncate(thousands(len(jd))+" chars — "+jd, room)
	}
	return truncate(prompt+spread(text+caret, link, w-2), w)
}

// thousands groups a character count, so a 12,000-character paste reads as one
// number rather than five digits to be counted off.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// listView renders the rows as a log grouped by day: a dated heading above each
// run of rows sharing one, filled from the BOTTOM so the newest rows sit on the
// composer and the gap a short list leaves opens above them.
//
// The window counts LINES, not rows, because a heading costs a line and how many
// headings a window holds depends on where it starts. Filling upward from a
// known end is what makes that answerable in one pass; see backfill.
//
// The indicator rows are reserved, not conditional: a list that grows past the
// window would otherwise shift every row up by one at the moment the arrow
// appears, which reads as the list jumping under the cursor.
//
// Scroll is derived here rather than nudged by the movement keys. There is one
// expression that decides which slice is visible, and it runs on every frame, so
// a cursor moved by a key and a cursor moved by a poll cannot disagree.
func (q *queueTab) listView(w int) string {
	n := len(q.visible)
	if n == 0 {
		// Bounded like every row below it: the Width() the pane is rendered at
		// wraps rather than cuts, and one wrapped line costs the composer a row.
		return styDim.Render(truncate(q.emptyText(), w))
	}
	budget := max(1, q.listWindow-2) // the two indicator rows
	// Below two lines a heading would cost the only row its line, and a dated
	// rule over nothing is worse than an undated row.
	headed := budget >= 2

	end := q.scroll
	if end < 1 || end > n {
		end = n
	}
	start := q.backfill(end, budget)
	// Hold the cursor inside the window.
	if q.cursor >= end {
		end = q.cursor + 1
		start = q.backfill(end, budget)
	}
	// Walked off the top. One turn of the loop per row moved, bounded by n.
	for q.cursor < start && end > q.cursor+1 {
		end--
		start = q.backfill(end, budget)
	}
	q.scroll = end

	cells := make([]rowCells, 0, end-start)
	for i := start; i < end; i++ {
		cells = append(cells, q.rowCells(describe(q.visible[i], q.snap), i == q.cursor))
	}

	lines := []string{indicator("↑", start)}
	for i, row := range layoutRows(cells, w, q.focus == fList) {
		if at := start + i; headed && (at == start || q.day(at) != q.day(at-1)) {
			// The topmost group shows its date even when the window cut into
			// the middle of it, so no visible row is ever undated.
			lines = append(lines, daySep(q.day(at), w))
		}
		lines = append(lines, row)
	}
	return strings.Join(append(lines, indicator("↓", n-end)), "\n")
}

func (q *queueTab) emptyText() string {
	switch {
	case q.find.Value() != "":
		return "Nothing matches — esc clears the filter."
	case q.filter != showAll:
		return "Nothing under " + filterNames[q.filter] + " — esc shows everything."
	}
	return "Nothing yet — paste a job description."
}

// backfill walks UP from end (exclusive) and returns the first row index whose
// group still fits in budget lines, headings counted.
//
// Upward is the direction this can be answered in one pass. Adding a row above
// one of the same day is free — the heading that row already carries just moves
// up to it — while a row from an earlier day brings its own. Downward, every row
// added can retroactively change whether the row above it needed a heading.
func (q *queueTab) backfill(end, budget int) int {
	start, lines := end, 0
	for start > 0 {
		cost := 1
		if lines == 0 || q.day(start) != q.day(start-1) {
			cost++ // the topmost group's date, or a new group above this one
		}
		if lines+cost > budget {
			break
		}
		lines += cost
		start--
	}
	if start == end && end > 0 {
		// Not even one row and its heading fit. Draw the row anyway and let the
		// pane's MaxHeight take what is over — an empty list under a queue with
		// rows in it reads as "nothing to do".
		start = end - 1
	}
	return start
}

// day is the calendar day row i is filed under, as a sortable key.
//
// A row the scan could not date has nothing on disk yet, which means it was
// queued moments ago: today is not a guess there, it is the answer.
func (q *queueTab) day(i int) string {
	t, ok := q.snap.days[q.visible[i]]
	if !ok || t.IsZero() {
		t = time.Now()
	}
	return state.DayKey(t)
}

// daySep is the dated rule that opens a day's run of rows.
func daySep(key string, w int) string {
	label := key // unreachable: the key came from Format with this same layout
	if t, err := time.Parse("2006-01-02", key); err == nil {
		label = dayLabel(t)
	}
	head := "── " + label + " "
	if n := w - lipgloss.Width(head); n > 0 {
		head += strings.Repeat("─", n)
	}
	return styDim.Render(truncate(head, w))
}

// dayLabel names a day the way you would say it out loud. The two most recent
// get words, because on a list you added to an hour ago that is what "when"
// means; everything older gets a date, and a date from another year gets its
// year with it.
func dayLabel(t time.Time) string {
	now := time.Now()
	switch state.DayKey(t) {
	case state.DayKey(now):
		return "today"
	case state.DayKey(now.AddDate(0, 0, -1)):
		return "yesterday"
	}
	if t.Year() == now.Year() {
		return fmt.Sprintf("%s %d %s", t.Format("Mon"), t.Day(), monthNames[int(t.Month())-1])
	}
	return fmt.Sprintf("%d %s %d", t.Day(), monthNames[int(t.Month())-1], t.Year())
}

func indicator(arrow string, n int) string {
	if n <= 0 {
		return " "
	}
	return styDim.Render(fmt.Sprintf("%s %d more", arrow, n))
}

// rowCells is one row broken into its columns, unpadded. Splitting the render
// from the layout is what lets the list align: the widths cannot be known until
// every visible row has been built.
type rowCells struct {
	marker, mark, label, score, note string
	focused                          bool
}

func (q *queueTab) rowCells(info rowInfo, focused bool) rowCells {
	c := rowCells{
		marker: info.marker(), mark: info.mark(), label: info.Label,
		score: info.scoreText(), note: info.note(), focused: focused,
	}
	// The glyph spins only while a run actually holds the lock. Without that
	// test it animates on rows nobody is working on — a batch left paused, a
	// Phase 3 that never ran — which is the one thing a spinner must not say.
	//
	// ponytail: every open row spins, not only the one stage in flight. Which
	// offer that is lives in the checkpoints, and the snapshot deliberately does
	// not read them while a run is active. In the case that matters — a run
	// working the rows it started — they are the same set.
	if info.inFlight() && q.snap.running {
		c.marker = styAccent.Render(spinnerFrames[q.frame%len(spinnerFrames)])
	}
	if info.Applied {
		c.mark = styAccent.Render(c.mark)
	} else {
		c.mark = styDim.Render(c.mark)
	}
	return c
}

// minLabelW is where a company name stops being identifiable. Below this the
// row is a truncation with some numbers after it, and the numbers are not what
// anyone is looking for.
const minLabelW = 30

// maxLabelW is where a label stops needing more room. Without it a wide
// terminal stretches the label column to the far edge and the score ends up a
// hundred columns from the company it belongs to. A constant rather than the
// widest label on screen, so the columns hold still while the list scrolls.
const maxLabelW = 64

// layoutRows pads the cells into columns.
//
// The score and the note are measured across the whole window and every row
// padded to the widest, so each lands in the same place on every line. Ragged
// fields are the whole of what makes twenty rows read as noise: the eye has to
// re-find the score on each one instead of running down a column.
//
// Widths come from the rows on screen rather than constants, so a column
// nothing uses takes no space at all. When the label would fall under
// minLabelW the note goes: the marker and the mark already say it in a glyph.
//
// live is whether the list has the keyboard. The cursor's row keeps its bar
// either way, dimmed while something else is being typed into.
func layoutRows(cells []rowCells, w int, live bool) []string {
	widest := func(get func(rowCells) string) int {
		n := 0
		for _, c := range cells {
			n = max(n, lipgloss.Width(get(c)))
		}
		return n
	}
	// A column nothing uses costs nothing: its gap goes with it.
	gap := func(n int) int {
		if n == 0 {
			return 0
		}
		return n + 2
	}

	scoreW := widest(func(c rowCells) string { return c.score })
	noteW := widest(func(c rowCells) string { return c.note })
	// Five columns lead the label: the cursor bar, the marker, the two-column
	// mark and a space.
	label := func(noteW int) int { return w - 5 - gap(scoreW) - gap(noteW) }
	if label(noteW) < minLabelW {
		noteW = 0
	}
	labelW := min(maxLabelW, max(12, label(noteW)))

	out := make([]string, 0, len(cells))
	for _, c := range cells {
		text := labelText(c.label, labelW)
		if c.focused && live {
			text = styRowOn.Render(truncate(c.label, labelW))
		}
		row := rowBar(c.focused, live) + c.marker + c.mark + " " + pad(text, labelW)
		if scoreW > 0 {
			row += "  " + lpad(c.score, scoreW)
		}
		if noteW > 0 {
			row += "  " + c.note
		}
		out = append(out, strings.TrimRight(row, " "))
	}
	return out
}

// labelText truncates to the column and dims the role.
//
// "Company — Role" is one string doing two jobs. The company is what a reader
// scans for and the role is context, so the role is dimmed and the eye lands on
// the left of each line instead of reading all of it. Truncation happens on the
// RAW text and the pieces are styled after, because a style sequence measured as
// characters blows the column apart.
func labelText(raw string, w int) string {
	t := truncate(raw, w)
	if i := strings.Index(t, " — "); i > 0 {
		return t[:i] + styDim.Render(t[i:])
	}
	return t
}

func (q *queueTab) Title() string  { return "queue" }
func (q *queueTab) Badge() int     { return 0 }
func (q *queueTab) setFrame(n int) { q.frame = n }
