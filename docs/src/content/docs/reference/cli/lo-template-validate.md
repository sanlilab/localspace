---
title: lo template validate
description: "Check a template, or a repository's .localspace.yaml, without starting anything."
sidebar:
  label: template validate
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Check a template's fields, values and references without starting anything. The argument is a template's name, or a path: the .localspace.yaml of a repository, or a directory of its git worktree. lo checks a path in worktree mode, the way lo up checks it in that worktree.

## Usage

```sh
lo template validate <template|path>
```

## See also

- [lo template](/localspace/reference/cli/lo-template/)
