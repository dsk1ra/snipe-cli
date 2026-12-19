package cover

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/dsk1ra/snipe-cli/internal/cv/guards"
	"github.com/dsk1ra/snipe-cli/internal/text"
)

// Issue is one thing wrong with a letter. It is worded for the writer: the
// revise step gets it verbatim, and so does the person if it is never fixed.
type Issue struct {
	Sentence string `json:"sentence,omitempty"`
	Problem  string `json:"problem"`
	// False marks a claim code can show is in no source. A sentence that still
	// carries one after every revision is cut.
	False bool `json:"false,omitempty"`
}

// sources is what a letter may draw on, by who it is about.
type sources struct {
	applicant string // cv.md, the stories and the practical line
	posting   string
	company   string   // the employer's name and the quotes
	bullets   []string // what the jobs and projects were, however worded
	cvLines   []string // the ones in the CV's own words
	projects  []string // names of the applicant's own projects, loosened
	gap       string   // what the plan says the applicant lacks, or ""
	samples   []string // sentences of the worked example
}

func (s sources) all() string { return s.applicant + "\n" + s.posting + "\n" + s.company }

func newSources(cvRaw string, facts []Fact, jd string, r Research, role string) sources {
	s := sources{applicant: cvRaw, posting: jd + "\n" + role, company: r.Company}
	for _, f := range facts {
		s.applicant += "\n" + f.Where + "\n" + f.Text
		if strings.HasPrefix(f.ID, "F") {
			s.bullets = append(s.bullets, f.Text)
			if !f.Plain {
				s.cvLines = append(s.cvLines, f.Text)
			}
		}
		if name, ok := strings.CutPrefix(f.Where, ownProject); ok {
			// The name alone: "Snipe, Local LLM Pipeline, 2026 [Go]" is Snipe.
			name = strings.TrimSpace(loose(strings.FieldsFunc(name, func(r rune) bool { return r == ',' || r == '[' || r == '–' })[0]))
			if !slices.Contains(s.projects, name) {
				s.projects = append(s.projects, name)
			}
		}
	}
	for _, q := range r.Quotes {
		s.company += "\n" + q.Text
	}
	return s
}

type stockPhrase struct {
	re  *regexp.Regexp
	say string
}

func stock(re, say string) stockPhrase { return stockPhrase{regexp.MustCompile(re), say} }

// stockPhrases are the marks of a letter nobody wrote: the openers and claims
// that fit any job, and the habits a language model falls back on. The list is
// the no-ai-slop rules, cut to what turns up in letters.
var stockPhrases = []stockPhrase{
	stock(`(?i)\bI am writing (to|in|with)\b|\bI would like to (apply|express)\b|\bplease (accept|find)\b`, "announces the letter instead of starting it"),
	stock(`(?i)\b(excit\w+|thrill\w+|passion\w*|delighted|eager\w*|enthusias\w+|keen\w*|fascinat\w+|inspir\w+|admir\w+)\b`, "names a feeling; give the reason instead"),
	stock(`(?i)\b(perfect|ideal|great|strong|excellent|natural|good) (fit|match|candidate|addition)\b|\bfits? (perfectly|well)\b`, "claims to be a good fit; let the facts show it"),
	stock(`(?i)\btrack record\b|\bproven\b|\bhit the ground\b|\bfast-paced\b|\bteam player\b|\bself-starter\b|\bwealth of\b|\bskill ?sets?\b|\buniquely?\b|\bvaluable\b|\bcontribute to your (team|success|mission)\b|\bmake an? (meaningful |real |immediate )?(impact|difference)\b`, "is a stock phrase any applicant could write"),
	stock(`(?i)\b(leverag\w+|utili[sz]\w+|foster\w*|delv\w+|spearhead\w*|seamless\w*|robust\w*|cutting-edge|streamlin\w+|empower\w*|harness\w*|showcas\w+|underscor\w+|testament|pivotal|crucial\w*|vital|tapestry|realm|meticulous\w*|transformative|resonat\w+|aligns?|aligned|aligning|deeply|honed|mirrors?|directly (relevant|applicable|translat\w+)|rigorous\w*|rigou?r)\b`, "uses a word that marks machine writing; say it plainly"),
	stock(`(?i)\bnot (just|only|merely|simply)\b|\brather than (just|merely|simply)\b`, `is built on "not just X but Y"; state Y`),
	stock(`(?i),\s*(ensuring|enabling|allowing|highlighting|demonstrating|showcasing|reflecting|resulting|leading|making|providing|giving|proving|helping|which (ensured|enabled|allowed|demonstrates|shows|taught|gave))\b[^,;]*\.$`, "tacks an outcome on the end; make it its own sentence or cut it"),
	stock(`(?i)\bI (strongly |firmly |truly )?(believe|feel)\b|\bI am (confident|certain|sure|convinced)\b`, "states a belief; state the fact"),
	stock(`(?i)\b(innovative|world-class|industry-leading|leading-edge|state-of-the-art|renowned|prestigious|impressive)\b`, "flatters the company"),
	stock(`(?i)\b(that|this) (experience|work|project|background|approach|mindset) (has )?(taught|gave|given|prepared|equipped|shaped|made|means|translates|would|will)\b`, "explains what the work meant; cut it or give the detail"),
	stock(`(?i)\b(my|this|that|the same|which) (experience|background|focus|requirement|need|approach|level)? ?(involve[sd]?|include[sd]?|match(es)?|aligns?|covers?|spans?|reflects?|parallels?)\b|\bsimilar(ly)?\b|\bsame (requirement|challenge|need|goal|problem|standard|thing)s?\b|\b(these|those) (same )?((types?|kinds?|sorts?) of )?(requirements?|metrics|standards?|challenges?|demands?|verdicts)\b|\bthis kind of\b|\bsame (level|kind|type|sort) of (reliability|challenge|experience)\b|\bI (met|faced|encountered|tackled) (a|the)\b`, "asserts that two things are alike; name the thing they share or cut it"),
	stock(`(?i)\b(massive|vast|huge|high-availability|high-throughput|high-performance|data-intensive|scalable|complex|modern|comprehensive|critical|efficient(ly)?|effective(ly)?|successfully)\b`, "is an adjective doing a fact's work; cut it"),
	stock(`(?i)\b(in )?real[- ]time\b.*\bwithout\b|\bat scale\b|\bend[- ]to[- ]end\b|\bunder (high|heavy) load\b|\bhigh (volumes?|throughput|availability|performance)\b|\bmaintain(ing)? (stability|reliability|quality)\b`, "is brochure language; say what actually happens"),
	stock(`[—–]|\s-\s`, "uses a dash; use a comma or a full stop"),
	stock(`!`, "has an exclamation mark"),
	stock(`(?i)\b(my|the|attached) (cv|résumé|resume)\b`, "points at the CV instead of saying the thing"),
}

