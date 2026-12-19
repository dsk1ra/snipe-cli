package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/llm/ollama"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/cover"
	"github.com/dsk1ra/snipe-cli/internal/source/web"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// cmdCover writes a cover letter for one posting. Progress goes to stdout a
// line at a time, which is what the TUI's letter screen shows while it waits.
func cmdCover(args []string) error {
	l := layout()
	cfg, err := config.Load(l)
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("cover", flag.ExitOnError)
	backend := fs.String("backend", cfg.Cover.BackendOr(cover.Local), "local (Ollama) or claude (the claude CLI)")
	model := fs.String("model", "", "the backend's model (default: cover_letter in profile.yml)")
	noWeb := fs.Bool("no-web", !cfg.Cover.WebOn(), "do not research the company online")
	company := fs.String("company", "", "the employer, when the posting hides or misnames it")
	fresh := fs.Bool("fresh", false, "research the company again instead of reusing the last letter's")
	drafts := fs.Int("drafts", 0, "letters to choose from (default 3 local, 1 claude)")
	pdfOnly := fs.Bool("pdf", false, "only typeset the .md again, after editing it")
	ollamaURL := fs.String("ollama-url", ollama.DefaultURL, "Ollama base URL")
	// `snipe cover 742 --backend claude` is how it gets typed, and flag stops
	// at the first argument that is not one.
	var idArg string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		idArg, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if idArg == "" {
		idArg = fs.Arg(0)
	}
	id, err := strconv.Atoi(idArg)
	if err != nil {
		return errors.New("usage: snipe cover <id> [--backend local|claude] [--no-web] [--company NAME] [--pdf]")
	}

	// Not signalCtx: its first signal means "finish the stage", and a letter
	// has no stage worth finishing.
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	in, p, err := cover.Open(l, state.NewCache(), cfg, id)
	if err != nil {
		return err
	}
	typeset := func() error {
		if _, err := os.Stat(p.MD); err != nil {
			return fmt.Errorf("#%d has no letter yet: `snipe cover %d` writes one", id, id)
		}
		pages, err := cover.RenderPDF(ctx, l, cfg, p)
		if err != nil {
			return err
		}
		fmt.Println(p.PDF)
		if pages > 1 {
			fmt.Printf("it runs to %d pages: shorten %s and typeset it again with --pdf\n", pages, p.MD)
		}
		return nil
	}
	if *pdfOnly {
		return typeset()
	}

	in.Company, in.Web = *company, !*noWeb
	w := &cover.Writer{L: l, Cfg: cfg, Backend: *backend, Web: web.New(), Drafts: *drafts,
		Log: func(f string, a ...any) { fmt.Printf("  "+f+"\n", a...) }}
	switch *backend {
	case cover.Local:
		w.Name = firstOf(*model, cfg.Cover.Model, ollama.ModelCover)
		if w.Drafts == 0 {
			w.Drafts = 3
		}
		cl := ollama.New(*ollamaURL, ollama.NewTimingLog(l.Timings()))
		probe, cancel := context.WithTimeout(ctx, 5*time.Second)
		have, err := cl.Up(probe)
		cancel()
		if err != nil {
			return fmt.Errorf("%w — start it with: ollama serve", err)
		}
		if !hasModel(have, w.Name) {
			return fmt.Errorf("model %q is not in Ollama; `ollama list` shows what is, and docs/SETUP.md builds snipe's own", w.Name)
		}
		if state.Active(l.Lock()) {
			w.Log("a run is using the models too, so this will take longer")
		}
		w.Model = cover.LocalModel{OL: cl, Name: w.Name, ID: id}
	case cover.Claude:
		w.Name = firstOf(*model, cfg.Cover.ClaudeModel)
		w.Model = cover.ClaudeModel{Name: w.Name}
	default:
		return fmt.Errorf("unknown backend %q: local or claude", *backend)
	}

	var cached *cover.Research
	if !*fresh && *company == "" && in.Web {
		cached = p.Cached()
	}
	letter, err := w.Write(ctx, in, cached)
	if err != nil {
		return err
	}
	if err := cover.Save(p, letter, cfg.Candidate.FullName); err != nil {
		return err
	}
	fmt.Print("\n" + letter.Markdown(cfg.Candidate.FullName) + "\n")
	fmt.Print(letter.Report())
	// The letter is written whether or not LaTeX is installed.
	if err := typeset(); err != nil {
		fmt.Fprintf(os.Stderr, "no PDF: %v\n%s\n", err, p.MD)
	}
	return nil
}

func firstOf(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}
