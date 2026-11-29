# Contributing

## Setup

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

`make test-integration` allocates ports from the default range and starts a proxy of its own; stop the workspaces
of your own localspace first (`lo down`) if they use the default range.

## Layout

| Path | What it holds |
| --- | --- |
| `cmd/localspace` | The `lo` binary: the kernel with every built-in module |
| `internal/kernel` | The command tree and the injector modules plug into |
| `internal/contract` | Interfaces, data and errors the core, the modules, the CLI and the dashboard's API share |
| `internal/core` | Templates, sources, ports, references, env, state and the commands built on them |
| `internal/modules` | Engines (docker, native), resources, the Caddy proxy, the file secret store, the plugin host, MCP and the dashboard (`ui`) |
| `sdk` | The Go module plugins are written with; `api/` holds its gRPC protocol |
| `cmd/lo-plugin-pm2` | The official pm2 engine plugin |
| `test/acceptance` | End-to-end tests against the `lo` binary, real git repositories and Docker |

## Dashboard

Run `lo ui serve`, then `pnpm dev` in `internal/modules/ui/dashboard/` (hot reload, `/api` proxied to port 7090), and
open `http://localhost:5173/#token=<the contents of ~/.localspace/ui.token>`. After changing a type in
`internal/contract`, run `make types`.

## Plugins

Process services run under pm2 instead of the native supervisor once pm2 (`npm install -g pm2`) and the plugin are
installed and `engines: {process: pm2}` is set in `~/.config/localspace/config.yaml`:

```bash
lo plugin install ./bin/lo-plugin-pm2    # one you built: go build -o bin/lo-plugin-pm2 ./cmd/lo-plugin-pm2
```

Writing a plugin: [docs/plugins.md](docs/plugins.md).

## Releasing

Push a tag `v<semver>`. The release workflow runs the checks, builds lo and the official plugins for every platform
(`make release`) and creates the GitHub release with `checksums.txt`.
