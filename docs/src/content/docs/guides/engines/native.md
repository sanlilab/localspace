---
title: Process engine
description: How the built-in native engine runs a service as a process on your machine.
---

The process engine runs a service as a normal process on your machine. Its name in the settings is `native`. It comes with localspace and is the default engine for services with `run: process`.

## How it works

- The engine starts each service in a separate process group.
- It writes the output of the service to a log file. To read it, run `lo logs`.
- When the service stops, the engine stops all the processes of the group. A dev server that starts child processes leaves nothing behind.

The processes belong to `lo`. If you want a process manager to own them and restart them, use the [pm2 engine](/localspace/guides/engines/pm2/).

## Template example

The template does not name the engine. It only decides that a service runs as a process. A service runs as a process in two cases:

```yaml title="localspace.yaml"
repos:
  storefront: ~/code/storefront
  orders-api: ~/code/orders-api

services:
  # The repository has no Dockerfile, so the service runs as a process.
  # localspace finds the install and start commands from package.json.
  storefront:
    repo: storefront
    port: 3000

  # The repository has a Dockerfile, but run: process runs it on your machine.
  # command replaces the command that localspace finds.
  orders:
    repo: orders-api
    run: process
    command: pnpm dev
    port: 8080
```

The service must listen on the port in `$PORT`. For how localspace finds the command, see [Write a template](/localspace/guides/templates/#services-without-a-command).

## Select the engine

`native` is the default, so you do not have to set it. To set it explicitly, or to go back from pm2, use the machine settings:

```yaml title="~/.localspace/config.yaml"
engines:
  process: native
```

Existing workspaces keep the engine that they were created with. See [Engines](/localspace/guides/engines/#existing-workspaces-keep-their-engines).

## Check the engine

Run `lo doctor`. The `shell` check of the `native` engine tells you whether `/bin/sh` exists.

## Related

- [Engines](/localspace/guides/engines/)
- [Logs and debugging](/localspace/guides/debug/)
