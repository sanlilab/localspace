---
title: lo set
description: "Switch the sources of a workspace's repos, or where a service, resource or external part runs, and keep the data."
sidebar:
  label: set
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Switch the sources of a workspace's repos, or where a service, resource or external part runs, and keep the data.

## Usage

```sh
lo set <workspace> [service=ref|repo=ref|service=<path>|service=remote:<name>|service=<url>|part=workspace:<name>|part=auto ...] [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--attr strings` | unit.attribute=value for the remote of a service or resource, repeatable. |
| `--context name` | The development name of the workspace, such as a ticket key, and an empty name clears it. |
| `--force` | Replace owned worktrees even with uncommitted or unpushed work. |
| `--no-deps` | Add the services without the ones that they need, with no prompt, and leave the variables that read those unset. |
| `--with-deps` | Also add the services that the added ones need, with no prompt. |

## See also

- [lo](/localspace/reference/cli/lo/)
