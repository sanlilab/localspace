---
title: How it works
description: The life of a workspace, from lo new to lo rm, and what lo up does, in order.
---

A workspace has a short life that four commands control: `lo new`, `lo up`, `lo down`, and `lo rm`. This page explains what each command does and in which order. Use it to understand the output of `lo` and to find the reason for a failure.

```mermaid
flowchart LR
  new["lo new<br/>record the workspace"] --> created(["created"])
  created --> up["lo up<br/>make and start"]
  up --> running(["up / partial"])
  running --> down["lo down<br/>stop"]
  down --> stopped(["down"])
  stopped --> up
  running --> rm["lo rm<br/>remove"]
  stopped --> rm
  created --> rm
  rm --> gone(["removed"])
```

## The records of lo new

Without `--up`, `lo new` records a workspace and starts nothing. It does not create a worktree, a container, or a process. The command saves these records:

1. The name of the workspace, a short random ID, and a slug of the name. The slug is the name in a form that is safe for host names and file names.
2. The template, and the mode of the workspace: `template` for `lo new`, `worktree` for `lo up` in a git worktree.
3. One source for each repository that a service uses. A source is the branch or checkout that the workspace uses for that repository. `lo new` fetches `origin` of each repository, then selects the ref. It uses the ref that you give, the branch that `--match` finds, or the default ref of the template.
4. One unit for each service and for each resource server. A unit is something that an engine runs, and an engine is the part of localspace that runs containers or host processes. Each unit keeps the engine that the machine settings select at that moment. A resource keeps its isolation.
5. The `--env` overrides and the shared instances that the workspace uses.

