package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dsk1ra/snipe-cli/cmd/gate/atsjudge"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/cv/rank"
	"github.com/dsk1ra/snipe-cli/internal/llm/ollama"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/phase2"
)

// gate ats is the judge half of gate tailor: the ATS simulator run on the
// rendered pages two `gate tailor` runs left in batch/cache, every offer present
// in both. atsjudge refuses the pipeline's own models as the judge unless
// --allow-same-family is passed.

const atsUsage = "usage: gate ats <home> --vs NAME [--base verbatim] [--model gemma3:4b-it-q8_0] [--allow-same-family] [--control] [--explain] [--ceiling]\n" +
	"  compares the pages in batch/cache/e3-<base>.json with those in e3-<vs>.json; gate tailor --out NAME writes them"

// blankCeiling is how far a blank CV may score before the judge is useless:
// the floor, with the name and contact line only, should be near 0.
const blankCeiling = 0.2

// atsItem is one offer: its qualifications and the page each run rendered.
type atsItem struct {
	ID       string
	Quals    []atsjudge.Qual
	Base, Vs string
}

// atsRow is an item scored on both runs.
type atsRow struct {
	ID       string
	Base, Vs atsjudge.Result
	Page     string // the base page, for --explain
}

// rowsFromReport reads stage 2's rows back from a finished report. The report
// keeps the grade per requirement but clips the evidence to 160 characters.
func rowsFromReport(report string) []phase2.Row {
	var out []phase2.Row
	for _, r := range rank.ExtractBlockB(report) {
		out = append(out, phase2.Row{
			Requirement: r.Requirement, MustHave: r.MustHave,
			Evidence: r.Evidence, Strength: r.Strength,
		})
	}
	return out
}

// qualsOf reads the qualifications off a report, with the parser the pipeline
// uses for the same table.
func qualsOf(report string) []atsjudge.Qual {
	return atsjudge.QualsFromRows(rowsFromReport(report))
}

