package cover

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/llm/claude"
	"github.com/dsk1ra/snipe-cli/internal/llm/ollama"
	"github.com/dsk1ra/snipe-cli/internal/source/web"
)

const (
	Local  = "local"
	Claude = "claude"
)

// Input is one posting.
type Input struct {
	ID      int
	JD      string // cleaned
	URL     string
	Role    string
	Company string // given by the user; overrides what the posting says
	Listed  string // what the scorer or evaluator read, often "unknown"
	Web     bool
}

// Model answers a prompt, either to a schema or in prose.
type Model interface {
	JSON(ctx context.Context, label, system, user string, schema ollama.Schema, out any) error
	Text(ctx context.Context, label string, msgs []ollama.Message, seed int) (string, error)
}

// Writer writes letters with one backend.
type Writer struct {
	L       paths.Layout
	Cfg     *config.Config
	Model   Model
	Backend string
	Name    string // the model, for the record
	Web     *web.Client
	Drafts  int
	Log     func(format string, a ...any)
	Now     func() time.Time
}

func (w *Writer) log(format string, a ...any) {
	if w.Log != nil {
		w.Log(format, a...)
	}
}

func (w *Writer) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

func (w *Writer) prompt(name string) (string, error) { return config.PromptLines(w.L, name) }

// Point is one thing the posting asks for and the facts that answer it.
type Point struct {
	Asks  string   `json:"asks"`
	Facts []string `json:"facts"`
	Tell  string   `json:"tell"` // what to bring out of them
}

// Plan is what the letter will say, decided before any of it is worded.
//
// Ollama generates keys alphabetically, so the names put each choice after what
// it rests on: the musts before anything, a quote before the line made from it,
// the facts before what to tell of them.
type Plan struct {
	Musts []string `json:"a_musts"` // what the posting insists on
	Ask   string   `json:"ask"`     // the question the letter ends on
	Gap   struct {
		Nearest string `json:"nearest"`
		Term    string `json:"term"`
	} `json:"gap"`
	Opening struct {
		Quote   string `json:"evidence"` // a quote's id, or "JD"
		Line    string `json:"line"`     // what it says, in plain words
		Nearest string `json:"nearest"`  // the fact that shows such work done before
	} `json:"opening"`
	Points []Point `json:"points"`
	// Story is the applicant's own account that fits the posting best. It has a
	// slot of its own because a model choosing freely takes CV lines, which are
	// written to impress, over the stories, which are written to be told.
	Story struct {
		Asks string `json:"asks"`
		Fact string `json:"fact"`
	} `json:"story"`
	Thread string `json:"thread"`
}

// Letter is the finished text and where every part of it came from.
type Letter struct {
	ID         int      `json:"id"`
	Date       string   `json:"date"`
	Backend    string   `json:"backend"`
	Model      string   `json:"model"`
	Role       string   `json:"role"`
	Research   Research `json:"research"`
	Plan       Plan     `json:"plan"`
	Facts      []Fact   `json:"facts"` // the ones the plan used
	Paragraphs []string `json:"paragraphs"`
	// Cut holds sentences removed because no revision could source them, and
	// Issues what is left for the person to judge.
	Cut     []string `json:"cut,omitempty"`
	Issues  []Issue  `json:"issues,omitempty"`
	Seconds int      `json:"seconds"`
}

