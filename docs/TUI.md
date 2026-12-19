# TUI reference

How the terminal UI behaves. The entry-point map and the data contract are in
[`ARCHITECTURE.md`](ARCHITECTURE.md). Every key is declared once in
`internal/tui/keys.go`; the footer hint and the `?` list are drawn from those
declarations.

## Chrome

There is no frame. The top line holds `snipe`, three tabs (`Queue`, `Activity`,
`Follow-ups N`, where N counts the urgent and overdue follow-ups) and, on the
right, what the pipeline is doing: `idle`, `⠋ running`, `N queued`, `N paused`.
A rule sits under it. The footer names the keys of whatever is focused and always
ends in `? keys`. The result of the last keypress shows on the right of the
footer and clears after about 5 s (a 5 s TTL swept on the 1 s poll tick, so 5 to
6 s). While it shows, the hint drops keys from its end to make room and keeps
`? keys`.

`?` opens the full key list for the current tab. The next keypress closes it
(`ctrl+c` still quits). `←` / `→` (or `h` / `l`) and `1` `2` `3` switch tabs from
anywhere that is not a text field. `q` quits. A run is a detached process, so
quitting the TUI does not stop it.

The TUI re-reads disk once a second. It writes only what you ask of it: an added
posting (the offer input line, `batch/jds/<id>.txt` and `batch/state/queue.txt`),
the sidecars `batch/state/applied.tsv`, `skipped.tsv` and `declined.tsv`,
the tracker's Status cell, and rows in
`data/follow-ups.md`. It does not edit pipeline state.

## Queue

The tab opens with the cursor on the newest row and every row key works from
there.

**Filters.** The top row shows `All`, `Best`, `Attention` and `Applied`,
each with a count. `tab` / `shift+tab` cycle them and `esc` goes back to `All`.

- Best: queued in the last 48 hours with an eval score of 4.0 or more. A P1 pre-score alone
  does not count.
- Attention: failed, stopped at the P1 gate and not dismissed, or left half done
  with no run active.

Today's goals sit on the right of that row (`scans 3/10 · apps 0/5 · week 2/25`),
read from `profile.yml`. While a palette command runs, its name replaces them.

**Rows.** Rows are grouped under a dated heading per day, newest at the bottom,
and the cursor is a gold bar in the first column. A row reads
`marker mark Company — Role  score  note`.

| marker | meaning |
|---|---|
| `✓` | done, with a CV |
| dim `✓` | done, no CV (the score did not clear the Phase 3 threshold, or the gate was dismissed) |
| `?` | stopped at the P1 gate, waiting for an answer |
| `✗` | failed |
| `!` | left half done, no run holds it |
| `·` | queued |
| spinner | a run has it open |

The mark after it is `>` for applied and `-` for skipped. The score is a bare
number when the offer went all the way, `P1 2.0` when the Phase 1 gate stopped it
and `P2 2.8` when it was evaluated but scored under the CV threshold. The note
appears only when the row has something to say: `failed in p2`, `gated`,
`applied 14 Nov`, `skipped`, `no CV yet`. The label column stops growing at 64
columns, and the note is dropped before the label falls under 30.

**Row keys.**

| key | does |
|---|---|
| `enter` | opens the CV folder; on a failed row, the error in the reader; on a gated row, says what `y` and `n` do |
| `o` | opens the posting in the browser (a row filed from pasted text has no link) |
| `t` | the tailored text |
| `c` | the cover letter |
| `v` | the skills alias review |
| `a` | toggles applied |
| `x` | toggles skipped |
| `y` / `n` | on a gated row: evaluate anyway / dismiss |
| `↑` `↓` `j` `k`, `pgup` `pgdn` | move |
| `g` | the fact-ledger review |

`a` writes `batch/state/applied.tsv` and moves the tracker row's Status between
`Evaluated` and `Applied`, which is what puts the offer on the follow-up list. Only
that pair moves: a row already at Responded, Interview or Rejected is not walked
back. An offer with no tracker row (one that never reached Phase 3) keeps the mark
and the footer says it has no follow-ups. `x` writes `skipped.tsv` only.

**Find.** `f` (or `ctrl+f`) filters by fuzzy subsequence on the label, so `cco`
finds Cisco. The text and an `n of m` count show on the filter row beside the
chips. `enter` keeps the filter and returns to the list. `esc` clears it and the
cursor stays on the row it found. With no find text, `esc` returns to `All`.

