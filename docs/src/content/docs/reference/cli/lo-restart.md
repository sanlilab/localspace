---
title: lo restart
description: "Stop and start the units of a workspace, or only the named services, and make new containers."
sidebar:
  label: restart
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Stop and start the units of a workspace, or only the named services, and make new containers.

## Usage

```sh
lo restart <workspace> [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--service service` | Restart only these services, and start the services in their depends_on that are stopped. |

## See also

- [lo](/localspace/reference/cli/lo/)
