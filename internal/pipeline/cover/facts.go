// Package cover writes a cover letter for one posting, on demand.
//
// Phase 3 never lets a model write a line of the CV. A letter has to be
// written, so this package is built the other way round: the model writes, and
// everything it may say is numbered first. Facts come from cv.md and the user's
// cover-letter.md, company statements are quotes copied off a page that was
// fetched, and code checks each draft against both before a person sees it.
//
//	research  name the employer, search, pick pages, copy out quotes
//	plan      choose two or three facts that answer the posting, and a quote
//	draft     several letters from the plan alone, which is all the writer sees
//	check     figures, products and names against the sources; stock phrases
//	verify    a second read, sentence by sentence, for claims code cannot judge
//	revise    the same letter with the listed problems fixed
package cover

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/cv/fill"
)

// Fact is one numbered statement about the applicant.
type Fact struct {
	ID    string `json:"id"`
	Where string `json:"where,omitempty"` // the job or project it belongs to
	Text  string `json:"text"`
	Plain bool   `json:"plain,omitempty"` // the user's retelling, free to be repeated
}

// Notes is config/cover-letter.md: what the user gives the writer beyond cv.md.
type Notes struct {
	Stories []string // "- " lines under "## Stories"
	Plain   []retold // "### " headings under "## In plain words"
}

// retold is one job or project in plain words. Its lines stand in for the CV's,
// because a model shown a CV line writes a letter that sounds like one. With
// these, six blind-judged letters went from 4.7 to 6.0 out of 10 for sounding
// human. The model is not asked to do the retelling: it makes up what a CV line
// leaves out.
type retold struct {
	Name  string
	Lines []string
}

// about reports whether the retelling is of this job or project. Its heading
// may be part of the name: "MongoDB" for "Client project for MongoDB, Napier".
func (r retold) about(name string) bool {
	return r.Name != "" && strings.Contains(loose(name), loose(r.Name))
}

const ownProject = "Own project, not a job: "

var commentRe = regexp.MustCompile(`(?s)<!--.*?-->`)

// LoadNotes reads the file. A missing one is an empty Notes: the letter is then
// written from cv.md alone, in a plain default voice.
func LoadNotes(l paths.Layout) Notes {
	b, err := os.ReadFile(l.CoverNotes())
	if err != nil {
		return Notes{}
	}
	var n Notes
	section := ""
	for _, ln := range strings.Split(commentRe.ReplaceAllString(string(b), ""), "\n") {
		if h, ok := strings.CutPrefix(ln, "## "); ok {
			section = strings.ToLower(strings.TrimSpace(h))
			continue
		}
		item, isItem := strings.CutPrefix(strings.TrimSpace(ln), "- ")
		switch section {
		case "stories":
			if isItem {
				n.Stories = append(n.Stories, strings.TrimSpace(item))
			}
		case "in plain words":
			if h, ok := strings.CutPrefix(ln, "### "); ok {
				n.Plain = append(n.Plain, retold{Name: strings.TrimSpace(h)})
			} else if last := len(n.Plain) - 1; isItem && last >= 0 {
				n.Plain[last].Lines = append(n.Plain[last].Lines, strings.TrimSpace(item))
			}
		}
	}
	return n
}

// Facts numbers everything a letter may say about the applicant. F is a CV
// bullet, E education, K a skills row (a tool they know, with no work behind
// it), S a story from cover-letter.md, M the practical details.
func Facts(cfg *config.Config, n Notes) []Fact {
	cv := fill.ParseCV(cfg.CVRaw)
	var out []Fact
	count := map[string]int{}
	add := func(kind, where, text string) {
		if text = strings.TrimSpace(text); text == "" {
			return
		}
		count[kind]++
		out = append(out, Fact{ID: fmt.Sprintf("%s%d", kind, count[kind]), Where: where, Text: text})
	}
	bullets := func(name, where string, lines []string) {
		i := slices.IndexFunc(n.Plain, func(r retold) bool { return r.about(name) && len(r.Lines) > 0 })
		if i >= 0 {
			lines = n.Plain[i].Lines
		}
		from := len(out)
		for _, b := range lines {
			add("F", where, b)
		}
		for j := range out[from:] {
			out[from+j].Plain = i >= 0
		}
	}
	for _, e := range cv.Exp {
		bullets(e.Company, "Job: "+join(", ", join(" at ", e.Role, e.Company), e.Period), e.Bullets)
	}
	for _, p := range cv.Projects {
		// Said every time, because a model reading "8,000 orders per second"
		// otherwise writes about a shop that has customers.
		where := ownProject + join(", ", p.Name, p.Badge, p.Period)
		if p.Tech != "" {
			where += " [" + p.Tech + "]"
		}
		bullets(p.Name, where, p.Bullets)
	}
	for _, e := range cv.Edu {
		add("E", "Education", join(", ", e.Degree, e.School, e.Period))
		for _, x := range e.Extra {
			add("E", "Education", x)
		}
	}
	for _, s := range n.Stories {
		add("S", "In the applicant's own words", s)
	}
	for _, r := range cv.Skills {
		add("K", "Skills the CV lists, "+r.Category, r.Items)
	}
	add("M", "Practical", practical(cfg))
	return out
}

func join(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// practical is where the applicant lives and when they can start, the two
// things every closing paragraph needs.
func practical(cfg *config.Config) string {
	var parts []string
	if loc := cfg.Candidate.Location; loc != "" {
		parts = append(parts, "Lives in "+loc)
	}
	if d := cfg.Cover.NoticeDays; d != nil {
		if *d == 0 {
			parts = append(parts, "can start immediately")
		} else {
			parts = append(parts, fmt.Sprintf("has %d days' notice to give", *d))
		}
	}
	return strings.Join(parts, "; ")
}

// list prints facts under their headings, the way every prompt shows them.
func list(facts []Fact) string {
	var b strings.Builder
	where := ""
	for _, f := range facts {
		if f.Where != where {
			where = f.Where
			fmt.Fprintf(&b, "[%s]\n", where)
		}
		fmt.Fprintf(&b, "%s: %s\n", f.ID, f.Text)
	}
	return b.String()
}
