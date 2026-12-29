---
title: Safety rules
description: The rules that keep your work and your containers safe when localspace stops or removes a workspace.
---

localspace runs commands that stop processes, delete containers, and remove git worktrees. This page describes the rules that limit those commands to the things that localspace created. The rules apply to the CLI, the dashboard, and the MCP server, because all three call the same core.

## Only owned worktrees are removed

localspace removes a worktree only if localspace created it. Such a worktree is called an owned worktree. `lo up` creates owned worktrees in the localspace home, in `worktrees/<workspace>/<repository>`, or in the directory that the machine setting [`dirs`](/localspace/reference/config/#dirs) names.

A source is the place where the code of a service comes from in a workspace. For each source, localspace records whether it created the worktree. It does not remove these sources:

- A worktree that you created, and that a service uses by its branch or its path.
- The checkout where you ran `lo up` in worktree mode.
- A directory that you gave to `lo new` as a path.

`lo rm` and `lo set` leave these directories as they are. If such a directory no longer exists, the workspace gets the status `broken`. `lo set` or `lo rm` then repairs the workspace, and nothing is deleted.

## A worktree that others use stays

Git checks out a branch in one worktree at a time. So when two workspaces run the same branch of a repository, they run from one worktree. The workspace that created it owns it.

`lo rm`, `lo set`, and `lo shared rm` do not remove a worktree that another workspace or shared instance uses. The worktree stays where it is, with its unsaved work, and one of the others becomes its owner. The last one that you remove deletes it. `--force` does not change this.

The command names each worktree that stays, and what uses it:

```text
$ lo rm shop-a
removed shop-a
warning: kept worktree ~/.localspace/worktrees/shop-a/booking: used by shop-b
```

## Unsaved work stops the removal

An owned worktree holds unsaved work if it contains either of these:

- Uncommitted changes, or files that git does not track.
- Commits that no branch, tag, or remote holds. These are commits on a detached HEAD.

These commands refuse to remove an owned worktree that holds unsaved work, if nothing else uses the worktree:

| Command        | Worktrees that it removes                  |
| -------------- | ------------------------------------------ |
| `lo rm`        | The owned worktrees of the workspace       |
| `lo set`       | The owned worktree that a new ref replaces |
| `lo shared rm` | The owned worktrees of a shared instance   |

When a command refuses, it removes nothing. It returns the error code `conflict` and shows each path with its unsaved work. Commit the work to a branch, then run the command again.

`lo up` also protects unsaved work. A source that uses the default ref is a snapshot of `origin`, and `lo up` moves the snapshot to a new commit only if the snapshot has no unsaved work.

## The force flag

The `--force` flag removes owned worktrees even when they hold unsaved work. `lo rm`, `lo set`, and `lo shared rm` accept it.

:::caution
Do not use `--force` on a workspace that has work you did not push. It deletes the uncommitted changes of the worktree and the files that git does not track. Commits on a detached HEAD can also be lost.
:::

## Engines check the owner

An engine is the part of localspace that runs containers and host processes. Each thing that it runs is called a unit: a service, or the server of a resource.

An engine stops or removes a unit only if localspace started that unit. The engine does not trust the name of the unit. Instead, it looks for a marker that it set when it started the unit.

| Engine     | Marker                                                                                                                                                        |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Docker     | The labels `localspace.owner` and `localspace.unit` on the container                                                                                          |
| Native     | The process ID and the start time of the process. A process ID that the system reuses has a different start time, so localspace does not send a signal to it. |
| pm2 plugin | The name `ls-<owner>-<unit>` and the variable `LOCALSPACE_OWNER` of the app                                                                                   |

If the marker does not match, the engine returns the error `conflict` and leaves the container or the process alone. If the unit no longer exists, a stop does nothing.

Networks and volumes carry the owner label too. localspace removes only the networks and volumes that carry the label of the workspace. A volume that has the right name but no label is not removed.

Resources use the same method. A database, a bucket, or a similar object carries a marker with the owner and the name. The provider drops the object only if the marker matches.

## The ls- prefix

Every name that localspace gives to a Docker object starts with `ls-`. The prefix has two effects:

- In a list of containers, networks, and volumes, you can see which ones localspace created.
- `docker compose` commands for a project of yours that has the same name do not touch them.

A container is named `ls-<id>-<unit>`, where `<id>` is the ID of the workspace. A network is named `ls-<id>`. The group of the workspace in OrbStack and in Docker Desktop is named `ls-<slug>`, where the slug comes from the name of the workspace. See [directory names](/localspace/reference/files/#directory-names). A pm2 app is also named `ls-<id>-<unit>`.

## Data stays after lo down

`lo down` stops the units and removes nothing. It keeps all of these:

- The worktrees, with all their files.
- The volumes and the databases of the resources.
- The host ports of the workspace.
- The records of the workspace.

These commands delete or replace data:

- `lo rm` is the only command that deletes the data of a whole workspace. It drops the resources of the workspace, removes the owned worktrees, and deletes the logs and the snapshots of the workspace.
- `lo db reset` deletes the data of one resource and creates the resource again from its seed.
- `lo restore` replaces the data of resources with a snapshot.

## Related

- [How it works](/localspace/concepts/how-it-works/)
- [`lo rm`](/localspace/reference/cli/lo-rm/)
- [Error codes](/localspace/reference/errors/)
