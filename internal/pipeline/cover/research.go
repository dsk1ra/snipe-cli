package cover

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dsk1ra/snipe-cli/internal/llm/claude"
	"github.com/dsk1ra/snipe-cli/internal/llm/ollama"
	"github.com/dsk1ra/snipe-cli/internal/source/web"
)

// Quote is one statement about the company, with the page it was copied from.
type Quote struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	About string `json:"about,omitempty"`
	URL   string `json:"url"`
}

// Research is what is known about the employer before a word is written.
type Research struct {
	// Company is "" when the posting does not name the employer, which is most
	// agency adverts. The letter then speaks of the role and names nobody.
	Company  string   `json:"company"`
	Searches []string `json:"searches,omitempty"`
	Quotes   []Quote  `json:"quotes,omitempty"`
	// Note says why there are no quotes, for the person reading the letter.
	Note string `json:"note,omitempty"`
}

const (
	maxRounds   = 2    // searches, then once more if the pages were thin
	maxPages    = 4    // read per round
	pageChars   = 5000 // kept per page
	wantQuotes  = 3    // enough to stop searching
	maxQuotes   = 8
	hitsPerPage = 6 // results shown to the model per search
)

func str(max int) ollama.Schema {
	return ollama.Obj(ollama.F("type", "string"), ollama.F("maxLength", max))
}

func enum(vals ...string) ollama.Schema {
	return ollama.Obj(ollama.F("type", "string"), ollama.F("enum", vals))
}

func array(items any, min, max int) ollama.Schema {
	return ollama.Obj(ollama.F("type", "array"), ollama.F("minItems", min), ollama.F("maxItems", max), ollama.F("items", items))
}

var integer = ollama.Obj(ollama.F("type", "integer"))

// object requires every property. Ollama generates properties alphabetically
// whatever order they are sent in, so they are written in that order here and
// named so that the thinking comes before the answer.
func object(fields ...ollama.Field) ollama.Schema {
	keys := make([]string, len(fields))
	for i, f := range fields {
		keys[i] = f.Key
	}
	return ollama.Obj(
		ollama.F("type", "object"),
		ollama.F("properties", ollama.Schema(fields)),
		ollama.F("required", keys),
		ollama.F("additionalProperties", false),
	)
}

type employer struct {
	Does     string   `json:"does"`
	Employer string   `json:"employer"`
	Kind     string   `json:"kind"`
	Searches []string `json:"searches"`
}

// identify names the employer. The scorer's own answer is "unknown" on a third
// of the postings, and its misses usually have the name in the link.
func (w *Writer) identify(ctx context.Context, in Input) (employer, error) {
	if in.Company != "" {
		return employer{Employer: in.Company, Kind: "employer", Searches: defaultSearches(in.Company, in.Role)}, nil
	}
	sys, err := w.prompt("cover-identify.md")
	if err != nil {
		return employer{}, err
	}
	var e employer
	user := fmt.Sprintf("Today: %s\nLink: %s\nRole: %s\nCompany, as an earlier step read it: %s\n\n## Posting\n%s",
		w.now().Format("2 January 2006"), bareLink(in.URL), in.Role, orDash(in.Listed), in.JD)
	if err := w.Model.JSON(ctx, "cover.identify", sys, user, object(
		ollama.F("does", str(160)),
		ollama.F("employer", str(80)),
		ollama.F("kind", enum("employer", "recruiter", "unknown")),
		ollama.F("searches", array(str(90), 1, 3)),
	), &e); err != nil {
		return employer{}, err
	}
	e.Employer = strings.TrimSpace(e.Employer)
	// The name has to be somewhere it could have been read. A model asked for a
	// company it cannot see will name the one the posting reminds it of.
	if e.Kind != "employer" || !named(e.Employer, in.JD+" "+bareLink(in.URL)+" "+in.Listed) {
		return employer{Kind: e.Kind}, nil
	}
	return e, nil
}

var alnum = regexp.MustCompile(`[^a-z0-9]+`)

func squash(s string) string { return alnum.ReplaceAllString(strings.ToLower(s), "") }