The workspace then has the status `created`. If the template has errors, a ref is unknown, or the name is taken, the command stops before it records anything. A name is taken when another workspace has it, when a shared instance has the same slug, or when a log or worktree directory of the slug is still on the disk. See [directory names](/localspace/reference/files/#directory-names).

## The actions of lo up

`lo up` makes the workspace run. It holds a lock on the workspace, so two commands cannot change the same workspace at the same time. The sections that follow describe the actions in the order in which they happen.

```mermaid
sequenceDiagram
  participant U as lo up
  participant S as State
  participant G as Git
  participant E as Engines
  participant P as Proxy
  U->>S: lock the workspace, compare the state with the machine
  U->>S: check the memory and the disk
  U->>S: record new units, set the status to starting, allocate ports
  U->>G: make or reuse a worktree for each source
  U->>E: start shared instances, then the resources
  loop each service, in dependency order
    U->>U: resolve the environment variables
    U->>E: run setup and seed commands, then start the unit
    U->>U: wait until the unit is ready
  end
  U->>P: apply the routes of the public URLs
  U->>S: set the status to up, partial or down
```

### Before anything starts

1. `lo up` locks the workspace and compares the records with the machine. An engine can report that a unit stopped, or a worktree can be gone. If a source directory is gone, the status is `broken`, and `lo up` stops and prints the command that repairs it.
2. `lo up` compares the memory and disk that the units need with the free memory and free disk of the machine. For the need of a unit, it uses the average of the earlier runs. If the machine is short, `lo up` shows a prompt. To start without the prompt, use `--yes`. Without a terminal, `lo up` cannot ask, so it stops with an error. A coding agent gets the same refusal from the `up` tool.
3. `lo up` adds the units that were added to the template after `lo new`, in the same way as `lo new`: with the source of a new repository, or on the default remote. Then it sets the status to `starting`.
4. `lo up` allocates a host port for each unit that listens. The port comes from the range in the machine settings. It is free on the machine at that moment, and no other workspace holds it. The workspace keeps the port until `lo rm`.

### Sources

For each source, `lo up` creates a git worktree in the localspace home, in `worktrees/<workspace>/<repository>`. The machine setting [`dirs`](/localspace/reference/config/#dirs) can change this directory. If `lo up` created the worktree in an earlier run, it reuses it.

A worktree that localspace created is an owned worktree, and localspace removes only owned worktrees. In these cases, the worktree is different:

- If one of your own worktrees already has the branch, `lo up` does not create a copy. The service runs from your worktree, which localspace did not create.
- If another workspace runs the same branch, both use the worktree of the first one. It stays until the last of them is removed.
- A source that uses the default ref is a snapshot with no branch. `lo up` moves the snapshot to the current commit of `origin`, but only if the snapshot has no unsaved work.
- In worktree mode, the service runs from the worktree where you ran `lo up`. localspace did not create that worktree.

### Resources, shared instances and services

`lo up` starts things in this order:

1. The shared instances that the workspace uses, in reference order. With `--service`, it starts only the shared instances that the selected services need: the entries in their `depends_on`, or, for a service without `depends_on`, the services that it references.
2. The resources, in alphabetical order.
3. The services. A service starts after the entries in its `depends_on`. A service without `depends_on` starts after the services that it references.

How a resource starts depends on its isolation. A resource with `instance` isolation starts its own server. A resource with `database` isolation gets a database on a server that workspaces share. If that server is not running, it starts. The provider then creates the database, or finds the one that carries the marker of the workspace.

For each service, `lo up` takes these steps in order:

1. Resolve the environment variables. The command replaces each [reference](/localspace/reference/references/) with a value for this workspace, and reads the secrets from the secret store. A container and a host process get different addresses for the same reference.
2. If the engine reports that the unit is running, stop here.
3. Run the `setup` command. A host process runs it in the directory of the service. A container runs it in a container that the engine removes afterward.
4. Run the seed command of each resource that this service seeds, if the resource has no data from a seed.
5. Start the unit with the engine that the workspace keeps. A container is built first.
6. Record the public URL of the service, if the service is exposed.
7. Wait until the unit is ready.

A unit is ready when its host port accepts connections. A `ready` setting can change this check to an HTTP path or to a command. The wait stops after 120 seconds, and the unit is then `failed`.

A failed unit does not stop the other units. `lo up` keeps going, and the result lists the units that failed. To find out why, read their logs with `lo logs`. The one exception is `depends_on`: a service does not start if an entry in its `depends_on` failed.

### After the units start

`lo up` gives the routes of the exposed services to the proxy, which then serves the public URLs. Last, `lo up` sets the status of the workspace.

| Status    | Meaning                                       |
| --------- | --------------------------------------------- |
| `up`      | All services run and all resources are ready. |
| `partial` | Some units run and some do not.               |
| `down`    | No service runs.                              |

## State

localspace keeps its state in a database in the localspace home. The state holds the workspaces, sources, units, ports, and resources, and an event for each change. The dashboard and `lo` read the same state.

The state is only a record. What counts is what actually runs on the machine, so the core compares the two before each read:

- If an engine reports that a unit stopped, the core records the unit as `exited` or `missing`.
- If a command was killed during `lo up`, the core records the units as the engine shows them.
- If a worktree of a workspace is gone, the workspace gets the status `broken`.

Workspaces and units have these statuses:

| Item      | Statuses                                                                                  |
| --------- | ----------------------------------------------------------------------------------------- |
| Workspace | `created`, `starting`, `up`, `partial`, `down`, `broken`                                  |
| Unit      | `starting`, `running`, `stopping`, `stopped`, `restarting`, `failed`, `exited`, `missing` |

A service with `health` in its template also has a health: `healthy` or `unhealthy`. The state keeps it together with the number of times that localspace restarted the service. See [the supervisor](#the-supervisor).

## Units

A unit is a service or a resource server that an engine runs. For each unit that started, the state holds a handle: a small map that the engine returns. In a later command, the engine uses the handle to find the container or process again. The core treats the handle as opaque data.

The workspace keeps the engine that each unit got at `lo new`. If you change the engine in the machine settings, the change applies only to new workspaces. An existing workspace uses the engine that it keeps until you remove the workspace.

## The supervisor

The supervisor is a loop that watches the running workspaces every 2 seconds. Each time, it does this:

1. It compares the records with the machine, as each read does. It checks the shared instances in the same way.
2. It restarts each service that exited and has `restart: on-failure`.
3. It checks the health of each service that has `health`.

To restart a service, the supervisor takes the lock of the workspace. If `lo up`, `lo down`, or another command holds the lock, the supervisor waits for the next 2 seconds. It does not start a service that has the status `stopped`.

Only one supervisor runs on a machine. It holds the lock file `locks/supervisor.lock`. `lo ui`, `lo mcp`, and `lo supervise` all try to take the lock, and each one that fails tries again every 30 seconds.

## The actions of lo down

`lo down` stops the units and removes nothing. It keeps the worktrees, the data of the resources, the ports, and the records. It also stops the shared instances that no other running workspace uses. Then it updates the routes of the proxy, and the status becomes `down`.

`lo down --service <name>` stops only the services that you name. It also stops the shared instances that no running service needs any more. See [shared services](/localspace/guides/shared-services/#see-and-remove-the-instances). The status is then `partial`.

## The actions of lo rm

`lo rm` removes a workspace and everything that localspace created for it. It takes these steps in order:

1. Refuse if an owned worktree that goes has unsaved work, or if a running service of another workspace uses the workspace. `--force` skips these two checks. See [safety](/localspace/concepts/safety/).
2. Release the ports that `lo checkout` bound to the workspace.
3. Stop and remove all units, and drop all resources. The provider of a resource removes the database, bucket, or volume of the workspace.
4. Remove the networks and volumes that carry the owner label of the workspace.
5. Stop the shared instances that no other running workspace uses.
6. Remove the owned worktrees, and the workspace directory in `worktrees/` when it is empty. A worktree that another workspace uses [stays](/localspace/concepts/safety/#a-worktree-that-others-use-stays).
7. Delete the logs of the workspace, with the logs of earlier runs, and its snapshots.
8. Delete the records and the lock file of the workspace. The events stay as a log.

If a step up to the removal of the worktrees fails, the workspace stays, and you can run `lo rm` again. If localspace cannot delete the empty directory, the logs, or the snapshots, `lo rm` still removes the workspace. It prints the result with the list `leftovers`, and then fails with the code `unavailable`. Delete what the list names by hand.

## Related

- [Safety rules](/localspace/concepts/safety/)
- [Architecture](/localspace/concepts/architecture/)
- [`lo up`](/localspace/reference/cli/lo-up/), [`lo down`](/localspace/reference/cli/lo-down/), and [`lo rm`](/localspace/reference/cli/lo-rm/)
