---
title: lo restart
description: "Stop and start the units of a workspace, or only the named services, and make new containers."
sidebar:
  label: restart
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Stop and start the units of a workspace, or only the named services, and make new containers.

With --changed, restart only the running services that lo diff lists: their template, secrets or external parts changed after they started. A change in the code of a service does not count. A stopped service stays stopped. A service that cannot start again now keeps running, and a warning tells the reason.

## Usage

```sh
lo restart [<workspace>] [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--changed` | Restart only the running services that changed, which lo diff lists. |
| `--context context` | Restart every workspace of this development context, each after those that it uses. |
| `--service service` | Restart only these services, and start the services in their depends_on that are stopped. |

## See also

- [lo](/localspace/reference/cli/lo/)
