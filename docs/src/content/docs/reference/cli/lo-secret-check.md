---
title: lo secret check
description: "Check that the store has the secrets that the services of a template read."
sidebar:
  label: secret check
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Check that the store has the secrets that the services of a template read, and exit with 1 when one is missing. The arguments mean the same as in lo new. A service on a remote reads no secrets here, but the remote can have secrets of its own. Without --template, the command checks the .localspace.yaml of the git worktree that you are in, as lo up does. The command creates and starts nothing. It prints the paths of secrets and never their values.

## Usage

```sh
lo secret check [--template <template> [service=remote:<name>|service=<url>|part=workspace:<name> ...]] [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--attr strings` | unit.attribute=value for the remote of a service or resource, repeatable. |
| `--no-deps` | Leave out the services that the selected ones need. |
| `--service service` | Check only these services and the services that they need, repeatable. |
| `--template template` | The template to check. |

## See also

- [lo secret](/localspace/reference/cli/lo-secret/)
