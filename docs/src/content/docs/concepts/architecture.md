---
title: Architecture
description: The parts of localspace, how they connect, and the points where a plugin can add behavior.
---

This page is for contributors and plugin authors. It explains how the code of localspace is organized and how its parts talk to each other. For the terms, see the [glossary](/localspace/concepts/glossary/).

## Overview

`lo` is one binary, built from a small kernel and a set of modules. The core is the module that does the work. The CLI, the dashboard, and the MCP server are three front ends for the same core.

```mermaid
flowchart TB
  subgraph front["Front ends"]
    cli["cli module: the commands"]
    ui["ui module: dashboard and API"]
    mcp["mcp module: tools for agents"]
  end
  kernel{{"kernel: command tree and injector"}}
  core["core module: contract.Core"]
  subgraph providers["Providers"]
    engines["engine.docker, engine.native"]
    resources["resource.postgres, redis, mongo, s3, volume"]
    proxy["proxy.caddy"]
    secret["secret.file"]
  end
  host["pluginhost module"]
  plugins["lo-plugin-name processes"]
  cli --> kernel
  ui --> kernel
  mcp --> kernel
  kernel --> core
  core --> kernel
  kernel --> providers
  kernel --> host
  host -- "gRPC" --> plugins
```

## Kernel

The kernel is in `internal/kernel`. It has no business logic. It does three jobs:

- It builds the command tree of the CLI. Each module can add commands.
- It holds the injector, a dependency injection container from `github.com/samber/do`. Modules give their services to the injector, and read the services of other modules from it by name.
- It runs the lifecycle of the services. A service is built the first time a command reads it. After each command, the kernel shuts down the services that the command built.

Before any command runs, `kernel.New` refuses a module that is registered twice, a service that is given twice, and a command that two modules claim.

The kernel also prints the results and the errors of the commands. A command returns a value, and the kernel prints it as text, or as JSON with `--json`. When a command returns an error, the kernel writes it on one line to the standard error. With `--json`, the kernel also writes `{"error": {"code", "message"}}` to the standard output. The exit code is 1 when a command fails and 2 when the command line is incorrect.

Some results are a failure although the command did its work. For example, `lo rm` removes a workspace but cannot delete one of its log directories. The kernel prints the result first, then fails the command with the error on the standard error. With `--json`, the standard output then holds only the result, so it stays one JSON document.

## Modules

A module is a Go package that implements `kernel.Module`. It has a name and a `Register` function. `Register` runs every time `lo` starts, so it does no input or output. It only declares services, commands, and checks for `lo doctor`. The `pluginhost` module is the only exception.

Modules do not import each other. A module reaches another module through the injector, by a name such as `engine.docker`. The name has the form `<point>.<provider>`. The linter enforces this rule: the core cannot import `internal/modules`.

`cmd/localspace/builtin.go` lists the built-in modules, grouped by kind: foundation, secrets, engines, resources, proxies, and surfaces. Each kind has its own function. A new module goes into the function of its kind. The list is in `cmd/localspace` because the modules do not import each other, so the binary is the only place that knows all of them.

| Module          | Package                            | Task                                                                                                         |
| --------------- | ---------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| `config`        | `internal/config`                  | Gives the other modules the localspace home and the machine settings, as the services `home` and `settings`. |
| `core`          | `internal/core`                    | Plans, starts, and stops workspaces. It keeps the state in the service `store`.                              |
| `cli`           | `internal/modules/cli`             | The commands of `lo`. Each command calls the core and returns the result for the kernel to print.            |
| `secret.file`   | `internal/modules/secret/file`     | The secret store. It keeps one file for each secret.                                                         |
| `engine.docker` | `internal/modules/engine/docker`   | Runs containers with the `docker` CLI of the user.                                                           |
| `engine.native` | `internal/modules/engine/native`   | Runs host processes in a process group.                                                                      |
| `resource.*`    | `internal/modules/resource/<kind>` | The resource kinds `postgres`, `redis`, `mongo`, `s3`, and `volume`.                                         |
| `proxy.caddy`   | `internal/modules/proxy/caddy`     | The proxy for the public URLs. It runs Caddy in a container.                                                 |
| `ui`            | `internal/modules/ui`              | The dashboard and its HTTP API.                                                                              |
| `mcp`           | `internal/modules/mcp`             | The MCP server and its tools.                                                                                |
| `pluginhost`    | `internal/modules/pluginhost`      | Finds the plugins and runs them.                                                                             |

`cmd/localspace/main.go` adds the `pluginhost` module after the built-in modules. A plugin cannot claim the name of a built-in module.

To list the modules of your `lo` with the providers, commands, and checks of each, run [`lo module ls`](/localspace/reference/cli/lo-module-ls/).

`lo self-update` is not a module. The `cli` and `ui` modules call the package `internal/selfupdate`, which replaces `lo` and the installed plugins with the newest release.

## Contract

The package `internal/contract` holds the interfaces, data types, and errors that all parts share. The data is plain, with JSON tags. The `--json` output of the CLI and the responses of the API are these same values, so the CLI and the API use the same shapes.

The most important interface is `contract.Core`. It has `New`, `Up`, `Down`, `Remove`, `Logs`, and the other operations. The CLI, the dashboard, and the MCP server all call it, and each front end shows the result in its own form.

Errors have one of four codes. The core creates them with `contract.Errorf`.

| Code          | Meaning                                                     |
| ------------- | ----------------------------------------------------------- |
| `invalid`     | The request or the template is incorrect.                   |
| `not_found`   | A workspace, template, service, or resource does not exist. |
| `conflict`    | The state refuses the request.                              |
| `unavailable` | Something that localspace uses does not answer.             |

