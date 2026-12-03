package phase3

import (
	"context"
	"os"
	"reflect"

	"github.com/dsk1ra/snipe-cli/internal/fill"
	"github.com/dsk1ra/snipe-cli/internal/pdf"
)

// Refill walks the line budget up from the default to this, one line at a time.
//
// The default (cvselect.DefaultOptions, 22) is the p10 of measured capacity,
// chosen so the heaviest third of offers still fit. The rest render at density
// step 0 with 2-3 lines spare (F6 of the CV review, 22 against a median of
// 25.9) and nothing in the ladder adds a bullet back — it only subtracts. 27 is
// the largest capacity seen.
const (
	refillFirst = 23
	refillLast  = 27
)

// BuildFit is Build, then the refill: if the selection renders on one page at
// density step 0, allocation is rerun at 23, 24 ... 27 lines and the largest
// budget whose render is still one page at step 0 wins. Scores are reused, so a
// retry costs one allocation and one pdflatex run, never a model call.
//
// It is the single entry point for both Tailor.Run and `gate tailor`, so the
// gate measures what ships. The adapt arms rewrite the lines this returns; the
// ladder still subtracts afterwards if a rewrite runs long.
//
// SNIPE_NO_REFILL=1 returns Build's selection unchanged, for measuring the old
// behaviour.
//
// Cost: one trial compile at the default budget, plus one per budget tried
// (identical selections are not recompiled). Typically 4-5 trials, then the
// final compile — roughly 5-6 pdflatex runs an offer, against 1 before.
func (t *Tailor) BuildFit(ctx context.Context, score map[string]float64, jd, role, tpl string) (fill.Content, error) {
	build := func(b float64) fill.Content { return t.buildAt(score, jd, b) }
	if os.Getenv("SNIPE_NO_REFILL") == "1" {
		return build(0), nil
	}
	dir, err := os.MkdirTemp("", "snipe-refill-")
	if err != nil {
		return fill.Content{}, err
	}
	defer os.RemoveAll(dir)
	onePage := func(c fill.Content) bool {
		if ctx.Err() != nil {
			return false
		}
		p := t.params(c, jd, role, tpl, dir+"/trial.pdf", nil)
		res, err := pdf.Render(ctx, Fill(p, Ladder[0]), p.OutPath)
		return err == nil && res.Pages == 1
	}
	return refill(build, onePage), nil
}

// refill is the loop, with the compile behind onePage so it can be tested
// without LaTeX. A render error counts as "not one page": the ladder's own
// compile reports the real failure.
func refill(build func(budget float64) fill.Content, onePage func(fill.Content) bool) fill.Content {
	best := build(0)
	if !onePage(best) {
		return best
	}
	for b := float64(refillFirst); b <= refillLast; b++ {
		c := build(b)
		if reflect.DeepEqual(c, best) {
			continue // nothing new fitted at this budget, same page
		}
		if !onePage(c) {
			break
		}
		best = c
	}
	return best
}
