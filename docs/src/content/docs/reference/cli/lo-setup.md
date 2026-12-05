---
title: lo setup
description: "Set up this machine one time for names in the domain and HTTPS certificates, with sudo and a password prompt."
sidebar:
  label: setup
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Set up the names in the domain and the HTTPS certificates of this machine, with sudo and one password prompt. Then show two prompts on a terminal.

The first prompt is if the supervisor starts services again when they crash, also after this computer restarts. A yes installs the supervisor as a login service, as `lo supervise --install` does.

The second prompt is if a notification shows when a service crashes, turns unhealthy or uses too much memory. A yes or a no goes to the `notify` setting. The command shows the second prompt only when the setting is not in the settings file. The flags give the answers, so that the command shows no prompt.

## Usage

```sh
lo setup [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--no-notify` | Turn the desktop notifications off, and show no prompt. |
| `--no-supervise` | Do not install the supervisor as a login service, and show no prompt. |
| `--notify` | Turn the desktop notifications on, and show no prompt. |
| `--supervise` | Install the supervisor as a login service, and show no prompt. |

## See also

- [lo](/localspace/reference/cli/lo/)
