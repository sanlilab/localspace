---
title: lo self-update
description: "Replace this lo, and the plugins you installed, with the newest release, or only look with --check."
sidebar:
  label: self-update
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Download the newest release of localspace from GitHub and replace this lo with it. lo checks the download against checksums.txt of the release and runs it one time before it takes its place. It replaces each plugin that you installed when the release has a build of it. If the dashboard runs, it restarts with the new version. If you set GITHUB_TOKEN or GH_TOKEN, lo sends it with each request. A lo that Homebrew installed is not replaced: run brew upgrade localspace.

## Usage

```sh
lo self-update [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--check` | Only say if a newer release is out, and change nothing. |

## See also

- [lo](/localspace/reference/cli/lo/)