// named reports whether a company's name, or its first word when that is
// distinctive, appears in text with punctuation and spacing ignored.
func named(company, text string) bool {
	c, t := squash(company), squash(text)
	if len(c) < 2 {
		return false
	}
	if strings.Contains(t, c) {
		return true
	}
	first := squash(strings.Fields(company)[0])
	return len(first) >= 4 && strings.Contains(t, first)
}

// bareLink is a posting's link without its query. LinkedIn's carries tracking
// ids by the hundred characters, and none of it says who is hiring.
func bareLink(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "none"
	}
	return u.Host + u.Path
}

func orDash(s string) string {
	if s == "" || s == "unknown" {
		return "not known"
	}
	return s
}

func defaultSearches(company, role string) []string {
	return []string{company + " company what it does customers", company + " engineering blog", company + " " + role + " team technology"}
}

// research finds out about the employer: search, choose pages, read them, copy
// out quotes, and go round once more when that was not enough.
//
// The model decides what to search for and what to open. Code does the opening,
// and the model never sees an address it could rewrite: it picks result numbers.
// Nothing here has read the CV, so nothing about the applicant can leave in a
// query.
func (w *Writer) research(ctx context.Context, in Input) (Research, error) {
	e, err := w.identify(ctx, in)
	if err != nil {
		return Research{}, err
	}
	r := Research{Company: e.Employer}
	switch {
	case e.Employer == "":
		r.Note = "the posting does not name the employer"
		if e.Kind == "recruiter" {
			r.Note = "a recruiter's posting, and it does not name the employer"
		}
		return r, nil
	case !in.Web:
		r.Note = "web research is off"
		return r, nil
	}

	pickSys, err := w.prompt("cover-pick.md")
	if err != nil {
		return r, err
	}
	extractSys, err := w.prompt("cover-extract.md")
	if err != nil {
		return r, err
	}
	// Announcements are where a company puts its numbers.
	searches := append(e.Searches, fmt.Sprintf("%s announces %d", e.Employer, w.now().Year()))
	opened := map[string]bool{}
	var lastErr error
	for round := 0; round < maxRounds && len(searches) > 0 && len(r.Quotes) < wantQuotes; round++ {
		var todo []string
		for _, q := range searches {
			// A query without the name finds the industry, not the company.
			if !named(r.Company, q) {
				q = r.Company + " " + q
			}
			todo = append(todo, strings.Join(strings.Fields(q), " "))
		}
		w.log("searching: %s", strings.Join(todo, " · "))
		r.Searches = append(r.Searches, todo...)
		hits, err := w.search(ctx, todo, opened)
		if err != nil {
			lastErr = err
		}
		if len(hits) == 0 {
			break
		}

		var pick struct {
			Open []int `json:"open"`
		}
		if err := w.Model.JSON(ctx, "cover.pick", pickSys,
			fmt.Sprintf("Company: %s (%s)\n\n## Posting\n%s\n\n## Results\n%s", r.Company, e.Does, clipWords(in.JD, 250), showHits(hits)),
			object(ollama.F("open", array(integer, 0, maxPages))), &pick); err != nil {
			return r, err
		}
		pages := w.read(ctx, hits, pick.Open, opened)
		if len(pages) == 0 {
			break
		}

		var got struct {
			Quotes []struct {
				About string `json:"about"`
				Page  int    `json:"page"`
				Quote string `json:"quote"`
			} `json:"quotes"`
			Searches []string `json:"searches"`
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Company: %s\nToday: %s\n\n## Posting\n%s\n", r.Company, w.now().Format("2 January 2006"), clipWords(in.JD, 400))
		for i, p := range pages {
			fmt.Fprintf(&b, "\n## Page %d: %s (%s)\n%s\n", i+1, p.Title, p.URL, p.Text)
		}
		if err := w.Model.JSON(ctx, "cover.extract", extractSys, b.String(), object(
			ollama.F("quotes", array(object(
				ollama.F("about", enum("product", "engineering", "customers", "news", "way-of-working")),
				ollama.F("page", integer),
				ollama.F("quote", str(400)),
			), 0, 6)),
			ollama.F("searches", array(str(90), 0, 2)),
		), &got); err != nil {
			return r, err
		}
		for _, q := range got.Quotes {
			if q.Page < 1 || q.Page > len(pages) || len(r.Quotes) >= maxQuotes {
				continue
			}
			p := pages[q.Page-1]
			text, ok := findQuote(q.Quote, p.Text)
			if !ok || dup(r.Quotes, text) {
				continue
			}
			r.Quotes = append(r.Quotes, Quote{ID: fmt.Sprintf("W%d", len(r.Quotes)+1), Text: text, About: q.About, URL: p.URL})
		}
		searches = got.Searches
	}
	rankQuotes(r.Company, r.Quotes)
	if len(r.Quotes) == 0 {
		r.Note = "nothing usable about " + r.Company + " turned up online"
		if lastErr != nil {
			r.Note = "the search failed: " + lastErr.Error()
		}
	}
	w.log("%s: %d quotes from %d pages", r.Company, len(r.Quotes), len(opened))
	return r, nil
}

// closedSites answer a reader with a login wall, or hold salary and review
// pages nobody should quote in a letter.
var closedSites = regexp.MustCompile(`(^|\.)(linkedin|glassdoor|indeed|facebook|instagram|twitter|x|tiktok|reed|totaljobs|cv-library|adzuna|ambitionbox|comparably|levels|zoominfo|rocketreach)\.(com|co\.uk|fyi|co)$`)

// search runs the queries side by side and merges them, dropping closed sites
// and anything already read.
func (w *Writer) search(ctx context.Context, queries []string, opened map[string]bool) ([]web.Result, error) {
	found := make([][]web.Result, len(queries))
	errs := make([]error, len(queries))
	var wg sync.WaitGroup
	for i, q := range queries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			found[i], errs[i] = w.Web.Search(c, q)
		}()
	}
	wg.Wait()
	var out []web.Result
	seen := map[string]bool{}
	for _, rs := range found {
		n := 0
		for _, h := range rs {
			u, err := url.Parse(h.URL)
			if err != nil || n >= hitsPerPage || seen[h.URL] || opened[h.URL] || closedSites.MatchString(strings.ToLower(u.Hostname())) {
				continue
			}
			seen[h.URL] = true
			out = append(out, h)
			n++
		}
	}
	for _, err := range errs {
		if err != nil {
			return out, err
		}
	}
	return out, ctx.Err()
}