// atsItems pairs two runs' cached pages by offer. An offer that failed in
// either run, or has no page, is left out: there is nothing to compare.
func atsItems(l paths.Layout, base, vs string, report func(id string) (string, error), w io.Writer) []atsItem {
	b, v := loadE3(e3Path(l, base)), loadE3(e3Path(l, vs))
	var out []atsItem
	for _, rb := range b.Offers {
		rv, ok := v.get(rb.Offer)
		if !ok || rb.Err != "" || rv.Err != "" || rb.Page == "" || rv.Page == "" {
			continue
		}
		rep, err := report(rb.Offer)
		if err != nil {
			fmt.Fprintf(w, "  %s: %v\n", rb.Offer, err)
			continue
		}
		out = append(out, atsItem{ID: rb.Offer, Quals: qualsOf(rep), Base: rb.Page, Vs: rv.Page})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// reportOf is what tailorEnv.offer reads a report with; it needs the home's
// layout and nothing of the CV, so gate ats takes no cv argument.
func reportOf(l paths.Layout) func(id string) (string, error) {
	env := &tailorEnv{l: l}
	return func(id string) (string, error) {
		o, err := env.offer(id)
		return o.Text, err
	}
}

// pairStats is the paired comparison of one metric over the rows where both
// runs have it: the two means, their difference, and how many offers went up,
// down or stayed. Equal means within 1e-9, which no 8-qualification ratio
// reaches by accident.
type pairStats struct {
	N                         int
	MeanBase, MeanVs, Diff    float64
	Improved, Regressed, Tied int
}

func paired(rows []atsRow, get func(atsjudge.Result) (float64, bool)) pairStats {
	var p pairStats
	for _, r := range rows {
		x, okB := get(r.Base)
		y, okV := get(r.Vs)
		if !okB || !okV {
			continue
		}
		p.N++
		p.MeanBase += x
		p.MeanVs += y
		switch d := y - x; {
		case d > 1e-9:
			p.Improved++
		case d < -1e-9:
			p.Regressed++
		default:
			p.Tied++
		}
	}
	if p.N > 0 {
		p.MeanBase /= float64(p.N)
		p.MeanVs /= float64(p.N)
		p.Diff = p.MeanVs - p.MeanBase
	}
	return p
}

func mustOf(r atsjudge.Result) (float64, bool) { return r.MustEvidence, r.HasMust }
func prefOf(r atsjudge.Result) (float64, bool) { return r.PrefEvidence, r.HasPref }

func ratioCell(v float64, ok bool) string {
	if !ok {
		return "-"
	}
	return fmt.Sprintf("%.2f", v)
}

// atsReport prints the per-offer table, then the means and the paired counts.
// base and vs name the two runs.
func atsReport(w io.Writer, model, base, vs string, rows []atsRow) {
	fmt.Fprintf(w, "gate ats — judge %s, %d offer(s) in both %s and %s\n\n", model, len(rows), base, vs)
	fmt.Fprintf(w, "%-6s %9s %9s %9s %6s %6s %5s %5s\n", "offer", "mhe base", "mhe vs", "Δ", "grade", "grade", "pf", "pf")
	fmt.Fprintf(w, "%-6s %9s %9s %9s %6s %6s %5s %5s\n", "", "", "", "", "base", "vs", "base", "vs")
	pf, er := [2]int{}, [2]int{}
	grades := [2]map[string]int{{}, {}}
	for _, r := range rows {
		d := "-"
		if r.Base.HasMust && r.Vs.HasMust {
			d = fmt.Sprintf("%+.2f", r.Vs.MustEvidence-r.Base.MustEvidence)
		}
		fmt.Fprintf(w, "%-6s %9s %9s %9s %6s %6s %5d %5d\n", r.ID,
			ratioCell(r.Base.MustEvidence, r.Base.HasMust), ratioCell(r.Vs.MustEvidence, r.Vs.HasMust), d,
			r.Base.Grade, r.Vs.Grade, r.Base.PointerFailed, r.Vs.PointerFailed)
		pf[0] += r.Base.PointerFailed
		pf[1] += r.Vs.PointerFailed
		er[0] += r.Base.Errored
		er[1] += r.Vs.Errored
		grades[0][r.Base.Grade]++
		grades[1][r.Vs.Grade]++
	}
	for _, m := range []struct {
		name string
		get  func(atsjudge.Result) (float64, bool)
	}{{"must_have_evidence", mustOf}, {"preferred_evidence", prefOf}} {
		p := paired(rows, m.get)
		if p.N == 0 {
			fmt.Fprintf(w, "\n%-20s no offer has it in both runs\n", m.name)
			continue
		}
		fmt.Fprintf(w, "\n%-20s %s %.3f  %s %.3f  paired Δ %+.3f over %d offer(s): %d improved, %d regressed, %d tied\n",
			m.name, base, p.MeanBase, vs, p.MeanVs, p.Diff, p.N, p.Improved, p.Regressed, p.Tied)
	}
	fmt.Fprintf(w, "grades               %s %s  %s %s\n", base, gradeLine(grades[0]), vs, gradeLine(grades[1]))
	fmt.Fprintf(w, "pointer_failed       %s %d  %s %d (met or partly answers whose quote is not in the CV, counted unmet)\n", base, pf[0], vs, pf[1])
	fmt.Fprintf(w, "no usable reply      %s %d  %s %d (counted unmet)\n", base, er[0], vs, er[1])
}

func gradeLine(m map[string]int) string {
	var parts []string
	for _, g := range []string{"A", "B", "C", "D"} {
		parts = append(parts, fmt.Sprintf("%s=%d", g, m[g]))
	}
	return strings.Join(parts, " ")
}

// atsControl judges the blank CV of each item and prints the mean
// must_have_evidence: the floor. It returns that mean and whether any offer had
// the metric.
func atsControl(ctx context.Context, w io.Writer, j *atsjudge.Judge, items []atsItem) (float64, bool, error) {
	var xs []float64
	for _, it := range items {
		r, err := j.Score(ctx, it.Quals, atsjudge.Blank(it.Base))
		if err != nil {
			return 0, false, fmt.Errorf("control %s: %w", it.ID, err)
		}
		if r.HasMust {
			xs = append(xs, r.MustEvidence)
		}
	}
	if len(xs) == 0 {
		fmt.Fprintln(w, "\ncontrol (blank CV)   no offer has a supported must-have")
		return 0, false, nil
	}
	m := mean(xs)
	fmt.Fprintf(w, "\ncontrol (blank CV)   must_have_evidence %.3f over %d offer(s): the floor, a CV with no bullets\n", m, len(xs))
	if m > blankCeiling {
		fmt.Fprintf(w, "WARNING: the judge scores a blank CV at %.2f (> %.1f). It says met to anything, so its numbers on the real CVs mean nothing.\n", m, blankCeiling)
	}
	return m, true, nil
}

func gateATS(args []string) int {
	opt := atsjudge.Options{}
	control, explain, ceiling := false, false, false
	base, vs := "verbatim", ""
	var pos []string
	for i := 0; i < len(args); i++ {
		if v, ok := optVal(args, &i, "--model"); ok {
			opt.Model = v
		} else if v, ok := optVal(args, &i, "--base"); ok {
			base = v
		} else if v, ok := optVal(args, &i, "--vs"); ok {
			vs = v
		} else if args[i] == "--allow-same-family" {
			opt.AllowSameFamily = true
		} else if args[i] == "--control" {
			control = true
		} else if args[i] == "--explain" {
			explain = true
		} else if args[i] == "--ceiling" {
			ceiling = true
		} else {
			pos = append(pos, args[i])
		}
	}
	if len(pos) != 1 || !runName(base) || !runName(vs) {
		fmt.Fprintln(os.Stderr, atsUsage)
		return 2
	}
	// Only a Qwen judge (reachable with --allow-same-family) reasons by default.
	opt.NoThink = opt.AllowSameFamily
	l := paths.Layout{Home: pos[0], Code: pos[0]}
	j, err := atsjudge.New(ollama.New("", nil), l.CacheDir(), opt)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	items := atsItems(l, base, vs, reportOf(l), os.Stderr)
	if len(items) == 0 {
		fmt.Fprintf(os.Stderr, "no offer is in both %s and %s: run gate tailor with --out %s and --out %s on the same sample first\n",
			e3Path(l, base), e3Path(l, vs), base, vs)
		return 2
	}

	ctx := context.Background()
	var rows []atsRow
	for _, it := range items {
		b, err := j.Score(ctx, it.Quals, it.Base)
		if err == nil {
			var v atsjudge.Result
			if v, err = j.Score(ctx, it.Quals, it.Vs); err == nil {
				rows = append(rows, atsRow{ID: it.ID, Base: b, Vs: v, Page: it.Base})
				continue
			}
		}
		fmt.Fprintf(os.Stderr, "  %s: %v\n", it.ID, err)
		return 1
	}
	atsReport(os.Stdout, j.Model, base, vs, rows)
	if explain {
		atsExplain(os.Stdout, rows, 0.75)
	}
	if ceiling {
		cv, err := os.ReadFile(filepath.Join(pos[0], "cv.md"))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		if err := atsCeiling(ctx, os.Stdout, j, items, rows, string(cv)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	code := 0
	if control {
		if _, _, err := atsControl(ctx, os.Stdout, j, items); err != nil {
			fmt.Fprintln(os.Stderr, err)
			code = 1
		}
	}
	fmt.Printf("\nmodel calls this run: %d (the rest came from %s)\n", j.Calls, atsjudge.CachePath(l.CacheDir(), j.Model))
	return code
}

// withCachedATS fills must_have_evidence from a `gate ats` cache, reading only:
// it never calls a model. The row in the table stops saying "needs judge" only
// when the cache covers every offer of the run being reported, since a mean
// over some of them would read as the run's. The default judge model is the one
// read; --model on gate ats writes a different file, which this does not look
// for.
func withCachedATS(l paths.Layout, report func(id string) (string, error), rs []e3Result) {
	j, err := atsjudge.New(nil, l.CacheDir(), atsjudge.Options{})
	if err != nil {
		return
	}
	if !fillATS(j, report, rs) {
		return
	}
	for i := range suite {
		if suite[i].name == "must_have_evidence" {
			suite[i].na = ""
		}
	}
}

// fillATS sets must_have_evidence on each finished result whose judgments are
// all cached and reports whether every one was.
func fillATS(j *atsjudge.Judge, report func(id string) (string, error), rs []e3Result) bool {
	seen, all := false, true
	for _, r := range rs {
		if r.Err != "" {
			continue
		}
		seen = true
		rep, err := report(r.Offer)
		if err != nil || r.Page == "" {
			all = false
			continue
		}
		res, err := j.Score(context.Background(), qualsOf(rep), r.Page)
		if err != nil { // not cached: this offer is not covered
			all = false
			continue
		}
		if res.HasMust && r.Metrics != nil {
			r.Metrics["must_have_evidence"] = res.MustEvidence
		}
	}
	return seen && all
}

// atsExplain lists, for each offer scoring under below, the supported
// must-haves the judge did not credit, with the CV line stage 2 matched to
// each and whether that line made it onto the page. A miss with its line on the
// page is the judge or the wording; one without is selection, and no rewrite
// of the lines that were printed can fix it.
func atsExplain(w io.Writer, rows []atsRow, below float64) {
	page := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	var onPage, offPage, noEvidence int
	fmt.Fprintf(w, "\nunmet supported must-haves, offers under %.2f\n", below)
	for _, r := range rows {
		if !r.Base.HasMust || r.Base.MustEvidence >= below {
			continue
		}
		fmt.Fprintf(w, "\noffer %s  must_have_evidence %.2f\n", r.ID, r.Base.MustEvidence)
		pg := page(r.Page)
		for _, a := range r.Base.Answers {
			if !a.Qual.Must || !a.Qual.Supported || a.Verdict == atsjudge.Met {
				continue
			}
			ev := a.Qual.Evidence
			if _, bullet, ok := strings.Cut(ev, ": "); ok {
				ev = bullet
			}
			where := "no evidence line"
			switch probe := page(ev); {
			case len(probe) < 20:
				noEvidence++
			case strings.Contains(pg, probe[:min(len(probe), 50)]):
				where, onPage = "evidence IS on the page", onPage+1
			default:
				where, offPage = "evidence is NOT on the page", offPage+1
			}
			fmt.Fprintf(w, "  [%s, %s] %s\n      %s: %.110s\n", a.Qual.Strength, a.Verdict, a.Qual.Text, where, ev)
		}
	}
	fmt.Fprintf(w, "\nmisses: evidence on the page %d, not on the page %d, no evidence line %d\n", onPage, offPage, noEvidence)
}

// atsCeiling judges the whole of cv.md against each offer and sorts every
// must-have into three: met on the page, met only by cv.md (the selection left
// the evidence off the page, which no rewrite of printed lines can fix), and
// unmet by cv.md too (nothing to show, or a wording the judge does not read as
// evidence). It uses every must-have, not only those stage 2 called supported,
// because reports written before the last cv.md edit grade against lines that
// are no longer in it.
func atsCeiling(ctx context.Context, w io.Writer, j *atsjudge.Judge, items []atsItem, rows []atsRow, cv string) error {
	byID := map[string]atsItem{}
	for _, it := range items {
		byID[it.ID] = it
	}
	var onPage, lost, total int
	var never []string
	fmt.Fprintf(w, "\nceiling: every must-have judged against the whole of cv.md\n")
	fmt.Fprintf(w, "%-6s %6s %9s %7s %6s\n", "offer", "musts", "on page", "lost", "never")
	for _, r := range rows {
		full, err := j.Score(ctx, byID[r.ID].Quals, cv)
		if err != nil {
			return err
		}
		var p, l, n, t int
		for i, a := range r.Base.Answers {
			if !a.Qual.Must {
				continue
			}
			t++
			switch {
			case a.Verdict == atsjudge.Met:
				p++
			case full.Answers[i].Verdict == atsjudge.Met:
				l++
			default:
				n++
				never = append(never, fmt.Sprintf("  %s [%s] %.140s", r.ID, full.Answers[i].Verdict, a.Qual.Text))
			}
		}
		fmt.Fprintf(w, "%-6s %6d %9d %7d %6d\n", r.ID, t, p, l, n)
		onPage, lost, total = onPage+p, lost+l, total+t
	}
	fmt.Fprintf(w, "\nunmet even by cv.md:\n%s\n", strings.Join(never, "\n"))
	if total > 0 {
		fmt.Fprintf(w, "\nof %d must-haves: %d met on the page (%.0f%%), %d met only by cv.md and left off the page (%.0f%%), %d unmet even by cv.md (%.0f%%)\n",
			total, onPage, 100*float64(onPage)/float64(total), lost, 100*float64(lost)/float64(total), len(never), 100*float64(len(never))/float64(total))
	}
	return nil
}
