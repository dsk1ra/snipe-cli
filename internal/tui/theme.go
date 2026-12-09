package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Eight colours, each with one job. Everything is drawn on the terminal's own
// background, so nothing here assumes a dark theme or a light one.
var (
	colDim     = lipgloss.Color("240")
	colFaint   = lipgloss.Color("243")
	colAccent  = lipgloss.Color("#d4af37")
	colErr     = lipgloss.Color("#d70000")
	colWarn    = lipgloss.Color("#ff8700")
	colOK      = lipgloss.Color("2")
	colYellow  = lipgloss.Color("3")
	colHeading = lipgloss.Color("7")
)

var (
	styDim     = lipgloss.NewStyle().Foreground(colDim)
	styFaint   = lipgloss.NewStyle().Foreground(colFaint)
	styAccent  = lipgloss.NewStyle().Foreground(colAccent)
	styErr     = lipgloss.NewStyle().Foreground(colErr)
	styWarn    = lipgloss.NewStyle().Foreground(colWarn)
	styOK      = lipgloss.NewStyle().Foreground(colOK)
	styHeading = lipgloss.NewStyle().Foreground(colHeading).Bold(true)
	styTabOn   = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styTabOff  = lipgloss.NewStyle().Foreground(colDim)
	// styRowOn is the label of the row under the cursor. Bold rather than
	// reverse video: the bar beside it says where the cursor is, and a slab of
	// inverted text was the loudest thing on a page whose point is the scores.
	styRowOn = lipgloss.NewStyle().Bold(true)
)

// rowBar is the cursor, in the first column of every list. Gold while the list
// has the keyboard, dim while something else is being typed into, so the place
// is kept without claiming to be where the keys go.
func rowBar(focused, live bool) string {
	switch {
	case !focused:
		return " "
	case live:
		return styAccent.Render("▌")
	}
	return styDim.Render("▌")
}

// spread lays a label and a value on one line of width w, pushed to the edges.
// It is the shape every stats row takes, and it degrades to a single space when
// the pane is too narrow to hold both.
func spread(left, right string, w int) string {
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

// scoreStyle bands a 0–5 score the same way the eval report does, so "how close
// was it" reads identically wherever it appears.
func scoreStyle(s float64) lipgloss.Style {
	switch {
	case s < 2:
		return lipgloss.NewStyle().Foreground(colErr)
	case s < 3:
		return lipgloss.NewStyle().Foreground(colWarn)
	case s < 4:
		return lipgloss.NewStyle().Foreground(colYellow)
	default:
		return lipgloss.NewStyle().Foreground(colOK)
	}
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// truncate cuts to w display columns, marking the cut with an ellipsis. Width
// is counted in grapheme clusters, so a CJK title or an emoji costs what it
// actually renders, and an escape sequence costs nothing.
//
// ansi.Truncate rather than a loop that drops one rune and re-measures the
// whole string: that was O(n²), and every frame ran it over the WHOLE pasted
// job description to show its first 90 columns. An 8 KB paste cost 780 ms a
// frame, which is what made a paste feel like it landed a second late — the
// render was still drawing the previous one. It is also correct where the loop
// was not: cutting runes can land inside an escape sequence.
func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

// pad and lpad set a cell to w display columns. Measured with lipgloss.Width, so
// a styled string costs what it renders rather than what it contains.
func pad(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

func lpad(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return strings.Repeat(" ", n) + s
	}
	return s
}