// Write runs every step for one posting. cached is research from an earlier
// letter for the same offer, or nil.
func (w *Writer) Write(ctx context.Context, in Input, cached *Research) (*Letter, error) {
	start := w.now()
	notes := LoadNotes(w.L)
	facts := Facts(w.Cfg, notes)
	if w.Backend == Local && len(notes.Plain) == 0 {
		w.log("no plain words in config/cover-letter.md, so this will sound like the CV; config/cover-letter.example.md shows how")
	}
	for _, p := range notes.Plain {
		if !slices.ContainsFunc(facts, func(f Fact) bool { return p.about(f.Where) }) {
			w.log("cover-letter.md: no job or project in cv.md is called %q, so its plain words go unused", p.Name)
		}
	}

	var r Research
	var err error
	switch {
	case cached != nil:
		r = *cached
		w.log("company research: reusing %d quotes about %s", len(r.Quotes), first(r.Company, "an unnamed employer"))
	case w.Backend == Claude:
		w.log("researching the company with Claude")
		var sys string
		if sys, err = w.prompt("cover-research-claude.md"); err == nil {
			r, err = claudeResearch(ctx, w.Name, sys, in, w.now())
		}
	default:
		w.log("reading the posting")
		r, err = w.research(ctx, in)
	}
	if err != nil {
		return nil, fmt.Errorf("research: %w", err)
	}

	w.log("planning the letter")
	plan, err := w.plan(ctx, in, facts, r)
	if err != nil {
		return nil, fmt.Errorf("plan: %w", err)
	}

	src := newSources(w.Cfg.CVRaw, facts, in.JD, r, in.Role)
	src.gap = plan.Gap.Term
	if ex, err := w.prompt("cover-example.md"); err == nil {
		_, letter, _ := strings.Cut(ex, exampleMark)
		src.samples = split(letter)
	}
	brief := w.brief(in, plan, facts, r)
	best, err := w.draft(ctx, in, brief, src)
	if err != nil {
		return nil, fmt.Errorf("draft: %w", err)
	}
	best, issues, err := w.polish(ctx, best, brief, src, facts, r)
	if err != nil {
		return nil, fmt.Errorf("revise: %w", err)
	}
	kept, removed := cut(best, issues)
	if len(kept) == 0 {
		return nil, fmt.Errorf("every draft made claims no source supports; try again or use another model")
	}
	issues = slices.DeleteFunc(issues, func(i Issue) bool { return i.False })
	return &Letter{
		ID: in.ID, Date: w.now().Format("2006-01-02"), Backend: w.Backend, Model: w.Name, Role: in.Role,
		Research: r, Plan: plan, Facts: used(plan, facts), Paragraphs: kept, Cut: removed, Issues: issues,
		Seconds: int(w.now().Sub(start).Seconds()),
	}, nil
}

func showQuotes(r Research) string {
	var b strings.Builder
	for _, q := range r.Quotes {
		fmt.Fprintf(&b, "%s (%s): %s\n", q.ID, q.About, q.Text)
	}
	if b.Len() == 0 {
		return "none\n"
	}
	return b.String()
}

func (w *Writer) plan(ctx context.Context, in Input, facts []Fact, r Research) (Plan, error) {
	sys, err := w.prompt("cover-plan.md")
	if err != nil {
		return Plan{}, err
	}
	// The grammar holds the plan to ids that exist. A skills row is not offered
	// as evidence: it says a tool is known, which is nothing to tell.
	var ids, quotes []string
	stories := []string{""}
	for _, f := range facts {
		switch f.ID[0] {
		case 'F', 'E':
			ids = append(ids, f.ID)
		case 'S':
			stories = append(stories, f.ID)
		}
	}
	quotes = append(quotes, "JD")
	for _, q := range r.Quotes {
		if aboutThem(r.Company, q.Text) {
			quotes = append(quotes, q.ID)
		}
	}
	var p Plan
	user := fmt.Sprintf("Role: %s\nCompany: %s\n\n## Posting\n%s\n\n## Facts about the applicant\n%s\n## Quotes about the company\n%s",
		in.Role, first(r.Company, "not named in the posting"), in.JD, list(facts), showQuotes(r))
	err = w.Model.JSON(ctx, "cover.plan", sys, user, object(
		ollama.F("a_musts", array(str(90), 2, 5)),
		ollama.F("ask", str(130)),
		ollama.F("gap", object(ollama.F("nearest", enum(append(stories, ids...)...)), ollama.F("term", str(60)))),
		ollama.F("opening", object(ollama.F("evidence", enum(quotes...)), ollama.F("line", str(200)), ollama.F("nearest", enum(ids...)))),
		ollama.F("points", array(object(
			ollama.F("asks", str(200)),
			ollama.F("facts", array(enum(ids...), 1, 2)),
			ollama.F("tell", str(300)),
		), 2, 2)),
		ollama.F("story", object(ollama.F("asks", str(200)), ollama.F("fact", enum(stories...)))),
		ollama.F("thread", str(240)),
	), &p)
	if err != nil {
		return Plan{}, err
	}
	p.tidy(in.JD, w.Cfg.CVRaw, w.Cfg.Aliases)
	return p, nil
}

