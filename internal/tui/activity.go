package tui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// The two heat-map ramps, one per series, each four steps from barely-lit to
// bright. Nothing in bubbles draws a heat map, so this stays hand-rolled — it is
// the one widget in the app that is genuinely custom.
//
// Both are the app's own warm family rather than the contribution-graph greens
// they replaced: yellow runs up to the gold accent the tab bar and the actions
// already use, orange up to the warn colour. Hue tells you which series you are
// looking at, brightness tells you how much — so the series toggle now reads at
// a glance instead of only from the "> scans" marker under the grid.
var (
	yellows = []color.Color{
		lipgloss.Color("#4a3a00"),
		lipgloss.Color("#8a6d00"),
		lipgloss.Color("#d4af37"),
		lipgloss.Color("#ffe766"),
	}
	oranges = []color.Color{
		lipgloss.Color("#4a2200"),
		lipgloss.Color("#a35200"),
		lipgloss.Color("#ff8700"),
		lipgloss.Color("#ffc27a"),
	}
)

var monthNames = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

type activityTab struct {
	l     paths.Layout
	cache *state.Cache
	keys  activityKeys
	snap  snapshot
	goals config.Goals

	showApps bool // false = scans
	at       time.Time

	width, height int
}

func newActivityTab(l paths.Layout, c *state.Cache) *activityTab {
	return &activityTab{l: l, cache: c, keys: newActivityKeys(), at: time.Now(), goals: config.DefaultGoals}
}

func (a *activityTab) Title() string          { return "activity" }
func (a *activityTab) Badge() int             { return 0 }
func (a *activityTab) setSize(w, h int)       { a.width, a.height = w, h }
func (a *activityTab) setSnapshot(s snapshot) { a.snap = s }

// setFrame is a no-op: nothing on this tab steps per frame.
func (a *activityTab) setFrame(int) {}

func (a *activityTab) buckets() state.Buckets {
	act := a.cache.Activity(a.l.Evals(), a.l.Applied())
	if a.showApps {
		return act.Apps
	}
	return act.Scans
}

// Update takes only the year and series keys; everything else, arrows included,
// is left to the root so they switch tabs.
func (a *activityTab) Update(m tea.Msg) (bool, tea.Cmd) {
	k, ok := m.(tea.KeyPressMsg)
	if !ok {
		return false, nil
	}
	switch {
	case key.Matches(k, a.keys.Toggle):
		a.showApps = !a.showApps
	case key.Matches(k, a.keys.Prev):
		a.at = a.at.AddDate(-1, 0, 0)
	case key.Matches(k, a.keys.Next):
		a.at = a.at.AddDate(1, 0, 0)
	default:
		return false, nil
	}
	return true, nil
}

func (a *activityTab) ShortHelp() []key.Binding {
	return []key.Binding{a.keys.Prev, a.keys.Next, a.keys.Toggle}
}

func (a *activityTab) FullHelp() [][]key.Binding { return [][]key.Binding{a.ShortHelp()} }

// View is the year, then what it adds up to, then goals and lifetime. When the
// height runs short the lower parts go first: lifetime, goals, the period line.
func (a *activityTab) View() string {
	b := a.buckets()
	sel := func(label string, on bool) string {
		if on {
			return styAccent.Render(label)
		}
		return styDim.Render(label)
	}
	top := []string{
		styHeading.Render(fmt.Sprintf("‹ %d ›", a.at.Year())) + "  " +
			sel("scans", !a.showApps) + styDim.Render(" · ") + sel("applications", a.showApps),
	}
	top = append(top, strings.Split(a.heatmap(b, a.width), "\n")...)
	period := slices.Concat(top, []string{"", a.periodLine(b)})

	act := a.cache.Activity(a.l.Evals(), a.l.Applied())
	goals := a.goalsBlock(act)
	life := a.lifetimeBlock(act)
	side := slices.Concat(period, []string{""})
	var both []string
	if a.width >= 64 {
		both = strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, goals, "      ", life), "\n")
	} else {
		both = strings.Split(goals+"\n\n"+life, "\n")
	}
	lines := top
	for _, c := range [][]string{
		slices.Concat(side, both),
		slices.Concat(side, strings.Split(goals, "\n")),
		period,
	} {
		if len(c) <= a.height {
			lines = c
			break
		}
	}
	lines = lines[:min(len(lines), max(a.height, 0))]
	for i, l := range lines {
		lines[i] = truncate(l, a.width)
	}
	return strings.Join(lines, "\n")
}

