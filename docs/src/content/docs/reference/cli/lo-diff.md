---
title: lo diff
description: "Compare running services with their template."
sidebar:
  label: diff
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

A running service keeps the values it started with. Show each field that has a different value now: the command, setup, image, env, ports, mounts and the sources of external parts. A secret shows as changed. The services listed are the ones that a restart changes. A service that is not running has no differences.

## Usage

```sh
lo diff [<workspace> [<service>...]] [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--context context` | Compare the services of every workspace of this development context. |

## See also

- [lo](/localspace/reference/cli/lo/)
