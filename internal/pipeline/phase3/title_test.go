package phase3

import "testing"

func TestLevelFreeTitle(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Backend Engineer II", "Backend Engineer"},
		{"Software Engineer – Rust (Mid-Level)", "Software Engineer – Rust"},
		{"Backend Software Engineer (IC3)", "Backend Software Engineer"},
		{"Senior Platform Engineer", "Platform Engineer"},
		{"Junior Software Engineer", "Junior Software Engineer"},
		{"Graduate Software Engineer - Backend", "Graduate Software Engineer - Backend"},
		{"Developer Experience Engineer", "Developer Experience Engineer"},
		{"Lead", "Lead"},
		{"Engineer II - Backend", "Engineer - Backend"},
		{"Backend Engineer, Sr.", "Backend Engineer"},
		{"Lead Software Engineer", "Software Engineer"},
		{"Staff Engineer", "Engineer"},
		{"Team Lead", "Team Lead"},
	} {
		if got := levelFreeTitle(tc.in); got != tc.want {
			t.Errorf("levelFreeTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
