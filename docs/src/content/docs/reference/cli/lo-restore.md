---
title: lo restore
description: "Replace the data of a workspace's resources with a snapshot."
sidebar:
  label: restore
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Replace the data of a workspace's resources with a snapshot, all its resources or the ones you name.
The services that use them stop first and start again after.

## Usage

```sh
lo restore <workspace> <name> [resource ...] [flags]
```

## Options

| Option | Description |
| --- | --- |
| `-y, --yes` | Skip the confirmation prompt. |

## See also

- [lo](/localspace/reference/cli/lo/)