// tidy drops what the plan got wrong in ways code can see: a fact used twice,
// and a gap that is not one. The evaluator has called Python missing from a CV
// that lists it, and a letter that apologises for a skill the applicant has is
// worse than one that says nothing.
func (p *Plan) tidy(jd, cv string, aliases map[string][]string) {
	seen := map[string]bool{p.Opening.Nearest: true}
	var points []Point
	for _, pt := range p.Points {
		pt.Facts = slices.DeleteFunc(slices.Clone(pt.Facts), func(id string) bool {
			was := seen[id]
			seen[id] = true
			return was
		})
		if len(pt.Facts) > 0 {
			points = append(points, pt)
		}
	}
	p.Points = points
	if !lacks(p.Gap.Term, jd, cv, aliases) {
		p.Gap.Term, p.Gap.Nearest = "", ""
	}
	if seen[p.Gap.Nearest] {
		p.Gap.Nearest = "" // told already
	}
}

// lacks reports whether a letter may say the applicant has no experience of a
// term: the posting names it and the CV has no word of it. One shared word is
// enough to say nothing. "Kubernetes environments" and "agentic development"
// are in no CV as phrases, and denying them to an employer who asked, when the
// CV lists Kubernetes and agentic workflows, is the worst line a letter can have.
func lacks(term, jd, cv string, aliases map[string][]string) bool {
	// The posting has to write it as a name, capitalised inside a sentence. The
	// plan has offered "existing infrastructure" as something the applicant lacks.
	t := strings.TrimSpace(loose(term))
	if t == "" || !regexp.MustCompile(`[\p{Ll},(/&+] ?`+regexp.QuoteMeta(strings.TrimSpace(term))+`\b`).MatchString(jd) || strings.ToLower(term) == term {
		return false
	}
	has := loose(cv)
	for _, forms := range aliases { // the posting's Golang is the CV's Go
		has += loose(strings.Join(forms, " "))
	}
	for _, w := range strings.Fields(t) {
		if len(w) > 2 && !plainWords[w] && strings.Contains(has, " "+w+" ") {
			return false
		}
	}
	return !strings.Contains(has, " "+t+" ")
}

// plainWords say nothing about what a term is about, so a CV having one is no
// reason to think it covers the term.
var plainWords = wordSet("and the for with from into over under than that this which when were been each more most data work team experience knowledge skills tools systems services software development engineering platform platforms environment environments framework frameworks based")

func used(p Plan, facts []Fact) []Fact {
	want := map[string]bool{p.Gap.Nearest: true, p.Story.Fact: true, p.Opening.Nearest: true}
	for _, pt := range p.Points {
		for _, id := range pt.Facts {
			want[id] = true
		}
	}
	var out []Fact
	for _, f := range facts {
		if want[f.ID] || f.ID[0] == 'M' {
			out = append(out, f)
		}
	}
	return out
}

// brief is everything the writer is shown. Only the facts the plan chose are in
// it: a writer holding the whole CV recites it.
//
// The facts go in as the CV words them, or as cover-letter.md does. Having the
// model retell each one first, as what was wrong, what was done and how it ended,
// read better and lied more: 1.7 false claims a letter against 0.2, because a
// blank marked "before" gets filled whether or not the fact has one.
func (w *Writer) brief(in Input, p Plan, facts []Fact, r Research) string {
	var b strings.Builder
	show := func(label, id string) {
		for _, f := range facts {
			if f.ID == id {
				fmt.Fprintf(&b, "  %s (%s): %s\n", label, f.Where, f.Text)
			}
		}
	}
	fmt.Fprintf(&b, "Role: %s\nCompany: %s\n\n## Posting\n%s\n\n## Plan\n\nOpening\n", in.Role,
		first(r.Company, "not named in the posting; write \"your team\""), clipWords(in.JD, 450))
	if p.Opening.Line != "" {
		fmt.Fprintf(&b, "  What is known about %s: %s\n", first(r.Company, "the work"), p.Opening.Line)
	}
	show("The nearest thing I have done", p.Opening.Nearest)
	for i, pt := range p.Points {
		fmt.Fprintf(&b, "\nPoint %d, for: %s\n", i+1, pt.Asks)
		for _, id := range pt.Facts {
			show("Fact", id)
		}
		fmt.Fprintf(&b, "  Tell: %s\n", pt.Tell)
	}
	if p.Story.Fact != "" {
		fmt.Fprintf(&b, "\nStory, to be told in full, for: %s\n", p.Story.Asks)
		show("Fact", p.Story.Fact)
	}
	if p.Gap.Term == "" {
		b.WriteString("\nGap: none. Say nothing about what the applicant lacks.\n")
	} else {
		fmt.Fprintf(&b, "\nGap, to be said in one plain sentence: the applicant has not worked with %s.\n", p.Gap.Term)
		show("The nearest thing", p.Gap.Nearest)
	}
	b.WriteString("\nClosing\n")
	for _, f := range facts {
		if f.ID[0] == 'M' {
			fmt.Fprintf(&b, "  %s.\n", f.Text)
		}
	}
	fmt.Fprintf(&b, "  The question: %s\n", p.Ask)
	return b.String()
}

