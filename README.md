<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-on-dark.svg">
    <img src="assets/logo-on-light.svg" alt="localspace" height="48">
  </picture>
</h1>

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
lo ui                 # the web dashboard: every workspace, live, with the same operations
lo stats              # CPU and memory of every running service, Docker's VM and the machine
```

Status: working: workspaces from templates and worktrees, Postgres, Redis, MongoDB, S3 and volume resources in both
isolations, services from prebuilt images, shared services, `lo set`, `lo checkout`, public URLs through a Caddy
container that `lo up` starts, plugins over gRPC (`sdk/`) with a pm2 engine plugin (`cmd/lo-plugin-pm2`), the agent
skill (`lo skill`), an MCP server for coding agents that plugins add tools to (`lo mcp`), the web dashboard (`lo ui`)
with live CPU and memory, and discovery of how a repository without a Dockerfile runs (NestJS, Vite, Next.js, Go,
FastAPI, Rails, Laravel, …).

## Install

From a [GitHub release](https://github.com/sanlilab/localspace/releases) (the repository is private, so through `gh`):

```bash
os=$(uname -s | tr A-Z a-z); arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
gh release download --repo sanlilab/localspace --pattern "localspace_${os}_${arch}" --pattern checksums.txt
shasum -a 256 --check --ignore-missing checksums.txt
mkdir -p ~/.local/bin && install -m 755 "localspace_${os}_${arch}" ~/.local/bin/localspace && ln -sf localspace ~/.local/bin/lo
```

`gh release download` takes the latest release; give a tag (`gh release download v0.1.0 …`) for another.

Shell completion, which also completes workspace, service and template names: `lo completion zsh` (or bash, fish,
powershell) prints the script; `lo completion zsh --help` shows where to put it. `lo` exits 1 when a command fails
and 2 when the command line is wrong (unknown command or flag, wrong arguments).

## Development

Needs Go 1.27.4 or later and golangci-lint 2.15 (`brew install golangci-lint`); Node 24 and pnpm for the dashboard
(`internal/modules/ui/dashboard/`, which the ui module embeds); Docker (OrbStack, Docker Desktop or any `docker` CLI
context) for containers and the integration tests; pm2 for the pm2 plugin's integration tests; `sqlc` and `protoc`
only to regenerate code.

```bash
make hooks             # once per clone: lefthook checks on commit and on push, each only for the side (Go, dashboard) that changed
make build             # the dashboard (its dist/), then bin/localspace, bin/lo and the pm2 plugin bin/lo-plugin-pm2
make fmt               # gofumpt, goimports, golines; prettier for the dashboard
make check             # everything CI can run: check-go, check-dashboard and dupes
make check-go          # Go format check, lint and tests with -race (both modules); CI runs it when Go changed
make check-dashboard   # prettier, oxlint and tsc; CI runs it when the dashboard changed
make dupes             # code copied across Go and the dashboard (jscpd, .jscpd.json)
make vuln              # known vulnerabilities in code lo calls, Go itself included (govulncheck; CI runs it weekly too)
make test-integration  # every test, including Docker and the acceptance suite (test/acceptance)
make types             # the dashboard's TypeScript types of internal/contract (tygo)
make generate          # typed state queries (sqlc)
make proto             # plugin protocol code (protoc)
```

Dashboard development: run `lo ui serve`, then `pnpm dev` in `internal/modules/ui/dashboard/` (hot reload, `/api`
proxied to port 7090), and open `http://localhost:5173/#token=<the contents of ~/.localspace/ui.token>`.

Process services under pm2 instead of the native supervisor: install pm2 (`npm install -g pm2`), then the plugin, and
set `engines: {process: pm2}` in `~/.config/localspace/config.yaml`:

```bash
lo plugin install pm2                    # from the GitHub release of this lo's version
lo plugin install ./bin/lo-plugin-pm2    # or one you built: go build -o bin/lo-plugin-pm2 ./cmd/lo-plugin-pm2
```

New workspaces then run their process services as pm2 apps named `ls-<workspace id>-<service>`. Releasing: push a tag
`v<semver>`; the release workflow checks it, builds lo and the official plugins for every platform (`make release`)
and creates the release. Writing a plugin: [docs/plugins.md](docs/plugins.md).

## Documentation

| Document | What it holds |
| --- | --- |
| [Writing a plugin](docs/plugins.md) | Plugin entry point, extension points, ownership checks, errors, install and release |
| [Glossary](docs/glossary.md) | The terms used everywhere else |
