---
title: Template examples
description: Complete templates to copy for a web app with a database, a database that templates share, a monorepo, containers, shared services, remotes, external parts, custom hosts, and branches.
---

This page has complete templates for common systems. Each example is valid, and you can copy it. Change the paths, the names, and the commands to match your code.

For a description of every field, see the [template reference](/localspace/reference/template/). To learn how to write a template, see the [templates guide](/localspace/guides/templates/).

## Use an example

1. Save the YAML as `localspace.yaml` in a directory that has the name of the template, for example `~/.localspace/templates/shopping/localspace.yaml`.
2. Change each path in `repos:` to a git repository on your machine.
3. Run `lo template validate <template>`. The command starts nothing.
4. Create a workspace and start it:

   ```sh
   lo new <workspace> --template <template>
   lo up <workspace>
   ```

The first example is the exception. It is a `.localspace.yaml` file in a repository, and it has no `repos:`.

The tables in the examples show the values that the services get with the default machine settings. A value in angle brackets, such as `<port>`, differs in each workspace.

## One repository with a web service and a database

A small system has one repository. The file `.localspace.yaml` is at the root of the repository, and `lo up` runs it in a git worktree. The workspace takes the name of the branch. This example uses `setup`, `command`, a seed file, and two references.

```yaml title=".localspace.yaml"
services:
  web:
    port: 3000
    expose: true
    setup: pnpm prisma migrate deploy
    command: pnpm exec next dev --port $PORT
    env:
      DATABASE_URL: ${db.url}
      NEXTAUTH_URL: ${web.public_url}

resources:
  db:
    kind: postgres
    seed: db/seed.sql
```

Commit the file and `db/seed.sql` so that each worktree has them. Then start a workspace for a branch:

```sh
git worktree add ../shop-feature-x -b feature/x
cd ../shop-feature-x
lo up
```

The workspace is named `feature-x`. To stop it, run `lo down` in the same worktree. See [run one repository](/localspace/start/one-repository/).

| Variable       | Value in the workspace `feature-x`                        |
| -------------- | --------------------------------------------------------- |
| `PORT`         | The host port of `web`.                                   |
| `DATABASE_URL` | `postgres://postgres@127.0.0.1:<port>/db?sslmode=disable` |
| `NEXTAUTH_URL` | `https://web.feature-x.lo`                                |

## Web, API and worker in three repositories

A larger system has one repository for each part. This template has a web app, an API, and a worker. The API and the worker use the same Postgres database and the same Redis server. The example uses `depends_on`, `${api.internal_url}`, and `${api.public_url}`.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  web: ~/code/web
  api: ~/code/api
  worker: ~/code/worker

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
    depends_on: [db, cache]
    setup: pnpm prisma migrate deploy
    ready: /health
    env:
      DATABASE_URL: ${db.url}
      REDIS_URL: ${cache.url}
      CORS_ORIGIN: ${web.public_url}

  worker:
    repo: worker
    depends_on: [db, cache, api]
    command: pnpm exec tsx src/main.ts
    env:
      DATABASE_URL: ${db.url}
      REDIS_URL: ${cache.url}
      API_URL: ${api.internal_url}

resources:
  db:
    kind: postgres
    version: 16
    seed:
      run: pnpm prisma db seed
      service: api
  cache:
    kind: redis
```

The server code of `web` calls the API with the internal URL. The browser cannot reach an internal URL, so `NEXT_PUBLIC_API_URL` holds the public URL.

`depends_on` sets the start order: `db` and `cache`, then `api`, then `web` and `worker`. The seed command runs in `api` after its `setup`.

```sh
lo new shop-a --template shop
lo up shop-a
```

| Variable              | Value in the workspace `shop-a` |
| --------------------- | ------------------------------- |
| `API_URL` of `web`    | `http://127.0.0.1:<api port>`   |
| `NEXT_PUBLIC_API_URL` | `https://api.shop-a.lo`         |
| `CORS_ORIGIN`         | `https://web.shop-a.lo`         |
| `REDIS_URL`           | `redis://127.0.0.1:<port>/0`    |

