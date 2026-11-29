---
title: lo mcp
description: "Serve lo's tools to a coding agent over MCP on stdin and stdout."
sidebar:
  label: mcp
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Serve the tools of lo, and the tools that plugins add, to a coding agent over the Model Context Protocol on
stdin and stdout. Register it in the agent as a stdio server that runs `lo mcp`. It is off until you turn it
on in the dashboard's Settings › MCP, or with `mcp: {enabled: true}` in `config.yaml`.

## Usage

```sh
lo mcp
```

## See also

- [lo](/localspace/reference/cli/lo/)
