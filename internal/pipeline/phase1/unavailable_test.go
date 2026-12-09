package phase1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// An expired posting ends the offer. Its checkpoint must go with it, or the
// fetch's in-flight mark is counted as a paused run from then on.
func TestAnExpiredPostingLeavesNothingPaused(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()

	l := paths.Layout{Home: t.TempDir(), Code: t.TempDir()}
	for _, d := range []string{l.Work(), l.JDs(), l.Scores(), filepath.Dir(l.State())} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	st, err := state.Open(l.State())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Commit(1, func(r *state.Row) { r.URL = srv.URL + "/job/1" }); err != nil {
		t.Fatal(err)
	}

	s := &Scorer{L: l, Store: st}
	if err := s.Run(context.Background(), 1, state.LoadCheckpoint(l.Work(), 1)); err != nil {
		t.Fatalf("an expired posting is an outcome, not an error: %v", err)
	}
	if row, _ := st.Get(1); row.P1Status != state.P1Unavailable {
		t.Fatalf("row is %q, want %q", row.P1Status, state.P1Unavailable)
	}
	if w := state.Interrupted(l.Work()); len(w) != 0 {
		t.Errorf("the finished offer still reads as paused: %v", w)
	}
}
