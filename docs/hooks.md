# Connect your agents

Both examples assume the host can find `agentdash` on PATH. Run `agentdash doctor` from the same environment. It reports file presence and whether `agy` is on PATH. If needed, replace the executable in each command with its quoted absolute path. In JSON, use forward slashes for Windows paths and escape embedded double quotes.

1. Merge the top-level `agentdash` entry in [the Antigravity example](../examples/agy/hooks.json) into `~/.gemini/config/hooks.json`. The [native hook format](https://antigravity.google/docs/hooks/) groups commands by name. PreInvocation is model activity and can occur multiple times in a turn.
2. Merge the event arrays under `hooks` in [the Codex example](../examples/codex/hooks.json) into `$CODEX_HOME/hooks.json` (default `~/.codex/hooks.json`). Keep your existing handlers. Restart Codex and review the commands with `/hooks`. See [Codex hooks](https://developers.openai.com/codex/hooks/).
3. Start the viewer and submit a prompt—launching after a turn still backfills the last 15 minutes from the spool. Press `v` to see suppressed events. Append `--node laptop` consistently to a host's commands to label its events.

The native examples use PermissionRequest for Codex waiting and the error field for Antigravity tool failures. The emitter also accepts Notification for explicit wait events and Error for custom integrations. Neither host is guaranteed to report every wait or failure. A denied tool without a matching completion can stay quiet until the next turn or eviction.

To test the feed without enabling any hooks, run these in another Bash pane while the viewer is open.

```bash
printf '%s\n' '{"session_id":"demo","cwd":"/work/demo"}' | agentdash emit --agent codex --event PermissionRequest
printf '%s\n' '{"session_id":"demo","cwd":"/work/demo"}' | agentdash emit --agent codex --event Stop
```

Remove the added entries and restart the host to disconnect. Hooks run with your account's privileges. Review the command and executable before trusting them.
