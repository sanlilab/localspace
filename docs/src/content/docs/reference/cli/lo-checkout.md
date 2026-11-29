---
title: lo checkout
description: "Forward the ports of the template (3000, 5432, ...) to this workspace, or stop forwarding them."
sidebar:
  label: checkout
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Forward the ports of the template (3000, 5432, ...) on 127.0.0.1 to this workspace, and take them from the
workspace that has them. With --release, lo stops forwarding the ports. Before it changes anything, each
form shows the changes and waits for a confirmation.

## Usage

```sh
lo checkout <workspace> | --release [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--release` | Stop forwarding the template ports, whichever workspace has them. |
| `-y, --yes` | Skip the confirmation prompt. |

## See also

- [lo](/localspace/reference/cli/lo/)