## A monorepo with pnpm and Turborepo

All the code is in one repository, and the services are two applications in it. Both services use `repo: shop`, each with its own `dir`, and they run from the same worktree.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  shop: ~/code/shop

services:
  api:
    repo: shop
    dir: apps/api
    port: 4000
    install: false
    setup: cd ../.. && pnpm install --frozen-lockfile && pnpm turbo run build --filter=@shop/db
    command: pnpm exec tsx watch src/main.ts
    ready: /health
    env:
      DATABASE_URL: ${db.url}

  web:
    repo: shop
    dir: apps/web
    port: 3000
    expose: true
    install: false
    depends_on: [api]
    command: pnpm exec next dev --port $PORT
    env:
      API_URL: ${api.internal_url}

resources:
  db:
    kind: postgres
```

A monorepo installs its packages once, at the root. `install: false` removes the install step that localspace finds for the directory of each service. The `setup` of `api` installs at the root and builds the shared package.

`web` has no `setup`. It starts after `api`, so the packages are in place, and only one install runs in the worktree.

```sh
lo new shop-a --template shop-monorepo
lo up shop-a
```

## Containers next to processes

A system can include a service that you do not write, such as a PDF renderer. Run it from an `image`. A service from one of your own repositories can also run as a container if the repository has a Dockerfile.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  api: ~/code/api
  reports: ~/code/reports

services:
  api:
    repo: api
    port: 8080
    expose: true
    depends_on: [gotenberg, reports]
    env:
      PDF_URL: ${gotenberg.internal_url}
      REPORTS_URL: ${reports.internal_url}

  reports:
    repo: reports
    run: container
    port: 9000
    ready: /health
    rebuild_on:
      - Dockerfile
      - go.sum
    env:
      PDF_URL: ${gotenberg.internal_url}

  gotenberg:
    image: gotenberg/gotenberg:8
    port: 3000
    ready: /health
```

`gotenberg` runs from a prebuilt image. It has no `repo`, so you cannot select a branch for it.

`reports` runs as a container that localspace builds from the Dockerfile of the repository. The template has no `build` field.

When you switch the branch of `reports` with `lo set`, the service rebuilds if `Dockerfile` or `go.sum` changed.

`api` runs as a process when its repository has no Dockerfile. The address of `gotenberg` depends on the consumer:

| Consumer               | `PDF_URL`                 |
| ---------------------- | ------------------------- |
| `api`, a process       | `http://127.0.0.1:<port>` |
| `reports`, a container | `http://gotenberg:3000`   |

## A shared service

A heavy service that does not change between workspaces can run once for all of them. The author of the template marks it `shareable`, and each workspace then chooses whether to share the service.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  storefront: ~/code/storefront
  customer-service: ~/code/customer-service

services:
  storefront:
    repo: storefront
    port: 3000
    expose: true
    env:
      CUSTOMER_URL: ${customer.internal_url}

  customer:
    repo: customer-service
    port: 8080
    shareable: true
    env:
      DATABASE_URL: ${customer-db.url}

resources:
  customer-db:
    kind: postgres
```

Only `customer` uses `customer-db`, so the database belongs to the shared instance. Two workspaces then share the service and its data:

```sh
lo new shop-a --template shop-shared --share customer
lo new shop-b --template shop-shared --share customer
lo up shop-a
lo up shop-b
lo shared ls
```

`lo shared ls` shows one instance, `customer@main`, with the workspaces `shop-a` and `shop-b`. In both workspaces, `CUSTOMER_URL` is the address of that instance.

To share the service in every new workspace, write `shared: true` instead of `shareable: true`. To run a separate copy in one workspace, use `--own customer`. See [shared services](/localspace/guides/shared-services/) for the rules.

## A service with a remote

A service can also run somewhere else, such as on staging. The template lists the remote, and each workspace selects where the service runs. This example uses `remotes`, `default`, and `attrs` with a secret.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  booking-service: ~/code/booking-service
  payment-service: ~/code/payment-service

services:
  booking:
    repo: booking-service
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

  payment:
    repo: payment-service
    port: 8081
    depends_on: [booking]
    env:
      BOOKING_URL: ${booking.internal_url}
      BOOKING_API_KEY: ${booking.api_key}
```

