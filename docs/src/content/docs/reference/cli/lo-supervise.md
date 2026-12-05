---
title: lo supervise
description: "Start services again when they exit and check their health, until you stop it."
sidebar:
  label: supervise
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Watch the running workspaces and the shared instances. A service with `restart: on-failure` that exits starts again. A service with `health` gets a check, and shows as healthy or unhealthy. A service that you stopped stays stopped. A desktop notification tells you when a service fails, turns unhealthy, uses too much memory, or is healthy again. Set `notify: {enabled: false}` in the machine settings to turn the notifications off.

When a lockfile that a service watches changes, it installs the dependencies again and starts the service again.

One supervisor runs on a machine. `lo ui` and `lo mcp` start one when none runs. Use this command to run
it alone, in a terminal, or from launchd or systemd. When a different supervisor holds the machine, this one
waits and takes over when that one stops.

`--install` makes the supervisor start when you log in, and start again when it exits. It uses a launchd agent on macOS and a systemd user unit on Linux. `--uninstall` removes the agent or the unit.

## Usage

```sh
lo supervise [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--install` | Install the supervisor as a service that starts when you log in. |
| `--uninstall` | Remove the service that starts the supervisor when you log in. |

## See also

- [lo](/localspace/reference/cli/lo/)
