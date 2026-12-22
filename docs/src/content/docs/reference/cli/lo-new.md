---
title: lo new
description: "Resolve a workspace's sources and resources and record it."
sidebar:
  label: new
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Resolve a workspace's sources and resources and record it.

## Usage

```sh
lo new <workspace> --template <template> [service=ref|repo=ref|service=<path>|service=remote:<name>|service=<url>|part=workspace:<name> ...] [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--attr strings` | unit.attribute=value for the remote of a service or resource, repeatable. |
| `--context name` | The development name of the workspace, such as a ticket key, for external sources that match a context. |
| `--env strings` | service.KEY=value that replaces the template's value, repeatable. |
| `--isolation strings` | resource=instance\|database, repeatable. |
| `--match word` | Take the one branch of each repo that has this word in its name, and use the word as the context. |
| `--no-deps` | Add the services without the ones that they need, with no prompt, and leave the variables that read those unset. |
| `--own strings` | Services that the template shares but this workspace runs itself. |
| `--service service` | Get only these services of the template and their repos, repeatable (lo up --service adds another one later). |
| `--share strings` | Services that use a shared instance. |
| `--template string` | The template the workspace copies. |
| `--with-deps` | Also add the services that the added ones need, with no prompt. |
| `-y, --yes` | Add the domains of the template that this machine does not answer, with no prompt. |

## See also

- [lo](/localspace/reference/cli/lo/)