The `attrs` of a service set the value that each attribute has on your machine. Each remote must provide the same attribute, so that `payment` works with every choice.

1. Store the secret of the remote. The command reads the value from the standard input:

   ```sh
   printf '%s' '<key>' | lo secret set booking/staging_key
   ```

2. Select where `booking` runs when you create the workspace:

   ```sh
   lo new shop-staging --template shop-remote
   lo new shop-local --template shop-remote booking=local
   lo new shop-qa --template shop-remote booking=https://booking.qa.acme.com \
     --attr booking.api_key='${secret:booking/qa_key}'
   ```

The first workspace uses the default remote `staging`. The second workspace runs `booking` on your machine. The third workspace uses a URL that the template does not list.

| Variable          | `shop-staging`                     | `shop-local`              | `shop-qa`                     |
| ----------------- | ---------------------------------- | ------------------------- | ----------------------------- |
| `BOOKING_URL`     | `https://booking.staging.acme.com` | `http://127.0.0.1:<port>` | `https://booking.qa.acme.com` |
| `BOOKING_API_KEY` | The secret, shown as `********`    | `dev-key`                 | The secret of `--attr`        |

localspace does not start or stop a remote. See [use services that run elsewhere](/localspace/guides/remote-services/).

## A database on a remote

A workspace can read a database on a test server and have no local database. The URL contains a password, so keep it in a secret. A resource with a remote takes `url`, `host`, `port`, and `name` from that URL.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  orders-api: ~/code/orders-api

services:
  orders:
    repo: orders-api
    port: 8080
    expose: true
    env:
      DATABASE_URL: ${orders-db.url}

resources:
  orders-db:
    kind: postgres
    seed: seeds/orders.sql
    remotes:
      staging:
        url: ${secret:orders-db/staging_url}
```

1. Store the URL in the secret store:

   ```sh
   printf '%s' 'postgres://<user>:<password>@db.staging.acme.com:5432/orders' | lo secret set orders-db/staging_url
   ```

2. Create the workspaces:

   ```sh
   lo new orders-local --template orders-remote-db
   lo new orders-staging --template orders-remote-db orders-db=remote:staging
   ```

`orders-local` has a local database that is seeded from `seeds/orders.sql`. In `orders-staging`, `DATABASE_URL` is the URL in the secret, and `lo env` shows `********`. localspace does not seed or reset a remote database.

:::caution
Use a database user that can only read. A service that writes to the remote database changes the staging data.
:::

## External parts

Some parts of a system are not services of the template and have no local copy, for example the sandbox of a payment provider or a search API. These are external parts. List them in the top-level `external:`. A reference reads an external part by its name, in the same way as a service.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  checkout: ~/code/checkout

services:
  checkout:
    repo: checkout
    port: 3000
    expose: true
    env:
      STRIPE_API_URL: ${stripe.url}
      STRIPE_SECRET_KEY: ${stripe.key}
      STRIPE_WEBHOOK_SECRET: ${stripe.webhook_secret}
      SEARCH_URL: ${search.url}
      SEARCH_API_KEY: ${search.api_key}

external:
  stripe:
    url: https://api.stripe.com
    attrs:
      key: ${secret:stripe/test_key}
      webhook_secret: ${secret:stripe/webhook_secret}
  search:
    url: https://search.sandbox.acme.com
    ready: /health
    attrs:
      api_key: ${secret:search/sandbox_key}
```

`url` provides `${stripe.url}`. Each name in `attrs` provides an attribute, such as `${stripe.key}`. A variable that holds a secret shows as `********` in `lo env`.

Each part in this example is one remote, so it has a URL. The name of a part must not be the name of a service or a resource.

