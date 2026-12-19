# Changelog

Notable changes to snipe, newest first. Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), versions follow [semver](https://semver.org/spec/v2.0.0.html) — while snipe is 0.x, a minor bump is allowed to break things.

## [Unreleased]

### Added

- `snipe cover <id>` writes a cover letter for any offer with a posting, and
  `c` on a row opens it in the TUI. `--backend local` (the default) uses
  `snipe-judge`; `--backend claude` uses the `claude` CLI and sends your CV to
  Anthropic. The employer is looked up online first, through DuckDuckGo or Bing;
  the steps that search are never shown the CV. `--no-web` skips that,
  `--company` names an employer the posting hides, `--pdf` typesets an edited
  letter again. A letter already there is renamed, never overwritten.
- Every letter is checked in code before it is shown. A figure, product or name
  that is in none of the sources, or a short figure they give for something else,
  is sent back up to three times and then cut. What was cut is printed under the
  letter.
- `config/cover-letter.md`, optional: stories for letters to tell, and your CV's
  lines in plain words, which letters use in place of the CV's. Local letters read
  much less like a CV with them. `cover-letter.example.md` shows the shape.
- `cover_letter` in profile.yml sets the backend, its model, web research and
  the notice period.

### Removed

- `primary_domain` and `language_learning` from `profile.example.yml`'s
  `cover_letter` block. Nothing read them.

## [0.7.0] - 2026-12-09

snipe finds employers from public data, reranks CV bullets with a judge model of
its own, and starts a fresh install with a first-run form. `cv.md`,
`article-digest.md` and `portals.yml` moved to `config/`: an existing install
needs the moves under Changed before its first run.

### Added

- A first-run form. With no `config/cv.md`, `snipe` asks for first name,
  surname, phone, email and LinkedIn before the TUI opens. Saving writes a
  `cv.md` with that header and the four section headings the parser looks for,
  and sets the `candidate:` block of `config/profile.yml`, copying
  `profile.example.yml` first when there is none. An existing `cv.md` is never
  overwritten. `snipe onboard` runs the same form against a temp home and
  prints what it would write.
- `location.max_office_days` in profile.yml caps the score of a posting that
  asks for more office days a week than that in a hybrid-only place from
  `search_locations`. Unset it is 4, so only a five-day week caps, as before.
- `go run ./cmd/gate block <home> [--since DATE]` measures the skills block
  every finished CV would print now: items, rows, rows of one item, items the
  posting does not name and items the rest of the page does not prove. It fails
  when a block has a fifth of its items unproven. The thresholds are calibrated
  on blind judgements in `docs/ledgers/SKILLS-BLOCK.md`.
- `cv.pinned_bullets` in profile.yml: bullets that ship on every tailored CV
  and print first in their entry, matched as a substring of the bullet's text.
  The ranker scores by shared vocabulary, so the strongest UBWIS line (99.97%
  uptime, 80 to 200 members, £85K+ ARR) was missing from 2 of 5 recent CVs. An
  unmatched pin warns once per run.
- `cv.max_bullets` in profile.yml caps an entry's bullets by a substring of its
  title. A capped entry gives up the top-role floor to the next role. A teaching
  post had taken 2 of 6 experience bullets on a backend CV.
- `snipe registry` builds `data/registry.tsv`, the scanner's company list from
  public data instead of portals.yml: every employer the gender pay gap service
  lists (all UK employers with 250+ staff, 11,231 in October 2026), and for each
  one with a website, the ATS behind its careers page and the board URL it
  answers on. It reads the home page, the careers link on it and the "search
  jobs" link on that, and recognises 36 ATSs and career-site platforms. A
  resolution is reused for 30 days, and a stopped build keeps what it resolved.
  `snipe scan` fetches every registry board a provider can read, alongside
  portals.yml's, whenever the registry exists.
- A Workday provider. `careers_url: https://<tenant>.wdN.myworkdayjobs.com/<site>`
  (or the `myworkdaysite.com/recruiting/` form) is detected like any other ATS,
  and an optional `country:` keeps only that country's postings. 169 of the 305
  reachable Workday boards in the registry have a country facet, which cuts
  their 66,202 postings to 5,515 in the UK before anything is fetched; for the
  other 136, each office's country is read off one posting and cached, and a
  "3 Locations" posting is placed only once it has passed the title filter. On
  the first full scan, 27 of a 60-posting sample of the new Workday matches were
  multi-location ones that had passed the location filter blank, Juniper's Ohio
  sales roles among them. Phase 1 reads Workday descriptions from the same API,
  since the posting page is a script shell and the HTML fallback got nothing
  from it.
- `config/skills.yml`, approved spellings of cv.md's skills. The tailored skills
  block prints the one the posting uses ("RESTful APIs" where cv.md says "REST
  APIs"), and a skill named only by an alias now counts as named. Rules and the
  traps (compound items, ordinary English words) are in
  `config/skills.example.yml`.
- `go run ./cmd/gate skills <home>` scores the skills block in the posting's own
  spelling over every cached JD, with and without aliases. With the first nine,
  48 alias-only mentions across 351 JDs went from 0 carried to all 48, and none
  of the 1,830 cv.md-spelled ones moved.
- Skill spellings are suggested from the postings and approved in the TUI.
  When a run ends, report keywords that name nothing in cv.md are matched to the
  nearest cv.md item by embedding; those in two or more postings scoring 0.68
  or better are queued (46 over 228 reports, in 8–10 s). The review shows the
  skills block the posting would get and the whole queue, this posting's terms
  first and quoted. Enter adds the spelling to `config/skills.yml` and `n`
  rejects it for good. Nothing applies itself, and an item with a spaced ` / `
  is refused until it is split in cv.md.
- `gate labels <home>` scores the Phase 1 and Phase 2 scores against the hand
  ratings in `batch/labels`, and `gate goldset grade` scores the CV line stage
  2 cites against the evidence gold sheet. `SNIPE_GATE_COLD=1` unloads the
  model before each of a gate's calls, so every prompt is read from its first
  token and a number does not depend on what the server had cached. With it
  the judge gate gave 0.848 three times, the third straight after an Ollama
  restart.
- `docs/ledgers/PIPELINE-REVIEW.md`: a map of the three phases and where their time
  goes, a baseline for every gate, what each change measured, and the changes
  that were measured and dropped.

### Changed

- Phase 1 drops a posting that asks for more than 3 years before the model
  call. It reads the smallest stated requirement ("5+ years", "at least four
  years", "4-7 years"). The row gets the status `filtered`, with the quote in
  its error, is never retried, and the TUI does not list it. On 603 cached JDs
  it dropped 53, all checked by hand, including three that had scored 4.4 or
  more.
- Phase 3 saves the filled template as `<First>-<Surname>-CV.tex`, the stem of
  the PDF beside it, where it wrote `source.tex`. A `/` or `\` in `full_name`
  is read as a space, so a hand-edited name cannot write outside the offer's
  folder.
- `cv.md`, `article-digest.md` and `portals.yml` live in `config/`, beside
  the profile and `skills.yml`, and their examples moved there too:
  `examples/` is gone and `templates/` holds only the LaTeX template.
  `prompts/ollama-score-prompt.md` is now `prompts/p1-score.md`, named like the
  other Phase 1 prompts. A file left at an old path is never read, and
  `snipe doctor` lists each one with the `mv` that fixes it:

  ```bash
  mv cv.md article-digest.md portals.yml config/
  mv prompts/ollama-score-prompt.local.md prompts/p1-score.local.md
  ```
- `docs/` holds the guides, with `batch/CLAUDE.md` moved to
  `docs/MEASUREMENTS.md`. The measurement ledgers, including the two that were
  in `batch/`, are in `docs/ledgers/`. Five finished or dropped planning docs
  are deleted; their last version is in the `archive/plans-2026-12` tag, and
  `docs/README.md` lists them.
- The tailored skills block is ranked from what the page proves. Every cv.md
  skill a shown bullet or tech line proves is a candidate: the ones the posting
  names always print, then those a skills.yml concept covers, then the ones a
  bullet proves, then tech-line-only ones, to 16 items in up to 5 rows in
  cv.md's order, and no unnamed item wraps a row onto a second line. A posting's
  approved spelling prints again ("RESTful APIs" for REST), which the page
  filter had dropped. Skill suggestions are offered on the block that prints,
  and an accepted one counts as an alias for its CV. The TUI's skills review
  shows the block the CV prints, or before there is a CV the block ranked
  against all of cv.md. Over 453 finished CVs the block holds 16.2 items against
  11.8, thin blocks fell from 79% to 11%, rows of one item from 188 to 10, and
  of the skills a posting names and the page proves it prints 99.9% against
  90.1%, with no unproven item. Blind judges preferred it on 38 of 50 postings.
  Through the full build on 16 offers it kept all 198 bullets. A row dropped for
  holding one item gives its place to the next best item in a row that stayed. A
  space and a hyphen now match each other in the page check ("zero-trust").
- Phase 2's three schemas list their properties alphabetically. Ollama
  0.31.1 sorts a schema's keys before the model sees it, for every model on
  its llama-server chat path (`snipe-eval` included; v0.40.21 still does), so
  this is the order Phase 2 has always generated in. It is also the better
  one: on the 18 rated offers through a llama-server that keeps the order
  sent, the code's old order put 61 of 83 pairs right and alphabetical 70.
  Most of that is stage 2 writing its note before it picks a CV line.
  Nothing changes through Ollama. A backend that keeps the order, or an
  Ollama release that stops sorting, now gets the measured order instead of
  the old one, and a test keeps new fields in place. See
  `docs/ledgers/INFERENCE-EXPERIMENTS.md`.
- Phase 3 reranks bullets with `snipe-judge`, Gemma 4 26B-A4B
  (`prompts/Modelfile.snipe-judge`), in place of `snipe-eval`. On the judge
  gate, cold, judge alone went from 0.713 to 0.853 and the blend from 0.811 to
  0.865, with 11 of 12 postings higher. On 16 tailored pages it changed 13.6
  lines a page. Must-have evidence went from 0.841 to 0.854 under gemma3:4b
  and from 0.572 to 0.610 under granite3.3:8b, and 3 pages leave one more job
  with a single bullet. Ollama 0.31.1 drops the schema for Gemma 4 unless the
  call sends `think: false`, so the judge does. `snipe run` checks for the
  model before the first offer, and the p3.select cache key carries the
  judge's name, so selections made by the old judge are redone. Ollama swaps
  the two models once a batch. Download the GGUF named in the Modelfile, then
  `ollama create snipe-judge -f prompts/Modelfile.snipe-judge`.
- `snipe-eval` runs with `num_thread 4` and `num_batch 2048`. Generation reads
  the model's experts from RAM and is bound by memory bandwidth, so 4 threads
  beat Ollama's 8: 22.9 to 26.5 tok/s with byte-identical output. The larger
  batch doubles prefill, 27 to 13 s per offer. Benchmarked on the three Phase 2
  calls of one offer, both together are estimated at about 120 s against 150 s.
  The batch size changes output at rounding level; the judge gate moved 0.824
  to 0.818, inside its 0.03 noise. Rebuild with
  `ollama create snipe-eval -f prompts/Modelfile.snipe-eval`.
- Numbers in bullets print in regular weight. `latex.Bold` bolded every
  metric it matched (99.97%, 8 minutes, 250M+), and the page read as a wall of
  bold; it is gone, and bullet text is only escaped.
- Phase 3 fills a page's spare lines. Once the 22-line selection renders on one
  page, it reruns the allocation at 23 to 27 lines and keeps the largest that
  still fits, without rescoring. Measured on 16 offers against the build before:
  one page 16/16 in both, 50.3 to 53.8 lines, exp_starved 1.31 to 1.25, ATS
  must-have pass 0.857 in both and unchanged on every offer, 36-38 s per offer
  in both. `SNIPE_NO_REFILL=1` turns it off.
- The skills block on a tailored page prints only what that page proves. An
  item stays when one of its spellings appears as a whole word in the
  experience and project text the page prints, after the density ladder's
  cuts, and it prints reduced to those spellings: "OAuth 2.0 / OIDC" prints
  "OAuth 2.0". An item the page proves and the posting names joins its cv.md
  row even when the pick missed it. The block keeps at most 4 rows, Languages
  first, and drops the rows naming the fewest posting terms. On the 5 newest
  CVs, 44 of 116 printed keywords appeared nowhere else on their page; after the
  change 0 of 66 do. When there is a posting, the ranked block above has since
  replaced the picks, the back-fill and the 4-row cap; the page check stays.
- A mid-level posting now scores below the CV threshold. A title with II, III,
  IV, Mid-Level, Intermediate or IC3 and up, or 3+ years required, caps cv
  match at 3 and north star at 4, as Senior does. DRW's Developer Experience
  Engineer (3-5 years) had scored 4.8 and Spotify's Backend Engineer II 4.7.
  Replayed over 507 reports, 27 fall below 4.0, including 8 of the 53 rejected
  applications and 1 of the 15 applied.
- The title under the name drops the posting's level, so "Backend Engineer II"
  prints "Backend Engineer". II, III, IV, Senior, Sr, Principal, Mid-Level,
  Intermediate and a level-only parenthesis such as "(IC3)" go. Lead and Staff
  go only before another word, so "Team Lead" stays. Junior and Graduate stay.
- The binary builds to `./snipe` at the repo root, which the docs now say: it
  finds prompts/ and templates/ beside itself, so `./bin/snipe` only worked from
  the repo root. CI also runs on pushes to `develop`, not only on pull requests
  into it.
- `location_filter.regions` places postings with a UK gazetteer before the
  keyword tiers: `london`, `west-midlands` (the metropolitan county), `uk-wide`
  and `uk`. Substring matching had kept "Sydney, New South Wales" on "Wales" and
  "Birmingham, AL" on "Birmingham", and dropped a bare "Coventry" or "Solihull"
  for naming no keyword. Without `regions` the filter is unchanged. The scan's
  summary counts the new postings by place when it is on.
- `snipe scan` fetches eight boards at a time instead of one. The postings are
  still filtered in entry order once every fetch is in, so which copy of a
  duplicate is kept does not depend on which board answered first.
- Phase 2's `north_star` is read from the archetype's `fit` tier in
  `profile.yml` (primary 5, secondary 3, adjacent 2, unlisted 1) and then capped
  as before; the model no longer scores it. It had been doing the lookup anyway,
  scoring every primary archetype 5. Stage 3's `archetype` is now an enum of the
  profile's list, as Phase 1's already was, so the lookup gets an exact label. On
  the 18 labelled offers the lookup's own moves all went toward the labels.
- The location cap has a hybrid tier. A `search_locations` entry that allows
  hybrid but not on-site, such as `London — hybrid or remote`, makes a posting
  there acceptable unless it asks for full-time attendance (five days a week, or
  on-site only). A hybrid posting offering that city alongside another ("London
  or Manchester, hybrid") is read as the acceptable one, and a hybrid office near
  Liverpool Street no longer reads as Liverpool. With London set to hybrid, the
  capped postings among 351 cached JDs fell from 52 to 14, every one of them
  full-time on-site, and pair accuracy on the 18 labelled offers rose from 63.3%
  to 77.7%.
- The tailored skills block names a skill only when the posting contains one of
  its forms whole (the item itself, a side of a ` / `, an approved alias). One
  shared word used to be enough, so "engineering" named a category in 241 of 351
  cached postings and the category cap never bound. The limits are now 5
  categories, 7 items and a floor of 3, down from 6, 12 and 3. Over the 351
  postings the block falls from 37 items to about 22 and from an estimated 9.8
  lines to 5.3, and keeps 2,568 of 2,574 named mentions. `gate p3` stops
  comparing skills with the Node oracle, which keeps the old rule; `gate skills
  --sweep` measures the block instead.
- `v`, and a finished row's action (now "skills", was "report"), open that
  review instead of the report. Reports are still written to `reports/`, and
  the follow-ups board still opens them.
- An offer takes 207 s end to end where it took 311 s (mean of 3 offers). The
  embedder runs on the CPU, so it no longer evicts the 30B between calls.
  Phase 1 uses one context window, so the 4B is not reloaded for the
  extraction. The spike background, the alias term vectors and the requirement
  vectors are kept between runs, so a run embeds only what is new. The CPU
  returns different vectors from the GPU, so the first run after this rebuilds
  the vector caches once, about 12 minutes.
- Stage 2's grader sees four candidate CV lines per requirement, not three. On
  the evidence gold sheet a ticked line is among those shown for 53 of 63
  requirements, up from 50.
- Phase 1's `north_star` is looked up from the archetype's tier, as Phase 2's
  is. Against the 18 rated offers Phase 1 orders 52 of 83 pairs, where it
  ordered 47: 2 more from the lookup and 3 from the embedder leaving the GPU.
- The TUI is redesigned around one list. The bordered frame is gone: a header
  line holds `snipe`, the three tabs (the follow-ups tab carries the count of
  urgent and overdue entries) and what the pipeline is doing (`idle`,
  `running`, `N queued`, `N paused`), and the footer names the keys of whatever is
  focused and ends in `? keys`. The queue opens with the cursor on the newest row,
  with no focus to enter first. Offers are grouped by day under four filters with
  counts (All, Best for today's evals at 4.0 or above, Applied, Attention), cycled
  with `tab`, and each row is a
  marker, the score and a few words only when it has something to say. One key does
  one thing: `enter` opens the CV folder (or a failed row's error), `o` the
  posting, `t` the tailored text, `v` the skills review, `a` and `x` the applied
  and skipped marks, `y` and `n` answer a gated row, `r` runs, `s` stops, `p`
  pauses, `f` filters by the letters of a label. A paste anywhere on the queue
  fills the single composer line, as the link if it is one token with a scheme and
  a host and as the job description otherwise, and `enter` adds it without
  starting a run. `/` opens a palette (`scan`, `doctor`, `status`) on that line.
  A failed row's error opens in the reader, where `r` retries and `d` opens the
  input to edit. The activity tab is the year heatmap with today's goals and the
  lifetime counts under it, and the follow-ups tab records a follow-up with `n`.
  Today's goal counts also show on the queue's filter row.

### Fixed

- Phase 1 failed every offer with "cudaMalloc failed: out of memory" when the
  dGPU also drove both screens: the desktop took ~1.2 GB and `snipe-screen`,
  forced onto the GPU whole, needs 5.2 GB of the card's 6. A failed load now
  retries once with 33 of its 37 layers on the GPU, ~37 tok/s against ~60.
  Where the model fits the request is unchanged.
- A failed Phase 2 call could break `batch/state/local-state.tsv`. The error
  column quotes the model's reply, and a reply with newlines split its row, so
  every later `snipe run` stopped on "want 10 columns, got 9" until the file
  was fixed by hand. Tabs and newlines in a cell are now written as spaces.
  Seen with Qwen3.6, whose stage 1 ran to its 1,800-token cap on one offer.
- A project whose meta line has no badge (`Java 21, Kafka | 2025`) printed
  without its tech list and period: the parser wanted a bold badge first.
  cv.md dropped two badges on 2026-12-03.
- The tailored page printed "£85K" as "GBP 85K": the ATS sanitiser rewrote the
  sign before LaTeX escaping. It now prints \pounds, which pdftotext reads back
  as £.
- A posting that returned 404 or 403 kept its `p1.fetch` checkpoint marked in
  flight, so `snipe status` and the TUI header counted it as paused for good.
  Phase 1 now drops the checkpoint once it records the offer as unavailable.
- `batch/bench-tools/rho.mjs` crashed on an undefined `dirs` whenever it was run
  from the command line.
- The three model gates all ran the oracle from paths that no longer resolve.
  `gate-phase1.sh` and `gate-p3.sh` invoked `batch/ollama-scorer.mjs` and
  `batch/local-pdf-offer.mjs`, both cut from the 0.6.0 keep-list by mistake;
  `gate-phase2.sh` copied `tracker/*.mjs`, which went with the Node tooling, and
  died at the copy under `set -e`. Only the four no-model gates were run when
  0.6.0 landed, which is why none of this showed.
- The restored oracle scripts read their prompts from `batch/`, where 0.6.0's
  deduplication removed them. They read `prompts/` now, the same file
  `internal/config.Prompt` reads.
- Four gate scripts defaulted their oracle root to `$HOME/projects/snipe`, which
  resolved only because this checkout sits at that path, and used it unresolved,
  so a relative argument produced a self-referential `node_modules` symlink.
- `gate-phase1.sh` ran the oracle in place, against the rule that a gate must
  not. `ollama-scorer.mjs` writes the JD it scored into its own `batch/jds/`.
  It runs from a fixture now, and `gate-p3.sh` pins `SNIPE_ADDITIONS` to scratch
  so a tracker row cannot depend on an argument.
- `TestLadderProducesAOnePagePDF`, the only check that the emitted `.tex`
  compiles, looked for one hardcoded past application and skipped itself
  everywhere else.
- The demo fixture wrote a real person's name into a PDF filename while seeding
  a profile that calls the candidate "A. Candidate".
- `TestApifyPostedAtAcceptsBothShapes` hardcoded 2026-08-26 as a date "this
  week" and had failed every day since. It compares against today.
- Only the first `search_locations` entry in `profile.yml` was ever read: the
  pattern ended at `$`, and under multi-line mode the lazy match stopped at the
  first line end. `batch/fit-rules.mjs` has the same bug, so `gate fit` now
  differs from the Node oracle wherever a later entry matters.
- Editing `profile.md` did not re-run a cached Phase 2 judgment. The judgment
  prompt includes the profile but its checkpoint key did not, so an offer
  re-run after a profile edit kept the judgment written under the old one. The
  key changed shape, so every cached judgment re-runs once on its next pass.
- Whole-phrase skill naming missed the posting's other grammatical number:
  "code reviews" never named Code Review (51 of 351 cached postings), nor
  "event-driven architectures" Event-Driven Architecture (21). Token overlap
  had caught both on a single shared word. A form now matches its singular or
  plural too, within limits that keep AWS, CSS and "reacts" out, and the block
  prints the number the posting used.
- A posting that names no tool by its full name got cv.md's first five skill
  categories in order, because an item not named whole scored nothing for
  ranking either. Whole-phrase naming still decides what may not be cut, and
  token overlap ranks again. On the live CV's 394 postings, printed items
  sharing a word with the posting rose from 27% to 43%, and 7 of 8 "Security
  Engineer" postings get a Security row, up from 5.
- Accepting an alias wrote `config/skills.yml` by renaming a temporary file
  over it, which replaced a symlinked `skills.yml` with a plain file. It now
  writes through the link to the file behind it.
- Phase 2 scored an offer lower when Phase 1 had not run since the fact ledger
  last changed. The stack cap read the CV's language list from Phase 1's
  cache, and without one fell back to the word lists and did not say so. Phase
  2 now asks for the list itself, once per ledger. One offer that wants Go
  went from 3.8 to 4.2 on the same three stage outputs.
- `gate ats --ceiling` reads a verdict gemma3 gives on two bare lines, without
  its labels. It had counted all 151 such replies as unusable and reported
  nothing.

### Removed

- `snipe run --writer`, with the adapt writer behind it and everything only it
  used: the `adapt`, `verify` and `minicheck` packages,
  `prompts/p3-rewrite.md` and `p3-framings.md`, `snipe ledger --framings`,
  framings and inferred facts in the ledger, `truth.json`, the TUI's ✎ marks
  and diff view, `gate e2`, and `thresholds.infer_min_score` in `profile.yml`.
  It never passed its quality gate, was off by default, and took 7,600 lines of
  Go with its tests. Phase 3 prints `cv.md`'s own lines, as it did by default
  before. `gate tailor --arm` is now `--out NAME`, and `gate ats` compares two
  named runs with `--base` and `--vs`.
- The human languages row in the tailored CV's skills block. cv.md's
  Languages section is still read for the language cap.
- The Node oracle and the parity gates. 0.6.0 kept `batch/*.mjs` for `cmd/gate`
  to diff against and `batch/bench-tools/` to re-derive the tuned constants. The
  October rework made Go differ from Node by design (skill aliases, whole-phrase
  naming, the slimmed judgment), so the Phase 2 and Phase 3 parity checks fail
  by construction, and no run touched Node. Gone with them: `scripts/`, the
  `salary`, `cleanjd`, `p3`, `p3norm`, `fill`, `tex`, `select`, `atoms` and
  `fit` gates, the npm tree (`package.json`, `package-lock.json`),
  `prompts/local-tailor-prompt.md` and `prompts/Modelfile.snipe-cv`. Nothing in
  the repo needs Node now. The
  `oracle/node-complete` tag still has the Node tree. The Go gates (`goldset`,
  `skills`, `typed`, `tailor`, `ats`, `e2`) stay.
- `modes/`, the prompts for driving snipe through a coding agent, and the
  `interview-prep/` and `data/parser-output/` folders only they wrote to. The
  binary never read them. `docs/CUSTOMIZATION.md` loses its negotiation-script
  and agent-hook sections with them.
- Thirteen functions nothing called. Most are the fabrication guards from the 7B
  tailor arm (`RevertUnsupportedBullets`, `StripFabricatedProducts`,
  `FilterSkillItems` and the rest): the verbatim writer prints only cv.md's own
  lines, so they had nothing to guard.
- The `snipe-cv` model (Qwen2.5 7B Coder) from setup. Phase 3 has picked
  cv.md's own lines since the Go port and never calls it, yet the README and
  `docs/SETUP.md` had every new user pull 5.4 GB for it. SETUP also pointed
  `ollama create` at `batch/Modelfile.*`, which moved to `prompts/` in 0.6.0.
- `prompts/ollama-eval-prompt.md`, the classic Phase 2 prompt, which nothing
  has read since the staged evaluator replaced it.
- `batch/README.md`. It described the Node runner: `npm run merge`,
  `import-pipeline.mjs`, flags `snipe run` does not have, and a layout from
  before `batch/state/` and `batch/cache/`.
- Three August planning docs whose work is done or was never started:
  `SESSION-HANDOFF.md`, `TAILORING-QUALITY-PLAN.md` (results are in
  `PHASE3-GENERATION-LEDGER.md`) and `PHASE3-TAILORING-STRATEGY.md`. All
  three are in git history.
- Phase 2's report drops Comp & Demand, LinkedIn changes, Interview Prep and
  Posting Legitimacy, and the judgment call stops writing them. Nothing
  downstream read them, yet they were most of that call's output: on the 18
  labelled offers it fell from 3,022 to 982 tokens and from 158 s to 57 s, about
  95 s off every offer once the stage reload is counted. Pair accuracy moved by
  one offer. The report runs A–D now; a posted salary keeps one header line,
  since it still carries a fifth of the score.
- `scripts/import-data.sh`. It copied the user layer out of the Node checkout,
  and its own guard refuses when source and destination are the same tree.
- The TUI's retired screens and keys: the left Stats and Goals pane on the queue,
  the boxed job-description field with its separate URL field and the Add and
  `▶` buttons, walking a row's inline actions with `←`/`→` (`tailor | link`,
  `see error | retry | debug`, `proceed? | link`), the unfocused tab-level state
  and `tab` cycling inputs, `▶` and the list, the activity tab's month view,
  hourly day view, cell cursor and "open this day in the queue", `enter` as the
  follow-up key on the follow-ups tab (now `n`), and `s` and `p` as global keys
  (they work on the queue tab only).
- `templates/states.yml`. Its README said `internal/tracker` validated statuses
  against it, but nothing read the file. The canonical statuses and their
  aliases are constants in `internal/tracker/tracker.go`, which
  `docs/CUSTOMIZATION.md` now points to.

## [0.6.0] - 2026-08-26

The Node implementation retires. snipe is a Go binary now.

### Added

- An Apify provider in Go. LinkedIn, Indeed and Glassdoor were three enabled
  entries in `portals.yml` that the Go scanner could not serve, and fixing that
  took the scan from 16 new postings to 53 on the same config. Built-in field
  maps for the three actors, per-key `field_map` overrides, and results cached
  on disk keyed on the actor and its input, because runs are billed.
- `Options.Method`, `Options.Body` and `Options.Timeout` on the provider
  transport. All three are zero-valued for a plain GET, so the nine existing
  providers were untouched.
- `.env` is read at startup, about twenty lines rather than a dotenv dependency.
  Nothing on the Go side read it before, so a configured `APIFY_API_KEY` was
  invisible.

### Changed

- **The Node implementation is gone.** The pipeline, TUI, runner, scanner, all
  twenty providers, the tracker tooling and the 1363-check test suite. Recover
  any of it from the `oracle/node-complete` tag.
- Two pieces stayed, and neither is on the path of a run: the oracle under
  `batch/` that `cmd/gate` diffs against, and `batch/bench-tools/`, the only way
  to re-derive a measured constant.
- The npm tree is one package. `ink`, `react`, `playwright`, `dotenv`, `c8`,
  `typescript` and `@types/node` all go, and setup no longer downloads a browser.
- CI runs one job. The Node job took `npm ci`, a Chromium install, `tsc` and `c8`
  over a suite that no longer exists.
- One copy of the prompts and Modelfiles. All seven under `batch/` were
  byte-identical duplicates of `prompts/`, and two copies meant an edit could
  reach the binary and not the harness, leaving a gate green against a stale
  prompt.

### Removed

- Cover letters. The feature was never finished, and removing it took the last
  consumer of Playwright and of the HTML render path with it.
- Liveness verification, which `internal/scan` had already documented as a
  deliberate omission.
- `docs/SCRIPTS.md` and `docs/local-parser-cookbook.md`, which described only
  deleted scripts.
- `PORT-PLAN.md`, the Node to Go transition plan, along with its history. The
  port is finished, so the plan described a transition that no longer has two
  sides. Three Phase 3 comments cited its section 2 for why the 7B tailor arm
  was not ported; each now states the reason instead of pointing at a file.
- `CLAUDE.md` is untracked and gitignored. It briefs a coding agent working in
  this checkout rather than describing the project. The data contract and the
  entry-point map were the parts other files cited, and neither is agent
  specific, so both moved to `docs/ARCHITECTURE.md`. `batch/CLAUDE.md` stays
  tracked: it is the authority for every measured constant.

### Security

- The Apify token is sent as a bearer header instead of a URL query parameter.
  As a query parameter it was printed in full by every transport error, which
  put it in terminal scrollback and any log capturing scan warnings. A test
  asserts it reaches neither the request URL nor any error text.

## [0.5.0] - 2026-08-26

The Go port lands. Both implementations now live in this repo, and the Go one
runs the whole pipeline end to end. Nothing is removed yet: the Node code is
untouched and still the one the `snipe` script drives, so this release adds a
second implementation rather than swapping one for the other.

### Added

- A Go implementation of the whole pipeline, one package per concern under
  `internal/`, with `cmd/snipe` as the binary and `cmd/gate` as the harness that
  compares it against the Node original. Build it with
  `go build -o bin/snipe ./cmd/snipe`.
- A Bubble Tea TUI covering the queue, the activity view, follow-ups, the report
  pane and the per-row actions, with a snapshot suite that pins the frame.
- `cmd/gate`, which diffs Go output against Node output over the real cached
  corpus, one subcommand per seam. Green at this release: `fit` 351 of 351,
  `salary` 351 of 351, `cleanjd` 351 of 351, `atoms` 68 of 68.
- The demo recording rig is now committed: the vhs tapes, the sandbox generator
  and the caption tool. Without them the mp4 and gif in the README were binaries
  nobody could reproduce. Everything the generator invents is fake and it reads
  no `cv.md`, no tracker and no model.

### Changed

- The Go binary builds to `bin/snipe` rather than `./snipe`, because the Node
  script of that name is still tracked at the repo root. It takes the plain name
  when that script retires.
- `CLAUDE.md` describes both implementations for as long as both are here. The
  Node data contract, entry points and conventions are unchanged.
- The JS gate harnesses resolve their repo path to an absolute path from any
  input and default to this repo root. A dynamic `import()` resolves against the
  module while `readFileSync` resolves against the process, so a relative
  argument quietly meant two different directories.

### Fixed

- A YAML scalar of any type now decodes as text in the Go config loader. An
  unquoted phone number is a YAML integer, and the failure would have taken the
  archetype list and the score threshold down with it.
- The README and `docs/ARCHITECTURE.md` carried claims that no longer matched the
  code. The architecture diagram still rendered the PDF from HTML through
  Puppeteer, which stopped being true in 0.4.0; scoring was documented as ten
  weighted dimensions when it is three; the PDF naming convention described a
  filename nothing has ever written; and archetypes were described as a fixed set
  of six rather than whatever `config/profile.yml` defines. The README claimed a
  4.0 recommendation threshold that exists nowhere in the code.

### Security

- Removed a real phone number that was serving as the worked example in a source
  comment, and the hardcoded local home directory that five gate harnesses used
  as their default repo path.

## [0.4.0] - 2026-08-13

The tailored-summary release. Pre-release: the location cap changes what the
pipeline recommends, and that wants real use before anyone calls it stable.

### Added

- A location cap. Phase 1 and Phase 2 hold a role to 2/2 when it asks for office
  attendance somewhere outside your commutable base, which lands the composite
  under both phases' gates. The base is read from `location.city` and
  `search_locations` in `config/profile.yml`, so the policy stays yours. Both
  signals have to appear within 160 characters of each other, because a posting
  names every city it keeps an office in.
- `SNIPE_PROJ_MAX_LINES` caps the lines Projects may take of the page budget,
  default 14. Set it to 0 for the old behaviour.
- The top experience entry is floored at two bullets, so a page crowded with
  projects cannot reduce your current job to a single line.
- The generation harness measures how the page divides between Experience and
  Projects, and whether a summary credits a figure to the entry that earned it.

### Changed

- The summary follows the standard CV template: a positioning line, the
  requirements your evidence answers in the posting's own wording, then one
  quantified achievement.
- The summary stage drafts twice and ships the better of the two. Summaries
  reaching the page with no quantified achievement at all became rare.
- Ecosystem detection reads experience, projects and education, and ignores the
  `## Skills` catalogue. A technology appearing only in the catalogue stops
  counting as coverage, so a posting built entirely on one no longer reads as a
  match.
- The runner warns at startup when `cv.pinned_projects` names a project that no
  longer exists in `cv.md`. That warning used to go to a log file which is
  opened only when an offer fails.

### Fixed

- A summary claiming something `cv.md` cannot support is thrown away and
  re-requested with the posting's requirements withheld. It used to be patched
  in place, which left the claim standing in a shorter sentence.
- A figure belonging to a different entry is rejected. Two numbers can both be
  real and the sentence still credit the wrong piece of work.
- `skill_coverage` looked for the CV's exact string, so it scored a fraction of
  the taxonomy and reported full marks. A spaced slash now reads as "either of
  these".
- The selection sweep simulated a funnel the pipeline stopped using on
  2026-08-08, so its numbers described code nobody runs.

## [0.3.0] - 2026-08-11

### Added

- `scan` verifies that a posting is still live by default, and degrades to an unverified scan when the browser won't launch. `--no-verify` skips the check.

### Changed

- Agent instructions split by directory, so `batch/`, `test/` and `tracker/` each own their rules.
- The test suite reaches the validators, the pipeline importer and the provider reject paths that were never exercised.

### Fixed

- The job role on the tailored CV has its own styling instead of inheriting the location's.
- `validate-portals.mjs` no longer runs its CLI when something imports it.

## [0.2.1] - 2026-08-10

### Changed

- README shows the TUI running, and drops the prose the screenshots made redundant.

## [0.2.0] - 2026-08-09

The one-page CV release.

### Added

- Phase 3 rations the page in lines rather than bullets, and the layout ladder targets a single A4 page.
- The skills block ships what the posting asked for.
- `cv.pinned_projects` in `config/profile.yml` forces a project past the relevance cut.
- `--cv-file` runs the tailor against a curated CV selection.
- Contact details and repository references render as real links.
- The P1 gate asks a question and waits for an answer instead of blocking silently.

### Changed

- Header is centred and the name scales with it; the achievement gets its own row.
- Three projects, 24 lines between them, and nothing slices the skills block.
- TUI footer messages clear themselves after five seconds.

### Fixed

- The bullet margin is charged against the budget, which was off by a line without it.
- The CV's location is indexed, so a posting's "based in" requirement can be graded.

## [0.1.0] - 2026-08-08

First tagged release. The three-phase local pipeline (pre-score, evaluate, tailor) driven from the snipe TUI, with portal scanning, the application tracker, PDF generation, the Phase 3 benchmark harness, and CI over the test suite and the JSDoc types.

[Unreleased]: https://github.com/dsk1ra/snipe-cli/compare/v0.7.0...HEAD
[0.7.0]: https://github.com/dsk1ra/snipe-cli/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/dsk1ra/snipe-cli/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/dsk1ra/snipe-cli/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/dsk1ra/snipe-cli/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/dsk1ra/snipe-cli/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/dsk1ra/snipe-cli/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/dsk1ra/snipe-cli/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/dsk1ra/snipe-cli/releases/tag/v0.1.0
