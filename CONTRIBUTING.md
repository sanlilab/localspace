# Contributing

This page is a short guide. The full guide is in the documentation: [Develop localspace](https://sanlilab.github.io/localspace/contribute/develop/). The writing rules for the documentation are in [Write documentation](https://sanlilab.github.io/localspace/contribute/write-docs/).

## Setup

Install these tools:

- Go 1.27.4 or newer, and golangci-lint 2.15 (`brew install golangci-lint`).
- Node 24 and pnpm, for the dashboard and the documentation site.
- Docker (OrbStack, Docker Desktop or any `docker` CLI context), for containers and the integration tests.
- pm2, for the integration tests of the pm2 plugin.
- Vale 3.29 (`brew install vale`), to check the documentation.
- `sqlc` and `protoc`, only to make the generated code again.

Then install the git hooks. Do this one time for each clone:

```bash
make hooks
```

## Make commands

```bash
make build             # the dashboard, then bin/localspace, bin/lo and the pm2 plugin bin/lo-plugin-pm2
make fmt               # gofumpt, goimports, golines, and prettier for the dashboard
make check             # all that CI runs: check-go, check-dashboard, check-docs and dupes
make check-go          # Go format check, lint (also for Windows) and tests with -race, in both modules
make check-dashboard   # prettier, oxlint and tsc for the dashboard
make check-docs        # Vale, prettier and a build of the documentation site
make dupes             # code that is copied in Go and in the dashboard
make vuln              # known vulnerabilities in the code that lo calls
make test-integration  # all tests, with Docker and the acceptance suite
make types             # the TypeScript types of the dashboard, from internal/contract
make generate          # the typed state queries (sqlc)
make proto             # the code of the plugin protocol (protoc)
make docs              # build the documentation site into docs/dist
make docs-dev          # serve the documentation site at http://localhost:4321/localspace/
make docs-cli          # write the command reference from the help text of lo
make docs-lint         # check the documentation with Vale
```

Run `make help` for the full list.

## Layout

The directory `internal/kernel` has the command tree and the injector. The directory `internal/contract` has the shared interfaces. The directory `internal/core` has the logic of workspaces. The directory `internal/modules` has the commands, the engines, the resources, the proxy, MCP and the dashboard. The directory `sdk` has the module for plugin authors. The directory `docs` has the documentation site.

See the [develop page](https://sanlilab.github.io/localspace/contribute/develop/) for the table of the layout, the dashboard workflow and the release steps.
