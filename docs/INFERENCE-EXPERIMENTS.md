# Inference thermals and speed — postponed experiments

Planning document, not results. Written 2026-11-18, postponed the same day.
Nothing here is run.

## Why

During a batch the CPU sits at 93–95°C (k10temp) while the GPU moves between
50 and 75°C. `ollama ps` during Phase 2 shows the reason:

```
snipe-eval:latest   19 GB   75%/25% CPU/GPU   8192
```

`snipe-eval` is Qwen3 30B-A3B Q4_K_M. The RTX 3060 Laptop has 6 GB, so Ollama
puts about a quarter of the layers on the GPU and runs the rest on the 6800H.
Every token waits on the CPU layers; `nvidia-smi` read 21% utilisation at 47 W
in the middle of a run. `snipe-screen` and `snipe-cv` fit on the card, which is
when the GPU gets hot.

95°C is the 6800H's Tjmax. Precision Boost climbs until it hits a limit, and in
this chassis temperature is the first one, so 95°C under sustained load is the
designed ceiling and not a fault. The platform profile was `performance` at the
time, which lets it climb furthest.

Baseline to beat, from `prompts/Modelfile.snipe-eval`: ~24 tok/s generation,
~430 tok/s prefill.

| # | experiment | cost | decided by |
|---|---|---|---|
| 1 | `balanced` platform profile | minutes | eval tok/s and k10temp |
| 2 | MoE expert offload | an evening if Ollama exposes it, a client change if not | eval tok/s and GPU utilisation |
| 3 | smaller eval model fully on GPU | a judge re-gate | the judge gate, not speed |

Run them in this order. 1 is nearly free, 2 could change the baseline that 1 is
measured against, and 3 is only worth it if 2 fails.

## Measuring

Same prompt every time, model warm (run it once and throw the numbers away):

```bash
ollama run snipe-eval --verbose < prompt.txt   # prints "prompt eval rate" and "eval rate"
cat /sys/class/hwmon/hwmon7/temp1_input        # k10temp, millidegrees; hwmon index can move after a reboot
nvidia-smi --query-gpu=temperature.gpu,utilization.gpu,power.draw --format=csv -l 2
ollama ps                                      # the CPU/GPU split
```

Use a real Phase 2 prompt so prefill length matches a batch. Take three runs
per arm.

## 1. Balanced profile

```bash
echo balanced | sudo tee /sys/firmware/acpi/platform_profile   # or asusctl / tuned-adm
```

Choices are `quiet balanced performance`. MoE inference on the CPU is mostly
bound by RAM bandwidth, so lower clocks should cost little generation speed.
Prefill is compute-bound and will lose more. Keep `balanced` for batches if
generation stays within about 5% of `performance`; prefill is a smaller share of
Phase 2 wall clock.

`ryzenadj --tctl-temp=85` is the finer knob, but it is not installed and the
platform profile may be enough.

## 2. MoE expert offload

llama.cpp can keep attention, norms and the KV cache on the GPU and push only
the expert FFN weights to the CPU (`--n-cpu-moe N`, or
`-ot ".ffn_.*_exps.=CPU"`). With 3.3B active parameters per token, that tends
to beat a plain layer split on a 6 GB card, and the GPU would stop idling.

First check whether Ollama 0.31.1 exposes this. If it does, it is a Modelfile
or server-env change and a benchmark. If it does not, `snipe-eval` would move to
`llama-server`, and snipe talks to Ollama's `/api/chat` (7 call sites) and
`/api/embed` (4), so that becomes a client change. Only start that if the
benchmark shows a large gain.

`batch/CLAUDE.md` says not to force `num_gpu` on this model. That still holds;
this is a different split, not more layers.

## 3. Smaller eval model

Any eval model under ~5 GB runs fully on the GPU and ends the problem. It also
changes Phase 2 output, so it needs the judge gate re-run against the current
baselines before anything ships. Speed and temperature do not justify it alone.
