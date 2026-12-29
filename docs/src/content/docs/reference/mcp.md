---
title: MCP tools
description: The tools that the lo MCP server offers to coding agents, with the effect and arguments of each tool.
---

`lo mcp` exposes the operations of localspace to a coding agent through the Model Context Protocol. This page describes the server and all its tools. To turn the server on and register it, see [coding agents](/localspace/guides/coding-agents/).

## Server

| Item          | Value                                                                                                               |
| ------------- | ------------------------------------------------------------------------------------------------------------------- |
| Command       | `lo mcp`                                                                                                            |
| Transport     | stdio. The agent starts `lo mcp` and talks to it on stdin and stdout.                                               |
| Server name   | `localspace`                                                                                                        |
| Default state | Off. Turn it on in **Settings** › **MCP** of the dashboard, or set `mcp: {enabled: true}` in `config.yaml`.         |
| If it is off  | `lo mcp` stops with a `conflict` error. A session that is running when you turn it off refuses every call.          |
| Tool list     | The list is fixed when the session starts. A plugin that you install after that adds its tools to the next session. |
| Instructions  | The server sends a short guide to the client when it connects.                                                      |

## Effects

Each tool has an effect. The server sends the effect to the client as an MCP annotation, and the client can use it to prompt you before a call.

| Effect   | Meaning                                                  | Annotation               |
| -------- | -------------------------------------------------------- | ------------------------ |
| reads    | The tool changes nothing. It lists, reads, and measures. | `readOnlyHint`           |
| changes  | The tool changes state, but it does not lose data.       | `destructiveHint: false` |
| destroys | The tool can delete data.                                | `destructiveHint: true`  |

A plugin tool can have no effect. The server then sends no annotation, and MCP assumes that the tool can change and destroy anything.

## Tools

In this table, a unit is a service or a resource, and an external part is an entry under `external` in the template.

