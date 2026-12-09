package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/sync/errgroup"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/cv/ledger"
	"github.com/dsk1ra/snipe-cli/internal/llm/embed"
	"github.com/dsk1ra/snipe-cli/internal/llm/ollama"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/extract"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/phase1"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/phase2"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/phase3"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/run"
	"github.com/dsk1ra/snipe-cli/internal/source/providers"
	"github.com/dsk1ra/snipe-cli/internal/source/registry"
	"github.com/dsk1ra/snipe-cli/internal/source/scan"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
	"github.com/dsk1ra/snipe-cli/internal/store/tracker"
	"github.com/dsk1ra/snipe-cli/internal/tui"
)

func cmdTUI() error {
	l := layout()
	// No cv.md is a fresh install: ask who the CV is for before anything else.
	// One still at the root predates config/, and the form would start a second.
	if _, err := os.Stat(filepath.Join(l.Home, "cv.md")); err == nil {
		return errors.New("cv.md now lives in config/: run snipe doctor for the moves")
	}
	if _, err := os.Stat(l.CV()); errors.Is(err, os.ErrNotExist) {
		ok, err := tui.Onboard(l)
		if err != nil || !ok {
			return err
		}
	}
	p := tea.NewProgram(tui.New(l))
	_, err := p.Run()
	return err
}

// cmdOnboard shows the first-run form without a fresh install: it writes into a
// temp home, prints the result and deletes it, so the real cv.md and profile.yml
// are never touched.
func cmdOnboard() error {
	tmp, err := os.MkdirTemp("", "snipe-onboard-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	l := paths.Layout{Home: tmp, Code: layout().Code}
	ok, err := tui.Onboard(l)
	if err != nil || !ok {
		return err
	}
	for _, f := range []string{l.CV(), l.ProfileYML()} {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		// profile.yml is the whole example after the candidate block; that part
		// is not the form's.
		out, _, _ := strings.Cut(string(b), "\ntarget_roles:")
		fmt.Printf("── %s ──\n%s\n\n", strings.TrimPrefix(f, tmp+"/"), strings.TrimSpace(out))
	}
	return nil
}

// parseRun reads `snipe run`'s flags.
func parseRun(args []string) (run.Options, error) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	opt := run.DefaultOptions()
	fs.IntVar(&opt.OnlyID, "only-id", 0, "process just this offer")
	fs.IntVar(&opt.StartFrom, "start-from", 0, "skip offers below this id")
	fs.BoolVar(&opt.RetryFailed, "retry-failed", false, "re-run failed offers from scratch, ignoring the retry limit")
	fs.BoolVar(&opt.Drain, "drain", false, "work through the queue file")
	fs.BoolVar(&opt.SkipPhase1, "skip-phase1", false, "skip scoring")
	fs.BoolVar(&opt.SkipPhase2, "skip-phase2", false, "skip evaluation")
	fs.BoolVar(&opt.SkipPhase3, "skip-phase3", false, "skip CV tailoring")
	fs.BoolVar(&opt.DryRun, "dry-run", false, "show what would run")
	fs.Float64Var(&opt.P1Threshold, "p1-threshold", opt.P1Threshold, "Phase 1→2 gate; 0 disables it")
	fs.Float64Var(&opt.Threshold, "threshold", 0, "Phase 2→3 gate (default: from profile.yml, else 3.0)")
	fs.IntVar(&opt.ParallelScore, "parallel-score", opt.ParallelScore, "Phase 1 workers")
	fs.IntVar(&opt.ParallelEval, "parallel-eval", opt.ParallelEval, "Phase 2 workers")
	fs.IntVar(&opt.ParallelPDF, "parallel-pdf", opt.ParallelPDF, "Phase 3 workers (VRAM-shared — keep low)")
	fs.StringVar(&opt.OllamaURL, "ollama-url", ollama.DefaultURL, "Ollama base URL")
	err := fs.Parse(args)
	return opt, err
}

