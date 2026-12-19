# Cover letter experiments

2026-12-19. What was tried to get a local model to write a cover letter worth
editing, what it measured, and what shipped. The code is
`internal/pipeline/cover`.

## Method

Six postings from the live queue: fraud detection, trading connectivity, telecoms,
online reviews, malware analysis, and a recruiter's posting for a bank it does not
name. For each one the plan was made once and the request for the first draft
captured. Every arm then wrote from the same request at temperature 0.8 and seed 1, so
the numbers below are **raw first drafts**: no choosing between drafts, no checks, no
revision.

Claude Opus judged each posting's letters blind, in shuffled order, with the CV, the
stories, the posting and the quoted pages in front of it. It listed the false claims,
scored each letter 1 to 10 for being specific, sounding human and being relevant,
said whether it could be sent unedited, and ranked the set.

Three limits on reading these numbers:

- Six postings, one applicant, one draft each.
- The judge is the model family that writes the Claude letters. Local arms against
  each other are a fair test. Local against Claude is not.
- The postings that judged the prompts are the ones the prompts were changed on.
  The check on untouched postings is the last section.

## Which model

llmfit 1.1.22 ranked 14,009 models against this machine (RTX 3060 6 GB, 31 GB RAM).
Its top rows are community fine-tunes, so the list was cut to first-party models.
It puts dense 27B to 32B models at about 4 tokens a second, too slow for three drafts.
Gemma 4 12B QAT and Qwen3.6 35B-A3B were downloaded for this; the other two were
already installed. All four wrote from the same first version of the brief.

| model | false claims a letter | against `snipe-judge`, postings won | tokens/s | one draft |
|---|---|---|---|---|
| Gemma 4 26B-A4B (`snipe-judge`) | 2.2 | | 28 | 10 to 12 s |
| Qwen3 30B-A3B (`snipe-eval`) | 3.8 | 2 of 6 | 32 | 10 to 11 s |
| Qwen3.6 35B-A3B UD-Q4_K_S | 4.8 | 1 of 6 | 42 | 7 to 9 s |
| Gemma 4 12B QAT Q4_0 | 2.0 | 1 of 3 | 9 | 31 to 42 s |

`snipe-judge` writes the letters, and nothing new has to be installed. Both Qwen
models filled gaps with plausible detail: "the metrics showed us where the bottlenecks
were before they affected users" is in no source.

## What the model is told

The model mattered less than what it was given. Same model, same six postings:

| version | what changed | false claims a letter | mean rank, and v3's in the same panel |
|---|---|---|---|
| v1 | the model plans points, a story and a company quote; one worked example | 2.3 | 2.17, v3 1.50 |
| v3 | the plan lists the posting's musts first; own projects are labelled as not jobs; a gap is dropped when the CV has any word of it; the prompt names the usual false joins | 0.2 to 0.3 | baseline |
| v4 | opens on the role, and the company quote moves to the closing question | 0.7 | 3.00, v3 2.17 |
| v5 | a step before drafting retells each fact as before, did, end | 1.8 | 2.83, v3 2.17 |
| v6 | v5 with context for what each project is and no borrowed phrases | 1.7 | 3.00, v3 2.00 |
| v8 | v3's facts, a one-line opening written in the plan, gaps only for named tools, a question of 18 words at most | 0.3 to 0.5 | 1.67, v3 1.50; 1.83, v3 1.83 |
| v10 | v8 plus "You want somebody who ..." between the company and the applicant | 1.2 | 2.33, v3 1.83 |

v8 ships. It ties with v3 and, unlike v3, names the company in every letter and ends
on a question about the posting.

Three things worth keeping:

- **A false gap is the worst line a letter can have.** v1 wrote "I have not worked in
  Kubernetes environments" and "I have not worked with agentic development" for an
  applicant whose CV lists both. The plan had quoted the posting's phrase, and no CV
  contains that phrase. One shared word now drops the gap.
- **A blank gets filled.** The retelling step read better (human 4.8 against 4.2 in one
  panel) and lied more. Asked what was wrong before, the model wrote "a slow supplier
  service used to crash the whole system" from a line about surviving a slow supplier.
