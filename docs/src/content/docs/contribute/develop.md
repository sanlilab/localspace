---
title: Develop localspace
description: How to set up the repository, build localspace, run the checks and tests, and publish a release.
---

This page is for people who change the code of localspace. It shows how to set up the repository, which `make` commands to use, and where the parts of the code are. To learn how the parts work together, read [architecture](/localspace/concepts/architecture/).

## Set up

Install these tools:

| Tool                | Version                                               | Use                                            |
| ------------------- | ----------------------------------------------------- | ---------------------------------------------- |
| Go                  | 1.27.5 or newer                                       | Build and test `lo`                            |
| golangci-lint       | 2.15 (`brew install golangci-lint`)                   | Format and lint the Go code                    |
| Node and pnpm       | Node 24, pnpm 12                                      | Build the dashboard and the documentation site |
| Docker              | OrbStack, Docker Desktop, or any `docker` CLI context | Containers and integration tests               |
| pm2                 | `npm install -g pm2`                                  | Integration tests of the pm2 plugin            |
| Vale                | 3.29 (`brew install vale`)                            | Check the documentation                        |
| `sqlc` and `protoc` | Current                                               | Only to regenerate the generated code          |

Then install the git hooks. Do this once for each clone:

```sh
make hooks
```

The hooks use lefthook. The commit hook runs the format, lint, copy, and prose checks, only on the files that you changed. The push hook runs `make check` for the side that changed.

## Make commands

To list the targets, run `make help`. These are the targets that you use most:

| Command                 | Action                                                                                                                        |
| ----------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `make build`            | Build the dashboard, then `bin/localspace`, the link `bin/lo`, and the pm2 plugin `bin/lo-plugin-pm2`.                        |
| `make fmt`              | Format the Go code with gofumpt, goimports, and golines, and the dashboard with prettier.                                     |
| `make check`            | Run everything that CI runs: `check-go`, `check-dashboard`, `check-docs`, and `dupes`.                                        |
| `make check-go`         | Check the Go format, lint the code (also as built for Windows), and run the tests with `-race`, for both Go modules.          |
| `make check-dashboard`  | Run prettier, oxlint, and `tsc` on the dashboard.                                                                             |
| `make check-docs`       | Run Vale and prettier on the documentation, and build the site to check its links.                                            |
| `make dupes`            | Find copied code in Go and in the dashboard (jscpd, `.jscpd.json`).                                                           |
| `make test`             | Run the unit tests with the race detector, in the main module and in `sdk/`.                                                  |
| `make test-integration` | Run all tests, including the tests that use Docker or pm2 and the acceptance suite in `test/acceptance`.                      |
| `make vuln`             | Report known vulnerabilities in the code that `lo` calls (govulncheck). It uses the network, so `make check` does not run it. |
| `make types`            | Generate the TypeScript types of the dashboard from `internal/contract` (tygo).                                               |
| `make generate`         | Regenerate the typed state queries (sqlc).                                                                                    |
| `make proto`            | Regenerate the Go code of the plugin protocol (protoc).                                                                       |
| `make tidy`             | Tidy `go.mod` and `go.sum` of both modules.                                                                                   |
| `make release`          | Build `lo` and the official plugins for all platforms into `dist/`, with `checksums.txt`.                                     |

CI also runs the unit tests of the packages that work on Windows, on a Windows machine (`.github/workflows/windows.yml`). When you make a package work on Windows, add it to the list of packages in that file.

The documentation has its own targets:

| Command          | Action                                                                                                              |
| ---------------- | ------------------------------------------------------------------------------------------------------------------- |
| `make docs`      | Build the site into `docs/dist`. The build fails on a link to a page or a heading that does not exist.              |
| `make docs-dev`  | Serve the site at `http://localhost:4321/localspace/`. It updates the site when you save a file.                    |
| `make docs-cli`  | Write the command reference in `docs/src/content/docs/reference/cli` from the commands of `lo` and their help text. |
| `make docs-lint` | Check the prose against the writing rules with Vale.                                                                |

`make check-docs` fails if the command reference and the help text differ. To regenerate the reference, run `make docs-cli`. For the writing rules, read [write documentation](/localspace/contribute/write-docs/).

