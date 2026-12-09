# Inference speed and thermals for snipe-eval

Written 2026-11-18 as a plan and postponed. Experiment 2 was measured on
2026-12-04, and its two winners now ship in `prompts/Modelfile.snipe-eval`. A
second session the same morning measured the power profiles, two offers at
once, and two newer models. Gemma 4 26B-A4B grades CV bullets clearly better
than Qwen3 and now ships as `snipe-judge`, the Phase 3 bullet judge
([Other models](#other-models), [Follow-ups](#follow-ups)). Nothing beat Qwen3
on the Phase 2 score, with or without thinking. Ollama turned out to sort the
keys of every Phase 2 schema, and that order measured better than the one the
code listed, so the code now lists them that way (follow-up 8).

## Why

During a batch the CPU sits at 93–95°C (k10temp) while the GPU moves between
50 and 75°C, and the GPU idles for much of each token. `ollama ps` during
Phase 2:

```
snipe-eval:latest   19 GB   75%/25% CPU/GPU   12288
```

`snipe-eval` is Qwen3 30B-A3B Q4_K_M. The RTX 3060 Laptop has 6 GB, so most of
the model's 18 GB lives in system RAM and the 6800H does most of the work per
token. `snipe-screen` and `snipe-cv` fit on the card, which is when the GPU
gets hot.

95°C is the 6800H's Tjmax. Precision Boost climbs until it hits a limit, and in
this chassis temperature is the first one, so 95°C under sustained load is the
designed ceiling and not a fault.

| # | experiment | status |
|---|---|---|
| 1 | `balanced` platform profile | measured 2026-12-04: 6% slower, 2°C cooler, quieter fans; not adopted |
| 2 | MoE expert offload, and the other llama.cpp knobs | measured 2026-12-04, two settings shipped |
| 3 | other eval models | measured 2026-12-04: Gemma 4 ships as the Phase 3 judge (`snipe-judge`), Qwen3 stays for Phase 2 |
| 4 | two offers at once | measured 2026-12-04: 8% more throughput; not adopted |
| 5 | thinking for the Phase 2 judgment | measured 2026-12-04: 6 rated pairs worse, twice the time; not adopted |
| 6 | Qwen3.6 multi-token prediction | measured 2026-12-04: 4% faster generation; not adopted |
| 7 | fit target 256 through Ollama | measured 2026-12-04: 3.5% faster generation; needs sudo, not shipped |
| 8 | JSON key order in the Phase 2 schemas | measured 2026-12-04: Ollama sorts the keys, and that order scores 70 pairs against 61; the code now declares it |

## What the split already is

The plan assumed Ollama split the model by whole layers. It does not. Ollama
0.31.1 starts its bundled `llama-server` with llama.cpp's `--fit` on, and the
load log for `snipe-eval` shows:

```
offloaded 49/49 layers to GPU
CUDA0 (RTX 3060 Laptop GPU): 49 layers (41 overflowing), 4634 MiB used, 1074 MiB free
CPU_Mapped model buffer size = 14711.65 MiB
CUDA0 model buffer size      =  3780.42 MiB
```

Attention, norms, the KV cache and the expert weights of 7 of the 48 layers
are on the GPU, and the expert weights of the other 41 are in RAM. That is the
`--n-cpu-moe` split experiment 2 meant to try. The 75%/25% in `ollama ps`
counts bytes, not layers.

Loading experts onto the GPU per token is no way out either. Each token picks
8 of 128 experts in each layer, roughly 850 MB of expert weights across the 41
CPU layers, and copying that over PCIe takes longer than the whole token does
now (about 44 ms).

RAM is two 16 GB DDR5-4800 SODIMMs on channels A and B, at the 6800H's rated
speed, so nothing is left to gain there.

## Method

Offer 671 went through Phase 2 in a copy of the home (`SNIPE_HOME`) with
`SNIPE_DUMP` set, which saved the three request bodies the 30B gets. Each arm
started Ollama's own `/usr/local/lib/ollama/llama-server` with Ollama's flags
(`-c 12288 -np 1`, q8_0 KV cache, flash attention, `-b 512 -ub 512`) plus the
arm's change, made one throwaway call, then replayed the three requests through
`/v1/chat/completions` with the same JSON schema, temperature 0 and
`cache_prompt: false`, so every call read its whole prompt.

Two things are needed to start that binary by hand: read access to the model
blob in `/usr/share/ollama`, and
`GGML_BACKEND_PATH=/usr/local/lib/ollama/cuda_v13/libggml-cuda.so` with
`LD_LIBRARY_PATH=/usr/local/lib/ollama:/usr/local/lib/ollama/cuda_v13`.
Without the backend path it runs on the CPU alone and does not say so.

| stage | prompt tokens | output tokens |
|---|---|---|
| p2.jdparse | 1,834 | 1,130 |
| p2.evidence | 2,885 | 632 |
| p2.judgment | 6,106 | 1,041 |

The baseline arm matched Ollama's own log for the batch of 2026-12-03 (21–23
tok/s generation, 350–400 tok/s prefill), so the harness measures what a batch
sees.

## Results

One pass per arm, all in one session, laptop otherwise idle, platform profile
`performance`. Wall is the three calls added up. Generation is weighted by
output tokens. "Same output" means all three replies are byte-identical to the
baseline's.

| arm | generation tok/s | prefill s | wall s | same output |
|---|---|---|---|---|
| baseline (8 threads) | 22.9 | 27.1 | 149.8 | |
| `-t 7` | 24.1 | 27.0 | 143.5 | yes |
| `-t 6` | 25.3 | 26.9 | 138.0 | yes |
| `-t 5` | 26.3 | 27.0 | 134.1 | yes |
| `-t 4` | 26.5 | 26.9 | 133.0 | yes |
| `-t 3` | 25.5 | 26.9 | 137.2 | yes |
| `-b 2048 -ub 2048` | 23.2 | 13.3 | 130.4 | no |
| `--fit-target 256` | 24.2 | 25.8 | 136.9 | no |
| `--no-mmap` | 23.2 | 25.1 | 146.4 | yes |
| `--spec-type ngram-simple` | 19.2 | 26.9 | 173.6 | no |
| ngram-simple, n=3 m=16 | 21.2 | 26.9 | 160.5 | no |
| `-t 6`, ub 2048, fit target 256 | 26.0 | 12.9 | 118.8 | no |

Threads: generation reads the CPU experts from RAM and is bound by memory
bandwidth. Four threads use all of it, and every thread past that only
contends for it. Three is too few. The thread count does not change the output.

Batch size: during prefill llama.cpp copies the CPU layers' expert weights to
the GPU and runs them there. A 2048-token ubatch makes a quarter as many
copies, which most likely explains the doubled prefill speed. Generation is
unchanged. The output changes at rounding level, because the GPU sums in a
different order.

Fit target: lowering the free-VRAM margin from 1024 to 256 MiB fits about two
more layers of experts on the card, for 5%. Ollama has no option for it, so it
is not used.

N-gram speculative decoding is slower in both forms. 15% and 26% of drafted
tokens were accepted. Most likely, checking a draft batch touches more of the
CPU experts than one token does, and that costs more than the accepted tokens
save.

## What shipped

```
PARAMETER num_thread 4
PARAMETER num_batch 2048
```

Ollama passes `num_thread` to `llama-server` as `-t` and `num_batch` as
`-b` and `-ub`, checked in its process list. Measured together in the second
session, two passes over the same offer: 121.5 s per offer against 155.1 s for
8 threads and batch 512.

`gate judge score` with `SNIPE_GATE_COLD=1`, old build then new in one session,
on a copy of the home:

| | old | new |
|---|---|---|
| judge blend | 0.824 | 0.818 |
| judge alone | 0.730 | 0.724 |
| blend w/l against cosine | 8/2 | 10/0 |
| gate time | 606 s | 516 s |

The blend moved 0.006, inside the gate's 0.03 noise (`PIPELINE-REVIEW.md`).
Six of 12 postings scored the same; four went up and two went down. Judge
blends recorded before 2026-12-04 came from the old build and an older cv.md
and are not comparable with these.

The second session checked Phase 2 too, through the proxy described under
[Other models](#other-models), with batch 512 against the shipped 2048:

| | batch 2048 | batch 512 |
|---|---|---|
| `labels`, Phase 2 score, pairs of 83 | 61 | 61.5 |
| `goldset grade`, cited a ticked line, an unticked one, false gaps | 39, 24, 0 | 39, 24, 0 |
| `judge`, blend and judge alone | 0.811, 0.713 | 0.813, 0.702 |

The batch size leaves Phase 2 where it was. The rounding change alone moved
cv_match on 7 of the 18 offers and its pair count from 38 to 53, so cv_match
pair counts on this gate are noise.

## Thermals, power profiles and two offers at once

Same harness and offer, two passes per arm (about four minutes under load),
sampled every 2 s, the first minute of each arm left out. CPU is k10temp Tctl,
package power is the APU's `power1_input`, fan is the CPU fan.

| arm | s per offer | CPU °C, median | package W | CPU fan rpm | GPU °C |
|---|---|---|---|---|---|
| 8 threads, batch 512, `performance` (before 2026-12-04) | 155.1 | 94.0 | 34.7 | 5100 | 58 |
| 4 threads, batch 2048, `performance` (shipped) | 121.5 | 95.2 | 35.7 | 5200 | 59 |
| the same under `balanced` | 128.5 | 93.2 | 32.1 | 3500 | 67 |
| two offers at once (`-np 2`), 4 threads | 112.7 | 95.2 | 43.7 | 5200 | 58 |
| two offers at once, 6 threads | 111.3 | 95.2 | 47.3 | 5200 | 59 |

Four threads do not cool the CPU: it sits at 95°C either way. Most likely
boost raises the clock of the busy cores until they reach the same limit;
clocks were not logged.

`balanced` costs 6% and takes 2°C off the CPU. The bigger change is its fan
curve: the CPU fan drops from 5200 to 3500 rpm and the GPU runs 8°C warmer. It
pays only when the noise matters more than the time. `quiet` could not be
measured: `tuned` (profile `throughput-performance`) and `asusd` switched the
platform profile back to `performance` within a second of `asusctl profile set
Quiet`.

Two offers at once give 8% more throughput on 4 threads and 9% on 6. Most
likely two sequences pick mostly different experts, so the RAM traffic nearly
doubles. It would
need `OLLAMA_NUM_PARALLEL=2`, an Ollama restart and `--parallel-eval 2`, and it
changes the output, so it is not adopted.

A repeat of the shipped arm took 121.0 s per offer, so the harness repeats
within 0.5%.

## Other models

The candidates came from a web search for open models of this class released
up to December 2026. Two were downloaded from Hugging Face as unsloth GGUFs
into `~/models-exp`:

- Qwen3.6-35B-A3B, UD-Q4_K_M, 22.1 GB, 3B active
- Gemma 4 26B-A4B-it, UD-Q4_K_M, 16.9 GB, 3.8B active

Ollama 0.31.1's bundled llama.cpp (built 2026-06-29) loads both.

### Speed

The harness, offer 671, one pass, 4 threads, batch 2048, the GPU split left to
`--fit`:

| model | s per offer | generation tok/s | prefill tok/s |
|---|---|---|---|
| Qwen3 30B-A3B 2507 Q4_K_M (current) | 121.5 | 23.2 to 26.3 | 681 to 911 |
| Qwen3.6-35B-A3B UD-Q4_K_M | 112.6 | 30.0 to 30.9 | 486 to 716 |
| Gemma 4 26B-A4B UD-Q4_K_M | 137.0 | 23.2 to 24.3 | 681 to 945 |

Over the 18 offers below Qwen3.6 wrote 15% more tokens than Qwen3, so its
Phase 2 took the same time: 101 s per offer against 102 s. Gemma 4 took 108 s.

### Quality

Every `snipe-eval` call went to Ollama's bundled `llama-server` running the
candidate, through a small proxy that answers Ollama's `/api/chat` and passes
the embedder's calls on to Ollama. Every call was cold, with no prompt cache,
so a rerun gives the same answer: the judge gate repeated to the third
decimal. In copies of the home:

- `labels`: a fresh Phase 2 on the 18 rated offers, `snipe run --only-id <id>
  --skip-phase1 --skip-phase3 --p1-threshold 0`.
- `judge score` on the 2026-11-09 sheet, in an untouched copy. The gate embeds
  the home's reports as its spike background, so a home with re-run reports
  gives a different number.
- `goldset grade` on `evidence-goldset.md` remapped with `gate goldset sheet
  <home> 0 <sheet> --remap`. The sheet was cut against 58 cv.md atoms and
  cv.md now has 49, so the gate refuses the original. The remap kept ticks on
  80 requirements and dropped 24 whose line was rewritten or no longer ranks.
  It can rank models against each other, and gives no absolute number.

| | Qwen3 (current) | Qwen3.6 | Gemma 4 |
|---|---|---|---|
| `labels`, Phase 2 score, pairs of 83 | 61 (73.5%) | 59 (71.1%) | 55.5 (66.9%) |
| `labels`, rho and MAE | 0.413, 0.66 | 0.373, 0.52 | 0.301, 0.61 |
| `labels`, cv_match pairs | 38 | 45 | 30.5 |
| `goldset grade`, cited a ticked line, an unticked one | 39, 24 | 36, 20 | 37, 20 |
| `goldset grade`, false gaps; blank graded Gap | 0; 6 of 25 | 7; 14 of 25 | 6; 12 of 25 |
| `judge`, blend (cosine + 0.10 × grade) | 0.811 | 0.831 | 0.865 |
| `judge`, judge alone | 0.713 | 0.803 | 0.853 |

Paired over the 12 judge postings, bootstrap 95%, Gemma 4 against Qwen3: blend
+0.054 [+0.016, +0.093] and judge alone +0.140 [+0.085, +0.207], better on 11
postings and worse on 1. Qwen3.6 against Qwen3: judge alone +0.090 [+0.025,
+0.165], blend +0.020 [-0.024, +0.063]. A larger blend weight changes nothing:
from 0.10 to 0.50 each model's blend stays where it is, because one grade step
already outweighs any cosine gap.

Neither newer model beats Qwen3 on Phase 2. Qwen3.6 is 2 pairs behind, which
the 18 ratings cannot tell apart from a tie (bootstrap over offers, 95% [-13,
+3] points). Gemma 4 is behind on every Phase 2 field. On evidence both cite
fewer unticked lines than Qwen3 and grade more requirements Gap, including 6
or 7 that carry a tick, where Qwen3 had none.

### Gemma 4 through Ollama

Imported with nothing but `FROM <gguf>`, Ollama 0.31.1 loads Gemma 4 and lists
it as able to think. snipe sent no `think` field then, and every judge call came
back without JSON after 85 s. The same request with `think: false` returns
the JSON. ollama/ollama#14645 reports the same clash between `format` and
thinking for Qwen3.5. The judge gate through Ollama, cold, then gave blend 0.867
and judge alone 0.855, the same as through the proxy, at about 34 s a posting
including the model load.

## Follow-ups

1. Gemma 4 as the Phase 3 judge: shipped. `prompts/Modelfile.snipe-judge`
   imports the GGUF the gates ran on, `phase3/judge.go` calls `snipe-judge`
   with `think: false`, and `snipe run` checks for the model before the first
   offer. The p3.select cache key now carries the judge's name, so selections
   made by the old judge are redone. Rebuilding from the Modelfile gives the
   same blob as the gated import (`sha256-dfd98d27…`) with Ollama's `gemma4`
   renderer and parser.

   Because the judge decides which bullets reach the page, `gate tailor` ran
   cold on 16 offers from `batch/cache/e3-sample.txt` (004 to 088) with each
   judge, and `gate ats` graded both sets of pages. gemma3:4b is the gate's
   usual grader but shares a family with the new judge, so granite3.3:8b
   graded them too.

   | | old judge (Qwen3) | new judge (Gemma 4) |
   |---|---|---|
   | pages that differ | | 16 of 16, 13.6 lines each |
   | one page, lines | 16 of 16, 51.9 | 16 of 16, 52.0 |
   | experience entries with one bullet (`exp_starved`) | 1.125 | 1.312 |
   | front_load, keep_rate | 0.220, 0.958 | 0.228, 0.954 |
   | must-have evidence, gemma3:4b | 0.841 | 0.854 (4 better, 2 worse) |
   | must-have evidence, granite3.3:8b | 0.572 | 0.610 (5 better, 4 worse) |
   | preferred evidence, gemma3:4b and granite3.3:8b | 0.786, 0.738 | 0.786, 0.667 |
   | time, 16 offers | 719 s | 583 s |

   Both graders put must-have evidence slightly up, inside their noise, and the
   page keeps its shape apart from three pages (004, 021, 085) that leave one
   more job with a single bullet. granite fails to quote the CV on 45 of its
   answers, so its numbers are the weaker of the two. A model ticked the judge
   sheet, not the user.

   With both models built, Ollama unloads `snipe-eval` when `snipe-judge`
   loads (checked with `ollama ps`), so a batch swaps models once between
   Phase 2 and Phase 3 rather than holding 35 GB in 30.
2. Thinking on for the Phase 2 judgment, with Qwen3.6: not adopted. The
   proxy turned `enable_thinking` on for the judgment call only, with the
   schema set and a reasoning budget of 4,096 tokens, and Phase 2 ran on the
   18 rated offers. All 18 judgment calls stopped normally with valid JSON, at
   a median 149 s against about 60 s, so Phase 2 took 204 s an offer against
   101. `labels` went the wrong way:

   | | Qwen3.6 | Qwen3.6, thinking |
   |---|---|---|
   | Phase 2 score, pairs of 83 | 59 | 53 |
   | cv_blended | 59 | 50 |
   | cv_match | 45 | 37.5 |

   Paired by offer, the score lost 7.2 points, 95% CI [−23.5, 0.0]. The arm
   ran with a 16k context against 12k, which moves the CPU/GPU split, and
   stage 1 already wrote different output (1,074 tokens against 1,010 on the
   first offer), so rounding noise is in the difference too. Nothing in it
   points to a gain. Qwen recommends sampling at temperature 0.6 with thinking
   on; that was not tried, because every run would then differ.
3. Qwen3.6 with its multi-token prediction head (`--spec-type draft-mtp
   --spec-draft-n-max 2`), measured on unsloth's MTP build, UD-IQ4_XS, 18.2
   GB, on the judgment call: 70% of drafts accepted (737 of 1048), generation
   20.6 to 21.5 tok/s (+4%), output still valid JSON. That file runs slower
   than the UD-Q4_K_M without MTP (about 30 tok/s), so MTP is not worth it
   here. Reports of 1.28 times on an RTX 3060 Laptop did not hold with the
   schema on this machine.
4. Fit target 256 through `LLAMA_ARG_FIT_TARGET`. Ollama 0.31.1 passes it on
   to `llama-server`: measured with a second `ollama serve` run as the user
   (port 11500, its own model store holding a btrfs reflink of the blob), the
   live Modelfile, and the three dumped calls. VRAM went from 4861 to 5559
   MiB, leaving about 270 MiB free, and generation rose 3.5% (26.6 to 27.6,
   26.0 to 26.9, 23.8 to 24.6 tok/s). The output changes at rounding level.
   Shipping it means `Environment="LLAMA_ARG_FIT_TARGET=256"` in
   `ollama.service` and a restart, which needs sudo.
5. Phase 2 against the ratings: no regression. Through Ollama, as shipped, a
   fresh Phase 2 on the 18 rated offers orders 69 of 83 pairs (rho 0.584),
   against 68 on 2026-11-14 (`PIPELINE-REVIEW.md`). The 61 came from the
   proxy, and item 8 has the cause: the proxy kept the schema's key order,
   where Ollama sorts it. The two caps added on 2026-12-03 (mid-level titles and
   3+ years, and `max_office_days: 3`) change none of the 18 scores:
   re-scoring the saved stage outputs with either cap or both turned off gave
   69 each time, with no model calls. The model comparisons on `labels` above
   ran through the proxy, so they compare models on the proxy only.
6. Qwen3.6 through Ollama, the way Phase 2 would run it: not adopted.
   Ollama's library build of Qwen3.6 uses the `qwen3.5` renderer and parser,
   which ignore `format` even with `think: false`. The test import had no
   renderer, so Ollama ran it with the GGUF's own chat template (it also
   overrode the ChatML TEMPLATE the import carried), and every call sent
   `think: false`, which reaches that template as `enable_thinking`. On the
   18 rated offers:

   | | Qwen3 (`snipe-eval`) | Qwen3.6 |
   |---|---|---|
   | Phase 2 score, pairs of 76 on 17 offers | 63 | 51.5 |
   | `goldset grade`, cited a ticked line, an unticked one | 41, 21 | 30, 25 |
   | `goldset grade`, false gaps; blank graded Gap | 1; 8 of 25 | 8; 16 of 25 |
   | generation tok/s, median per stage | 25.3 to 28.8 | 32.4 to 33.3 |
   | s per call, median, stages 1, 2 and 3 | 41.7, 20.0, 46.9 | 44.0, 23.7, 50.0 |

   Paired by offer, the score lost 15.1 points, 95% CI [−43.8, +3.7].
   Qwen3.6 generates 15 to 28% faster but writes 10 to 26% more tokens, so
   every stage took longer. On offer 43 its stage 1 ran to the 1,800-token
   cap twice without closing the JSON, so offer 43 is left out of the pairs;
   with the stored July eval in its place the score orders 58.5 of 83. That
   failure also exposed a state-file bug, fixed in the same change (see
   `CHANGELOG.md`).
7. The same Qwen3 at a lower quant, unsloth's UD-Q3_K_XL (13.8 GB against
   18.6 GB): not adopted. It was imported as `snipe-eval-q3` with
   snipe-eval's Modelfile body, so Ollama ran it with the same parameters
   and windows, and each file with its own GGUF chat template. On the 18
   rated offers:

   | | Q4_K_M (`snipe-eval`) | UD-Q3_K_XL |
   |---|---|---|
   | Phase 2 score, pairs of 83 | 69 | 68.5 |
   | cv_blended, cv_coverage, cv_match, pairs of 83 | 66, 53, 52 | 69, 73, 67.5 |
   | `goldset grade`, cited a ticked line, an unticked one | 41, 21 | 42, 18 |
   | `goldset grade`, false gaps; blank graded Gap | 1; 8 of 25 | 3; 8 of 25 |
   | generation tok/s, median per stage | 25.3 to 28.8 | 26.8 to 30.9 |

   The score is a tie, −0.6 points, 95% CI [−14.3, +9.5]. Coverage orders
   20 more pairs, +24.1 points [+4.3, +50.6], and coverage is the field that
   rounding does not move: 47.5 against 48 pairs between batch 512 and 2048
   on the proxy, where cv_match moved by 15. The score does not carry that
   gain. Q3 also writes about a third more tokens at stage 2 (median 645
   against 488), so Phase 2 took 111 s an offer against 116 (2000 and 2087 s
   for the 18).

   Threads, with the bench harness on offer 671's three calls, one pass each
   in the same session:

   | | s per offer | generation tok/s | prefill tok/s |
   |---|---|---|---|
   | Q4_K_M, 4 threads (shipped) | 119.8 | 24.0 to 26.6 | 688 to 916 |
   | UD-Q3_K_XL, 4 threads | 107.2 | 25.5 to 28.2 | 844 to 1091 |
   | UD-Q3_K_XL, 6 threads | 104.1 | 26.3 to 29.3 | 852 to 1090 |
   | UD-Q3_K_XL, 8 threads | 116.1 | 23.4 to 25.8 | 836 to 1075 |

   Q3 is fastest at 6 threads, where Q4 is fastest at 4, and there it
   generates 10% faster than the shipped setup. That 10% and a coverage gain
   the score does not show are the whole case for a lower-bit quant, which
   is not enough to switch on 18 ratings.
