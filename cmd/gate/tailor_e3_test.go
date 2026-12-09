package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/cv/ledger"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

func TestStratify(t *testing.T) {
	var cs []cand
	for i := 0; i < 40; i++ {
		cs = append(cs, cand{ID: fmt.Sprintf("%03d", i+1), Score: 1 + float64(i)*0.1}) // 1.0 .. 4.9
	}
	rev := make([]cand, len(cs))
	for i, c := range cs {
		rev[len(cs)-1-i] = c
	}
	a, b := stratify(cs, 8, 4.0), stratify(rev, 8, 4.0)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("input order changed the sample:\n%v\n%v", a, b)
	}
	if len(a) != 8 {
		t.Fatalf("got %d", len(a))
	}
	hi, lo, top := 0, 9.0, 0.0
	for _, c := range a {
		if c.Score >= 4.0 {
			hi++
		}
		lo, top = math.Min(lo, c.Score), math.Max(top, c.Score)
	}
	if hi < 2 {
		t.Errorf("%d at or above the infer bar, want a quarter", hi)
	}
	if lo > 1.6 || top < 4.5 {
		t.Errorf("sample covers only %.1f..%.1f", lo, top)
	}
	// Fewer high ones than a quarter: take all there are.
	few := stratify(append(cs[:30:30], cand{"900", 4.5, ""}), 8, 4.0)
	if hi := countHigh(few, 4.0); hi != 1 {
		t.Errorf("one posting clears the bar, sample has %d", hi)
	}
	if got := stratify(cs[:5], 8, 4.0); len(got) != 5 {
		t.Errorf("smaller than n: %d", len(got))
	}
}

func countHigh(cs []cand, hi float64) (n int) {
	for _, c := range cs {
		if c.Score >= hi {
			n++
		}
	}
	return n
}

