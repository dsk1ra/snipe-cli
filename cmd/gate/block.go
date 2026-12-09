package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/cv/fill"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/phase3"
)

// gateBlock measures the skills block every finished CV would print now: the
// ladder's first step, today's cv.md and skills.yml, and each offer's own
// cv-content.json and posting. The thresholds are the ones docs/ledgers/SKILLS-BLOCK.md
// calibrated on blind judgements. Judges called a block thin by its size: most
// under 16 items. They called it stuffed by what the posting does not name,
// whatever the size: none of the blocks with 11 or fewer such items, a fifth
// with 16 or 17, and most with 18 or more; and most blocks with a fifth of their
// items unproven by the rest of the page. Only unproven items fail the gate:
// the block prints nothing else unless the code regressed, while thin and
// padded blocks follow from what a page proves and a posting names.
//
//	go run ./cmd/gate block <home> [--since 2026-12-01]
func gateBlock(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: gate block <home> [--since YYYY-MM-DD]")
		return 2
	}
	l := paths.Layout{Home: args[0], Code: args[0]}
	since := ""
	if len(args) >= 3 && args[1] == "--since" {
		since = args[2]
	}
	cfg, err := config.Load(l)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	respelling := map[string]bool{}
	for _, forms := range cfg.Aliases {
		for _, f := range forms {
			respelling[strings.ToLower(f)] = true
		}
	}

	files, _ := filepath.Glob(filepath.Join(l.Output(), "*", "cv-content.json"))
	var sizes []int
	var rows, single, unproven, unnamed, printed int
	var thinCVs, paddedCVs, unprovenCVs []string
	for _, f := range files {
		dir := filepath.Dir(f)
		if filepath.Base(dir) < since {
			continue
		}
		body, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		content, err := fill.ParseContent(body)
		jd, _ := os.ReadFile(filepath.Join(dir, "job-description.txt"))
		if err != nil || strings.TrimSpace(string(jd)) == "" {
			continue
		}
		block, ev := phase3.PrintedSkills(cfg, content, string(jd))
		page := strings.Join(ev, "\n")
		n, u, un := 0, 0, 0
		for _, r := range block {
			its := fill.SkillItems(r.Items)
			n += len(its)
			if len(its) == 1 {
				single++
			}
			for _, it := range its {
				if !fill.OnPage(it, page) && !respelling[strings.ToLower(it)] {
					u++
				}
				if !fill.OnPage(it, string(jd)) {
					un++
				}
			}
		}
		sizes = append(sizes, n)
		rows += len(block)
		printed += n
		unproven += u
		unnamed += un
		name := fmt.Sprintf("%s (%d items, %d not named by the posting, %d unproven)", filepath.Base(dir), n, un, u)
		switch {
		case n > 0 && 5*u >= n:
			unprovenCVs = append(unprovenCVs, name)
		case un >= 18:
			paddedCVs = append(paddedCVs, name)
		case n < 16:
			thinCVs = append(thinCVs, name)
		}
	}
	if len(sizes) == 0 {
		fmt.Fprintln(os.Stderr, "no finished CVs with a posting under", l.Output())
		return 2
	}

	slices.Sort(sizes)
	cvs := len(sizes)
	pct := func(a, b int) float64 { return 100 * float64(a) / float64(b) }
	fmt.Printf("CVs %d  items mean %.1f  p10 %d  median %d  max %d  rows mean %.2f  single-item rows %d\n",
		cvs, float64(printed)/float64(cvs), sizes[cvs/10], sizes[cvs/2], sizes[cvs-1], float64(rows)/float64(cvs), single)
	fmt.Printf("not named by the posting mean %.1f  unproven items %.1f%%\n",
		float64(unnamed)/float64(cvs), pct(unproven, max(printed, 1)))
	fmt.Printf("thin (<16 items) %.0f%%  padded (≥18 not named) %.0f%%  unproven (≥20%% of items) %.0f%%\n",
		pct(len(thinCVs), cvs), pct(len(paddedCVs), cvs), pct(len(unprovenCVs), cvs))
	for _, s := range unprovenCVs {
		fmt.Println("  unproven", s)
	}
	for _, s := range paddedCVs {
		fmt.Println("  padded  ", s)
	}
	for _, s := range thinCVs[:min(len(thinCVs), 10)] {
		fmt.Println("  thin    ", s)
	}
	if len(unprovenCVs) > 0 {
		return 1
	}
	return 0
}