- **The model copies the example's connectives.** One "The other fault there was" in
  the worked example turned up word for word in three of six letters. In two of them the
  paragraph before it had no fault in it.

## What the facts sound like

The local letters kept the CV's phrasing whatever the prompt said: "owned a members'
club platform end to end", "modelled checkout as a 6-step saga". Two ways round it:

| arm | false claims a letter | human, of 10 | mean rank |
|---|---|---|---|
| v8 | 0.3 | 4.2 | 1.50 |
| v8, with a letter the applicant wrote for another job as a voice sample | 0.3 | 4.8 | 1.50 |

| arm | false claims a letter | specific | human | relevant | mean rank | sendable as is |
|---|---|---|---|---|---|---|
| v3 | 0.3 | 6.2 | 4.7 | 6.2 | 2.50 | 0 of 6 |
| v8 | 0.3 | 6.2 | 4.7 | 5.8 | 2.17 | 0 of 6 |
| v8, with the CV's 30 lines rewritten once in plain words | 0.2 | 7.2 | 6.0 | 6.5 | 1.33 | 1 of 6 |

The sample changed a few words and no ranking, so it did not ship. Plain words did:
they are the `## In plain words` section of `config/cover-letter.md`. The model copies
what it is shown, so the thing to change is what it is shown.

The rewriting was done by Claude from the CV lines alone, and it still got one wrong.
"The external credit check" became "Checkout depends on an outside credit check", the
letter repeated it, and the judge caught it. A person has to read those lines before a
letter uses them, which is why they live in a file and are not generated per letter.

## Postings nothing was tuned on

Four postings no prompt had seen, each through the whole pipeline: research, three
drafts, the choice, the checks and the revisions. The two local arms shared their
company quotes. Claude ran its own research and wrote one draft.

| arm | false claims a letter | specific | human | relevant | mean rank | sendable as is |
|---|---|---|---|---|---|---|
| `snipe-judge`, CV lines | 0.75 | 6.2 | 4.2 | 6.2 | 2.25 | 0 of 4 |
| `snipe-judge`, plain words | 0.50 | 6.5 | 5.5 | 6.5 | 2.50 | 0 of 4 |
| `--backend claude`, CV lines | 0.50 | 7.8 | 7.0 | 7.2 | 1.25 | 2 of 4 |

Plain words sounded more human again and did not win the ranking this time. Four
postings cannot say which result is the accident. Claude's letters are better, with the
caveat that Claude judged them.

None of the twelve letters invented an achievement or a figure. What the judge marked
false sits at the edges: a certification attached to the wrong one of a company's
products, a question about a feature the company does not say it has, "orders rely on"
a credit check the CV only says exists. No local letter had a sentence cut.

With the GPU to itself a local letter took 123 and 144 s on one of these postings,
research included, and 57 to 109 s on all four when the research was reused. Claude
took 102 to 149 s with research and 51 to 57 s without.

## What code can check

`check.go` was replayed over 91 letters: every arm above but the 12B one, and a letter
the applicant wrote.

- **Figures.** Asking only whether a figure exists somewhere in the sources passed "from
  35 seconds to under 1 second", because the CV says "under 1%" about something else. A
  short figure now has to come from a line that shares two words with the paragraph. One
  of three digits or more only has to be the applicant's, because the first version of
  the rule would have cut a true sentence about 99.97% uptime. Over the 91 letters it
  flags one figure, the wrong one.
- **Names.** A posting that asks for ADRs made "an ADR" an unknown name, and a good
  closing question would have been cut. Singular and plural now count as one word.

The model's second read was given eight planted falsehoods and eight true sentences. It
caught seven of the falsehoods and doubted one true sentence. It missed "a manual
newsletter process", where the CV has the newsletter and not the "manual". Its doubts are
sent back for revision and printed under the letter, and never cut anything.

## Not tried

- More than three drafts, or a test of how well the model chooses between them.
- Plain-word lines written by the local model.
- Anybody else's CV. Every number here is one applicant's.
