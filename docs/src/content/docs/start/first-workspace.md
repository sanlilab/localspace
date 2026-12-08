---
title: Run your first workspace
description: Write a template for a shop with two repositories, then start, inspect, stop, and remove a workspace.
---

In this tutorial, you write a template for a small shop. The shop has a storefront and an orders API, which live in two repositories. The orders API uses a Postgres database and a Redis server. You then run two workspaces of the shop at the same time.

## Before you start

Prepare these things first:

- [Install localspace](/localspace/start/install/) and run `lo setup`.
- Start Docker. The database, the Redis server, and the proxy run in containers.
- Have two git repositories on your machine, each with a `main` branch. This tutorial uses `~/code/storefront` and `~/code/orders-api`. The storefront listens on port 3000. The orders API listens on port 8080 and uses Prisma.

If your repositories are in other directories or use other ports, change the template in step 1 to match.

## Steps

1. Write the template.

   A template is a directory with a `localspace.yaml` file. localspace reads templates from `~/.localspace/templates/`. Create the directory, then create the file with this content:

   ```sh
   mkdir -p ~/.localspace/templates/shop
   ```

   ```yaml title="~/.localspace/templates/shop/localspace.yaml"
   defaults:
     ref: main # the branch of a service when you select no other branch

   repos:
     storefront: ~/code/storefront
     orders-api: ~/code/orders-api

   services:
     storefront:
       repo: storefront
       port: 3000 # the port that the service listens on, which it gets as $PORT
       expose: true # the browser reaches the service through a public URL
       env:
         ORDERS_URL: ${orders.public_url}

     orders:
       repo: orders-api
       port: 8080
       expose: true
       setup: pnpm prisma migrate deploy # runs before each start
       env:
         DATABASE_URL: ${orders-db.url}
         REDIS_URL: ${cache.url}

   resources:
     orders-db:
       kind: postgres
       version: 16
     cache:
       kind: redis
   ```

   The `repos` field gives the path of each repository. Each service names its repository, the port that it listens on, and its environment variables. A value such as `${orders-db.url}` is a reference, and localspace gives it a different value in each workspace.

2. Check the template.

   ```sh
   lo template validate shop
   ```

   The command checks the fields, the values, and the references. If it finds a problem, it shows the problem with its line in the file. The command does not start anything.

3. Create the first workspace.

   ```sh
   lo new shop-a --template shop
   ```

   `lo new` saves the workspace `shop-a`. Each service uses the `main` branch, which is the default of the template. Nothing is running yet.

4. Start the workspace.

   ```sh
   lo up shop-a
   ```

   You see the progress in the terminal while `lo up` does this work:
   - It creates a git worktree for each repository.
   - It gives each service a free host port.
   - It starts the database and the Redis server.
   - It builds the environment of each service.
   - It starts the services and waits until each one is ready.

   :::note
   If your machine has less free memory or disk than the workspace used before, `lo up` names the resource that is short and asks whether to start anyway. To skip the question, run `lo up shop-a --yes`.
   :::

5. List the workspaces.

   ```sh
   lo ls
   ```

   The output has one line for each workspace. The line shows the template, the status, and the number of running services.

6. Open the storefront.

   ```sh
   lo open shop-a storefront
   ```

   Your browser opens the public URL of the storefront, which looks like `https://storefront.shop-a.lo`. The storefront receives the URL of the orders API of the same workspace in `ORDERS_URL`.

7. Read the logs.

   ```sh
   lo logs shop-a
   ```

   The command prints the last lines of each service and each resource. To read only one service, add its name. To follow new lines, add `-f`.

8. Start a second workspace on a feature branch.

   ```sh
   lo new shop-b --template shop storefront=feature/new-checkout
   lo up shop-b
   ```

   The storefront of `shop-b` runs from the `feature/new-checkout` branch, and its orders API runs from `main`. Both workspaces now run at the same time. They have different ports, databases, and URLs, so they do not collide. To see both workspaces, run `lo ls` again.

9. Stop the workspaces.

   ```sh
   lo down shop-a
   lo down shop-b
   ```

   `lo down` stops the services and the resources. It keeps the worktrees, the data, and the ports. To start a workspace again, run `lo up` with its name, for example `lo up shop-a`.

   To stop everything that localspace runs at once, run `lo stop`. It stops every running workspace, the dashboard, the supervisor, the proxy, and the DNS server. It removes nothing, so `lo up` and `lo ui` start them again.

10. Remove the workspaces.

    ```sh
    lo rm shop-a
    lo rm shop-b
    ```

    `lo rm` stops the workspace, deletes its resources, and removes the worktrees that localspace created. After that, localspace no longer knows the workspace.

:::caution
`lo rm` refuses to remove a worktree that has uncommitted work, or commits that no branch, tag, or remote holds. Commit the work to a branch, then run `lo rm` again. Do not use `lo rm --force` unless you want to delete that work.
:::

## Next steps

- [Run one repository](/localspace/start/one-repository/) without a template.
- Read the [templates](/localspace/guides/templates/) guide for the full list of fields.
- Read the [branches](/localspace/guides/branches/) guide to switch a running workspace to other branches.
- Run `lo ui` to see both workspaces in the web dashboard.
