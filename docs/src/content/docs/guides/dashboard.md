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

## Stop the dashboard

To stop the server that `lo ui` started, run `lo ui stop`. The command returns after the server has stopped. If no server is running, `lo ui stop` says so and starts nothing. To open the dashboard again, run `lo ui`.

To stop the dashboard and everything else that localspace runs, run [`lo stop`](/localspace/reference/cli/lo-stop/).

## Update localspace

When a newer release is out, the **Update available** button appears at the top of each page.

1. Click **Update available**. A dialog lists what changed in each release since yours. Each note is **New**, **Fixed**, **Deprecated**, or **Removed**. A deprecated feature still works, and a later release removes it.
2. Click **Update now**. The dialog shows what keeps running and what stops.
3. Click **Update**. The dialog shows the progress in percent. It stays open until the update ends.

The page loads again by itself when the new version runs. Your workspaces, with their services and data, keep running. A terminal that is open in the dashboard closes, and what you run in it stops.

If the update fails, the dialog shows the reason, and the old version keeps running. If Homebrew installed `lo`, the dialog shows the command `brew upgrade localspace` in place of the button.

The update does the same as [`lo self-update`](/localspace/reference/cli/lo-self-update/). To turn off the check for a newer release, see [updates](/localspace/reference/config/#updates).

## Sign in

The dashboard is protected by a token. localspace creates the token on the first run and keeps it in `ui.token` in the localspace home. Only your user can read the file, and the token works only on this machine.

`lo ui` uses the token to get a sign-in code from the server. It opens the address with the code at the end, after `#code=`. The code works one time and is valid for 5 minutes, so the token never appears in the command line of the browser. The page exchanges the code for a session and removes the code from the address bar.

The browser keeps the session in the local storage of the page, not in a cookie. Only the dashboard's own address can read it, so the services of your workspaces on the other ports of `127.0.0.1` never receive it. A session stays valid for 30 days after its last use.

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

| Page           | Content                                                                                                                     |
| -------------- | --------------------------------------------------------------------------------------------------------------------------- |
| **Workspaces** | All workspaces and shared instances of the machine, with status, CPU, and memory. Charts above the list show the total use. |
| **Flow**       | A graph. Each workspace and shared instance is a box, and each reference between them is an arrow.                          |
| **Templates**  | The templates, with their services, repositories, and resources, and their profiles.                                        |
| **Secrets**    | The paths of the secrets that localspace stores. You can store a new secret. The page never shows a value.                  |

The usage numbers update live. localspace samples CPU and memory every 2 seconds, and the charts show the last 2 minutes.

### Search and sort a table

Most tables have a search field and filter menus above them, such as **All statuses**. **Clear** removes the search and the filters. To sort by a column, click its header. To reverse the order, click the header again. The main tables keep the search, the filters, the sort, and the page in the URL, so a reload or a link keeps them.

A table with more than 10 rows has a pager below it. **Rows per page** shows 10, 25, 50, or 100 rows, and the default is 25. The buttons of the pager go to the first, the previous, the next, and the last page.

## Finish the setup of the machine

Until the one-time setup of this machine is complete, a banner below the top bar says what does not work in the browser yet: the names in a domain, the HTTPS certificates, or both.

1. Click **Set up** in the banner. A terminal opens on the page and runs [`lo setup`](/localspace/reference/cli/lo-setup/).
2. Answer the questions of `lo setup`. When `sudo` asks for your password, enter it in the terminal.

After the setup, the banner disappears. To set up the names and the certificates one at a time, use the **DNS** and **HTTPS** settings. The **Details** link in the banner opens the **DNS** settings. See [Set up the machine](/localspace/guides/public-urls/#set-up-the-machine).

## Create a workspace

To create a workspace, click **New workspace** in the top bar. The form has four steps: the workspace, the services, the resources, and the start. It does the same as `lo new`, and it can run `lo up` at the end.

To check the fields of a step and go to the next step, click **Next**. To go back, click **Back**, or click a step that you finished.

### Name the workspace

The **Workspace** step has these fields:

- **Template**: the template that the workspace copies. The list shows only the templates without problems.
- **Name**: the name of the workspace. localspace uses it in URLs and container names. The name starts with a letter or a digit, and it has up to 63 letters, digits, dots, dashes, and underscores.
- **Match branches**: one word for a feature that spans repositories. Each repository takes its only branch that has the word in its name, and the other repositories stay on the default branch. The **Services** step names those repositories above the **Sources** table. See [Select branches with a word](/localspace/guides/branches/#select-branches-with-a-word).
- **Context**: a ticket key or another name that pairs the workspace with the workspaces of related repositories. If the field is empty, the workspace takes the match word. See [Match by development context](/localspace/guides/linked-workspaces/#match-by-development-context).

### Select the code of the services

The **Services** step decides which services the workspace gets, which code each service runs, and where. It has two tables, and a third table when the template has external parts.

The **Services** table has a row for each service. A search field and a **Repo** filter narrow the rows. Each row has these columns:

- **Sharing**: a **Share** switch when another workspace already runs the service on the same branch and the template marks the service as shareable. The switch also appears when the template shares the service by default. The text below the switch says who runs the service. Other services show **Own copy**, and a service that runs on a remote shows **Runs elsewhere**. See [Shared services](/localspace/guides/shared-services/).
- **Runs**: where the service runs. A service without a remote in the template shows **Local**. For a service with remotes, select **Local**, a remote of the template, or **Remote URL**. See [Select in the dashboard](/localspace/guides/remote-services/#select-in-the-dashboard).

To leave a service out of the workspace, clear its checkbox. If a selected service needs a service that you left out, a message below the table shows it. To select the missing services, click **Add** in the message. To continue without them, click **Next**. The page of the workspace lists the services that you left out under **Not in this workspace**. To add one, click its name. It starts on your machine, even if the template gives it a remote as `default`. See [Create a workspace with some of the services](/localspace/guides/branches/#create-a-workspace-with-some-of-the-services).

The **Sources** table has a row for each repository, with the branch that its services run from. All the services of a repository use the same branch. To change the branch, open the list in the **Branch** column. The list shows the branch that the repository takes first, then its other branches. The dashboard asks `origin` for them, so the list has the branches that your teammates pushed. If `origin` does not answer, a message says so, and the list shows the branches of the last fetch. You can also type the name of another branch, or the path of a checkout to run as it is. A path starts with `/`, `~/`, `./`, or `../`.

The **External** table has a row for each external part of the template that has sources. The **Reaches** column selects what the part reaches:

- **Auto**: the first source that is available, in the order of the template.
- A workspace on this machine, such as **Workspace: shop-a**. The list shows the workspaces of the templates that the sources name.
- A remote of the template, such as **Remote: preprod**.
- **Remote URL**: a URL that you enter.

See [Connect workspaces of different templates](/localspace/guides/linked-workspaces/).

### Select where the resources keep data

The **Resources** step has a row for each resource of the template, with these columns:

- **Isolation**: **As the template says**, **Own instance**, or **Database on a shared server**. **Own instance** runs the resource in a container of its own. **Database on a shared server** gives the workspace its own database on one server that all workspaces use, which uses less memory. See [Select the isolation](/localspace/guides/resources/#select-the-isolation).
- **Runs**: **Local**, a remote of the template, or **Remote URL**. A resource that runs elsewhere keeps no data on this machine, so it has no isolation.

### Start the workspace

The **Start** step has these fields:

- **Env overrides**: one `service.KEY=value` on each line. An override changes the env of the service for this workspace only. The template stays as it is.
- **Start it after creating it**: selected at the start. The dashboard runs `lo up` after it creates the workspace.

To finish, click **Create workspace**. The dashboard opens the page of the new workspace.

### Create the workspaces of a profile

A [profile](/localspace/guides/profiles/) creates one workspace for each template that has a service in it. The form has the same four steps:

1. In the **Workspace** step, set **Start from** to **Profile**, and select the profile. The choice appears when a template lists a profile.
2. Enter a **Name**. It is the context of the workspaces, and their names start with it. The text below the field shows the names. Then click **Next**.
3. In the **Services** step, check the services. The table shows the services in the profile, and the ones that those need, with the service that needs each one in **Needed by**. The **Sources** table selects the branch of each repository, as for one workspace.
4. In the **Resources** and **Start** steps, make the choices for all the workspaces together, and click **Create workspaces**.

If two templates have a service, a repository, or a resource with the same name, a choice for one is also the choice for the other.

The dashboard opens the list of workspaces, which shows only the new ones, and starts them, as `lo new --profile` does with `--up`. To create them without a start, clear **Start them after creating them**.

## Work with a workspace

To open the page of a workspace, click it in the list. The header shows the name, the status, and these buttons:

| Button               | Same as                                                                                                                                                                                                                                                                                                                                                           |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Up**               | `lo up`                                                                                                                                                                                                                                                                                                                                                           |
| **Down**             | `lo down`                                                                                                                                                                                                                                                                                                                                                         |
| **Restart**          | `lo restart`                                                                                                                                                                                                                                                                                                                                                      |
| **Checkout**         | `lo checkout`. The dialog first shows which ports and aliases it takes. It can move only the aliases.                                                                                                                                                                                                                                                             |
| **Release checkout** | `lo checkout --release`. The button appears only when the workspace holds ports or aliases.                                                                                                                                                                                                                                                                       |
| **Remove**           | `lo rm`. If a worktree holds unsaved work, the dialog shows the reason and offers to force the removal. If `lo` removes the workspace but cannot clean up everything, the message is `<name> removed, but: <what is left>`. If other workspaces use a worktree of this one, the worktree stays, and a dialog shows its repository and the workspaces that use it. |

The page has these tabs:

- **Services** and **Resources**: the services and resources of the workspace, with status, usage, and the URLs of the services. A service shows the aliases that it holds after a checkout.
- **Sources**: the branch and the checkout of each repository. You can switch a repository to another branch, as `lo set` does.
- **Logs**: the live logs of all services and resources, or of one.
- **Activity**: the events that `lo` recorded for the workspace, newest first.

### Start and stop the workspaces of a context

When a workspace has a [context](/localspace/guides/linked-workspaces/#match-by-development-context), the list of workspaces has a **Context** menu, which shows **All contexts** at first. Select a context to see only its workspaces. Two buttons then act on all of them, also on those that another filter hides:

- **Up all**: `lo up --context`. The button appears when one of the workspaces does not run completely.
- **Down all**: `lo down --context`. The button appears when one of the workspaces runs.

The header of a workspace shows its context as a link to this list.

### Act on a service

Each row of the **Services** tab has icon buttons for these actions, and a button that opens the logs of the service. The header of the page of a service has the same actions as buttons with labels. A service that runs elsewhere has none of these actions.

| Button      | Same as                                                                                                                                                                                                                                                                                             |
| ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Start**   | [`lo up --service`](/localspace/reference/cli/lo-up/). The button appears when the service does not run.                                                                                                                                                                                            |
| **Stop**    | [`lo down --service`](/localspace/reference/cli/lo-down/). The button appears while the service runs.                                                                                                                                                                                               |
| **Restart** | [`lo restart --service`](/localspace/reference/cli/lo-restart/). The button appears while the service runs, and it is not available for a shared service. In the header, the button is **Restart to the new URL** when a restart moves the service to a new public URL.                             |
| **Env**     | [`lo env`](/localspace/reference/cli/lo-env/). The dialog shows the env that the service starts with, with the references resolved. The secrets stay masked until you click **Reveal secrets**.                                                                                                     |
| **Open in** | [`lo edit`](/localspace/reference/cli/lo-edit/). The menu lists the IDEs, editors, file managers, and terminals of this machine that can open the directory of the service. The IDE that suits the framework of the service comes first, marked **Suggested**. A shared service has no **Open in**. |

If the service has a public URL, the header of its page also has **Open**, which opens the URL. If the template lists remotes for the service, the header has **Where it runs**. See [Select in the dashboard](/localspace/guides/remote-services/#select-in-the-dashboard).

If a running service started with values that differ from what its template gives it now, a **restart required** mark appears below its status, with the names of the fields that changed. The mark also appears in the header of the page of the service. To restart the service with the new values, click the mark. The **Changes** tab of the service shows the values before and after the change.

### Manage the data of the resources

The **Data** column of the **Resources** tab shows how much data each resource holds in its volumes, as [`lo db size`](/localspace/reference/cli/lo-db-size/) does. The dashboard measures the data again every 30 seconds. A resource with `database` isolation shows **on the server**, and a resource of a shared instance shows **the shared instance's**, because the dashboard does not measure their data.

To reset a resource, click the reset icon in its row, or **Reset** in the header of its page. Then click **Reset** in the dialog. This does the same as [`lo db reset`](/localspace/reference/cli/lo-db-reset/). localspace creates the resource again from its seed. A reset of a volume empties the volume and unpacks its seed archive again. You cannot reset a resource of a shared instance.

The **Snapshots** part below the table lists the snapshots of the workspace, as [`lo snapshot ls`](/localspace/reference/cli/lo-snapshot-ls/) does. Each row shows the name, the time, the size, and the saved resources. If the snapshot skipped resources, the row shows how many. To see the reason, hold the pointer over the number.

To take a snapshot:

1. Click **Take snapshot**.
2. Enter a name. If you leave the field empty, localspace uses the time.
3. Select the resources to save. At the start, the dialog selects all resources. The checkbox in the header of the table selects all resources or none. You cannot select a resource that runs elsewhere or that belongs to a shared instance, because the workspace has no data in it.
4. Click **Take snapshot**. This does the same as [`lo snapshot`](/localspace/reference/cli/lo-snapshot/). The resources must run. localspace skips a resource that it cannot save.

To restore or delete a snapshot, open the menu at the end of its row:

- Below **Restore**, click **All resources**, or the item of one resource, such as **Only orders-db**. Then confirm. This restores the data, as [`lo restore`](/localspace/reference/cli/lo-restore/) does. The services that use the resources stop, localspace replaces the data, and the services start again.
- Click **Delete snapshot**, then confirm. This deletes the saved data, as [`lo snapshot rm`](/localspace/reference/cli/lo-snapshot-rm/) does. The resources do not change.

:::caution
Do not reset a resource or restore a snapshot while the resource holds data that you want to keep. Both actions delete the data that the resource holds now. To keep the data, take a snapshot first.
:::

For the details of seeds, snapshots, and isolation, see [Use resources](/localspace/guides/resources/).

## Work with a unit

A unit is a service or a resource of a workspace. To open the page of a unit, click it. The page can have these tabs:

- **Logs**: the live log of the unit.
- **Earlier runs**: the logs of earlier runs, as `lo runs` shows them.
- **Refers to**: for a service, the other services that it refers to in its env or lists in `depends_on`. The tab shows the variables that read them, their status, and the shared instance of a shared service. A reference is only an address that the service knows. It does not set the start order, and two services can refer to each other. Only `depends_on` sets the start order, and the row shows it.
- **Resources**: for a service, the resources that it uses.
- **Changes**: for a service that runs with values that differ from what its template gives it now. Each row has a field, its value when the service started, and its new value. A secret shows only as set. The **Restart** button applies the changes. The tab appears only when there are changes.
- **Referred by**: for a service, the services of the workspace that refer to it. A resource has a **Used by** tab instead, with the services that use the resource.
- **Commits**: for a service with code, the branch, the unsaved work, and the latest commits. A service with an image or a shared service has no commits. To see one commit, click it. The dialog shows the message, the files that the commit changed, and its patch, as [`lo commit`](/localspace/reference/cli/lo-commit/) does. If the repository is on a code host, **Open on its host** opens the commit there.
- **Terminal**: a shell in the service, with its env and directory. For a service in a container, the tab is **Container terminal** and the shell runs in the container. A shared service has no terminal.

The header of the page of a service has the buttons in [Act on a service](/localspace/guides/dashboard/#act-on-a-service). The header of the page of a resource has **Reset**.

## Manage the shared instances

When the machine has shared instances, the **Workspaces** page lists them in the **Shared instances** card below the workspaces. Each row shows the service and its ref, the workspaces that use the instance in **Used by**, the status, and the usage. To open the service in the first workspace that uses the instance, click the row.

To delete a shared instance, click the trash icon in its row, then click **Remove**. This does the same as [`lo shared rm`](/localspace/reference/cli/lo-shared-rm/). It stops the instance, drops its resources, and removes the worktrees that only it uses. If `lo` refuses, for example because a worktree holds unsaved work, the dialog shows the reason and offers **Remove anyway**, as `--force` does.

:::caution
Do not click **Remove anyway** when a worktree of the instance holds work that you did not push. The removal deletes that work.
:::

If `lo` removes the instance but cannot clean up everything, the message is `<name> removed, but: <what is left>`. It names each thing that is left and what holds it. See [Shared services](/localspace/guides/shared-services/#see-and-remove-the-instances).

## Open a template

To open the page of a template, click it on the **Templates** page. The header shows the name of the template and the directory where it lives. When localspace recorded the usage of its workspaces, the header also shows the average memory and disk of a workspace, as **avg memory** and **avg disk**.

If the template is valid, the header shows a **valid** mark and a **New workspace** button. The button opens the form for a new workspace with the template already selected.

If the template has problems, the header shows a button with the number of problems instead, such as **2 problems**. Click it to see the file and each problem with its line, its path in the file, and the message, as [`lo template validate`](/localspace/reference/cli/lo-template-validate/) shows them. You cannot create a workspace from a template with problems.

Below the header, the page shows the number of services, resources, repositories, and workspaces, and these tables:

- **Services**: the source of each service, its port, its profiles, and marks such as **public URL**, **shared**, and **shareable**.
- **Resources**: the services that use each resource in **Used by**, its version, and marks such as **shared server**, **seeded**, and **read-only role**.
- **Repos**: the services that run from each repository in **Used by**.
- **Workspaces**: the workspaces that copy the template, with what they use now.

When localspace recorded usage, the **Services**, **Resources**, and **Repos** tables also show the average memory and disk use of each row in **Avg memory** and **Avg disk**. A repository shows the average size of its worktree.

## Open a profile

When a template or one of its services lists a profile, the **Templates** page has a **Profiles** card below the templates. Each row shows a profile with the services and resources that it brings, and the templates that they come from. What the services need counts too. To see only the profiles of some templates, select one or more in the **All templates** menu.

To open the page of a profile, click its row. The **Services** table shows each service with its template. **Needed by** says **in the profile** when the service or its template lists the profile, or it names the services that need it. The **Resources** table shows the resources that those services use.

To create the workspaces, click **Workspace** in the row, or **New workspace** on the page. The buttons do not appear when a template of the profile has problems. See [Create the workspaces of a profile](#create-the-workspaces-of-a-profile).

## Read the flow graph

The **Flow** page draws what runs on this machine from top to bottom, in the order that requests travel:

- The **Proxy** card is at the top when a service has a public URL that goes through the proxy. The card shows the name and the address of the proxy, and a green dot while the proxy runs.
- Each workspace is a box with a solid border. Each shared instance is a box with a dashed green border, and its header names its branch and the workspaces that use it.
- In a box, the **Services** lane is above the **Resources** lane.
- In the **Resources** lane, a frame shows the server that each resource lives on. A shared server holds a database for each of its resources and has a violet border. A resource with its own instance has a frame of its own with a dashed border.
- A card is a service or a resource, with its address. A card that does not answer also shows its status. An external part that reaches a service of another workspace has no card: the arrow goes to that service.
- Each remote that the workspace uses, such as **staging**, has a pink lane in the box of the workspace. The lane holds the services and resources that run there instead of on this machine. A service that uses one of them has a pink tag with the name of the remote on its card.
- The **External** lane is gray. It holds the external parts that no remote of the template names, such as the payment API of a third party.

The color of an arrow shows what the arrow reaches:

| Color  | Arrow                                          |
| ------ | ---------------------------------------------- |
| Orange | From the proxy to a service with a public URL. |
| Blue   | From a service to a service that it refers to. |
| Violet | From a service to a resource that it uses.     |
| Green  | From a workspace to a shared instance.         |
| Pink   | From a service to a remote.                    |
| Gray   | From a service to an external part.            |

An arrow with two heads joins two services that refer to each other, also when they are in different workspaces.

To see only what one service or resource uses, and what uses it, click its card. The cards that it is connected to and the arrows between them stay clear, and the rest of the graph fades. If you click a card in the lane of a remote or in the **External** lane, the cards of other workspaces with the same address stay clear too. To see all of the graph again, press Escape or click the background.

A dot that moves along an arrow shows that both ends answer. An end answers when it is a running service or proxy, a ready resource, or a remote that answers its check.

The panel at the top right changes what the graph shows. To close or open it, click the button above it. The browser keeps that choice, and the choice for **Animation**.

- **Animation** turns the moving dots on or off.
- **Only running** is on by default. It leaves out each service and resource that does not run, and what only those use elsewhere. To see everything, turn it off.
- **Resources**, **Remotes**, and **External** show or hide those cards.
- The workspace menu draws only the workspaces that you select, with the shared instances that they use.

The address of the page keeps the filters, so a bookmark or a reload opens the same graph. If nothing runs, or the page cannot draw the graph, a message says so and offers the next step.

To open the page of a workspace, or of a service or a resource in it, click the arrow button on its box or card.

## Start a workspace on a small machine

If the machine has less free memory or disk space than the workspace used on average, the dashboard shows a dialog with the average use and the free amount of memory and disk. To stop, click **Cancel**. To continue, click **Start anyway**. The CLI asks the same question. See [`lo up`](/localspace/reference/cli/lo-up/).

## Stop a workspace that others use

`lo` refuses to stop a workspace while a running service of another workspace uses it. In that case, **Down** and the **Stop** button of a service show a dialog that says that the workspace is in use, with the reason from `lo`. To keep the workspace running, click **Cancel**. To stop it all the same, click **Stop anyway**. This does the same as [`lo down --force`](/localspace/reference/cli/lo-down/), and the services of the other workspace can no longer reach what you stopped. See [Stop a workspace that others use](/localspace/guides/linked-workspaces/#stop-a-workspace-that-others-use).

## Change the settings

To open the settings, click the gear icon. The page has these sections:

- **Public URLs**, **DNS**, and **HTTPS**: the proxy, the domain, and the certificates. See [public URLs](/localspace/guides/public-urls/) and [Set up the proxy in the dashboard](/localspace/guides/dashboard/#set-up-the-proxy-in-the-dashboard).
- **Plugins**: install and remove plugins, as [`lo plugin`](/localspace/reference/cli/lo-plugin/) does. Plugins are experimental. The list shows what each plugin provides and the commands that it adds. If `lo` does not use a plugin, the plugin shows **Not used** and the reason. You cannot remove a plugin while something uses it.
- **MCP**: turn the MCP server on, copy the command that registers it, and read the list of its tools. See [coding agents](/localspace/guides/coding-agents/).
- **Supervisor**: the **Start at login** switch installs the supervisor as a login service, as [`lo supervise --install`](/localspace/reference/cli/lo-supervise/) does. Without the service, the supervisor runs only while `lo ui` or `lo mcp` runs. The **Show notifications** switch turns the desktop notifications on or off. See [notify](/localspace/reference/config/#notify).
- **Usage history**: turn usage recording on or off.
- **Context**: the **Context pattern**, a regular expression that takes the development context of a workspace from the branch of its git worktree. If the field is empty, a branch gives no context. See [context pattern](/localspace/reference/config/#context-pattern).
- **Directories**: the directories for clones and worktrees, for all templates and for one template. See [dirs](/localspace/reference/config/#dirs).
- **Appearance** and **Terminal**: how the dashboard looks. The browser keeps these two settings, and they are not in `config.yaml`.
- **About**: the version of localspace, the directory of its state, and its settings file, as [`lo about`](/localspace/reference/cli/lo-about/) shows them. **Check for updates** looks for a newer release, as `lo self-update --check` does. To install a newer release, see [update localspace](#update-localspace).

The sections for machine settings write to `config.yaml`, the same file that you can edit by hand.

### Set up the proxy in the dashboard

The **Public URLs** section has a **Restart the proxy** button. It does the same as [`lo proxy restart`](/localspace/reference/cli/lo-proxy-restart/). localspace makes new containers for the proxy and the DNS server, on the same ports. The public URLs stop answering for a few seconds.

The **DNS** section lists each domain that the DNS server answers, with the names that it answers and the template that asked for it. The **Your system** column shows **Sends it here** when your system sends the domain to the DNS server, or **Not set up**.

- To add a domain, enter it in **Add a domain** and click **Add domain**. This does the same as [`lo proxy dns add`](/localspace/reference/cli/lo-proxy-dns-add/), and it needs no password. Then set up the domain.
- To set up a domain, click **Set up** in its row. A terminal opens on the page and runs [`lo proxy dns setup`](/localspace/reference/cli/lo-proxy-dns-setup/). When `sudo` asks for your password, enter it in the terminal.
- To remove a domain, click the remove icon in its row. A terminal opens on the page and runs [`lo proxy dns rm`](/localspace/reference/cli/lo-proxy-dns-rm/), because the removal of the resolver file needs `sudo`. You cannot remove the domain of the public URL setting.

If this machine does not trust the CA of the proxy, the **HTTPS** section shows a **One-time setup** box. Click **Set up here** to run [`lo proxy trust`](/localspace/reference/cli/lo-proxy-trust/) in a terminal on the page. When `sudo` asks for your password, enter it in the terminal.

## Related

- [`lo ui`](/localspace/reference/cli/lo-ui/), [`lo ui serve`](/localspace/reference/cli/lo-ui-serve/), and [`lo ui stop`](/localspace/reference/cli/lo-ui-stop/)
- [Use services that run elsewhere](/localspace/guides/remote-services/)
- [Use resources](/localspace/guides/resources/)
- [Secrets](/localspace/guides/secrets/)
- [Debug a workspace](/localspace/guides/debug/)
