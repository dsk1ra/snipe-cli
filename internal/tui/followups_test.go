package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// newFollowupsForTest seeds one Applied row per company, all old enough to be
// due, and loads the tab. SNIPE_TRACKER is cleared so the file under test is
// the one in the temp dir.
func newFollowupsForTest(t *testing.T, companies ...string) (*followupsTab, paths.Layout) {
	t.Helper()
	t.Setenv("SNIPE_TRACKER", "")
	l := paths.Layout{Home: t.TempDir(), Code: t.TempDir()}
	if err := os.MkdirAll(l.Data(), 0o755); err != nil {
		t.Fatal(err)
	}
	date := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	var b strings.Builder
	b.WriteString("# Applications\n\n| # | Date | Company | Role | Score | Status | PDF | Report | Notes |\n|---|---|---|---|---|---|---|---|---|\n")
	for i, c := range companies {
		fmt.Fprintf(&b, "| %d | %s | %s | Backend Engineer | 4.0/5 | Applied | ✅ | [%03d](reports/%03d.md) | |\n", i+1, date, c, i+1, i+1)
	}
	if err := os.WriteFile(l.Tracker(), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newFollowupsTab(l, state.NewCache())
	f.setSize(80, 20)
	f.setSnapshot(snapshot{})
	if len(f.due) != len(companies) {
		t.Fatalf("%d due entries, want %d", len(f.due), len(companies))
	}
	return f, l
}

func TestFollowupsEnterNeverWrites(t *testing.T) {
	f, l := newFollowupsForTest(t, "Acme", "Globex")
	if handled, _ := f.Update(keyMsg("enter")); !handled {
		t.Error("enter was not consumed")
	}
	if _, err := os.Stat(l.Followups()); !os.IsNotExist(err) {
		t.Errorf("enter touched the follow-ups file (stat err %v)", err)
	}
}

func TestFollowupsNudgeWithoutEnteringTheList(t *testing.T) {
	f, l := newFollowupsForTest(t, "Acme", "Globex")
	if handled, _ := f.Update(keyMsg("n")); !handled {
		t.Fatal("n was not consumed")
	}
	b, err := os.ReadFile(l.Followups())
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "via TUI"); n != 1 {
		t.Errorf("%d follow-up rows appended, want 1", n)
	}
}

func TestFollowupsCursorMoves(t *testing.T) {
	f, _ := newFollowupsForTest(t, "Acme", "Globex")
	if h, _ := f.Update(keyMsg("down")); !h || f.idx != 1 {
		t.Errorf("down: handled %v idx %d, want true 1", h, f.idx)
	}
	if h, _ := f.Update(keyMsg("up")); !h || f.idx != 0 {
		t.Errorf("up: handled %v idx %d, want true 0", h, f.idx)
	}
	if h, _ := f.Update(keyMsg("up")); !h || f.idx != 0 {
		t.Errorf("up at the top: handled %v idx %d, want true 0", h, f.idx)
	}
}

func TestFollowupsEmptyConsumesNothing(t *testing.T) {
	f, _ := newFollowupsForTest(t)
	for _, k := range []string{"down", "enter", "n"} {
		if h, _ := f.Update(keyMsg(k)); h {
			t.Errorf("%s consumed with no entries", k)
		}
	}
}

func TestFollowupsColumnsLineUp(t *testing.T) {
	f, _ := newFollowupsForTest(t, "Acme", "Globex Corporation", "Initech")
	col, rows := -1, 0
	for _, ln := range strings.Split(stripANSI(f.View()), "\n") {
		i := strings.Index(ln, "applied")
		if i < 0 {
			continue
		}
		rows++
		if w := lipgloss.Width(ln[:i]); col >= 0 && w != col {
			t.Fatalf("status starts at column %d, earlier row at %d:\n%s", w, col, stripANSI(f.View()))
		} else {
			col = w
		}
	}
	if rows != 3 {
		t.Fatalf("%d rows with a status, want 3:\n%s", rows, stripANSI(f.View()))
	}
}

func TestFollowupsUnknownCompanyShowsRoleAlone(t *testing.T) {
	f, _ := newFollowupsForTest(t, "unknown")
	v := stripANSI(f.View())
	if strings.Contains(v, "unknown") || !strings.Contains(v, "Backend Engineer") {
		t.Errorf("want the role alone:\n%s", v)
	}
}

func TestFollowupsViewFits(t *testing.T) {
	f, _ := newFollowupsForTest(t, "Acme", "Globex Corporation International", "Initech", "Hooli", "Umbrella", "Stark", "Wayne", "Wonka")
	f.Update(keyMsg("n"))
	for _, sz := range [][2]int{{80, 20}, {40, 8}} {
		f.setSize(sz[0], sz[1])
		lines := strings.Split(strings.TrimRight(stripANSI(f.View()), "\n"), "\n")
		if len(lines) > sz[1] {
			t.Errorf("%dx%d: %d lines", sz[0], sz[1], len(lines))
		}
		for _, ln := range lines {
			if w := lipgloss.Width(ln); w > sz[0] {
				t.Errorf("%dx%d: line is %d wide: %q", sz[0], sz[1], w, ln)
			}
		}
	}
}
