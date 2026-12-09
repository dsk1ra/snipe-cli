// Package phase2 is the staged evaluator: three schema-constrained calls (JD
// parse → embedding evidence match → judgment) with the report assembled in
// code, so the model never writes markdown.
//
// Phase 1's score is deliberately withheld from every prompt here, to avoid
// anchoring. The composite is computed in code from the dimensions, and the
// seniority, stack, language and location caps are code-enforced.
package phase2

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/dsk1ra/snipe-cli/internal/llm/embed"
	"github.com/dsk1ra/snipe-cli/internal/llm/ollama"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/caps"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/extract"
	"github.com/dsk1ra/snipe-cli/internal/text"
)

// ── Stage 1: JD parse ────────────────────────────────────────────────────────

// Requirement kinds. Typed so a tool is told from a capability, a domain or an
// eligibility demand without a vocabulary of tools.
var kinds = []string{"tool", "capability", "domain", "credential", "eligibility", "soft"}

type Requirement struct {
	Text     string `json:"text"`
	MustHave bool   `json:"must_have"`
	// Kind, Terms and Quote are filled only when Quote is in the posting. Terms
	// are the technologies the requirement names, as the posting writes them.
	Kind  string   `json:"kind,omitempty"`
	Terms []string `json:"terms,omitempty"`
	Quote string   `json:"quote,omitempty"`
	// Typed is whether the quote held up.
	Typed bool `json:"typed,omitempty"`
}

type Parsed struct {
	IsSinglePosting bool          `json:"is_single_posting"`
	Company         string        `json:"company"`
	Role            string        `json:"role"`
	SeniorityLevel  string        `json:"seniority_level"`
	YearsRequired   int           `json:"years_required"`
	RemotePolicy    string        `json:"remote_policy"`
	Location        string        `json:"location"`
	Domain          string        `json:"domain"`
	Requirements    []Requirement `json:"requirements"`
	TechStack       []string      `json:"tech_stack"`
	Keywords        []string      `json:"keywords"`
}

// Phase 2's schemas list their properties alphabetically, the order Ollama
// generates them in whatever order is sent: see ollama.Schema.
func stage1Schema() ollama.Schema {
	return ollama.Object(ollama.Obj(
		ollama.F("company", ollama.Str()),
		ollama.F("domain", ollama.Str()),
		ollama.F("is_single_posting", ollama.Obj(ollama.F("type", "boolean"))),
		ollama.F("keywords", ollama.Obj(
			ollama.F("type", "array"),
			ollama.F("minItems", 8),
			ollama.F("maxItems", 20),
			ollama.F("items", ollama.Str()),
		)),
		ollama.F("location", ollama.Str()),
		ollama.F("remote_policy", ollama.Str()),
		ollama.F("requirements", ollama.Obj(
			ollama.F("type", "array"),
			ollama.F("minItems", 3),
			ollama.F("maxItems", 12),
			ollama.F("items", ollama.Object(ollama.Obj(
				ollama.F("kind", ollama.Str(kinds...)),
				ollama.F("must_have", ollama.Obj(ollama.F("type", "boolean"))),
				ollama.F("quote", capped(240)),
				ollama.F("terms", ollama.Arr(capped(40), 6)),
				ollama.F("text", ollama.Str()),
			))),
		)),
		ollama.F("role", ollama.Str()),
		ollama.F("seniority_level", ollama.Str("Junior", "Mid", "Senior", "Staff+", "Unspecified")),
		ollama.F("tech_stack", ollama.Arr(ollama.Str(), 15)),
		ollama.F("years_required", ollama.Int(0, 30)),
	))
}

// ParseJD runs stage 1 alone, for `gate typed`.
func (e *Evaluator) ParseJD(ctx context.Context, id int, jd string) (Parsed, error) {
	return e.stage1(ctx, id, jd)
}

func (e *Evaluator) stage1(ctx context.Context, id int, jd string) (Parsed, error) {
	system, err := e.prompt("p2-jdparse.md")
	if err != nil {
		return Parsed{}, err
	}
	var out Parsed
	posting := text.CleanJD(jd, 8000)
	err = e.OL.Chat(ctx, ollama.Request{
		Model: e.Model, System: system,
		User:    "## Job Description\n" + posting,
		Schema:  stage1Schema(),
		Options: ollama.Options{Temperature: 0, NumCtx: e.NumCtx, NumPredict: 1800},
		Timeout: e.Timeout, Label: "p2.jdparse", ID: id,
	}, &out)
	if err != nil {
		return Parsed{}, fmt.Errorf("stage 1 (JD parse): %w", err)
	}
	if len(out.Requirements) == 0 {
		return Parsed{}, fmt.Errorf("stage 1 returned no requirements")
	}
	verifyTyped(out.Requirements, posting)
	return out, nil
}

