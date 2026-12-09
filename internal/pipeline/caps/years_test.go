package caps

import "testing"

func TestMinYearsDemanded(t *testing.T) {
	for _, tc := range []struct {
		jd   string
		want int
	}{
		// Phrases from cached postings.
		{"4–7+ years of professional engineering experience", 4},
		{"at least five years of hands-on programming experience", 5},
		{"minimum of 5+ years of experience in sustaining engineering", 5},
		{"5 to 8 years of professional software engineering experience", 5},
		{"Experience: 6 years in backend roles", 6},
		{"4 or more years building APIs", 4},
		{"3+ years of Python. 6+ years of software engineering experience.", 3}, // smallest wins
		// Not a demand on the candidate.
		{"5 to 10 years of continuous residency in the UK", 0},
		{"10+ years as a great place to work in Ireland & UK", 0},
		{"over 15 years of experience supporting candidates", 0},
		{"We have been building payroll software for 20 years.", 0},
		{"a 4 year degree in computer science", 0},
		{"6+ months hands-on with agentic editors", 0},
		{"Founded 8 years ago, we now serve 2,000 customers", 0},
	} {
		if got, q := MinYearsDemanded(tc.jd); got != tc.want {
			t.Errorf("MinYearsDemanded(%q) = %d (%q), want %d", tc.jd, got, q, tc.want)
		}
	}
}
