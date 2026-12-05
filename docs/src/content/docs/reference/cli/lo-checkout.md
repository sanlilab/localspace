---
title: lo checkout
description: "Forward the ports of the template (3000, 5432, ...) and point its aliases to this workspace, or stop."
sidebar:
  label: checkout
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Forward the ports of the template (3000, 5432, ...) on 127.0.0.1 to this workspace, and take them from the
workspace that has them. Also point each alias of the template, a fixed host name, to the service of this
workspace. The workspace that had the alias keeps running at its normal URL. With --hosts, lo moves
the aliases only. With --release, lo stops forwarding the ports and frees the aliases. Before it changes
anything, each form shows the changes and waits for a confirmation.

## Usage

```sh
lo checkout <workspace> | --release [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--hosts` | Move the aliases only, not the ports. |
| `--release` | Stop forwarding the template ports and free the aliases, whichever workspace has them. |
| `-y, --yes` | Skip the confirmation prompt. |

## See also

- [lo](/localspace/reference/cli/lo/)