// verifyTyped keeps a requirement's kind and terms only if its quote is in the
// posting, as phase1.verifyGaps does for gap quotes, and only the terms the quote
// names. A requirement that fails stays a requirement, untyped.
func verifyTyped(reqs []Requirement, posting string) {
	post := extract.Norm(posting)
	for i := range reqs {
		r := &reqs[i]
		q := extract.Norm(r.Quote)
		typed := len([]rune(q)) >= 3 && strings.Contains(post, q) && slices.Contains(kinds, r.Kind)
		var terms []string
		for _, t := range r.Terms {
			t = strings.TrimSpace(t)
			// A term is a proper name: Docker, k8s, C++, Node.js. The model's
			// own spelling carries the capital or symbol; "microservices" does not.
			if t != "" && strings.Contains(q, extract.Norm(t)) && namelike(t) && !slices.Contains(terms, t) {
				terms = append(terms, t)
			}
		}
		if !typed {
			r.Kind, r.Terms, r.Quote, r.Typed = "", nil, "", false
			continue
		}
		r.Terms, r.Typed = terms, true
	}
}

func namelike(t string) bool {
	return strings.IndexFunc(t, func(c rune) bool { return unicode.IsUpper(c) || unicode.IsDigit(c) || strings.ContainsRune("+#.", c) }) >= 0
}

// ── Stage 2: evidence matching ───────────────────────────────────────────────

// Row is one requirement graded against the CV.
type Row struct {
	Requirement  string  `json:"requirement"`
	MustHave     bool    `json:"must_have"`
	Strength     string  `json:"strength"`
	SameActivity bool    `json:"same_activity"`
	SameTooling  string  `json:"same_tooling"`
	Evidence     string  `json:"evidence"`
	Sim          float64 `json:"sim"`
	HasSim       bool    `json:"-"`
	Note         string  `json:"note"`
	// Shadow says where the old patterns graded the row differently from the
	// parsed terms; it goes to cap_shadow in the eval file.
	Shadow string `json:"shadow,omitempty"`
	// Shown is every line the grader was offered and Picked the one it chose,
	// "" for none. A Gap row prints no evidence, so `gate goldset grade` reads
	// these to tell a retrieval miss from a grading miss. Not serialised: the
	// row's JSON is part of the judgment's checkpoint key.
	Shown  []string `json:"-"`
	Picked string   `json:"-"`
}

type match struct {
	Req          int    `json:"req"`
	Pick         string `json:"pick"`
	SameActivity bool   `json:"same_activity"`
	SameTooling  string `json:"same_tooling"`
	Note         string `json:"note"`
}

func stage2Schema() ollama.Schema {
	return ollama.Object(ollama.Obj(
		ollama.F("matches", ollama.Arr(ollama.Object(ollama.Obj(
			// The model writes its note before it picks a line, and picks the
			// line before the two axes judge it.
			ollama.F("note", ollama.Str()),
			ollama.F("pick", ollama.Str("A", "B", "C", "D", "none")),
			ollama.F("req", ollama.Obj(ollama.F("type", "integer"), ollama.F("minimum", 1))),
			ollama.F("same_activity", ollama.Obj(ollama.F("type", "boolean"))),
			// Three-way, not boolean: plenty of requirements name no technology
			// at all (a degree, communication, mentoring). Forcing a yes/no
			// there made the model answer "no" and silently cost a full match
			// 40% of its weight.
			ollama.F("same_tooling", ollama.Str("same", "different", "not_applicable")),
		)), 0)),
	))
}

const letters = "ABCD"

// TopKCandidates is how many CV lines the grader sees per requirement.
//
// It was 3. On the evidence gold sheet (63 ticked requirements, 25 blank) a
// fourth candidate puts a ticked line in front of the grader for 57 of them
// instead of 50, and a fifth adds none. Graded end to end with 4: 38 citations
// land on a ticked line against 35, 24 on an unticked one against 26, false
// gaps 1 against 2, and 10 of the blank requirements are graded Gap against 9.
// On the 18 rated offers the score orders 67.5 of 83 pairs either way.
//
// Six is the number not to go back to. Top-6 with a 320-char slice cut
// retrieval starvation hard (pick "none" 33 → 21 rows) and made the model more
// generous overall: rho 0.522 → 0.468, pair accuracy 78.9% → 75.7%, one atom
// answering 5 of 12 requirements on one offer. That run changed the slice and
// the prompt as well, so it never said which of the three did it; at 4 with
// nothing else changed the generosity does not appear.
const TopKCandidates = 4

