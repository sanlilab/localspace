---
title: Machine settings
description: Every key of the machine settings file config.yaml, with its type, default, and meaning.
---

The machine settings control how localspace runs templates on this computer. They are stored in the file `config.yaml` in the [localspace home](/localspace/reference/files/#the-localspace-home), which is `~/.localspace/config.yaml` by default. If `XDG_CONFIG_HOME` has a value, the file is `$XDG_CONFIG_HOME/localspace/config.yaml`.

The file is optional. If the file does not exist, localspace uses the default of every key. If a key is missing from the file, localspace uses the default of that key.

localspace reads the file in strict mode. An unknown key or a value of the wrong type fails the command with the code `invalid`, and the message names the file. See [errors](/localspace/reference/errors/).

A command that runs for a long time reads the file again each time it uses a setting. This applies to `lo ui serve`, `lo mcp`, and the supervisor. A change takes effect without a restart, whether you make it in a text editor, in the dashboard, or with another `lo` command. If the file is deleted, is empty, or does not load after a change, these commands keep the settings that were in effect. An editor can leave the file in such a state for a moment while it saves.

The **Settings** page of the dashboard edits the same file. It edits the sections `proxy`, `dns`, `mcp`, `usage`, `notify`, and `dirs`, and the key `context_pattern`. When it saves a section, it keeps the other sections and the comments in the file. You can also edit the file in a text editor. To see the settings of the public URLs, run [`lo settings`](/localspace/reference/cli/lo-settings/).

## Keys

| Key               | Type                       | Default                           | Meaning                                                                                                 |
| ----------------- | -------------------------- | --------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `engines`         | mapping                    | `docker` and `native`             | The engines that run services. See [engines](#engines).                                                 |
| `ports`           | string                     | `20000-29999`                     | The range of host ports. See [ports](#ports).                                                           |
| `proxy`           | mapping                    | See [proxy](#proxy)               | The proxy that serves the public URLs.                                                                  |
| `dns`             | mapping                    | See [DNS](#dns)                   | The extra domains that the DNS server answers.                                                          |
| `templates`       | list of paths              | `templates` next to `config.yaml` | The directories that hold templates. See [templates](#templates).                                       |
| `dirs`            | mapping                    | See [dirs](#dirs)                 | The directories for clones and worktrees.                                                               |
| `secrets`         | string                     | `file`                            | The secret store. See [secrets](#secrets).                                                              |
| `resources`       | mapping of kind to mapping | none                              | How each kind of resource is isolated. See [resources](#resources).                                     |
| `logs`            | mapping                    | See [logs](#logs)                 | The log history of units.                                                                               |
| `usage`           | mapping                    | See [usage](#usage)               | Records of the memory and disk that workspaces use.                                                     |
| `notify`          | mapping                    | See [notify](#notify)             | The desktop notifications of the supervisor.                                                            |
| `context_pattern` | string                     | none                              | The pattern that extracts a development context from a branch. See [context pattern](#context-pattern). |
| `updates`         | mapping                    | See [updates](#updates)           | The check for a newer release of localspace.                                                            |
| `mcp`             | mapping                    | See [mcp](#mcp)                   | The MCP server for coding agents.                                                                       |
| `ui`              | mapping                    | See [ui](#ui)                     | The address of the dashboard.                                                                           |

## Engines

An engine runs a unit, which is a service or a resource. The `engines` key selects the engine for each way to run a service. localspace records the engine in the workspace when it creates the workspace.

| Key                 | Type   | Default  | Meaning                                                            |
| ------------------- | ------ | -------- | ------------------------------------------------------------------ |
| `engines.container` | string | `docker` | The engine for services that run as containers, and for resources. |
| `engines.process`   | string | `native` | The engine for services that run as processes.                     |

The value is the name of an installed engine. `docker` and `native` are built in, and a plugin can add more engines, such as `pm2`. An engine that cannot run that kind of service is invalid. See the [engines guide](/localspace/guides/engines/).

## Ports

`ports` is a range in the form `<first>-<last>`, for example `20000-29999`. localspace takes the host ports of services and resources from this range, and it always takes the lowest free port. It saves the port in the state, so a workspace keeps its ports.

The proxy and the DNS server try their configured ports first. If one of those ports is busy, they take a port from the range. A value that is not a range of ports between 1 and 65535 fails with the code `invalid`.

## Proxy

The proxy gives public URLs to the services that have `expose: true`. See the [public URLs guide](/localspace/guides/public-urls/).

| Key                | Type                | Default                 | Meaning                                                                                                                                                   |
| ------------------ | ------------------- | ----------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `proxy.provider`   | string              | `caddy`                 | The proxy to use. It must be installed.                                                                                                                   |
| `proxy.address`    | `domain` or `ip`    | `domain`                | How a public URL reaches a service. `domain` uses a host name through the proxy. `ip` uses an IP address and the host port of the service, with no proxy. |
| `proxy.domain`     | string              | `lo`                    | The suffix of the host names in `domain` mode. It is one or more DNS labels separated by dots, such as `lo` or `acme.lo`. See below.                      |
| `proxy.host`       | string              | `{service}.{workspace}` | The order of the service and the workspace in a host name. The values are `{service}.{workspace}` and `{workspace}.{service}`.                            |
| `proxy.https`      | boolean             | `true`                  | The scheme of the public URLs. `true` gives `https`. A template can override this with its `https` field.                                                 |
| `proxy.http_port`  | integer             | `80`                    | The HTTP port of the proxy. If it is busy, the proxy uses `7080`.                                                                                         |
| `proxy.https_port` | integer             | `443`                   | The HTTPS port of the proxy. If it is busy, the proxy uses `7443`.                                                                                        |
| `proxy.ip`         | `loopback` or `lan` | `loopback`              | The IP address in `ip` mode. `loopback` is `127.0.0.1`. `lan` is the address of the machine on the local network.                                         |
| `proxy.dns_port`   | integer             | `7053`                  | The port, on `127.0.0.1`, of the DNS server that answers the names in the domain.                                                                         |

The three ports must differ from each other and be between 1 and 65535. If a configured port is busy, localspace takes a free port from the range in [`ports`](#ports) and keeps it.

The domain `localhost` and the `ip` mode do not use the DNS server of localspace. For other domains, run `lo proxy dns setup` once. For `https`, run `lo proxy trust` once. See [`lo proxy dns setup`](/localspace/reference/cli/lo-proxy-dns-setup/) and [`lo proxy trust`](/localspace/reference/cli/lo-proxy-trust/).

Each label of `proxy.domain` contains only lowercase letters, digits, and dashes, and has 63 characters or fewer. The domain has no dot at the end. The longest host name, which is a service label and a workspace label of 63 characters each before the domain, must have 253 characters or fewer. A domain that has more than 125 characters is invalid.

When you change the proxy settings in the dashboard, localspace applies them. A running service keeps the URL that it started with until it restarts.

## DNS

`dns.domains` lists the extra domains that the DNS server of localspace answers on this machine. Each entry is either a domain or a mapping of `name` and `template`. `template` is the template that the domain belongs to. It is empty when you add the domain by hand.

```yaml title="~/.localspace/config.yaml"
dns:
  domains:
    - acme.com
    - name: foo.bar.com
      template: shop
```

| Key           | Type | Default | Meaning                                                                               |
| ------------- | ---- | ------- | ------------------------------------------------------------------------------------- |
| `dns.domains` | list | none    | The domains in which the DNS server answers the names that workspaces use. See below. |

The DNS server answers every name in `proxy.domain`. For a domain in `dns.domains`, it answers only the names that workspaces use there, such as `front.shop-a.acme.com`. It forwards every other name to the resolvers of your network, so the real `acme.com` and `www.acme.com` continue to work.

An entry follows the same rules as the `domains` of a template. It must not be the same as `proxy.domain`, and it must not appear in the list twice. A public suffix, such as `com` or `co.uk`, is invalid.

A template adds its domains here only when you agree. To add a domain by hand, run `lo proxy dns add`. Run `lo proxy dns setup` once for each new domain to write its resolver file. See [`lo proxy dns add`](/localspace/reference/cli/lo-proxy-dns-add/) and the [public URLs guide](/localspace/guides/public-urls/#a-name-in-a-domain-that-you-select).

## Templates

`templates` is a list of directories. Each directory holds one subdirectory for each template, and each subdirectory contains a `localspace.yaml`. The name of the subdirectory is the name of the template.

If `templates` is not set, localspace uses the directory `templates` next to `config.yaml`. A path that starts with `~/` is in your home directory. A directory that does not exist is ignored. See the [template file](/localspace/reference/template/).

## Dirs

`dirs` sets the directories for clones and worktrees. A clone is a repo of a template that has a `url` and no `path`. See [clones](/localspace/reference/template/#clones).

| Key                                   | Type | Default                             | Meaning                                                                     |
| ------------------------------------- | ---- | ----------------------------------- | --------------------------------------------------------------------------- |
| `dirs.repos`                          | path | `repos/` in the localspace home     | The directory for the clones of all templates.                              |
| `dirs.worktrees`                      | path | `worktrees/` in the localspace home | The directory for the worktrees that localspace creates for the workspaces. |
| `dirs.templates.<template>.repos`     | path | `dirs.repos`                        | The directory for the clones of one template.                               |
| `dirs.templates.<template>.worktrees` | path | `dirs.worktrees`                    | The directory for the worktrees of the workspaces of one template.          |

A path starts with `/` or `~/`. Any other path fails with the code `invalid`. localspace puts a clone in `<directory>/<repository>` and a worktree in `<directory>/<workspace>/<repo>`. The worktrees of a shared instance are in `<directory>/shared/<id>/<repo>`.

```yaml title="~/.localspace/config.yaml"
dirs:
  repos: ~/code
  worktrees: ~/worktrees
  templates:
    shop:
      repos: ~/work/shop
      worktrees: ~/work/shop-worktrees
```

In this example, the template `shop` clones its repos into `~/work/shop`, and the worktrees of its workspaces go into `~/work/shop-worktrees`. The other templates use `~/code` and `~/worktrees`.

A change applies to the clones and worktrees that localspace creates after the change. A workspace continues to use the clones and worktrees that it already has, and localspace does not move them. The **Directories** page of the dashboard changes this section.

## Secrets

`secrets` is the name of the secret store for `${secret:<path>}`. The default store, and the only built-in one, is `file`. It keeps one file for each secret in the [localspace home](/localspace/reference/files/#the-localspace-home). A plugin can add stores. See [references](/localspace/reference/references/#secrets).

## Resources

`resources` sets the isolation of each kind of resource. The keys are kinds, such as `postgres`. The isolation applies to workspaces that you create after the change, and a workspace keeps the isolation that it was created with.

| Key                          | Type                     | Default    | Meaning                                                                                                                                                  |
| ---------------------------- | ------------------------ | ---------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `resources.<kind>.isolation` | `instance` or `database` | `instance` | `instance` gives each workspace a separate server in a container. `database` gives each workspace a separate database on one shared server.              |
| `resources.<kind>.server`    | URL                      | none       | The server for `database` isolation, for example `postgres://postgres@127.0.0.1:5432`. When it is empty, localspace runs a shared server in a container. |

A kind that does not support the isolation is invalid. `volume` supports only `instance`. If you run the `server` yourself, the machine must have `psql` to seed a `postgres` database. The `--isolation` flag of `lo new` overrides the isolation for one workspace. See the [resources guide](/localspace/guides/resources/).

## Logs

| Key            | Type    | Default | Meaning                                                                                   |
| -------------- | ------- | ------- | ----------------------------------------------------------------------------------------- |
| `logs.history` | boolean | `true`  | Keep the log of each earlier run of a unit when the unit starts again.                    |
| `logs.keep`    | integer | `20`    | The number of earlier runs to keep for each unit. A value of 0 or less gives the default. |

To read the kept logs, use `lo runs`. See [`lo runs`](/localspace/reference/cli/lo-runs/).

## Usage

| Key            | Type    | Default | Meaning                                         |
| -------------- | ------- | ------- | ----------------------------------------------- |
| `usage.record` | boolean | `true`  | Record the memory and disk that workspaces use. |

localspace uses the records to show the average use of each template. It also uses them before `lo up` to check whether the machine has too little free memory or disk. With `record: false`, there is no data, and `lo up` does not prompt.

## Notify

| Key              | Type    | Default | Meaning                                                            |
| ---------------- | ------- | ------- | ------------------------------------------------------------------ |
| `notify.enabled` | boolean | `true`  | Show a desktop notification for the important events of a service. |

The supervisor shows a notification when a service fails after its restarts, becomes unhealthy, goes over its memory limit, or is healthy again. It shows one notification for each event. macOS uses `osascript`. Linux uses `notify-send` when it is on the `PATH`.

`lo setup` stores your answer to its prompt in this key, and the **Supervisor** page of the dashboard changes it.

## Context pattern

| Key               | Type   | Default | Meaning                                                                                   |
| ----------------- | ------ | ------- | ----------------------------------------------------------------------------------------- |
| `context_pattern` | string | none    | A regular expression. The first match in the name of a branch is the development context. |

A workspace of a git worktree gets its development context from its branch. With `context_pattern: '[A-Z]+-\d+'`, the branch `feature/ABC-123-ui` gives the context `ABC-123`. A branch with no match gives no context. A match must contain only letters, digits, dots, dashes, and underscores, and must start with a letter or a digit. Without the key, a worktree workspace has no context.

The key has no effect on a workspace that `lo new` creates. `lo new` takes its context from `--context` or `--match`. See [match by development context](/localspace/guides/linked-workspaces/#match-by-development-context). The **Context** page of the dashboard changes this key, and `lo settings` shows it.

## Updates

| Key             | Type    | Default | Meaning                                                                            |
| --------------- | ------- | ------- | ---------------------------------------------------------------------------------- |
| `updates.check` | boolean | `true`  | Let commands and the dashboard check for a newer release, and say when one is out. |

A command checks once every 24 hours, when it ends, and waits 2 seconds at most. The dashboard checks once every 24 hours while it runs. To turn the check off, set the variable `LOCALSPACE_NO_UPDATE_CHECK` to any value. See [update lo](/localspace/start/install/#update-lo).

## MCP

| Key           | Type    | Default | Meaning                         |
| ------------- | ------- | ------- | ------------------------------- |
| `mcp.enabled` | boolean | `false` | Let coding agents use `lo mcp`. |

The MCP server is off by default, because it lets an agent start and stop workspaces and run commands in them. When it is off, `lo mcp` fails with the code `conflict`. See [the MCP reference](/localspace/reference/mcp/).

## UI

| Key        | Type            | Default | Meaning                                                                                                                                                                         |
| ---------- | --------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `ui.port`  | integer         | `7090`  | The port of the dashboard. `lo ui serve` listens on `127.0.0.1` at this port.                                                                                                   |
| `ui.hosts` | list of strings | none    | Host names of a reverse proxy in front of the dashboard, such as `devbox.example.ts.net`. See [reach the dashboard from another machine](/localspace/guides/remote-dashboard/). |

## Full example

```yaml title="~/.localspace/config.yaml"
engines:
  container: docker
  process: native

ports: 20000-29999

proxy:
  provider: caddy
  address: domain
  domain: lo
  host: "{service}.{workspace}"
  https: true
  http_port: 80
  https_port: 443
  dns_port: 7053

templates:
  - ~/.localspace/templates
  - ~/work/templates

dirs:
  repos: ~/code
  worktrees: ~/worktrees
  templates:
    shop:
      repos: ~/work/shop

secrets: file

resources:
  postgres:
    isolation: database
    server: postgres://postgres@127.0.0.1:5432

logs:
  history: true
  keep: 20

usage:
  record: true

notify:
  enabled: true

context_pattern: '[A-Z]+-\d+'

updates:
  check: true

mcp:
  enabled: true

ui:
  port: 7090
```