var paraRe = regexp.MustCompile(`\n\s*\n`)

// body is a model's reply as paragraphs. Greetings, sign-offs and headings are
// added by code, so one the model wrote anyway is dropped.
func body(reply string) []string {
	if i := strings.LastIndex(reply, "</think>"); i >= 0 {
		reply = reply[i+len("</think>"):]
	}
	var out []string
	for _, p := range paraRe.Split(strings.ReplaceAll(reply, "\r", ""), -1) {
		p = strings.Join(strings.Fields(strings.ReplaceAll(p, "**", "")), " ")
		low := strings.ToLower(p)
		if p == "" || strings.HasPrefix(p, "#") || strings.HasPrefix(p, "---") ||
			strings.HasPrefix(low, "dear ") && len(p) < 60 ||
			len(p) < 80 && regexp.MustCompile(`(?i)^(kind|best|warm|yours|sincerely|regards|many thanks|here is|subject:)`).MatchString(p) {
			continue
		}
		// " — " is a habit of the model and a fault in the letter, and a comma
		// always reads. Cheaper to fix here than to ask for.
		p = strings.NewReplacer(" — ", ", ", "—", ", ", " – ", ", ", "’", "'", "“", `"`, "”", `"`).Replace(p)
		out = append(out, p)
	}
	return out
}

// exampleMark parts the worked example's brief from the letter written from it.
const exampleMark = "=== LETTER ==="

// writing is the conversation a draft answers: the rules, one worked example as
// a turn already taken, and the brief. The example's applicant and employer are
// invented, so anything of theirs that turns up in a letter is a name no source
// has, and check says so. A real letter of the applicant's in that place leaked
// its facts into the next one, where they were true and beside the point.
func (w *Writer) writing(brief string) ([]ollama.Message, error) {
	sys, err := w.prompt("cover-write.md")
	if err != nil {
		return nil, err
	}
	ex, err := w.prompt("cover-example.md")
	if err != nil {
		return nil, err
	}
	msgs := []ollama.Message{{Role: "system", Content: sys}}
	if b, letter, ok := strings.Cut(ex, exampleMark); ok {
		msgs = append(msgs,
			ollama.Message{Role: "user", Content: strings.TrimSpace(b)},
			ollama.Message{Role: "assistant", Content: strings.TrimSpace(letter)})
	}
	return append(msgs, ollama.Message{Role: "user", Content: brief}), nil
}

