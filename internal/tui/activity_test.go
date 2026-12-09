package tui

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// newDatedActivity builds a tab over a tree of eval artifacts stamped at the
// given times — the mtimes Activity reads as scan dates.
func newDatedActivity(t *testing.T, at time.Time, when ...time.Time) *activityTab {
	t.Helper()
	home := t.TempDir()
	l := paths.Layout{Home: home, Code: home}
	evals := l.Evals()
	if err := os.MkdirAll(evals, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, w := range when {
		p := filepath.Join(evals, fmt.Sprintf("%d.json", i+1))
		if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, w, w); err != nil {
			t.Fatal(err)
		}
	}
	a := newActivityTab(l, state.NewCache())
	a.setSize(100, 24)
	a.at = at
	return a
}

// The period line reports the year on screen, not today.
func TestThePeriodLineFollowsTheYear(t *testing.T) {
	y25 := time.Date(2025, 7, 15, 10, 0, 0, 0, time.Local)
	y26 := time.Date(2026, 8, 11, 10, 0, 0, 0, time.Local)
	a := newDatedActivity(t, y26, y25, y25, y26, y26, y26)

	if out := stripANSI(a.periodLine(a.buckets())); !strings.Contains(out, "2026: 3 · busiest day: 11 Aug (3) · active days: 1") {
		t.Errorf("2026 reported wrong: %q", out)
	}
	a.Update(keyMsg("<"))
	if out := stripANSI(a.periodLine(a.buckets())); !strings.Contains(out, "2025: 2") {
		t.Errorf("stepping back did not move the total: %q", out)
	}
	a.at = a.at.AddDate(-5, 0, 0)
	if out := stripANSI(a.periodLine(a.buckets())); out != "—" {
		t.Errorf("empty year = %q, want a dash", out)
	}
}

// j and k mean down and up in the other two tabs. Here they used to switch the
// series, so the same key moved a cursor in two places and changed the data in
// a third.
func TestTheSeriesToggleIsOffJK(t *testing.T) {
	a := newDatedActivity(t, time.Now())

	for _, k := range []string{"j", "k"} {
		before := a.showApps
		a.Update(keyMsg(k))
		if a.showApps != before {
			t.Errorf("%q still toggles the series", k)
		}
	}
	if a.Update(keyMsg("tab")); !a.showApps {
		t.Error("tab does not toggle the series")
	}
}

// Everything but the year and series keys is the root's: arrows switch tabs.
func TestOnlyYearAndSeriesKeysAreTaken(t *testing.T) {
	a := newDatedActivity(t, time.Now())
	for _, k := range []string{"left", "right", "up", "down", "enter", "o", "y", "m", "d"} {
		if handled, _ := a.Update(keyMsg(k)); handled {
			t.Errorf("%q was handled, want it left to the root", k)
		}
	}
}

func TestAngleKeysStepTheYear(t *testing.T) {
	a := newDatedActivity(t, time.Date(2026, 6, 1, 0, 0, 0, 0, time.Local))
	for _, c := range []struct {
		k    string
		want int
	}{{"<", 2025}, {",", 2024}, {">", 2025}, {".", 2026}} {
		a.Update(keyMsg(c.k))
		if a.at.Year() != c.want {
			t.Errorf("%q: year %d, want %d", c.k, a.at.Year(), c.want)
		}
	}
}

func TestGoalsShowTheConfiguredTargets(t *testing.T) {
	now := time.Now()
	a := newDatedActivity(t, now, now, now)
	a.goals = config.Goals{DailyScans: 7, DailyApplied: 0, WeeklyApplied: 3}
	out := stripANSI(a.goalsBlock(a.cache.Activity(a.l.Evals(), a.l.Applied())))
	for _, want := range []string{"2/7", "0/3"} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "apps today") && strings.ContainsAny(l, "/▓░") {
			t.Errorf("target 0 still draws a target or bar: %q", l)
		}
	}
}

func TestViewStaysInsideItsBox(t *testing.T) {
	a := newDatedActivity(t, time.Now(), time.Now())
	for _, sz := range [][2]int{{150, 38}, {80, 20}, {40, 10}, {20, 5}} {
		a.setSize(sz[0], sz[1])
		lines := strings.Split(a.View(), "\n")
		if len(lines) > sz[1] {
			t.Errorf("%dx%d: %d lines", sz[0], sz[1], len(lines))
		}
		for _, l := range lines {
			if w := lipgloss.Width(l); w > sz[0] {
				t.Errorf("%dx%d: line %d wide", sz[0], sz[1], w)
			}
		}
	}
}

// Each series draws in its own ramp: scans yellow, applications orange.
//
// Hue carries which series is on screen and brightness carries how much, so the
// toggle reads from the grid itself rather than only from the selector above it.
func TestEachSeriesHasItsOwnRamp(t *testing.T) {
	a := newDatedActivity(t, time.Now())

	// Against a busiest cell of 7, these four counts land one on each step.
	steps := []int{1, 2, 4, 7}
	walk := func(ramp []color.Color, name string) {
		for i, n := range steps {
			if got := a.shade(n, 7); got != ramp[i] {
				t.Errorf("%s: %d of 7 drew %v, want step %d (%v)", name, n, got, i, ramp[i])
			}
		}
	}
	walk(yellows, "scans")
	a.showApps = true
	walk(oranges, "applications")

	// An empty day is neither ramp: it stays the neutral ground both sit on.
	a.showApps = false
	if got, want := a.shade(0, 7), lipgloss.Color("236"); got != want {
		t.Errorf("an empty cell drew %v, want the neutral ground %v", got, want)
	}
}
