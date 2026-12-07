---
title: pm2 engine
description: Install the pm2 plugin and let pm2 run the process services of your workspaces.
---

The pm2 engine lets [pm2](https://pm2.keymetrics.io/) run the services with `run: process`. It is a plugin, so you install it separately.

:::caution
Plugins are experimental. The plugin protocol can change between releases, so update the pm2 plugin with `lo`. `lo self-update` updates both.
:::

Use it when you want these things:

- pm2 restarts a process when it crashes.
- The processes show in `pm2 ls`.
- The processes continue to run when `lo` ends.

The pm2 engine does not run containers. Keep `container: docker`.

## Install the engine

1. Make sure that `pm2` is on your `PATH`.
2. Run `lo plugin install pm2`. This command downloads the plugin from the release of your version of `lo` and verifies its checksum.
3. Set the engine in the machine settings:

   ```yaml title="~/.localspace/config.yaml"
   engines:
     process: pm2
   ```

4. Run `lo new` to create a workspace. Its process services use pm2.

Workspaces that you created before keep the `native` engine.

## Template example

The template does not change for pm2. Each service that runs as a process uses the engine that the machine settings select:

```yaml title="localspace.yaml"
repos:
  storefront: ~/code/storefront

services:
  # No Dockerfile, so this service runs as a process.
  # With engines.process set to pm2, pm2 runs it.
  storefront:
    repo: storefront
    port: 3000
```

A teammate without pm2 can use the same template. On their machine, the `native` engine runs the service.

## Manage the plugin

- To see the installed plugins and what they add, run `lo plugin ls`.
- To remove the plugin, run `lo plugin rm pm2`.

## Related

- [Engines](/localspace/guides/engines/)
- [Process engine](/localspace/guides/engines/native/)
- [`lo plugin`](/localspace/reference/cli/lo-plugin/)
