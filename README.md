<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-on-dark.svg">
    <img src="assets/logo-on-light.svg" alt="localspace" height="48">
  </picture>
</h1>

Run isolated copies of a system that spans several repositories, side by side on one machine. Command: `lo`.

A system of a frontend, a few APIs and their databases is hard to run twice: ports collide, databases are shared,
and every repository has to be on the right branch. localspace describes the system once, as a **template**, and
runs any number of **workspaces** from it. Each workspace takes every service from the branch you choose, in a git
worktree of its own, with its own ports, databases, env and URLs. A reviewer, a coding agent and you can each have
one at the same time.

![The localspace dashboard with two workspaces of one template, on main and on a feature branch](assets/dashboard.png)

## Features

- **Workspaces from one template.** A `localspace.yaml` lists the repositories, the services built from them and
  the resources they use. `lo new` picks a branch per service; `lo up` makes the worktrees, ports, databases and env,
  and starts everything until it is ready.
- **Your work is safe.** localspace only removes worktrees it created, and refuses while one holds uncommitted or
  unpushed work.
- **Containers and processes.** A service with a Dockerfile runs as a container, any other as a host process, in
  the same template. Without a command, localspace finds how a repository runs (NestJS, Vite, Next.js, Go, FastAPI,
  Rails, Laravel, …).
- **Resources per workspace.** Postgres, Redis, MongoDB, S3 (SeaweedFS) and volumes, each as an instance of its own
  or as a database on a shared server, seeded from a dump or by the application's own seeder.
- **Wiring by reference.** `${orders.internal_url}`, `${orders.public_url}`, `${orders-db.url}` and
  `${secret:stripe/key}` resolve per workspace and per consumer: a container and a host process each get the address
  that works for them.
- **Public URLs over HTTPS.** Every exposed service gets a URL such as `https://storefront.shop-a.lo:7443` through a
  Caddy proxy with its own certificate authority. `lo checkout` gives the template's own ports (3000, 5432) to one
  workspace, for apps with hard-coded ports or OAuth callbacks.
- **Shared services.** A self-contained service can run once and serve several workspaces (`--share`).
- **A web dashboard.** `lo ui`: every workspace live, with logs, shells, CPU and memory, the graph of what references
  what, and the same operations as the CLI.
- **Built for coding agents.** `lo skill` prints the guide an agent follows; `lo mcp` serves lo's operations as MCP
  tools.
- **Plugins.** Engines, resource kinds, secret stores, proxies, commands and MCP tools over gRPC; the official pm2
  engine plugin ships with every release.

## Install

localspace runs on macOS and Linux (amd64 and arm64). Containers and resources need Docker: OrbStack, Docker
Desktop, colima or any `docker` CLI context.

```bash
os=$(uname -s | tr A-Z a-z); arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
base=https://github.com/sanlilab/localspace/releases/latest/download
curl -fsSL -O "$base/localspace_${os}_${arch}" -O "$base/checksums.txt"
shasum -a 256 --check --ignore-missing checksums.txt
mkdir -p ~/.local/bin && install -m 755 "localspace_${os}_${arch}" ~/.local/bin/localspace
ln -sf localspace ~/.local/bin/lo
```

Then, once per machine, `lo setup` makes names under `.lo` resolve to this machine and the proxy's certificates
trusted; it asks for your password through sudo. `lo about --check` tells you when a newer release exists.

Shell completion, which also completes workspace, service and template names: `lo completion zsh` (or bash, fish,
powershell) prints the script, and `lo completion zsh --help` shows where to put it.

## Quick start

A template is a directory holding `localspace.yaml`, under `~/.config/localspace/templates/`. This one runs a
storefront and an orders API from two repositories, with a Postgres database and a Redis:

```yaml
# ~/.config/localspace/templates/shop/localspace.yaml
defaults:
  ref: main                  # the branch a service takes when nothing else is chosen

repos:
  storefront: ~/code/storefront
  orders-api: ~/code/orders-api

services:
  storefront:
    repo: storefront
    port: 3000               # the port the service listens on; it gets $PORT
    expose: true             # reachable from the browser through a public URL
    env:
      ORDERS_URL: ${orders.public_url}

  orders:
    repo: orders-api
    port: 8080
    expose: true
    setup: pnpm prisma migrate deploy    # runs before every start, after the install localspace found
    env:
      DATABASE_URL: ${orders-db.url}
      REDIS_URL: ${cache.url}

resources:
  orders-db:
    kind: postgres
    version: 16
    seed: seeds/orders.sql.gz    # optional; relative to the template
  cache:
    kind: redis
```

