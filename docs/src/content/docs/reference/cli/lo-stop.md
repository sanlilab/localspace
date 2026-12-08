---
title: lo stop
description: "Stop everything lo runs: the dashboard, the supervisor, the workspaces, the proxy and the DNS server."
sidebar:
  label: stop
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Stop the dashboard (lo ui serve), the supervisor's login service until you log in again, every running workspace, the port forwards of the checkout, the proxy and the DNS server. Nothing is removed: lo up starts a workspace and what it needs again, and lo ui starts the dashboard.

A supervisor that lo mcp or a terminal runs keeps running until that command ends.

## Usage

```sh
lo stop
```

## See also

- [lo](/localspace/reference/cli/lo/)