// TopCandidates ranks demonstrations and catalogue lines in separate pools.
//
// A catalogue line is a long, technology-dense string whose vector sits near
// the centroid of "software job requirement", so it wins cosine against
// requirements it has nothing to do with. Over 400 real requirements from the
// report corpus a Skills or Education line was rank-1 for 44.0% of them, and
// one line — `Skills — AI Engineering` — was rank-1 for a fifth of everything,
// ahead of `Skills — Languages` on a Go requirement.
//
// caps.Catalogue then caps whatever cites one at Transferable, so those slots
// are spent on evidence the grader has already decided cannot score Strong.
// One is defensible; the tail is not. 17.8% of requirements gave a catalogue
// line two of the three slots and 3.2% gave it all three, which is a call made
// with no demonstration in front of the model at all. Splitting the pools
// guarantees at least k-1 demonstrations — the all-three case goes to zero and
// catalogue slots fall from 0.92 to 0.71 per requirement — while leaving the
// catalogue line reachable for what it genuinely answers: a degree, or a
// technology no bullet names.
//
// The catalogue line substitutes for the last demonstration rather than adding
// a slot, so k is the whole of what the grader sees.
func TopCandidates(q []float64, demo, catalogue []embed.Atom, k int) ([]embed.Scored, error) {
	out, err := embed.TopK(q, demo, k)
	if err != nil {
		return nil, err
	}
	cat, err := embed.TopK(q, catalogue, 1)
	if err != nil {
		return nil, err
	}
	if len(cat) == 0 {
		return out, nil
	}
	switch {
	case len(out) < k:
		out = append(out, cat[0])
	case cat[0].Sim > out[k-1].Sim:
		out[k-1] = cat[0]
	default:
		return out, nil
	}
	// Re-sorted because the list is presented to the model as a ranking, and a
	// substitution puts the new entry in the slot it displaced rather than the
	// one it earned.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Sim > out[j].Sim })
	return out, nil
}

// GradeRows runs stage 2 alone, for `gate typed --grade`.
func (e *Evaluator) GradeRows(ctx context.Context, id int, reqs []Requirement, cvIndex []embed.Atom) ([]Row, error) {
	return e.stage2(ctx, id, reqs, cvIndex)
}