func cmdRun(args []string) error {
	opt, err := parseRun(args)
	if err != nil {
		return err
	}

	l := layout()
	cfg, err := config.Load(l)
	if err != nil {
		return err
	}
	if opt.Threshold == 0 {
		opt.Threshold = cfg.Thresholds.AutoPDFScore
	}

	// Timing is on by default: the per-JD budget is only enforceable if it is
	// measured, and an append per model call costs nothing. SNIPE_TIMING= mutes it.
	timingPath := l.Timings()
	if v, set := os.LookupEnv("SNIPE_TIMING"); set {
		timingPath = v
	}
	tl := ollama.NewTimingLog(timingPath)
	cl := ollama.New(opt.OllamaURL, tl)

	if !opt.DryRun {
		probe, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		models, err := cl.Up(probe)
		cancel()
		if err != nil {
			return fmt.Errorf("%w — start it with: ollama serve", err)
		}
		if err := requireModels(models, opt, cfg); err != nil {
			return err
		}
	}

	st, err := state.Open(l.State())
	if err != nil {
		return err
	}
	scorer := &phase1.Scorer{
		L: l, Cfg: cfg, OL: cl, Model: ollama.ModelScreen, Store: st,
		Timeout: 120 * time.Second,
	}
	// Without the prompt the word-list caps decide, as before.
	if sys, err := config.Prompt(l, "p1-extract.md"); err == nil {
		scorer.Extract = extract.New(cl, l.CacheDir(), ollama.ModelScreen, sys)
		// The CV side of the stack cap classifies the ledger's entities. No
		// ledger or prompt leaves the stack table in charge.
		if cvSys, err := config.Prompt(l, "p1-cvstack.md"); err == nil {
			scorer.Extract.CVSystem = cvSys
			if led, err := ledger.Load(l.CVLedger()); err == nil {
				scorer.Extract.Entities = led.EntityNames()
			}
		}
	}
	cache := state.NewCache()

	ix := &embed.Indexer{
		OL: cl, CVPath: l.CVIndex(),
		JDPath: l.JDIndex(), JDsDir: l.JDs(),
	}
	evaluator := &phase2.Evaluator{
		L: l, Cfg: cfg, OL: cl, IX: ix, Store: st,
		Model: ollama.ModelEval, NumCtx: 8192,
		Extract: scorer.Extract, Timeout: 300 * time.Second, RAG: os.Getenv("SNIPE_NO_RAG") == "", Threshold: opt.Threshold,
	}

	ph := run.Phases{
		Score: scorer.Run,
		Eval: func(ctx context.Context, id int, ck *state.Checkpoint) error {
			// The report number is allocated per offer, against both the files
			// on disk and any number already recorded in state, so a report and
			// its tracker row cannot disagree about it.
			evaluator.ReportNum = phase2.NextReportNum(l.Reports(), st.Rows())
			return evaluator.Run(ctx, id, ck)
		},
		// EvalScore reads the authoritative, code-computed Phase 2 score back
		// off the eval artifact, for the Phase 3 gate.
		EvalScore: func(id int) (float64, bool) {
			a := cache.Eval(l.Evals(), id)
			if a == nil || a.Status != state.P2Evaled {
				return 0, false
			}
			return a.Score, true
		},
	}

	tailor := &phase3.Tailor{L: l, Cfg: cfg, OL: cl, Store: st, Cache: cache}
	ph.PDF = tailor.Run

	r := run.New(l, opt, ph, st, cl, tl)
	ctx, cleanup := signalCtx(r.RequestStop)
	defer cleanup()

	err = r.Run(ctx)
	if errors.Is(err, run.ErrStopped) {
		fmt.Println("stopped — `snipe run` resumes from the checkpoints")
		return nil
	}
	return err
}

func hasModel(available []string, want string) bool {
	return slices.ContainsFunc(available, func(got string) bool {
		return got == want || strings.HasPrefix(got, want+":")
	})
}

// requireModels fails before the first offer rather than during it.
func requireModels(available []string, opt run.Options, cfg *config.Config) error {
	need := []string{}
	if !opt.SkipPhase1 {
		need = append(need, ollama.ModelScreen)
	}
	if !opt.SkipPhase2 {
		need = append(need, ollama.ModelEval, ollama.ModelEmbed)
	}
	// Phase 3 ranks the CV's bullets against the posting's requirements with
	// the embedder, then reranks them with the judge.
	if !opt.SkipPhase3 {
		need = append(need, ollama.ModelEmbed, ollama.ModelJudge)
	}
	for _, want := range need {
		if !hasModel(available, want) {
			return fmt.Errorf("model %q not in Ollama (have: %s)\nbuild it: ollama create %s -f prompts/Modelfile.%s",
				want, strings.Join(available, ", "), want, want)
		}
	}
	return nil
}

