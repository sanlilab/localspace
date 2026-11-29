---
title: Introduction
description: Which problem localspace solves, the template and workspace model, and who uses it.
---

localspace runs isolated copies of a system that has many repositories, side by side on one machine. The command is `lo`.

## The problem

A system has a frontend, some APIs and their databases. Each part is in a separate repository. You can run the system one time with no trouble. It is hard to run the system two times at the same time.

- The ports collide.
- The copies share one database.
- Each repository must be on the correct branch.
- Each copy must have separate environment variables and URLs.

A reviewer, a coding agent and you can all want a copy of the system at the same time. The reviewer checks a branch. The agent tests a change. You work on a feature. Without localspace, they wait for each other or they break the data of each other.

## The model

localspace gives the system one description, as a **template**. A template is a directory with a `localspace.yaml` file. The file lists these items:

- The repositories of the system.
- The services, which are the programs that run from the repositories.
- The resources, which are the databases and other stores that the services use.

You make any number of **workspaces** from one template. A workspace is a named copy of the system. For each workspace, you select the branch of each service. localspace gives the workspace these separate items:

- A git worktree for each branch, so that the branches do not collide.
- Host ports that no other workspace uses.
- A database or other resource for each resource of the template.
- Environment variables that point to the services and resources of the same workspace.
- Public URLs, for example `https://storefront.shop-a.lo:7443`.

```mermaid
flowchart LR
  T["Template<br/>localspace.yaml"] --> A["Workspace shop-a<br/>all services on main"]
  T --> B["Workspace shop-b<br/>storefront on feature/new-checkout"]
  A --> AW["Worktrees"]
  A --> AP["Ports and URLs"]
  A --> AD["Databases"]
  B --> BW["Worktrees"]
  B --> BP["Ports and URLs"]
  B --> BD["Databases"]
```

A workspace is a record until you start it. `lo new` records the workspace and `lo up` makes the worktrees, ports, databases and env, and starts the services. `lo down` stops the workspace and keeps its data. `lo rm` removes the workspace.

:::note
A repository can also carry a `.localspace.yaml` file. In that case, `lo up` runs the worktree that you are in, with no template. [Run one repository](/localspace/start/one-repository/) tells how.
:::

## Who uses localspace

- **Developers** run the system for a feature branch and keep a second copy on `main` for comparison.
- **Reviewers** start a workspace for the branch of a pull request, and remove it when the review is complete.
- **Coding agents** use a workspace to run and test a change. `lo skill` prints the guide for an agent, and `lo mcp` serves the operations of `lo` as MCP tools. See the [guide for coding agents](/localspace/guides/coding-agents/).

## Next steps

1. [Install localspace](/localspace/start/install/) on your machine.
2. [Run your first workspace](/localspace/start/first-workspace/) from a template.
3. [Run one repository](/localspace/start/one-repository/) without a template.
4. Read [how localspace works](/localspace/concepts/how-it-works/) for the reason behind the model.
