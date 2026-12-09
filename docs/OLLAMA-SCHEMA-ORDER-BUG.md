# Reporting Ollama's schema key-order bug

Status on 2026-12-04: already reported upstream as
[ollama/ollama#18717](https://github.com/ollama/ollama/issues/18717), open since
2026-09-30, with a fix in [#18721](https://github.com/ollama/ollama/pull/18721),
open with no review decision and untouched since 2026-10-04. v0.40.21, the
latest release, still has the bug. Don't file a new issue. Add what snipe found to #18717.

## The bug

On its llama-server chat path, Ollama decodes a `format` JSON schema into a Go
map and encodes it again (`llamaServerChatResponseFormat` in
`llm/llama_server.go`). Go writes map keys in sorted order, so the model
generates the properties alphabetically, whatever order the schema lists.
`/api/generate` and models with a renderer keep the order. #8002 fixed the same
loss of order on the older path in December 2024.

A model is on that path when the server log says `template selection ...
selected=gguf_chat_template` for it. Plain library models get there on a
default server: `qwen3:30b-a3b-instruct-2507-q4_K_M` does, because its GGUF
template supports thinking and the Go template Ollama ships with it does not,
and Ollama prefers whichever template can do more. In snipe, `snipe-eval` and
`snipe-screen` are on the path. `snipe-judge` goes through the `gemma4`
renderer and is not.

Phase 2 now declares its schemas alphabetically, so the order measured in
[follow-up 8 of INFERENCE-EXPERIMENTS.md](ledgers/INFERENCE-EXPERIMENTS.md#follow-ups)
holds on any Ollama version. The other callers on the path are listed under
[After the fix ships](#after-the-fix-ships).

## 1. Check that it still happens

```bash
ollama -v

# The schema lists zeta_colour before alpha_animal.
F='"format":{"type":"object","properties":{"zeta_colour":{"type":"string"},"alpha_animal":{"type":"string"}},"required":["zeta_colour","alpha_animal"]}'
M='"model":"qwen3:30b-a3b-instruct-2507-q4_K_M","stream":false,"keep_alive":0,"options":{"temperature":0,"num_predict":60}'

curl -s localhost:11434/api/chat -d '{'"$M"',"messages":[
  {"role":"system","content":"Reply with a JSON object only."},
  {"role":"user","content":"Give a colour and an animal."}],'"$F"'}' | jq -r .message.content

curl -s localhost:11434/api/generate -d '{'"$M"',"prompt":"Give a colour and an animal.",'"$F"'}' | jq -r .response

journalctl -u ollama --since '-5 min' | grep 'template selection'
```

On 0.31.1 the chat call returned `{"alpha_animal":"red","zeta_colour":"lion"}`:
the keys sorted, and the colour in the animal field, because the model answers
in the order the question asks. The generate call returned
`{ "zeta_colour": "Crimson", "alpha_animal": "Lion" }`. The log line read
`selected=gguf_chat_template go_template="[completion tools]"
chat_template="[tools thinking completion]"`.

Without the system message the chat call came back empty, which is a separate
quirk. Keep the system message in the repro.

## 2. Check upstream before posting

```bash
gh issue view 18717 -R ollama/ollama --comments
gh pr view 18721 -R ollama/ollama
gh search issues --repo ollama/ollama 'schema property order' --state open
```

- If #18721 has merged, note the first release that has it and go to
  [After the fix ships](#after-the-fix-ships).
- If #18717 was closed without a fix, open a new issue that links #18717,
  #18721 and #8002, and use the comment below as its body.
- Otherwise, comment on #18717.

## 3. Comment on #18717

The issue already has the cause, a repro and the fix. It does not say that
the bug is in the latest release, or that library models reach the path on a
default server. One comment there reports that the models it tried kept the
declared order on a default server because they came with a Go template, and
that holds only while the Go template can do everything the GGUF template
can. Nor does the issue say that the fix changes output for everyone already
on the path. The comment below adds those three points. Change the
version line if you test a newer release.

````markdown
Still present in v0.40.21: `llamaServerChatResponseFormat` decodes the schema
into `map[string]any` as it did in v0.35.0.

Library models reach the native path on a default server too. With
`qwen3:30b-a3b-instruct-2507-q4_K_M` from the library and no `OLLAMA_GO_TEMPLATE`
set, 0.31.1 logs

    template selection ... selected=gguf_chat_template go_template="[completion tools]" chat_template="[tools thinking completion]"

The GGUF template supports thinking and the Go template does not, so
`shouldPreferChatTemplate` picks the GGUF one. With the first post's two
properties (`zeta_colour`, then `alpha_animal`), "Give a colour and an
animal.", temperature 0:

    /api/chat      {"alpha_animal":"red","zeta_colour":"lion"}
    /api/generate  { "zeta_colour": "Crimson", "alpha_animal": "Lion" }

One thing to flag with the fix: it changes generation order, and so output,
for everyone already on this path, including anyone who tuned prompts against
the sorted order without knowing it. In one pipeline here (an evidence-grading
schema on Qwen3 30B-A3B, checked against 18 human ratings) the two orders
differed by about 10 points of pair accuracy, and the sorted order was the
better one. A line in the release notes would let people re-check.
````

Post it from a file with `gh issue comment 18717 -R ollama/ollama --body-file
<file>`, or paste it on the web. For a plain +1, add a thumbs-up reaction to
#18717 and #18721 instead of a comment.

## What to leave out

The comment needs no CV text, posting text, local paths or `batch/` data. The
pair-accuracy figure is fine to share without the offers behind it.

## After the fix ships

Phase 2 keeps its order: its three schemas are declared alphabetically, and
`TestSchemasListPropertiesAlphabetically` keeps them so. These callers are on
the same path and will start generating in their declared order, which has
never run in production:

| caller | model |
|---|---|
| `internal/pipeline/phase1`, the pre-score | `snipe-screen` |
| `internal/pipeline/extract` (`extract.go`, `cvstack.go`) | `snipe-screen` |
| `internal/cv/ledger` (`build.go`, `framings.go`) | `snipe-eval` |
| `internal/cv/suggest` | `snipe-eval` |
| `internal/adapt`, `--writer adapt` | `snipe-eval` |

Before upgrading, either declare their schemas alphabetically too, which
keeps today's behaviour, or upgrade and re-check each of them (`gate labels`
covers the Phase 1 score). The first is the safe default. `snipe-judge` and
the one-field schema in `gate e2` are unaffected.