func cmdAdd(args []string) error {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	jd := fs.String("jd", "", "the job description text")
	file := fs.String("f", "", "read the job description from a file, or - for stdin")
	link := fs.String("link", "", "the posting URL, kept for tracking (never fetched)")
	queueOnly := fs.Bool("queue", false, "queue it without running")
	if err := fs.Parse(args); err != nil {
		return err
	}

	body := *jd
	switch {
	case *file == "-":
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		body = string(b)
	case *file != "":
		b, err := os.ReadFile(*file)
		if err != nil {
			return err
		}
		body = string(b)
	}
	body = strings.TrimSpace(body)
	if len(body) < 100 {
		return fmt.Errorf("JD too short (%d chars) — paste the full description", len(body))
	}

	l := layout()
	offers, err := state.LoadOffers(l.Input())
	if err != nil {
		return err
	}
	if *link != "" {
		for _, o := range offers {
			if o.URL == *link {
				return fmt.Errorf("that link is already in the pipeline as #%d — rerun it with: snipe run --only-id %d --retry-failed", o.ID, o.ID)
			}
		}
	}
	id := state.NextOfferID(offers)
	url := *link
	if url == "" {
		url = "manual:snipe-" + strconv.Itoa(id)
	}
	if err := os.MkdirAll(l.JDs(), 0o755); err != nil {
		return err
	}
	// The JD text is what all three phases read; nothing is ever fetched for a
	// manual offer, and the link is kept only for tracking.
	if err := os.WriteFile(filepath.Join(l.JDs(), strconv.Itoa(id)+".txt"), []byte(body), 0o644); err != nil {
		return err
	}
	if err := state.AppendOffer(l.Input(), state.Offer{
		ID: id, URL: url, Source: "snipe",
		Notes: "manual JD " + time.Now().Format("2006-01-02"),
	}); err != nil {
		return err
	}
	fmt.Printf("added offer #%d (%d chars)\n", id, len(body))

	// A run already holding the lock means queue, not collide.
	if *queueOnly || state.Active(l.Lock()) {
		f, err := os.OpenFile(l.Queue(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err := fmt.Fprintf(f, "%d\n", id); err != nil {
			return err
		}
		if state.Active(l.Lock()) {
			fmt.Println("queued — the active run picks it up when it finishes")
		} else {
			fmt.Println("queued — process it with: snipe run --drain")
		}
		return nil
	}
	return cmdRun([]string{"--only-id", strconv.Itoa(id)})
}

func cmdDoctor() error {
	l := layout()
	fmt.Printf("data root: %s\ncode root: %s\n\n", l.Home, l.Code)

	var problems int
	check := func(path, what string, required bool) {
		if _, err := os.Stat(path); err != nil {
			if required {
				problems++
				fmt.Printf("  MISSING  %-28s %s\n", what, path)
			} else {
				fmt.Printf("  absent   %-28s %s\n", what, path)
			}
			return
		}
		fmt.Printf("  ok       %-28s\n", what)
	}
	check(l.CV(), "config/cv.md", true)
	// config/profile.md is a hard runtime dependency of Phases 1 and 2, not a
	// nicety: both read it at call time.
	check(l.ProfileMD(), "config/profile.md", true)
	check(l.ProfileYML(), "config/profile.yml", true)
	check(l.Prompt("p1-score.md"), "prompts/", true)
	check(l.Template("cv-template.tex"), "templates/", true)
	check(l.Input(), "batch/state/batch-input.tsv", false)
	check(l.State(), "batch/state/local-state.tsv", false)

	// cv.md, article-digest.md and portals.yml lived at the root, and the Phase 1
	// prompt had another name. A file left at its old path is never read.
	for _, m := range [][2]string{
		{filepath.Join(l.Home, "cv.md"), l.CV()},
		{filepath.Join(l.Home, "article-digest.md"), l.Digest()},
		{filepath.Join(l.Home, "portals.yml"), l.Portals()},
		{l.Prompt("ollama-score-prompt.local.md"), l.Prompt("p1-score.local.md")},
	} {
		if _, err := os.Stat(m[0]); err == nil {
			problems++
			fmt.Printf("  OLD PATH mv %s %s\n", m[0], m[1])
		}
	}

	// The user layer, checked for content rather than existence — cv-sync-check.mjs's
	// live half. Its other two checks (hardcoded metrics in modes/_shared.md,
	// article-digest.md freshness) target files that exist in neither tree, so
	// they are not ported: a check that can never fire is worse than absent,
	// because it reads as coverage.
	//
	// Warnings, not problems: a short CV or an unedited profile still runs, it
	// just will not run well, and failing `doctor` over it would block a first
	// setup at exactly the moment the message is most useful.
	for _, w := range userLayerWarnings(l) {
		fmt.Printf("  warn     %s\n", w)
	}

	if _, err := config.Load(l); err != nil {
		problems++
		fmt.Printf("\n  config: %v\n", err)
	}
	rows, err := state.Load(l.State())
	if err != nil {
		problems++
		fmt.Printf("\n  state: %v\n", err)
	} else {
		fmt.Printf("\n%d state rows\n", len(rows))
		// The corruption class worth naming: a row marked evaled whose report
		// was never written is unreachable by every other code path.
		cache := state.NewCache()
		for id, r := range rows {
			if r.P2Status != state.P2Evaled {
				continue
			}
			if _, ok := cache.ReportFile(l.Reports(), r.ReportNum); !ok {
				problems++
				fmt.Printf("  #%d evaled but report %q is not on disk — `snipe run` will reset it\n", id, r.ReportNum)
			}
		}
	}
	// The tracker's own integrity — verify-pipeline.mjs's live checks. Only the
	// ones that can actually fire: its states.yml cross-check and its
	// pending-TSV sweep are covered by tracker.Merge and by the additions dir
	// below, and a check that can never fail reads as coverage it is not.
	apps, err := tracker.LoadApplications(l.Tracker())
	if err != nil {
		problems++
		fmt.Printf("\n  tracker: %v\n", err)
	} else if len(apps) > 0 {
		fmt.Printf("\n%d tracker rows\n", len(apps))
		seen := map[int]bool{}
		for _, a := range apps {
			if seen[a.Num] {
				problems++
				fmt.Printf("  #%d appears twice in the tracker\n", a.Num)
			}
			seen[a.Num] = true
			// A link pointing at a report that is not on disk is the one
			// tracker defect that costs something: the row's evidence is gone.
			rel, ok := tracker.ReportPath(a.Report)
			if !ok {
				continue
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(l.Tracker()), rel)); err != nil {
				problems++
				fmt.Printf("  #%d links %s, which is not on disk\n", a.Num, rel)
			}
		}
		// Repairs are a nudge, not a problem: none of them lose anything, and
		// `snipe tracker fix` is the thing that applies them.
		if fix, err := tracker.Fix(l.Tracker(), l.Home, false); err == nil {
			if n := fix.Changed(); n > 0 {
				fmt.Printf("  %d row(s) would change — run `snipe tracker fix --dry-run`\n", n)
			}
			for _, u := range fix.Unknown {
				fmt.Printf("  warn     status %s maps to nothing canonical\n", u)
			}
		}
	}
	if ents, err := os.ReadDir(l.Additions()); err == nil {
		pending := 0
		for _, e := range ents {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".tsv") {
				pending++
			}
		}
		if pending > 0 {
			fmt.Printf("  %d pending tracker addition(s) — the next `snipe run` merges them\n", pending)
		}
	}

	if problems == 0 {
		fmt.Println("\nno problems found")
		return nil
	}
	return fmt.Errorf("%d problem(s) found", problems)
}