// leaks never belong in a finished letter: a blank left to fill in, or one of
// the prompt's own source numbers.
var leaks = regexp.MustCompile(`\[[^\]]*\]|\{[^}]*\}|\b(XYZ|Company Name|Your Name)\b|\(?\b[FEKSWM]\d{1,2}\b\)?`)

var (
	negated = regexp.MustCompile(`(?i)\b(not|never|no|nor|yet|without|new to me|learn\w*|your|you|would)\b`)
	mine    = regexp.MustCompile(`\bI\b|(?i)\b(my|me|we|our)\b`)
	nameRe  = regexp.MustCompile(`\p{Lu}[\p{L}\p{N}]+`)
)

const (
	minWords, maxWords = 170, 300
	maxCopied          = 9 // consecutive words shared with one CV bullet
	maxFigures         = 3 // per paragraph
)

// check is every fault code can find in a letter's paragraphs.
func check(paragraphs []string, s sources) []Issue {
	var out []Issue
	figures := figuresIn(s.applicant)
	lines := strings.Split(s.applicant+"\n"+s.company, "\n")
	for _, ln := range strings.Split(s.posting, "\n") {
		lines = append(lines, split(ln)...) // a posting can be one long line
	}
	known, own, theirs := wordSet(s.all()), wordSet(s.applicant), wordSet(s.company)
	applicant := s.applicant
	total, starts, sentences := 0, 0, 0
	for _, p := range paragraphs {
		total += len(strings.Fields(p))
		var nums []string
		for _, sent := range split(p) {
			sentences++
			if strings.HasPrefix(sent, "I ") {
				starts++
			}
			bad := func(isFalse bool, format string, a ...any) {
				out = append(out, Issue{Sentence: sent, Problem: fmt.Sprintf(format, a...), False: isFalse})
			}
			if m := leaks.FindString(sent); m != "" && !known[strings.ToLower(strings.Trim(m, "()"))] {
				bad(true, "contains %q, which is not text for a letter", m)
			}
			for _, n := range figuresIn(sent) {
				nums = append(nums, n)
				// Three digits are not shared by accident, so 99.97 needs no more
				// than to be the applicant's. Cutting a true sentence costs too.
				long := len(strings.ReplaceAll(n, ".", "")) >= 3 && slices.Contains(figures, n)
				if !long && !backed(n, p, lines) {
					bad(true, "gives the figure %s, which the sources do not give for this", n)
				}
			}
			// The guards keep full stops, for Node.js, so a product that ends the
			// sentence hides from them behind its own.
			bare := strings.TrimRight(sent, ".?")
			for _, prod := range append(guards.ProductFab(bare, applicant), guards.CasedFab(bare, applicant)...) {
				if !cased(sent, prod) {
					continue // "segment" and "spark" are also words
				}
				// Saying the posting uses it, or that the applicant has not, is
				// honest. Anything else claims a tool cv.md does not have.
				inAd := strings.Contains(loose(s.posting+" "+s.company), loose(prod))
				if !inAd || !negated.MatchString(sent) && !named(firstWord(s.company), sent) {
					bad(true, "claims %s, which the applicant's facts do not have", prod)
				}
			}
			for i, loc := range nameRe.FindAllStringIndex(sent, -1) {
				w := sent[loc[0]:loc[1]]
				low := strings.ToLower(w)
				switch {
				case i == 0 && loc[0] == 0, commonNames[low], either(own, low):
				case !either(known, low):
					bad(true, "names %q, which no source mentions", w)
				case mine.MatchString(sent) && !negated.MatchString(sent) && !either(theirs, low):
					// The guards' product list is short, and the claim most
					// worth catching is one the posting put in the model's mind.
					bad(true, "claims %s, which the posting asks for and the applicant's facts do not have", w)
				}
			}
			for _, ph := range stockPhrases {
				if m := ph.re.FindString(sent); m != "" {
					bad(false, "%q %s", strings.Trim(m, " ,"), ph.say)
				}
			}
			if n := len(listRe.FindAllString(sent, -1)); n > 0 {
				bad(false, "runs through a list; name the one or two that mattered and say what happened to them")
			}
			if s.gap == "" && admits.MatchString(sent) {
				bad(false, "admits a gap the brief does not list; delete it")
			}
			for _, x := range s.samples {
				if len(sharedWords(sent, x)) >= 6 && !strings.HasPrefix(sent, "I would like to hear") {
					bad(false, "is copied from the example letter; write it for this job")
					break
				}
			}
			for _, p := range s.projects {
				if strings.Contains(loose(sent), " at "+p+" ") || strings.Contains(loose(sent), " at the "+p+" ") {
					bad(false, "makes a project of the applicant's own sound like an employer; call it a project")
				}
			}
			if takesCredit(sent, s.bullets) {
				bad(false, "takes sole credit for work the CV says was shared; say who it was done with")
			}
			for _, b := range s.cvLines {
				if run := sharedWords(sent, b); len(run) >= maxCopied {
					bad(false, "copies %q from the CV, which the reader has; say it in other words, and shorter", strings.Join(run, " "))
					break
				}
			}
		}
		if len(nums) > maxFigures {
			out = append(out, Issue{Sentence: split(p)[0], Problem: fmt.Sprintf("starts a paragraph with %d figures in it (%s); keep the one or two that matter", len(nums), strings.Join(nums, ", "))})
		}
	}
	switch {
	case total < minWords:
		out = append(out, Issue{Problem: fmt.Sprintf("the letter is %d words; write %d to %d by telling more of the story or of point 1, from its facts", total, minWords+20, maxWords)})
	case total > maxWords:
		out = append(out, Issue{Problem: fmt.Sprintf("the letter is %d words; cut it to %d at most", total, maxWords)})
	}
	if sentences >= 8 && starts*10 > sentences*6 {
		out = append(out, Issue{Problem: fmt.Sprintf("%d of %d sentences start with \"I\"; vary them", starts, sentences)})
	}
	if c := firstWord(s.company); c != "" && !named(c, strings.Join(paragraphs, " ")) {
		out = append(out, Issue{Problem: "never names " + strings.SplitN(s.company, "\n", 2)[0]})
	}
	return out
}

