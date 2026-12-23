# agentdash

A terminal dashboard for keeping an eye on AI agents in a 40–50 column split. See remaining quota, spot permission requests and follow local tool activity without leaving the terminal.

```text
AGENTDASH   5h left/reset weekly/reset
Gemini       41% 3h56m     84% 6d16h
Claude/GPT  100% —        100% —
Codex 32s    72% 1h42m     63% 3d08h
Local 5h tokens   ~1240000
─ SESSIONS  2
WAITING    6s codex api 8c233e
RUNNING   12s agy web c620db
─ ACTIVITY
19:04:12 codex WAITING
19:04:06 agy Shell command
q quit  v all  b bell  d ack  r refresh
```

Illustrative output. Early development. No hosted service or dashboard account required.

## Build from source

Use Go 1.26 or newer. From the repository root in Git Bash on Windows or Bash on macOS and Linux, run the following. This puts the native binary in your user bin directory and updates PATH for this shell.

```bash
go mod tidy
go test ./...
mkdir -p "$HOME/.local/bin"
GOBIN="$(cd "$HOME/.local/bin" && pwd)" CGO_ENABLED=0 go install ./cmd/agentdash
export PATH="$HOME/.local/bin:$PATH"
agentdash doctor
agentdash --once
agentdash
```

On Git Bash, if Go requires a Windows absolute path, use `GOBIN="$(cygpath -w "$HOME/.local/bin")" CGO_ENABLED=0 go install ./cmd/agentdash`. For persistent use, add the export to your shell startup file. Restart agent processes after changing PATH. For terminal input problems under MinTTY try Git Bash inside Windows Terminal.

## Use

Meters work independently of hooks. [Connect the activity feed](docs/hooks.md) to see events. Each viewer starts at the current end of the spool. Start the dashboard before generating activity.

- `agentdash --verbose` includes reads, model invocations and tool completions. Toggle with **v**. All events update session state.
- `agentdash --bell` rings on entry to waiting or error. Toggle with **b** and acknowledge the newest alert with **d**.
- **r** requests a refresh. **q** exits. Polls run independently about every 50 seconds with a 20-second timeout.
- `agentdash --once` prints plain meters and returns nonzero on incomplete polls. `agentdash doctor` shows local paths. Redact these before sharing.
- `agentdash --clear` truncates the shared local spool for all viewers and exits. Open viewers keep their in-memory state.

## Reading the display

Antigravity uses the signed-in `agy usage --json` command. Percentages indicate remaining quota. Reset times are countdowns. A dash means unavailable. Codex uses the newest recognized local rate-limit snapshot from recently modified rollout files. Its age is shown beside the label. OLD means the snapshot is at least ten minutes old or a reset has passed. Remote activity may be missing. Low headroom (20% or less) is highlighted.

Local tokens approximate the last five hours using per-event totals, skipping repeats of a cumulative count within a file. Forks, missing records and copied rollouts can distort the estimate. This number does not predict a subscription cap. The reader checks file metadata under `$CODEX_HOME/sessions` (default `~/.codex/sessions`) and incrementally reads recently modified rollouts.

Unanswered tools become quiet after five minutes of silence and disappear after fifteen. Other sessions idle after 90 seconds and expire after ten minutes. Stop briefly highlights completion. Alerts stay until acknowledged or superseded. A silent session may still be working.

## Local data

The viewer keeps 300 recent events in memory. The emitter writes a shared JSONL file under the OS user cache directory in `agentdash/events.jsonl`. It rolls over at approximately 5 MiB. Closing the viewer leaves the file in place. Hooks continue writing until removed.

Events include timestamps, session and tool identifiers, folder basenames, optional node and model labels, and event summaries. Treat these as private. Prompt bodies, command arguments, tool results and raw errors are omitted. No OAuth credentials, cost estimates, database or cross-machine transport are needed.

## Development

Run `go test ./...` and `go vet ./...`. Keep fixtures synthetic. The meter source interface also accommodates future snapshot files or network polling. Claude Code, OpenRouter, local runtimes and gateways are future possibilities. No additional provider credentials are used today.

## License

Licensed under the [MIT License](LICENSE).
