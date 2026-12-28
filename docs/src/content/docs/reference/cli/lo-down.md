---
title: lo down
description: "Stop the processes and containers of a workspace, and keep its worktrees, data and ports."
sidebar:
  label: down
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Stop the processes and containers of a workspace, and keep its worktrees, data and ports.

## Usage

```sh
lo down [<workspace>] [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--context context` | Stop every workspace of this development context. |
| `--force` | Stop it although a running service of a different workspace reaches it through an external part. |
| `--service service` | Stop only these services. |

## See also

- [lo](/localspace/reference/cli/lo/)
