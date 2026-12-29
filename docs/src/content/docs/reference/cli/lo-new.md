---
title: lo new
description: "Resolve a workspace's sources and resources and record it."
sidebar:
  label: new
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Resolve a workspace's sources and resources and record it. With --profile, make a workspace of each template of the profile, or none of them. With --template, --dry-run shows what lo new and lo up would do with the same flags, and creates nothing: the repos to clone, the services and resources that start or run on a remote, and the programs, secrets and variables that they need. Show what is missing on this machine. A dry run does not need the name of the workspace. It does not clone, fetch or start anything. It asks each origin for its branches. It prints the paths of secrets and never their values. In its JSON, ready is true when there is no problem.

## Usage

```sh
lo new <workspace> --template <template>|--profile <profile> [service=ref|repo=ref|service=<path>|service=remote:<name>|service=<url>|part=workspace:<name> ...] [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--attr strings` | unit.attribute=value for the remote of a service or resource, repeatable. |
| `--context name` | The development name of the workspace, such as a ticket key, for external sources that match a context. |
| `--dry-run` | Show what the workspace needs, what is missing and what would start, and create nothing. |
| `--env strings` | service.KEY=value that replaces the template's value, repeatable. |
| `--isolation strings` | resource=instance\|database, repeatable. |
| `--match word` | Take the one branch of each repo that has this word in its name. With --template, the word is also the context. |
| `--no-deps` | Add the services without the ones that they need, with no prompt, and leave the variables that read those unset. |
| `--own strings` | Services that the template shares but this workspace runs itself. |
| `--profile profile` | Make a workspace of each template that has services in this profile, with those services and what they need. The name of the workspace is their context. lo profiles lists the profiles. |
| `--service service` | Get only these services of the template and their repos, repeatable. They run on this machine, also when the template gives them a default remote (lo up --service adds another one later). |
| `--share strings` | Services that use a shared instance. |
| `--template string` | The template the workspace copies. |
| `--up` | Start what the command makes, as lo up does. |
| `--with-deps` | Also add the services that the added ones need, with no prompt. |
| `-y, --yes` | Add the domains of the template that this machine does not answer, with no prompt. With --up, also start when this machine has less free memory or disk than the workspace uses on average. |

## See also

- [lo](/localspace/reference/cli/lo/)
