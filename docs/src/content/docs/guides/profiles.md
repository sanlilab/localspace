---
title: Start the services of one job with a profile
description: Give one name to the services that a job needs, from one or more templates, and create their workspaces with one command.
---

One piece of work often needs a few services from more than one template. When the templates have hundreds of services, it takes time to select the same few again for each piece of work. A profile gives them one name, for the whole team.

## Put services in a profile

Each service lists the profiles that it is in. A profile can have services from more than one template, and a service can be in more than one profile. localspace finds the profiles in the templates, so there is no separate file to keep up to date.

```yaml title="~/.localspace/templates/backend/localspace.yaml"
services:
  booking:
    repo: backend
    profiles: [checkout, returns]
  payment:
    repo: backend
    profiles: [checkout]
```

```yaml title="~/.localspace/templates/frontend/localspace.yaml"
services:
  storefront:
    repo: frontend
    profiles: [checkout]
```

### Put a whole template in a profile

To put all the services of a template in a profile, write `profiles` at the top of the template:

```yaml title="~/.localspace/templates/frontend/localspace.yaml"
profiles: [checkout]

services:
  storefront:
    repo: frontend
  settings:
    repo: frontend
```

The profile then creates the same workspace as `lo new --template frontend`: it has all the services, and each one runs where the template says. A service that joins the template later is in the profile too.

One profile can have a whole template and a few services of another one. `lo profiles` shows `all` with the number of services:

```text
PROFILE   TEMPLATE  SERVICES
checkout  backend   booking, payment
checkout  frontend  all (2)
```

## Look at the profiles

To list the profiles, run `lo profiles`:

```text
PROFILE   TEMPLATE  SERVICES
checkout  backend   booking, payment
checkout  frontend  storefront
returns   backend   booking
```

In the dashboard, the **Templates** page has the same list. See [Open a profile](/localspace/guides/dashboard/#open-a-profile).

To see everything that a profile brings, run `lo profiles checkout`:

```text
TEMPLATE  NAME        KIND      WHERE           NEEDED BY
backend   booking     service   here            -
backend   payment     service   here            -
backend   customer    service   remote:staging  booking
backend   shop-db     postgres  here            booking, payment
frontend  storefront  service   here            -
```

In this example, `customer` and `shop-db` are not in the profile. They come with it because `booking` and `payment` need them.

## Create and start the workspaces

```sh
lo new shop-a --profile checkout --up
```

`lo new` creates one workspace for each template that has a service in the profile, and gives all of them the context `shop-a`:

| Workspace         | Template   | Services of the profile |
| ----------------- | ---------- | ----------------------- |
| `shop-a-backend`  | `backend`  | `booking`, `payment`    |
| `shop-a-frontend` | `frontend` | `storefront`            |

They are ordinary workspaces, so `lo ls`, `lo logs`, and `lo rm` take their names.

## Stop and start all of them

To stop or start all the workspaces of the profile, use the context:

```sh
lo down --context shop-a
lo up --context shop-a
```

`lo up --context` starts a workspace after the workspaces that its services use. For `storefront` to use `booking` of `shop-a-backend`, the `frontend` template needs an external part with `context: same`, as in [match by development context](/localspace/guides/linked-workspaces/#match-by-development-context). A source with `ref: same` or `ref: main` looks at the branch only, so it can also find the backend of another piece of work.

After you change a template or a secret, restart only the services that it changes, in all the workspaces:

```sh
lo diff --context shop-a
lo restart --context shop-a --changed
```

See [Restart only what changed](/localspace/guides/debug/#restart-only-what-changed).

## Rules

These rules apply to `lo new --profile`:

- A service in the profile runs on your machine, even if its template gives it a remote as `default`. This is the same as for a service that you name with `--service`. If the whole template is in the profile, a service with a `default` stays on that remote. To run it on your machine, add a pair such as `customer=local`.
- The services and resources that it needs come with it, without a question. Each one runs where its template says: on its `default` remote, or on your machine if it has none. A service of another template does not come with it, so put that service in the profile too.
- A pair changes one service or repository, as it does with `--template`. For example, `customer=local` runs `customer` on your machine, and `payment=remote:staging` moves `payment` off it. The pair applies to the workspaces that use that name. If none does, it applies to the templates that have it.
- The external part `api` of `frontend` does not follow a pair that moves `booking` off your machine. It takes its next source. To select another source, add a pair for the part too, such as `api=https://api.qa.acme.com`.
- `--match` selects the branches. The context is still the name that you give, as in `lo new shop-a --profile checkout --match ABC-123`.
- If one of the workspaces cannot be created, or if the context `shop-a` already has a workspace of one of the templates, `lo new` creates none of them. With `--up`, any other workspace of the context starts too.
- If only one template has services in the profile, its workspace gets the name `shop-a`, with nothing added to it.
- A workspace keeps the services that it was created with. If a service joins the profile later, add it with `lo up shop-a-frontend --service settings`. A workspace of a whole template also gets the services that join the template later.

## Related

- [Create a workspace with some of the services](/localspace/guides/branches/#create-a-workspace-with-some-of-the-services) selects the services of one workspace by hand.
- [Connect workspaces of different templates](/localspace/guides/linked-workspaces/) explains how a frontend finds the backend of the same work.
- [Create the workspaces of a profile](/localspace/guides/dashboard/#create-the-workspaces-of-a-profile) shows the same task in the dashboard.
- [`lo profiles`](/localspace/reference/cli/lo-profiles/) and [`lo new`](/localspace/reference/cli/lo-new/) list all the flags.