func showHits(hits []web.Result) string {
	var b strings.Builder
	for i, h := range hits {
		fmt.Fprintf(&b, "%d. %s\n   %s\n   %s\n", i+1, h.Title, bareLink(h.URL), h.Snippet)
	}
	return b.String()
}

// read fetches the chosen results side by side. A site that refuses the request
// is left alone: the search engine's snippet of it is what there is to quote.
func (w *Writer) read(ctx context.Context, hits []web.Result, open []int, opened map[string]bool) []web.Page {
	var chosen []web.Result
	for _, n := range open {
		if n >= 1 && n <= len(hits) && !opened[hits[n-1].URL] {
			opened[hits[n-1].URL] = true
			chosen = append(chosen, hits[n-1])
		}
	}
	pages := make([]web.Page, len(chosen))
	var wg sync.WaitGroup
	for i, h := range chosen {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			p, err := w.Web.Read(c, h.URL, pageChars)
			if err != nil {
				p = web.Page{URL: h.URL, Title: h.Title, Text: h.Snippet}
			}
			pages[i] = p
		}()
	}
	wg.Wait()
	var out []web.Page
	for _, p := range pages {
		if p.Text != "" {
			out = append(out, p)
		}
	}
	return out
}

var (
	puffRe   = regexp.MustCompile(`(?i)\b(seamless\w*|leading|innovati\w+|simplif\w+|empower\w*|world-class|best-in-class|cutting-edge|next-generation|trusted|powerful|unlock\w*|transform\w*|passion\w*|solutions?|enabl\w+|optimi[sz]\w+|robust|comprehensive|unparalleled|effortless\w*|award\w*)\b`)
	figureRe = regexp.MustCompile(`\d`)
	innerCap = regexp.MustCompile(`[a-z,] \p{Lu}\w+`)
)

