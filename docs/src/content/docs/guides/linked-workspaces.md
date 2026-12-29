---
title: Connect workspaces of different templates
description: Let a service in one workspace use a service from a workspace of another template, and select the right workspace by branch.
---

Large systems often keep their parts in separate templates, for example one template for the backend and one for the frontend. A frontend workspace then needs the backend workspace that runs the same branch. If no such workspace exists, it needs a default one.

An external part solves this. An external part is something that the services of a workspace use, but that lives outside the workspace. In this guide, the frontend template has an external part named `api`. The part lists the places that `api` can come from, in order. Each place is called a source. localspace uses the first source that is available, starts its service if needed, and gives the address to the frontend. For the fields, see the [template reference](/localspace/reference/template/#external-parts).

## The scenario

Three workspaces run on one machine:

| Workspace   | Template   | Branch         |
| ----------- | ---------- | -------------- |
| workspace-1 | `backend`  | `main`         |
| workspace-2 | `backend`  | `feature-1234` |
| workspace-3 | `frontend` | `feature-1234` |

The `web` service of `workspace-3` must reach the `api` service of `workspace-2`. If no backend runs on `feature-1234`, `web` must reach `workspace-1`. If no backend runs on `main`, `web` must reach staging.

## Write the external part

The `backend` template has the `api` service. It has no external parts.

```yaml title="~/.localspace/templates/backend/localspace.yaml"
defaults:
  ref: main

repos:
  backend: ~/code/backend

services:
  api:
    repo: backend
    port: 8080
    command: npm run dev -- --port $PORT
```

The `frontend` template lists `api` under `external`. The `web` service reads it the same way that it reads a service of its own template.

```yaml title="~/.localspace/templates/frontend/localspace.yaml"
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
    command: npm run dev -- --port $PORT
    env:
      API_URL: ${api.internal_url}
```

localspace tries the sources in `from` in order:

1. A workspace of the `backend` template that runs `api` on the branch of the frontend workspace. `ref: same` means that branch.
2. A workspace of the `backend` template that runs `api` on `main`.
3. The staging deployment, if its `/health` path answers.

`start: true` lets `lo up` start a workspace that is stopped. Without it, a workspace source is available only while its service runs.

A workspace source finds a workspace by its template and its ref, not by its name. The names `workspace-1` and `workspace-2` do not appear in the template.

:::note
If more than one workspace matches a source, the part is unresolved, and the message names the workspaces. To select one of them, use a pin, as shown in [pin a workspace](#pin-a-workspace).

A service that already runs keeps its backend, and `lo up` shows a warning. If you restart it before you select a workspace, it does not start.
:::

## Start the frontend

1. Create the three workspaces. `--match` selects the `feature-1234` branch in each repository that has it.

   ```sh
   lo new workspace-1 --template backend
   lo new workspace-2 --template backend --match feature-1234
   lo new workspace-3 --template frontend --match feature-1234
   ```

   `lo new` shows the source that the part resolves to. The backend is not running, so the part is `stopped`:

   ```text
   workspace-3        frontend         created
     source frontend  feature-1234     match    local
     service web      process          stopped
     external api     workspace-2/api  stopped
   ```

2. Start the frontend.

   ```sh
   lo up workspace-3
   ```

   `web` reads the `api` part, so `lo up` first starts `api` in `workspace-2` and waits until it is ready. Then it starts `web`. A service that lists the part in `depends_on` gets the same behavior.

   ```text
   workspace-3        frontend         up
     source frontend  feature-1234     match    ~/.localspace/worktrees/workspace-3/frontend
     service web      process          running  127.0.0.1:20000
     external api     workspace-2/api  running  http://127.0.0.1:20001
   ```

3. Read the environment of `web`.

   ```sh
   lo env workspace-3 web
   ```

   ```text
   API_URL=http://127.0.0.1:20001
   LOCALSPACE_SERVICE=web
   LOCALSPACE_WORKSPACE=workspace-3
   PORT=20000
   ```

A service reaches a linked service through the host: `127.0.0.1` and the host port. A service that runs in a container gets the host alias of its container engine in place of `127.0.0.1`. The reference is the same in both cases. See [linked parts](/localspace/reference/references/#linked-parts).

The `external` row of the output shows the workspace and service that the part resolves to, the status of that service, and its address. A pin adds `(set to ...)`. `lo graph` draws the link with the name of the workspace: `api workspace-2/api http://127.0.0.1:20001 (running)`.

## Fall back to a different workspace

If `workspace-2` does not exist, the first source finds nothing, and the second source resolves to `workspace-1`.

```sh
lo up workspace-3
```

```text
workspace-3        frontend         up
  source frontend  feature-1234     match    ~/.localspace/worktrees/workspace-3/frontend
  service web      process          running  127.0.0.1:20000
  external api     workspace-1/api  running  http://127.0.0.1:20002
```

If no source is available, the part is `unresolved`, and the services that read it do not start. A service that already runs keeps running with its earlier values. The message gives the reason for each source:

```text
external api     -  unresolved  (no source of api is available: no workspace of backend on feature-1234 runs api; no workspace of backend on main runs api; remote:staging does not answer)
```

## Restart after a change

A service reads the address of a part when it starts, and localspace records the source that each part resolved to at that moment. If a part later resolves to a different source, the service shows the field `external.api` as a reason to restart.

For example, create `workspace-2` and start it while `web` runs with `workspace-1`:

```sh
lo new workspace-2 --template backend --match feature-1234
lo up workspace-2
lo up workspace-3
```

```text
workspace-3        frontend         up
  source frontend  feature-1234     match    ~/.localspace/worktrees/workspace-3/frontend
  service web      process          running  127.0.0.1:20000 (restart for env.API_URL, external.api)
  external api     workspace-2/api  running  http://127.0.0.1:20001
```

`web` still uses `workspace-1`. To switch it to `workspace-2`, restart it:

```sh
lo restart workspace-3 --service web
```

`lo ls --json` has the same information:

- The service has `changes`, a list of the fields whose value is different now, such as `external.api`. To see the values, run `lo diff workspace-3`. See [compare a service with its template](/localspace/guides/debug/#compare-a-service-with-its-template).
- The linked service has `users`, a list of the services of other workspaces that reach it.

## Make the missing workspace

A part can create the workspace that it does not find. Add `create: true`, and keep only the source that must have the same branch:

```yaml title="~/.localspace/templates/frontend/localspace.yaml"
external:
  api:
    from:
      - workspace: { template: backend, ref: same }
    service: api
    create: true
```

When no backend workspace exists on the branch of the frontend, `lo up` creates one from the `backend` template, starts it, and then starts `web`. The new workspace gets the name of the branch, or `<template>--<branch>` if a workspace already has that name.

```text
external api     -  unresolved  (no workspace of backend runs api on feature-1234 yet; lo up makes one)
```

This message shows the state before `lo up`. After `lo up`, the row shows the new workspace: `external api feature-1234/api running http://127.0.0.1:20003`.

With `create: true`, the first workspace source that finds no workspace creates one, and localspace does not try the sources after it. Put the source that must create the workspace first, or use `create` with a single workspace source.

`create` is off by default, because a workspace has worktrees and data.

## Pin a workspace

The order of `from` is the default. To select a source for one workspace, use `lo set`.

```sh
lo set workspace-3 api=workspace:workspace-1
```

```text
workspace-3        frontend         up
  source frontend  feature-1234     match    ~/.localspace/worktrees/workspace-3/frontend
  service web      process          running  127.0.0.1:20000
  external api     workspace-1/api  running  http://127.0.0.1:20002 (set to workspace:workspace-1)
```

A part accepts these choices:

| Choice                        | Meaning                                                 |
| ----------------------------- | ------------------------------------------------------- |
| `api=workspace:workspace-1`   | The `api` of that workspace. This choice is a pin.      |
| `api=remote:staging`          | The remote source with the `name` `staging`.            |
| `api=https://api.qa.acme.com` | A URL that you enter. The template does not list it.    |
| `api=auto`                    | The order of `from` again. This choice removes the pin. |

The same choices work in `lo new`, in the MCP tools, and in worktree mode. In the dashboard, open the page of the external part in the workspace and use **Change source**. The button does not appear for a part that has only one URL.

`lo set` restarts the services that read the part. To give an attribute to a URL, add `--attr`:

```sh
lo set workspace-3 api=https://api.qa.acme.com --attr api.api_key=qa-key
```

`--attr` refuses the names that localspace provides itself, such as `url`, `host`, and `port`. To change those, set `api=<url>` instead.

## Stop a workspace that others use

`lo down` and `lo rm` refuse to stop a workspace while a running service of another workspace uses it:

```sh
lo down workspace-2
```

```text
lo: workspace-2 is in use: workspace-3/web reads api from api; stop those first, or use --force
```

Stop the workspaces that use it first, then stop the backend:

```sh
lo down workspace-3
lo down workspace-2
```

`lo down --force` stops the backend while another workspace still uses it, and that workspace then loses its backend. `lo rm` refuses in the same way. Its `--force` also deletes work that you did not save, so stop the workspaces that use the backend first.

:::caution
Do not use `--force` while a service of another workspace uses the backend. That service fails when its backend stops. A coding agent must get your agreement before it uses `--force`.
:::

## Match by development context

Related repositories often use different branch names. The frontend can be on `feature/ABC-123-ui` while the backend is on `ABC-123-api`. `ref: same` does not pair them, because the two names differ. A development context does: it is a name that you give to the workspaces that belong to one piece of work.

Give the same context to the frontend and to the backend:

```sh
lo new back-abc --template backend --context ABC-123 api=ABC-123-api
lo new front-abc --template frontend --context ABC-123 web=feature/ABC-123-ui
```

`--match ABC-123` also sets the context to the word `ABC-123`. If you pass both, `--context` wins. To change the context, run `lo set front-abc --context ABC-124`. An empty name clears it. `lo ls`, the MCP tool `workspaces`, and the dashboard show the context.

A source with `context: same` finds the workspace of the other template that has the same context as the workspace that uses the part. It does not look at the branch.

```yaml title="~/.localspace/templates/frontend/localspace.yaml"
external:
  api:
    from:
      - workspace: { template: backend, context: same }
      - { name: preprod, url: "https://api.preprod.acme.com", ready: /health }
    service: api
```

A context also finds a workspace that has no repository. For example, a template can hold only the databases that one piece of work shares. Give its workspace the context with `--context ABC-123`, and a source that has `context: same` reaches it.

### Use the local backend when it runs, and preprod when it does not

The part above does not set `start`, and `start` is `false` by default, so `lo up` does not start the backend workspace. These rules apply:

1. If the backend workspace of the context runs `api`, the frontend uses it.
2. If that workspace is stopped, the source is not available. The frontend uses the next source, which is preprod. Nothing starts.
3. If no workspace has the context, the frontend also uses preprod.

A running service keeps the address that it started with. After you start the backend, restart the frontend service so that it uses the backend: `lo restart front-abc --service web`.

### Take the context from a branch

In worktree mode, `lo up` creates the workspace from the branch of the worktree. To take the context from the branch name, set the machine setting `context_pattern`. With `context_pattern: '[A-Z]+-\d+'`, the branches `feature/ABC-123-ui` and `ABC-123-api` both give the context `ABC-123`. See [context pattern](/localspace/reference/config/#context-pattern).

## Open several workspaces with a profile

A profile creates and starts linked workspaces with one command, such as `lo new shop-a --profile checkout --up`. Each workspace gets only the services that the work needs. See [Start the services of one job with a profile](/localspace/guides/profiles/).

## Share a part between templates

Several templates can use the same backend. Write its `external` part once in a shared file, and include the file:

```yaml title="~/.localspace/templates/_shared/backend.yaml"
external:
  api:
    from:
      - workspace: { template: backend, context: same }
      - { name: preprod, url: "https://api.preprod.acme.com" }
    service: api
```

```yaml title="~/.localspace/templates/frontend/localspace.yaml"
include: [../_shared/backend.yaml]

external:
  api: { start: true }
```

The frontend gets the two sources of the shared file, and its own `api` entry replaces only the `start` field. Another template that includes the file does not get `start: true`. localspace does not read the `_shared` directory as a template, because its name starts with `_`. See [include shared parts](/localspace/reference/template/#include-shared-parts).

If the shared file has a problem, the message shows the path of that file and the line of the problem, not the path of the template.

## Use worktree mode

In worktree mode, each repository has a `.localspace.yaml` file, and the name of the template is the name of the repository directory. In this example, the repositories are `shop-api` and `shop-web`.

```yaml title="shop-api/.localspace.yaml"
services:
  api:
    port: 8080
    command: npm run dev -- --port $PORT
```

```yaml title="shop-web/.localspace.yaml"
external:
  api:
    from:
      - workspace: { template: shop-api, ref: same }
      - workspace: { template: shop-api, ref: main }
    service: api
    start: true

services:
  web:
    port: 3000
    command: npm run dev -- --port $PORT
    env:
      API_URL: ${api.internal_url}
```

In worktree mode, `ref: same` is the branch of the worktree. Do not use `repo`.

Run `lo up` in a worktree of each repository, on the same branch. A workspace gets the name of its branch. The second repository on the same branch gets the name `<repo>--<branch>`.

```sh
cd ~/code/shop-api-feature && lo up
cd ~/code/shop-web-feature && lo up
```

```text
feature-1234       shop-api      up
  source shop-api  feature-1234  explicit  ~/code/shop-api-feature
  service api      process       running   127.0.0.1:20002
```

```text
shop-web--feature-1234  shop-web          up
  source shop-web       feature-1234      explicit  ~/code/shop-web-feature
  service web           process           running   127.0.0.1:20003
  external api          feature-1234/api  running   http://127.0.0.1:20002
```

The match uses the template and the ref, not the names. The workspace `feature-1234` runs `api` of `shop-api` on the branch `feature-1234`, so the part resolves to it.

## Related

- [Template reference](/localspace/reference/template/#external-parts) lists the fields of `external`.
- [References](/localspace/reference/references/#linked-parts) explains the values of a reference to a linked part.
- [Use services that run elsewhere](/localspace/guides/remote-services/) explains how remotes work.
- [Config reference](/localspace/reference/config/#context-pattern) describes the `context_pattern` setting.
- [Select branches](/localspace/guides/branches/) explains how `--match` and the pairs work.
