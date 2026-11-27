# Glossary

| Term | Meaning |
| --- | --- |
| Template | A directory holding `localspace.yaml`: services, repos, resources, references, defaults. Its name is the directory's name. |
| Service | One process or container of a template, identified by a key such as `booking`. |
| Resource | A stateful dependency created per workspace: Postgres database, Redis DB, container volume. |
| Workspace | A named, running copy of a template with its own sources, ports, resources and env. |
| Source | Where a service's code comes from in a workspace: a ref, an existing worktree, or a path. |
| Default ref | The ref a service uses when nothing else is chosen; `defaults.ref` in the template (`develop`). |
| Owned worktree | A worktree localspace created for a workspace; the only kind it may remove. |
| Worktree mode | `lo up` inside a git worktree of a repo with `.localspace.yaml`: a single-source workspace named after the branch. |
| Template mode | `lo new --template`: a workspace whose services come from several repos and sources. |
| Reference | A `${...}` placeholder in a template, resolved per workspace (`${booking.internal_url}`). |
| Internal URL | How one service reaches another: by service name between containers, by `127.0.0.1:<port>` from host processes. |
| Public URL | How the browser reaches an exposed service: a proxy host name under the configured domain (`booking.shop-a.lo`) or, in ip mode, an address and the service's own host port. |
| Canonical ports | The ports a template's services use when there is only one copy (3000, 5432); bound by `lo checkout`. |
| Seed | Data a resource starts from: a dump file or a template database. |
| Isolation | How a resource is separated per workspace: `instance` (its own server, run like a service) or `database` (its own database on a shared server). The user's choice, pinned per workspace. |
| Shared instance | One running copy of a service, at one ref, used by several workspaces that chose `--share`; its data belongs to it, not to any workspace. |
| Kernel | The small center every part plugs into: module registry, command tree (the bare CLI), event bus, lifecycle. No business logic. |
| Contract | `internal/contract`: the interfaces, data types and errors shared by the core, the modules, the CLI and the dashboard's API. Plain data with JSON tags, no formatting. |
| Module | A Go package compiled into the binary that plugs into the kernel, provides services and may add CLI commands: `core`, `engine.docker`, `ui`, `pluginhost`. |
| Core | The orchestration module: planner, orchestrator, reconciler, state, safety. Reaches everything else through the kernel. |
| Engine | What runs a service: Docker or Podman for `run: container`, the built-in `native` supervisor or pm2 for `run: process`. Chosen per machine for each run kind, pinned per workspace. |
| Extension point | A contract interface in `internal/contract` with built-in implementations that plugins can add to: `Engine`, `Proxy`, `Secret`, `Resource`. |
| Machine settings | `~/.config/localspace/config.yaml`: the user's engine for each run kind, proxy, secret store and port range. |
| Plugin | An executable `lo-plugin-<name>` in `~/.localspace/plugins/`, run out of process over gRPC, that provides engines, proxies, secret stores or resource kinds, and may add CLI commands. |
| Provider | The built-in or plugin that implements a given engine, proxy, secret store or resource kind. |