// A state tree of six offers, enough for sample() to read and save.
func sampleHome(t *testing.T) *tailorEnv {
	t.Helper()
	home := t.TempDir()
	l := paths.Layout{Home: home, Code: home}
	rows := map[int]state.Row{}
	for i := 1; i <= 6; i++ {
		num := fmt.Sprintf("%03d", i)
		rows[i+100] = state.Row{ID: i + 100, ReportNum: num, P2Status: state.P2Evaled}
		must(t, os.MkdirAll(l.Evals(), 0o755))
		must(t, os.MkdirAll(l.JDs(), 0o755))
		must(t, os.MkdirAll(l.Reports(), 0o755))
		ev := fmt.Sprintf(`{"status":"evaled","score":%.1f,"company":"Co%d"}`, 2+float64(i)*0.5, i)
		must(t, os.WriteFile(filepath.Join(l.Evals(), fmt.Sprintf("%d.json", i+100)), []byte(ev), 0o644))
		must(t, os.WriteFile(filepath.Join(l.JDs(), fmt.Sprintf("%d.txt", i+100)), []byte("jd"), 0o644))
		must(t, os.WriteFile(filepath.Join(l.Reports(), num+"-co-2026-01-01.md"), []byte("r"), 0o644))
	}
	must(t, state.Save(l.State(), rows))
	return &tailorEnv{l: l, cfg: &config.Config{}}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSampleSavedAndReused(t *testing.T) {
	e := sampleHome(t)
	var out bytes.Buffer
	ids, err := e.sample(&out, 4, false)
	must(t, err)
	if len(ids) != 4 {
		t.Fatalf("ids %v", ids)
	}
	if !strings.Contains(out.String(), "Co") || !strings.Contains(out.String(), "with score >= 4.0") {
		t.Errorf("the chosen ids are not printed with score and company:\n%s", out.String())
	}
	saved, err := os.ReadFile(samplePath(e))
	must(t, err)
	if got := parseOfferIDs(strings.Split(string(saved), "\n")); !reflect.DeepEqual(got, ids) {
		t.Errorf("file holds %v, run %v", got, ids)
	}

	// The state changes; the saved list does not, until --resample.
	must(t, os.Remove(filepath.Join(e.l.Reports(), "003-co-2026-01-01.md")))
	again, err := e.sample(&bytes.Buffer{}, 4, false)
	must(t, err)
	if !reflect.DeepEqual(again, ids) {
		t.Errorf("rerun drew %v, first run %v", again, ids)
	}
	fresh, err := e.sample(&bytes.Buffer{}, 4, true)
	must(t, err)
	for _, id := range fresh {
		if id == "003" {
			t.Error("resample picked an offer with no report")
		}
	}
}

// ── metrics on a hand-built page and ledger ─────────────────────────────────

const (
	b1 = "Built a live membership platform with Stripe subscriptions"
	b2 = "Cut p99 latency of the order saga by 40%"
)

func tinyLedger() *ledger.Ledger {
	return &ledger.Ledger{
		Entities: map[string][]string{"PostgreSQL": {"Postgres"}},
		Entries: []ledger.Entry{
			{ID: "ubwis", Kind: "experience", Title: "UBWIS", Bullets: []ledger.Bullet{{
				Hash: ledger.Hash(b1), Text: b1,
				Facts: []ledger.Fact{
					{ID: "ubwis/1a", Text: b1, Entities: []string{"Stripe"}},
					{ID: "ubwis/1b", Text: "Moved billing data to Postgres", Entities: []string{"Postgres"}},
				},
			}}},
			{ID: "acme", Kind: "experience", Title: "Acme", Bullets: []ledger.Bullet{{
				Hash: ledger.Hash(b2), Text: b2,
				Facts: []ledger.Fact{{ID: "acme/1a", Text: b2, Figures: []string{"p99", "40%"}, MustKeep: true}},
			}}},
		},
	}
}

const tinyReport = `## Keywords

Stripe, PostgreSQL, Kubernetes

| JD Requirement | Candidate evidence | Strength |
|---|---|---|
| **[must]** Stripe and PostgreSQL experience | built | strong |
| Kubernetes in production | none | gap |
`

func tinyOffer() offer {
	return offer{ID: "012", Company: "Acme", Score: 4.2, Text: tinyReport, Reqs: []string{"Stripe and PostgreSQL experience"}}
}

func TestScoreOfferVerbatim(t *testing.T) {
	out := armOut{Page: fixturePage + "\n Postgres tuning\n", Selected: []string{b1, b2}}
	r := scoreOffer(tinyOffer(), out, tinyLedger())
	want := map[string]float64{
		"keep_rate": 1,
		// Stripe and PostgreSQL are supported and named; the page spells the
		// second Postgres. Kubernetes has no fact, so it is not asked of the page.
		"term_parity": 0.5, "boolean_pass": 0,
	}
	for k, v := range want {
		if got, ok := r.Metrics[k]; !ok || math.Abs(got-v) > 1e-9 {
			t.Errorf("%s = %v (present %v), want %v", k, got, ok, v)
		}
	}
	if !reflect.DeepEqual(r.BooleanMissing, []string{"PostgreSQL"}) {
		t.Errorf("missing %v", r.BooleanMissing)
	}
}

func TestPageHas(t *testing.T) {
	for _, c := range []struct {
		s, term string
		want    bool
	}{
		{"wrote Go services", "Go", true},
		{"worked at Google", "Go", false},
		{"deploys with C++ and rust", "C++", true},
		{"Kafkaesque", "Kafka", false},
		{"cut by 40%, then", "40%", true},
		{"cut by 140%", "40%", false},
	} {
		if got := pageHas(c.s, c.term); got != c.want {
			t.Errorf("pageHas(%q, %q) = %v", c.s, c.term, got)
		}
	}
}

// ── resume ──────────────────────────────────────────────────────────────────

func fakeRunner(t *testing.T, calls map[string]int) *e3Runner {
	return &e3Runner{
		arm: "verbatim", led: tinyLedger(), keyL: "L1",
		path: filepath.Join(t.TempDir(), "cache", "e3-verbatim.json"), log: &bytes.Buffer{},
		offer: func(id string) (offer, error) {
			if id == "404" {
				return offer{}, fmt.Errorf("no report %s", id)
			}
			o := tinyOffer()
			o.ID = id
			return o, nil
		},
		run: func(o offer) (armOut, error) {
			calls[o.ID]++
			switch o.ID {
			case "500":
				return armOut{}, fmt.Errorf("render failed")
			case "666":
				panic("bad page")
			}
			return armOut{Page: fixturePage, Selected: []string{b1, b2}}, nil
		},
	}
}

func TestResume(t *testing.T) {
	calls := map[string]int{}
	r := fakeRunner(t, calls)
	ids := []string{"001", "404", "500", "666", "002"}

	rs := r.do(ids)
	if len(rs) != 5 {
		t.Fatalf("an erroring offer aborted the run: %d results", len(rs))
	}
	for i, wantErr := range []bool{false, true, true, true, false} {
		if (rs[i].Err != "") != wantErr {
			t.Errorf("%s: err %q", ids[i], rs[i].Err)
		}
	}
	if !strings.Contains(rs[3].Err, "panic") {
		t.Errorf("panic not recorded: %q", rs[3].Err)
	}

	// Same key: the good offers are not run again, the failed ones are.
	rs = r.do(ids)
	if calls["001"] != 1 || calls["002"] != 1 {
		t.Errorf("finished offers reran: %v", calls)
	}
	if calls["500"] != 2 || calls["666"] != 2 {
		t.Errorf("failed offers were not retried: %v", calls)
	}
	if rs[0].Metrics["lines"] == 0 {
		t.Error("the cached result lost its metrics")
	}

	// The file on disk is what resumed.
	var f e3File
	b, err := os.ReadFile(r.path)
	must(t, err)
	must(t, json.Unmarshal(b, &f))
	if g, ok := f.get("001"); !ok || g.Page == "" || g.Arm != "verbatim" || g.Ledger != "L1" {
		t.Errorf("results file: %+v", g)
	}

	// A new ledger hash invalidates; --aa needs the second run too.
	r.keyL = "L2"
	r.do([]string{"001"})
	if calls["001"] != 2 {
		t.Errorf("a changed ledger hash must rerun: %v", calls)
	}
	r.aa = true
	r.do([]string{"001"})
	if calls["001"] != 4 { // once for the stale entry's missing B, and its B run
		t.Errorf("--aa reran %d times", calls["001"]-2)
	}
	if g := loadE3(r.path); func() bool { x, _ := g.get("001"); return x.B == nil }() {
		t.Error("no A/A metrics saved")
	}
	r.do([]string{"001"})
	if calls["001"] != 4 {
		t.Errorf("a complete A/A result was run again: %v", calls)
	}
}

func TestReport(t *testing.T) {
	mk := func(id string, lf float64, aa float64) e3Result {
		return e3Result{Offer: id, Metrics: map[string]float64{"front_load": lf}, B: map[string]float64{"front_load": aa}}
	}
	rs := []e3Result{mk("001", 0.5, 0.4), mk("002", 0.7, 0.7), {Offer: "003", Err: "x"}}
	var out bytes.Buffer
	report(&out, "verbatim", rs)
	s := out.String()
	for _, want := range []string{"gate tailor — verbatim, 2 offer(s), 1 FAILED", "003    FAILED: x",
		"front_load               0.600  ± 0.050, max 0.100", "must_have_evidence   n/a (needs judge)"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
}
