<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-on-dark.svg">
    <img src="assets/logo-on-light.svg" alt="localspace" height="48">
  </picture>
</h1>

Run isolated copies of a system that spans many repositories, side by side on one machine. The command is `lo`.




https://github.com/user-attachments/assets/cd04e8f7-ee69-48e4-9a64-2e47b143588e




A system with a frontend, some APIs and their databases is hard to run two times. The ports collide, the databases are shared, and each repository must be on the correct branch. You write the system one time, as a **template**. localspace then runs any number of **workspaces** from the template.

Each workspace takes each service from the branch that you select, in a git worktree. It has separate ports, databases, environment variables and URLs. A reviewer, a coding agent and you can each have a workspace at the same time.

![The localspace dashboard with two workspaces of one template, on main and on a feature branch](assets/dashboard.png)

## Features

- **Workspaces from one template.** A `localspace.yaml` file lists the repositories, the services and the resources. `lo up` makes the worktrees, ports, databases and environment variables, and starts all services.
- **Safe for your work.** localspace removes only the worktrees that it made. It refuses while a worktree holds unsaved work.
- **Containers and processes.** A service with a Dockerfile runs as a container. All other services run as host processes.
- **Resources for each workspace.** Postgres, Redis, MongoDB, S3 and volumes, with seeds.
- **Wiring with references.** `${orders.internal_url}` and `${orders-db.url}` resolve for each workspace and each consumer.
- **Public URLs with HTTPS.** Each exposed service gets a URL such as `https://storefront.shop-a.lo:7443`.
- **A web dashboard.** `lo ui` shows all workspaces with logs, shells, CPU and memory.
- **Built for coding agents.** `lo skill` prints a guide for agents, and `lo mcp` serves MCP tools.
- **Plugins.** Engines, resource kinds, secret stores, proxies, commands and MCP tools, over gRPC.

## Install

localspace runs on macOS and Linux (amd64 and arm64). Containers and resources run on Docker: OrbStack, Docker Desktop, colima or any `docker` CLI context.

```bash
os=$(uname -s | tr A-Z a-z); arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
base=https://github.com/sanlilab/localspace/releases/latest/download
curl -fsSL -O "$base/localspace_${os}_${arch}" -O "$base/checksums.txt"
shasum -a 256 --check --ignore-missing checksums.txt
mkdir -p ~/.local/bin && install -m 755 "localspace_${os}_${arch}" ~/.local/bin/localspace
ln -sf localspace ~/.local/bin/lo
```

Then run `lo setup` one time for each machine. It makes the names that end with `.lo` resolve to this machine, and it trusts the certificates of the proxy. It shows a prompt for your password through sudo. `lo about --check` tells you when a newer release is available.

## Quick start

A template is a directory with a `localspace.yaml` file, in `~/.config/localspace/templates/`. This template runs a storefront and an orders API from two repositories, with a Postgres database:

```yaml
# ~/.config/localspace/templates/shop/localspace.yaml
defaults:
  ref: main

repos:
  storefront: ~/code/storefront
  orders-api: ~/code/orders-api

services:
  storefront:
    repo: storefront
    port: 3000
    expose: true
    env:
      ORDERS_URL: ${orders.public_url}

  orders:
    repo: orders-api
    port: 8080
    expose: true
    env:
      DATABASE_URL: ${orders-db.url}

resources:
  orders-db:
    kind: postgres
    version: 16
```

```bash
lo new shop-a --template shop                                   # all services on main
lo new shop-b --template shop storefront=feature/new-checkout   # the storefront from a branch
lo up shop-a                  # worktrees, ports, databases, environment variables; waits until ready
lo ls                         # all workspaces, their sources and URLs
lo open shop-a storefront     # the public URL of the storefront in the browser
lo down shop-a                # stop; worktrees and data stay
lo rm shop-a                  # remove all; refuses while a worktree holds unsaved work
```

## Documentation

The documentation is at [sanlilab.github.io/localspace](https://sanlilab.github.io/localspace/).

- [Get started](https://sanlilab.github.io/localspace/start/introduction/): install localspace and run a first workspace.
- [Guides](https://sanlilab.github.io/localspace/guides/templates/): templates, branches, resources, public URLs, secrets, the dashboard and coding agents.
- [Reference](https://sanlilab.github.io/localspace/reference/template/): the template format, references, machine settings, files, error codes, MCP tools and all commands.
- [Plugins](https://sanlilab.github.io/localspace/plugins/write/): how to write a plugin.
- [Concepts](https://sanlilab.github.io/localspace/concepts/how-it-works/): how workspaces work, the safety rules, the architecture and the glossary.
- [Contributing](https://sanlilab.github.io/localspace/contribute/develop/): build, test and release localspace.

## License

[MIT](LICENSE)
