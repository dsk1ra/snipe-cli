# The skills block: what to measure, and the ranked block

Measured 2026-12-04. The tailored CV's Technical Skills block is now built
from what the page proves, ranked by what the posting names (`rankSkills` in
`internal/fill/build.go`), where before it filtered the selector's picks.
`gate block` measures the printed block on every finished CV. This file has the
metrics and how they were validated, every variant tried, and where the data
lives.

## Why

The block failed one way, then the other.

- Until 2026-12-03 it printed the selector's picks whether or not the page
  backed them: 23.3 items per CV, 42.7% of them named nowhere else on the page.
- The page filter of 2026-12-03 fixed that and left the block thin: 11.8 items
  per CV over 452 finished CVs, a tenth of them 6 or fewer, and 188 rows holding
  a single item. The 121 CVs since 18 November averaged 14.8. It also dropped 1
  in 10 of the skills a posting names and the page proves: AWS 63 times,
  PostgreSQL 21, Go 19, REST 12.

The question was which numbers tell a full block from a stuffed one.

## What to measure

| metric | what it counts | target |
|---|---|---|
| unproven items | printed items no spelling of which appears in the page's bullets or tech lines; a posting's approved respelling of a proven item does not count | 0 |
| items not named by the posting | printed items whose spelling the posting does not use | 13 or fewer; 18 or more reads as stuffed |
| items | everything printed | 16 or more |
| named-and-proven recall | of the cv.md skills the posting names and the page proves, the share printed | 100% |
| single-item rows | rows printing one item | 0 |
| page fit | the ladder step the PDF fits at, and the bullets the refill keeps | no loss |
| relevance | with hand labels: relevant items, noise items, precision, recall of asked skills | higher |

Relevance alone is the wrong objective. The pre-filter block had more relevant
items and higher recall than any other arm, and judges called 36 of its 50
blocks stuffed. Both size and relevance reward stuffing, so proof is a hard rule
and not a score to trade. Stuffing is then counted by what the posting does not
name, not by size: judges called no block with 11 or fewer unnamed items
stuffed, even at 22 items in total.

### Calibration

Blind judges (below) flagged each block they read as thin or stuffed. Over the
368 page-proven blocks they judged:

| items | blocks | called thin |
|---|---|---|
| 13 or fewer | 60 | 93% |
| 14–15 | 23 | 57% |
| 16–17 | 154 | 21% |
| 18 or more | 131 | 2% |

| items the posting does not name | blocks | called stuffed |
|---|---|---|
| 11 or fewer | 204 | 0% |
| 12–13 | 48 | 6% |
| 14–15 | 49 | 14% |
| 16–17 | 25 | 20% |
| 18 or more | 42 | 64% |

Thinness follows the total. How many items the posting names made no clear
difference at 16–17 items (6–29% across bands). Over all 424 judged blocks,
unproven items were called stuffed at any size: 67–82% of blocks with a fifth
or more unproven, against 5–12% below that.

## Method

**Labels.** Sonnet subagents labelled, for 50 finished CVs from 18 November to
4 December, every cv.md skill item the CV's page proves: 2 if the posting asks
for it, 1 if it is useful for the role, 0 if not. That is 2,406 items: 481 asked,
686 useful, 1,239 noise. On 280 items labelled twice, exact agreement was 0.90
and linear-weighted kappa 0.86. Relevant is 1 or 2, noise is 0, precision is
relevant over relevant plus noise.

**Judges.** Sonnet subagents in batches of about 10 postings read the posting,
the rest of the CV page, and two to four candidate blocks in shuffled order
under neutral labels. They ranked or picked, flagged blocks as stuffed or thin by
their own judgement, and gave a reason. Six postings judged twice agreed on 25
of 36 pairs.

**Harness.** A scratch build rendered each variant through the real
`phase3.Fill` at the ladder's first step, over the 50 labelled CVs or all 452,
with today's cv.md and `config/skills.yml` and each offer's own
`cv-content.json`. Page fit ran the real ladder and pdflatex. The variant that
shipped was rebuilt in the repo, and on the 50 labelled CVs it prints the same
items as the benchmarked one.

## Results

On the 50 labelled CVs, as the bench measured them:

