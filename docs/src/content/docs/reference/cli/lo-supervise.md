---
title: lo supervise
description: "Start services again when they exit and check their health, until you stop it."
sidebar:
  label: supervise
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Watch the running workspaces. A service with `restart: on-failure` that exits starts again. A service with
`health` gets a check, and shows as healthy or unhealthy. A service that you stopped stays stopped.

One supervisor runs on a machine. `lo ui` and `lo mcp` start one when none runs. Use this command to run
it alone, in a terminal, or from launchd or systemd. When a different supervisor holds the machine, this one
waits and takes over when that one stops.

## Usage

```sh
lo supervise
```

## See also

- [lo](/localspace/reference/cli/lo/)
