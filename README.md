```
 ███████╗███╗   ██╗██╗██████╗ ███████╗
 ██╔════╝████╗  ██║██║██╔══██╗██╔════╝
 ███████╗██╔██╗ ██║██║██████╔╝█████╗
 ╚════██║██║╚██╗██║██║██╔═══╝ ██╔══╝
 ███████║██║ ╚████║██║██║     ███████╗
 ╚══════╝╚═╝  ╚═══╝╚═╝╚═╝     ╚══════╝
local AI job search · driven from your terminal
```

# snipe-cli

[![CI](https://github.com/dsk1ra/snipe-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/dsk1ra/snipe-cli/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Go](https://img.shields.io/badge/go-%E2%89%A51.25-00ADD8)

Paste a job description. snipe scores it against your CV, writes a full fit
report, and tailors a one-page PDF for the roles worth your time. You drive all
of it from the **snipe TUI**, a dashboard that lives in your terminal.

snipe is a single Go binary. It was a Node project through v0.4.0 and was
ported component by component, each one checked against the original over a
corpus of real postings before the original was removed.

Every model call goes to a local [Ollama](https://ollama.com). Your CV, your
applications and your reports never leave the machine.

snipe drafts and fills applications. It never submits them; that part stays
yours.

![snipe TUI — paste a posting, run it, mark it applied](demo/snipe-hero.gif)

<sub>Paste a posting → pre-score → full report → tailored CV → applied. Sample
data throughout.</sub>

---

## How it works

```
  paste JD ─┐
  /scan  ───┤        Phase 1            Phase 2              Phase 3
  scan   ───┘   ┌──────────────┐  ┌──────────────┐   ┌──────────────────┐
     queue ────►│  pre-score   │─►│   evaluate   │──►│   tailor CV +    │──► output/
                │ snipe-screen │  │  snipe-eval  │   │ snipe-embed → PDF│    *.pdf
                └──────────────┘  └──────────────┘   └──────────────────┘
                   score ≥ 2.5?      full report        score ≥ 3.0?
                                  reports/NNN-*.md
```

| Phase | Model | Output |
|-------|-------|--------|
| 1 · pre-score | `snipe-screen` (Qwen3 4B) | `batch/scores/<id>.json` |
| 2 · evaluate | `snipe-eval` (Qwen3 30B-A3B) | `reports/<NNN>-<slug>-<date>.md` |
| 3 · tailor CV | `snipe-embed` picks cv.md's own lines, `snipe-judge` (Gemma 4 26B-A4B) reranks them | `output/<date>_<slug>_<NNN>/` (PDF) |

`snipe-embed` (Qwen3 Embedding 0.6B) does the evidence matching in Phase 2 and
the bullet selection in Phase 3. Scores run 0–5. Below 3.0 the verdict is Skip, and an Apply
under 3.5 is downgraded to Consider, so a marginal posting never reads as a
recommendation.

Phase 3 writes no bullets of its own. They reach the page worded as `cv.md` words
them, ranked by embedding against the posting's requirements and reranked by
`snipe-judge`; deleting that rewrite call measured better than keeping it, and
better than swapping in a larger model. The skills block ships the categories a
posting actually named rather than the whole taxonomy, and a density ladder
tightens the layout until the PDF fits one page.

---

## Setup

Go ≥ 1.25 and a local [Ollama](https://ollama.com). The CV renders from LaTeX,
so it needs `pdflatex` on PATH — on Debian/Ubuntu `texlive-latex-recommended`,
`texlive-latex-extra` and `texlive-fonts-recommended`; on Fedora
`texlive-scheme-medium`. A GPU helps but isn't required, see
[Hardware](#hardware).

Node ≥ 18 is optional and only for the gates and the benchmark sweeps. Nothing
in a normal run touches it.

```bash
cp config/profile.example.yml config/profile.yml   # comp, location, scoring policy
cp config/profile.template.md  config/profile.md   # archetypes + narrative
cp templates/portals.example.yml portals.yml       # portals to scan (optional)
cp .env.example .env                               # API keys (optional)
# add your cv.md at the project root (article-digest.md too, if you have one)
```

`.env` only matters for portal scanning. `APIFY_API_KEY` unlocks the Apify-backed
providers (LinkedIn, Indeed, Glassdoor); without a key those sit out and
everything else, the whole pipeline included, runs as normal. The key is read
into the environment at startup and sent as a bearer token, never in a URL.

Build the four models once, then start the server with a q8_0 KV cache or the
30B's context will not fit:

```bash
ollama pull qwen3:4b-instruct-2507-q8_0
ollama pull qwen3:30b-a3b-instruct-2507-q4_K_M
ollama pull qwen3-embedding:0.6b-q8_0
curl -L --create-dirs -o ~/models/gemma-4-26B-A4B-it-UD-Q4_K_M.gguf \
  https://huggingface.co/unsloth/gemma-4-26B-A4B-it-GGUF/resolve/main/gemma-4-26B-A4B-it-UD-Q4_K_M.gguf

ollama create snipe-screen -f prompts/Modelfile.snipe-screen
ollama create snipe-eval   -f prompts/Modelfile.snipe-eval
ollama create snipe-judge  -f prompts/Modelfile.snipe-judge
ollama create snipe-embed  -f prompts/Modelfile.snipe-embed

OLLAMA_KV_CACHE_TYPE=q8_0 ollama serve
```

```bash
```

---

## Using the TUI

```bash
go build -o snipe ./cmd/snipe && ./snipe
```

Once a second it re-reads what's on disk: the queue, the scores, the evals, the
output. So you can start a run, watch it move, and keep adding jobs while it
works. It never edits pipeline state itself. It writes the sidecars under
`batch/state/` (`applied.tsv`, `skipped.tsv`, `declined.tsv`), the tracker's
Status cell when you mark an offer applied, and follow-up rows in
`data/follow-ups.md`.

<table>
<tr>
<td width="50%"><a href="demo/screens/queue.png"><img src="demo/screens/queue.png" alt="The queue tab"></a><br>
<b>Queue</b> — one line per offer, grouped by day: a marker, the score, and a few
words only when the row has something to say. The filters above it count what
each would show.</td>
</tr>
<tr>
<td><a href="demo/screens/palette.png"><img src="demo/screens/palette.png" alt="The command palette"></a><br>
<b>Command palette</b> — <code>/</code> opens it on the composer line. The
commands that match are listed as you type; the output opens in the reader.</td>
<td><a href="demo/screens/error.png"><img src="demo/screens/error.png" alt="A failed offer's error"></a><br>
<b>A failed offer</b> — <code>enter</code> on a <code>✗</code> row shows the
error. <code>r</code> retries it and <code>d</code> opens the input that phase
read.</td>
</tr>
<tr>
<td><a href="demo/screens/running.png"><img src="demo/screens/running.png" alt="A run in flight"></a><br>
<b>A run in flight</b> — rows spin while the run has them open and you keep
queueing. The run is a detached process, so quitting the TUI does not stop it.</td>
<td><a href="demo/screens/activity.png"><img src="demo/screens/activity.png" alt="The activity tab"></a><br>
<b>Activity</b> — every scan you have run, one square a day, gold on your
busiest. <code>tab</code> swaps the grid to applications sent; Goals and
Lifetime sit under it.</td>
</tr>
<tr>
<td><a href="demo/screens/followups.png"><img src="demo/screens/followups.png" alt="The follow-ups tab"></a><br>
<b>Follow-ups</b> — who is owed a nudge, worked out from the tracker.
<code>n</code> records one, <code>p</code> advances the status,
<code>r</code> ends it with five seconds to undo.</td>
<td><a href="demo/screens/report.png"><img src="demo/screens/report.png" alt="A report opened from follow-ups"></a><br>
<b>Report</b> — <code>enter</code> on a follow-up opens its report in the
reader; <code>esc</code> goes back.</td>
</tr>
</table>

<sub>Click any shot for full size. A session end to end, with captions:
**[snipe-demo.mp4](demo/snipe-demo.mp4)** (3:48). It was recorded before the
redesign and shows the earlier layout.</sub>

**Adding a job.** Paste anywhere on the queue tab. One token with a scheme and a
host is filed as the posting's link and anything else as the job description; the
line at the bottom shows both. **Enter** adds it to the queue and **Esc** clears
it. **i** focuses the line to type. Adding never starts a run: **r** does, and
anything added while a run is active is picked up when its current offer
finishes. Results land in `reports/` and `output/` as the counters tick up.

**/** opens the command palette on the same line: `scan` (the zero-token portal
scanner, which queues whatever new roles it finds), `doctor` and `status`. A
unique prefix is enough, so `/sc` works. The output opens in the reader.

**When a job fails**, its row reads `✗ Company — Role  failed in p2`.
**Enter** opens the untruncated error in the reader. Inside it, **r** retries
and **d** opens the input that phase actually read (the fetched JD, or the Phase
2 report) so you can fix it in place. Retry re-runs all three phases over the top
of the last attempt. Expired and blocked postings are not offered a retry, since
re-running cannot recover them. **Esc** closes the reader.

**When the pre-screen says no**, the offer never reaches the 30B evaluator. That
gate is a cost heuristic over a 4B pre-score rather than a verdict, so the row
lets you overrule it, and it shows the score that gated it because how close it
came is the whole input to the decision:

```
  ? Company — Role  P1 2.0  gated
```

**y** re-runs that one offer with the gate off. Nothing is re-scored: the
pre-score and the fetched JD are already on disk, so the run picks up at Phase 2,
and Phase 3 follows if the real evaluation clears the threshold. **n** dismisses
the question instead, which changes nothing in the pipeline (the row had already
finished) and is recorded in `batch/state/declined.tsv`. Deleting that line
brings the question back.

<details>
<summary><b>Every key</b> — the same reference <code>?</code> shows in the app</summary>

| Key | Action |
|-----|--------|
| **←/→** or **h/l**, **1/2/3** | Switch tabs, from anywhere that is not a text field |
| **↑/↓**, **PgUp/PgDn** | Move the cursor |
| **Tab / Shift-Tab** | Queue: cycle the filters (All, Best, Attention, Applied). Activity: scans ⇄ applications |
| **Enter** | Queue: open the CV folder; on a failed row, its error; on a gated row, what y and n do |
| **o** | Queue: open the posting. Follow-ups: open the report |
| **t** · **v** · **g** | Tailored text · skills alias review · fact-ledger review |
| **a** | Toggle **applied `>`**; moves the tracker row Evaluated ⇄ Applied |
| **x** | Toggle **skipped `-`** |
| **y** · **n** | On a gated row: evaluate it anyway, or dismiss the gate |
| **f** / **Ctrl-F** | Filter the list by letters of the label. Enter keeps it, Esc clears it |
| **i** | Focus the composer to type |
| **/** | Command palette: `scan`, `doctor`, `status` |
| **r** · **s** · **p** | Queue: run or resume · stop after this stage · pause now |
| **n** · **r** · **p** · **u** | Follow-ups: record a follow-up · reject (5 s to undo) · moved to the next stage · undo |
| **< / >** | Activity: previous / next year |
| **?** | The full key reference; the next keypress closes it |
| **Esc** | Clear the find text, then the filter; close the reader |
| **q** | Quit (not inside a text field); closes the reader |

</details>

[`docs/TUI.md`](docs/TUI.md) has the detail behind each screen.

---

## Command line

You don't need the TUI. Every command works standalone:

```bash
./snipe add -jd "<paste JD text>"    # add one JD and run it
./snipe add -f job.txt -link <url>   # same, JD read from a file
./snipe add -queue "<text>"          # queue only, don't run yet
./snipe run                          # process everything queued
./snipe scan                         # scan the configured boards
./snipe status                       # what is running, and where
./snipe stop                         # stop after the current stage
./snipe pause                        # drop the stage in flight; resume reruns it
./snipe doctor                       # setup, state and tracker integrity
./snipe tracker fix                  # canonical statuses, one row per opening
```

Run any subcommand with `-h` for its flags.

### `snipe run --writer adapt`

Phase 3 prints your CV's lines as `cv.md` words them (`--writer verbatim`, the
default). `--writer adapt` lets the 30B reword the selected lines toward the
posting, only where the facts behind each line allow it. Every draft is checked
by code and by MiniCheck before it can ship, and the original line wins any tie.
Each offer's folder gets a `truth.json` saying what changed and what licensed it.

It needs three things, and an offer missing any of them ships verbatim with one
line saying why, never failing:

- a current fact ledger: `snipe ledger`, then `snipe ledger --framings`, then
  approve the facts and framings in the TUI's ledger screen
- the verifier: `ollama pull bespoke-minicheck` (CC BY-NC 4.0, so it is not
  shipped with this repo)
- `cv.md` unchanged since the ledger was built; rerun `snipe ledger` after edits

Tools the posting names that your CV does not, but that your work suggests, are
queued as pending inferences in the ledger. None reaches a PDF until you approve
it. Design: `docs/PRD-TAILORING-REWORK.md` §6.

---

## Hardware

Developed on an RTX 3060 6 GB with 30 GB of RAM. Phases 1 and 3 fit entirely on
the GPU; the 30B MoE evaluator auto-splits between GPU and RAM. Smaller and
CPU-only setups work too — point the phases at lighter models with
`--phase2-model` and friends.

## Tracker

`data/applications.md` is the source of truth for everything you've evaluated,
applied to, or skipped. Runs merge into it automatically, and the FOLLOW-UPS tab
reads its cadence from there. Runs merge into it automatically. Editing an existing row's status or note is
fine.

```bash
./snipe doctor          # setup, state and tracker integrity
./snipe tracker fix     # canonical statuses, one row per opening, working links
```

## Tests

```bash
go test ./...          # must stay green; this is what CI runs
```

The tests needing Ollama, `pdflatex` or a real `cv.md` skip themselves, which on
a runner is always.

Beyond them, `cmd/gate` measures the pipeline over a corpus of real postings:
`goldset` checks evidence selection against hand labels, `skills` the skills
block, `tailor` and `ats` the finished page.

```bash
go run ./cmd/gate skills <home>
go run ./cmd/gate goldset score <home> batch/bench/evidence-goldset.md
```

They are not in CI because they need the cached JD corpus and a real `cv.md`,
both user data that is never committed.

## Data & privacy

Everything personal stays on your machine and is gitignored. Only the system
layer — code, prompts, templates — is tracked:

- **What you wrote** — `cv.md`, `article-digest.md`, `config/profile.*`,
  `portals.yml`, `.env`
- **What the pipeline produced** — `data/`, `reports/`, `output/`,
  and the working artifacts that are easy to overlook:
  `batch/jds/` (full text of every JD fetched), `batch/scores/`, `batch/evals/`,
  `batch/errors/`, `batch/logs/`, and the run state under `batch/state/`
- **Derived copies of your CV**, personal for the same reason `cv.md` is:
  `batch/state/cv-bank.json` holds the source text of every bullet, while
  `batch/cache/cv-index.json` and `batch/cache/cv-spike.json` hold its
  embeddings. The split is by what you lose if it is gone, which is what makes
  `rm -rf batch/cache` safe to type and `batch/state/` not

Outbound traffic is limited to the job boards and APIs you configure yourself.
Every model call goes to Ollama on localhost.

## License

MIT — see [`LICENSE`](LICENSE).

---

Deeper reading: [`batch/CLAUDE.md`](batch/CLAUDE.md) for the measured constants
and why each is that number · [`docs/README.md`](docs/README.md) for the measurement ledgers ·
[`docs/SETUP.md`](docs/SETUP.md) · [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) ·
[`docs/CUSTOMIZATION.md`](docs/CUSTOMIZATION.md)

The ledgers under `docs/` are historical records of what was measured when.
They name Node files that no longer exist here, which is correct: that is the
code the measurements were taken against. `oracle/node-complete` is the tag that
still has them.
