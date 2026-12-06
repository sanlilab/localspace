---
title: Docker engine
description: How the built-in docker engine runs containers, and how to use OrbStack, Docker Desktop, or colima.
---

The Docker engine runs services with `run: container`, and all resources such as Postgres and Redis. Its name in the settings is `docker`. It comes with localspace and is the default engine for containers.

## How it works

- The engine drives the `docker` CLI, so `docker` must be on your `PATH`.
- It uses the Docker context that is active when you create the workspace. The context can point to OrbStack, Docker Desktop, or colima.
- It marks each container with labels, and it stops only containers that have these labels. Your other containers are safe. See [Safety rules](/localspace/concepts/safety/).

## Podman

localspace has no Podman engine, and it is not tested with Podman. The `docker` engine runs the `docker` command and expects it to behave like the Docker CLI, including `docker context show` and the `--context` flag.

## Template example

The template does not name the engine. It only decides that a service runs as a container, and the Docker engine then runs it. A service runs as a container in three cases:

```yaml title="localspace.yaml"
repos:
  orders-api: ~/code/orders-api
  storefront: ~/code/storefront

services:
  # The repository has a Dockerfile, so the service runs as a container.
  orders:
    repo: orders-api
    port: 8080

  # run: container makes the choice explicit. The repository must have a Dockerfile.
  storefront:
    repo: storefront
    run: container
    port: 3000

  # A prebuilt image always runs as a container.
  mail:
    image: axllent/mailpit:latest
    port: 8025

resources:
  # Resources always run as containers.
  orders-db:
    kind: postgres
    version: 16
```

To run a repository that has a Dockerfile as a process, set `run: process`. For the other container fields, such as `volumes` and `publish`, see [container options](/localspace/reference/template/#container-options).

## Use a different Docker context

1. Run `docker context use <context>`. For example, use `orbstack` or `colima`.
2. Run `lo new <workspace> --template <template>`. The new workspace uses that context.

Workspaces that you created before stay on their old context, because their containers live there. Before you run `lo up` for one of them, start the Docker runtime of that context.

## Check the engine

Run `lo doctor`. The `daemon` check of the `docker` engine tells you whether the Docker daemon answers.

## Related

- [Engines](/localspace/guides/engines/)
- [Databases and resources](/localspace/guides/resources/)
