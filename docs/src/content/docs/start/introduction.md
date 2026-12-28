---
title: Introduction
description: What localspace is, why it exists, how templates and workspaces fit together, and what you can do with it.
---

localspace runs isolated copies of a multi-repository system side by side on one machine. The command is `lo`.

## Overview

localspace is a command-line tool with a web dashboard. You describe your system once, and localspace runs as many isolated copies of it as you need. You, a reviewer, and each of your coding agents can work in separate copies at the same time. Stopping or breaking one copy does not affect the others.

localspace is not a deployment tool or a cluster manager like Kubernetes. It runs on your machine, for development, review, and testing. It does not replace the build tools or dev servers of your repositories. It starts them with the right branch, ports, and environment variables.

## Why I built localspace

I build several side projects at SanliLab, and I work on them with coding agents. Often, several agents work on different tasks in the same project at the same time. Each task needs its own services and branches.

That is where the trouble started. Each agent started and stopped services on its own. An agent that fixed a bug in the frontend started the frontend, but I could not tell which backend it talked to. Another agent changed the backend, but I could not tell which frontend used it. I had no good way to see what ran where, and for which task.

Agents write a lot of my code, but I still check the details of the products that matter. Some of them earn money, and all of them have real users. So I test each change by hand and read its logs. I cannot do that when I do not know which backend the frontend in front of me talks to.

Git worktrees solved half of the problem: each agent got its own copy of the code. But the running services, ports, and databases were still shared. I wanted each task to have its own copy of the whole system, running side by side with the others. I could not find a tool that did this, so I built localspace, for myself and for other developers who have the same problem.

Now each task runs in its own workspace. The frontend of a workspace talks to the backend of the same workspace. I can open any workspace in the browser, test it by hand, and see the logs of all of them in one place.

## Templates and workspaces

You describe your system once, in a **template**. A template is a directory with a `localspace.yaml` file that lists:

- The **repositories** of the system.
- The **services**: the programs that run from those repositories.
- The **resources**: the databases and other stores that the services use.

From one template, you can create any number of **workspaces**. A workspace is a named copy of the system, and you choose the branch for each of its services. Each workspace gets its own:

- Git worktree for each branch, so that branches never collide.
- Host ports that no other workspace uses.
- Databases and other resources.
- Environment variables that point to the services and resources of the same workspace.
- Public URLs, such as `https://storefront.shop-a.lo`.

The services of a workspace talk only to each other:

```mermaid
flowchart LR
  subgraph A["Workspace shop-a, on main"]
    AS["storefront"] --> AO["orders"] --> AD[("orders-db")]
  end
  subgraph B["Workspace shop-b, on feature/new-checkout"]
    BS["storefront"] --> BO["orders"] --> BD[("orders-db")]
  end
```

Creating a workspace does not start anything. `lo new` only saves it, unless you add `--up`. `lo up` creates the worktrees, ports, databases, and environment variables, then starts the services. `lo down` stops the workspace and keeps its data. `lo rm` stops the workspace, deletes its databases and other resources, and removes the worktrees that it created.

:::note
A repository can also contain its own `.localspace.yaml` file. Then you can run `lo up` inside any worktree of that repository, without a template. See [Run one repository](/localspace/start/one-repository/).
:::

### Not everything needs its own copy

Some parts of a system are heavy, slow to start, or do not run on your machine at all. You do not have to copy them into each workspace:

- **Shared services.** A service that does not depend on anything workspace-specific can run as one instance that several workspaces use. See [Shared services](/localspace/guides/shared-services/).
- **Remote services.** A service can run on staging, on a test server, or at a third party, such as a payment sandbox. Each workspace chooses whether to run the service locally or to use one of its remote deployments. See [Use services that run elsewhere](/localspace/guides/remote-services/).
- **Linked workspaces.** A workspace can use a service from a workspace of a different template. For example, a frontend workspace can use the backend workspace that runs the same branch. See [Connect workspaces of different templates](/localspace/guides/linked-workspaces/).

## Compared with Docker Compose

A Compose file usually lives in one repository and describes one copy of one stack. In a multi-repository system, each project has a different structure, and several projects can use the same microservices. To run a second copy with Compose, you have to change the project name and the port mappings by hand. Compose also does not pick a branch for each repository, and it does not create git worktrees.

A localspace template describes the whole system, across all its repositories, in one place. localspace then runs as many isolated copies of it as you need. localspace still uses Docker: a service with a Dockerfile runs as a container, and databases and other resources run on Docker.

## Scenarios

Most examples use the `shop` template from the [first workspace](/localspace/start/first-workspace/) tutorial. It has a `storefront` service, an `orders` service, and an `orders-db` database.

### Give each coding agent its own copy

Three coding agents work on three tickets in parallel. Each agent starts its own workspace through MCP, reads its logs, and runs its tests. The tests use the database of that workspace, so they do not touch your data. localspace does not restrict an agent to one workspace, so tell each agent which workspace to use. See the [guide for coding agents](/localspace/guides/coding-agents/).

```sh
claude mcp add --scope user localspace -- lo mcp
```

### Work on two tickets at the same time

You are working on a feature in the `shop-a` workspace when an urgent bug comes in. Start a second workspace on `main` for the fix. Your feature workspace keeps running, and its data stays as it is.

```sh
lo new hotfix --template shop
lo up hotfix
```

### Review a pull request without losing your work

A colleague asks you to review the `feature/new-checkout` branch. Start a workspace on that branch and test it in the browser. Remove the workspace when you are done.

```sh
lo new review --template shop storefront=feature/new-checkout
lo up review
lo open review storefront
lo rm review
```

### Compare main and a branch side by side

A branch makes a page slower, or it changes an API response. Run one workspace on `main` and another on the branch. Open their URLs next to each other, or send the same request to both.

```sh
lo new before --template shop
lo new after --template shop orders=feature/refund
lo up before
lo up after
lo ls
```

The same pair of workspaces lets you test a database migration. In the tutorial template, the `orders` service runs its migrations each time it starts, so `lo up after` applies the migration of the branch. If the migration breaks the data, reset only that database from its seed. The database of `before` does not change.

```sh
lo db reset after orders-db
```

### Start only the services of one job

Your system has hundreds of services, in a backend template and a frontend template, and a checkout ticket needs a few of them. The services that the job needs list the profile `checkout` in their templates. One command creates a workspace of each template with only those services, and starts them. See [Profiles](/localspace/guides/profiles/).

```sh
lo profiles checkout
lo new shop-a --profile checkout --up
lo down --context shop-a
```

### Run an app that needs fixed ports

Some tools work only with a fixed address. For example, an OAuth provider can accept only `http://localhost:3000` as its callback URL. Give the original ports of the template, such as 3000 and 5432, to one workspace. The other workspaces keep running on their own ports. See [Fixed ports](/localspace/guides/fixed-ports/).

```sh
lo checkout shop-a
```

## Next steps

1. [Install localspace](/localspace/start/install/) on your machine.
2. [Run your first workspace](/localspace/start/first-workspace/) from a template.
3. [Run one repository](/localspace/start/one-repository/) without a template.
4. Read [how localspace works](/localspace/concepts/how-it-works/) to understand the model in more depth.