// userLayerWarnings reports a user layer that is present but not yet filled in.
func userLayerWarnings(l paths.Layout) []string {
	var out []string
	if b, err := os.ReadFile(l.CV()); err == nil && len(strings.TrimSpace(string(b))) < 100 {
		out = append(out, "cv.md is under 100 characters — is it the whole CV?")
	}
	b, err := os.ReadFile(l.ProfileYML())
	if err != nil {
		return out
	}
	yml := string(b)
	for _, field := range []string{"full_name", "email", "location"} {
		if !strings.Contains(yml, field) {
			out = append(out, "config/profile.yml has no "+field)
		}
	}
	// The example file ships this name; finding it means the copy was never edited.
	if strings.Contains(yml, "Jane Smith") {
		out = append(out, "config/profile.yml still carries the example data")
	}
	return out
}

// cmdScan resolves every enabled portals.yml entry to a provider, fetches, and
// queues what survives the filters.
func cmdScan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	dryRun := fs.Bool("dry-run", false, "report what would be queued, write nothing")
	company := fs.String("company", "", "only entries whose name contains this")
	if err := fs.Parse(args); err != nil {
		return err
	}
	l := layout()
	cfg, err := scan.LoadConfig(l.Portals())
	if err != nil {
		return fmt.Errorf("portals.yml: %w — run onboarding first", err)
	}
	// The registry's boards are scanned whenever it exists: building it with
	// `snipe registry` is the opt-in.
	reg, err := registry.Load(l.Registry())
	if err != nil {
		return err
	}
	fromRegistry := cfg.AddBoards(registry.Entries(reg))
	if *company != "" {
		cfg.TrackedCompanies = filterByName(cfg.TrackedCompanies, *company)
		cfg.JobBoards = filterByName(cfg.JobBoards, *company)
	}
	now := time.Now()
	mem := scan.Memory{Input: l.Input(), History: l.ScanHistory(), Tracker: l.Tracker()}
	known, err := scan.Load(mem, cfg.RecheckAfterDays(), now)
	if err != nil {
		return err
	}
	fmt.Printf("scanning %d companies (%d from the registry), %d boards — %d URLs, %d company+role pairs already known\n",
		len(cfg.TrackedCompanies), fromRegistry, len(cfg.JobBoards), len(known.URLs), len(known.Roles))

	ctx, cleanup := signalCtx(func() {})
	defer cleanup()
	res := scan.Run(ctx, cfg, providers.NewHTTP(), known, now)

	for _, e := range res.Errors {
		fmt.Fprintf(os.Stderr, "  WARN: %v\n", e)
	}
	fmt.Printf("%d fetched | dropped %d title, %d location, %d age, %d duplicate, %d same role | %d new\n",
		res.Fetched, res.Filtered.Title, res.Filtered.Location, res.Filtered.Age,
		res.Filtered.Duplicate, res.Filtered.Role, len(res.Kept))
	if cfg.Placing() && len(res.Kept) > 0 {
		by := map[string]int{}
		for _, j := range res.Kept {
			by[scan.Place(j.Location).Label()]++
		}
		var parts []string
		for _, l := range []string{"West Midlands", "West Midlands + London", "London", "UK-wide", "elsewhere in the UK", "unplaced"} {
			if by[l] > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", by[l], l))
			}
		}
		fmt.Printf("new by place: %s\n", strings.Join(parts, ", "))
	}

	if *dryRun {
		for _, j := range res.Kept {
			where := ""
			if cfg.Placing() {
				where = " [" + scan.Place(j.Location).Label() + "]"
			}
			fmt.Printf("  %s — %s · %s%s (%s)\n", j.Company, j.Title, cmp.Or(j.Location, "no location"), where, j.URL)
		}
		return nil
	}
	day := now.Format("2006-01-02")
	n, err := scan.Append(l.Input(), res.Kept, "pipeline-scan-"+day)
	if err != nil {
		return err
	}
	// The history is written after the queue, and a failure to write it is
	// reported rather than fatal: the offers are already queued, and the cost
	// of the missing rows is that a later scan offers them again.
	if err := scan.AppendHistory(l.ScanHistory(), res.Kept, day, "added"); err != nil {
		fmt.Fprintf(os.Stderr, "  WARN: scan-history not updated: %v\n", err)
	}
	if n > 0 {
		fmt.Printf("queued %d — `snipe run` scores them\n", n)
	}
	return nil
}

