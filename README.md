# agentdash

> **Archived (2026-12-31):** This repository is archived and no longer actively maintained. Its daily quota and session-monitoring workflow has been superseded by [OpenCode](https://opencode.ai/) with [opencode-quota](https://github.com/slkiser/opencode-quota).

A terminal dashboard for keeping an eye on AI agents in a 40–50 column split. See remaining quota, spot permission requests and follow local tool activity without leaving the terminal.

![agentdash interactive dashboard](docs/screenshot.png)

<details>
<summary>Plain-text preview (<code>--plain-icons</code>)</summary>

```text
 Overview | Activity (2) | Usage        AGENTDASH v0.8.2
────────────────────────────────────────────────────────
QUOTA · remaining / reset
Provider        5h           Weekly
────────────────────────────────────────────────────────
Google (Antigravity)
  Gemini         41% / 3h56m   84% / 6d16h
                ████░░░░░░   ████████░░
  Claude/GPT    100% / —      100% / —
                ██████████   ██████████
OpenAI (Codex)
  Codex •        72% / 1h42m   63% / 3d08h
                ███████░░░   ██████░░░░
Last seen  • 10m+  •• 1h+  ••• 6h+

LOCAL TOKENS (5h)
Provider     Tokens   Est.
────────────────────────────────────────────────────────
Codex        ~1.2M    ~$0.42 (89% cached)
Antigravity  ~840.0k  ~$0.18 (91% cached)

SESSIONS (2)
Status    Age  Agent  Session
────────────────────────────────────────────────────────
WAITING    6s  codex  api  8c233e
                      gpt-5.4 · high  (~420.0k)
RUNNING   12s  agy    web  c620db
                      gemini-4-neon · medium  (~210.0k)

ACTIVITY
Time      Agent  Event
────────────────────────────────────────────────────────
19:04:12  codex  api · WAITING (Shell)
19:04:06  agy    web · Shell command ×2
 WAITING  codex · api · Shell          d ack |  ? help
```

</details>

Illustrative output. Early development. No hosted service or dashboard account required.

## Getting started

Use Go 1.26 or newer and a [Nerd Font](https://www.nerdfonts.com/font-downloads) in your terminal for interactive icons (recommended: [CaskaydiaMono Nerd Font](https://github.com/ryanoasis/nerd-fonts/releases/latest/download/CascadiaMono.zip), or `CaskaydiaMono Nerd Font Mono` if glyphs clip). If you prefer not to install a Nerd Font, pass `--plain-icons` or set `AGENTDASH_PLAIN_ICONS=1`.

From the repository root in Git Bash on Windows or Bash on macOS and Linux, build and check the local executable. Go may download modules on the first build.

```bash
CGO_ENABLED=0 go build -trimpath -o bin/agentdash.exe ./cmd/agentdash
./bin/agentdash.exe --once
```

Expect a plain-text quota summary. Unavailable providers can produce poll-failure rows. An incomplete poll exits with status 1. Run `./bin/agentdash.exe` for the interactive dashboard and press **q** to exit. On macOS and Linux you can name the binary `bin/agentdash`.

To install on your Go binary path, run `CGO_ENABLED=0 go install ./cmd/agentdash`. Add the directory reported by `go env GOBIN` to PATH, or the `bin` directory under `go env GOPATH` if GOBIN is empty. For terminal input problems under MinTTY, try Git Bash inside Windows Terminal.

## Use

Meters work independently of hooks. Run `agentdash setup --dry-run`, then `agentdash setup` to [connect the activity feed](docs/hooks.md). Restart agents, approve trusted hooks and check `agentdash doctor` after a turn. On launch, the viewer backfills the last 15 minutes from the tail of the event spool (without ringing the bell) so in-flight sessions and recent activity appear immediately.

- `agentdash --verbose` includes reads, model invocations and tool completions. Toggle with **v**. All events update session state.
- `agentdash --bell` rings on entry to waiting or error. Toggle with **b** and acknowledge the highest-priority displayed alert (`ERROR` before `WAITING`) with **d**.
- **c** clears the in-memory activity feed (resetting `Activity (0)` and scroll) without modifying active sessions or the shared spool file.
- **r** requests a refresh. **q** exits. Polls run independently about every 50 seconds with a 20-second timeout.
- **h**/**l** (or **←**/**→**, **1**–**3**) switch between the **Overview**, **Activity (N)**, and **Usage** tabs. **u** jumps directly between **Overview** and **Usage**. **?** toggles the full keybinding help drawer (`Esc` closes it). When an agent enters `WAITING` or `ERROR` while you are on another tab, `Overview•` highlights in the header and a colored status pill appears in the bottom status bar. When idle, the status bar shows session pulse, poll sync freshness, active modes, and scroll position (`Esc live`).
- On wider panes (88+ columns), **Overview** automatically splits into a two-column layout (`QUOTA` and `LOCAL TOKENS` on the left, `SESSIONS` and `ACTIVITY` on the right). Narrower panes stack vertically.
- Use mouse wheel or **↑**/**↓** (**k**/**j**) to scroll `ACTIVITY` (or `SESSIONS` when overflowed—press **Tab** or hover over `SESSIONS` to target it) while `QUOTA`, `LOCAL TOKENS (5h)`, and the footer stay pinned. Press **Esc** to jump back to the live top. Mouse wheel and **↑**/**↓** also scroll the **Activity** and **Usage** tabs.
- `agentdash --plain-icons` (or `AGENTDASH_PLAIN_ICONS=1`) disables Nerd Font icons and uses plain Unicode labels, block meters, and `•`/`••`/`•••` freshness dots. Pass `--plain-icons=false` to override the environment variable.
- `agentdash --once` prints plain meters (always plain Unicode, without Nerd Font glyphs) and returns nonzero on incomplete polls. `agentdash --version` prints the build version. `agentdash doctor` shows local paths. Redact these before sharing.
- `agentdash --demo` shows synthetic quota readings with all three freshness tiers. Press **r** to toggle between fresh and stale readings and hover over a provider to inspect its age. Use `--demo --once` for a plain-text preview. Demo mode does not poll providers or read the event spool.
- `agentdash --clear` truncates the shared local spool for all viewers and exits. Open viewers keep their in-memory state.

### Companion tool: `gh-dash`

For a native split-pane GitHub view (open PRs, review requests, issues, and notifications) alongside `agentdash`, [`gh-dash`](https://github.com/dlvhdr/gh-dash) pairs well in an adjacent terminal pane and shares `h`/`l` tab navigation.

<details>
<summary>Install & compact split-pane config</summary>

Requires the [GitHub CLI](https://cli.github.com/) (`gh`). From the `agentdash` repository root in Git Bash (Windows) or Bash (macOS/Linux):

```bash
gh extension install dlvhdr/gh-dash
mkdir -p ~/.config/gh-dash
cp examples/gh-dash/config.yml ~/.config/gh-dash/config.yml
gh dash
```

The starter [examples/gh-dash/config.yml](examples/gh-dash/config.yml) enables compact rows, 5-minute auto-refresh, and hides the preview pane by default (`p` toggles preview, `s` switches PRs / Issues / Notifications).

</details>

## Reading the display

Antigravity uses the signed-in `agy usage --json` command. Quota rows are grouped under their source (`Google (Antigravity)`, `OpenAI (Codex)`). Percentages indicate remaining quota. Reset times are countdowns. A dash means unavailable. Each `5h` and `Weekly` column (and its bar) highlights independently in amber when remaining headroom is 20% or less or its reset is `due`.

Quota freshness uses **Last seen** across providers. In the interactive view, stale readings show a clock icon on the provider column and color the provider label + clock by age (**default** 10m+, **amber** 1h+, **red** 6h+) independently of the `5h` and `Weekly` window colors; hover over a provider name or clock in a terminal with mouse tracking to see the exact age or `Last seen unavailable` in the footer, hover over a session's `St` status icon to see its full status label (`WAITING`, `RUNNING`, `ERROR`, `DONE`, `IDLE`), and hover over an `ACTIVITY` event icon (on either the **Overview** or **Activity** tab) to see its event type (`Waiting`, `Error`, `Done`, `Shell`, `Edit`, `Search`, `Read`). In `--once` and `--plain-icons` mode, freshness uses dots (`•` 10m+, `••` 1h+, `•••` 6h+) with an inline key. Move away or press **Esc** to dismiss hover text. Gemini and Claude/GPT use the poll observation time. Codex uses the newest recognized local rate-limit snapshot across sessions. Remote activity may be missing.

Local token estimates cover the last five hours. Codex uses token events under `$CODEX_HOME/sessions` (default `~/.codex/sessions`) and attributes them to the observed turn model. Repeated cumulative counts within a file are skipped. Antigravity CLI uses completed model steps in local conversation transcripts and counts cache reads as part of input. The usage view shows input, output, cached input (with cache hit %), and reasoning output where the records provide them. Recognized models also display rough API-equivalent USD estimates (`~$X.XX`, or `~$X.XX+` when unmapped models are omitted) using built-in per-token rates that account for cached input, along with inline cache hit percentages on wider panes; unmapped models show `—`. Forks, missing records, and copied logs can distort the estimates. These totals do not predict subscription caps.

Unanswered tools become quiet after five minutes of silence and disappear after fifteen. Other sessions idle after 90 seconds and expire after ten minutes. Stop highlights completion as `DONE` for 30 seconds before transitioning to `IDLE`. Alerts stay until acknowledged or superseded. A silent session may still be working.

Session rows show a local conversation title when available, shortened to fit the pane. Codex titles come from its session name index. Antigravity CLI titles come from its local conversation summaries database and require Python 3 on PATH (`python` on Windows, `python3` on macOS and Linux). When a title is unavailable, the row shows the workspace and the last six characters of the session ID. Titles are displayed in the viewer and stay out of the event spool.

Session rows also show the last observed model, reasoning effort, and five-hour rolling token count `(~count)` when available. Codex uses turn metadata. Antigravity uses the model reported by hooks and recognizes effort suffixes such as `-medium`. The `ACTIVITY` feed prefixes events with the workspace folder on wider panes, qualifies `WAITING`/`ERROR` with the tool label when present, and collapses consecutive identical events (`×N`).

## Local data

The viewer keeps 300 recent events in memory. The emitter writes a shared JSONL file under the OS user cache directory in `agentdash/events.jsonl`. It rolls over at approximately 5 MiB. Closing the viewer leaves the file in place. Hooks continue writing until removed.

Events include timestamps, session and tool identifiers, folder basenames, optional node and model labels, and event summaries. Treat these as private. Prompt bodies, command arguments, tool results and raw errors are omitted. No OAuth credentials, billing APIs, database or cross-machine transport are needed.

## Verify

From the repository root, run

```bash
go test ./...
go vet ./...
```

### Local build refresh

On a clean checkout at the reviewed revision, refresh both the local repo binary (inside ignored `bin/`) and the PATH-installed binary, then smoke-test offline:

```bash
CGO_ENABLED=0 go build -trimpath -o bin/agentdash.exe ./cmd/agentdash
CGO_ENABLED=0 go install -trimpath ./cmd/agentdash
go vet ./...
go test ./...
./bin/agentdash.exe --demo --once
```

On macOS and Linux, use `bin/agentdash` instead of `bin/agentdash.exe`. Remove obsolete `bin/` executables that no longer match a `cmd/` package only with explicit authorization.

## Development

Run `go mod tidy` when changing dependencies and review the module file diff. Dependency boundary exceptions live in `debt.json` and are checked by `internal/schema/dependencies_test.go`. Keep fixtures synthetic. The meter source interface also accommodates future snapshot files or network polling. Claude Code, OpenRouter, local runtimes and gateways are future possibilities. No additional provider credentials are used today.

See the [roadmap](ROADMAP.md) for active scope and planned milestones.

## License

Licensed under the [MIT License](LICENSE).
