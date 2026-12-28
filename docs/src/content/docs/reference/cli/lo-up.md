---
title: lo up
description: "Get the sources, set up the resources and start the services until they are ready."
sidebar:
  label: up
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Get the sources, set up the resources and start the services until they are ready.

## Usage

```sh
lo up [<workspace>] [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--check` | Check that this machine has the programs and libraries that the services must have, and start nothing. |
| `--context context` | Start every workspace of this development context, each after those that it uses. |
| `--env strings` | service.KEY=value for this run, repeatable. |
| `--no-deps` | Add the services without the ones that they need, with no prompt, and leave the variables that read those unset. |
| `--service service` | Start only these services, the services in their depends_on, and the resources that they use. Add those that the workspace does not have. |
| `--with-deps` | Also add the services that the added ones need, with no prompt. |
| `-y, --yes` | Skip the prompts. Start when this machine has less free memory or disk than the workspace uses on average. Add the domains of the template that this machine does not answer. |

## See also

- [lo](/localspace/reference/cli/lo/)
