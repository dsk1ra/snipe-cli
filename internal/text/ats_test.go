package text

import "testing"

// £ stays: modern ATS read it, and LaTeX gets \pounds{} in the latex package.
func TestSanitizeATSKeepsPound(t *testing.T) {
	if got := SanitizeATS("£85K+ ARR"); got != "£85K+ ARR" {
		t.Errorf("SanitizeATS = %q, want %q", got, "£85K+ ARR")
	}
	if got := SanitizeATS("€50"); got != "EUR 50" {
		t.Errorf("SanitizeATS(€50) = %q, want %q", got, "EUR 50")
	}
}
