---
title: Glossary
description: The terms that localspace uses, with one meaning for each term.
---

This page defines the terms that localspace uses. Each term has the same meaning in the documentation, in the dashboard, and in the code.

## Workspaces

| Term          | Meaning                                                                                                                                                                                                                       |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Template      | A directory with a `localspace.yaml` file. The file lists the repositories, services, resources, references, and defaults of a system. The name of the directory is the name of the template.                                 |
| Workspace     | A named copy of a template. It has its own sources, ports, resources, and environment variables.                                                                                                                              |
| Service       | One process or one container of a template. Its key in the template identifies it, for example `orders`.                                                                                                                      |
| Resource      | A stateful dependency that localspace creates for each workspace, for example a Postgres database, a Redis server, or a volume.                                                                                               |
| Unit          | A service, or the server of a resource, that an engine runs as a container or as a host process.                                                                                                                              |
| Profile       | A name for the services that one piece of work needs, from one or more templates. A service lists its profiles in its template, or the template lists them for all its services. `lo new --profile` creates their workspaces. |
| Context       | The name of the piece of work that a workspace belongs to, such as a ticket key. An external part with `context: same` finds the workspace of another template that has the same context.                                     |
| Template mode | The mode of a workspace that `lo new --template` creates. Its services come from many repositories and many sources.                                                                                                          |
| Worktree mode | The mode of a workspace that `lo up` creates in a git worktree of a repository that has a `.localspace.yaml` file. The workspace has one source and is named after the branch.                                                |

## Sources

| Term           | Meaning                                                                                                                                                                     |
| -------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Source         | The place where the code of a service comes from in a workspace. It is a ref, a worktree of the user, or a path.                                                            |
| Ref            | The git branch, tag, or commit that a source uses. A branch is the most common ref.                                                                                         |
| Default ref    | The ref that a service uses when nobody selects one. The `ref` of the repository in the template sets it. Without that, the `defaults.ref` key sets it, for example `main`. |
| Owned worktree | A git worktree that localspace created for a workspace. It is the only kind of worktree that localspace removes, and only when nothing else uses it.                        |

## Wiring

| Term             | Meaning                                                                                                                                                                                                                                                  |
| ---------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Reference        | A `${...}` placeholder in a template. localspace resolves it for each workspace, for example `${orders.internal_url}`.                                                                                                                                   |
| Internal URL     | The address that one service uses to reach another service. Containers use the name of the service. Host processes use `127.0.0.1:<port>`.                                                                                                               |
| Public URL       | The address that a browser uses to reach an exposed service. It is a host name of the proxy, such as `storefront.shop-a.lo`. In IP mode, it is an address and the host port of the service.                                                              |
| Canonical ports  | The ports that the services of a template use when only one copy runs, for example 3000 and 5432. `lo checkout` binds them to one workspace.                                                                                                             |
| Alias            | A fixed host name, such as `sso.acme.com`, that a service lists in `aliases`. Only one workspace answers it at a time. `lo checkout` points it to a workspace.                                                                                           |
| Remote           | A deployment of a service or a resource that runs somewhere other than this machine. It is given as a URL, and the service or resource lists it in `remotes`. localspace does not start or stop it. Each workspace selects the local copy or one remote. |
| External         | A part that the services use but that is outside the workspace, with no service or resource in the template. It is declared in the top-level `external` field. It is one remote, or a list of sources.                                                   |
| Source of a part | One place where an external part can come from. It is either a workspace source, which is a service of another workspace on this machine, or a remote source. The first available source wins.                                                           |
| Linked part      | An external part that resolved to a service of another workspace. The workspace of that service stays separate. localspace starts it when the part has `start: true`.                                                                                    |
| Pin              | The choice of one workspace for an external part, set with `lo set <workspace> <part>=workspace:<name>`. The choice `auto` removes the pin.                                                                                                              |

## Resources

| Term            | Meaning                                                                                                                                                                                                           |
| --------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Seed            | The data that a resource starts from. It is a dump file, a command of a service, or a template database.                                                                                                          |
| Isolation       | The way a resource is kept separate in each workspace. With `instance`, the workspace has its own server for the resource. With `database`, the workspace has its own database on a server that workspaces share. |
| Shared instance | One running copy of a service, at one ref, that many workspaces use. The shared instance keeps its data. The data does not belong to any workspace.                                                               |

## Machine

| Term             | Meaning                                                                                                                                                                                |
| ---------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Machine settings | The `~/.localspace/config.yaml` file. It sets the engines, the proxy, the secret store, and the port range of the user.                                                                |
| localspace home  | The directory where localspace keeps its files: machine settings, templates, worktrees, state, logs, plugins, and secrets. It is `~/.localspace`, or `$LOCALSPACE_HOME` if you set it. |
| Supervisor       | The loop that restarts a service that exited, and checks the health of a service. One supervisor runs on a machine. `lo ui`, `lo mcp`, and `lo supervise` start it.                    |
| Health           | The result of the checks of a running service: `healthy` or `unhealthy`. A service has it when its template has `health`.                                                              |

## Architecture

| Term            | Meaning                                                                                                                                                                                                                           |
| --------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Kernel          | The small center that all modules connect to. It has the command tree, the injector, and the lifecycle of the services. It has no business logic.                                                                                 |
| Contract        | The Go package `internal/contract`. It has the interfaces, the data types, and the errors that the core, the modules, the CLI, and the API of the dashboard share.                                                                |
| Module          | A Go package in the binary of `lo` that connects to the kernel. It provides services to other modules and can add commands. Examples are `core`, `engine.docker`, and `ui`.                                                       |
| Core            | The module that plans and runs workspaces. It has the planner, the orchestrator, the reconciler, the state, and the safety rules. It reaches all other modules through the kernel.                                                |
| Engine          | The part that runs units. The `docker` engine runs containers. The `native` engine or the pm2 plugin runs host processes. The machine settings select one engine for each run kind, and each workspace keeps its selection.       |
| Extension point | A contract interface that has built-in implementations and that plugins can implement too. The extension points are `Engine`, `Resource`, `Proxy`, `Secret`, and `Tool`.                                                          |
| Keeper          | A part of `lo` that keeps something for each workspace, such as its logs or its snapshots. The core tells a keeper when a workspace stops and when `lo rm` removes it. See [keepers](/localspace/concepts/architecture/#keepers). |
| Plugin          | An executable `lo-plugin-<name>` in `~/.localspace/plugins/`. It runs as a separate process and talks to `lo` over gRPC. It can provide engines, proxies, secret stores, resource kinds, commands, and MCP tools.                 |
| Provider        | The built-in part, or the plugin, that implements one engine, one proxy, one secret store, one resource kind, or one MCP tool.                                                                                                    |
