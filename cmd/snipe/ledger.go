package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/dsk1ra/snipe-cli/internal/cv/ledger"
	"github.com/dsk1ra/snipe-cli/internal/llm/embed"
	"github.com/dsk1ra/snipe-cli/internal/llm/ollama"
)

// cmdLedger builds the fact ledger from cv.md and article-digest.md, merging
// into the one on disk. --check only reads: it says what a build would send to
// the model, so a cv.md edit can be seen before it costs GPU time.
func cmdLedger(args []string) error {
	fs := flag.NewFlagSet("ledger", flag.ExitOnError)
	tidy := fs.Bool("tidy", false, "re-normalise figures and must_keep on the stored ledger; no model call")
	check := fs.Bool("check", false, "list what is stale; do not call the model or write")
	ollamaURL := fs.String("ollama-url", ollama.DefaultURL, "Ollama base URL")
	if err := fs.Parse(args); err != nil {
		return err
	}
	l := layout()
	cv, err := os.ReadFile(l.CV())
	if err != nil {
		return err
	}
	digest := embed.ReadFileOr(l.Digest())
	old, err := ledger.Load(l.CVLedger())
	if err != nil {
		return fmt.Errorf("%s: %w", l.CVLedger(), err)
	}

	if *tidy {
		n := ledger.TidyAll(old)
		if err := ledger.Save(l.CVLedger(), old); err != nil {
			return err
		}
		fmt.Printf("tidied %d fact(s)\n", n)
		return nil
	}
	if *check {
		s := ledger.Diff(string(cv), digest, old)
		if old.CVHash == ledger.CVHash(string(cv), digest) && s.New == 0 {
			fmt.Printf("current: %d entries, %d bullets\n", s.Entries, s.Bullets)
			return nil
		}
		fmt.Printf("stale: %d new or edited bullet(s) to decompose in %d call(s), %d reused, %d gone from cv.md\n",
			s.New, s.Calls, s.Reused, s.Dropped)
		return nil
	}

	system, err := os.ReadFile(l.Prompt("p3-ledger.md"))
	if err != nil {
		return err
	}
	ctx, cleanup := signalCtx(func() {})
	defer cleanup()
	next, s, err := ledger.Build(ctx, ollama.New(*ollamaURL, ollama.NewTimingLog(l.Timings())),
		string(system), string(cv), digest, old)
	if err != nil {
		return err
	}
	if err := ledger.Save(l.CVLedger(), next); err != nil {
		return err
	}
	fmt.Printf("%d entries, %d bullets, %d facts; %d new, %d reused, %d dropped; %d model call(s)\n",
		s.Entries, s.Bullets, s.Facts, s.New, s.Reused, s.Dropped, s.Calls)
	return nil
}
