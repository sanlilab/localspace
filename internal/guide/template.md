# Write a template for localspace

A template tells localspace which services and resources make up a system. Read this guide when you write or change a template, or the `.localspace.yaml` of a repository. To run a workspace, read the guide of `lo skill`.

Read the [template reference](https://localspace.sanlilab.dev/docs/reference/template/) for all fields. This guide gives the shape and short examples. The reference is the source of truth. Do not use a field that the reference does not list.

## Where the file is

There are two modes. The mode decides the file name.

| Mode     | File                                               | Source of the code                                       |
| -------- | -------------------------------------------------- | -------------------------------------------------------- |
| Template | `<template directory>/<name>/localspace.yaml`      | Each service names a `repo` from `repos`.                |
| Worktree | `.localspace.yaml` at the root of a git repository | Each service runs from the worktree that holds the file. |

- `lo template ls --json` lists the templates and the directory of each. If it finds none, it prints the directory that it searched. The name of the directory is the name of the template.
- The default directory is `templates` in the localspace home: `~/.localspace/templates`, or `$LOCALSPACE_HOME/templates`. To add a template, make the directory `~/.localspace/templates/<name>` and write `localspace.yaml` in it. The setting `templates` in `config.yaml` can name more directories. `lo about` shows the path of `config.yaml`.
- In worktree mode, the file has no `repos` and no `repo` field. `lo up` in the worktree reads the file.
- Paths in the file start at the directory of the file. A path that starts with `~/` is in the home directory.
- Strict mode: an unknown field or a value of an incorrect type is a problem.

## The shape

| Key            | Meaning                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| -------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `defaults.ref` | The branch that a repo uses when nothing else selects one.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `repos`        | Template mode only. The git repositories. A value is a path on this machine, a git URL that localspace clones (`https://...` or `git@host:owner/repo.git`), or a mapping with `path`, `url` and `ref`. The machine setting `dirs` sets the clone directory.                                                                                                                                                                                                                                                                                     |
| `services`     | The processes and containers. Fields include `repo`, `port`, `expose`, `host`, `aliases` (fixed host names that `lo checkout` points to one workspace), `command`, `install`, `setup`, `ready`, `restart`, `health`, `watch`, `requires`, `limits`, `env`, `depends_on`, `image`, `attrs`, `remotes`, `default` and `profiles`. A container also takes `platform`, `entrypoint`, `args`, `working_dir`, `publish`, `volumes`, `cap_add` and `oneshot` (a job such as a migration that runs to completion before the services that list it in `depends_on`). |
| `packages`     | Code of a repository that services use. A mapping of name to `repo`, `path` (the directory of the package in the repo) and `consumers` (the services that use it). A change in a source file starts the consumers again. A change in a manifest or a lockfile also installs their dependencies again.                                                                                                                                                                                                                                           |
| `resources`    | The stateful dependencies. `kind` is `postgres`, `mongo`, `redis`, `s3` or `volume`. Fields include `version`, `seed`, `image` (for example `pgvector/pgvector:pg16`) and `remotes`.                                                                                                                                                                                                                                                                                                                                                            |
| `external`     | The parts that the services use and that are external to the workspace. A part is one remote, with a `url` and `attrs`. It can also have a list of sources in `from`, with `service`, `start` and `create`. A source is a service of a different workspace on this machine, or a remote.                                                                                                                                                                                                                                                        |
| `include`      | Files, relative to this file, with `external` parts that the template reuses. An included file has `external` and no other key. The parts of the template replace the included parts field by field. A directory of templates that starts with `_` is not a template.                                                                                                                                                                                                                                                                           |
| `domains`      | The domains of the `host` names of the services.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `profiles`     | The profiles that all the services are in. A service can also list its own.                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |

A service that has a `port` listens on it. localspace selects a host port for each workspace, so two workspaces do not collide.

It gives the port to the service in the variable `$PORT`. For a process, `$PORT` is the host port, and the command must listen on it (`--port $PORT`). The number in `port` only says that the process listens, so any number works. For a container, `port` is the port that the process in the container listens on, and `$PORT` has the same number. Other services read the address with `${api.internal_url}`.

`install` is the install step of a process. If you omit it, lo runs the install command that it finds, such as `npm ci`. Set `install` when that command fails or when the repository installs at its root (`install: false`, and do the work in `setup`).

`ready` is how lo tests that a service is ready. If you omit it, lo opens a TCP connection to the port. Set `ready: /health` for an HTTP check. A service with no `port` is ready when it starts.

`restart: on-failure` starts a service again when it exits. A service that you stopped stays stopped. `health: /health` checks a running service each 30 seconds with the rules of `ready`. `health: {check: /health, restart: true}` restarts it when it is unhealthy. For the two fields, a supervisor must run: `lo ui`, `lo supervise` or `lo mcp` starts one.

`requires` lists the things that a service that runs as a process must find on this machine: `{bin: python3, version: ">=3.11"}`, `{lib: libpq}` or `{check: "pg_config --version", hint: "brew install libpq"}`. Each item can have a `hint`. Discovery adds the runtime and the package manager of the service. `lo up` and `lo restart` stop with a list of the missing items before they start a service. `lo up --check` makes the check and starts nothing.

`watch` lists the files, relative to the directory of the service. When one of them changes, the supervisor installs the dependencies again and starts the service again. If you omit it, the service watches the lockfile that discovery finds. `watch: false` turns it off. If an install fails, the service stops and shows `failed`, and `lo restart <workspace> --service <service>` tries again. `lo up` warns when a consumer of a package runs an installed copy of it, or a Python or Node version that the package does not support.

`limits: {memory: 512m, cpus: 1.5}` sets the most memory and CPUs that a service can use. Docker holds a container to the two limits. For a process, the supervisor stops the service when it uses more memory than the limit, and the cpus limit has no effect. `lo up` shows a warning for a limit that has no effect.

`depends_on` is optional, also for an external part. Without it, a service starts after the services that it references. `lo up` also starts a linked workspace that a reference reaches, if the part has `start: true`. With `depends_on`, the service also does not start when the item fails or is not available.

A remote is a deployment off this machine, given by a URL. A service or a resource lists its remotes in `remotes`. A workspace selects one with `lo new` or `lo set`. The top-level `external` lists parts that have no service or resource of the template, such as the sandbox API of a third party. A part with `from` can reach a service of a workspace of a different template. See the example "A part that reaches a service of a different workspace".

The name of a service, a resource and a part of `external` must be different from each other. It has lowercase letters, digits and dashes only.

## References

A reference is `${...}`. It works in the values of `env` of a service, and in the `url` and `attrs` of a remote.

| Reference                   | Value                                                                                                                         |
| --------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `${api.internal_url}`       | The address with which a service reaches `api`. Use it between services.                                                      |
| `${api.public_url}`         | The URL that a browser uses. `api` must have `expose: true`.                                                                  |
| `${api.websocket_url}`      | `public_url` with `wss` or `ws`, for a WebSocket from a browser. `${api.internal_websocket_url}` is `internal_url` with `ws`. |
| `${db.url}`                 | The URL of a resource. A `postgres` resource also has `host`, `port`, `name` and `readonly_url`.                              |
| `${stripe.key}`             | The attribute `key` of `external.stripe`, or of an `attrs` entry.                                                             |
| `${secret:stripe/test_key}` | A secret. Set it with `lo secret set <path>`. Do not write a secret in the file.                                              |
| `${env:NAME}`               | A variable of the environment of `lo`.                                                                                        |
| `${workspace.name}`         | The name of the workspace.                                                                                                    |

An internal reference has a different value for each consumer. Use `public_url` only for a value that a browser reads, such as the API address in a frontend. `${...}` does not work in `command`, `setup`, `ready` or `seed`. These commands get the resolved `env` from the shell.

## Check the template

1. Run `lo template validate <name>`. In worktree mode, run `lo template validate <path>` with the path of the repository. It starts nothing. With MCP, call `templates` with `template`, or with `dir` for a repository.
2. If the file is correct, the output is `<file>: template <name> is valid` and the exit code is 0.
3. If the file has problems, lo prints one line for each problem, as `<file>:<line>:<column>: <message>`. The exit code is 1. With `--json`, the `problems` list has `line`, `column`, `path` and `message`.
4. Correct each problem. Run the command again until it prints `is valid`.

These are the problems that you can see:

- `unknown field "prot"`: the field name is not correct.
- `expose needs a port`: a service with `expose: true` has no `port`.
- `postgres resource "db" has no urll; use url, readonly_url, host, port, name`: a reference to an attribute that the resource does not have.
- `unknown repo "web"; repos are listed under repos`: a service names a repo that `repos` does not have.

`lo template ls` shows the number of problems of each template. A template that has a problem does not start. `lo up` also refuses to start a file that has problems.

## Use the template

1. Run `lo new <workspace> --template <name> [<service>=<branch> ...]`. Without a branch for a repo, lo uses `ref` of the repo or `defaults.ref`.
2. Run `lo up <workspace>`. It waits until each service is ready.
3. If a service fails, run `lo logs <workspace> <service>`. If it crashed, run `lo runs <workspace> <service>`.
4. After a change in the template, run `lo up <workspace>` again. A service that runs keeps its command until it restarts.

## Examples

Each example is complete. Change the names and paths.

### One repository and a database

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  app: ~/code/app

services:
  app:
    repo: app
    port: 3000
    expose: true
    command: npm run dev -- --port $PORT
    env:
      DATABASE_URL: ${db.url}

resources:
  db:
    kind: postgres
```

### A web service, an API, a database and a cache

`web` calls `api` from its server, and the browser calls `api` too. So `web` gets the internal URL and the public URL. `depends_on` makes `api` start after `db`, and `web` start after `api`.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  web: ~/code/web
  api: ~/code/api

services:
  web:
    repo: web
    port: 3000
    expose: true
    depends_on: [api]
    env:
      API_URL: ${api.internal_url}
      NEXT_PUBLIC_API_URL: ${api.public_url}
  api:
    repo: api
    port: 8080
    expose: true
    ready: /health
    setup: npm run migrate
    depends_on: [db]
    env:
      DATABASE_URL: ${db.url}
      CACHE_URL: ${cache.url}

resources:
  db:
    kind: postgres
    seed:
      run: npm run seed
      service: api
  cache:
    kind: redis
```

### A monorepo in worktree mode

The repository installs all packages at its root. So the service sets `install: false` and does the install in `setup`.

```yaml title=".localspace.yaml"
services:
  web:
    dir: apps/web
    port: 3000
    expose: true
    install: false
    setup: pnpm install --frozen-lockfile --filter web...
    command: pnpm --filter web dev --port $PORT
    env:
      DATABASE_URL: ${db.url}

resources:
  db:
    kind: postgres
```

### A service with a remote

`booking` runs from the code on this machine. It also has a remote on staging, and the remote is the default. The remote must give each attribute in `attrs`. A secret keeps the key out of the file.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  api: ~/code/api
  web: ~/code/web

services:
  booking:
    repo: api
    port: 8080
    attrs:
      api_key: dev-key
    remotes:
      staging:
        url: https://booking.staging.acme.com
        ready: /health
        attrs:
          api_key: ${secret:booking/staging_key}
    default: staging
  web:
    repo: web
    port: 3000
    env:
      BOOKING_URL: ${booking.internal_url}
      BOOKING_KEY: ${booking.api_key}
```

Without a selection for `booking`, a workspace uses the remote, because `default` is `staging`. To run `booking` from your code, use `lo new <workspace> --template <name> booking=<branch>`.

### A part that is external to the workspace

`stripe` has no service or resource in the template. The service reads its URL and its key with references.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  api: ~/code/api

services:
  api:
    repo: api
    port: 8080
    env:
      STRIPE_URL: ${stripe.url}
      STRIPE_KEY: ${stripe.key}

external:
  stripe:
    url: https://api.stripe.com
    attrs:
      key: ${secret:stripe/test_key}
```

### A part that reaches a service of a different workspace

The frontend uses the `api` of a workspace of the template `backend`. The first source that is available wins: the backend on the branch of this workspace, then the backend on `main`, then a remote.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  frontend: ~/code/frontend

external:
  api:
    from:
      - workspace: { template: backend, ref: same }
      - workspace: { template: backend, ref: main }
      - { name: staging, url: "https://api.staging.acme.com", ready: /health }
    service: api
    start: true

services:
  web:
    repo: frontend
    port: 3000
    env:
      API_URL: ${api.internal_url}
```

- A workspace source finds a workspace by its template and the ref of the repository that its `service` runs from. It does not use the name of the workspace. A source `workspace: { template: backend, context: same }` finds the workspace of the template that has the same development context as this workspace, on any branch. `lo new --context <name>` and `lo set <workspace> --context <name>` set the context, and `--match <word>` sets it to the word.
- `ref: same` is the branch of this workspace. If the template has more than one repo, add `repo: <name>`. In worktree mode, do not use `repo`. The template of a worktree is the name of the directory of its repository.
- A workspace source is available when its service runs, or when the part has `start: true`. A remote source is available when it has no `ready`, or when its `ready` answers.
- If more than one workspace matches, the part is unresolved. Select one with `lo set <workspace> api=workspace:<name>`. `api=remote:staging`, a URL and `api=auto` also work.
- Some templates can share one `external` part. Put it in `_shared/backend.yaml` in the directory of templates, and write `include: [../_shared/backend.yaml]` in each template. A part of the template with the same name replaces the included fields one by one, for example `external: { api: { start: false } }`.
- `create: true` makes the workspace of the first workspace source that finds none, and starts it. Do not set it unless the user wants new workspaces.
- A reference gives the host and the host port of the linked service. `${api.public_url}` gives its public URL.

### Services for one job

One job often needs a few services of more than one template. Put them in the same profile, so that one command makes and starts all of them. A service can be in several profiles.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  backend: ~/code/backend

services:
  booking:
    repo: backend
    profiles: [checkout, returns]
```

- `lo new shop-a --profile checkout --up` makes a workspace of each template that has a service in `checkout`, all in the context `shop-a`, and starts them. A part with a source `context: same` then reaches the workspace of the other template.
- Put only the services in the profile that must run on this machine. What they need comes with them: a service or a resource on its `default` remote if it has one, or on this machine. A service of another template does not come with them. Put it in the profile too.
- To put all the services of a template in a profile, write `profiles: [checkout]` at the top of the template, next to `services`. Its workspace is then the one that `lo new --template` makes: each service runs where the template says, also on its `default` remote.
- `lo profiles checkout` shows all that the profile brings. Run it after you change a profile.

### A public name in a domain that you select

The name of the service is `app.<workspace>.acme.com`. `host` must be in a domain of `domains`. If this machine does not answer the domain, `lo new` and `lo up` refuse with `conflict`. Tell the user. Run again with `--yes` only if the user agrees.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  web: ~/code/web

domains: [acme.com]

services:
  web:
    repo: web
    port: 3000
    expose: true
    host: app.{workspace}.acme.com
```
