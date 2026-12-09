package tui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

type rowKind int

const (
	kindPending rowKind = iota
	kindRunning
	kindDone
	kindGated
	kindFailed
)

// rowInfo is everything the list needs about one offer, derived fresh from the
// snapshot on every render.
//
// Deriving it per render rather than caching it means a poll that changes a
// row's kind cannot leave a key acting on what the row used to be.
type rowInfo struct {
	ID       int
	Label    string
	Kind     rowKind
	Score    float64
	HasScore bool
	P1Score  float64
	HasP1    bool
	Report   string
	Link     string
	Applied  bool
	Skipped  bool
	Recent   bool // queued within the last 48 hours (BestWindow)
	// AppliedAt is when the applied mark was set, for the note on the row.
	AppliedAt time.Time
	Phase     string // the phase a failed row died in
	// CanRetry is false for a posting that expired or is blocked: the runner
	// refuses those, so a retry would be a key that cannot work.
	CanRetry bool
	HasCV    bool // Phase 3 finished: there is a folder in output/
	NoCV     bool // evaluated, but the score did not earn a CV
	// AwaitingCV is an eval with no Phase 3 behind it at all — neither a CV nor
	// a decision not to make one.
	AwaitingCV bool
}

func describe(id int, s snapshot) rowInfo {
	r := s.rows[id]
	info := rowInfo{ID: id, Label: s.labels[id], Report: r.ReportNum}
	if v, ok := s.scores[id]; ok {
		info.Score, info.HasScore = v, true
	}
	if info.Label == "" {
		info.Label = "#" + strconv.Itoa(id)
	}
	if v, ok := r.Score(); ok {
		info.P1Score, info.HasP1 = v, true
	}
	if link, ok := s.offers[id].Link(); ok {
		info.Link = link
	}
	info.AppliedAt, info.Applied = s.applied[id]
	_, info.Skipped = s.skipped[id]
	// Undated means queued moments ago, as in queueTab.day.
	t, dated := s.days[id]
	info.Recent = !dated || t.IsZero() || time.Since(t) < BestWindow

	switch {
	case state.FailedPhase(r) != "":
		info.Kind = kindFailed
		info.Phase = state.FailedPhase(r)
		info.CanRetry = r.P1Status != state.P1Unavailable

	case state.Gated(r):
		// Declining answers the question, so the row retires: it keeps its
		// score but stops asking.
		if _, declined := s.declined[id]; declined {
			info.Kind = kindDone
			break
		}
		info.Kind = kindGated

	case r.P3Status == state.P3Completed:
		info.Kind = kindDone
		info.HasCV = true

	// An evaluated row is done on exactly the terms state.Lifetime counts as
	// completed. Skipped with an eval behind it means the score did not clear
	// the auto-PDF gate: the row is finished, not unfinished, and scoreText
	// says on what terms.
	case r.P2Status == state.P2Evaled && r.P3Status == state.P3Skipped:
		info.Kind = kindDone
		info.NoCV = true

	// Evaluated, with no Phase 3 behind it: neither a CV nor a decision not to
	// make one.
	//
	// Never "running". A runner holding the lock works the queue, and these rows
	// are not in it, so reading the lock as "this row is moving" lit abandoned
	// rows up as in-flight while the run was busy with something else.
	case r.P2Status == state.P2Evaled:
		info.Kind = kindPending
		info.AwaitingCV = true

	case r.P1Status == state.P1Scored, r.P2Status == state.P2Evaluating:
		info.Kind = kindRunning

	default:
		info.Kind = kindPending
	}
	return info
}

// inFlight reports that the pipeline has this row OPEN: started and not
// finished. Scored with no eval, mid-evaluation, or evaluated with no Phase 3
// verdict behind it.
//
// Whether that means "being worked on" or "stopped half way" is not something
// the row can know — it depends on whether a run holds the lock — so the two
// are told apart where that is known, at the render.
func (r rowInfo) inFlight() bool { return r.Kind == kindRunning || r.AwaitingCV }