| variant | items | relevant | noise | asked recall | precision | single-item rows |
|---|---|---|---|---|---|---|
| current (page filter) | 14.6 | 9.8 | 4.6 | 84.0% | 68.0% | 14 |
| filter + proven back-fill to 16 | 17.0 | 10.7 | 5.7 | 85.3% | 65.2% | 11 |
| the same, 5 rows | 18.0 | 11.3 | 6.0 | 87.5% | 65.4% | 18 |
| the same, related tier from bullets only | 16.7 | 11.0 | 4.6 | 88.7% | 70.7% | 32 |
| ranked, 16 items, 5 rows | 16.5 | 10.8 | 4.6 | 90.9% | 70.0% | 0 |
| ranked, 12 items | 12.7 | 9.0 | 3.0 | 87.8% | 74.9% | 0 |
| ranked, 20 items | 20.2 | 12.3 | 6.6 | 93.7% | 65.1% | 0 |
| ranked, 24 items | 23.9 | 13.4 | 9.1 | 94.4% | 59.7% | 0 |
| ranked, 12 to 18 items by score | 15.0 | 10.4 | 3.7 | 90.9% | 73.5% | 0 |
| ranked, fitted lexical score | 16.8 | 11.4 | 5.4 | 91.8% | 67.7% | 0 |
| ranked, fitted lexical + embedding score | 16.7 | 11.9 | 4.8 | 95.3% | 71.4% | 0 |
| ranked, no aliases | 16.5 | 11.2 | 5.3 | 91.2% | 68.0% | 0 |
| ranked, no concepts | 16.5 | 10.7 | 4.7 | 90.6% | 69.4% | 0 |
| shipped | 16.6 | 10.9 | 4.6 | 91.5% | 70.1% | 0 |

Asked recall is the share of the posting's asked, page-proven skills that
print. The fitted scores are out-of-fold logistic regressions over the labels.
Aliases barely move the labels; their job is the posting's spelling, which
labels cannot see.

**Which unnamed items to print.** An item the posting names was relevant 99% of
the time, one a skills.yml concept covers 93%, an unnamed item a bullet proves
44%, and one only a tech line proves 30%. As a ranker of unnamed items
(AUC, relevant against noise): bullet before tech line 0.575, a lexical
heuristic 0.645, a fitted logistic 0.661, embedding similarity to posting chunks
0.677, lexical plus embedding 0.724. Embedding the posting's requirements
instead gave 0.611, and subtracting the CV's common direction made it worse. A
CV's page proves 16.6 relevant items on average (4 to 31), so a 16-item block is
about what the page can honestly carry.

**Judges, round 1**: 50 postings, four blocks each.

| block | items | mean rank | ranked first | called stuffed | called thin |
|---|---|---|---|---|---|
| current | 14.6 | 3.32 | 2 | 0 | 32 |
| ranked, lexical | 16.5 | 2.16 | 15 | 0 | 10 |
| ranked, lexical + embedding | 16.6 | 1.98 | 18 | 0 | 9 |
| unfiltered, before 2026-12-03 | 24.1 | 2.54 | 15 | 36 | 1 |

Ranked lexical beat current on 38 of 50 postings, ranked with embeddings beat
current on 42, and the two ranked blocks split 26 to 24. Current beat the
unfiltered block on only 14.

**Judges, round 2, size**: 50 postings, the ranked block at four targets.

| target | items | mean rank | ranked first | called stuffed | called thin |
|---|---|---|---|---|---|
| 12 | 12.7 | 3.50 | 2 | 0 | 45 |
| 16 | 16.5 | 1.82 | 21 | 0 | 2 |
| 20 | 20.2 | 1.72 | 22 | 3 | 0 |
| 24 | 23.9 | 2.96 | 5 | 39 | 0 |

16 beat 12 on 48 of 50 and tied 20 at 24 of 50; 20 beat 24 on 44. Between 16
and 20 judges had no preference, and 20 prints two more noise items, so the
block fills to 16.

**Order.** Inside a row, judges preferred the posting's named items first to
cv.md order 31 to 6, with 6 calling it the same (43 postings where the orders
differed). For the rows themselves they preferred cv.md order to putting the
rows with most named items first, 21 to 7, with 9 the same.

**Recall over all CVs.** Of the skills a posting names and the page proves,
current prints 90.1% and shipped 99.9%. The two misses left are Okta (IAM),
where IAM already prints in the AWS item.

