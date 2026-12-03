package latex

import (
	"strings"
	"testing"
)

func TestEscape(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"100% done", `100\% done`},
		{"a & b", `a \& b`},
		{"snake_case", `snake\_case`},
		{"{braces}", `\{braces\}`},
		{`back\slash`, `back\textbackslash{}slash`},
		// The tilde means "approximately" everywhere in this CV, and $\sim$ is
		// what that means. \textasciitilde reads as a macron at this size.
		{"~200 TB", `$\sim$200 TB`},
		{"a < b > c", `a \textless{} b \textgreater{} c`},
		// ATS normalisation runs BEFORE escaping. A pipe introduced after the
		// escaper has run reaches LaTeX bare, where T1 typesets it as an em dash.
		{"CEH • 2025", `CEH \textbar{} 2025`},
		{"a — b", "a - b"},
		{"£50", `\pounds{}50`},
	} {
		if got := Escape(tc.in); got != tc.want {
			t.Errorf("Escape(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEscapeURLLeavesWhatHrefAccepts(t *testing.T) {
	// hyperref reads the target verbatim, so ~ and & must survive untouched —
	// escaping them would break the link.
	got := EscapeURL(`https://x.test/a%b#c\d?e=1&f=~g`)
	want := `https://x.test/a\%b\#c\\d?e=1&f=~g`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestEscapePoundUsesPoundsMacro(t *testing.T) {
	got := Escape("£85K")
	if !strings.Contains(got, `\pounds{}`) || strings.Contains(got, "GBP") {
		t.Errorf("Escape(£85K) = %q, want \\pounds{} and no GBP", got)
	}
}