// periodLine is the year on screen: its total, its busiest day, and how many
// days saw any work — days worked, because 156 over eight days and over
// thirty-one are different years.
func (a *activityTab) periodLine(b state.Buckets) string {
	prefix := a.at.Format("2006-")
	total := b.SumPrefix(prefix)
	if total == 0 {
		return styDim.Render("—")
	}
	active := 0
	for k, v := range b.Days {
		if v > 0 && strings.HasPrefix(k, prefix) {
			active++
		}
	}
	busiest := "—"
	if k, v := b.Best(prefix); k != "" {
		if t, err := time.Parse("2006-01-02", k); err == nil {
			busiest = fmt.Sprintf("%d %s (%d)", t.Day(), monthNames[int(t.Month())-1], v)
		}
	}
	dot := styDim.Render(" · ")
	return styDim.Render(fmt.Sprintf("%d: ", a.at.Year())) + fmt.Sprint(total) + dot +
		styDim.Render("busiest day: ") + styAccent.Render(busiest) + dot +
		styDim.Render("active days: ") + fmt.Sprint(active)
}

func (a *activityTab) goalsBlock(act state.Activity) string {
	now := time.Now()
	today := state.DayKey(now)
	goal := func(label string, n, target int) string {
		l := pad(styDim.Render(label), 15)
		if target <= 0 {
			return l + lpad(fmt.Sprint(n), 6)
		}
		return l + lpad(fmt.Sprintf("%d/%d", n, target), 6) + " " + bar(n, target, 12)
	}
	return strings.Join([]string{
		styHeading.Render("Goals"),
		goal("scans today", act.Scans.Days[today], a.goals.DailyScans),
		goal("apps today", act.Apps.Days[today], a.goals.DailyApplied),
		goal("apps this week", weekTotal(act.Apps, now), a.goals.WeeklyApplied),
		pad(styDim.Render("streak"), 15) + lpad(fmt.Sprintf("%dd", act.Scans.Streak(now)), 6),
	}, "\n")
}

func (a *activityTab) lifetimeBlock(act state.Activity) string {
	s := a.snap.stats
	row := func(label, v string) string { return pad(styDim.Render(label), 13) + v }
	applied := fmt.Sprint(act.Apps.Total())
	if n := act.Scans.Total(); n > 0 {
		applied += fmt.Sprintf(" · %d%% of scans", act.Apps.Total()*100/n)
	}
	return strings.Join([]string{
		styHeading.Render("Lifetime"),
		row("evaluated", fmt.Sprint(s.Completed)),
		row("CVs made", fmt.Sprintf("%d (%s)", s.CV, ratePct(s))),
		row("avg score", dashOr(a.snap.avgOK, fmt.Sprintf("%.1f", a.snap.avg))),
		row("gated at P1", fmt.Sprint(s.Gated)),
		row("applied", applied),
	}, "\n")
}

func mondayOf(t time.Time) time.Time {
	off := (int(t.Weekday()) + 6) % 7 // Go's week starts Sunday; the grid's starts Monday
	return time.Date(t.Year(), t.Month(), t.Day()-off, 0, 0, 0, 0, t.Location())
}

// shade bands a count against the busiest cell on screen, in the ramp belonging
// to the series being drawn.
func (a *activityTab) shade(count, max int) color.Color {
	if max <= 0 || count <= 0 {
		return lipgloss.Color("236")
	}
	ramp := yellows
	if a.showApps {
		ramp = oranges
	}
	i := (count * len(ramp)) / (max + 1)
	if i >= len(ramp) {
		i = len(ramp) - 1
	}
	return ramp[i]
}

const gutter = 4 // weekday labels down the left

