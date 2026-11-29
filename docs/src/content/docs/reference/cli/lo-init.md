---
title: lo init
description: "Draft a template from the git repositories in the current directory and below it (experimental)."
sidebar:
  label: init
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Draft a template from the git repositories in the current directory and below it. It reads compose files, .env files, monorepo workspace files and the framework of each service. A `# lo init:` comment marks each guess in the file. This command is experimental. The result is a first draft, so review it before use.

## Usage

```sh
lo init [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--dry-run` | Print the draft and do not write it. |
| `--force` | Replace a template of that name in the first template directory. |
| `--name string` | The template name (default: the name of the current directory). |

## See also

- [lo](/localspace/reference/cli/lo/)
