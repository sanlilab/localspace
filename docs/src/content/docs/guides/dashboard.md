---
title: Use the dashboard
description: Open the localspace dashboard in a browser to see and control all workspaces of this machine.
---

The dashboard is a web page that shows all the workspaces of this machine. It can do what the CLI does. Use it to read logs, open a terminal in a service, watch CPU and memory, or start and stop workspaces with a click.

The dashboard and `lo` change the same state. A workspace that you start with `lo up` appears in the dashboard, and a workspace that you start in the dashboard appears in `lo`.

## Open the dashboard

1. Run `lo ui`.
2. Wait for the browser to open. If `lo ui serve` is not running, `lo ui` starts it in the background. `lo ui` prints `dashboard: <address>`.

The server listens on `127.0.0.1` only, on port `7090`, so another computer cannot reach it directly.

- To change the port, set `ui: {port: <port>}` in `config.yaml`, or run `lo ui --port <port>`.
- To open the dashboard on another computer, see [Reach the dashboard from a different machine](/localspace/guides/remote-dashboard/).

`lo ui serve` keeps running after `lo ui` returns. Its output goes to `ui.log` in the `logs` directory of the localspace home. To run the server in the foreground, run `lo ui serve` in a terminal. One server runs for each localspace home.

## Sign in

The dashboard is protected by a token. localspace creates the token on the first run and keeps it in `ui.token` in the localspace home. Only your user can read the file, and the token works only on this machine.

`lo ui` opens the address with the token at the end, after `#token=`. The page exchanges the token for a session in your browser. A session stays valid for 30 days after its last use.

If the page reports that it has no session, run `lo ui` again.

These commands manage the sessions and the token:

| Command                   | Action                                                                      |
| ------------------------- | --------------------------------------------------------------------------- |
| `lo ui sessions`          | List the browsers that have a session.                                      |
| `lo ui sessions rm <id>`  | Sign out one browser. Its open terminals and log streams close immediately. |
| `lo ui sessions rm --all` | Sign out all browsers.                                                      |
| `lo ui token rotate`      | Replace the token and sign out all browsers.                                |

## Find your way

The top bar has links to four pages, a **New workspace** button, and a gear icon for the settings. A **Live** mark shows that the page receives changes from the server.

| Page           | Content                                                                                                                                 |
| -------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| **Workspaces** | All workspaces and shared instances of the machine, with status, CPU, and memory. Charts above the list show the total use.             |
| **Flow**       | A graph. Each workspace and shared instance is a box, and each reference between them is an arrow.                                      |
| **Templates**  | The templates, with their services, repositories, and resources. Each template shows the average memory and disk use of its workspaces. |
| **Secrets**    | The paths of the secrets that localspace stores. You can store a new secret. The page never shows a value.                              |

The usage numbers update live. localspace samples CPU and memory every 2 seconds, and the charts show the last 2 minutes.

## Work with a workspace

To open the page of a workspace, click it in the list. The header shows the name, the status, and these buttons:

| Button               | Same as                                                                                                 |
| -------------------- | ------------------------------------------------------------------------------------------------------- |
| **Up**               | `lo up`                                                                                                 |
| **Down**             | `lo down`                                                                                               |
| **Restart**          | `lo restart`                                                                                            |
| **Checkout**         | `lo checkout`. The dialog first shows which ports and aliases it takes. It can move only the aliases.   |
| **Release checkout** | `lo checkout --release`. The button appears only when the workspace holds ports or aliases.             |
| **Remove**           | `lo rm`. If a worktree holds unsaved work, the dialog shows the reason and offers to force the removal. |

The page has these tabs:

- **Services** and **Resources**: the services and resources of the workspace, with status, usage, and the URLs of the services. A service shows the aliases that it holds after a checkout.
- **Sources**: the branch and the checkout of each repository. You can switch a repository to another branch, as `lo set` does.
- **Logs**: the live logs of all services and resources, or of one.
- **Activity**: the events that `lo` recorded for the workspace, newest first.

To create a workspace, click **New workspace** in the top bar. The form has four steps: the workspace, the services, the resources, and the start. It does the same as `lo new`, and it can run `lo up` at the end.

## Work with a unit

A unit is a service or a resource of a workspace. To open the page of a unit, click it. The page can have these tabs:

- **Logs**: the live log of the unit.
- **Earlier runs**: the logs of earlier runs, as `lo runs` shows them.
- **Refers to**: for a service, the other services that it refers to in its env or lists in `depends_on`. The tab shows the variables that read them, their status, and the shared instance of a shared service. A reference is only an address that the service knows. It does not set the start order, and two services can refer to each other. Only `depends_on` sets the start order, and the row shows it.
- **Resources**: for a service, the resources that it uses.
- **Changes**: for a service that runs with values that differ from what its template gives it now. Each row has a field, its value when the service started, and its new value. A secret shows only as set. The **Restart** button applies the changes. The tab appears only when there are changes.
- **Referred by**: for a service, the services of the workspace that refer to it. A resource has a **Used by** tab instead, with the services that use the resource.
- **Commits**: for a service with code, the branch, the unsaved work, and the latest commits. A service with an image or a shared service has no commits.
- **Terminal**: a shell in the service, with its env and directory. For a service in a container, the tab is **Container terminal** and the shell runs in the container. A shared service has no terminal.

## Start a workspace on a small machine

If the machine has less free memory or disk space than the workspace used on average, the dashboard shows a dialog with the average use and the free amount of memory and disk. To stop, click **Cancel**. To continue, click **Start anyway**. The CLI asks the same question. See [`lo up`](/localspace/reference/cli/lo-up/).

## Change the settings

To open the settings, click the gear icon. The page has these sections:

- **Public URLs**, **DNS**, and **HTTPS**: the proxy, the domain, and the certificates. See [public URLs](/localspace/guides/public-urls/).
- **Plugins**: install and remove plugins.
- **MCP**: turn the MCP server on, copy the command that registers it, and read the list of its tools. See [coding agents](/localspace/guides/coding-agents/).
- **Usage history**: turn usage recording on or off.
- **Directories**: the directories for clones and worktrees, for all templates and for one template. See [dirs](/localspace/reference/config/#dirs).
- **Appearance** and **Terminal**: how the dashboard looks. The browser keeps these two settings, and they are not in `config.yaml`.
- **About**: the version of localspace.

The sections for machine settings write to `config.yaml`, the same file that you can edit by hand.

## Related

- [`lo ui`](/localspace/reference/cli/lo-ui/) and [`lo ui serve`](/localspace/reference/cli/lo-ui-serve/)
- [Secrets](/localspace/guides/secrets/)
- [Debug a workspace](/localspace/guides/debug/)
