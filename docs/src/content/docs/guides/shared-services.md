---
title: Shared services
description: Run one instance of a self-contained service and use it in more than one workspace.
---

Each workspace normally runs its own copy of each service. Some services are heavy or slow to start, and they use nothing that differs between workspaces. For these services, you can run one shared instance, and every workspace that selects it uses that one instance. This guide shows you how to share a service, how to list the instances, and how to remove one.

## When you can share a service

A shared instance serves more than one workspace, so it must not use anything that differs between workspaces. The author of the template decides this, and marks the service in the template:

```yaml title="localspace.yaml"
services:
  customer:
    repo: customer-service
    port: 8080
    shareable: true
    env:
      DATABASE_URL: ${customer-db.url}
```

| Field             | Effect                                                                           |
| ----------------- | -------------------------------------------------------------------------------- |
| `shareable: true` | A workspace can share the service when you select it with `--share`.             |
| `shared: true`    | A workspace shares the service by default. This value implies `shareable: true`. |

`lo new` refuses to share a service in these cases:

- The template does not mark the service `shareable` or `shared`.
- The service has an environment value with a reference such as `${workspace.slug}`, which is different in each workspace.
- The service refers to a service that is not shared.
- The service uses a resource or a volume that another service also uses.

A resource that only the shared service uses belongs to the shared instance. For example, the `customer-db` database above is part of the shared instance of `customer`. The workspaces do not get their own copy of it.

## Share a service

1. Select the service when you create the workspace:

   ```sh
   lo new shop-a --template shopping --share customer
   ```

2. Run `lo up shop-a`. `lo up` also starts the shared instance.
3. Run `lo new shop-b --template shopping --share customer`, then `lo up shop-b`. The `shop-b` workspace uses the same instance as `shop-a`.

The services of the workspace use the shared service through their usual references, for example `${customer.internal_url}`. If the service is exposed, its public URL has the reserved workspace name `shared`, for example `https://customer-main.shared.lo`. The first part of the host name contains the service and the ref.

A template, a service, and a ref identify an instance. The ref is the branch or commit of the source that the service runs. For a service with an image, the image is the ref. Workspaces of one template that use the same service at the same ref use one instance. A workspace with a different ref creates a different instance.

## Run a separate copy of a shared service

If the template marks a service `shared: true`, each new workspace uses the shared instance. To run a separate copy in one workspace, use one of these options:

- Add `--own <service>` to `lo new`.
- Name the service, or its repository, with a ref, for example `lo new shop-c --template shopping customer=feature/x`.

You cannot name the same service in both `--share` and `--own`.

## See and remove the instances

To list the instances, run `lo shared ls`. The table shows each instance as `<service>@<ref>`, with its template, its status, and the workspaces that use it.

```sh
lo shared ls
```

`lo down` stops the shared instances that no other running workspace uses, and `lo rm` does the same. The instance and its data stay on the machine. The next `lo up` of a workspace that uses the instance starts it again.

`lo down --service` and `lo restart --service` stop only the services that you name. They stop a shared instance only when no running service of the workspace still needs it and no other running workspace uses it. A service that `lo restart` starts again counts as running. If you name the shared service itself, `lo down --service` stops its instance unless another running workspace uses it.

To delete an instance, remove the workspaces that use it, then run `lo shared rm <service>@<ref>`.

:::caution
Do not use `lo shared rm --force` on an instance with work that you did not push. `--force` removes the worktrees of the instance, including any uncommitted or unpushed work in them.
:::

`lo shared rm` stops the instance, drops its resources, and removes its worktrees and its logs. It refuses while a workspace uses the instance, and it also refuses if the worktrees of the instance contain unsaved work.

:::note
The data of a shared instance belongs to the instance, not to a workspace. Running `lo rm` on one workspace does not delete this data.
:::

## Related

- [Resources](/localspace/guides/resources/)
- [Templates](/localspace/guides/templates/)
- [`lo new`](/localspace/reference/cli/lo-new/) and [`lo shared`](/localspace/reference/cli/lo-shared/)