**Page fit.** The 121 CVs since 18 November, compiled from their stored
selections: current fits all 121 at the ladder's first step; shipped fits 119
there and 2 at the third step (one bullet fewer per role and two per project),
all on one page. That was before the wrap rule below.

The full build reruns the bullet allocation at larger line budgets while the
page still fits (the refill), so a longer block can cost bullets that no
fixed-selection test sees. Through it, on the 16 offers `gate tailor` uses,
every CV stayed on one page, and:

| block | bullets | block lines per CV | rows wrapped onto a second line |
|---|---|---|---|
| current | 198 | 3.6 | 0 |
| ranked, before the wrap rule | 197 | 4.9 | 11 |
| shipped | 198 | 4.4 | 2 |

Before the wrap rule, offer 081 lost the UBWIS MVP bullet and offer 004 swapped
its de-store throughput bullet for a Re:Link one, and most wrapped rows left one
or two items alone on a line. The two wraps left are rows of items the posting
named. On the 50 labelled CVs the rule took the block from 4.9 estimated lines
to 4.3 with the same items (16.5) and the same relevant and noise counts.

A second run on 48 offers since 18 November (43 of them have a state row to
build from) compared the ranked block with and without the wrap rule and the
dropped-slot refill: both kept the same 540 bullets on one page each, and the
block took 4.0 lines against 4.4, with 4 wrapped rows against 25. On these
newer pages the fuller block cost no bullets even before the wrap rule; the
loss showed only on the older offers of the first run.

## What shipped

`rankSkills`, when the render has a posting:

- The candidates are every cv.md skill item that a shown bullet or tech line
  proves, by one of its spellings or by an alias that shortens or lengthens its
  name ("Kafka" proves Apache Kafka). A space and a hyphen count as the same, so
  "zero-trust" names Zero Trust.
- Each scores 8 if the posting names it, in cv.md's spelling or any approved
  alias; 4 if a skills.yml concept the posting uses covers it; 2 if a bullet
  proves it; 1 if only a tech line does.
- Named items always print. A named item may open a sixth row or run a row
  past 7 items, unless the ladder is cutting rows to fit the page. The rest fill
  the block to 16 items in at most 5 rows of 7, best score first and cv.md order
  on a tie. An item the posting did not name may not wrap its row onto a second
  line: in the template's skills list (`\small`, `leftmargin=0.15in`) rows of up
  to 101 characters fitted on one line and one of 106 wrapped.
- A row left with one item takes its next best candidate, or goes unless the
  posting named that item, and its place goes to the next best item in a row
  that stayed. Languages always stays. Refilling that place took thin blocks
  from 16% to 11% of all CVs and from 3% to 0% of those since 18 November, and
  the full build still kept all 198 bullets.
- Rows print in cv.md order with Languages first. Inside a row the named items
  lead.