func (e *Evaluator) stage2(ctx context.Context, id int, reqs []Requirement, cvIndex []embed.Atom) ([]Row, error) {
	texts := make([]string, len(reqs))
	for i, r := range reqs {
		texts[i] = r.Text
	}
	vecs, err := e.OL.Embed(ctx, texts, ollama.ModelEmbed)
	if err != nil {
		return nil, fmt.Errorf("stage 2 (embedding requirements): %w", err)
	}

	var demo, catalogue []embed.Atom
	for _, a := range cvIndex {
		if caps.Catalogue(a.Source) {
			catalogue = append(catalogue, a)
		} else {
			demo = append(demo, a)
		}
	}

	candidates := make([][]embed.Scored, len(reqs))
	var b strings.Builder
	for i := range reqs {
		candidates[i], err = TopCandidates(vecs[i], demo, catalogue, TopKCandidates)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			b.WriteString("\n\n")
		}
		tag := "nice-to-have"
		if reqs[i].MustHave {
			tag = "MUST"
		}
		fmt.Fprintf(&b, "R%d (%s): %s", i+1, tag, reqs[i].Text)
		for j, c := range candidates[i] {
			fmt.Fprintf(&b, "\n   %c) %s", letters[j], clip(c.Text, 200))
		}
	}

	system, err := e.prompt("p2-evidence.md")
	if err != nil {
		return nil, err
	}
	var out struct {
		Matches []match `json:"matches"`
	}
	if err := e.OL.Chat(ctx, ollama.Request{
		Model: e.Model, System: system, User: b.String(),
		Schema:  stage2Schema(),
		Options: ollama.Options{Temperature: 0, NumCtx: e.NumCtx, NumPredict: 1800},
		Timeout: e.Timeout, Label: "p2.evidence", ID: id,
	}, &out); err != nil {
		return nil, fmt.Errorf("stage 2 (evidence match): %w", err)
	}

	// Normalise to exactly one row per requirement, in order. The model can
	// skip, duplicate or renumber; the table downstream cannot.
	byReq := map[int]match{}
	for _, m := range out.Matches {
		if m.Req >= 1 && m.Req <= len(reqs) {
			if _, dup := byReq[m.Req]; !dup {
				byReq[m.Req] = m
			}
		}
	}

	rows := make([]Row, len(reqs))
	for i, r := range reqs {
		m, ok := byReq[i+1]
		if !ok {
			m = match{Pick: "none", SameTooling: "not_applicable", Note: "no grade returned"}
		}
		pickIdx := strings.Index(letters, m.Pick)
		if m.Pick == "" || m.Pick == "none" {
			pickIdx = -1
		}
		atomText, atomSource := "", ""
		if pickIdx >= 0 && pickIdx < len(candidates[i]) {
			atomText = candidates[i][pickIdx].Text
			atomSource = candidates[i][pickIdx].Source
		} else {
			pickIdx = -1
		}
		strength := caps.StrengthFrom(m.Pick, m.SameActivity, m.SameTooling, r.Text, atomText, atomSource)
		shadow := ""
		if r.Typed {
			// Shadow only: the patterns still grade. On 30 postings the terms find
			// technologies the patterns cannot (PostgreSQL, gRPC, Okta) and also
			// list generic items (CI/CD, APIs, E2E) that would demote true
			// matches, so they report until that is fixed.
			x := caps.StrengthFromTerms(m.Pick, m.SameActivity, m.SameTooling, atomText, atomSource, r.Terms)
			if x != strength {
				shadow = fmt.Sprintf("tooling: %q patterns %s, terms %v %s", clip(r.Text, 60), strength, r.Terms, x)
			}
		}

		// A Gap has no evidence to show even when the model picked a line —
		// printing the rejected candidate would read as support for the
		// requirement.
		shown := pickIdx
		if strength == caps.Gap {
			shown = -1
		}
		row := Row{
			Requirement: r.Text, MustHave: r.MustHave, Strength: strength,
			SameActivity: m.SameActivity, SameTooling: m.SameTooling,
			Evidence: "—", Note: m.Note, Shadow: shadow, Picked: atomText,
		}
		for _, c := range candidates[i] {
			row.Shown = append(row.Shown, c.Text)
		}
		if shown >= 0 {
			row.Evidence = candidates[i][shown].Text
			row.Sim = round(candidates[i][shown].Sim, 3)
			row.HasSim = true
		}
		rows[i] = row
	}
	return rows, nil
}

// Coverage is the continuous fit metric derived from the evidence table. It is
// what turns three integer buckets into a real ranking.
type Coverage struct {
	Coverage  float64 `json:"coverage"`
	MustCount int     `json:"must_count"`
}

// transferableWeight is the "how much do I discount a stack I have not used?"
// dial — raise it to chase adjacent stacks, lower it to hold out for
// exact-stack roles.
const transferableWeight = 0.6

func coverageMetric(rows []Row) Coverage {
	if len(rows) == 0 {
		return Coverage{}
	}
	weight := func(s string) float64 {
		switch s {
		case caps.Strong:
			return 1
		case caps.Transferable:
			return transferableWeight
		}
		return 0
	}
	avg := func(pool []Row) float64 {
		var sum float64
		for _, r := range pool {
			sum += weight(r.Strength)
		}
		return sum / float64(len(pool))
	}
	var must, nice []Row
	for _, r := range rows {
		if r.MustHave {
			must = append(must, r)
		} else {
			nice = append(nice, r)
		}
	}
	var cov float64
	switch {
	// 75/25 must/nice split, so uncovered nice-to-haves temper a perfect must
	// score. Pure must-coverage saturated at 1.0 and pinned strong fits to 5.0.
	case len(must) >= 2 && len(nice) > 0:
		cov = 0.75*avg(must) + 0.25*avg(nice)
	case len(must) >= 2:
		cov = avg(must)
	default:
		cov = avg(rows) // the JD tagged nearly everything nice-to-have
	}
	return Coverage{Coverage: round(cov, 3), MustCount: len(must)}
}

// clip mirrors the Node implementation's .slice(0, n) — UTF-16 code units, not
// bytes. See text.Clip.
func clip(s string, n int) string { return text.Clip(s, n) }
