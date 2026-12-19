package cover

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/llm/ollama"
	"github.com/dsk1ra/snipe-cli/internal/source/web"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

const testCV = `**Sam Reed**

**Experience**

**Developer**

**Harlow Freight** - Leeds, United Kingdom | Mar 2023 – Present

- Cut the overnight parcel import from 40 minutes to 6 by batching PostgreSQL writes
- Co-developed the label printing service in Java with idempotency keys
`

const testJD = "Tidewell makes rota software for care homes. You will find out why a job is slow. Java, Golang, Kotlin, PostgreSQL environments and Datadog. You will write ADRs. Leeds."

func testSources() sources {
	facts := []Fact{
		{ID: "F1", Where: "Developer at Harlow Freight", Text: "Cut the overnight parcel import from 40 minutes to 6 by batching PostgreSQL writes"},
		{ID: "F2", Where: "Developer at Harlow Freight", Text: "Co-developed the label printing service in Java with idempotency keys"},
		{ID: "M1", Where: "Practical", Text: "Lives in Leeds; can start immediately"},
	}
	return newSources(testCV+"\nStored on S3\nSorted 1,250 parcels an hour\n", facts, testJD,
		Research{Company: "Tidewell", Quotes: []Quote{{ID: "W1", Text: "Managers in 400 care homes open Tidewell before the handover."}}}, "Backend Developer")
}

// Each sentence breaks one rule, or none, and the checker has to say which.
func TestCheck(t *testing.T) {
	src := testSources()
	for _, c := range []struct {
		name, sent, want string
		isFalse          bool
	}{
		{"clean", "At Harlow the overnight import had grown to 40 minutes, so I batched the writes and it took 6.", "", false},
		{"company figure", "Tidewell is opened by managers in 400 care homes.", "", false},
		{"invented figure", "I cut the import by 85%.", "do not give for this", true},
		{"long figure, no context", "It never fell under 1,250.", "", false},
		{"changed figure", "At Harlow I cut the overnight parcel import from 40 minutes to 4.", "the figure 4,", true},
		{"figure from elsewhere", "At Harlow I cut the overnight parcel import for 400 drivers.", "the figure 400,", true},
		{"invented tool", "I rebuilt the import on Kafka.", "no source mentions", true},
		{"tool of theirs claimed", "I monitored the import with Datadog.", "claims", true},
		{"tool of theirs asked about", "I would like to hear how Datadog is set up.", "", false},
		{"theirs in the singular", "I would like to hear who writes an ADR.", "", false},
		{"tool of theirs admitted", "I have not used Datadog.", "admits a gap", false},
		{"invented name", "I presented it to Contoso.", "no source mentions", true},
		{"source number", "I batched the writes (F1).", "not text for a letter", true},
		{"S3 is a product", "The labels are stored on S3.", "", false},
		{"feeling", "I am excited by care homes.", "names a feeling", false},
		{"outcome", "I batched the writes, ensuring the lorries left.", "tacks an outcome", false},
		{"sole credit", "I built the label printing service at Harlow.", "sole credit", false},
		{"shared credit", "With a colleague I built the label printing service at Harlow.", "", false},
		{"CV wording", "I cut the overnight parcel import from 40 minutes to 6 by batching writes.", "from the CV, which the reader has", false},
	} {
		var got []string
		for _, i := range check([]string{c.sent}, src) {
			if i.Sentence == "" {
				continue // faults of the whole letter: one sentence has plenty
			}
			got = append(got, i.Problem)
			if c.want != "" && strings.Contains(i.Problem, c.want) && i.False != c.isFalse {
				t.Errorf("%s: False = %v", c.name, i.False)
			}
		}
		if all := strings.Join(got, "; "); c.want == "" && all != "" || !strings.Contains(all, c.want) {
			t.Errorf("%s: want %q, got %q", c.name, c.want, all)
		}
	}
}

func TestCutRemovesOnlyFalseSentences(t *testing.T) {
	ps := []string{"One is true. Two is false.", "Three is false."}
	kept, removed := cut(ps, []Issue{{Sentence: "Two is false.", False: true}, {Sentence: "Three is false.", False: true}, {Sentence: "One is true.", Problem: "dull"}})
	if !slices.Equal(kept, []string{"One is true."}) || len(removed) != 2 {
		t.Errorf("kept %q, removed %q", kept, removed)
	}
}

