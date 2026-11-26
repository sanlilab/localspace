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

Status: M1 in progress. The kernel's bare CLI (`lo version`, `lo module ls`, `lo doctor`) and
`lo template validate` work; workspaces do not yet.

## Development

Needs Go 1.27 and golangci-lint 2.15 (`brew install golangci-lint`).

```bash
make build   # bin/localspace and bin/lo
make fmt     # gofumpt, goimports, golines
make check   # what CI runs: format check, lint, tests with -race
```

## Documentation

| Document | What it holds |
| --- | --- |
| [Glossary](docs/glossary.md) | The terms used everywhere else |
