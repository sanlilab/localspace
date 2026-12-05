---
title: lo snapshot
description: "Save the data of the resources of a workspace with a name."
sidebar:
  label: snapshot
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Save the data of the resources of a workspace with a name. Without a name, lo uses the time.
The resources must run. A resource of a kind that cannot be saved is listed as skipped.

## Usage

```sh
lo snapshot <workspace> [name] [flags]
```

## Options

| Option | Description |
| --- | --- |
| `-r, --resource strings` | Save only this resource, repeatable. |

## Commands

| Command | Description |
| --- | --- |
| [lo snapshot ls](/localspace/reference/cli/lo-snapshot-ls/) | List the snapshots of a workspace, or of all workspaces. |
| [lo snapshot rm](/localspace/reference/cli/lo-snapshot-rm/) | Delete a snapshot. |

## See also

- [lo](/localspace/reference/cli/lo/)