func TestFindQuote(t *testing.T) {
	page := "We’re hiring. Managers in 400 homes – from Leeds to Hull – open it before the handover. It is fast."
	for q, want := range map[string]bool{
		`"Managers in 400 homes - from Leeds to Hull - open it before the handover."`: true,
		"Managers in 500 homes from Leeds to Hull open it before the handover":        false,
		"Managers open it before the handover because it is fast":                     false,
		"It is fast": false, // too short to mean anything
	} {
		if _, ok := findQuote(q, page); ok != want {
			t.Errorf("findQuote(%q) = %v", q, ok)
		}
	}
}

func TestRankQuotes(t *testing.T) {
	qs := []Quote{{Text: "Acme is a leading platform that empowers seamless trading."}, {Text: "Oakbridge Trust committed 5,000,000 to Fund V."}, {Text: "Our service takes over 50,000 quotes a minute from one venue."}}
	rankQuotes("Acme", qs)
	if qs[0].ID != "W1" || !strings.Contains(qs[0].Text, "50,000") {
		t.Errorf("a slogan or a demo's sample data leads: %+v", qs)
	}
	if aboutThem("Acme", "Oakbridge Trust committed 5,000,000 to Fund V.") || !aboutThem("Acme", qs[0].Text) {
		t.Error("sample data passes for a statement about the company")
	}
}

func TestTidy(t *testing.T) {
	aliases := map[string][]string{"go": {"Golang"}}
	for term, want := range map[string]string{
		"Kotlin":                  "Kotlin", // asked for, and the CV has none
		"PostgreSQL":              "",       // the CV has it
		"Golang":                  "",       // the CV has it under another name
		"why a job":               "",       // not a thing anyone can lack
		"Haskell":                 "",       // the posting never asked
		"PostgreSQL environments": "",       // no CV says it like that, and this one has PostgreSQL
	} {
		p := Plan{Points: []Point{{Facts: []string{"F1", "F2"}}, {Facts: []string{"F1"}}}}
		p.Gap.Term, p.Gap.Nearest = term, "F2"
		p.tidy(testJD, testCV+" Go", aliases)
		if p.Gap.Term != want || p.Gap.Nearest != "" { // F2 is told already

			t.Errorf("gap %q became %q, nearest %q", term, p.Gap.Term, p.Gap.Nearest)
		}
		if len(p.Points) != 1 {
			t.Errorf("a point with no fact of its own was kept: %+v", p.Points)
		}
	}
}

// home is a scratch data directory with the shipped prompts and template.
func home(t *testing.T) (paths.Layout, *config.Config) {
	t.Helper()
	code, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	l := paths.Layout{Home: t.TempDir(), Code: code}
	os.MkdirAll(filepath.Dir(l.CoverNotes()), 0o755)
	os.WriteFile(l.CoverNotes(), []byte("<!-- - not a story -->\n## Stories\n\n- Labels printed twice. I read the log and found a retry.\n\n## In plain words\n\n### Nowhere Ltd\n- Never did this.\n"), 0o644)
	zero := 0
	cfg := &config.Config{CVRaw: testCV}
	cfg.Candidate.FullName, cfg.Candidate.Location = "Sam Reed", "Leeds"
	cfg.Cover.NoticeDays = &zero
	return l, cfg
}

func TestNotes(t *testing.T) {
	l, _ := home(t)
	n := LoadNotes(l)
	if len(n.Stories) != 1 || !strings.HasPrefix(n.Stories[0], "Labels printed twice") ||
		len(n.Plain) != 1 || n.Plain[0].Name != "Nowhere Ltd" || len(n.Plain[0].Lines) != 1 {
		t.Errorf("notes: %+v", n)
	}
	if n := LoadNotes(paths.Layout{Home: t.TempDir()}); len(n.Stories)+len(n.Plain) != 0 {
		t.Errorf("a missing file is not empty notes: %+v", n)
	}
}