// cmdRegistry rebuilds data/registry.tsv: every employer the gender pay gap
// service lists, and the ATS behind each one's careers page.
//
// A stop keeps what was resolved. The first signal finishes the sites in
// flight, the second drops them, and either way the file is written; the next
// build resolves only what is left.
func cmdRegistry(args []string) error {
	fs := flag.NewFlagSet("registry", flag.ExitOnError)
	workers := fs.Int("workers", 24, "sites resolved at a time")
	maxAge := fs.Int("max-age", 30, "days a site's resolution is reused before it is checked again")
	if err := fs.Parse(args); err != nil {
		return err
	}
	l := layout()
	now := time.Now()
	web := registry.NewWeb()
	var stopping atomic.Bool
	ctx, cleanup := signalCtx(func() { stopping.Store(true) })
	defer cleanup()

	prev, err := registry.Load(l.Registry())
	if err != nil {
		return err
	}
	es, err := registry.Download(ctx, web, now)
	if err != nil {
		return fmt.Errorf("pay gap data: %w", err)
	}
	todo := registry.Carry(es, prev, now, *maxAge)
	withSite := 0
	for _, e := range es {
		if e.Site != "" {
			withSite++
		}
	}
	fmt.Printf("%d employers, %d with a website — %d sites to resolve, %d at a time\n", len(es), withSite, len(todo), *workers)

	type outcome struct{ ats, board string }
	var mu sync.Mutex
	got := map[string]outcome{}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(*workers)
	r := registry.Resolver{G: web}
	for _, site := range todo {
		if stopping.Load() || gctx.Err() != nil {
			break
		}
		g.Go(func() error {
			if stopping.Load() {
				return nil
			}
			ats, board := r.Resolve(gctx, site)
			// A crawl cut short by the second signal reads as Unreachable,
			// which is the cancel talking, not the site.
			if gctx.Err() != nil {
				return nil
			}
			mu.Lock()
			got[site] = outcome{ats, board}
			n := len(got)
			mu.Unlock()
			if n%250 == 0 {
				fmt.Fprintf(os.Stderr, "  %d/%d resolved\n", n, len(todo))
			}
			return nil
		})
	}
	_ = g.Wait() // workers never return an error

	day := now.Format("2006-01-02")
	tally := map[string]int{}
	for i := range es {
		if o, ok := got[es[i].Site]; ok {
			es[i].ATS, es[i].Board, es[i].Checked = o.ats, o.board, day
		}
		if es[i].Site != "" {
			tally[cmp.Or(es[i].ATS, "not yet resolved")]++
		}
	}
	if err := registry.Save(l.Registry(), es); err != nil {
		return err
	}
	names := make([]string, 0, len(tally))
	for k := range tally {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool { return tally[names[i]] > tally[names[j]] })
	fmt.Printf("wrote %s — employers by ATS:\n", l.Registry())
	for _, k := range names {
		fmt.Printf("  %6d  %s\n", tally[k], k)
	}
	return nil
}