```sh
printf '%s' '<key>' | lo secret set stripe/test_key
lo new checkout-a --template checkout
lo up checkout-a
```

See [remotes and external parts](/localspace/guides/remote-services/#remotes-and-external-parts).

## Two templates that are linked

In this example, a backend and a frontend have separate templates. A frontend workspace uses the backend workspace that runs the same branch. If no such workspace exists, it uses the backend on `main`. `start: true` starts a backend workspace that is stopped.

```yaml title="~/.localspace/templates/backend/localspace.yaml"
defaults:
  ref: main

repos:
  backend: ~/code/backend

services:
  api:
    repo: backend
    port: 8080
    expose: true
    attrs:
      api_key: dev-key
    env:
      DATABASE_URL: ${db.url}

resources:
  db:
    kind: postgres
```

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
    service: api
    start: true

services:
  web:
    repo: frontend
    port: 3000
    expose: true
    env:
      API_URL: ${api.internal_url}
      API_KEY: ${api.api_key}
      PUBLIC_API_URL: ${api.public_url}
```

`web` reads `api` in the same way as a service of its own template. `API_URL` is the host and the host port of the backend service. `PUBLIC_API_URL` is the public URL of that service for a browser. `API_KEY` is the value in the `attrs` of `api`.

```sh
lo new backend-main --template backend
lo new backend-x --template backend --match feature-x
lo new frontend-x --template frontend --match feature-x
lo up frontend-x
```

`lo up frontend-x` starts `api` in `backend-x`, then starts `web`. If `backend-x` does not exist, it starts `api` in `backend-main`. See [connect workspaces of different templates](/localspace/guides/linked-workspaces/).

To create both workspaces with one command, put their services in a [profile](/localspace/guides/profiles/).

## One database for several templates

By default, each workspace gets its own copy of each resource. That is safe, because a change in one workspace never reaches another one. Sometimes the services of two templates must read the same data. You can do this in two ways.

### A database on this machine

Give the database a template of its own, and run it as a service from an image:

```yaml title="~/.localspace/templates/databases/localspace.yaml"
services:
  postgres:
    image: postgres:17
    port: 5432
    env:
      POSTGRES_PASSWORD: dev
      POSTGRES_DB: shop
    mounts:
      postgres-data: /var/lib/postgresql/data
    attrs:
      user: postgres
      password: dev
      database: shop

resources:
  postgres-data:
    kind: volume
```

Write the external part once, in a file that both templates include:

```yaml title="~/.localspace/templates/_shared/shop-db.yaml"
external:
  shop-db:
    from:
      - workspace: { template: databases, context: shared }
    service: postgres
    start: true
```

```yaml title="~/.localspace/templates/shopping/localspace.yaml"
include: [../_shared/shop-db.yaml]

defaults:
  ref: main

repos:
  orders: ~/code/orders

services:
  orders:
    repo: orders
    port: 8080
    env:
      DATABASE_URL: postgres://${shop-db.user}:${shop-db.password}@${shop-db.host}:${shop-db.port}/${shop-db.database}
```

```yaml title="~/.localspace/templates/backend/localspace.yaml"
include: [../_shared/shop-db.yaml]

defaults:
  ref: main

repos:
  booking: ~/code/booking

services:
  booking:
    repo: booking
    port: 8080
    env:
      DATABASE_URL: postgres://${shop-db.user}:${shop-db.password}@${shop-db.host}:${shop-db.port}/${shop-db.database}
```

```sh
lo new databases --template databases --context shared
lo new shop-a --template shopping
lo new api-a --template backend
lo up shop-a
lo up api-a
```

`orders` and `booking` get the same `DATABASE_URL`. `lo up` starts `postgres` in the workspace `databases` when it does not run. The part finds that workspace by its [context](/localspace/guides/linked-workspaces/#match-by-development-context), so you create it once and every later workspace uses it.

`postgres` is a service here, not a resource, because an external part reaches only a service. A `seed` and the commands for `postgres` resources do not work for it. Its data stays in the volume `postgres-data`.

### A database on a remote

If the database runs on staging, list it as a resource with the same remote in both templates:

```yaml title="localspace.yaml"
resources:
  customer-db:
    kind: postgres
    default: staging
    remotes:
      staging:
        url: ${secret:customer-db/staging_url}
```

Each workspace of both templates then uses that database. See [a database on a remote](#a-database-on-a-remote).

:::caution
In both ways, all the workspaces read and write the same data. A migration in one workspace changes the tables for all of them.
:::

A server is not a database. With [`database` isolation](/localspace/guides/resources/#select-the-isolation), the workspaces share one server, but each has a database of its own.

## Custom host names

A service can have a public URL in a domain that you choose. Some systems need this, for example for a cookie or an OAuth redirect. List the domain in `domains:` and give the service a `host`.

```yaml title="localspace.yaml"
domains: [dev.acme.com]

defaults:
  ref: main

repos:
  api: ~/code/api
  front: ~/code/front

services:
  api:
    repo: api
    port: 8000
    expose: true
    host: api.{workspace}.dev.acme.com
    env:
      CORS_ORIGIN: ${front.public_url}
      COOKIE_DOMAIN: .${workspace.slug}.dev.acme.com

  front:
    repo: front
    port: 3000
    expose: true
    host: front.{workspace}.dev.acme.com
    env:
      API_URL: ${api.public_url}
```

`{workspace}` gives each workspace its own name, so workspaces can run at the same time.

A template cannot change the name resolution of your machine by itself. Approve the domain once:

```sh
lo proxy dns add dev.acme.com
lo proxy dns setup
```

Alternatively, add `--yes` to `lo new`. Then create the workspace:

```sh
lo new shop-a --template shop-domain
lo up shop-a
```

| Variable        | Value in the workspace `shop-a`     |
| --------------- | ----------------------------------- |
| `API_URL`       | `https://api.shop-a.dev.acme.com`   |
| `CORS_ORIGIN`   | `https://front.shop-a.dev.acme.com` |
| `COOKIE_DOMAIN` | `.shop-a.dev.acme.com`              |

The names work only on your machine. See [a name in a domain that you select](/localspace/guides/public-urls/#a-name-in-a-domain-that-you-select).

## Repositories on different branches

The repositories of a system do not always use the same default branch. Give each such repository a `ref`. The other repositories use `defaults.ref`.

```yaml title="localspace.yaml"
defaults:
  ref: main

repos:
  api: ~/code/api
  web:
    path: ~/code/web
    ref: develop
  admin:
    path: ~/code/admin
    ref: release/next

services:
  api:
    repo: api
    port: 8080
    expose: true
  web:
    repo: web
    port: 3000
    expose: true
    env:
      API_URL: ${api.public_url}
  admin:
    repo: admin
    port: 3100
    expose: true
    env:
      API_URL: ${api.public_url}
```

A new workspace runs `api` from `main`, `web` from `develop`, and `admin` from `release/next`. To put the repositories that have a branch for one ticket on that branch, use `--match`:

```sh
lo template branches shop-refs --match feature-x
lo new shop-b --template shop-refs --match feature-x
lo new shop-c --template shop-refs web=feature/other
```

In each repository, `--match feature-x` selects the one branch that has the word `feature-x` as a complete part of its name, such as `feature-x` or `fix/feature-x`. A repository with no such branch keeps its default ref. If a repository has more than one such branch, `lo new` fails and lists them.

A pair, such as `web=feature/other`, selects a branch for one repository. See [select branches](/localspace/guides/branches/).

## Related

- [Write a template](/localspace/guides/templates/) shows how to build a template step by step.
- [Template reference](/localspace/reference/template/) describes each field.
- [References](/localspace/reference/references/) describes each `${...}` form.
- [Use services that run elsewhere](/localspace/guides/remote-services/) explains how remotes and external parts work.
- [Connect workspaces of different templates](/localspace/guides/linked-workspaces/) explains how an external part reaches a service of another workspace.
