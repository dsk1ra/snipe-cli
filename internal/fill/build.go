package fill

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dsk1ra/snipe-cli/internal/cvselect"
	"github.com/dsk1ra/snipe-cli/internal/latex"
	"github.com/dsk1ra/snipe-cli/internal/text"
)

// Opts are the density knobs the page-fit ladder turns. 0 means "no cap".
type Opts struct {
	MaxSkills      int
	MaxBullets     int // per role
	MaxProjBullets int // per project
	TargetRole     string
	CVText         string // cv.md, for grounding curated skill items
	JDText         string // the posting the skills block is ranked against
	// Aliases and Concepts are config/skills.yml's (aliases keyed by the cv.md
	// item lowercased). Nil leaves only cv.md's own spellings.
	Aliases, Concepts map[string][]string
}

func clamp[T any](xs []T, n int) []T {
	if n > 0 && len(xs) > n {
		return xs[:n]
	}
	return xs
}

// ── matching ─────────────────────────────────────────────────────────────────

var nonWord = regexp.MustCompile(`[^a-z0-9 ]`)

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(nonWord.ReplaceAllString(strings.ToLower(s), " ")) {
		out[w] = true
	}
	return out
}

func jaccard(a, b string) float64 {
	sa, sb := wordSet(a), wordSet(b)
	inter := 0
	for w := range sa {
		if sb[w] {
			inter++
		}
	}
	union := len(sa)
	for w := range sb {
		if !sa[w] {
			union++
		}
	}
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func matchProject(jsonName, cvName string) bool {
	j, c := strings.ToLower(jsonName), strings.ToLower(cvName)
	if strings.Contains(c, text.Clip(j, 20)) {
		return true
	}
	return jaccard(j, c) >= 0.35
}

// matchCompany refuses an empty side.
//
// `”.includes(”)` and `x.includes(”)` are both true, so a cv.md entry whose
// company failed to parse used to match the FIRST model entry — and every
// employer after it rendered the same bullets.
func matchCompany(jsonCompany, cvCompany string) bool {
	j, c := lower(jsonCompany), lower(cvCompany)
	if j == "" || c == "" {
		return false
	}
	return j == c || strings.Contains(c, j) || strings.Contains(j, c)
}

// ── list plumbing ────────────────────────────────────────────────────────────

// itemList wraps items in the template's list macros, or renders nothing.
//
// `\begin{itemize}\end{itemize}` with no \item is a LaTeX error ("Something's
// wrong--perhaps a missing \item"), not the harmless empty <ul> the HTML
// template used to emit. Every list the density ladder can empty goes through
// here, so an entry whose bullets are all trimmed away renders as a bare heading
// rather than failing the whole compile.
func itemList(items []string) string {
	var kept []string
	for _, it := range items {
		if it != "" {
			kept = append(kept, it)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	const indent = "      "
	return "\n" + indent + "\\resumeItemListStart\n" + strings.Join(kept, "\n") + "\n" + indent + "\\resumeItemListEnd"
}

func joinPipe(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, ` $|$ `)
}

// ── Experience ───────────────────────────────────────────────────────────────

// BuildExperience renders ALL companies, reverse-chronological.
//
// UK CV convention, and the CV itself is the source of truth for the company
// list and its order — never reordered or silently dropped by the model. The
// model only supplies (or fails to supply, in which case the CV's own stand)
// bullets per company.
func BuildExperience(cvExp []Exp, jsonExp []ContentExp, maxBullets int) string {
	tex, _ := buildExperience(cvExp, jsonExp, maxBullets)
	return tex
}

// buildExperience also returns the bullets it printed, the skills block's
// evidence: only the bullets that survive maxBullets count.
func buildExperience(cvExp []Exp, jsonExp []ContentExp, maxBullets int) (string, []string) {
	var shown []string
	ordered := append([]Exp{}, cvExp...)
	// Compared rather than subtracted: two "Present" entries are +Inf on both
	// sides, and Infinity - Infinity is NaN, which V8 treats as "equal" and so
	// leaves in place. A stable sort on `>` does the same without the NaN.
	sort.SliceStable(ordered, func(i, j int) bool {
		return cvselect.PeriodEnd(ordered[i].Period) > cvselect.PeriodEnd(ordered[j].Period)
	})

	var out []string
	for _, e := range ordered {
		bullets := e.Bullets
		for _, je := range jsonExp {
			if matchCompany(je.Company, e.Company) && (je.Role == "" || strings.EqualFold(je.Role, e.Role)) {
				bullets = je.Bullets
				break
			}
		}
		// Capped per role — applies to model-provided AND cv-backfilled entries —
		// so the page-fit ladder reduces depth uniformly without gutting any one
		// role. Bullets are already ordered most-relevant-first.
		var items []string
		for _, b := range clamp(bullets, maxBullets) {
			shown = append(shown, b)
			items = append(items, "        \\resumeItem{"+latex.Escape(b)+"}")
		}
		// Company/period on the bold line, role/location italic underneath — the
		// template's own \resumeSubheading shape. The HTML template welded all
		// four onto one line because three stacked <div>s cost 51px a role; LaTeX
		// stacks two at 0.97\textwidth for far less, so the two-line form stands.
		out = append(out, fmt.Sprintf("    \\resumeSubheading\n      {%s}{%s}\n      {%s}{%s}%s",
			latex.Escape(e.Company), latex.Escape(e.Period),
			latex.Escape(e.Role), latex.Escape(e.Location), itemList(items)))
	}
	return strings.Join(out, "\n"), shown
}

// ── Projects ─────────────────────────────────────────────────────────────────

var (
	schemeRe  = regexp.MustCompile(`(?i)^https?://`)
	stripHost = regexp.MustCompile(`(?i)^https?://|^www\.`)
	ghRe      = regexp.MustCompile(`(?i)^github\.com/(.+)$`)
	dotRunRe  = regexp.MustCompile(`\.\.\s`)
)

// absoluteURL: cv.md writes repo URLs bare ("github.com/dsk1ra/snipe-cli"). An
// href without a scheme resolves against the local file and points nowhere.
func absoluteURL(url string) string {
	s := strings.TrimSpace(url)
	if schemeRe.MatchString(s) {
		return s
	}
	return "https://" + s
}

// shortRepo drops the host for github.com.
//
// `github.com/Drakon4ik-Coder/okta-dashboard-back` is the longest string on the
// page, and the header already carries the GitHub profile. Any other host keeps
// its name, because there the domain is the information.
func shortRepo(url string) string {
	s := stripHost.ReplaceAllString(url, "")
	s = stripHost.ReplaceAllString(s, "")
	if m := ghRe.FindStringSubmatch(s); m != nil {
		return strings.TrimSuffix(m[1], "/")
	}
	return s
}

// BuildProjects renders the selected projects, keeping the CV's own metadata.
//
// The model supplies which projects and (optionally) tailored bullets or a
// description; the tech line, period, badge and repo URL always come from cv.md.
func BuildProjects(cvProjects []Project, sel []ProjectPick, maxProjBullets int) string {
	tex, _ := buildProjects(cvProjects, sel, maxProjBullets)
	return tex
}

// buildProjects also returns the text it printed (bullets or description, plus
// each tech line), the skills block's evidence.
func buildProjects(cvProjects []Project, sel []ProjectPick, maxProjBullets int) (string, []string) {
	var shown []string
	type chosen struct {
		cv          Project
		description string
		bullets     []string
	}
	var picks []chosen
	if len(sel) > 0 {
		taken := map[int]bool{}
		for _, s := range sel {
			if strings.TrimSpace(s.Name) == "" {
				continue
			}
			for i, p := range cvProjects {
				if matchProject(s.Name, p.Name) {
					if !taken[i] {
						taken[i] = true
						picks = append(picks, chosen{p, s.Description, clamp(s.Bullets, maxProjBullets)})
					}
					break
				}
			}
		}
	} else {
		for _, p := range clamp(cvProjects, 4) {
			picks = append(picks, chosen{cv: p})
		}
	}

	var out []string
	for _, c := range picks {
		// The repo is a link, not text. A reviewer who wants to check a claim
		// should not have to retype a URL off a PDF — and the tech line is the
		// only place the CV offers one per project.
		repoTex := ""
		if c.cv.URL != "" {
			repoTex = fmt.Sprintf(`\href{%s}{\underline{%s}}`,
				latex.EscapeURL(absoluteURL(c.cv.URL)), latex.Escape(shortRepo(c.cv.URL)))
		}
		techLine := joinPipe(latexOrEmpty(c.cv.Tech), repoTex)

		// Bullets when the writer supplies them, one paragraph otherwise.
		//
		// The paragraph was the only shape for a long time, and it is where the
		// candidate's most distinctive evidence was going to die. Projects hold 24
		// of this CV's 33 selectable atoms and most of what a reviewer called a
		// differentiator, and squashing five selected bullets into a 35-55 word
		// blurb physically cannot carry them: measured against the Opus labels,
		// every differentiator lost on a sampled offer was a project bullet, and
		// differentiator_coverage sat at 0.17-0.50 while every falsity metric read
		// perfect. A list costs vertical space, which is what the density ladder is
		// for; losing the evidence costs the application.
		var body []string
		shown = append(shown, c.cv.Tech)
		if len(c.bullets) > 0 {
			for _, b := range c.bullets {
				shown = append(shown, b)
				body = append(body, "        \\resumeItem{"+latex.Escape(b)+"}")
			}
		} else {
			text := strings.TrimSpace(c.description)
			if text == "" {
				// Joining two bullets with a bare space runs two sentences together
				// with no separator.
				text = dotRunRe.ReplaceAllString(strings.Join(clamp(c.cv.Bullets, 2), ". "), ". ")
			}
			shown = append(shown, text)
			body = append(body, "        \\resumeItem{"+latex.Escape(text)+"}")
		}
		if techLine != "" {
			body = append(body, "        \\resumeTechLine{"+techLine+"}")
		}

		head := joinPipe(`\textbf{`+latex.Escape(c.cv.Name)+`}`, emphOrEmpty(c.cv.Badge))
		out = append(out, fmt.Sprintf("    \\resumeProjectHeading\n      {%s}{%s}%s",
			head, latex.Escape(c.cv.Period), itemList(body)))
	}
	return strings.Join(out, "\n"), shown
}

func latexOrEmpty(s string) string {
	if s == "" {
		return ""
	}
	return latex.Escape(s)
}

func emphOrEmpty(s string) string {
	if s == "" {
		return ""
	}
	return `\emph{` + latex.Escape(s) + `}`
}

// ── Education ────────────────────────────────────────────────────────────────

// labelled bolds up to the colon so the label reads as a heading for its row —
// "Achievement: 2nd place out of 24 teams". Bounded at 20 characters so a line
// that merely contains a colon mid-sentence is not carved up at it.
var labelRe = regexp.MustCompile(`^([^:]{1,20}):\s*([\s\S]*)$`)

func labelled(line string) string {
	if m := labelRe.FindStringSubmatch(line); m != nil {
		return `\textbf{` + latex.Escape(m[1]) + `:} ` + latex.Escape(m[2])
	}
	return latex.Escape(line)
}

var (
	emDashRe     = regexp.MustCompile(`\s*—\s*`)
	keyModulesRe = regexp.MustCompile(`(?i)^key modules\s*:`)
)

// BuildEducation renders the degrees, rewriting "Key Modules:" to the model's
// JD-relevant subset when it supplied one. Without the field the CV's own
// modules pass through verbatim.
func BuildEducation(edu []Edu, selectedModules []string, certs []Cert) string {
	var sel []string
	if len(selectedModules) > 0 {
		sel = selectedModules
	}
	// Certifications ride the last education entry as one more line. Their own
	// section cost a heading and a rule to carry two lines of content. Name and
	// year only — the awarding body repeats what the name already says.
	certLine := ""
	if len(certs) > 0 {
		var parts []string
		for _, c := range certs {
			parts = append(parts, joinNonEmpty(", ", c.Name, c.Year))
		}
		certLine = "Certifications: " + strings.Join(parts, " • ")
	}

	var out []string
	for i, e := range edu {
		// The degree line is "<Degree> — <Classification>"; splitting on the dash
		// and keeping [0] threw the classification away, so "First Class Honours
		// (80+ average)" — the strongest single credential a recent graduate has —
		// never reached the PDF.
		degreeMain := strings.TrimSpace(emDashRe.ReplaceAllString(e.Degree, " — "))

		var lines []string
		for _, line := range e.Extra {
			if sel != nil && keyModulesRe.MatchString(line) {
				line = "Key Modules: " + strings.Join(sel, ", ")
			}
			if strings.TrimSpace(line) != "" {
				lines = append(lines, line)
			}
		}
		if i == len(edu)-1 && certLine != "" {
			lines = append(lines, certLine)
		}

		var items []string
		for _, line := range lines {
			items = append(items, "        \\resumeItem{"+labelled(line)+"}")
		}
		// One row per line, not all of them joined with " • ". A CTF placing that
		// trails five module names behind a bullet separator reads as a footnote to
		// the module list; on its own row with its label in bold it reads as a
		// result.
		out = append(out, fmt.Sprintf("    \\resumeSubheading\n      {%s}{%s}\n      {%s}{}%s",
			latex.Escape(degreeMain), latex.Escape(e.Period), latex.Escape(e.School), itemList(items)))
	}
	return strings.Join(out, "\n")
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

// ── Skills ───────────────────────────────────────────────────────────────────

var langCatRe = regexp.MustCompile(`(?i)^languages`)

// ResolveSkills decides which skill rows render.
//
// Anything the model picks is matched back to a real CV category, so the
// canonical name is used and invented categories are dropped. Curated items are
// grounded against cv.md; an empty items string falls back to the category's
// full CV items, so a bare category name still renders correctly.
func ResolveSkills(allRows []SkillRow, c Content, maxCount int, cvText string) []SkillRow {
	var resolved []SkillRow
	has := func(cat string) bool {
		for _, r := range resolved {
			if r.Category == cat {
				return true
			}
		}
		return false
	}
	// The model's category names are fuzzy; the CV's are canonical. First word,
	// case-insensitive, as a substring of the CV's category.
	findRow := func(name string) *SkillRow {
		key := strings.Split(lower(name), " ")[0]
		for i := range allRows {
			if strings.Contains(strings.ToLower(allRows[i].Category), key) {
				return &allRows[i]
			}
		}
		return nil
	}

	if picks, isArray := c.skills(); isArray {
		for _, s := range picks {
			name := strings.TrimSpace(s.Category)
			if name == "" {
				continue
			}
			cvRow := findRow(name)
			if cvRow == nil {
				continue // drop categories not in the CV
			}
			items := cvRow.Items
			if strings.TrimSpace(s.Items) != "" {
				items = GroundSkillItems(strings.TrimSpace(s.Items), cvRow.Items, cvText)
			}
			if !has(cvRow.Category) {
				resolved = append(resolved, SkillRow{cvRow.Category, items})
			}
		}
	} else {
		for _, name := range c.SelectedSkills {
			if r := findRow(name); r != nil {
				resolved = append(resolved, *r)
			}
		}
	}

	// Languages is not the model's to drop. It omitted it from the Neo4j CV whose
	// first requirement was "strong TypeScript / JavaScript" — leaving the shipped
	// skills block with no language row at all, the one row every ATS scans.
	for i := range allRows {
		if langCatRe.MatchString(allRows[i].Category) {
			if !has(allRows[i].Category) {
				resolved = append([]SkillRow{allRows[i]}, resolved...)
			}
			break
		}
	}

	// Keep the model's curation as priority. When it under-delivers, PAD with the
	// remaining CV categories verbatim up to the target — never dump every
	// category, which is the "everything stuffed in" symptom this replaced.
	target := maxCount
	if target == 0 {
		target = 6
	}
	if len(resolved) == 0 {
		resolved = clamp(allRows, target)
	} else if len(resolved) < min(4, target) {
		for _, r := range allRows {
			if len(resolved) >= target {
				break
			}
			if !has(r.Category) {
				resolved = append(resolved, r)
			}
		}
	}
	return clamp(resolved, maxCount)
}

// maxSkillRows caps the block after filtering: a page with few proven skills
// reads better with three true rows than six padded ones.
const maxSkillRows = 4

var parenRe = regexp.MustCompile(`\(([^)]*)\)`)

// skillParts splits an item into its base alternatives (sides of a spaced
// slash), its parenthesised names, and its parenthesised prose.
//
// A name starts with a capital or a digit, or carries one; "working knowledge"
// does not. Duplicates phase3.expandSkillItem's rule because phase3 imports
// fill. ponytail: keep the two in step; move to a shared package if a third
// caller appears.
func skillParts(item string) (alts, names, prose []string) {
	base := parenRe.ReplaceAllStringFunc(item, func(m string) string {
		for _, p := range strings.Split(m[1:len(m)-1], ",") {
			p = strings.TrimSpace(p)
			switch {
			case p == "":
			case unicode.IsUpper([]rune(p)[0]) || strings.ContainsAny(p, "0123456789"):
				names = append(names, p)
			default:
				prose = append(prose, p)
			}
		}
		return " "
	})
	for _, f := range strings.Split(strings.Join(strings.Fields(base), " "), " / ") {
		if f = strings.TrimSpace(f); f != "" {
			alts = append(alts, f)
		}
	}
	return
}

// skillForms are the spellings that count as a page proving an item: each base
// alternative and each parenthesised name ("AWS (EKS, EC2, S3)" is proven by
// EKS alone).
func skillForms(item string) []string {
	alts, names, _ := skillParts(item)
	return append(alts, names...)
}

// skillKey is the dedupe key: lowercase, one trailing s dropped, so "AWS" never
// prints twice and "code reviews" meets "code review".
func skillKey(f string) string {
	f = strings.ToLower(strings.TrimSpace(f))
	if len(f) >= 4 && strings.HasSuffix(f, "s") && !strings.HasSuffix(f, "ss") {
		f = f[:len(f)-1]
	}
	return f
}

// reduceItem prints an item as its usable forms only (ok says which). The
// base keeps its parenthesis when printed with a proven name or caveat:
// "CI/CD (GitHub Actions)"; with no proven base only the proven names print;
// "OAuth 2.0 / OIDC" keeps the sides that pass. Printed forms are returned so
// the caller can mark them seen. The HP and Constructor CVs printed
// "AWS, AWS (EKS, Lambda, DynamoDB...)" because whole items were kept or added.
func reduceItem(item string, ok func(string) bool) (string, []string) {
	alts, names, prose := skillParts(item)
	var base, keptNames, printed []string
	for _, a := range alts {
		if ok(a) {
			base = append(base, a)
		}
	}
	for _, n := range names {
		if ok(n) {
			keptNames = append(keptNames, n)
		}
	}
	printed = append(append(printed, base...), keptNames...)
	if len(base) == 0 {
		return strings.Join(keptNames, ", "), printed
	}
	out := strings.Join(base, " / ")
	if in := append(keptNames, prose...); len(in) > 0 {
		out += " (" + strings.Join(in, ", ") + ")"
	}
	return out, printed
}

// OnPage reports whether any form of item is a whole word or phrase of evidence.
// RE2 has no lookaround, so the boundary is consumed: a non-alphanumeric (or the
// edge) either side, and no "+" or "#" after, so "C" is not found in "C++" or
// "C#" and "SQL" not in "PostgreSQL". A trailing "s" is tolerated, because
// "code reviews" otherwise fails to prove "code review".
// ponytail: a lowercase "go" in prose still proves Go; fix with a case-sensitive
// match for short items if it shows up in real CVs.
func OnPage(item, evidence string) bool {
	for _, f := range skillForms(item) {
		if onPageForm(f, evidence) {
			return true
		}
	}
	return false
}

// onPageForm is OnPage for one form. A space and a hyphen are the same here:
// "zero-trust" proves Zero Trust.
func onPageForm(f, evidence string) bool {
	q := strings.NewReplacer(" ", "[ -]+", "-", "[ -]+").Replace(regexp.QuoteMeta(f))
	re, err := regexp.Compile(`(?i)(?:^|[^a-z0-9])` + q + `s?(?:$|[^a-z0-9+#])`)
	return err == nil && re.MatchString(evidence)
}

// maxRowItems is phase3.SkillItems: no row prints more than this many.
const maxRowItems = 7

// rowChars is how many characters of a skills row fit on one line: in the
// template's \small list, rows of 101 fitted and one of 106 wrapped.
const rowChars = 101

// EvidencedSkills keeps only the picks the page itself proves, puts Languages
// first and caps the block at maxSkillRows (or maxRows when smaller and
// positive). It is the block when there is no posting to rank by; with one,
// rankSkills builds it.
//
// Across 5 CVs 44 of 116 printed keywords appeared nowhere else on the page:
// Okta stayed after its bullet was dropped, and a "Testing & Ways of Working"
// row was backed by no bullet at all.
func EvidencedSkills(picks []SkillRow, evidence []string, maxRows int) []SkillRow {
	ev := strings.Join(evidence, "\n")
	var kept []SkillRow
	seen := map[string]bool{}
	ok := func(f string) bool { return !seen[skillKey(f)] && onPageForm(f, ev) }
	for _, r := range picks {
		var items []string
		for _, it := range splitItems(r.Items) {
			out, printed := reduceItem(strings.TrimSpace(it), ok)
			for _, f := range printed {
				seen[skillKey(f)] = true
			}
			if out != "" {
				items = append(items, out)
			}
		}
		if len(items) > 0 {
			kept = append(kept, SkillRow{r.Category, strings.Join(items, ", ")})
		}
	}
	limit := maxSkillRows
	if maxRows > 0 && maxRows < limit {
		limit = maxRows
	}
	languagesFirst(kept)
	return clamp(kept, limit)
}

// The ranked block's size. Blind judges called a proven block thin under 16
// items, and stuffed by the items the posting does not name rather than by its
// size: most blocks with 18 or more such items (docs/ledgers/SKILLS-BLOCK.md). So it
// fills to 16, and only items the posting names take it further.
const (
	skillTarget = 16
	rankedRows  = 5
)

// rankSkills builds the block when there is a posting to rank by. Every cv.md
// item a shown bullet or tech line proves is a candidate, scored by why it
// belongs:
//
//	8  the posting names it, in cv.md's spelling or an approved alias
//	4  a skills.yml concept the posting uses covers it
//	2  a bullet proves it
//	1  only a project's tech line does
//
// Named items always print, past every cap but the ladder's row cap; covered
// ones print within the caps. The rest fill the block to skillTarget, best
// first and in cv.md order on a tie, in at most rankedRows rows (or
// opt.MaxSkills when smaller) of maxRowItems, and none may wrap its row onto a
// second line: wrapped rows left one or two items alone on a line and cost
// bullets in the refill. A row left with one item takes its next best, or goes unless the posting named that item, and
// its place goes to the next best item in a row that stayed; Languages always
// stays. Rows keep cv.md's order with Languages first, and inside a row the
// named items lead, which judges preferred 31 to 6.
//
// An item the posting names only by an alias prints in the posting's spelling:
// the page proves the cv.md item, and the alias is a spelling the person has
// approved as the same skill. The selector's picks play no part: picked
// blind to the page, they left 79% of blocks under 16 items once the page
// filter took out what the page did not prove.
func rankSkills(master []SkillRow, evidence []string, tech map[string]bool, opt Opts) []SkillRow {
	jd := opt.JDText
	ev := strings.Join(evidence, "\n")
	var bl []string
	for _, e := range evidence {
		if !tech[e] {
			bl = append(bl, e)
		}
	}
	bev := strings.Join(bl, "\n")
	covered := map[string]bool{}
	for c, its := range opt.Concepts {
		if onPageForm(c, jd) || onPageForm(skillKey(c), jd) {
			for _, it := range its {
				covered[strings.ToLower(strings.TrimSpace(it))] = true
			}
		}
	}

	type cand struct {
		row, score int
		text       string
		keys       []string
	}
	var cands []cand
	for ri, r := range master {
		for _, it := range splitItems(r.Items) {
			it = strings.TrimSpace(it)
			li := strings.ToLower(it)
			own := skillForms(it)
			// Aliases are keyed by the item or by one of its forms (skills.yml's
			// "Resilience4j", an accepted respelling of "EKS"). One that shortens
			// or lengthens its key ("Kafka" for "Apache Kafka") is a form the page
			// can prove the item by. Any names the item when the posting uses it;
			// only one keyed by the whole item may respell it, or "relational
			// databases", RDS's alias, would print in place of all of AWS.
			forms := slices.Clone(own)
			spell, named := "", false
			lookup := []string{li}
			for _, f := range own {
				if lf := strings.ToLower(f); lf != li {
					lookup = append(lookup, lf)
				}
			}
			for _, k := range lookup {
				for _, a := range opt.Aliases[k] {
					if la := strings.ToLower(a); strings.Contains(k, la) || strings.Contains(la, k) {
						forms = append(forms, a)
					}
					if onPageForm(a, jd) {
						named = true
						if k == li && len(a) > len(spell) {
							spell = a
						}
					}
				}
			}
			var proof []string
			bullet := false
			for _, f := range forms {
				if onPageForm(f, ev) {
					proof = append(proof, f)
					bullet = bullet || onPageForm(f, bev)
				}
			}
			if len(proof) == 0 {
				continue
			}
			ownNamed := slices.ContainsFunc(own, func(f string) bool { return onPageForm(f, jd) })
			score := 1
			switch {
			case named || ownNamed:
				score = 8
			case covered[li] || slices.ContainsFunc(own, func(f string) bool { return covered[strings.ToLower(f)] }):
				score = 4
			case bullet:
				score = 2
			}
			text := spell
			if text == "" || ownNamed {
				// What the page proves, reduced: "AWS (EKS)", or "Kafka" when
				// only the alias is on the page.
				text, _ = reduceItem(it, func(f string) bool { return slices.Contains(proof, f) })
				if text == "" {
					text = proof[0]
				}
			}
			keys := []string{skillKey(text)}
			for _, f := range forms {
				keys = append(keys, skillKey(f))
			}
			cands = append(cands, cand{ri, score, text, keys})
		}
	}
	slices.SortStableFunc(cands, func(a, b cand) int { return b.score - a.score })

	limit := rankedRows
	if opt.MaxSkills > 0 && opt.MaxSkills < limit {
		limit = opt.MaxSkills
	}
	seen := map[string]bool{}
	picked := map[int][]cand{}
	total := 0
	take := func(c cand) bool {
		// Nothing may cut a skill the posting named for room (docs/MEASUREMENTS.md):
		// it may open a sixth row unless the ladder is cutting rows to fit.
		free := c.score == 8
		w := utf8.RuneCountInString(master[c.row].Category) + 2
		for _, p := range picked[c.row] {
			w += utf8.RuneCountInString(p.text) + 2
		}
		// An item the posting did not name may not wrap its row onto a new line.
		wraps := (w-3)/rowChars < (w+utf8.RuneCountInString(c.text)-1)/rowChars && picked[c.row] != nil
		if slices.ContainsFunc(c.keys, func(k string) bool { return seen[k] }) ||
			((len(picked[c.row]) >= maxRowItems || wraps) && !free) ||
			(picked[c.row] == nil && len(picked) >= limit && !(free && opt.MaxSkills == 0)) {
			return false
		}
		picked[c.row] = append(picked[c.row], c)
		for _, k := range c.keys {
			seen[k] = true
		}
		total++
		return true
	}
	for _, c := range cands {
		if c.score < 4 && total >= skillTarget {
			break
		}
		take(c)
	}
	dropped := map[int]bool{}
	for ri := range master {
		if len(picked[ri]) != 1 {
			continue
		}
		for _, c := range cands {
			if c.row == ri && take(c) {
				break
			}
		}
		if len(picked[ri]) == 1 && picked[ri][0].score < 8 && !langCatRe.MatchString(master[ri].Category) {
			for _, k := range picked[ri][0].keys {
				delete(seen, k)
			}
			delete(picked, ri)
			dropped[ri] = true
			total--
		}
	}
	// A dropped row's items go to the rows that stayed, up to the target.
	for _, c := range cands {
		if total >= skillTarget {
			break
		}
		if picked[c.row] != nil && !dropped[c.row] {
			take(c)
		}
	}

	var out []SkillRow
	for ri, r := range master {
		var names []string
		for _, c := range picked[ri] {
			names = append(names, c.text)
		}
		if len(names) > 0 {
			out = append(out, SkillRow{r.Category, strings.Join(names, ", ")})
		}
	}
	languagesFirst(out)
	return out
}

func languagesFirst(rows []SkillRow) {
	slices.SortStableFunc(rows, func(a, b SkillRow) int {
		return b2i(langCatRe.MatchString(b.Category)) - b2i(langCatRe.MatchString(a.Category))
	})
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func BuildSkills(rows []SkillRow) string {
	if len(rows) == 0 {
		return ""
	}
	var body []string
	for _, r := range rows {
		body = append(body, `     \textbf{`+latex.Escape(r.Category)+`}{: `+latex.Escape(r.Items)+`}`)
	}
	return " \\begin{itemize}[leftmargin=0.15in, label={}]\n    \\small{\\item{\n" +
		strings.Join(body, " \\\\\n") + "\n    }}\n \\end{itemize}"
}