// rankQuotes puts the concrete ones first and numbers them in that order. A
// model asked to choose takes the sentence that sounds most like the company,
// which is the slogan; a letter needs the one with a number or a name in it.
func rankQuotes(company string, qs []Quote) {
	score := func(q Quote) int {
		n := -2 * len(puffRe.FindAllString(q.Text, -1))
		if aboutThem(company, q.Text) {
			n += 4
		}
		if figureRe.MatchString(q.Text) {
			n += 3
		}
		return n + min(2, len(innerCap.FindAllString(q.Text, -1)))
	}
	slices.SortStableFunc(qs, func(a, b Quote) int { return score(b) - score(a) })
	for i := range qs {
		qs[i].ID = fmt.Sprintf("W%d", i+1)
	}
}

var ourRe = regexp.MustCompile(`(?i)\b(we|our|us)\b`)

// aboutThem reports whether a sentence names the company or speaks for it. A
// product page is full of sentences that do neither: "Oakbridge Trust
// committed €5,000,000 to Fund V" was sample data in a screenshot, it had a
// number and two names, and a letter opened on it.
func aboutThem(company, text string) bool { return named(company, text) || ourRe.MatchString(text) }

var looseRe = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// loose folds case, quotes, dashes and spacing, so a quote survives the model
// straightening its punctuation and nothing else.
func loose(s string) string {
	return " " + strings.TrimSpace(looseRe.ReplaceAllString(strings.ToLower(s), " ")) + " "
}

// findQuote returns the quote if the page says it. This is the whole guarantee
// that a statement about the company came from somewhere: a paraphrase, a
// blend of two sentences and an invention all fail the same way.
func findQuote(quote, page string) (string, bool) {
	quote = strings.Trim(strings.Join(strings.Fields(quote), " "), `"“”'`)
	if n := len(strings.Fields(quote)); n < 5 || n > 70 {
		return "", false
	}
	return quote, strings.Contains(loose(page), loose(quote))
}

func dup(qs []Quote, text string) bool {
	for _, q := range qs {
		if a, b := loose(q.Text), loose(text); strings.Contains(a, b) || strings.Contains(b, a) {
			return true
		}
	}
	return false
}

func clipWords(s string, n int) string {
	f := strings.Fields(s)
	if len(f) <= n {
		return s
	}
	return strings.Join(f[:n], " ") + " …"
}

// claudeResearch is the same step with Claude's own web tools, in one call. It
// has those two tools and no others, and like the local one it is not shown the
// CV: the call that can reach the internet never holds anything private.
func claudeResearch(ctx context.Context, model, system string, in Input, now time.Time) (Research, error) {
	tools := []string{"WebSearch", "WebFetch"}
	if !in.Web {
		tools = nil
	}
	var got struct {
		Employer string `json:"employer"`
		Quotes   []struct {
			About string `json:"about"`
			Text  string `json:"text"`
			URL   string `json:"url"`
		} `json:"quotes"`
	}
	user := fmt.Sprintf("Today: %s\nLink: %s\nRole: %s\nCompany: %s\n\n## Posting\n%s",
		now.Format("2 January 2006"), bareLink(in.URL), in.Role, orDash(first(in.Company, in.Listed)), in.JD)
	err := claude.JSON(ctx, claude.Request{
		Model: model, System: system, User: user, Tools: tools, Timeout: 5 * time.Minute,
		Schema: object(
			ollama.F("employer", str(80)),
			ollama.F("quotes", array(object(
				ollama.F("about", enum("product", "engineering", "customers", "news", "way-of-working")),
				ollama.F("text", str(400)),
				ollama.F("url", str(300)),
			), 0, maxQuotes)),
		),
	}, &got)
	if err != nil {
		return Research{}, err
	}
	r := Research{Company: strings.TrimSpace(first(in.Company, got.Employer))}
	for _, q := range got.Quotes {
		if r.Company != "" && in.Web && strings.HasPrefix(q.URL, "http") {
			r.Quotes = append(r.Quotes, Quote{ID: fmt.Sprintf("W%d", len(r.Quotes)+1), Text: q.Text, About: q.About, URL: q.URL})
		}
	}
	if len(r.Quotes) == 0 {
		r.Note = "no research: nothing usable turned up, or web research is off"
	}
	return r, nil
}

func first(ss ...string) string {
	for _, s := range ss {
		if s != "" && s != "unknown" {
			return s
		}
	}
	return ""
}