8. JSON key order: alphabetical, the order Ollama already uses, kept and now
   written into the code. For any model on its llama-server chat path, Ollama
   sorts a `format` schema's properties before the model sees them.
   `llamaServerChatResponseFormat` in `llm/llama_server.go` decodes the schema
   into a Go map and encodes it again, and Go writes map keys in sorted order;
   `/api/generate` passes the schema through and keeps the order. A model
   takes the chat path when the server log says `selected=gguf_chat_template`
   for it. `snipe-eval` and `snipe-screen` do, and so does a plain GGUF import
   even when its Modelfile carries a TEMPLATE, because Ollama prefers a GGUF
   template that can do more (thinking, tools). `snipe-judge` goes through the
   `gemma4` renderer and keeps the order sent. The function is the same in
   v0.40.21, the latest release on 2026-12-04. It is reported upstream as
   ollama/ollama#18717, with a fix in #18721; neither had landed by then.
   [OLLAMA-SCHEMA-ORDER-BUG.md](../OLLAMA-SCHEMA-ORDER-BUG.md) has the repro,
   what to add to the issue, and what to change in snipe before upgrading
   to a release with the fix.

   So Phase 2 has always generated its fields alphabetically: stage 1 writes
   a requirement's `quote` before its `text`, stage 2 its `note` before its
   `pick`, and stage 3 `archetype`, `cv_match` and `final_decision` before
   `hard_stops` and `notes`. The proxy sent the schema's own order, and that
   is the whole of the gap in item 5. With the keys sorted the way Ollama
   sorts them, the proxy orders 70 pairs of 83 where it ordered 61. Ollama
   orders 69, and on offers 34 and 38 the two runs agree field for field.

   Each stage was then re-run from the sorted arm's checkpoints with its old
   order back:

   | pairs of 76, 17 offers | score | cv_blended | cv_coverage | cv_match |
   |---|---|---|---|---|
   | all three stages alphabetical | 63 | 65 | 61.5 | 52.5 |
   | stage 3 in its old order | 61.5 | 64.5 | 61.5 | 52.5 |
   | stage 3 alphabetical with `notes` first | 61.5 | 62.5 | 61.5 | 50.5 |
   | stage 2 in its old order, stage 3 re-run | 58 | 55 | 42.5 | 45.5 |
   | all three in the old order | 55 | 53 | 42.5 | 34.5 |

   Offer 53 is left out: in the sorted arm its stage 2 ran to the
   1,800-token cap, which none of 725 live Phase 2 calls has done. Paired by
   offer, the alphabetical order gains 10.5 points on the score, 95% CI
   [0.0, +28.9], and 25.0 on coverage [+1.4, +48.6]. Stage 2 carries it:
   with its old order back, coverage falls to exactly the all-old figure,
   −25.0 [−50.0, −6.2]. Writing the note first makes the grader commit. Of
   146 graded requirements it gave 19 Gap and 61 Strong, against 8 and 49
   when it picked first, which left 89 in the middle grade, Transferable. Its
   notes ran longer too, a median of 9 words against 6. The gold sheet shows
   the cost: through the proxy, sorted keys cited 4 fewer unticked lines and
   graded 6 ticked requirements Gap (37, 20, 6 against 39, 24, 0). Stage 3's
   order is worth about 1.5 pairs either way, and putting `notes` first did
   not help.

   Phase 2 now declares its three schemas alphabetically, and
   `TestSchemasListPropertiesAlphabetically` keeps them so. Through Ollama
   nothing changes. A backend that keeps the order sent, or an Ollama release
   that stops sorting, now gets the measured order rather than the old one.
   Phase 1's schema and the snipe-eval calls outside Phase 2 (ledger,
   suggest, adapt) are sorted the same way and were not measured.
