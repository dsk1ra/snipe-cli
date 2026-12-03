# docs/ — which file answers which question

The ledgers are append-only and hold the numbers. `batch/CLAUDE.md` states the
conclusions; when you need the evidence behind one —
sample size, confidence interval, what was rejected on the way — it is here.

## Start here

| question | file |
|---|---|
| How does the system fit together? | `ARCHITECTURE.md` |
| How do I install and run it? | `SETUP.md` |
| What can I configure without touching code? | `CUSTOMIZATION.md` |
| What does script X do? | `SCRIPTS.md` |

## The measurement ledgers

Phase 3 is split three ways by *what can go wrong*, and each ledger owns one:

| ledger | the failure it tracks |
|---|---|
| `PHASE3-RETRIEVAL-LEDGER.md` | picking the **wrong** CV bullets — ranking, embeddings, the judge rerank |
| `PHASE3-GENERATION-LEDGER.md` | **inventing** things the CV does not say — grounding, fabrication metrics |
| `PHASE3-RETENTION-LEDGER.md` | **losing** what makes the candidate distinct — differentiator coverage |
| `PHASE2-EVIDENCE-LEDGER.md` | Block B: whether a cited CV line really proves the requirement |

`PHASE3-RETENTION-LEDGER.md` §1 is the one to read first if you are adding a
metric: it is the case study in a metric suite that scored an empty CV perfectly.

## Page-budget work

| file | holds |
|---|---|
| `CV-ONE-PAGE-PLAN.md` | the measurements motivating the one-page push |
| `CV-ONE-PAGE-EXPERIMENTS.md` | the falsifiable part — what gets run and what number decides it. §1 is the Phase 3 A/A noise floor |
| `SKILLS-BLOCK.md` | measured 2026-12-04. What to measure in the skills block so it is full but not stuffed (thresholds calibrated on blind judgements), the variants tried against 50 labelled CVs, and the ranked block that shipped with `gate block` |

## Planning documents (not results)

These describe intent and may not reflect what shipped. Check the ledgers before
trusting a number in one.

| file | status |
|---|---|
| `MCP-SERVER.md` | **next step**, written 2026-11-25, nothing built. An MCP server over the local pipeline: tools, API access, code constraints, security |
| `PRD-TAILORING-REWORK.md` | proposed 2026-10-21, nothing built. Adapting `cv.md` lines per posting under a fact ledger and a verifier: per-phase changes, the metric suite, the hardcoding plan |
| `REWORK-PLAN.md` | the lean-report / posting-vocabulary / supervised-skills rework — status table, what is built, what is next, and what was ruled out |
| `PHASE3-NEXT.md` | current attribution, open experiments, and ideas already closed — **read before re-opening any Phase 3 idea** |
| `CV-GENERATION-BACKLOG.md` | candidate improvements to CV generation — the pick-list, most items now struck through with results |
| `INFERENCE-EXPERIMENTS.md` | measured 2026-12-04. How `snipe-eval` splits across CPU and GPU, the llama.cpp settings benchmarked (threads, batch size, fit target, n-gram speculation), what shipped, thermals and power profiles, two offers at once, Qwen3.6 and Gemma 4 on the quality gates, Gemma 4 shipped as the Phase 3 judge `snipe-judge` with its tailor and ats results, thinking, multi-token prediction and fit target through Ollama, a lower-bit Qwen3 quant, and why Phase 2 schemas list their keys alphabetically (Ollama sorts them, and that order measured better) |
| `OLLAMA-SCHEMA-ORDER-BUG.md` | open upstream on 2026-12-04 (ollama/ollama#18717, fix in #18721). Ollama sorts the keys of a `format` schema for most models: how to check it still does, what to add to the issue, and which snipe callers change when the fix ships |

## Reference

| file | holds |
|---|---|
