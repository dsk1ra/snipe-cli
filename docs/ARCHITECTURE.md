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
| `internal/llm` | `ollama`, `embed` | the Ollama client and the embedding index |
| `internal/source` | `providers`, `scan`, `registry` | where postings come from: providers, the scanner, its company list |
| `internal/cv` | `rank`, `fill`, `pdf`, `guards`, `ledger`, `suggest` | ranking, filling, checking and compiling the CV; the fact ledger; reword suggestions |
| `internal/pipeline` | `run`, `phase1`, `phase2`, `phase3`, `extract`, `caps`, `aliases` | the three phases, the runner, the posting-fact caps and skill aliases |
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

