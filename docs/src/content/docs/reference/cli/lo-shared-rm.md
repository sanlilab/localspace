---
title: lo shared rm
description: "Stop a shared instance and drop its resources, but refuse while any workspace uses it."
sidebar:
  label: shared rm
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Stop a shared instance and drop its resources, but refuse while any workspace uses it.

## Usage

```sh
lo shared rm <service>@<ref> [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--force` | Remove owned worktrees even with uncommitted or unpushed work. |

## See also

- [lo shared](/localspace/reference/cli/lo-shared/)
