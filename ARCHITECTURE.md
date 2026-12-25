# Wolf Security architecture

## Six logical sections

- `management/`: the message catalog for owners, managers, VIP users and access control. Its application handlers are grouped under `internal/app/management_*.go`.
- `group/`: the group-feature message catalog. Locking, moderation, cleanup, permissions and statistics handlers are grouped under `internal/app/group_*.go`.
- `features/`: the bot-feature message catalog. Welcome/farewell, membership, identity, filters, auto-answer and report handlers are grouped under `internal/app/features_*.go`.
- `entertainment/`: entertainment implementation and its message catalog.
- `guide/`: guide message catalog and guide handler.
- `core/`: shared infrastructure message catalog; startup, database and shared services are grouped in `internal/app/core_*.go` and `app_runtime.go`.

Each section owns its own `messages.go`. The existing Persian text values were moved without rewriting them. `internal/app/messages_aliases.go` retains the old `msg...` identifiers as compile-time aliases so existing handler code continues to use the exact same names and constant values.

## Shared application package

Runtime implementation is kept in `internal/app` as one cohesive Go package during this behavior-preserving refactor. The existing code relies heavily on package-private `Handler` state, package-level helpers and cross-feature calls. Moving implementation into six independent Go packages in the same migration would require a broad interface/API redesign and would increase regression risk. Instead, the code files are grouped by section prefixes, while the six top-level section folders keep messages separately organized. This is intentionally a safe intermediate structure, not a claim that all six sections are already independent Go packages.

The executable entrypoint is `cmd/wolf_security/main.go`; it calls `internal/app.Run()`. Build from the repository root with:

```sh
go build -o wolf_security ./cmd/wolf_security
```

Run all tests with:

```sh
go test ./...
```

Production source inventory: 35 Go files. Existing Go test inventory: 32 files. Tests remain beside the package they exercise. Database schema, runtime environment variable names, service name and install paths are retained.