// draft writes several letters from the one brief and keeps the best. The
// faults code can count decide; between letters with equally few, the model
// reads them as the hiring manager would.
func (w *Writer) draft(ctx context.Context, in Input, brief string, src sources) ([]string, error) {
	msgs, err := w.writing(brief)
	if err != nil {
		return nil, err
	}
	type cand struct {
		ps     []string
		weight int
	}
	var cs []cand
	for i := range max(1, w.Drafts) {
		w.log("writing draft %d of %d", i+1, max(1, w.Drafts))
		reply, err := w.Model.Text(ctx, "cover.write", msgs, i+1)
		if err != nil {
			return nil, err
		}
		if ps := body(reply); len(ps) > 0 {
			cs = append(cs, cand{ps, weight(check(ps, src))})
		}
	}
	if len(cs) == 0 {
		return nil, fmt.Errorf("the model wrote nothing")
	}
	slices.SortStableFunc(cs, func(a, b cand) int { return a.weight - b.weight })
	// Two faults is one revision's work, so it is not worth losing a better
	// letter over.
	n := 1
	for n < len(cs) && cs[n].weight <= cs[0].weight+2 {
		n++
	}
	if n == 1 {
		return cs[0].ps, nil
	}
	sys, err := w.prompt("cover-choose.md")
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Role: %s\n\n## Posting\n%s\n", in.Role, clipWords(in.JD, 300))
	for i, c := range cs[:n] {
		fmt.Fprintf(&b, "\n## Letter %d\n%s\n", i+1, strings.Join(c.ps, "\n\n"))
	}
	var pick struct {
		Best int    `json:"best"`
		Why  string `json:"a_why"`
	}
	if err := w.Model.JSON(ctx, "cover.choose", sys, b.String(), object(ollama.F("a_why", str(300)), ollama.F("best", integer)), &pick); err != nil {
		return nil, err
	}
	if pick.Best < 1 || pick.Best > n {
		pick.Best = 1
	}
	return cs[pick.Best-1].ps, nil
}

const maxRevisions = 3

// polish checks a letter, has it revised, and keeps a revision only when it has
// fewer faults than what it replaces.
func (w *Writer) polish(ctx context.Context, ps []string, brief string, src sources, facts []Fact, r Research) ([]string, []Issue, error) {
	sys, err := w.prompt("cover-revise.md")
	if err != nil {
		return nil, nil, err
	}
	verdicts := map[string]string{}
	faults := func(ps []string) ([]Issue, error) {
		issues := check(ps, src)
		more, err := w.verify(ctx, ps, facts, r, src, verdicts)
		return append(issues, more...), err
	}
	issues, err := faults(ps)
	if err != nil {
		return nil, nil, err
	}
	for i := 0; i < maxRevisions && len(issues) > 0; i++ {
		w.log("fixing %d problem(s)", len(issues))
		var b strings.Builder
		b.WriteString(brief + "\n\n## The letter\n" + strings.Join(ps, "\n\n") + "\n\n## Problems to fix\n")
		for n, is := range issues {
			if is.Sentence != "" {
				fmt.Fprintf(&b, "%d. %q\n   This sentence %s.\n", n+1, is.Sentence, is.Problem)
			} else {
				fmt.Fprintf(&b, "%d. Whole letter: %s.\n", n+1, is.Problem)
			}
		}
		reply, err := w.Model.Text(ctx, "cover.revise", []ollama.Message{{Role: "system", Content: sys}, {Role: "user", Content: b.String()}}, i+1)
		if err != nil {
			return nil, nil, err
		}
		next := body(reply)
		if len(next) == 0 {
			break
		}
		left, err := faults(next)
		if err != nil {
			return nil, nil, err
		}
		if weight(left) < weight(issues) {
			ps, issues = next, left
		}
	}
	return ps, issues, nil
}

// omits is a complaint that a sentence does not say everything. The prompt says
// that is not wrong, and the model reports it all the same.
var omits = regexp.MustCompile(`(?i)^(it |the sentence )?(omits|leaves out|does not (mention|include)|fails to mention)\b`)

