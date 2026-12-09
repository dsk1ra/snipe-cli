// Package latex escapes text for the CV template.
//
// The one ordering rule: ATS normalisation runs before escaping. The other way
// round produces a document that compiles and reads wrong.
package latex

import (
	"regexp"
	"strings"

	"github.com/dsk1ra/snipe-cli/internal/text"
)

// escapes maps the characters TeX eats.
//
// The tilde is deliberately not \textasciitilde. cv.md's tildes all mean
// "approximately" (~200 TB, ~0.4 ms); the faithful glyph typesets as a raised
// squiggle that reads as a macron at this size, while $\sim$ is what the text
// means.
var escapes = strings.NewReplacer(
	`\`, `\textbackslash{}`,
	`{`, `\{`, `}`, `\}`,
	`$`, `\$`, `&`, `\&`, `#`, `\#`, `_`, `\_`, `%`, `\%`,
	`~`, `$\sim$`, `^`, `\textasciicircum{}`,
	`<`, `\textless{}`, `>`, `\textgreater{}`, `|`, `\textbar{}`,
	// Verified with pdftotext: \pounds{} extracts as £, so ATS text keeps it.
	`£`, `\pounds{}`,
)

// Escape makes text safe for LaTeX.
//
// ATS normalisation runs BEFORE escaping, not on the finished .tex. "•" maps to
// " | ", and a pipe introduced after the escaper has run reaches LaTeX bare —
// where T1 typesets it as an em dash.
func Escape(s string) string {
	return escapes.Replace(text.SanitizeATS(s))
}

// EscapeURL escapes only what TeX still eats inside \href's first argument.
// hyperref reads the target verbatim, so everything else in a URL — including ~
// and & — is safe there and must not be touched.
var urlEscape = regexp.MustCompile(`([%#\\])`)

func EscapeURL(s string) string { return urlEscape.ReplaceAllString(s, `\$1`) }