// commonNames are capitalised words any letter may use without a source.
var commonNames = wordSet(`January February March April May June July August September October November December
Monday Tuesday Wednesday Thursday Friday British UK English Hiring Team Manager Engineer Engineering Software Backend Senior Junior Graduate`)

func firstWord(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// split is a paragraph's sentences, trimmed.
func split(p string) []string {
	var out []string
	for _, s := range text.SplitSentences(strings.TrimSpace(p)) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// figuresIn is every number in s, without its commas. The guards' own version
// skips single digits, and "under 1 second" for a CV's "under 5" is one digit.
func figuresIn(s string) []string {
	var out []string
	for _, m := range figureAt.FindAllStringSubmatch(s, -1) {
		out = append(out, strings.ReplaceAll(strings.TrimRight(m[1], ","), ",", ""))
	}
	return out
}

// A digit glued to a letter is a name: S3, k6, p99.
var figureAt = regexp.MustCompile(`(?:^|[^\p{L}\d.,])(\d[\d,]*(?:\.\d+)?)`)

// backed reports whether some line of the sources gives the figure and is about
// what the paragraph is about. Asking only that the number exist somewhere let
// a wrong one through, because a CV with forty figures in it has most of the
// small ones.
func backed(n, paragraph string, lines []string) bool {
	about := stems(paragraph)
	for _, ln := range lines {
		if !slices.ContainsFunc(figuresIn(ln), func(m string) bool {
			return m == n || m+"000" == n || m == n+"000" // £85K and £85,000
		}) {
			continue
		}
		words, same := stems(ln), 0
		for w := range words {
			if about[w] {
				same++
			}
		}
		if same >= min(2, len(words)) {
			return true
		}
	}
	return false
}

// stems is the words of s that say what it is about, singular.
func stems(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(loose(s)) {
		if len(w) >= 4 && !plainWords[w] && !figureRe.MatchString(w) {
			out[strings.TrimSuffix(w, "s")] = true
		}
	}
	return out
}

// either reports whether a set has a word in the singular or the plural: a
// letter asks about an ADR where the posting writes ADRs.
func either(set map[string]bool, w string) bool {
	return set[w] || set[w+"s"] || set[strings.TrimSuffix(w, "s")]
}

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(loose(s)) {
		out[w] = true
	}
	return out
}

// admits is a sentence saying the applicant lacks something. Right only when
// the plan found a gap: shown a letter that owns up to one, a model will own up
// to another it made up.
var admits = regexp.MustCompile(`(?i)\b(no|not|never|little|limited|without)\b[^.]*\b(experience|worked with|worked in|used|background)\b|\b(closest|nearest) (work|thing|experience|I have)\b`)

// listRe is four or more things in a row, which is a CV line and not a sentence
// anybody says.
var listRe = regexp.MustCompile(`(?:[\w/.+#-]+(?: [\w/.+#-]+){0,3}, ){3,}(?:and |or )?[\w/.+#-]+`)

// shared marks a fact about work done with others, and together a sentence that
// says so.
var (
	shared   = regexp.MustCompile(`(?i)\bco-\w+|\bhelped\b|\bassisted\b|\bcontributed\b`)
	together = regexp.MustCompile(`(?i)\bco-|\bwe\b|\bour\b|\bteam\w*|\btogether\b|\bjointly\b|\bhelped\b|\bwith (a|another|my) (colleague|teammate|developer)`)
)

// takesCredit reports a sentence that tells shared work as the applicant's own.
// The second read misses this one: "implemented" for "co-developed" looks to a
// model like the same thing in other words.
func takesCredit(sent string, bullets []string) bool {
	if together.MatchString(sent) {
		return false
	}
	words := text.TokenSet(sent)
	for _, b := range bullets {
		for _, clause := range strings.FieldsFunc(b, func(r rune) bool { return r == ',' || r == ';' }) {
			loc := shared.FindStringIndex(clause)
			if loc == nil {
				continue
			}
			n := 0
			for w := range text.TokenSet(clause[loc[1]:]) {
				if words[w] {
					n++
				}
			}
			if n >= 2 {
				return true
			}
		}
	}
	return false
}

// cased reports whether a product appears in s written as a name.
func cased(s, product string) bool {
	low := strings.ToLower(s)
	for from := 0; ; {
		i := strings.Index(low[from:], strings.ToLower(product))
		if i < 0 {
			return false
		}
		i += from
		if got := s[i:min(i+len(product), len(s))]; got != strings.ToLower(got) {
			return true
		}
		from = i + 1
	}
}

// sharedWords is the longest run of consecutive words two texts share.
func sharedWords(a, b string) []string {
	x, y := strings.Fields(loose(a)), strings.Fields(loose(b))
	best, end, prev := 0, 0, make([]int, len(y)+1)
	for i, w := range x {
		cur := make([]int, len(y)+1)
		for j, v := range y {
			if w == v {
				if cur[j+1] = prev[j] + 1; cur[j+1] > best {
					best, end = cur[j+1], i+1
				}
			}
		}
		prev = cur
	}
	return x[end-best : end]
}

// weight ranks letters by their faults. A false claim outweighs any amount of
// tired phrasing.
func weight(issues []Issue) int {
	n := 0
	for _, i := range issues {
		if n++; i.False {
			n += 9
		}
	}
	return n
}

// cut removes the sentences still carrying a false claim, and any paragraph
// that leaves empty.
func cut(paragraphs []string, issues []Issue) (kept, removed []string) {
	bad := map[string]bool{}
	for _, i := range issues {
		if i.False {
			bad[i.Sentence] = true
		}
	}
	for _, p := range paragraphs {
		var keep []string
		for _, s := range split(p) {
			if bad[s] {
				removed = append(removed, s)
			} else {
				keep = append(keep, s)
			}
		}
		if len(keep) > 0 {
			kept = append(kept, strings.Join(keep, " "))
		}
	}
	return kept, removed
}