// verify is the second read: what each sentence claims against the whole CV and
// every quote. It catches what code cannot, work moved to the wrong project or
// a result nobody measured. Its word is not enough to cut a sentence, only to
// ask for a fix and, failing that, to tell the person.
//
// verdicts carries answers between rounds, so a revision pays for the sentences
// it changed.
func (w *Writer) verify(ctx context.Context, ps []string, facts []Fact, r Research, src sources, verdicts map[string]string) ([]Issue, error) {
	if w.Backend == Claude {
		return nil, nil
	}
	var todo []string
	for _, p := range ps {
		for _, s := range split(p) {
			if _, ok := verdicts[s]; !ok {
				todo = append(todo, s)
			}
		}
	}
	if len(todo) > 0 {
		sys, err := w.prompt("cover-verify.md")
		if err != nil {
			return nil, err
		}
		w.log("checking %d sentence(s) against the sources", len(todo))
		var b strings.Builder
		fmt.Fprintf(&b, "## Facts about the applicant\n%s\n## Quotes about %s\n%s\n## Posting\n%s\n\n## Sentences\n",
			list(facts), first(r.Company, "the company"), showQuotes(r), clipWords(src.posting, 450))
		for i, s := range todo {
			fmt.Fprintf(&b, "%d. %s\n", i+1, s)
		}
		var got struct {
			Sentences []struct {
				Claim  string `json:"claim"`
				N      int    `json:"n"`
				Source string `json:"source"`
				Wrong  string `json:"wrong"`
			} `json:"sentences"`
		}
		if err := w.Model.JSON(ctx, "cover.verify", sys, b.String(), object(
			ollama.F("sentences", array(object(
				ollama.F("claim", enum("applicant", "company", "neither")),
				ollama.F("n", integer),
				ollama.F("source", str(40)),
				ollama.F("wrong", str(160)),
			), len(todo), len(todo))),
		), &got); err != nil {
			return nil, err
		}
		for _, s := range todo {
			verdicts[s] = ""
		}
		for _, v := range got.Sentences {
			if v.N < 1 || v.N > len(todo) || v.Claim == "neither" {
				continue
			}
			switch wrong := strings.TrimSpace(v.Wrong); {
			case omits.MatchString(wrong):
			case wrong != "" && !strings.EqualFold(wrong, "none"):
				verdicts[todo[v.N-1]] = "says something the sources do not: " + strings.TrimSuffix(wrong, ".")
			case strings.EqualFold(strings.TrimSpace(v.Source), "none"):
				verdicts[todo[v.N-1]] = "makes a claim no source supports"
			}
		}
	}
	var out []Issue
	for _, p := range ps {
		for _, s := range split(p) {
			if v := verdicts[s]; v != "" {
				out = append(out, Issue{Sentence: s, Problem: v})
			}
		}
	}
	return out, nil
}

// LocalModel answers through Ollama.
type LocalModel struct {
	OL   *ollama.Client
	Name string
	ID   int
}

// localCtx is one size for every call. Ollama reloads a model whose context
// size changes, which costs more than the memory a short prompt wastes.
const localCtx = 12288

func (m LocalModel) JSON(ctx context.Context, label, system, user string, schema ollama.Schema, out any) error {
	return m.OL.Chat(ctx, ollama.Request{
		Model: m.Name, System: system, User: user, Schema: schema, NoThink: true,
		Options: ollama.Options{Temperature: 0, NumCtx: localCtx, NumPredict: 1800},
		Timeout: 5 * time.Minute, Label: label, ID: m.ID,
	}, out)
}

// Text is the one place in the pipeline that does not run at temperature 0:
// drafts from one brief have to differ for choosing between them to mean
// anything. The seed keeps a rerun identical.
func (m LocalModel) Text(ctx context.Context, label string, msgs []ollama.Message, seed int) (string, error) {
	temp := 0.8
	if label != "cover.write" {
		temp = 0.3
	}
	return m.OL.Text(ctx, ollama.Request{
		Model: m.Name, Messages: msgs, NoThink: true,
		Options: ollama.Options{Temperature: temp, NumCtx: localCtx, NumPredict: 900, Seed: seed},
		Timeout: 5 * time.Minute, Label: label, ID: m.ID,
	})
}

// ClaudeModel answers through the claude CLI, with no tools.
type ClaudeModel struct{ Name string }

func (m ClaudeModel) JSON(ctx context.Context, _, system, user string, schema ollama.Schema, out any) error {
	return claude.JSON(ctx, claude.Request{Model: m.Name, System: system, User: user, Schema: schema, Timeout: 5 * time.Minute}, out)
}

// Text folds the worked example into the prompt: print mode takes one message.
func (m ClaudeModel) Text(ctx context.Context, label string, msgs []ollama.Message, _ int) (string, error) {
	var out struct {
		Letter string `json:"letter"`
	}
	system, user := msgs[0].Content, msgs[len(msgs)-1].Content
	if len(msgs) == 4 {
		system += "\n\n# Example brief, for an invented applicant\n\n" + msgs[1].Content + "\n\n# The letter written from it\n\n" + msgs[2].Content
	}
	err := m.JSON(ctx, label, system, user, object(ollama.F("letter", ollama.Obj(ollama.F("type", "string")))), &out)
	return out.Letter, err
}
