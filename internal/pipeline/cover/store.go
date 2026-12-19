package cover

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/cv/fill"
	"github.com/dsk1ra/snipe-cli/internal/cv/pdf"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
	"github.com/dsk1ra/snipe-cli/internal/text"
)

// File records how a letter came about, beside the letter.
const File = "cover-letter.json"

// Paths are one offer's letter on disk.
type Paths struct{ Dir, MD, PDF, JSON string }

// PathsFor is where an offer's letter goes: the CV's folder when Phase 3 made
// one, else a folder of its own. Letters are for any posting, and most
// postings never earn a CV. One that started in its own folder stays there, or
// a CV made later would hide it.
func PathsFor(l paths.Layout, c *state.Cache, cfg *config.Config, id int, reportNum string) Paths {
	dir := filepath.Join(l.CoverDir(), strconv.Itoa(id))
	if _, err := os.Stat(dir); err != nil {
		if cv, ok := c.ResultDir(l.Output(), reportNum); ok {
			dir = cv
		}
	}
	name := strings.Join(strings.Fields(cfg.Candidate.FullName), "-")
	if name != "" {
		name += "-"
	}
	base := filepath.Join(dir, name+"Cover-Letter")
	return Paths{Dir: dir, MD: base + ".md", PDF: base + ".pdf", JSON: filepath.Join(dir, File)}
}

// Open finds what is known about an offer: its posting, what the pipeline read
// off it, and where its letter belongs. The posting is the only thing needed,
// so it works on an offer no phase has touched.
func Open(l paths.Layout, c *state.Cache, cfg *config.Config, id int) (Input, Paths, error) {
	jd, err := os.ReadFile(filepath.Join(l.JDs(), strconv.Itoa(id)+".txt"))
	if err != nil {
		return Input{}, Paths{}, fmt.Errorf("#%d has no job description yet: %w", id, err)
	}
	in := Input{ID: id, JD: text.CleanJD(string(jd), 7000), Role: "the role"}
	rows, err := state.Load(l.State())
	if err != nil {
		return in, Paths{}, err
	}
	row := rows[id]
	if in.URL = row.URL; in.URL == "" {
		offers, _ := state.LoadOffers(l.Input())
		for _, o := range offers {
			if o.ID == id {
				in.URL = o.URL
			}
		}
	}
	for _, a := range []*state.Artifact{c.Score(l.Scores(), id), c.Eval(l.Evals(), id)} {
		if a != nil {
			in.Role = first(a.Role, in.Role)
			in.Listed = first(a.Company, in.Listed)
		}
	}
	return in, PathsFor(l, c, cfg, id, row.ReportNum), nil
}

// Load reads the record of an offer's letter. A letter written by hand has none.
func Load(p Paths) (*Letter, error) {
	b, err := os.ReadFile(p.JSON)
	if err != nil {
		return nil, err
	}
	var l Letter
	return &l, json.Unmarshal(b, &l)
}

// Cached is the research behind an offer's existing letter, or nil.
func (p Paths) Cached() *Research {
	l, err := Load(p)
	if err != nil || l.Research.Company == "" || len(l.Research.Quotes) == 0 {
		return nil
	}
	return &l.Research
}

// Markdown is the letter as a person edits it: greeting, paragraphs, sign-off.
func (l *Letter) Markdown(name string) string {
	return "Dear Hiring Team,\n\n" + strings.Join(l.Paragraphs, "\n\n") + "\n\nKind regards,\n" + name + "\n"
}

// Report is what the person should know before sending it: where the company
// statements came from, and what was cut or is still in doubt.
func (l *Letter) Report() string {
	var b strings.Builder
	if l.Research.Note != "" {
		fmt.Fprintf(&b, "research: %s\n", l.Research.Note)
	}
	for _, q := range l.Research.Quotes {
		if q.ID == l.Plan.Opening.Quote {
			fmt.Fprintf(&b, "opens on: %q\n  %s\n", q.Text, q.URL)
		}
	}
	for _, s := range l.Cut {
		fmt.Fprintf(&b, "cut, no source: %s\n", s)
	}
	for _, i := range l.Issues {
		fmt.Fprintf(&b, "check: %s", i.Problem)
		if i.Sentence != "" {
			fmt.Fprintf(&b, "\n  in: %s", i.Sentence)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "written in %ds with %s\n", l.Seconds, first(l.Model, l.Backend))
	return b.String()
}

// Save writes the letter and its record. A letter already there is renamed with
// the time it was last touched, never overwritten: it may have been written or
// edited by hand.
func Save(p Paths, l *Letter, name string) error {
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return err
	}
	for _, f := range []string{p.MD, p.PDF} {
		if err := setAside(f); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	if err := state.WriteAtomic(p.JSON, b); err != nil {
		return err
	}
	return state.WriteAtomic(p.MD, []byte(l.Markdown(name)))
}

func setAside(path string) error {
	st, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext) + "." + st.ModTime().Format("2006-01-02-150405")
	to := stem + ext
	for n := 2; ; n++ {
		if _, err := os.Stat(to); errors.Is(err, os.ErrNotExist) {
			return os.Rename(path, to)
		}
		to = fmt.Sprintf("%s-%d%s", stem, n, ext)
	}
}

// RenderPDF typesets the .md as it stands, so an edit made by hand is what gets
// sent. The header is the CV's.
func RenderPDF(ctx context.Context, l paths.Layout, cfg *config.Config, p Paths) (pages int, err error) {
	md, err := os.ReadFile(p.MD)
	if err != nil {
		return 0, err
	}
	tpl, err := os.ReadFile(l.Template("cover-letter.tex"))
	if err != nil {
		return 0, err
	}
	date := time.Now()
	if rec, err := Load(p); err == nil {
		if t, err := time.Parse("2006-01-02", rec.Date); err == nil {
			date = t
		}
	}
	res, err := pdf.Render(ctx, fillLetter(string(tpl), string(md), cfg.Candidate, date), p.PDF)
	return res.Pages, err
}

func fillLetter(tpl, md string, c config.Candidate, date time.Time) string {
	var ps []string
	for _, p := range paraRe.Split(strings.TrimSpace(strings.ReplaceAll(md, "\r", "")), -1) {
		// A single line break is kept: it is what puts the name under the
		// sign-off. Wrapped prose from an editor has none inside a paragraph.
		lines := strings.Split(strings.TrimSpace(p), "\n")
		for i := range lines {
			lines[i] = fill.Escape(strings.TrimSpace(lines[i]))
		}
		sep := " "
		if len(lines[0]) < 40 {
			sep = `\\` + "\n"
		}
		ps = append(ps, strings.Join(lines, sep))
	}
	return strings.NewReplacer(
		"{{NAME}}", fill.Escape(c.FullName),
		"{{CONTACT}}", fill.Contact(c),
		"{{DATE}}", date.Format("2 January 2006"),
		"{{BODY}}", strings.Join(ps, "\n\n"),
	).Replace(tpl)
}
