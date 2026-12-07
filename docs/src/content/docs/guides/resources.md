---
title: Use resources
description: Add databases, caches, object storage, and volumes to a template, seed them, and reset them in a workspace.
---

A resource is a stateful dependency of a system, such as a database. Each workspace has its own copy of each resource, so the data of one workspace never changes the data of another. This guide shows you how to add a resource, seed it, and reset it.

## Add a resource to a template

1. Add the resource to `resources:` in the template. Give it a `kind`.

   ```yaml title="localspace.yaml"
   resources:
     orders-db:
       kind: postgres
       version: 16
     cache:
       kind: redis
   ```

2. Refer to the resource in the `env` of each service that uses it:

   ```yaml title="localspace.yaml"
   services:
     orders:
       repo: orders-api
       port: 8080
       env:
         DATABASE_URL: ${orders-db.url}
         REDIS_URL: ${cache.url}
   ```

3. Run `lo template validate <template>`. The command reports unknown kinds and unknown attributes.

Before `lo up` starts the services, it starts each resource and waits until the resource answers.

### Kinds

| Kind       | Description                                                           | Default version     |
| ---------- | --------------------------------------------------------------------- | ------------------- |
| `postgres` | A PostgreSQL server.                                                  | 16                  |
| `redis`    | A Redis server.                                                       | 7                   |
| `mongo`    | A MongoDB server.                                                     | 8                   |
| `s3`       | S3-compatible object storage from SeaweedFS.                          | The image is fixed. |
| `volume`   | A named volume of the container engine, for the files of a container. | None                |

`version` is the major version of the server. If you do not set `version`, the kind uses its default.

A plugin can add more kinds. If you write an unknown kind, `lo template validate` lists the installed kinds.

A `postgres` resource can have `readonly_role: true`. The resource then has a role that can only read, and the `readonly_url` attribute gives its address.

### An image with extensions

Some applications use a database extension that the official image does not have, such as `pgvector`. To use another image, set `image`:

```yaml
resources:
  db:
    kind: postgres
    version: 16
    image: pgvector/pgvector:pg16
```

The image must work the same way as the official image of the kind, with the same variables and the same data directory. localspace still creates the database, loads the seed, and creates the read-only role.

A resource with an `image` always runs in its own instance, because a shared server runs the official image. localspace refuses `--isolation db=database` for it.

### References to a resource

A reference has the form `${resource.attribute}`. localspace gives each service that uses the resource an address that works for it, so a container and a host process get different addresses.

| Kind       | Attributes                                                            |
| ---------- | --------------------------------------------------------------------- |
| `postgres` | `url`, `readonly_url`, `host`, `port`, `name`                         |
| `redis`    | `url`                                                                 |
| `mongo`    | `url`, `host`, `port`, `name`                                         |
| `s3`       | `url`, `host`, `port`, `bucket`, `region`, `access_key`, `secret_key` |
| `volume`   | `name`                                                                |

`readonly_url` is available only with `readonly_role: true`. For all the forms of a reference, see the [references reference](/localspace/reference/references/).

### Volumes

A volume belongs to one workspace. A service that runs as a container mounts it with `mounts:`, and a service with `mounts:` must have a `Dockerfile`. In `mounts:`, the key is the name of the resource and the value is an absolute path in the container.

```yaml title="localspace.yaml"
services:
  uploads:
    repo: uploads-api
    mounts:
      files: /var/files

resources:
  files:
    kind: volume
```

A process cannot mount a volume, because it uses the files of the host.

## Select the isolation

The isolation decides how a workspace keeps its resource apart from the resources of other workspaces. It has two values:

- `instance`: the workspace has its own server in a container. This is the default.
- `database`: the workspace has its own database on one server that many workspaces share. This uses less memory.

With `database` isolation, each kind keeps the workspaces apart in its own way:

| Kind       | The workspace gets this on the server      |
| ---------- | ------------------------------------------ |
| `postgres` | A database, cloned from a seeded database. |
| `redis`    | One of the numbered databases 1 to 15.     |
| `mongo`    | A database.                                |
| `s3`       | A bucket.                                  |

A `volume` is always an `instance`.

To select the default isolation of a kind, set it in the machine settings:

```yaml title="~/.localspace/config.yaml"
resources:
  postgres:
    isolation: database
```

To select the isolation of one resource, pass `--isolation` when you create the workspace:

```sh
lo new shop-a --template shop --isolation orders-db=database
```

The isolation is fixed when `lo new` creates the workspace. If you change the machine setting later, existing workspaces keep their isolation.

### Shared servers

With `database` isolation, localspace runs one shared server for each kind and major version. The server has a name such as `postgres-16`. It starts when a workspace needs it, and localspace does not stop it when you stop the workspaces.

To use a server that you run yourself, set `server` in the machine settings. The value is a URL:

```yaml title="~/.localspace/config.yaml"
resources:
  postgres:
    isolation: database
    server: postgres://postgres@127.0.0.1:5432
```

localspace then creates the databases on that server. For a `postgres` server, the major version of the server must match the `version` of the resource.

If you set `server`, localspace loads seeds with the `psql` of your machine. `lo doctor` reports a missing `psql`.

## Seed a resource

A seed puts the first data into a resource. localspace loads it once, when it creates the resource. Set `seed` on the resource in one of these forms:

```yaml title="localspace.yaml"
resources:
  orders-db:
    kind: postgres
    seed: seeds/orders.sql.gz
  booking-db:
    kind: postgres
    seed:
      run: php artisan migrate --seed --force
      service: booking
```

A seed has three fields:

| Field     | Use                                                                                                                                                      |
| --------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `file`    | A file that the resource loads. The path is relative to the template directory, or starts with `~/`. If the value of `seed` is a string, it is a `file`. |
| `run`     | A command that runs in a service.                                                                                                                        |
| `service` | The service in which `run` runs. Required when you set `run`.                                                                                            |

You can set `file` and `run` together. The file loads first.

### Seed from a file

| Kind                   | File                                                                   |
| ---------------------- | ---------------------------------------------------------------------- |
| `postgres`             | A `.sql` or `.sql.gz` dump.                                            |
| `volume`               | A `.tar.gz` or `.tgz` archive. localspace extracts it into the volume. |
| `redis`, `mongo`, `s3` | No file. Seed these kinds with a command.                              |

`lo template validate` reports a file that does not exist or that has the wrong form.

How a `postgres` dump loads depends on the isolation:

- With `instance` isolation, the container loads the dump the first time it starts.
- With `database` isolation, localspace loads the dump into a seed database once for each version of the file, then clones that database for each workspace. When the file changes, localspace creates a new seed database.

### Seed with a command

Use a command when the application has a seeder, such as `php artisan db:seed`, `bin/rails db:seed`, or `npx prisma db seed`. The command runs in the directory of the `service`, or in its container, with the environment of the service.

These rules apply to a seed command:

- The command runs after the `setup` of the service, so the dependencies are installed. It runs before the service starts, so the service never sees an empty database.
- The service must refer to the resource in its `env` or in its `mounts`. Without that reference, the command cannot reach the resource, and the template is not valid.
- localspace records that the command filled the resource, and does not run the command again at the next start.
- If the command fails, the service fails. The command runs again at the next `lo up`.

## Reset a resource

To delete the data of a resource and load the seed again, run `lo db reset`. Use it when your migrations must start from a clean database, for example after `lo set` warns you about migrations.

1. Run the command:

   ```sh
   lo db reset shop-a orders-db
   ```

2. When the command asks for confirmation, answer `y`. To skip the question, add `--yes`.

:::caution
Before you run `lo db reset`, export any data that you want to keep. The command deletes all the data of the resource in that workspace.
:::

What the reset does depends on the isolation:

- For an `instance`, localspace removes the container and the data volumes, then starts the resource again from its seed.
- For a `database`, localspace drops the database and clones it again.

If the seed has a command, localspace runs it again when the code of the workspace is checked out on disk. If it is not, the first `lo up` runs the command.

## Save and restore the data

A snapshot saves the data of the resources of a workspace under a name. Take one before a migration that you might want to undo, and restore it if the migration fails.

1. Take the snapshot. The resources must be running:

   ```sh
   lo snapshot shop-a before-migration
   ```

   If you give no name, localspace uses the time, for example `20261205-153012`.

2. Change the data. For example, run the migration.

3. Restore the data:

   ```sh
   lo restore shop-a before-migration
   ```

   When the command asks for confirmation, answer `y`. To skip the question, add `--yes`.

These commands manage snapshots:

- `lo snapshot ls` lists the snapshots of a workspace, or of all workspaces.
- `lo snapshot rm <workspace> <name>` deletes one snapshot.

To save or restore only some resources, add `--resource` to `lo snapshot`, or give the resource names after `lo restore <workspace> <name>`.

### Contents of a snapshot

localspace keeps snapshots in the `snapshots` directory of its home, with one directory for each workspace. A manifest lists the resources, their kinds, their versions, the time, and the size.

| Kind       | Data that localspace saves                                                                                                                                                                  |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `postgres` | The SQL that `pg_dump` writes. The database must be running. With `database` isolation on your own server, the host must have `pg_dump` and `psql` of the same major version as the server. |
| `mongo`    | The collections of the database with their options, documents, and indexes.                                                                                                                 |
| `redis`    | The keys of the database with their values and expiry times.                                                                                                                                |
| `s3`       | The objects of the bucket with their content types.                                                                                                                                         |
| `volume`   | The files of the volume, in an archive that a small container creates. The container engine must be Docker.                                                                                 |

A snapshot works with both `instance` and `database` isolation, and you can restore a snapshot taken with one isolation into the other.

If a resource has a kind that cannot be saved, the snapshot lists it as skipped, with the reason. A resource that runs elsewhere, or that belongs to a shared instance, is skipped too.

### Restore

A restore replaces the data of the resources, and the data that they hold now is lost. The services that use the resources stop first and start again when the data is back. If the restore fails, the services stay stopped. To start them, run `lo up`.

A failed load is handled differently for each kind:

- A `postgres` restore loads the snapshot into a new database first. If the load fails, the previous database stays.
- The other kinds empty the resource, then load the snapshot. If the load fails, run `lo restore` again. The snapshot itself does not change.

`lo rm` deletes the snapshots of the workspace together with the rest of its data. To keep a snapshot, copy its directory before you run `lo rm`.

You can also use the buttons on the **Resources** tab of a workspace in the dashboard, or the `snapshot` and `db_reset` tools of a coding agent. In the dashboard, **Take snapshot** shows a table of the resources, with all of them selected. Clear the resources that you do not want to save. A shared resource and a resource that runs elsewhere hold no data of the workspace, so you cannot select them. When you give `db_reset` a `snapshot`, it restores the resource from that snapshot.

## Show the size of the data

To see how much data each resource of a workspace holds in its volumes, run `lo db size`:

```sh
lo db size shop-a
```

The command shows only resources with `instance` isolation. If the container engine cannot measure the volumes of a resource, the command shows nothing for that resource.

## Related

- [Write a template](/localspace/guides/templates/) shows where `resources:` goes.
- [Share services](/localspace/guides/shared-services/) explains how workspaces share a service.
- [`lo db reset`](/localspace/reference/cli/lo-db-reset/) and [`lo db size`](/localspace/reference/cli/lo-db-size/) list all the flags.
- [`lo snapshot`](/localspace/reference/cli/lo-snapshot/) and [`lo restore`](/localspace/reference/cli/lo-restore/) list all the flags.
- [Machine settings](/localspace/reference/config/) describes the `resources:` setting.
