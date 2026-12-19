# Architecture

## System Overview

```
                   ┌────────────────────────┐
                   │       snipe TUI        │
                   │       cmd/snipe        │
                   └───────────┬────────────┘
                               │
            ┌──────────────────┼──────────────────────┐
            │                  │                       │
     ┌──────▼──────┐   ┌──────▼──────┐   ┌───────────▼────────┐
     │ Single Eval  │   │ Portal Scan │   │   Batch Process    │
     │ (snipe add)  │   │ (snipe scan)│   │    (snipe run)     │
     └──────┬──────┘   └──────┬──────┘   └───────────┬────────┘
            │                  │                       │
            │           ┌──────▼──────┐          ┌────▼─────┐
            │           │ pipeline.md │          │ N workers│
            │           │ (URL inbox) │          │ (headless)
            │           └─────────────┘          └────┬─────┘
            │                                          │
     ┌──────▼──────────────────────────────────────────▼──────┐
     │                    Output Pipeline                      │
     │  ┌──────────┐  ┌────────────┐  ┌───────────────────┐  │
     │  │ Report.md│  │ PDF (.tex → │  │ Tracker TSV       │  │
     │  │ (A-D eval)│  │  pdflatex)   │  │ (merge-tracker)  │  │
     │  └──────────┘  └────────────┘  └───────────────────┘  │
     └────────────────────────────────────────────────────────┘
                               │
                    ┌──────────▼──────────┐
                    │  data/applications.md │
                    │  (canonical tracker)  │
                    └──────────────────────┘
```

## What is here

One Go binary. `cmd/snipe` is the binary and `cmd/gate` the quality gates.
`internal/` groups its packages by layer, and a package imports only from its
own layer or the ones above it in this table:

| layer | packages | holds |
|---|---|---|
| `internal/text` | `text` | CV and JD cleaning, and salary parsing |
| `internal/config` | `config`, `paths` | the user layer (`cv.md`, `config/profile.*`) and every file path |
| `internal/store` | `state`, `tracker` | per-offer progress and the application tracker |
| `internal/llm` | `ollama`, `claude`, `embed` | the Ollama client, the `claude` CLI in print mode, and the embedding index |
| `internal/source` | `providers`, `scan`, `registry`, `web` | where postings come from: providers, the scanner, its company list; and the search and page reader cover letters use |
| `internal/cv` | `rank`, `fill`, `pdf`, `guards`, `ledger`, `suggest` | ranking, filling, checking and compiling the CV; the fact ledger; reword suggestions |
| `internal/pipeline` | `run`, `phase1`, `phase2`, `phase3`, `extract`, `caps`, `aliases`, `cover` | the three phases, the runner, the posting-fact caps, skill aliases, and the cover letter written on demand |
| `internal/tui` | `tui` | the terminal UI |

Every path lives in `internal/config/paths` and nothing else joins one. The data root
splits by what you lose if it is gone: `batch/state/` is the record,
`batch/cache/` is derived and safe to delete, and the per-offer directories are
their own thing.

The Node implementation this replaced, with the oracle and the sweeps that
measured the tuned constants, is at the `oracle/node-complete` tag. `cmd/gate`
measures the Go pipeline against hand labels and the cached postings instead:
`gate goldset` asks a human, `gate skills`, `gate block` and `gate tailor` score
the page.

## Data contract

**User layer — never auto-update, all personalization goes here:**
everything in `config/` but the examples (`cv.md`, `article-digest.md`,
`portals.yml`, `profile.*`, `skills.yml`), `data/*`, `reports/*`, `output/*`

**System layer — safe to edit as code:**
`internal/*`, `cmd/*`, `prompts/*`, `templates/*`.

**Rule:** customization (archetypes, narrative, comp targets, location policy,
scoring weights) goes in `config/profile.md` or `config/profile.yml`.

`config/profile.md` is a hard dependency: `internal/pipeline/phase1` and
`internal/pipeline/phase2` read it at runtime.

`cv.pinned_projects` in `config/profile.yml` forces a project past the
`maxProjects` cut whatever the posting scores it, matched case-insensitively as a
substring of the `### ` title. It is the escape hatch for an entry whose value is
not its subject — an Honours dissertation loses the cut on any posting with no
use for its topic, and is the first thing a reader of a graduate CV looks for.
Each pin spends one of the three slots, so it is a project the ranker no longer
chooses. **It also moves the benchmark**: `gate tailor` reads this file too, so
a pin changes selection for every arm. Note it when comparing
against a run made before the pin existed.

## Entry points

```
./snipe                      the TUI (default)
  ├─ snipe run               the three-phase pipeline
  ├─ snipe scan              portals.yml + data/registry.tsv → internal/source/providers → the queue
  ├─ snipe registry          pay gap data → careers-page crawl → data/registry.tsv
  ├─ snipe add               one pasted JD, queued or run
  ├─ snipe cover             one offer's cover letter, outside the phases
  └─ snipe tracker fix       canonical statuses, one row per opening
```

