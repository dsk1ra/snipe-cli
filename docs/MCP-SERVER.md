# MCP server: next step

Planning document, written 2026-11-25. Nothing here is built.

## Purpose

Let Claude Code or Codex query the local pipeline from a chat: what to apply to
today, why an offer scored what it did, which follow-ups are due.

An agent working inside the checkout can already read these files. The server
gives a client started anywhere a fixed set of operations without handing it the
files.

## Tools

Build `list_offers` and `get_report` first.

| tool | does | access | code to reuse |
|---|---|---|---|
| `list_offers` | offers with company, role, score, phase status and applied mark, with filters | read | `state.Load`, `Cache.Eval`, `state.LoadMarks` |
| `get_report` | requirements, evidence and gaps for one offer | read | `Cache.ReportFile` |
| `followups_due` | applications that need a follow-up | read | `tracker.LoadApplications`, `LoadFollowups`, `LoadCadence`, `DueList` |
| `pipeline_status` | running, queued, paused and failed offers | read | `state.Active`, `Queue`, `Interrupted`, `Lifetime` |
| `add_job` | queue a pasted job description without starting a run | write | `enqueueJD` and `appendQueue` in `internal/tui/actions.go` |
| `mark_applied` | set or clear the applied mark and the tracker status | write | `markApplied` and `syncTracker` in `internal/tui/queue.go` |

A `start_run` tool can follow if it is needed. A run takes minutes per offer, so
it would start `snipe run` detached and return at once.

## API access

Local use needs no API key and no HTTP server. The client starts the binary,
talks to it over stdio and uses its own model login. The pipeline keeps calling
local Ollama.

- Add a `snipe mcp` subcommand using the official Go SDK,
  `github.com/modelcontextprotocol/go-sdk`. `go.mod` has no MCP dependency yet.
- Register it with Claude Code:

  ```bash
  claude mcp add snipe -- /path/to/checkout/snipe mcp
  ```

- Register it with Codex in `~/.codex/config.toml`:

  ```toml
  [mcp_servers.snipe]
  command = "/path/to/checkout/snipe"
  args = ["mcp"]
  ```

Remote access from a phone or the web would need HTTP transport, authentication
and a tunnel to this machine. It is not planned. The job-board APIs (Reed,
Adzuna) belong to scanning and are separate work.

## Constraints in the current code

- **Data root.** `layout()` finds the checkout from the binary's folder when that
  folder holds `prompts/`, and otherwise uses the working directory, which the
  client chooses. Register the binary inside the checkout, or set `SNIPE_HOME`.
- **Stdout.** The protocol owns it, and `cmdAdd`, `cmdRun` and the phases print
  there. The server must not call them in process.
- **Shared writes.** Adding a job exists twice, in `cmdAdd` and `enqueueJD`. Move
  one copy to a shared package instead of writing a third. The applied-mark logic
  needs the same move out of `internal/tui`.
- **Offer ids.** `NextOfferID` and `AppendOffer` take no lock, so two concurrent
  `add_job` calls could claim one id. Serialise them in the server. A race with
  the TUI would still be possible.
- **Retries.** The TUI's applied mark is a toggle. `mark_applied` must take the
  wanted state, so a repeated call does not undo the first.

## Security

- **Privacy.** Tool results go to the client's cloud model, so the README's
  promise that nothing leaves the machine holds only without the server. Make it
  opt-in and say this in the README. Never return the contact header of `cv.md`
  or `config/profile.yml`.
- **Prompt injection.** Job descriptions and reports carry untrusted text into an
  agent that has tools. Register only read tools by default, put write tools
  behind `--allow-write`, and accept offer ids, never file paths.

## Done when

- `list_offers` and `get_report` work from Claude Code and from Codex.
- A test shows that no write tool is listed without `--allow-write`.
- A short threat model covers a job description that tries to instruct the agent.
