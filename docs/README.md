# docs/ — which file answers which question

## Guides

| question | file |
|---|---|
| How do I install and run it? | [`SETUP.md`](SETUP.md) |
| What can I configure without touching code? | [`CUSTOMIZATION.md`](CUSTOMIZATION.md) |
| What does each TUI screen and key do? | [`TUI.md`](TUI.md) |
| How does the system fit together? | [`ARCHITECTURE.md`](ARCHITECTURE.md) |
| Why is each tuned constant that number, and how is it benchmarked? | [`MEASUREMENTS.md`](MEASUREMENTS.md) |

## Open work

| file | status |
|---|---|
| [`MCP-SERVER.md`](MCP-SERVER.md) | next step, written 2026-11-25, nothing built. An MCP server over the local pipeline: tools, API access, code constraints, security |
| [`OLLAMA-SCHEMA-ORDER-BUG.md`](OLLAMA-SCHEMA-ORDER-BUG.md) | open upstream on 2026-12-04 (ollama/ollama#18717, fix in #18721). How to check Ollama still sorts schema keys, and which snipe callers change when the fix ships |

## Ledgers

`MEASUREMENTS.md` states the conclusions. The ledgers in [`ledgers/`](ledgers/)
hold the evidence behind them: sample sizes, confidence intervals, and what was
rejected on the way. They are append-only records of what was measured when, so
file names and commands in them are the ones that ran at the time.

| ledger | what it measured |
|---|---|
| [`PHASE1-EXPERIMENT-LEDGER.md`](ledgers/PHASE1-EXPERIMENT-LEDGER.md) | Phase 1's accuracy and hallucination against Phase 2 as reference |
| [`PHASE2-EVIDENCE-LEDGER.md`](ledgers/PHASE2-EVIDENCE-LEDGER.md) | Block B: whether a cited CV line really proves the requirement |
| [`PHASE3-EXPERIMENT-LEDGER.md`](ledgers/PHASE3-EXPERIMENT-LEDGER.md) | the Node-era tailor dropping experience roles and copying the prompt's example |
| [`PHASE3-RETRIEVAL-LEDGER.md`](ledgers/PHASE3-RETRIEVAL-LEDGER.md) | picking the **wrong** CV bullets: ranking, embeddings, the judge rerank |
| [`PHASE3-GENERATION-LEDGER.md`](ledgers/PHASE3-GENERATION-LEDGER.md) | **inventing** things the CV does not say: grounding, fabrication metrics |
| [`PHASE3-RETENTION-LEDGER.md`](ledgers/PHASE3-RETENTION-LEDGER.md) | **losing** what makes the candidate distinct: differentiator coverage. §1 is the case study of a metric suite that scored an empty CV perfectly; read it before adding a metric |
| [`CV-ONE-PAGE-EXPERIMENTS.md`](ledgers/CV-ONE-PAGE-EXPERIMENTS.md) | the one-page push: what was run and what number decided it. §1 is the Phase 3 A/A noise floor |
| [`PIPELINE-REVIEW.md`](ledgers/PIPELINE-REVIEW.md) | 2026-11: what each phase does and how long it takes, a baseline for every gate, and what each change measured |
| [`SKILLS-BLOCK.md`](ledgers/SKILLS-BLOCK.md) | 2026-12-04: what to measure in the skills block, the variants tried against 50 labelled CVs, and the ranked block that shipped with `gate block` |
| [`COVER-LETTER-EXPERIMENTS.md`](ledgers/COVER-LETTER-EXPERIMENTS.md) | 2026-12-19: which local model writes cover letters, what each version of the plan and prompts did to false claims, and what the code checks |
| [`INFERENCE-EXPERIMENTS.md`](ledgers/INFERENCE-EXPERIMENTS.md) | 2026-12-04: llama.cpp and Ollama settings for `snipe-eval`, thermals, newer models on the quality gates, Gemma 4 as `snipe-judge`, and why Phase 2 schemas list their keys alphabetically |

## Archived plans

Planning documents whose work shipped, was dropped, or moved into the ledgers.
The last version of each is in the `archive/plans-2026-12` tag:

```bash
git show archive/plans-2026-12:docs/PHASE3-NEXT.md
```

| file | what it was |
|---|---|
| `PRD-TAILORING-REWORK.md` | the adapt writer's design: fact ledger, rewrite, verifier, metric suite. The writer was removed after its gate failed |
| `REWORK-PLAN.md` | the lean report, the posting's vocabulary and supervised skill aliases, with what was ruled out |
| `PHASE3-NEXT.md` | Phase 3 attribution as of August and the ideas closed then. Read before re-opening a Phase 3 idea |
| `CV-GENERATION-BACKLOG.md` | the August pick-list of CV generation ideas, most struck through with results |
| `CV-ONE-PAGE-PLAN.md` | the measurements that started the one-page push |