### Integration tests

Before you run `make test-integration`, start Docker. Each test uses a temporary localspace home. The Docker objects of a test carry a suffix of that home, and the test removes them when it ends, so they do not collide with your workspaces.

## Layout

The repository has these directories:

| Path                            | Contents                                                                                                                                                  |
| ------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `cmd/localspace`                | The `lo` binary: the kernel with all the built-in modules. `builtin.go` lists them by kind                                                                |
| `cmd/lo-plugin-pm2`             | The official pm2 engine plugin                                                                                                                            |
| `internal/kernel`               | The command tree and the injector that modules connect to                                                                                                 |
| `internal/contract`             | The interfaces, data, and errors that the core, the modules, the CLI, and the API of the dashboard share                                                  |
| `internal/core`                 | Templates, sources, ports, references, environment variables, and state: the logic of workspaces                                                          |
| `internal/config`               | The machine settings and the localspace home                                                                                                              |
| `internal/selfupdate`           | `lo self-update`: replaces `lo` and the installed plugins with the newest release                                                                         |
| `internal/modules`              | The commands (`cli`), the engines (docker, native), the resources, the Caddy proxy, the file secret store, the plugin host, MCP, and the dashboard (`ui`) |
| `internal/modules/ui/dashboard` | The source of the dashboard. The `ui` module embeds its build                                                                                             |
| `sdk`                           | The Go module that plugins use. `sdk/pluginv1` has the gRPC code                                                                                          |
| `api`                           | The protocol file of the plugins (`plugin.proto`)                                                                                                         |
| `test/acceptance`               | End-to-end tests with the `lo` binary, real git repositories, and Docker                                                                                  |
| `docs`                          | The documentation site, with the Vale rules in `docs/vale`                                                                                                |
| `assets`                        | The logo and the screenshot                                                                                                                               |

## Dashboard

The dashboard is a Vite and React application in `internal/modules/ui/dashboard/`. To work on it with live reload, follow these steps:

1. Run `lo ui serve`.
2. Run `pnpm dev` in `internal/modules/ui/dashboard/`. It proxies `/api` to port 7090.
3. Open `http://localhost:5173/#token=<token>`. Replace `<token>` with the text in `~/.localspace/ui.token`.

After you change a type in `internal/contract`, run `make types`. The command writes `src/types/api.ts`.

## Plugins

By default, `lo` runs host processes with the native engine. To run them with pm2 instead, install pm2 and the plugin, and set `engines: {process: pm2}` in `~/.localspace/config.yaml`.

```sh
go build -o bin/lo-plugin-pm2 ./cmd/lo-plugin-pm2
lo plugin install ./bin/lo-plugin-pm2
```

To write a new plugin, read [write a plugin](/localspace/plugins/write/).

## Release

A release has these steps:

1. Write the notes of the release in `releases/v<semver>.md`, and merge them into `main`. See [release notes](#release-notes).
2. Check that `make check` passes on `main`.
3. Push a tag `v<semver>`, for example `v0.2.0`.
4. The release workflow then runs the checks, runs `make release` to build `lo` and the official plugins for all platforms, and creates the GitHub release with `checksums.txt`.

The version of `lo` comes from the tag. Versions are `v0.x.y` until the first stable release.

### Release notes

The dashboard shows the notes of a release before the user updates to it. Write them for a person who uses localspace and does not know its code. Without the file, the release workflow stops.

Each note is a list item with a bold title and one short sentence, under a heading that gives its kind:

```md
## New

- **Put a whole template in a profile.** One command opens all of its services.

## Fixed

- **Shared code stays on the disk.** `lo rm` keeps the code that another workspace uses.
```

| Heading         | Use it for                                                           |
| --------------- | -------------------------------------------------------------------- |
| `## New`        | Something that the user can do now                                   |
| `## Fixed`      | Something that did not work before                                   |
| `## Deprecated` | Something that still works, and that a later release removes         |
| `## Removed`    | Something that no longer works, with what the user does in its place |

Leave out a heading that has no notes. GitHub adds the list of pull requests below the notes. The dashboard does not show that list.