- An item the posting names only by an alias keyed to the whole item prints in
  the posting's spelling ("RESTful APIs" for REST). An alias keyed to one form
  inside an item (skills.yml's `RDS` and `Resilience4j`) names the item but does
  not respell it, or "relational databases" would print in place of all of AWS.
- The TUI's skills review shows the block the CV prints when the posting has
  one, and otherwise `phase3.PreviewSkills`: the ranked block against every
  bullet in cv.md. On 131 finished CVs 66% of what that preview showed printed,
  and it showed 66% of what printed, against 39% and 57% for the selector's
  picks it used to show.
- `snipe suggest` and the tailor screen offer skill respellings on the block
  that prints (`phase3.PrintedSkills`), not on the selector's picks, and an
  accepted one acts as an alias for that CV even when the picks never held the
  item.

Without a posting the block is the selector's picks, kept only where the page
proves them, as before. `gate block <home> [--since DATE]` prints the metrics
above for every finished CV and fails if any block has a fifth of its items
unproven.

| block (all CVs / those since 18 Nov) | items | tenth percentile | thin | single-item rows | unproven |
|---|---|---|---|---|---|
| current (452 / 121) | 11.8 / 14.8 | 6 / 8 | 79% / 49% | 188 / 35 | 0% |
| unfiltered, before 2026-12-03 (452) | 23.3 | 16 | 0% | 0 | 42.7% |
| shipped (453 / 122) | 16.2 / 16.8 | 15 / 16 | 11% / 0% | 10 / 0 | 0% |

Most of the thin blocks left are July and August CVs, whose pages prove fewer
skills.

## Tried and not adopted

- **Embedding similarity** to rank unnamed items. It is the one variant the
  labels clearly favour: 11.9 relevant items against 10.8 at the same size,
  and 95.3% asked recall. Judges split it 26 to 24 against the lexical ranking,
  so the gain did not reach the reader they stand in for. Shipping it means a
  logistic model fitted to these 50 labelled CVs and embedding calls in the
  render path, which renders without a model today.
- **A language bonus.** An unnamed language was relevant 39% of the time,
  between a bullet item and a tech-line item, so languages compete like any
  other item.
- **A category gate** that skips unnamed items in rows with no named item:
  thin rose to 26% of blocks.
- **cv.md as evidence** for items the posting names but the page does not prove:
  unproven items rose with no gain in relevant ones.
- **The report's keyword line** as extra posting text for naming: no gain.
- **An adaptive size** from 12 to 18 items by score: noise fell to 3.7 items and
  precision rose to 73.5%, at 15.0 items, a size judges called thin 57% of the
  time.
- **Four rows.** The labels are the same as five (10.8 relevant, 4.7 noise,
  91.5% asked recall), and it still sent one of the 121 recent CVs to the third
  ladder step.

## Suggested skills.yml changes, not applied

The bench suggested these concept entries, where together they raised asked
recall on the labelled CVs from 90.9% to 95.0%. Through the shipped code, on a
copy of the home, the gain is smaller, because aliases and the dropped-slot
refill already print some of those skills. Each entry alone, on the 50
labelled CVs ("asked printed" is the share of the asked skills a page proves
that the block prints):

| concept | items | fires on | asked printed | relevant | noise |
|---|---|---|---|---|---|
| none | | | 84.7% | 12.40 | 4.20 |
| continuous integration | CI/CD (GitHub Actions, Jenkins) | 6% | 84.7% | 12.40 | 4.20 |
| observability, monitoring | OpenTelemetry, Prometheus, Grafana | 19%, 20% | 84.7% | 12.42 | 4.18 |
| SQL databases | PostgreSQL, MySQL | 3% | 85.0% | 12.48 | 4.16 |
| authentication | OAuth 2.0 / OIDC | 5% | 84.7% | 12.34 | 4.24 |
| AI-assisted, AI tools, AI tooling | Claude Code | 15%, 12%, 6% | 86.9% | 12.60 | 4.14 |
| databases | PostgreSQL | 30% | 86.3% | 12.62 | 4.04 |

`gate block` stayed at 0% unproven and 0% padded with them. Two entries are
worth having: `databases → PostgreSQL`, which the bench had left out for firing
on 30% of postings but which lowers noise through the shipped code, and the
Claude Code one, which is also a claim about AI skills to weigh before adding.
`authentication` makes the block slightly worse, and the rest change nothing.

The person added the `databases` and Claude Code entries on 2026-12-05 and
removed the `table partitioning` alias. Together, on the 50 labelled CVs, the
share of asked skills printed went from 84.7% to 88.5%, relevant items from
12.4 to 12.8 and noise from 4.2 to 4.0. Through the full build on the 43
offers of the second run, bullets went from 540 to 541, all on one page, and
the block from 4.0 lines to 4.3. Bullet selection does not read concepts, but
the longer block moved the refill's line budget, and 18 of the 43 offers swapped
some bullets. A blind judge preferred the new page on 9 of them, the old on 7,
and called 2 the same. A second pass with the pages in the other order gave 8,
7 and 3; the passes agreed on 15 offers, 7 for the new page, 6 for the old and
2 the same. The swaps are not a loss.

`table partitioning: [partitioning]` in aliases was the wrong way round, so
it was removed: cv.md's item is `partitioning`, so the key matched nothing and
the entry did nothing. The only bullet that says partitioning is about Kafka partitioning,
which proves cv.md's Data item `partitioning` on the page. If the Data item
means table partitioning, no bullet backs it.

## Data

`batch/bench/skills-2026-12-04/` holds the 50 labelled CVs (`labels.json`,
`sample50.json`), and under `judge/` every judged block, the shuffle keys and
the judges' answers: `A`–`D` for round 1 (current, ranked lexical, ranked with
embeddings, unfiltered), `T12`–`T24` for round 2, `ordS`/`ordC` for the order
inside rows and `rowR` for the order of rows. The labels name cv.md items as
they were on 2026-12-04, so a later cv.md edit leaves some of them unmatched.