// marker is the one glyph that says where the offer stands, coloured.
//
// It replaced a status column that spelled out "running", "pending" and "no CV"
// in words. The words cost every row in the window the width of the longest of
// them, to repeat what this column and the score already say: a bare score is a
// finished offer, "P2 2.9" is one the Phase 3 gate turned back, no score at all
// is one nothing has touched. What the words did carry that a tick could not is
// motion, and a tick cannot show motion — so the render swaps in a spinner while
// a run actually holds the lock, and this stays the still frame of it.
func (r rowInfo) marker() string {
	switch {
	case r.Kind == kindFailed:
		return styErr.Render("✗")
	case r.Kind == kindGated:
		// A question: y evaluates it anyway, n dismisses it.
		return styAccent.Render("?")
	case r.Kind == kindDone && !r.HasCV:
		// Finished, and deliberately without a CV: the score did not earn one,
		// or the gate was dismissed. Dim rather than a glyph of its own: the row
		// is done, and the score column says on what terms.
		return styDim.Render("✓")
	case r.Kind == kindDone:
		return styOK.Render("✓")
	case r.inFlight():
		// Open, with nothing moving it — a paused run, a killed one, or a Phase
		// 3 that never ran. Warn rather than error: nothing failed, but nothing
		// will pick it up either, and r is what it wants.
		return styWarn.Render("!")
	}
	// Queued, untouched. It has a turn coming and needs nothing from anybody.
	return styDim.Render("·")
}

// mark is the triage note, in its own reserved column beside the marker.
//
// A property of the row, not an outcome of the run — which is why it sits
// alongside the glyph instead of replacing it. Overwriting it lost the outcome:
// an applied offer that had produced a CV rendered identically to an applied one
// that had failed. The column is reserved when unmarked so every label starts at
// the same offset either way.
func (r rowInfo) mark() string {
	switch {
	case r.Applied:
		return " >"
	case r.Skipped:
		return " -"
	}
	return "  "
}

// scoreText is the number the row is judged on, and the one column a reader
// scans first.
//
// A bare number is a score that went all the way. A prefix names the phase that
// produced it AND stopped there: "P1 2.0" is a pre-score the Phase 2 gate turned
// back, "P2 2.8" an eval the Phase 3 threshold turned back. Both are banded in
// the same colours as every other number in the list, so the column still reads
// as one column.
//
// The prefix replaced a "below threshold" status column, which spent seventeen
// columns of every row in the window — the widths are measured across the window,
// so one skipped row narrowed twenty labels — to say what the score already says
// once you know which phase it came from. A row with no score at all shows
// nothing rather than a placeholder, because "not yet" is not a score.
func (r rowInfo) scoreText() string {
	switch {
	case r.HasScore:
		s := scoreStyle(r.Score).Render(fmt.Sprintf("%.1f", r.Score))
		if r.NoCV {
			return styDim.Render("P2 ") + s
		}
		return s
	case r.HasP1:
		return styDim.Render("P1 ") + scoreStyle(r.P1Score).Render(fmt.Sprintf("%.1f", r.P1Score))
	}
	return ""
}

// note is the few words a row says about itself at the right-hand edge, and
// most rows say nothing: a finished offer is a tick and a score.
//
// It is what is left of the inline actions. A row used to end "tailor | link"
// whatever it was, the same two words on twenty lines; what a row is asking for
// or what was decided about it is the part worth a column.
func (r rowInfo) note() string {
	switch {
	case r.Kind == kindFailed:
		return styErr.Render("failed in " + r.Phase)
	case r.Kind == kindGated:
		return styAccent.Render("gated")
	case r.Applied:
		return styDim.Render(fmt.Sprintf("applied %d %s", r.AppliedAt.Day(), monthNames[int(r.AppliedAt.Month())-1]))
	case r.Skipped:
		return styDim.Render("skipped")
	case r.AwaitingCV:
		return styWarn.Render("no CV yet")
	}
	return ""
}