## Core

The core is in `internal/core`. It returns contract values and does not print. These parts do its work:

- The template loader and checker, in `internal/core/template`, read `localspace.yaml`.
- The planner selects the sources, engines, and isolation of a new workspace.
- The orchestrator runs `up`, `down`, and `rm`. See [how it works](/localspace/concepts/how-it-works/).
- The reconciler compares the state with the machine before each read.
- The state is a SQLite database, `localspace.db` in the localspace home, with a lock for each workspace. The code is in `internal/core/state`.
- The safety rules decide what localspace can remove. See [safety](/localspace/concepts/safety/).

The core reaches the providers only through the injector. For example, it reads `engine.<name>` to get the engine that the workspace keeps.

## Keepers

Some parts of `lo` keep something for each workspace and each shared instance, such as its logs, its snapshots, or its usage history. Such a part is a keeper. A keeper must hear when a workspace stops and when it goes. The interfaces are in `internal/contract/keeper.go`.

| Interface               | Method     | When the core calls it                                                                                                        |
| ----------------------- | ---------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `contract.Keeper`       | `Forget`   | After `lo rm` removed the units, resources, and worktrees. The keeper deletes what it keeps for the workspace.                |
| `contract.Releaser`     | `Release`  | Before `lo rm` removes anything. An error refuses the removal, also with `--force`. Optional.                                 |
| `contract.StopObserver` | `Stopping` | Before `lo down`, `lo restart`, `lo restore`, `lo set`, and `lo rm` stop units. The keeper can take a last measure. Optional. |

An error from `Forget` does not stop the removal. `lo rm` removes the workspace, prints the result with the error as a leftover, and then fails. `Stopping` cannot keep a unit from stopping.

A module provides a keeper as the service `keeper.<name>`, with `contract.Keeper` as the type of the service. The core has four keepers of its own: usage, checkouts, snapshots, and logs. For each step, the core calls the keepers of the modules first, by name, and then its own. The core holds the lock of the workspace while a keeper runs. A step can run again for the same workspace, for example after a removal that was refused, so a keeper must accept a second call. Plugins cannot provide keepers.

## Extension points

An extension point is a contract interface that has built-in implementations and that plugins can implement too. The injector name of a provider is `<point>.<name>`.

| Extension point | Interface           | Injector name     | Built-in providers                           |
| --------------- | ------------------- | ----------------- | -------------------------------------------- |
| Engine          | `contract.Engine`   | `engine.<name>`   | `docker`, `native`                           |
| Resource        | `contract.Resource` | `resource.<kind>` | `postgres`, `redis`, `mongo`, `s3`, `volume` |
| Proxy           | `contract.Proxy`    | `proxy.<name>`    | `caddy`                                      |
| Secret          | `contract.Secret`   | `secret.<name>`   | `file`                                       |
| Tool            | `contract.Tool`     | `tool.<name>`     | The tools of `lo mcp`                        |

The machine settings select the engine for each run kind, the proxy, and the secret store. A template selects a resource kind with the `kind` field.

A provider can also implement optional interfaces. The core checks for each one and works without it:

| Interface                 | Implemented by | What it adds                                                   |
| ------------------------- | -------------- | -------------------------------------------------------------- |
| `contract.Stater`         | Engine         | CPU and memory in `lo stats` and in the dashboard.             |
| `contract.Limiter`        | Engine         | How the engine holds a service to its `limits`.                |
| `contract.Exiter`         | Engine         | The exit code of a unit, which a `oneshot` service needs.      |
| `contract.VolumeSizer`    | Engine         | The size of the volumes of the engine.                         |
| `contract.VolumeArchiver` | Engine         | The save and restore of a volume for a snapshot.               |
| `contract.Snapshotter`    | Resource       | The save and restore of the data of a resource for a snapshot. |
| `contract.Versioned`      | Resource       | The default version of the resource kind.                      |
| `contract.ProxyRemover`   | Proxy          | The removal of the proxy, which `lo proxy restart` needs.      |

The SDK supports only `Stater` and `Limiter`. See [what a plugin cannot provide yet](/localspace/plugins/write/#what-a-plugin-cannot-provide-yet).

## Plugins

Plugins are experimental. A plugin is an executable named `lo-plugin-<name>` in `~/.localspace/plugins/`. It runs as a separate process, so a fault in a plugin does not stop `lo`. `lo` and the plugin talk over gRPC with HashiCorp go-plugin. The protocol is in `api/localspace/plugin/v1/plugin.proto`, and the Go module `sdk` implements it.

When `lo` starts, the `pluginhost` module reads the description of each plugin. The description lists the providers, commands, and tools of the plugin. The module caches the description by the size and modification time of the file, so starting `lo` does not run a plugin that did not change. The plugin process starts when a command first uses it, and it stops when the command ends. `lo` does not use a plugin that cannot describe itself, or that claims a name that `lo` or another plugin has. `lo plugin ls` and `lo doctor` say why. A call without a context waits at most 5 seconds for the plugin, so a plugin that does not answer cannot hold a command.

The plugin gives its providers to the injector with the same names as the built-in providers. The core does not know whether a provider is built in or comes from a plugin.

To write a plugin, read [Write a plugin](/localspace/plugins/write/).

## Rules for contributors

Follow these rules when you change the code:

- Keep business logic in the core. The kernel and the modules have none.
- Do not print in the core. Return a value or an error, and let the front end show it.
- Return `contract.Errorf` errors with the code that matches the failure.
- If more than one module uses a new interface, put it in `internal/contract`.
- Do not import a module from the core or from another module. Use the injector.

For the build and test commands, read [Develop localspace](/localspace/contribute/develop/).