| Tool                 | Effect   | Action                                                                                                                                                                                                                                                                                                                                                          | Main arguments                                                                                                                |
| -------------------- | -------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `workspaces`         | reads    | Lists all workspaces with status, sources, services (with `hostPort` and `publicUrl`), resources, and external parts. With `workspace` or `dir`, it returns one workspace. With `stats`, it returns the CPU (percent of one core) and memory (bytes) of the running units. With `snapshots`, it lists the snapshots.                                            | `workspace` or `dir`, `stats`, `snapshots`                                                                                    |
| `templates`          | reads    | Lists the templates. With `template`, or `dir` for the `.localspace.yaml` of a repository, it checks that template and starts nothing. The report contains the problems.                                                                                                                                                                                        | `template` or `dir`                                                                                                           |
| `profiles`           | reads    | Lists the profiles, with the services that each one has in each template. `all` is `true` when the whole template is in the profile. With `profile`, it returns one profile, with the services and resources that its services need, and the remote that each of these runs on.                                                                                 | `profile`                                                                                                                     |
| `guide`              | reads    | Returns the guide for agents as Markdown. `topic` `template` returns the guide to writing a template.                                                                                                                                                                                                                                                           | `topic`                                                                                                                       |
| `new_workspace_plan` | reads    | Shows what `new_workspace` and `up` need and do with the same arguments: the repositories to clone, the services and resources that start or run elsewhere, and the programs, secrets, and variables that they need. It never returns the value of a secret. It changes nothing.                                                                                | `template`, `picks`, `attrs`, `match`, `context`, `env`, `share`, `own`, `isolation`, `services`, `deps`                      |
| `new_workspace`      | changes  | Creates a workspace from a template, with all its services or only those in `services`. With `profile`, it creates a workspace of each template of the profile and returns a list. It starts nothing. Call `up` next.                                                                                                                                           | `name`, `template` or `profile`, `picks`, `attrs`, `match`, `context`, `env`, `share`, `own`, `isolation`, `services`, `deps` |
| `up`                 | changes  | Starts a workspace, or some of its services, and waits until each one is ready. With `context`, it starts every workspace of the context, each after those that it uses, and returns a list. It adds a service of `services` that the workspace does not have. It refuses if the machine has too little free memory or disk.                                    | `workspace`, `dir`, or `context`, `services`, `deps`, `anyway`                                                                |
| `down`               | changes  | Stops the services of a workspace. With `context`, it stops every workspace of the context and returns a list. It keeps the worktrees, the data, and the ports. It refuses while a running service of another workspace uses the workspace, unless `force` is true.                                                                                             | `workspace`, `dir`, or `context`, `services`, `force`                                                                         |
| `restart`            | changes  | Stops the services and starts them again.                                                                                                                                                                                                                                                                                                                       | `workspace` or `dir`, `services`                                                                                              |
| `set`                | changes  | Switches services or repositories of a workspace to other branches or checkouts, or a service or resource to a remote. It can also change the development context. It keeps the data and restarts the units that ran from them. It refuses if a worktree that it replaces holds unsaved work.                                                                   | `workspace`, `picks`, `attrs`, `context`, `deps`                                                                              |
| `remove_workspace`   | destroys | Stops a workspace, drops its resources and worktrees, deletes its logs and snapshots, and forgets it. It refuses if a worktree that localspace created holds uncommitted or unpushed work. If something cannot be deleted, the workspace is still removed, and `leftovers` in the result lists what is left.                                                    | `workspace`                                                                                                                   |
| `service`            | reads    | Returns the resolved env of a service, with secrets masked. It also returns the source of the service: branch, checkout path, unsaved work, and latest commits.                                                                                                                                                                                                 | `workspace`, `service`, `limit`                                                                                               |
| `logs`               | reads    | Returns the last lines of the logs of the services and resources, unit by unit. With `runs` and one unit, it lists the logs of the earlier runs of that unit. With `run`, it reads one of them.                                                                                                                                                                 | `workspace`, `units`, `tail`, `runs`, `run`                                                                                   |
| `exec`               | destroys | Runs a command in the directory of a service with its env, or in its container.                                                                                                                                                                                                                                                                                 | `workspace`, `service`, `command`                                                                                             |
| `checkout_plan`      | reads    | Shows the effect of `checkout`, including the aliases that it takes and the workspace that it takes them from. It changes nothing.                                                                                                                                                                                                                              | `workspace` or `dir`, `hosts`                                                                                                 |
| `checkout`           | changes  | Binds the canonical ports of the template to a workspace, and points its aliases (fixed host names) to the services of the workspace. The workspace that had them stops receiving them, and keeps running. With `hosts`, it moves only the aliases. With `release`, it removes the binding, frees the aliases, and returns the ports and aliases that it freed. | `workspace` or `dir`, `hosts`, `release`                                                                                      |
| `db_reset`           | destroys | Recreates a resource, such as a database, from its seed, or from a snapshot if you give `snapshot`. Its data is lost.                                                                                                                                                                                                                                           | `workspace`, `resource`, `snapshot`                                                                                           |
| `snapshot`           | changes  | Saves the data of the resources of a workspace under a name. The resources must be running. A resource of a kind that cannot be saved is listed as skipped.                                                                                                                                                                                                     | `workspace` or `dir`, `name`, `resources`                                                                                     |

:::note
`exec` has the effect destroys because the command can delete anything in the service.
:::

## Arguments

The arguments of a call are in a JSON object. The server checks them against the schema of the tool.