// Plain words stand in for the CV's lines about the same job, and a letter may
// repeat them where repeating the CV is a fault.
func TestPlainWords(t *testing.T) {
	_, cfg := home(t)
	line := "The overnight parcel import took 40 minutes, so I grouped its database writes and it took 6"
	n := Notes{Plain: []retold{{Name: "Nowhere", Lines: []string{"Never did this"}}, {Name: "harlow", Lines: []string{line}}}}
	var got []Fact
	for _, f := range Facts(cfg, n) {
		if f.ID[0] == 'F' {
			got = append(got, f)
		}
	}
	if len(got) != 1 || got[0].Text != line || !got[0].Plain || !strings.Contains(got[0].Where, "Harlow Freight") {
		t.Fatalf("the CV's lines were not replaced: %+v", got)
	}
	copies := func(sentence string, facts []Fact) bool {
		return slices.ContainsFunc(check([]string{sentence}, newSources(testCV, facts, testJD, Research{}, "")), func(i Issue) bool {
			return strings.HasPrefix(i.Problem, "copies ")
		})
	}
	if copies(line+".", got) {
		t.Error("the user's own plain words count as copying the CV")
	}
	if !copies("I cut the overnight parcel import from 40 minutes to 6 by batching PostgreSQL writes.", Facts(cfg, Notes{})) {
		t.Error("a CV line repeated word for word passes")
	}
}

// fakeModel answers each step by its label.
type fakeModel struct {
	json  map[string]string
	text  map[string][]string
	calls []string
	seen  string
}

func (f *fakeModel) JSON(_ context.Context, label, _, user string, _ ollama.Schema, out any) error {
	f.calls = append(f.calls, label)
	switch label {
	case "cover.identify", "cover.pick", "cover.extract":
		f.seen += user // the steps whose answers reach the internet
	}
	return json.Unmarshal([]byte(f.json[label]), out)
}

func (f *fakeModel) Text(_ context.Context, label string, _ []ollama.Message, _ int) (string, error) {
	f.calls = append(f.calls, label)
	r := f.text[label]
	if len(r) > 1 {
		f.text[label] = r[1:]
	}
	return r[0], nil
}

const goodLetter = `Dear Hiring Team,

Tidewell is opened in 400 care homes before the handover, and a wrong rota then means a shift with nobody on it. At Harlow Freight the parcel import runs overnight for drivers who need it by morning.

It had slowed to 40 minutes and drivers were waiting on it. My first step was to measure where the time went. PostgreSQL was taking one row per write, so I sent the rows in batches, and the whole import came down to 6 minutes. Nothing else about it had to change, and the people who rely on it stopped asking where it was.

Labels were printing twice as well. Nobody had a reason for it. I went through the log line by line until I found a retry behind every pair. With a colleague I then numbered every request, and the Java service drops a number it has seen.

Leeds is home and I can start immediately. I would like to hear how you find out why a job is slow when it only happens in one home, and who gets the call when it does. That is the part of the posting I would most like to talk about, because it is the part of the work I know best from the freight side.

Kind regards,
Sam Reed`

// The whole path with the model and the internet faked: a quote the page does
// not say is dropped, a draft with an invented figure loses to one without, and
// nothing about the applicant is in any step that searches.
func TestWrite(t *testing.T) {
	l, cfg := home(t)
	m := &fakeModel{
		json: map[string]string{
			"cover.identify": `{"does":"rota software","employer":"Tidewell","kind":"employer","searches":["Tidewell rota software"]}`,
			"cover.pick":     `{"open":[1,99]}`,
			"cover.extract":  `{"quotes":[{"about":"customers","page":1,"quote":"Managers in 400 care homes open Tidewell before the handover."},{"about":"news","page":1,"quote":"Tidewell was bought by a larger company last year."}],"searches":[]}`,
			"cover.plan":     `{"a_musts":["Java"],"ask":"What if it is wrong?","gap":{"nearest":"","term":""},"opening":{"evidence":"W1","line":"Managers open Tidewell before the handover.","nearest":"F2"},"points":[{"asks":"why a job is slow","facts":["F1"],"tell":"a"}],"story":{"asks":"x","fact":"S1"},"thread":"t"}`,
			"cover.choose":   `{"a_why":"x","best":1}`,
			"cover.verify":   `{"sentences":[]}`,
		},
		text: map[string][]string{
			"cover.write":  {strings.Replace(goodLetter, "down to 6 minutes", "down by 93%", 1), goodLetter},
			"cover.revise": {goodLetter},
		},
	}
	w := &Writer{L: l, Cfg: cfg, Model: m, Backend: Local, Name: "fake", Drafts: 2, Now: func() time.Time { return time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC) },
		Web: &web.Client{Get: func(_ context.Context, target string) (string, string, error) {
			if strings.Contains(target, "duckduckgo") {
				return target, `<a class="result__a" href="https://tidewell.example/">Tidewell</a>`, nil
			}
			return target, "<!doctype html><p>Managers in 400 care homes open Tidewell before the handover.</p>", nil
		}}}
	got, err := w.Write(context.Background(), Input{ID: 7, JD: testJD, Role: "Backend Developer", Web: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Research.Quotes) != 1 || got.Research.Quotes[0].URL != "https://tidewell.example/" {
		t.Errorf("quotes: %+v", got.Research.Quotes)
	}
	if text := strings.Join(got.Paragraphs, " "); strings.Contains(text, "93%") || strings.Contains(text, "Dear") || len(got.Issues)+len(got.Cut) > 0 {
		t.Errorf("letter: %s\nissues %+v cut %q", text, got.Issues, got.Cut)
	}
	if strings.Contains(m.seen, "Harlow") || strings.Contains(m.seen, "Sam") || strings.Contains(m.seen, "Labels printed") {
		t.Error("a research step was told about the applicant")
	}
	if len(got.Facts) != 4 { // F1, F2, S1 and the practical line
		t.Errorf("facts on record: %+v", got.Facts)
	}
}

