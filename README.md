# agentdash

A terminal dashboard for keeping an eye on AI agents in a 40–50 column split. See remaining quota, spot permission requests and follow local tool activity without leaving the terminal.

```text
AGENTDASH
QUOTA · remaining / reset
               5h             Weekly
Gemini         41% / 3h56m  84% / 6d16h
               ████░░░░░░   ████████░░
Claude/GPT     100% / —      100% / —
               ██████████   ██████████
Codex •        72% / 1h42m  63% / 3d08h
               ███████░░░   ██████░░░░
Last seen  • 10m+  •• 1h+  ••• 6h+

LOCAL TOKENS (5h)
Codex        ~1.2M  ~$0.42
Antigravity  ~840.0k  ~$0.18

SESSIONS (2)
WAITING    6s  codex  api  8c233e
RUNNING   12s  agy    web  c620db

ACTIVITY
19:04:12  codex  WAITING
19:04:06  agy    Shell command
q quit  u usage  v all  b bell  d ack  r
```

Illustrative output. Early development. No hosted service or dashboard account required.

## Getting started

Use Go 1.26 or newer. From the repository root in Git Bash on Windows or Bash on macOS and Linux, build and check the local executable. Go may download modules on the first build.

```bash
CGO_ENABLED=0 go build -o agentdash.exe ./cmd/agentdash
./agentdash.exe --once
```

Expect a plain-text quota summary. Unavailable providers can produce poll-failure rows. An incomplete poll exits with status 1. Run `./agentdash.exe` for the interactive dashboard and press **q** to exit. On macOS and Linux you can name the binary `agentdash`.

To install on your Go binary path, run `CGO_ENABLED=0 go install ./cmd/agentdash`. Add the directory reported by `go env GOBIN` to PATH, or the `bin` directory under `go env GOPATH` if GOBIN is empty. For terminal input problems under MinTTY, try Git Bash inside Windows Terminal.

## Use

Meters work independently of hooks. [Connect the activity feed](docs/hooks.md) to see events. Each viewer starts at the current end of the spool. Start the dashboard before generating activity.

- `agentdash --verbose` includes reads, model invocations and tool completions. Toggle with **v**. All events update session state.
- `agentdash --bell` rings on entry to waiting or error. Toggle with **b** and acknowledge the newest alert with **d**.
- **r** requests a refresh. **q** exits. Polls run independently about every 50 seconds with a 20-second timeout.
- **u** switches between sessions and five-hour token usage by model. Use **↑** and **↓** to scroll usage.
- `agentdash --once` prints plain meters and returns nonzero on incomplete polls. `agentdash doctor` shows local paths. Redact these before sharing.
- `agentdash --demo` shows synthetic quota readings with all three freshness tiers. Press **r** to toggle between fresh and stale readings and hover over a provider to inspect its age. Use `--demo --once` for a plain-text preview. Demo mode does not poll providers or read the event spool.
- `agentdash --clear` truncates the shared local spool for all viewers and exits. Open viewers keep their in-memory state.

## Reading the display

Antigravity uses the signed-in `agy usage --json` command. Percentages indicate remaining quota. Reset times are countdowns. A dash means unavailable. Low headroom (20% or less) is highlighted.

Quota freshness uses **Last seen** across providers. The dots mark readings at least 10 minutes (•), 1 hour (••), or 6 hours (•••) old. The key appears when a dot is visible. Hover over a provider name or its dots in a terminal with mouse tracking to see the exact age or `Last seen unavailable` in the footer. Move away or press **Esc** to dismiss it. Gemini and Claude/GPT use the poll observation time. Codex uses the newest recognized local rate-limit snapshot across sessions. Remote activity may be missing.

Local token estimates cover the last five hours. Codex uses token events under `$CODEX_HOME/sessions` (default `~/.codex/sessions`) and attributes them to the observed turn model. Repeated cumulative counts within a file are skipped. Antigravity CLI uses completed model steps in local conversation transcripts and counts cache reads as part of input. The usage view shows input, output, cached input, and reasoning output where the records provide them. Recognized models also display rough API-equivalent USD estimates (`~$X.XX`) using built-in per-token rates that account for cached input; unmapped models show `—`. Forks, missing records, and copied logs can distort the estimates. These totals do not predict subscription caps.

Unanswered tools become quiet after five minutes of silence and disappear after fifteen. Other sessions idle after 90 seconds and expire after ten minutes. Stop briefly highlights completion. Alerts stay until acknowledged or superseded. A silent session may still be working.

Session rows show a local conversation title when available, shortened to fit the pane. Codex titles come from its session name index. Antigravity CLI titles come from its local conversation summaries database and require Python 3 on PATH (`python` on Windows, `python3` on macOS and Linux). When a title is unavailable, the row shows the workspace and the last six characters of the session ID. Titles are displayed in the viewer and stay out of the event spool.

Session rows also show the last observed model and reasoning effort when available. Codex uses turn metadata. Antigravity uses the model reported by hooks and recognizes effort suffixes such as `-medium`.

## Local data

The viewer keeps 300 recent events in memory. The emitter writes a shared JSONL file under the OS user cache directory in `agentdash/events.jsonl`. It rolls over at approximately 5 MiB. Closing the viewer leaves the file in place. Hooks continue writing until removed.

Events include timestamps, session and tool identifiers, folder basenames, optional node and model labels, and event summaries. Treat these as private. Prompt bodies, command arguments, tool results and raw errors are omitted. No OAuth credentials, billing APIs, database or cross-machine transport are needed.

## Verify

From the repository root, run

```bash
go test ./...
go vet ./...
```

## Development

Run `go mod tidy` when changing dependencies and review the module file diff. Dependency boundary exceptions live in `debt.json` and are checked by `internal/schema/dependencies_test.go`. Keep fixtures synthetic. The meter source interface also accommodates future snapshot files or network polling. Claude Code, OpenRouter, local runtimes and gateways are future possibilities. No additional provider credentials are used today.

See the [roadmap](ROADMAP.md) for active scope and planned milestones.

## License

Licensed under the [MIT License](LICENSE).
