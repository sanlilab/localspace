---
title: Fixed ports
description: Bind the ports of the template, such as 3000 and 5432, and its fixed host names to one workspace with lo checkout.
---

Each workspace gets host ports that localspace selects, so that workspaces do not collide. Some applications cannot use these ports. An application can have a port written into its code, or an OAuth provider can have a callback address such as `http://localhost:3000`. This guide shows you how to give the ports of the template to one workspace.

## How lo checkout works

The ports of the template are the ports that its services and resources use when only one copy runs. For example, a service has `port: 3000`, and a Postgres instance has its default port 5432. A resource has such a port only when its isolation is `instance`.

`lo checkout <workspace>` starts a forwarder for each of these ports. The forwarder listens on `127.0.0.1` at the port of the template, and sends the traffic to the service or resource of the workspace. A browser that opens `http://localhost:3000` then reaches the service of that workspace.

Only one workspace has the ports at a time. When you check out a second workspace, it takes the ports from the first. The first workspace keeps running, but its services and resources are no longer reachable at the ports of the template. You can still reach them at their host ports and their public URLs.

## Check out a workspace

Before you start, make sure that the workspace is running. `lo checkout` refuses a workspace when a service or resource that has a port of the template is not running.

1. Run `lo up <workspace>`.
2. Run `lo checkout <workspace>`.
3. Read the plan that `lo checkout` prints on standard error. Each line has this form:

   ```text
   127.0.0.1:3000 → shop-a/storefront, taken from shop-b/storefront
   ```

4. To accept the plan, type `y` and press Enter.

The command prints each port that it forwards. To skip the question, for example in a script, use `--yes`.

The plan can also contain these words:

- `taken from` marks a port that another workspace has now.
- `released` marks a port that is forwarded now and that the new checkout does not use. It stops reaching its workspace.
- `skipped` marks a port that more than one service or resource of the workspace uses. A forwarder can reach only one of them, so localspace does not forward the port. Give them different ports in the template.

## Ports that other programs use

If a program that localspace did not start listens on a port of the template, `lo checkout` refuses and changes nothing. It reports the name and the process ID of the program, for example `postgres (pid 812)`. Stop that program, then run `lo checkout` again.

## Fixed host names

An SSO provider can accept only one callback address, for example `https://sso.acme.com`. Each workspace has its own URL, so that address cannot be the URL of a workspace. Give the service an alias in the template:

```yaml
domains: [acme.com]
services:
  web:
    port: 3000
    expose: true
    aliases: [sso.acme.com]
```

An alias is a fixed host name in one of the `domains` of the template. One workspace answers it at a time. Each workspace keeps its normal URL, for example `https://web.shop-a.lo`.

1. Run `lo up` for each workspace.
2. Run `lo checkout <workspace>`. The plan shows each alias, for example `sso.acme.com → shop-a/web`.
3. Type `y` and press Enter.

`https://sso.acme.com` then reaches the `web` service of `shop-a`. To move it, run `lo checkout shop-b`. The `shop-a` workspace keeps running at its normal URL. The plan shows `taken from` for an alias that another workspace has now.

To move only the aliases, use `lo checkout <workspace> --hosts`. The command does not forward the ports, and the service does not have to be running. An alias answers when the service of its workspace runs. If no workspace holds the alias, the proxy has no route for it.

Aliases work only with the proxy in domain mode. The DNS server of localspace answers the names, because they are in the `domains` of the template. See [aliases](/localspace/reference/template/#aliases).

## Release the ports

To stop all the forwarders and free all the aliases, run `lo checkout --release`. The command acts on the workspace that has them now, so you do not pass a workspace name. It shows the ports and aliases that stop reaching their workspace, and waits for your answer. To skip the question, use `--yes`.

Running `lo rm` on the workspace that has the ports also removes its forwarders and frees its aliases. `lo down` does not remove them.

:::note
A forwarder is a small container that uses the image `alpine/socat`. It runs on the container engine that your machine settings select.
:::

## Related

- [Public URLs](/localspace/guides/public-urls/) give each workspace a separate address without a checkout.
- [`lo checkout`](/localspace/reference/cli/lo-checkout/)
