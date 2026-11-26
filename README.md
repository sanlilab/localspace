# localspace

Isolated local environments for systems that span several repositories. Command: `lo`.

A **template** describes a system once: its services, the repository each one is built from, its databases, and how
the services reach each other. A **workspace** is a running copy of a template in which every service can come from a
different branch, with its own ports, databases and environment, side by side with any number of other workspaces.

```bash
lo new shop-a --template shopping booking=feature/new-checkout frontend=feature/cart
lo up shop-a          # worktrees, ports, databases, env, start
lo ls                 # every workspace, its sources and URLs
lo up                 # inside a git worktree of a repo with .localspace.yaml: that worktree's own environment
lo rm shop-a          # refuses while a worktree it opened has uncommitted or unpushed work
```

Status: M1–M3 and the agent skill (M4) work: workspaces from templates and worktrees, Postgres, Redis and volume
resources in both isolations, shared services, `lo set`, `lo checkout`, public URLs through a Caddy container that
`lo up` starts, and plugins over gRPC (`sdk/`). The web dashboard (`lo ui`) is not built yet.

## Development

Needs Go 1.27 and golangci-lint 2.15 (`brew install golangci-lint`); Docker (OrbStack, Docker Desktop or any
`docker` CLI context) for containers and the integration tests; `sqlc` and `protoc` only to regenerate code.

```bash
make hooks             # once per clone: format and lint on commit, make check on push (lefthook)
make build             # bin/localspace and bin/lo
make fmt               # gofumpt, goimports, golines
make check             # what CI runs: format check, lint, tests with -race, for both modules
make test-integration  # every test, including Docker and the acceptance suite
make generate          # typed state queries (sqlc)
make proto             # plugin protocol code (protoc)
```

## Documentation

| Document | What it holds |
| --- | --- |
| [Glossary](docs/glossary.md) | The terms used everywhere else |