`snipe add -jd "<text>"` adds a pasted JD and runs it. A run already holding
`batch/state/runner.pid` queues instead; `snipe run` drains the queue.

The TUI's tabs, keys and screens, including the failed-row retry and debug
semantics and the P1 gate's `y` and `n`, are in [`TUI.md`](TUI.md).

Every `SNIPE_*` env seam is load-bearing for the Go test suite. Keep them. Tests
needing Ollama, pdflatex or a real `cv.md` skip themselves, because CI has none
of the three and `cv.md` is user data that is never committed.

## Evaluation Flow (Single Offer)

1. **Input**: User pastes JD text or URL
2. **Extract**: the JD text is supplied by the caller. `snipe add -link` keeps the URL for tracking and never fetches it
3. **Classify**: Detect archetype, from the list you define in `config/profile.yml`
4. **Evaluate**: 4 blocks (A-D), only what decides the tailored CV:
   - A: Role summary
   - B: CV match (evidence table, gaps, strengths)
   - C: Level strategy
   - D: CV personalisation plan
5. **Score**: Weighted blend of three dimensions (1-5).
   `cv_match × 0.50 + north_star × 0.30 + comp × 0.20`, or
   `cv_match × 0.625 + north_star × 0.375` when the posting states no salary.
   `north_star` is not judged: it is the archetype's `fit` tier in
   `profile.yml` (primary 5, secondary 3, adjacent 2, outside 1), then capped
   for seniority in code. `comp` is computed from the posted salary.
   Below 3.0 the verdict is Skip; an Apply under 3.5 becomes Consider
6. **Report**: Save as `reports/{num}-{company}-{date}.md`
7. **PDF**: Generate ATS-optimised CV through `internal/cv/pdf`, compiling `templates/cv-template.tex`
8. **Track**: Write TSV to `batch/tracker-additions/`, auto-merged

## Cover letters

`snipe cover <id>` runs outside the three phases and needs only the posting. It
lives in `internal/pipeline/cover`:

1. **Research**: name the employer from the posting and its link, search, choose
   pages, copy sentences out of them. Code fetches the pages, and a sentence that is
   not on its page word for word is dropped. These steps get the posting and the pages
   and nothing about the applicant, because they are the ones that reach the internet.
2. **Plan**: choose a company quote, a fact to open on, two points, a story, at most
   one gap and a closing question. The facts are `cv.md`'s lines, or their plain-word
   versions in `config/cover-letter.md`, and the schema only admits ids that exist.
   Code drops a gap the CV has any word of.
3. **Draft**: three letters from the plan alone, with one worked example for an
   invented applicant. The model picks between the ones with the fewest faults.
4. **Check**: `check.go` holds each sentence against the sources, then the model reads
   each one against them again. What either finds goes back for revision, three times at
   most, and a revision is kept only when it has fewer faults. A sentence that code can
   show is false is then cut. One that only the model doubts is left in and listed.

With `--backend claude` the research is one call with web tools and no CV, and the
calls that see the CV have no tools. The model's second read in step 4 is skipped.

The letter is a `.md` a person edits; the PDF is made from it through
`templates/cover-letter.tex`. `cover-letter.json` beside it records the quotes, the
facts used and what was cut. Measurements are in
[`COVER-LETTER-EXPERIMENTS.md`](ledgers/COVER-LETTER-EXPERIMENTS.md).

## Batch Processing

The batch system processes multiple offers in a fully local 3-phase pipeline (Ollama only — no cloud LLM calls):

```
batch-input.tsv    →  internal/pipeline/run  →  Phase 1 score → Phase 2 eval → Phase 3 CV/PDF
(id, url, source)     (orchestrator)    (all local Ollama workers)
                           │
              batch/state/local-state.tsv
                 (per-phase progress)
```

Workers produce:
- Report .md
- PDF
- Tracker TSV line

The orchestrator manages parallelism, state, retries, and resume.

## Data Flow

```
config/cv.md             →  Evaluation context
config/article-digest.md →  Proof points for matching
config/profile.yml       →  Candidate identity
config/portals.yml       →  Scanner configuration
data/registry.tsv        →  UK employers (250+ staff) and the ATS behind each careers page
templates/cv-template.tex  → PDF generation template (Jake's Resume, pdflatex)
```

## File Naming Conventions

- Reports: `{###}-{company-slug}-{YYYY-MM-DD}.md` (3-digit zero-padded)
- PDFs: `output/{YYYY-MM-DD}_{company-slug}_{###}/{CandidateName}-CV.pdf`
- Tracker TSVs: `batch/tracker-additions/{id}.tsv`

## Pipeline Integrity

Scripts maintain data consistency:

| Command | Purpose |
|---------|---------|
| `snipe doctor` | Setup, state and tracker integrity in one pass |
| `snipe tracker fix` | Canonical statuses, one row per opening, working report links |

Both live in `internal/store/tracker`. What used to be four scripts and a setup
checker is two subcommands, because the checks always ran together and a
half-fixed tracker was never a state anyone wanted.

