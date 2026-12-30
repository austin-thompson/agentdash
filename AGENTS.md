# Agent instructions

Read the [README](README.md) for product scope and the [roadmap](ROADMAP.md) for active work before changing code.

- **Verify** from the repository root: `go mod tidy -diff`, `go vet ./...`, `go build ./...` and `go test ./...`. CI runs the same checks on Windows, macOS and Linux.
- **Dependencies** stay shallow. Exceptions belong in `debt.json`, which `internal/schema/dependencies_test.go` enforces.
- **Privacy:** keep fixtures synthetic. Never add prompt bodies, command arguments, tool results or credentials to events, logs or tests.
- **Tasks** live in [`tasks/`](tasks/README.md) as `<ID>.md`. Delete closed tasks once merged.
- **Local builds** go in the ignored `bin/` folder. See [Local build refresh](README.md#local-build-refresh).