func (a *activityTab) heatmap(b state.Buckets, w int) string {
	year := a.at.Year()
	first := time.Date(year, 1, 1, 0, 0, 0, 0, a.at.Location())
	last := time.Date(year, 12, 31, 0, 0, 0, 0, a.at.Location())

	var cols []time.Time
	for d := mondayOf(first); !d.After(last); d = d.AddDate(0, 0, 7) {
		cols = append(cols, d)
	}
	cellW := min(3, max(1, (w-gutter)/len(cols)))

	// A year is ~53 weeks, so below about 57 columns even a one-cell week does
	// not fit. Drop the oldest weeks rather than overflow: the recent end is the
	// part anyone is looking at.
	if fits := (w - gutter) / cellW; fits > 0 && len(cols) > fits {
		cols = cols[len(cols)-fits:]
	}

	max := 0
	for _, c := range cols {
		for r := 0; r < 7; r++ {
			if d := c.AddDate(0, 0, r); d.Year() == year && b.Days[state.DayKey(d)] > max {
				max = b.Days[state.DayKey(d)]
			}
		}
	}

	weekdays := []string{"Mon", "", "Wed", "", "Fri", "", ""}
	var out strings.Builder
	for r := 0; r < 7; r++ {
		out.WriteString(styDim.Render(pad(weekdays[r], gutter)))
		for _, c := range cols {
			d := c.AddDate(0, 0, r)
			if d.Year() != year {
				out.WriteString(strings.Repeat(" ", cellW))
				continue
			}
			out.WriteString(lipgloss.NewStyle().Background(a.shade(b.Days[state.DayKey(d)], max)).Render(strings.Repeat(" ", cellW)))
		}
		out.WriteByte('\n')
	}
	out.WriteString(a.axis(cols, cellW, w))
	return out.String()
}

// axis labels the columns with month names. A week belongs to the month of its
// Thursday — the majority of its days — so an edge week does not steal a label
// from its neighbour.
func (a *activityTab) axis(cols []time.Time, cellW, w int) string {
	line := []rune(strings.Repeat(" ", len(cols)*cellW))
	// next is where the previous label ended. A month name is three characters
	// and a week can be one cell, so without this the labels overwrite each
	// other and September plus October render as "SeOct".
	next := 0
	for ci, c := range cols {
		th := c.AddDate(0, 0, 3)
		if th.Year() != a.at.Year() {
			continue // edge weeks belong to the neighbouring year: no label
		}
		if x := ci * cellW; x >= next && (ci == 0 || th.Month() != cols[ci-1].AddDate(0, 0, 3).Month()) {
			s := monthNames[int(th.Month())-1]
			for i, r := range s {
				if x+i < len(line) {
					line[x+i] = r
				}
			}
			next = x + len(s) + 1
		}
	}
	return styDim.Render(strings.Repeat(" ", gutter) + truncate(string(line), w-gutter))
}

// weekTotal sums a bucket from Monday to today. SumPrefix cannot answer this —
// its keys are calendar prefixes, and a week straddles two months four times a
// year.
func weekTotal(b state.Buckets, now time.Time) int {
	n := 0
	for d := mondayOf(now); !d.After(now); d = d.AddDate(0, 0, 1) {
		n += b.Days[state.DayKey(d)]
	}
	return n
}

// bar draws n against target as a filled rule, banded the way the score column
// is: green once the target is met, gold from halfway, dim while it is still
// mostly ahead.
//
// A count above zero always lights at least one cell. Rounding one scan out of
// ten down to an empty bar reads as "nothing yet", which is the opposite of the
// thing worth encouraging.
func bar(n, target, w int) string {
	if target <= 0 || w <= 0 {
		return ""
	}
	filled := min(w, n*w/target)
	if n > 0 && filled == 0 {
		filled = 1
	}
	sty := styDim
	switch {
	case n >= target:
		sty = styOK
	case n*2 >= target:
		sty = styAccent
	}
	return sty.Render(strings.Repeat("▓", filled)) +
		styDim.Render(strings.Repeat("░", w-filled))
}

func dashOr(ok bool, s string) string {
	if ok {
		return s
	}
	return "—"
}

func ratePct(s state.Stats) string {
	r, ok := s.Rate()
	if !ok {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", r*100)
}