**Running.** `r` starts or resumes the pipeline, and drains the queue if anything
is queued. `s` stops after the current stage and `p` pauses now, dropping the model
call in flight; both resume with `r`, and only the dropped call is redone. `s` and
`p` work on the queue tab only. Where the run picks up is decided by the
checkpoints in `batch/state/`, so start and resume are one key.

## Composer and palette

The bottom line is the composer. Paste anywhere on the tab: one token with a
scheme and a host is filed as the posting's link, anything else as the job
description, and the line shows both (`4,210 chars — …` on the left, `link …` on
the right). A link-shaped paste replaces the staged link; a text paste appends to
the staged text. `i` focuses the composer to type. `enter` adds the offer to the
queue (a description under 100 characters is refused, as is a link already in the
pipeline) and `esc` clears it. Adding never starts a run: the footer says
`queued #N — r runs it`, or that the active run picks it up when one holds the
lock.

`/` opens the command palette on the same line, as does a `/` typed into an empty
composer. The commands are `scan`, `doctor` and `status`; the matching ones are
listed as you type and a unique prefix is enough (`/sc`). Everything after the name
is passed to the subcommand (`/scan -dry-run`). The output opens in the reader. A
line that does not parse stays where it was typed. Backspace over an empty palette
closes it.

## Reader, error view, retry and debug

The reader scrolls with the arrow keys and closes with `esc` or `q`. Palette
output, reports and errors all open in it.

`enter` on a failed row opens its error. The text comes from the fullest source
available: the `fatal()` JSON in `batch/scores/<id>.json` (Phase 1) or
`batch/evals/<id>.json` (Phase 2), or `batch/logs/pdf-<id>.log` (Phase 3). The
state row's `error` column, truncated at 200 characters, is the fallback. Inside
the error view:

- `r` retries the offer. It starts `snipe run --only-id N --retry-failed`, which
  re-runs the offer through all three phases over the last attempt. A plain
  re-queue is not enough: the phase guards key off the stored status, so a row
  that is scored and evaluated with no report would skip Phases 1 and 2 and fail
  Phase 3 again. `--retry-failed` overrides the guards. It is refused while a run
  is active, and not offered for an expired or blocked posting, which the runner
  refuses.
- `d` opens the input the failed phase read, so it can be edited before the
  retry: the fetched JD (`batch/jds/<id>.txt`) for Phases 1 and 2, the Phase 2
  report for Phase 3. It falls back to the Phase 1 or 2 payload when the input
  never landed, which is itself the diagnosis. It opens the file, not its folder.

## The P1 gate

A row stopped by `--p1-threshold` shows `? Company — Role  P1 2.0  gated`. The gate
is a cost heuristic over a small-model pre-score, not a verdict, and the number is
shown because how close it came is the input to the decision.

- `y` evaluates it anyway: `snipe run --only-id N --p1-threshold 0`. Nothing is
  re-scored, since the Phase 1 score and the JD are on disk, so the run starts at
  Phase 2 and Phase 3 follows if the eval clears the CV threshold. The tracker row
  written for the gated offer is updated in place by the merge's company and role
  match, but only if the eval scores higher than the pre-score; otherwise the older
  row and its "no report, P1-gated" note stay. Refused while a run is active.
- `n` dismisses it. Nothing in the pipeline changes. The id and time are written to
  `batch/state/declined.tsv`, because the list is rebuilt from disk every second
  and on every launch. The row then renders as a finished one with a dim tick,
  `✓ Company — Role  P1 2.0`, and leaves Attention. Deleting the line brings the
  question back. It is not the `x` skip mark, which is for offers that have an eval.

## Tailored text and suggestions

`t` on a row with a CV opens the CV as Phase 3 wrote it: every bullet and skill
item, grouped by employer, project and skills category. The text is complete
without any suggestion.

- `g` asks the model (`snipe suggest <id>`, about 30 to 60 s) for ATS rewordings of
  bullets and skill items. Marked lines are `•`; the focused one shows what is on
  the page, the proposal and the posting wording it matches.
- `enter` accepts, `n` rejects; the same key again takes it back. A decision is
  written to `suggestions.json` in the offer's output folder and changes nothing
  else.
