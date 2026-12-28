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
    <a href="https://localspace.sanlilab.dev/docs/">Documentation</a> ·
    <a href="#install">Install</a> ·
    <a href="#quick-start">Quick start</a> ·
    <a href="#use-it-with-coding-agents">Coding agents</a>
  </p>
</div>

https://github.com/user-attachments/assets/cd04e8f7-ee69-48e4-9a64-2e47b143588e

## Overview

You work on several tickets at the same time, and your coding agents work on other tickets in parallel. Each ticket needs the full system. On one machine, that causes problems: ports conflict, every copy uses the same databases, and a repository can have only one active branch in each working directory.

With localspace, you describe your stack once, as a **template**. The `lo` command runs any number of **workspaces** from that template. Each workspace uses git worktrees with the branches that you select, and it has its own ports, databases, environment variables, and HTTPS URLs. You, your reviewer, and each coding agent can work in separate workspaces at the same time.

localspace runs on your machine, for development, review, and testing. It does not replace the dev servers of your repositories. It starts them with the right branch, ports, and environment variables. The [scenarios](https://localspace.sanlilab.dev/docs/start/introduction/#scenarios) show how to use it, with the commands for each case.

![The localspace dashboard with two workspaces of one template, on main and on a feature branch](assets/dashboard.png)

## Features

- **Workspaces from one template.** A `localspace.yaml` file lists the repositories, services, and resources. `lo up` creates the worktrees, ports, databases, and environment variables, then starts all services.
- **Safe for your work.** localspace removes only the worktrees that it created. It refuses to remove a worktree that holds unsaved work.
- **Containers and processes.** A service with a Dockerfile runs as a container. All other services run as host processes.
- **Profiles for big systems.** A service lists the jobs that it is for. `lo new shop-a --profile checkout --up` starts the services of that job and what they need, from one or more templates.
- **Resources for each workspace.** Postgres, Redis, MongoDB, S3, and volumes, with seeds.
- **Wiring with references.** `${orders.internal_url}` and `${orders-db.url}` resolve for each workspace and each consumer.
- **Public URLs with HTTPS.** Each exposed service gets a URL such as `https://storefront.shop-a.lo`.
- **A web dashboard.** `lo ui` shows all workspaces with logs, shells, CPU, and memory.
- **Built for coding agents.** `lo skill` prints a guide for agents, and `lo mcp` serves MCP tools.
- **Plugins.** Engines, resource kinds, secret stores, proxies, commands, and MCP tools, over gRPC.

## Install

localspace runs on macOS and Linux (amd64 and arm64). The Windows version (amd64 and arm64) is new and has [limits](https://localspace.sanlilab.dev/docs/start/install/#install-lo-on-windows): host-process services, `lo setup`, and the terminals in the dashboard do not work there. Containers and resources run on Docker: OrbStack, Docker Desktop, colima, or any other `docker` CLI context.

To install with Homebrew, on macOS or Linux, run these commands:

```bash
brew tap sanlilab/localspace https://github.com/sanlilab/localspace
brew install localspace
```

To install without Homebrew, run the install script. It downloads the release for your machine, checks it against `checksums.txt`, and installs `localspace` and the `lo` link into `~/.local/bin`:

```sh
curl -fsSL https://raw.githubusercontent.com/sanlilab/localspace/main/docs/public/install.sh | sh
```

To read the script before you run it, open [`install.sh`](docs/public/install.sh). To install into a different directory, put `LOCALSPACE_BIN_DIR=<dir>` before `sh`.

Then run `lo setup` once for each machine. It makes names that end with `.lo` resolve to this machine, and it makes your system trust the certificates of the proxy. It asks for your password through sudo.

To update, run `lo self-update`, which replaces `lo` with the newest release. For a Homebrew install, run `brew upgrade localspace` instead. Once a day, a command tells you when a newer release is out.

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

Create two workspaces from the template, then start, open, stop, and remove one of them:

```bash
lo new shop-a --template shop                                   # all services on main
lo new shop-b --template shop storefront=feature/new-checkout   # the storefront from a branch
lo up shop-a                  # worktrees, ports, databases, environment variables, then waits until ready
lo ls                         # all workspaces, their sources and URLs
lo open shop-a storefront     # the public URL of the storefront in the browser
lo down shop-a                # stop, and keep the worktrees and data
lo rm shop-a                  # remove everything, unless a worktree holds unsaved work
```

## Use it with coding agents

Give each coding agent its own workspace. Each agent can then start services, read logs, and run tests without affecting your work.

```bash
lo skill                                           # a guide for agents, which you tell the agent to read
claude mcp add --scope user localspace -- lo mcp   # or give the agent MCP tools (Claude Code)
```

The MCP server is off by default. To turn it on, open **Settings**, then **MCP**, in the dashboard. See [Use localspace with coding agents](https://localspace.sanlilab.dev/docs/guides/coding-agents/).

## Documentation

The documentation is at [localspace.sanlilab.dev/docs](https://localspace.sanlilab.dev/docs/).

- [Get started](https://localspace.sanlilab.dev/docs/start/introduction/): install localspace and run a first workspace.
- [Guides](https://localspace.sanlilab.dev/docs/guides/templates/): templates, branches, profiles, resources, public URLs, secrets, the dashboard, and coding agents.
- [Reference](https://localspace.sanlilab.dev/docs/reference/template/): the template format, references, machine settings, files, error codes, MCP tools, and all commands.
- [Plugins](https://localspace.sanlilab.dev/docs/plugins/write/): how to write a plugin.
- [Concepts](https://localspace.sanlilab.dev/docs/concepts/how-it-works/): how workspaces work, the safety rules, the architecture, and the glossary.
- [Contributing](https://localspace.sanlilab.dev/docs/contribute/develop/): build, test, and release localspace.

## License

[MIT](LICENSE)