func filterByName(in []providers.Entry, want string) []providers.Entry {
	want = strings.ToLower(want)
	var out []providers.Entry
	for _, e := range in {
		if strings.Contains(strings.ToLower(e.Name), want) {
			out = append(out, e)
		}
	}
	return out
}

// cmdTracker is the tracker's maintenance corner: the three one-shot Node
// scripts (dedup-tracker, normalize-statuses, tracker-links) folded into one
// pass over applications.md.
func cmdTracker(args []string) error {
	if len(args) == 0 || args[0] != "fix" {
		return fmt.Errorf("usage: snipe tracker fix [--dry-run]")
	}
	fs := flag.NewFlagSet("tracker fix", flag.ExitOnError)
	dryRun := fs.Bool("dry-run", false, "report what would change, write nothing")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	l := layout()
	res, err := tracker.Fix(l.Tracker(), l.Home, !*dryRun)
	if err != nil {
		return err
	}
	for _, group := range []struct {
		label string
		lines []string
	}{
		{"status", res.Statuses},
		{"removed", res.Removed},
		{"link", res.Links},
		{"kept", res.Protected},
		{"unknown", res.Unknown},
	} {
		for _, line := range group.lines {
			fmt.Printf("  %-8s %s\n", group.label, line)
		}
	}
	if res.Changed() == 0 {
		fmt.Println("tracker is clean")
		return nil
	}
	if *dryRun {
		fmt.Printf("\n%d change(s) — re-run without --dry-run to apply\n", res.Changed())
		return nil
	}
	fmt.Printf("\n%d change(s) written to %s\n", res.Changed(), l.Tracker())
	return nil
}

// cmdTailor is the two after-the-fact steps on a finished CV: suggest asks the
// model for rewordings, rebuild renders the PDF with the accepted ones. They are
// separate commands because the person decides between them.
func cmdTailor(name string, args []string) error {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	ollamaURL := fs.String("ollama-url", ollama.DefaultURL, "Ollama base URL")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: snipe %s <id>", name)
	}
	id, err := strconv.Atoi(fs.Arg(0))
	if err != nil {
		return fmt.Errorf("%q is not an offer id", fs.Arg(0))
	}

	l := layout()
	cfg, err := config.Load(l)
	if err != nil {
		return err
	}
	st, err := state.Open(l.State())
	if err != nil {
		return err
	}
	t := &phase3.Tailor{L: l, Cfg: cfg, Store: st, Cache: state.NewCache(),
		OL: ollama.New(*ollamaURL, ollama.NewTimingLog(l.Timings()))}
	ctx, cleanup := signalCtx(func() {})
	defer cleanup()

	if name == "suggest" {
		n, err := t.Suggest(ctx, id)
		if err != nil {
			return err
		}
		fmt.Printf("#%d: %d suggestion(s)\n", id, n)
		return nil
	}
	n, pages, err := t.Rebuild(ctx, id)
	if err != nil {
		return err
	}
	fmt.Printf("#%d: rebuilt with %d accepted change(s), %d page(s)\n", id, n, pages)
	return nil
}
