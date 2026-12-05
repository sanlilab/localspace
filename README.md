<div align="center">
  <h1>
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="assets/logo-on-dark.svg">
      <img src="assets/logo-on-light.svg" alt="localspace" height="56">
    </picture>
  </h1>
  <p><strong>Run isolated copies of your stack locally for you and your agents.</strong></p>
  <p>
    <a href="https://github.com/sanlilab/localspace/releases/latest"><img src="https://img.shields.io/github/v/release/sanlilab/localspace?label=release" alt="Latest release"></a>
    <a href="https://github.com/sanlilab/localspace/actions/workflows/ci.yml"><img src="https://github.com/sanlilab/localspace/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/sanlilab/localspace" alt="MIT license"></a>
  </p>
  <p>
    <a href="https://sanlilab.github.io/localspace/">Documentation</a> ·
    <a href="#install">Install</a> ·
    <a href="#quick-start">Quick start</a> ·
    <a href="#use-it-with-coding-agents">Coding agents</a>
  </p>
</div>

https://github.com/user-attachments/assets/cd04e8f7-ee69-48e4-9a64-2e47b143588e

## Overview

You work on multiple tickets at the same time. Your coding agents work on other tickets in parallel. Each ticket must have the full system. On one machine, ports can conflict and the workspaces use the same databases. Each repository can have only one active branch in each working directory.

With localspace, you write your stack one time as a **template**. The `lo` command runs multiple **workspaces** from this template. Each workspace uses git worktrees with the branches you select. Each workspace has separate ports, databases, environment variables and HTTPS URLs. You, your reviewer and each coding agent can work in separate workspaces at the same time.

localspace runs on your machine, for development, review and tests. It does not replace the dev servers of your repositories. It starts them with the correct branch, ports and environment variables. The [scenarios](https://sanlilab.github.io/localspace/start/introduction/#scenarios) show how to use it, with the commands for each case.

![The localspace dashboard with two workspaces of one template, on main and on a feature branch](assets/dashboard.png)

## Features

- **Workspaces from one template.** A `localspace.yaml` file lists the repositories, the services and the resources. `lo up` makes the worktrees, ports, databases and environment variables, and starts all services.
- **Safe for your work.** localspace removes only the worktrees that it made. It refuses while a worktree holds unsaved work.
- **Containers and processes.** A service with a Dockerfile runs as a container. All other services run as host processes.
- **Resources for each workspace.** Postgres, Redis, MongoDB, S3 and volumes, with seeds.
- **Wiring with references.** `${orders.internal_url}` and `${orders-db.url}` resolve for each workspace and each consumer.
- **Public URLs with HTTPS.** Each exposed service gets a URL such as `https://storefront.shop-a.lo`.
- **A web dashboard.** `lo ui` shows all workspaces with logs, shells, CPU and memory.
- **Built for coding agents.** `lo skill` prints a guide for agents, and `lo mcp` serves MCP tools.
- **Plugins.** Engines, resource kinds, secret stores, proxies, commands and MCP tools, over gRPC.

## Install

localspace runs on macOS and Linux (amd64 and arm64). A Windows version (amd64 and arm64) is new and has [limits](https://sanlilab.github.io/localspace/start/install/#install-lo-on-windows): host-process services, `lo setup` and the terminals in the dashboard do not work there. Containers and resources run on Docker: OrbStack, Docker Desktop, colima or any `docker` CLI context.

With Homebrew, on macOS or Linux:

```bash
brew tap sanlilab/localspace https://github.com/sanlilab/localspace
brew install localspace
```

Without Homebrew, download the release:

```bash
os=$(uname -s | tr A-Z a-z); arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
base=https://github.com/sanlilab/localspace/releases/latest/download
curl -fsSL -O "$base/localspace_${os}_${arch}" -O "$base/checksums.txt"
shasum -a 256 --check --ignore-missing checksums.txt
mkdir -p ~/.local/bin && install -m 755 "localspace_${os}_${arch}" ~/.local/bin/localspace
ln -sf localspace ~/.local/bin/lo
```

Then run `lo setup` one time for each machine. It makes the names that end with `.lo` resolve to this machine, and it trusts the certificates of the proxy. It shows a prompt for your password through sudo. `lo self-update` replaces `lo` with the newest release, and `brew upgrade localspace` does the same for a Homebrew install. A command tells you, one time each day, when a newer release is out.

## Quick start

A template is a directory with a `localspace.yaml` file, in `~/.localspace/templates/`. This template runs a storefront and an orders API from two repositories, with a Postgres database:

```yaml
# ~/.localspace/templates/shop/localspace.yaml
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

## Use it with coding agents

Give each coding agent a separate workspace. Each agent can start services, read logs and run tests without an effect on your work.

```bash
lo skill                                           # a guide for agents; tell the agent to read it
claude mcp add --scope user localspace -- lo mcp   # or give the agent MCP tools (Claude Code)
```

The MCP server is off by default. Turn it on in the dashboard, in **Settings** and **MCP**. See [Use localspace with coding agents](https://sanlilab.github.io/localspace/guides/coding-agents/).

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
