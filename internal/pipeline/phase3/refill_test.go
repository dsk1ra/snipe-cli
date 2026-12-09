package phase3

import (
	"testing"

	"github.com/dsk1ra/snipe-cli/internal/cv/fill"
)

// budgetContent tags a content with the budget it was built at, through a
// field the fake page counter can read back.
func budgetContent(b float64) fill.Content { return fill.Content{Summary: string(rune('A' + int(b)))} }

func TestRefillKeepsLargestOnePageBudget(t *testing.T) {
	var built, rendered []float64
	build := func(b float64) fill.Content { built = append(built, b); return budgetContent(b) }
	// Capacity 25: 22-25 fit, 26 does not.
	onePage := func(c fill.Content) bool {
		rendered = append(rendered, float64(c.Summary[0]-'A'))
		return float64(c.Summary[0]-'A') <= 25
	}
	got := refill(build, onePage)
	if want := budgetContent(25); got.Summary != want.Summary {
		t.Errorf("kept the budget-%d page, want 25", int(got.Summary[0]-'A'))
	}
	// Stops at the first failure: 26 is tried, 27 is not.
	if built[len(built)-1] != 26 || len(rendered) != 5 {
		t.Errorf("built %v rendered %v, want to stop after 26", built, rendered)
	}
}

func TestRefillLeavesAnOverfullPageAlone(t *testing.T) {
	calls := 0
	build := func(b float64) fill.Content { calls++; return budgetContent(b) }
	got := refill(build, func(fill.Content) bool { return false })
	if calls != 1 || got.Summary != budgetContent(0).Summary {
		t.Errorf("a default budget that already overflows must not be refilled (built %d times)", calls)
	}
}

func TestRefillStopsAtTheCeiling(t *testing.T) {
	got := refill(func(b float64) fill.Content { return budgetContent(b) }, func(fill.Content) bool { return true })
	if got.Summary != budgetContent(refillLast).Summary {
		t.Errorf("got budget %d, want %d", int(got.Summary[0]-'A'), refillLast)
	}
}

func TestRefillSkipsIdenticalSelections(t *testing.T) {
	rendered := 0
	// Every budget allocates the same bullets.
	refill(func(float64) fill.Content { return fill.Content{Summary: "same"} }, func(fill.Content) bool { rendered++; return true })
	if rendered != 1 {
		t.Errorf("recompiled an identical selection: %d renders", rendered)
	}
}
