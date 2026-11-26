# Glossary

| Term | Meaning |
| --- | --- |
| Template | YAML definition of a system: services, repos, resources, references, defaults. |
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
| Public URL | How the browser reaches an exposed service: a public port or a `*.localhost` proxy URL. |
| Canonical ports | The ports a template's services use when there is only one copy (3000, 5432); bound by `lo checkout`. |
| Seed | Data a resource starts from: a dump file or a template database. |
| Core | localspace's own logic: templates, sources, ports, references, env, state, safety. |
| Engine | What runs a service: Docker or Podman for `run: container`, the built-in `native` supervisor or pm2 for `run: process`. Chosen per machine for each run kind, pinned per workspace. |
| Extension point | A core interface with built-in implementations that plugins can add to: `Engine`, `Proxy`, `Secret`, `Resource`. |
| Machine settings | `~/.config/localspace/config.yaml`: the user's engine for each run kind, proxy, secret store and port range. |
| Plugin | An executable `lo-plugin-<name>` in `~/.localspace/plugins/`, run out of process over gRPC, that provides engines, proxies, secret stores or resource kinds. |
| Provider | The built-in or plugin that implements a given engine, proxy, secret store or resource kind. |