- `r` rebuilds the PDF (`snipe rebuild <id>`) with the accepted ones. Nothing
  rebuilds on its own. `cv-content.json` is never rewritten, so rejecting and
  rebuilding again gets the original back. `o` opens the PDF.
- `esc`, `q` or `t` closes the screen.

Suggestions are vetted in code (`internal/cv/suggest`): a bullet keeps every figure
and adds none, names no product `cv.md` lacks, swaps at most three words and may
not grow by more than an eighth; a skill must be a spelling the posting itself
uses. The model's habit is to append an outcome the CV never states, so most
proposals are dropped, and an empty list is a normal answer. A fresh `snipe run`
for the offer deletes the file, because the text it was about is gone.

## Cover letter

`c` on any row with a posting opens its letter, whatever the pipeline made of the
offer. Before the first one the screen is empty.

- `g` writes one (`snipe cover <id>`), and the step it is on shows at the top. `b`
  switches between the local model and Claude, `w` turns the web research on or
  off; both start from `cover_letter` in `profile.yml` and last until the screen
  closes.
- `e` opens the `.md` in `$VISUAL` or `$EDITOR`, `r` typesets it again. The PDF is
  always made from the `.md`, so what you edited is what gets sent.
- `y` copies the text, for forms that want it pasted. `o` opens the PDF.
- Below the letter: the company statement it opens on with the page it came from,
  sentences that were cut because no source had them, and whatever the checks
  could not settle.
- `esc`, `q` or `c` closes the screen. A letter being written carries on and says when
  it is ready. Quitting snipe stops it.

Writing a second letter renames the first with its date. Nothing is overwritten.

## Skills review

`v` on a row opens the alias queue for `config/skills.yml`, the approved spellings
of cv.md's skills. `esc`, `q` or `v` closes it.

## Fact ledger review

`g` on the queue opens `batch/state/cv-ledger.json` (built by `snipe ledger`):
every claim `cv.md` makes, one per screen, in file order. The header counts facts
decided (`37/144 reviewed`), the source bullet is drawn whole with the focused fact
marked in it where it appears word for word, and the lines under it are the other
facts of that bullet. Facts are cut as growing prefixes of the bullet, so the
detail below the rule is the only place one is shown in full, with its entities,
figures and whether it must be kept. The screen opens on the first undecided fact,
so closing it and coming back resumes.

- `a` or `enter` approves, `x` rejects, and either moves to the next undecided
  fact. `u` takes back the last change, of any kind, and lands on it.
- `e` retypes the fact's text and `enter` saves it as approved. `m` flips
  must-keep. `d` then a digit removes that entity or figure; they are numbered
  across both lists, entities first, because the model's lists are noisy.
- `tab` / `shift+tab` jump to the next / previous undecided item, `f` to the next
  rejected or edited one, `↑↓` / `j` `k` move one at a time. `esc` or `q` closes
  it.

Every change is written to the file (a temp file and a rename) before the next key
is read. A rejected fact stays in the file with `status: "rejected"`, which is how
a rebuild knows not to propose it again. "Edited" is remembered for the session
only, since the file records no such thing, so `f` forgets edits on reopening.

## Activity

A read-only dashboard. It shows the year heatmap, one square a day, gold on the
busiest. `<` / `>` change year and `tab` switches the grid between scans and
applications. A one-line summary of the year follows. Below it, Goals shows today's
scans, today's applications and this week's applications, each against its target
with a bar, plus the streak. Lifetime shows evaluated, CVs made and the rate,
average score, gated at P1 and applied.

## Follow-ups

The cursor starts on the first row. Each row shows its urgency, `Company — Role`,
when the next follow-up is due, how many have been sent and the tracker status.
The list is worked out from the tracker, so an offer appears once `a` has moved it
to Applied.

| key | does |
|---|---|
| `enter` or `o` | opens the report in the reader (the queue tab, which `esc` returns from) |
| `n` | records a follow-up as sent, as a row in `data/follow-ups.md`, which resets the clock |
| `r` | marks rejected: the tracker Status becomes Rejected after a 5 s grace, and `u` inside it cancels |
| `p` | records that it moved to the next stage |
| `u` | undoes: a pending rejection first, otherwise the latest recorded follow-up |
