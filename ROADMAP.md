# AgentDash roadmap

See [README.md](README.md) for usage and [docs/hooks.md](docs/hooks.md) for activity feed setup.

## Now

Stabilize daily terminal visibility across Codex and Antigravity: quota bars, freshness indicators, five-hour local token and USD estimates, session titles and activity alerts.

## Next

- Surface workspace task blockers and affected project status read-only from an optional workspace CLI without writing task state.
- Hand off interactive decisions to a companion session switcher (such as Switchboard) while keeping standalone operation independent.

## Later

- Optional snapshot files or network polling through the meter source interface.
- Additional provider adapters (Claude Code, OpenRouter, local runtimes) only when daily use warrants them.

## Considerations

Keep AgentDash primarily read-only with no hosted service, no stored OAuth credentials and no coupling to external session-execution tools.
