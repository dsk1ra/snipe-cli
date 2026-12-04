# Inference speed and thermals for snipe-eval

Written 2026-11-18 as a plan and postponed. Experiment 2 was measured on
2026-12-04, and its two winners now ship in `prompts/Modelfile.snipe-eval`.
Experiments 1 and 3 have not been run.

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
| 1 | `balanced` platform profile | not run |
| 2 | MoE expert offload, and the other llama.cpp knobs | measured 2026-12-04, two settings shipped |
| 3 | smaller eval model fully on GPU | not needed for now |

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
`-b` and `-ub`, checked in its process list. The pair was not benchmarked
together. The nearest arm, 6 threads with both other changes, took 119 s
against 150 s.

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

## Still open

1. Balanced profile. MoE generation on the CPU is bound by RAM bandwidth, so
   lower clocks should cost little generation speed; prefill is now about 10%
   of Phase 2 time. Keep `balanced` for batches if generation stays within about 5% of
   `performance`.

   ```bash
   echo balanced | sudo tee /sys/firmware/acpi/platform_profile
   cat /sys/class/hwmon/hwmon7/temp1_input   # k10temp, millidegrees; the hwmon index can move after a reboot
   ```

   Four threads instead of eight may already have lowered the temperature. It
   has not been measured.

2. Smaller eval model. Any eval model under about 5 GB runs fully on the GPU.
   It changes Phase 2 output, so it needs the judge gate re-run against the
   current baselines before anything ships. Speed alone does not justify it.
