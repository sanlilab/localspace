---
title: Template file
description: All fields of localspace.yaml and .localspace.yaml, with the type, the default and the meaning of each field.
---

A template is a YAML file that tells localspace which services and resources make up a system. This page lists each field. To learn how to write a template, see the [templates guide](/localspace/guides/templates/).

## Files and modes

localspace reads the template in one of two modes. The mode decides the file name and where each service gets its code.

| File               | Mode          | Location                                                                                                                        | Source of the code                                       |
| ------------------ | ------------- | ------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------- |
| `localspace.yaml`  | Template mode | In a template directory: `<templates directory>/<name>/localspace.yaml`. The name of the directory is the name of the template. | Each service names a repo from `repos`.                  |
| `.localspace.yaml` | Worktree mode | At the root of a git repository.                                                                                                | Each service runs from the worktree that holds the file. |

The machine setting [`templates`](/localspace/reference/config/#templates) lists the directories that hold templates.

localspace reads the file in strict mode:

- An unknown field is a problem.
- A value of the incorrect type is a problem.
- Each problem has the line and the column of the value.

`lo template validate` lists all problems. A template that has a problem does not start. See [`lo template validate`](/localspace/reference/cli/lo-template-validate/).

Relative paths in the file, such as a seed file, start at the directory of the template. In worktree mode they start at the root of the repository. A path that starts with `~/` is in your home directory.

## Top-level fields

| Field       | Type                             | Default                                                                  | Meaning                                                                                                                                                                                       |
| ----------- | -------------------------------- | ------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `defaults`  | mapping                          | none                                                                     | Values that apply to all services. See [defaults](#defaults).                                                                                                                                 |
| `repos`     | mapping of name to repo          | none                                                                     | The git repositories of the template. Template mode only. See [repos](#repos).                                                                                                                |
| `https`     | boolean                          | The machine setting [`proxy.https`](/localspace/reference/config/#proxy) | Set to `true` or `false` to select the scheme of the public URLs of the workspaces of this template.                                                                                          |
| `domains`   | list of strings                  | none                                                                     | The domains of the `host` names of the services. See [domains](#domains).                                                                                                                     |
| `services`  | mapping of name to service       | none                                                                     | The processes and containers of the system. See [services](#services).                                                                                                                        |
| `packages`  | mapping of name to package       | none                                                                     | Code of a repository that services use, which they follow when it changes. See [packages](#packages).                                                                                         |
| `resources` | mapping of name to resource      | none                                                                     | The stateful dependencies of the system. See [resources](#resources).                                                                                                                         |
| `include`   | list of paths                    | none                                                                     | Files with `external` parts that the template reuses. See [include shared parts](#include-shared-parts).                                                                                      |
| `external`  | mapping of name to external part | none                                                                     | The parts that the services use and that are external to the workspace, with no local service or resource. Each part is a remote or a list of sources. See [external parts](#external-parts). |

An empty file is a problem. A service, a resource and a part of `external` must not have the same name, because a reference to it is then ambiguous.

### Names

The key of a service or a resource becomes a host name and a container alias. The name of a remote must follow the same rules. It must have these properties:

- It has lowercase letters, digits and dashes only.
- It starts and ends with a letter or a digit.
- It has 63 characters or fewer.

### Defaults

| Field          | Type   | Default | Meaning                                                                                                             |
| -------------- | ------ | ------- | ------------------------------------------------------------------------------------------------------------------- |
| `defaults.ref` | string | none    | The branch or ref that each repo uses when nothing else selects one. The `ref` of a repo replaces it for that repo. |

`lo new` selects the ref of a repo in this order:

1. A `repo=ref` or `service=ref` pair of `lo new`, or the one branch that `--match` finds.
2. The `ref` of the repo in `repos`.
3. `defaults.ref`.

When none of them gives a ref, the command fails with the code `invalid`. See [errors](/localspace/reference/errors/).

### Repos

`repos` maps the name of a repo to a git repository. A service names one of these repos in its `repo` field. A repo is a local git checkout, or the URL of a repository that localspace clones. A repo has three forms:

| Form      | Meaning                                                       |
| --------- | ------------------------------------------------------------- |
| A path    | The path of the checkout. It is the same as `{path: <path>}`. |
| A git URL | The URL of the repository. It is the same as `{url: <url>}`.  |
| A mapping | The fields `path`, `url` and `ref`. Other keys are a problem. |

| Field  | Type   | Meaning                                                                                                                                       |
| ------ | ------ | --------------------------------------------------------------------------------------------------------------------------------------------- |
| `path` | string | The path of the checkout. It starts with `/` or `~/`. With `url`, localspace clones the repository into this path if the path is not present. |
| `url`  | string | The URL of the repository, such as `https://github.com/acme/api.git` or `git@bitbucket.org:acme/api.git`. See [clones](#clones).              |
| `ref`  | string | The branch or ref that the repo uses when `lo new` selects none. It replaces `defaults.ref` for this repo.                                    |

A repo must have `path`, `url` or the two. A git URL starts with `https://`, `http://`, `ssh://`, `git://` or `file://`, or it has the form `user@host:owner/repo`. Other strings are paths.

```yaml
defaults:
  ref: develop

repos:
  api: ~/code/api
  web: git@github.com:acme/web.git
  frontend:
    path: ~/code/frontend
    ref: release/next
  booking:
    url: https://bitbucket.org/acme/booking-service.git
    ref: main
```

In this example, `api` and `web` use `develop`, `frontend` uses `release/next` and `booking` uses `main`. localspace clones `web` into `~/.localspace/repos/web`, and `booking` into `~/.localspace/repos/booking-service`.

In worktree mode, `repos` must not be present. Each service runs from the worktree that holds `.localspace.yaml`.

#### Clones

localspace clones a repo with a `url` when `lo new` finds the sources of a workspace, or when the dashboard shows the branches of the template. When the clone is present, localspace uses it and does not clone again.

A repo with a `url` and no `path` goes into the clone directory. The name of its directory is the name of the repository, such as `web` for `git@github.com:acme/web.git`. The clone directory is `repos/` in the localspace home. The machine setting [`dirs`](/localspace/reference/config/#dirs) changes it for all templates or for one template.

When the directory is present and it is not a clone of the same repository, `lo new` stops with the code `conflict`. Move the directory, or set a different `path` or clone directory. git uses the configuration of your user, for example your SSH keys. git does not show a password prompt. When the clone fails, `lo new` stops with the code `unavailable`.

### Domains

`domains` lists the domains of the `host` names of the services, for example `domains: [acme.com]`. The names are only for this machine. Nothing changes in the public DNS.

Each entry is one or more DNS labels with dots between them. It has lowercase letters, digits and dashes only, and it has no dot at the end. It is not a public suffix, such as `com` or `co.uk`, from the [public suffix list](https://publicsuffix.org).

A template comes from a repository, so it cannot change the name resolution of your machine alone. `lo new` and `lo up` stop with the code `conflict` when a domain is not in the machine setting [`dns.domains`](/localspace/reference/config/#dns). You add the domain with `--yes`, with `lo proxy dns add`, or in the dashboard. See [a name in a domain that you select](/localspace/guides/public-urls/#a-name-in-a-domain-that-you-select).

## Services

A service is one process or one container. The key in `services` is the name of the service.

A service runs in one of two ways:

- A source service runs code from a repo, or from the worktree in worktree mode. It has no `image` field.
- An image service runs a prebuilt container image. It has the `image` field.

| Field                                                                                       | Type                                        | Default                                                      | Meaning                                                                                                                                                                             |
| ------------------------------------------------------------------------------------------- | ------------------------------------------- | ------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `image`                                                                                     | string                                      | none                                                         | A prebuilt container image, such as `chrislusf/seaweedfs:4.55`. The service always runs as a container.                                                                             |
| `repo`                                                                                      | string                                      | none                                                         | The name of a repo in `repos`. Necessary for a source service in template mode. Invalid in worktree mode and with `image`.                                                          |
| `dir`                                                                                       | string                                      | The root of the repo                                         | A directory in the repo that holds the code. It must stay in the repository. Invalid with `image`.                                                                                  |
| `run`                                                                                       | `container` or `process`                    | `container` if the source has a Dockerfile, if not `process` | How the service runs. `process` runs on the host. `container` must have a Dockerfile in the source. `process` is invalid with `image`.                                              |
| `command`                                                                                   | string                                      | Found by discovery for a process                             | The command that starts the service. See [command and setup](#command-and-setup).                                                                                                   |
| `setup`                                                                                     | string                                      | none                                                         | A command that runs before each start of the service. Invalid with `image`.                                                                                                         |
| `install`                                                                                   | string or `false`                           | The install command that discovery finds                     | The install step of a process. A string replaces the install step. `false` removes it. See [command and setup](#command-and-setup). Invalid with `image` and with `run: container`. |
| `port`                                                                                      | integer, 0 to 65535                         | `0` (no port)                                                | The port on which the service listens. localspace also gives it to the service in the variable `PORT`.                                                                              |
| `expose`                                                                                    | boolean                                     | `false`                                                      | Give the service a public URL. The service must have a `port`.                                                                                                                      |
| `host`                                                                                      | string                                      | The machine pattern, such as `<service>.<workspace>.lo`      | The host name of the public URL of the service. It replaces `{workspace}` and `{service}`. It is in a domain of `domains`. See [host](#host).                                       |
| `aliases`                                                                                   | list of strings                             | none                                                         | Fixed host names that one workspace answers at a time, and that `lo checkout` points to a workspace. Must have `expose: true`. See [aliases](#aliases).                             |
| `env`                                                                                       | mapping of string to string                 | none                                                         | The environment variables of the service. The values can have [references](/localspace/reference/references/).                                                                      |
| `ready`                                                                                     | string                                      | A connection to the `port`                                   | How localspace tells that the service is ready. See [ready](#ready).                                                                                                                |
| `restart`                                                                                   | `on-failure`, `no` or a mapping             | `no`                                                         | Start the service again when it exits. See [restart](#restart).                                                                                                                     |
| `health`                                                                                    | string or mapping                           | none                                                         | Check the service while it runs. See [health](#health).                                                                                                                             |
| `requires`                                                                                  | list of mappings                            | none                                                         | The programs, libraries and checks that a process service must find on your machine. See [prerequisites](#prerequisites).                                                           |
| `limits`                                                                                    | mapping                                     | none                                                         | The most memory and CPUs that the service can use. See [limits](#limits).                                                                                                           |
| `on_switch`                                                                                 | `restart`, `rebuild` or `none`              | `restart`                                                    | The action that `lo set` takes to a running service when the code changes. Invalid with `image`.                                                                                    |
| `rebuild_on`                                                                                | list of strings                             | none                                                         | Paths that make `lo set` rebuild the service when they change. Invalid with `image`.                                                                                                |
| `watch`                                                                                     | list of strings or `false`                  | The lockfiles that discovery finds                           | The files that make localspace install the dependencies again and start the service again when they change. See [watch](#watch). Invalid with `image` and with `oneshot`.           |
| `shareable`                                                                                 | boolean                                     | `false`                                                      | Let workspaces share one instance of the service.                                                                                                                                   |
| `shared`                                                                                    | boolean                                     | `false`                                                      | Share one instance by default. It implies `shareable`.                                                                                                                              |
| `mounts`                                                                                    | mapping of resource name to path            | none                                                         | Volumes to mount in the container. The service must run as a container. See [mounts](#mounts).                                                                                      |
| `platform`, `entrypoint`, `args`, `working_dir`, `publish`, `volumes`, `cap_add`, `oneshot` | see [container options](#container-options) | none                                                         | Options of a service that runs as a container, as a compose file writes them.                                                                                                       |
| `depends_on`                                                                                | list of strings                             | none                                                         | The services and resources that the service must have to start. See [dependencies](#dependencies).                                                                                  |
| `attrs`                                                                                     | mapping of string to string                 | none                                                         | Extra attributes that references read from the service, with the values that the service has on your machine. See [attrs](#attrs).                                                  |
| `remotes`                                                                                   | mapping of name to remote                   | none                                                         | Deployments of the service that run elsewhere. See [remotes](#remotes).                                                                                                             |
| `default`                                                                                   | string                                      | none                                                         | The remote of `remotes` that a workspace uses when it selects nothing. It must not be used with `shared: true`.                                                                     |

### Command and setup

For a process, localspace runs `command` with `sh -c` in the directory of the service. When `command` is empty, discovery reads the code and finds a command for a known framework. If discovery finds none, the start fails with the code `invalid`.

For a container, `command` replaces the command of the image. localspace runs `sh -c <command>`, so the image must have `/bin/sh`.

`setup` runs before each start. For a process, it runs on the host in the directory of the service. For a container, it runs one time in a container of the same image.

For a process, an install step runs before `setup`. By default, it is the install command that discovery finds, such as `npm ci` or `composer install`. `install` changes it:

| Value     | Install step                                               |
| --------- | ---------------------------------------------------------- |
| Empty     | The install command that discovery finds.                  |
| A command | The command, in place of the install command of discovery. |
| `false`   | No install step. `setup` does all the work.                |

Use a command when the install of discovery fails for the repo, for example `npm install --legacy-peer-deps`. Use `false` for a service in a monorepo that installs at the root in its `setup`. A container installs in its Dockerfile, so `install` is invalid with `run: container`. When discovery selects a container, `install` has no effect.

The install step, `setup` and `command` get the environment of the service. `lo ls --json` shows the full command that runs before each start, in the field `setup` of each service.

`lo up` and `lo restart` read `run`, `command`, `install` and `setup` from the template each time they start a service that does not run. If the template changes `run`, the service starts with the new run kind, and localspace removes the container or the process of the previous kind. A service that runs keeps its command and setup until it restarts. `lo up` shows a warning when the template is different from the values of the service.

The service reads its port from the variable `PORT`. The value is the port in the container for a container. It is the host port for a process.

### Ready

`ready` has three forms:

| Value                         | How localspace tests the service                                                                                                                                          |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Empty                         | It opens a connection to the host port of the service. The service is ready when it answers. A service without a `port` is ready when it starts.                          |
| A string that starts with `/` | It sends an HTTP GET request to that path on the host port. The service is ready when the status code is lower than 400.                                                  |
| Any other string              | It runs the string as a shell command on the host, in the directory of the service and with the environment of the service. The service is ready when the exit code is 0. |

localspace tests again each 250 milliseconds. The service fails when it is not ready after 120 seconds.

### Restart

`restart` starts a service again when it exits. Write it as a policy, or as a mapping of fields.

```yaml
services:
  api:
    restart: on-failure
  worker:
    restart: { policy: on-failure, delay: 2s, max: 3, window: 5m }
```

| Field    | Type                 | Default | Meaning                                                                                              |
| -------- | -------------------- | ------- | ---------------------------------------------------------------------------------------------------- |
| `policy` | `no` or `on-failure` | `no`    | `on-failure` starts the service again when it exits. `no` starts it only when `health` says so.      |
| `delay`  | duration             | `1s`    | The wait before the first restart. Each next restart in the window doubles the wait, up to 1 minute. |
| `max`    | integer, 1 or more   | `5`     | The number of restarts that localspace makes in the window.                                          |
| `window` | duration             | `10m`   | The time in which localspace counts the restarts.                                                    |

A duration is a number with a unit, such as `500ms`, `30s` or `10m`.

With `on-failure`, a service starts again when its engine says that it is `exited` or `missing`, and the workspace expects it to run. A service that you stopped has the status `stopped`. It stays stopped. This is true after `lo down`, after `lo down --service` and after Stop in the dashboard.

localspace starts the service again with the actions of `lo restart --service`. Each restart is an event, for example `api exited; restarted it (2 of 5 in 10m)`. `lo ls` shows the number as `restarted 2×`. A start that you make with `lo up` or `lo restart` sets the number to 0.

When the service exits after `max` restarts in the window, localspace sets it to `failed`. The event tells you to read `lo logs` and `lo runs`. `lo up` starts the service again.

A supervisor makes the restarts. See [the supervisor](/localspace/guides/debug/#keep-a-service-running). A restart is a problem on a oneshot.

### Health

`health` checks a service while it runs. Write it as a check, or as a mapping of fields.

```yaml
services:
  api:
    health: /health
  worker:
    health:
      check: test $(( $(date +%s) - $(stat -f %m /tmp/worker.beat) )) -lt 60
      every: 1m
      restart: true
```

| Field     | Type               | Default           | Meaning                                                                                 |
| --------- | ------------------ | ----------------- | --------------------------------------------------------------------------------------- |
| `check`   | string             | The `ready` check | The test that localspace runs. It has the same three forms as [ready](#ready).          |
| `every`   | duration           | `30s`             | The time between two checks.                                                            |
| `timeout` | duration           | `5s`              | The time that one check has to answer. A check that does not answer in this time fails. |
| `retries` | integer, 1 or more | `3`               | The number of failed checks in a row that make the service `unhealthy`.                 |
| `restart` | boolean            | `false`           | Restart the service when it is `unhealthy`.                                             |

An empty `check` is the `ready` check of the service: a connection to its port, or its `ready`. A path that starts with `/` is an HTTP GET request on the host port. Any other string is a shell command on the host, in the directory of the service and with its environment. The service is healthy when the status code is lower than 400, or when the command exits with 0.

One check that passes makes the service `healthy` again. `lo ls` shows `healthy`, or `unhealthy` with the reason of the last failure. The dashboard shows the same in a badge. The status is empty until the first check. It is also empty when the service does not run.

With `restart: true`, localspace restarts a service that is `unhealthy`. The restarts count in the limits of [restart](#restart). When the service has no `restart`, the defaults of `restart` apply: `delay: 1s`, `max: 5` and `window: 10m`. A service that stays unhealthy after `max` restarts is stopped and set to `failed`.

A supervisor makes the checks. See [the supervisor](/localspace/guides/debug/#keep-a-service-running).

These are problems:

- A `restart` or a `health` on a oneshot.
- A `policy` that is not `no` or `on-failure`.
- A duration that is not a duration, or is not more than zero.
- A `max` or a `retries` of less than 1.
- A `health` with no `port` and with a `check` that is not a command.

A service that a shared instance runs has no restart and no health checks.

### Prerequisites

`requires` lists the things that a service that runs as a process must find on your machine. `lo up` and `lo restart` check the list before they start a service. A service that runs as a container skips the check, because its image has these things. A service that moves from a container to a process gets the check.

```yaml
services:
  api:
    run: process
    requires:
      - bin: python3
        version: ">=3.11"
      - lib: libpq
      - check: pg_config --version
        hint: brew install libpq
```

Each item has one of `bin`, `lib` and `check`:

| Field     | Type   | Meaning                                                                                                                                                                                       |
| --------- | ------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `bin`     | string | A program on `PATH`. With a `version`, localspace runs `<bin> --version` and reads the first version number in the output. For `go`, it runs `go version`. A run ends after 5 seconds.        |
| `lib`     | string | A system library. localspace runs `pkg-config`. With a `version`, it compares the output of `pkg-config --modversion`. A machine without `pkg-config` gets a problem that names `pkg-config`. |
| `check`   | string | A shell command that localspace runs in the directory of the service. The item is met when the command exits with 0.                                                                          |
| `version` | string | A constraint for `bin` or `lib`.                                                                                                                                                              |
| `hint`    | string | A text that tells how to meet the item. localspace shows it when the item fails. Each kind of item can have a `hint`.                                                                         |

A `version` is an operator and a number, `x`, `x.y` or `x.y.z`. The operators are `>=`, `>`, `<=`, `<`, `=` and `~`, which holds the major and minor version. A number without an operator means `=`. A constraint compares only the parts that it writes, so `3.11.4` meets `>=3.11` and `=3.11`, and does not meet `>3.11`. Write the value in quotes, because `>` starts a block in YAML.

Discovery adds the items that a process service must have, when it finds the language and the package manager in the source:

| Discovery finds                                                 | Item        | Version of the item                                            |
| --------------------------------------------------------------- | ----------- | -------------------------------------------------------------- |
| A Node framework                                                | `node`      | `.nvmrc`, `.node-version`, or `engines.node` of `package.json` |
| Go                                                              | `go`        | The `go` line of `go.mod`                                      |
| Python, FastAPI, Django or Flask                                | `python3`   | `.python-version`, or `requires-python` of `pyproject.toml`    |
| Ruby or Rails                                                   | `ruby`      | none                                                           |
| PHP or Laravel                                                  | `php`       | none                                                           |
| The package manager of the install step, such as `pnpm` or `uv` | The manager | none                                                           |

The version is the lowest version that the files accept, written as `>=`. A `bin` in `requires` replaces the discovered item of the same name. An `install` in the template removes the discovered package manager.

When an item is missing, `lo up` stops with the code `conflict`. The message lists each problem of each service, with its hint. Nothing starts. `lo up --check` makes the same check and starts nothing. When the supervisor cannot restart a service for the same reason, the event tells the problem.

These are problems:

- An item without one of `bin`, `lib` and `check`, or with more than one.
- A `version` on a `check`.
- A `version` that is not a constraint.

### Limits

`limits` sets the most memory and CPUs that a service can use.

```yaml
services:
  api:
    limits: { memory: 512m, cpus: 1.5 }
```

| Field    | Type           | Meaning                                                                                                               |
| -------- | -------------- | --------------------------------------------------------------------------------------------------------------------- |
| `memory` | string         | A size with a unit: `k`, `m` or `g`, also written `kb`, `mb` or `gb`, in uppercase or lowercase. 1 `k` is 1024 bytes. |
| `cpus`   | number above 0 | The number of cores. `1.5` is one core and a half.                                                                    |

Each engine holds a service to a limit in a different way:

| Engine                      | `memory`                                                                           | `cpus`                             |
| --------------------------- | ---------------------------------------------------------------------------------- | ---------------------------------- |
| `docker`, for a container   | Enforced. Docker applies `--memory`.                                               | Enforced. Docker applies `--cpus`. |
| `native`, for a process     | Watched. The supervisor stops the service when it uses more memory than the limit. | No effect                          |
| `pm2` plugin, for a process | Watched, as for `native`.                                                          | No effect                          |
| A different plugin engine   | No effect, unless the plugin tells the core that it holds the limit.               | No effect                          |

localspace does not use cgroups for a process on Linux. A user cannot rely on cgroups without administrator rights.

`lo up` shows a warning for each limit that has no effect, for example `api: the cpus limit has no effect on a process service`. `lo template validate` does not know the engine, so it shows no warning.

A watched memory limit works in this way. The supervisor measures the memory of the process group of the service each 10 seconds, as `lo stats` does. When the service uses more than the limit, the supervisor stops it. The status is `failed`, and the event tells the memory that the service used. With `restart: on-failure`, the service starts again with the rules of [restart](#restart), as after an exit.

A supervisor must run. `lo up` shows a warning when none runs.

`lo ls <workspace>` shows the limits in the run of the service, for example `process (512MiB max, 1.5 CPUs max)`. The dashboard shows the memory limit after the memory that the service uses.

These are problems:

- A `memory` that is not a size with a unit.
- A `cpus` that is not more than zero.
- A `limits` mapping with no `memory` and no `cpus`.

### Dependencies

A reference such as `${orders.internal_url}` can have two uses. A service can call `orders` to start, or it can only keep the address, for example for a webhook. `depends_on` tells localspace which services and resources a service must have.

```yaml
services:
  cms:
    depends_on: [db]
    env:
      DATABASE_HOST: ${db.internal_host}
      ORDERS_WEBHOOK_URL: ${orders.internal_url}/hook
  orders:
    depends_on: [db, cms]
    env:
      CMS_URL: ${cms.internal_url}/api
```

`depends_on` changes three things:

- **Start order.** A service starts after the items in its `depends_on`. A service without `depends_on` starts after the services that it references. In the example, `cms` starts before `orders`, although `cms` references `orders`.
- **`--service`.** `lo up --service orders` also starts the items in the `depends_on` of `orders`, and then their `depends_on`. It starts the resources that these services reference. A shared instance starts only if one of these services is in it, or if a selected service without `depends_on` references it.
- **Failures.** If an item in the `depends_on` of a service fails to start, the service does not start. `lo up` records it as `failed`.

Each item is the name of a service or a resource of the template. An item that is not a service or a resource is a problem. A service that lists itself is a problem. A cycle is a problem, for example when `cms` lists `orders` and `orders` lists `cms`.

### Attrs

`attrs` adds attributes to a service, besides the built-in ones. A reference such as `${booking.api_key}` reads one of them. The value is the one that the service has when it runs on your machine. It can have `${secret:...}` and `${env:...}`.

A name has letters, digits and `_`, and it does not start with a digit. It must not be the name of a built-in attribute. Each remote of the service must give each attribute of `attrs`. See [remotes](#remotes).

### Switch and rebuild rules

`lo set` moves a service to a different branch. It compares the changed files of the previous and the new source.

1. If a changed path matches a `rebuild_on` entry, the service rebuilds. The image build does not use the cache.
2. If not, the action in `on_switch` applies.

An entry of `rebuild_on` is a path pattern, such as `package-lock.json` or `db/*.sql`. An entry that ends with `/` matches each path in that directory. With `on_switch: none`, a running service does not change. See [`lo set`](/localspace/reference/cli/lo-set/).

### Watch

A supervisor watches the dependency files of each running service that has a source. When one of them changes, localspace installs the dependencies again and starts the service again. A supervisor runs when you use `lo ui`, `lo supervise` or `lo mcp`.

`watch` is a list of patterns that start at the directory of the service. A `*` matches in one path element. A pattern can go up with `..`, but it must stay in the repository. `watch: false` turns the watch off.

A service without `watch` watches the lockfiles that discovery finds in its directory. These are `package-lock.json`, `pnpm-lock.yaml`, `yarn.lock`, `bun.lock`, `uv.lock`, `poetry.lock`, `requirements*.txt`, `Pipfile.lock`, `go.sum`, `Gemfile.lock` and `composer.lock`.

When a watched file changes, the supervisor does these steps:

1. It waits until the files stay the same for 2 seconds. A branch switch or a pull writes many files, and it makes one install.
2. It runs the install step of the service. Services in the same directory with the same install step share one install, and it runs one time.
3. It starts each service again. The start runs the `setup` of the template, and it does not run the install step again.
4. It writes an event, for example `pnpm-lock.yaml changed; reinstalled and restarted web`.

If the install fails, localspace does not start the service again. The service stops and shows `failed`. The event has the end of the install output and the command `lo restart <workspace> --service <service>`. A notification gives the same command.

A container service has no install step. A change makes localspace build the image again and start the container. The build uses the cache, unless a changed path matches `rebuild_on`.

### Host

`host` gives one exposed service a name that is not the machine pattern, for example `front.{workspace}.acme.com`. `${front.public_url}` and the route of the proxy use this name. A service without `host` keeps the name of the machine settings.

`{workspace}` is the workspace name as it is in host names. `{service}` is the name of the service. The name must have these properties:

- It is lowercase and it has valid DNS labels.
- It is in one of the `domains` of the template.
- It has 253 characters or fewer, also for a workspace name that has 63 characters.

With `{workspace}`, each workspace has a separate name, and the workspaces run side by side. Without `{workspace}`, such as `front.acme.com`, the name is the same for all workspaces. One workspace holds it at a time. `lo up` stops with the code `conflict` and names the workspace that holds it. Run `lo down` for that workspace, then run `lo up` again.

A service that you share between workspaces cannot have a `host`. A shared instance has one name for all the workspaces that use it.

### Aliases

`aliases` gives one exposed service fixed host names, for example `sso.acme.com`. An SSO provider can accept only one callback origin, but each workspace of the template has a separate URL. An alias is the same name for all workspaces, and one workspace answers it at a time.

`lo checkout <workspace>` points each alias of the template to the service of that workspace. The workspace that had the alias keeps running at its normal URL. When no workspace holds an alias, the proxy has no route for it. See [fixed ports](/localspace/guides/fixed-ports/#fixed-host-names).

An alias has these properties:

- It is one fixed name. It has no `{workspace}` and no `{service}`.
- It is lowercase and it has valid DNS labels.
- It is in one of the `domains` of the template, so that the DNS server of localspace answers it.
- It is not the same as an alias or the `host` of a different service.

Aliases are for the proxy in domain mode. In IP mode, `lo checkout` does not move them.

### Mounts

The key is the name of a resource of the kind `volume`. The value is an absolute path in the container. A key that is not a volume resource is a problem. A relative path is a problem. `mounts` is invalid when `run` is `process`.

### Container options

A service that runs as a container, with `image` or with `run: container`, can have the options of this table. Each option is a problem on a service that does not set `image` or `run: container`.

| Field         | Type                           | Meaning                                                                                                                                               |
| ------------- | ------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `platform`    | `linux/amd64` or `linux/arm64` | The platform of the image, for an image that is made for one architecture. A build from a Dockerfile uses it too.                                     |
| `entrypoint`  | string or list of strings      | It replaces the entrypoint of the image. The first word is the program. The other words come before `args`. It is a problem with `command`.           |
| `args`        | list of strings                | They replace the `CMD` of the image. It is a problem with `command`.                                                                                  |
| `working_dir` | string                         | The working directory in the container. It must be an absolute path.                                                                                  |
| `publish`     | list of integers               | More container ports. localspace publishes each port on a host port that it selects. A reference reads it as `${<service>.ports.<port>}`.             |
| `volumes`     | list of volumes                | Host paths and named volumes to mount, besides the volume resources of `mounts`. See the next table.                                                  |
| `cap_add`     | list of strings                | Linux capabilities for the container: `IPC_LOCK`, `NET_ADMIN`, `NET_BIND_SERVICE`, `NET_RAW`, `SYS_NICE`, `SYS_PTRACE`, `SYS_RESOURCE` or `SYS_TIME`. |
| `oneshot`     | boolean                        | A job that runs to completion, such as a migration. See [oneshot](#oneshot).                                                                          |

An item of `volumes` has these fields:

| Field       | Meaning                                                                                                                                               |
| ----------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `source`    | A host path to mount. A relative path starts at the template directory, or at the worktree in worktree mode.                                          |
| `volume`    | The name of a named volume of yours. localspace does not make it with a label, and `lo rm` does not remove it. Use `source` or `volume`, not the two. |
| `target`    | The path in the container. It must be an absolute path. Necessary.                                                                                    |
| `read_only` | If `true`, the container cannot write to it.                                                                                                          |

```yaml
services:
  worker:
    image: acme/worker:3
    platform: linux/amd64
    entrypoint: [/bin/tini, --]
    args: [worker, --queue, default]
    working_dir: /app
    publish: [9090]
    cap_add: [SYS_PTRACE]
    volumes:
      - { source: ./config, target: /app/config, read_only: true }
      - { volume: worker-cache, target: /cache }
```

### Oneshot

A service with `oneshot: true` runs one time at each start and then stops. It is `done` if it stops with the exit code 0, and `failed` if not. A service that has it in `depends_on` starts after it is `done`. That service does not start if the oneshot fails. `lo logs` shows the output of the last run.

A oneshot has no `port`, no `expose` and no `ready`. Each of them is a problem.

```yaml
services:
  migrate:
    image: acme/api:latest
    oneshot: true
    args: [npm, run, migrate]
    depends_on: [db]
    env:
      DATABASE_URL: ${db.url}
  api:
    image: acme/api:latest
    port: 8080
    depends_on: [migrate]
```

### Problems in a service

- A source service in template mode must have a `repo`, and the repo must be in `repos`.
- `expose: true` is invalid without a `port`.
- `host` is invalid without `expose: true`. It is valid for an image service that has `expose: true`.
- `host` must be a valid host name, in lowercase, in one of the `domains`. It must have only the replacements `{workspace}` and `{service}`.
- Two services must not have the same name in `host`.
- `aliases` is invalid without `expose: true`. An alias must be a valid host name, in lowercase, with no replacements, in one of the `domains`. It must not be the same as an alias of a different service or a `host`.
- A reference in `env` must name a service or a resource of the template. The attribute must be one that the service or the resource has. See [references](/localspace/reference/references/).
- An item in `depends_on` must name a service or a resource of the template, and `depends_on` must not make a cycle.
- `install` is invalid with `image` and with `run: container`.
- `watch` is invalid with `image` and with `oneshot`. A pattern must be valid and must stay in the repository.
- A [container option](#container-options) is invalid on a service that does not set `image` or `run: container`. `entrypoint` and `args` are invalid with `command`. A `working_dir` or a volume `target` that is not an absolute path is a problem. A port of `publish` must not be the `port` of the service, and must not be in the list two times.

## Packages

A package is code in a repository that services use, for example a Python package that two services import. The key in `packages` is the name of the package.

```yaml
packages:
  shared-lib:
    repo: libs
    path: python/shared
    consumers: [api, worker]
```

| Field       | Type            | Default              | Meaning                                                                                         |
| ----------- | --------------- | -------------------- | ----------------------------------------------------------------------------------------------- |
| `repo`      | string          | none                 | The name of a repo in `repos`. It can be the repo of the consumers. Necessary in template mode. |
| `path`      | string          | The root of the repo | The directory of the package in the repo. It must stay in the repository.                       |
| `consumers` | list of strings | none                 | The services that use the package. Each one must run from a source. At least one is necessary.  |

In worktree mode, the package is in the worktree, and `repo` is invalid.

### Follow a package

The supervisor looks at the directory of the package for each workspace that runs a consumer.

- A change in a source file starts each running consumer again. A file is a source file when it is not a manifest or a lockfile. The supervisor does not look at hidden files, compiled files, `.git`, `node_modules`, `__pycache__`, `.venv`, `dist`, `build` and `*.egg-info`.
- A change in a manifest or a lockfile in the top directory of the package installs the dependencies of each consumer again. Then the consumer starts again. The manifests are `pyproject.toml`, `setup.cfg`, `setup.py`, `package.json`, `go.mod`, `Gemfile` and `composer.json`. The lockfiles are those of [watch](#watch). The install follows the rules of `watch`, with the same wait of 2 seconds.

Use a `path` that is the directory of the package. A `path` at the root of a large repository makes the supervisor look at many files.

### Check at start

`lo up` checks each consumer that it starts. It shows a warning with the way to fix the problem, and it starts the service.

- The consumer must run the code of the checkout of the workspace. A Python venv must not hold an installed copy of the package, or an editable install of other code. The venv is `.venv` or `venv` in the directory of the consumer, or above it. The fix is `pip install -e <path>` in the venv. In `node_modules`, the package must be a link to the checkout.
- The language must be a version that the package supports. localspace compares `requires-python` or `python_requires` with the Python of the venv, or `python3`. It compares `engines.node` with `node`.

### Problems in a package

- In template mode, `repo` is necessary and must be in `repos`. In worktree mode, `repo` is invalid.
- `path` must stay in the repository.
- `consumers` must list at least one service. Each item must name a service of the template that runs from a source, not an `image`.

## Resources

A resource is a stateful dependency, such as a database. localspace makes it for each workspace. The key in `resources` is the name of the resource.

| Field           | Type                      | Default                                               | Meaning                                                                                                                                                      |
| --------------- | ------------------------- | ----------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `kind`          | string                    | none                                                  | The kind of resource: `postgres`, `mongo`, `redis`, `s3` or `volume`. A plugin can add more kinds. Necessary.                                                |
| `version`       | integer                   | `16` for `postgres`, `8` for `mongo`, `7` for `redis` | The major version of the server image. `s3` and `volume` do not use it.                                                                                      |
| `seed`          | string or mapping         | none                                                  | The data to load when the resource is new. See [seed](#seed).                                                                                                |
| `readonly_role` | boolean                   | `false`                                               | Make a read-only role in the database. It gives the attribute `readonly_url`. Only for `postgres`.                                                           |
| `image`         | string                    | The official image of the kind                        | An image to run in place of the official image, for example `pgvector/pgvector:pg16`. The resource then runs in a separate instance. Invalid for a `volume`. |
| `remotes`       | mapping of name to remote | none                                                  | Deployments of the resource that run elsewhere. See [remotes](#remotes). A `volume` has none.                                                                |
| `default`       | string                    | none                                                  | The remote of `remotes` that a workspace uses when it selects nothing.                                                                                       |

An unknown `kind` is a problem. The message lists the kinds that are installed.

### Resource kinds

| Kind       | Isolation              | Seed file                   | Attributes for references                                             |
| ---------- | ---------------------- | --------------------------- | --------------------------------------------------------------------- |
| `postgres` | `instance`, `database` | `.sql` or `.sql.gz` dump    | `url`, `readonly_url`, `host`, `port`, `name`                         |
| `mongo`    | `instance`, `database` | none                        | `url`, `host`, `port`, `name`                                         |
| `redis`    | `instance`, `database` | none                        | `url`                                                                 |
| `s3`       | `instance`, `database` | none                        | `url`, `host`, `port`, `bucket`, `region`, `access_key`, `secret_key` |
| `volume`   | `instance`             | `.tar.gz` or `.tgz` archive | `name`                                                                |

The isolation is a choice of the machine. See the setting [`resources`](/localspace/reference/config/#resources). The [resources guide](/localspace/guides/resources/) tells how isolation works.

### Seed

A seed is a file, a command, or the two together. When the two are present, the file loads first.

| Form      | Meaning                                                            |
| --------- | ------------------------------------------------------------------ |
| A string  | The path of a seed file. It is the same as `seed: {file: <path>}`. |
| A mapping | The fields `file`, `run` and `service`. Other keys are a problem.  |

| Field     | Type   | Meaning                                                                                                                                             |
| --------- | ------ | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `file`    | string | The path of a file that the resource loads. The file must be present.                                                                               |
| `run`     | string | A command that fills the resource. It runs in the directory or the container of `service`, with the environment of that service, after its `setup`. |
| `service` | string | The service that runs `run`. It must reference the resource in its `env` or in its `mounts`.                                                        |

`run` and `service` go together. A `service` without `run` is a problem. A `run` without `service` is a problem. `redis`, `mongo` and `s3` take no seed file, so seed them with `run`.

A seed command runs one time for each new resource. It runs again after `lo db reset`.

## Remotes

A remote is a deployment of a service or a resource that runs elsewhere. localspace does not start, stop or remove it. Each workspace selects if a service or a resource runs on your machine or on one of its remotes. See [use services that run elsewhere](/localspace/guides/remote-services/).

A remote is a mapping with these fields:

| Field   | Type                        | Default | Meaning                                                                                                                     |
| ------- | --------------------------- | ------- | --------------------------------------------------------------------------------------------------------------------------- |
| `url`   | string                      | none    | Where the remote answers. It has a scheme, such as `https://host`. It can have `${secret:...}` and `${env:...}`. Necessary. |
| `ready` | string                      | none    | A path such as `/health`, or a shell command. See [ready](#ready-of-a-remote).                                              |
| `attrs` | mapping of string to string | none    | The attributes that references read from the remote, besides those that its URL gives. The values can be secrets.           |

A service or a resource lists its remotes in `remotes`. The top-level `external` lists the parts that the services use, that are external to the workspace and that have no local service or resource. A part of `external` is one remote, as in the example below. It can also have a list of sources, which can be a service of a different workspace. See [external parts](#external-parts). A reference reads a part with its name, for example `${stripe.key}`.

```yaml
services:
  booking:
    port: 8080
    attrs: { api_key: dev-key }
    remotes:
      staging:
        url: https://booking.staging.acme.com
        ready: /health
        attrs: { api_key: "${secret:booking/staging_key}" }
    default: staging

resources:
  booking-db:
    kind: postgres
    remotes:
      staging:
        url: ${secret:booking-db/staging_url}

external:
  stripe:
    url: https://api.stripe.com
    attrs: { key: "${secret:stripe/test_key}" }
```

### Ready of a remote

`ready` has two forms. A string that starts with `/` is a path. localspace sends an HTTP GET request to the URL with that path, and the remote answers when the status code is lower than 400. Any other string is a shell command on the host. The remote answers when the exit code is 0.

With `ready`, the status of the remote is `reachable` or `unreachable`. localspace checks at `lo up` and when a command or a page reads the workspace. Without `ready`, the status is `remote`. A service that lists a remote in `depends_on` waits up to 15 seconds for the check, and does not start when it fails.

### Problems in a remote

- A remote without `url` is a problem. A `url` without a scheme is a problem.
- A remote of a service must give each attribute in the `attrs` of the service.
- A remote of a resource must give each attribute that an `env` reads from the resource. Its URL gives `url`, `host`, `port` and `name`.
- `default` must name a remote of the same service or resource. It must not be used with `shared: true`.
- A part of `external` must not have the name of a service or a resource.
- The name of a remote must have lowercase letters, digits and dashes only.
- A value in `url` or `attrs` can use `${secret:...}` and `${env:...}`. Other references are a problem.
- A reference to an attribute that the service and its remotes do not give is a problem.

## External parts

An external part is a part that the services use and that is external to the workspace. It has no service and no resource in the template. A reference reads it with its name, as for a service. See [connect workspaces of different templates](/localspace/guides/linked-workspaces/).

A part has one of two forms:

- A remote. Give `url`, and `ready` and `attrs` if necessary. See [remotes](#remotes).
- A list of sources in `from`. localspace tries the sources in order, and the first source that is available wins. A source is a service of a different workspace on this machine, or a remote.

```yaml
external:
  stripe:
    url: https://api.stripe.com
  api:
    from:
      - workspace: { template: backend, ref: same }
      - workspace: { template: backend, ref: main }
      - { name: staging, url: "https://api.staging.acme.com", ready: /health }
    service: api
    start: true
    attrs: { api_key: dev-key }
```

### Fields of a part

| Field     | Type                        | Default | Meaning                                                                                                                                              |
| --------- | --------------------------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `url`     | string                      | none    | The URL of a part that is one remote. Do not use it with `from`. Put the URL on a source of `from`.                                                  |
| `ready`   | string                      | none    | The check of a part that is one remote. Do not use it with `from`.                                                                                   |
| `from`    | list of sources             | none    | The sources, in the order to try. See [sources](#sources).                                                                                           |
| `service` | string                      | none    | The service that a workspace source reaches. Necessary when `from` has a workspace source. It is a problem without one.                              |
| `start`   | boolean                     | `false` | If `true`, `lo up` starts the service of a workspace source that is stopped. The workspace source is then available. It is a problem without `from`. |
| `create`  | boolean                     | `false` | If `true`, `lo up` makes the workspace of a workspace source that localspace does not find, from its template on its ref, and starts it.             |
| `attrs`   | mapping of string to string | none    | The attributes that references read from the part. All the sources get them. An `attrs` of a source replaces the value of the same name.             |

### Sources

A source is a mapping. It has a `workspace` field or a `url` field. It does not have the two.

#### Workspace source

A workspace source finds a workspace by its template and its ref, and not by its name. The ref is the ref of the repository that the `service` runs from. The field `workspace` is a mapping with these fields:

| Field      | Type   | Default | Meaning                                                                                                                                                  |
| ---------- | ------ | ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `template` | string | none    | The name of the template of the workspace. In worktree mode, the name of the template is the name of the directory of the repository. Necessary.         |
| `ref`      | string | none    | `same`, or a branch such as `main`. `same` is the branch that the workspace of the consumer runs. Give a `ref` or a `context`, and not the two.          |
| `context`  | string | none    | `same`, or a fixed development context such as `ABC-123`. `same` is the context of the workspace of the consumer. Give a `ref` or a `context`.           |
| `repo`     | string | none    | The repository of the consumer. `ref: same` reads the branch of this repository. Use it in template mode when the template has more than one repository. |

These rules apply:

- A workspace source does not match the workspace of the consumer.
- If more than one workspace matches, the part is unresolved. The message tells you to select one with `workspace:<name>`.
- A workspace source is available when its service runs. It is also available when the part has `start: true`.
- With `create: true`, the first workspace source that finds no workspace makes one. localspace does not try the next sources. The workspace has the name of the ref, or `<template>--<ref>` when a workspace has that name.
- A source with `context` finds the workspaces of the template that have this context and the `service`. It also finds a workspace that has no repository, such as one that only has resources of the infrastructure. See [development context](/localspace/guides/linked-workspaces/#match-by-development-context).
- If the workspace of the consumer has no context, a source with `context: same` is not available.
- `create` does not work with a source that has a `context`, because there is no ref to make the workspace on.
- `repo` is a problem with a `ref` other than `same`. `repo` is also a problem in worktree mode, where `ref: same` reads the branch of the worktree.

#### Remote source

A remote source is a remote of the part. It has these fields:

| Field   | Type                        | Default | Meaning                                                                                                                            |
| ------- | --------------------------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| `url`   | string                      | none    | Where the remote answers. Necessary. It can have `${secret:...}` and `${env:...}`.                                                 |
| `name`  | string                      | none    | The name that a workspace uses in the choice `remote:<name>`. Give it to a source that a workspace must be able to select by name. |
| `ready` | string                      | none    | A path such as `/health`, or a shell command. See [ready](#ready-of-a-remote).                                                     |
| `attrs` | mapping of string to string | none    | The attributes of this source. They replace the `attrs` of the part.                                                               |

A remote source is available when it has no `ready`, or when its `ready` check answers.

### Include shared parts

Some templates can use the same backend. To write its `external` part one time, put it in a shared file and name the file in `include`.

```yaml title="~/.localspace/templates/_shared/backend.yaml"
external:
  api:
    from:
      - workspace: { template: backend, context: same }
      - { name: preprod, url: "https://api.preprod.acme.com", attrs: { key: "${secret:backend/preprod_key}" } }
    service: api
```

```yaml title="~/.localspace/templates/frontend/localspace.yaml"
include: [../_shared/backend.yaml]

external:
  api: { start: false }
```

These rules apply:

- A path in `include` starts at the directory of the file that has the `include`. A path that starts with `~/` is in your home directory.
- An included file has `external` and no other key. Any other key is a problem, with the path and the line of the included file.
- The `external` parts of the template replace the parts of the included files field by field. A field that the template gives replaces the included field. The `attrs` of the template add to the included `attrs`, and a name that is in the two takes the value of the template. The list `from` is one field: a `from` in the template replaces the full included list.
- When a template has more than one file in `include`, a file after it replaces the earlier files in the same way.
- A change in a template does not change a different template that includes the same file.
- A problem in an included file shows the path of that file and its line, such as `_shared/backend.yaml:4:9`.
- localspace does not read a directory of templates that has a name that starts with `_` as a template. A file in it is not a template. Do not start the name of a template with `_`.
- The choices of a workspace, such as `api=remote:preprod`, do not change.

### Values of a reference

A reference to a part that resolved to a workspace source reads the service of that workspace. See [references](/localspace/reference/references/#linked-parts). A reference to a remote source reads the remote, as in [remote attributes](/localspace/reference/references/#remote-attributes).

### Choices of a workspace

The `from` list gives the default order. Each workspace can select a different source with `lo new`, `lo set` or the MCP tools:

| Choice               | Meaning                                                                                          |
| -------------------- | ------------------------------------------------------------------------------------------------ |
| `api=workspace:<ws>` | The `service` of the workspace `<ws>`. The template and the ref of that workspace do not matter. |
| `api=remote:<name>`  | The remote source with that `name`.                                                              |
| `api=<url>`          | A URL that you enter. The template does not list it.                                             |
| `api=auto`           | The order of `from` again.                                                                       |

`--attr api.<name>=<value>` gives an attribute to the choice of one workspace. It wins over all the `attrs` of the template. `--attr` refuses a built-in attribute such as `url`, `host` or `port`. Set `api=<url>` in its place.

### Problems in an external part

- A part must not have the name of a service or a resource.
- A part with `from` must not have `url` or `ready` at its top level. Put them on a source.
- A source with `workspace` must not have `url`, `ready`, `name` or `attrs`.
- A workspace source must have `template`, and a `ref` or a `context`. It must not have the two. A `context` must be `same` or a name of letters, digits, dots, dashes and underscores.
- `create` must have a workspace source with a `ref`.
- `ref: same` in a template with more than one repository must have `repo`. `repo` must name a repository of the template.
- Two remote sources of a part must not have the same `name`.
- A part with a workspace source must have `service`.
- A part without a workspace source must not have `service`, `start` or `create`.
- A reference to an attribute that a part with only remote sources does not give is a problem. Each source must give the attribute in its `attrs`, or the part must give it.
- The rules for a remote also apply to each remote source. See [problems in a remote](#problems-in-a-remote).

At `lo up`, a part can be unresolved. This is not a problem of the file. It is the state of the workspace. The part has the status `unresolved` and a message. For example: `no source of api is available: no workspace of backend on feature-1234; no workspace of backend on main`. A service that reads an unresolved part does not start.

## Full example

```yaml title="localspace.yaml"
defaults:
  ref: develop

repos:
  booking-service: ~/code/booking-service
  customer-service:
    path: ~/code/customer-service
    ref: main
  frontend: ~/code/frontend

https: true

services:
  booking:
    repo: booking-service
    run: container
    port: 8080
    expose: true
    ready: /health
    env:
      DATABASE_URL: ${booking-db.url}
      CUSTOMER_URL: ${customer.internal_url}
      APP_KEY: ${secret:booking/app_key}
    rebuild_on:
      - Dockerfile
      - go.sum
  customer:
    repo: customer-service
    dir: server
    port: 8080
    shareable: true
    install: npm install --legacy-peer-deps
    setup: npm run migrate
    command: npm start
    env:
      DATABASE_URL: ${customer-db.url}
  frontend:
    repo: frontend
    port: 3000
    expose: true
    depends_on: [booking]
    env:
      VITE_BOOKING_URL: ${booking.public_url}
  storage:
    image: chrislusf/seaweedfs:4.55
    port: 8333

resources:
  booking-db:
    kind: postgres
    version: 16
    seed: seeds/booking.sql.gz
    readonly_role: true
  customer-db:
    kind: postgres
    seed:
      run: npm run seed
      service: customer
```

A repository in worktree mode has a shorter file. Each service has no `repo`, and the file has no `repos`:

```yaml title=".localspace.yaml"
services:
  web:
    port: 3000
    expose: true
    command: npm run dev -- --port $PORT
    env:
      DATABASE_URL: ${db.url}

resources:
  db:
    kind: postgres
```