// A letter sits beside the CV when there is one, and one written before the CV
// existed is still found after.
func TestPathsFor(t *testing.T) {
	l, cfg := home(t)
	early := PathsFor(l, state.NewCache(), cfg, 7, "012")
	os.MkdirAll(filepath.Join(l.Output(), "2026-12-19_acme_012"), 0o755)
	if p := PathsFor(l, state.NewCache(), cfg, 7, "012"); filepath.Base(p.Dir) != "2026-12-19_acme_012" || filepath.Base(p.PDF) != "Sam-Reed-Cover-Letter.pdf" {
		t.Errorf("not beside the CV: %+v", p)
	}
	os.MkdirAll(early.Dir, 0o755)
	if p := PathsFor(l, state.NewCache(), cfg, 7, "012"); p.Dir != early.Dir {
		t.Errorf("the CV hid an earlier letter: %+v", p)
	}
}

// A letter already in place is renamed, whoever wrote it, and the PDF is made
// from the .md as it stands.
func TestSaveKeepsTheLastLetter(t *testing.T) {
	l, cfg := home(t)
	p := PathsFor(l, state.NewCache(), cfg, 7, "")
	os.MkdirAll(p.Dir, 0o755)
	os.WriteFile(p.MD, []byte("written by hand"), 0o644)
	if err := Save(p, &Letter{ID: 7, Date: "2026-12-19", Paragraphs: []string{"One.", "Two."}}, "Sam Reed"); err != nil {
		t.Fatal(err)
	}
	old, _ := filepath.Glob(filepath.Join(p.Dir, "Sam-Reed-Cover-Letter.*-*.md"))
	if len(old) != 1 {
		t.Fatalf("the earlier letter is gone: %v", old)
	}
	if b, _ := os.ReadFile(old[0]); string(b) != "written by hand" {
		t.Errorf("the earlier letter changed: %q", b)
	}
	md, _ := os.ReadFile(p.MD)
	tex := fillLetter("{{NAME}}|{{DATE}}|{{BODY}}", string(md)+"\nR&D at 50%\n", cfg.Candidate, time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC))
	for _, want := range []string{"Sam Reed|19 December 2026|Dear Hiring Team,", "One.\n\nTwo.", `Kind regards,\\` + "\nSam Reed", `R\&D at 50\%`} {
		if !strings.Contains(tex, want) {
			t.Errorf("missing %q in:\n%s", want, tex)
		}
	}
}

// The second read's complaints come back as issues, except that something was
// left out, and what it says about a wish or a question.
func TestVerify(t *testing.T) {
	l, cfg := home(t)
	m := &fakeModel{json: map[string]string{"cover.verify": `{"sentences":[
		{"claim":"applicant","n":1,"source":"F1","wrong":"Omits that it batched writes."},
		{"claim":"applicant","n":2,"source":"F1","wrong":"The CV says 6 minutes."},
		{"claim":"applicant","n":3,"source":"none","wrong":""},
		{"claim":"neither","n":4,"source":"none","wrong":""}]}`}}
	w := &Writer{L: l, Cfg: cfg, Backend: Local, Model: m}
	got, err := w.verify(context.Background(), []string{"I cut the import. It takes a minute. I ran the warehouse. I would like to talk."},
		Facts(cfg, Notes{}), Research{}, testSources(), map[string]string{})
	if err != nil || len(got) != 2 || !strings.HasPrefix(got[0].Sentence, "It takes") || !strings.HasPrefix(got[1].Sentence, "I ran") {
		t.Errorf("verify: %+v, %v", got, err)
	}
}