```bash
lo template validate shop     # every problem at its line, nothing started
lo new shop-a --template shop                                   # every service on main
lo new shop-b --template shop storefront=feature/new-checkout   # the storefront from a branch
lo up shop-a                  # worktrees, ports, databases, env, start; waits until each service is ready
lo ls                         # every workspace, its sources and URLs
lo open shop-a storefront     # the storefront's public URL in the browser
lo logs shop-a                # the last lines of every service and resource
lo down shop-a                # stop; worktrees, data and ports are kept
lo rm shop-a                  # drop it all; refuses while a worktree it made holds unsaved work
```

`lo new --match TICKET-12` takes each repository's branch whose name contains the word, and `lo set` switches a
running workspace to other branches while keeping its data.

### One repository

A repository can carry its own `.localspace.yaml`. Run `lo up` inside any git worktree of it, such as one a coding
agent made, and that worktree runs as it is, in a workspace named after its branch:

```yaml
# .localspace.yaml at the repository's root
services:
  api:
    port: 8080
    env:
      DATABASE_URL: ${db.url}
resources:
  db:
    kind: postgres
```

## Commands

| Command | What it does |
| --- | --- |
| `lo new`, `lo up`, `lo down`, `lo restart`, `lo rm` | Create, start, stop and remove workspaces |
| `lo ls`, `lo graph`, `lo stats` | Every workspace with its sources and URLs, what references what, CPU and memory |
| `lo set` | Switch a workspace's repositories to other branches, keeping its data |
| `lo logs`, `lo runs`, `lo env`, `lo exec` | Logs (and those of earlier runs), resolved env, a command in a service |
| `lo open`, `lo edit`, `lo commits` | A service's URL in the browser, its directory in your editor, its latest commits |
| `lo checkout` | Forward the template's own ports to one workspace |
| `lo db reset`, `lo db size` | Re-create a resource from its seed, show what each one holds |
| `lo shared`, `lo secret`, `lo template` | Shared instances, the values behind `${secret:…}`, templates and their branches |
| `lo ui`, `lo skill`, `lo mcp` | The dashboard, the agent guide, the MCP server |
| `lo plugin`, `lo settings`, `lo setup`, `lo doctor` | Plugins, machine settings, one-time setup, checks |

Every command takes `--json`, and errors come as JSON too. `lo` exits 1 when a command fails and 2 when the command
line is wrong.

## Coding agents

Give an agent `lo skill`'s guide, or connect it over MCP. The MCP server is off until you turn it on, in the
dashboard's Settings › MCP or with `mcp: {enabled: true}` in `config.yaml`, because it lets an agent start, stop and
run commands in workspaces. Then register it:

```bash
claude mcp add --scope user localspace -- lo mcp    # Claude Code
codex mcp add localspace -- lo mcp                  # Codex
```

## Configuration

Machine settings live in `~/.config/localspace/config.yaml`; every key is optional. What localspace creates
(worktrees, state, logs, plugins, secrets) lives in `~/.localspace`, or `$LOCALSPACE_HOME`.

```yaml
engines:
  container: docker          # what runs `run: container` services
  process: native            # what runs `run: process` services; pm2 with the pm2 plugin
ports: 20000-29999           # where host ports come from
proxy:
  domain: lo                 # public URLs are <service>.<workspace>.<domain>
  https: true
resources:
  postgres: {isolation: database}   # a database on a shared server instead of a server per workspace
templates:                   # template directories; default ~/.config/localspace/templates
  - ~/work/templates
```

The dashboard's settings page edits the same file.

## Plugins

```bash
lo plugin install pm2        # from the release of this lo's version; then engines: {process: pm2}
```

A plugin is an executable `lo-plugin-<name>` that lo starts over gRPC. [Writing a plugin](docs/plugins.md) covers the
entry point, every extension point and how to ship one. Terms used across localspace: [glossary](docs/glossary.md).

## Contributing

Building, testing and the repository's layout: [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE)