| Argument    | Type            | Meaning                                                                                                                                                                                                                                                                   |
| ----------- | --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `workspace` | string          | The name of the workspace.                                                                                                                                                                                                                                                |
| `dir`       | string          | A directory in a git worktree of a repository with `.localspace.yaml`. It selects the workspace that has the name of the branch. Use it when you give no `workspace`. For `templates`, it is a repository or its `.localspace.yaml` file. Give it in place of `template`. |
| `services`  | list of strings | Only these services, and the units that they use. All services when the list is empty. For `new_workspace`, the services that the workspace gets.                                                                                                                         |
| `deps`      | string          | What to do when a service needs one that the workspace does not have. `with` adds it too, and `without` continues without it. If it is empty, the tool refuses and names the missing services. With `profile`, an empty value adds it too.                                |
| `force`     | boolean         | `down` only. Stop the workspace even though a running service of another workspace uses it. Use it only after the user agrees.                                                                                                                                            |
| `anyway`    | boolean         | Start even though the machine has less free memory or disk than the workspace uses on average. Use it only after the user agrees.                                                                                                                                         |
| `name`      | string          | The name of the new workspace, of the context of the workspaces that `profile` creates, or of the snapshot that `snapshot` saves. When it is empty, the name is the time.                                                                                                 |
| `template`  | string          | The name of the template. `new_workspace` takes it or `profile`.                                                                                                                                                                                                          |
| `profile`   | string          | The name of a [profile](/localspace/guides/profiles/). `new_workspace` takes it in place of `template`, `services`, and `context`.                                                                                                                                        |
| `topic`     | string          | The guide to read. Empty returns the guide to using localspace. `template` returns the guide to writing a template.                                                                                                                                                       |
| `picks`     | object          | A branch or a checkout path for each service or repository, or `remote:<name>` or a URL for a service or resource that runs elsewhere. `new_workspace` uses the default of the template for the others.                                                                   |
| `attrs`     | object          | The attributes of the remote of a service or resource, for example `{"booking": {"api_key": "..."}}`. A value can be `${secret:path}`.                                                                                                                                    |
| `match`     | string          | A word. `new_workspace` selects the one branch of each repository that has the word in its name, and uses the word as the development context. With `profile`, the context is `name`.                                                                                     |
| `context`   | string          | The development context of the workspace, such as a ticket key. See [match by development context](/localspace/guides/linked-workspaces/#match-by-development-context). For `set`, an empty string clears the context. `up` and `down` take every workspace of it.        |
| `env`       | object          | The value of a variable for a service, as `{"service": {"KEY": "value"}}`. It overrides the value of the template.                                                                                                                                                        |
| `share`     | list of strings | The services that use a shared instance.                                                                                                                                                                                                                                  |
| `own`       | list of strings | The services that the template shares, but that this workspace runs itself.                                                                                                                                                                                               |
| `isolation` | object          | The isolation of a resource, as `{"resource": "instance"}` or `{"resource": "database"}`.                                                                                                                                                                                 |
| `service`   | string          | The name of the service.                                                                                                                                                                                                                                                  |
| `resource`  | string          | The name of the resource, such as a database.                                                                                                                                                                                                                             |
| `units`     | list of strings | The services and resources to read. All when empty.                                                                                                                                                                                                                       |
| `stats`     | boolean         | `workspaces` only. Return the CPU and memory of the running units, of `workspace` or of all workspaces.                                                                                                                                                                   |
| `snapshots` | boolean         | `workspaces` only. List the snapshots of `workspace`, or of all workspaces.                                                                                                                                                                                               |
| `snapshot`  | string          | `db_reset` only. Restore the resource from this snapshot, not from its seed.                                                                                                                                                                                              |
| `resources` | list of strings | `snapshot` only. Save only these resources. All when the list is empty.                                                                                                                                                                                                   |
| `runs`      | boolean         | `logs` only. List the earlier runs of the one unit in `units`.                                                                                                                                                                                                            |
| `run`       | string          | `logs` only. The ID of one earlier run of the one unit in `units`.                                                                                                                                                                                                        |
| `hosts`     | boolean         | `checkout` and `checkout_plan` only. Move only the aliases, not the ports.                                                                                                                                                                                                |
| `release`   | boolean         | `checkout` only. Remove the binding of the canonical ports and free the aliases. Give no workspace with it.                                                                                                                                                               |
| `tail`      | integer         | The number of last lines to return. The default is `50` for each unit, and `200` for one earlier run.                                                                                                                                                                     |
| `limit`     | integer         | The number of latest commits. The default is `10`.                                                                                                                                                                                                                        |
| `command`   | list of strings | The program and its arguments. The server does not run them through a shell.                                                                                                                                                                                              |

A tool that lists `workspace` or `dir` in the tools table takes one of the two. `up` and `down` also take `context` in their place. If you give none, the tool returns `invalid`.

## Results

A tool returns its result as JSON text. An empty list is `[]`. These rules apply to specific tools:

- `up` and `restart` send each step as a progress notification, if the client gives a progress token.
- `logs` and `exec` remove color codes from the output.
- `exec` returns `exitCode`, `stdout`, and `stderr`. It keeps the last 32 KiB of each output. If it cuts the start, the output starts with `[first <n> bytes cut]`.
- `exec` gives the command an empty stdin.
- `workspaces` with `stats` and `workspace` returns only the units of that workspace.

## Errors

A failed call returns an error result, with the same JSON that `lo --json` prints:

```json
{ "error": { "code": "not_found", "message": "..." } }
```

The codes are `invalid`, `not_found`, `conflict`, and `unavailable`. See [errors](/localspace/reference/errors/).

If `up` refuses because of the start guard, the code is `conflict`. The message instructs the agent to ask the user for a decision, and to call `up` again with `anyway: true` only if the user agrees.

## Plugin tools

A plugin can add tools. They have the same form as the tools on this page, and they appear in the **MCP** section of the dashboard with the name of the plugin. A plugin cannot give a tool the name of a built-in `lo` tool. See [write a plugin](/localspace/plugins/write/).
