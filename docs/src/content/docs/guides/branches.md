---
title: Select branches
description: Select the branch or checkout that each repository of a workspace runs from, and switch it without losing data.
---

Each workspace takes the code of each repository from a source. A source is a branch, or a checkout that already exists on your machine. You select the sources when you create the workspace, and you can change them later with `lo set`.

## Select the sources of a new workspace

1. List the branches of the repositories in the template:

   ```sh
   lo template branches shop
   ```

   The table shows the services of each repository, the branch that `lo new` takes, and all the branches.

2. Create the workspace. Add one `service=branch` pair for each source that is not the default:

   ```sh
   lo new shop-b --template shop storefront=feature/new-checkout
   ```

   Services that you do not name take the default ref of the template.

3. Start the workspace:

   ```sh
   lo up shop-b
   ```

`lo new` fetches each repository that has an `origin` remote. If the fetch fails, `lo new` stops, because the branch list could be out of date.

### Forms of a pair

Each pair has the form `name=value`. The name is a service or a repository of the template. The value is a branch or a path.

| Pair                           | Meaning                                                                               |
| ------------------------------ | ------------------------------------------------------------------------------------- |
| `storefront=feature/x`         | The branch `feature/x` of the repository of the service `storefront`.                 |
| `orders-api=feature/x`         | The branch `feature/x` of the repository `orders-api`. The name is a key in `repos:`. |
| `storefront=~/code/storefront` | The checkout in that directory, unchanged.                                            |
| `orders-api=remote:staging`    | The remote `staging` of the service. The service does not run on your machine.        |
| `orders-api=https://...`       | A URL that you enter as the remote of the service.                                    |

localspace reads the value in this way:

- A value that starts with `/`, `~/`, `./`, or `../` is a path.
- A value that starts with `remote:`, or that has a scheme such as `https://`, is a remote. See [Run a service on a remote](#run-a-service-on-a-remote).
- Any other value is a branch.

All the services of one repository run from the same source. If two pairs give different values for one repository, `lo new` fails. A service with an `image` has no source, so you cannot select a branch for it.

### Select branches with a word

To select a branch in every repository with one word, use `--match`. For a ticket, this is shorter than one pair for each repository.

```sh
lo new shop-c --template shop --match TICKET-12
```

For each repository that you did not name, `lo new` looks for branches that contain the word. The word must be a complete part of the branch name. A part ends at the start or end of the name, or at `/`, `-`, `_`, or `.`. The match ignores case.

The result depends on how many branches match:

- If the repository has one matching branch, `lo new` takes it.
- If the repository has more than one matching branch, `lo new` fails and lists them. Name the branch that you want in a pair.
- If the repository has no matching branch, `lo new` takes the default ref of the template and prints a warning.

The warning names the repositories. If no repository has a matching branch, check the word:

```text
warning: no branch with TICKET-12 in web: it takes main, as the template says
warning: no branch with TICKET-21 in any repo: they take the branch that the template says
```

localspace looks at the local branches first, and looks at the branches of `origin` only if no local branch matches. To see the result before you create a workspace, run `lo template branches shop --match TICKET-12`. This command asks each `origin` for its branches, so the list has the branches that your teammates pushed. If an `origin` does not answer, the command shows the branches of the last fetch and tells you.

### The default ref

A repository that has no pair and no match takes its default ref. The default ref is the `ref` of the repository in `repos:`, or the `defaults.ref` of the template.

localspace reads the default ref from `origin`, where it is always current. A repository with no `origin` remote uses the local branch. If a repository has no pair and the template gives it no default ref, `lo new` fails.

## Create a workspace with some of the services

A large template can have more services than you need. To get only some of them, name each one with `--service`:

```sh
lo new backend --template backend --service payment --service user
```

localspace gets the repositories of these services only. The workspace also leaves out the resources and packages that no selected service uses. Without `--service`, the workspace has all the services of the template.

A service that you name runs on your machine, even if the template gives it a remote as `default`. For example, the template can have `default: staging` for `customer`:

| Command                                                                                | Where `customer` runs |
| -------------------------------------------------------------------------------------- | --------------------- |
| `lo new backend --template backend`                                                    | On `staging`.         |
| `lo new backend --template backend --service customer`                                 | On your machine.      |
| `lo new backend --template backend --service customer customer=remote:staging`         | On `staging`.         |
| `lo new backend --template backend --service booking`, where `booking` uses `customer` | On `staging`.         |

In the last command, you do not name `customer`. It comes with `booking`, so it stays where the template puts it. See [the default remote](/localspace/guides/remote-services/#the-default-remote).

`lo up backend` does not start the other services. `lo new`, `lo up`, and `lo ls backend` show them on one line:

```text
not added: booking, customer
```

If there are more than 10, the line gives their number instead:

```text
not added: 299 services (lo ls backend --absent)
```

To list their names, one on each line, add `--absent` to `lo ls`:

```sh
lo ls backend --absent
```

If you select the same services again and again, or select them from more than one template, put them in a [profile](/localspace/guides/profiles/).

### When a service needs another one

A service needs the services in its `depends_on` and the services that its `env` references. If you select a service without one that it needs, `lo new` asks what to do:

```text
payment needs user, which the workspace does not have.
  1  add user too
  2  go on without user
Choose 1 or 2, or press Enter to cancel:
```

To answer in advance, for example in a script, add one of these flags:

- `--with-deps` adds the services that the selected ones need, and the services that those need.
- `--no-deps` creates the workspace without them. The variables that reference a missing service are not set, and `lo up` shows a warning.

### Add a service later

To add a service and start it, name it in `lo up`:

```sh
lo up backend --service settings
```

localspace gets the repository of `settings`, creates its worktree, and starts the service. The services that are running continue to run. From then on, the service is part of the workspace. If it needs a service that the workspace does not have, `lo up` asks the same question and takes the same flags. When a running service can use the new service, `lo ls` shows that it needs a restart.

The service that you add runs on your machine, even if the template gives it a remote as `default`. To add it on the remote, use `lo set backend customer=remote:staging`. If the workspace already has the service on a remote, `lo up --service` does not move it. To move it to your machine, use `lo set backend customer=local`.

To add a service on a specific branch without starting it, use `lo set`:

```sh
lo set backend settings=feature/x
```

## Run a service on a remote

A pair can also say that a service or a resource runs elsewhere, on a deployment that localspace does not manage. The value is `remote:<name>` for a remote that the template lists, or a URL. A resource also accepts `local`.

```sh
lo new shop-b --template shop orders-api=remote:staging
lo new shop-c --template shop orders-api=https://orders.qa.acme.com \
  --attr orders-api.api_key='${secret:orders/qa_key}'
```

`--attr <unit>.<attribute>=<value>` sets an attribute of the remote for one workspace, where the unit is the service or resource. The value replaces the value of the template. `lo set` accepts the same pairs and the same flag. See [Use services that run elsewhere](/localspace/guides/remote-services/).

A pair for a repository does not change a service that runs on a remote. A pair for the service does: a branch moves the service to your machine.

## Where the code runs from

`lo new` only records the sources. `lo up` creates the checkouts. What it creates depends on the source:

- **A branch that no worktree has checked out.** localspace creates a git worktree in `worktrees/<workspace>/<repository>` in the localspace home, or in the directory of the machine setting [`dirs`](/localspace/reference/config/#dirs). This is an owned worktree. If the branch exists only on `origin`, the worktree gets a new local branch that tracks it.
- **The default ref.** The owned worktree has a detached HEAD at the commit of `origin`. Each `lo up` moves it to the new commit of `origin`, if it holds no unsaved work.
- **A branch that is checked out in a worktree of your repository.** localspace uses that worktree unchanged. It is not an owned worktree.
- **A branch that another workspace runs.** Both workspaces run from the same worktree, because git checks out a branch in one worktree at a time. A change to the code is then in both.
- **A path.** localspace uses that checkout unchanged, with its current branch. If HEAD is detached, it uses HEAD.

localspace removes only the worktrees that it created. It does not change or remove a checkout that you created. See [Safety](/localspace/concepts/safety/).

:::note
A checkout that you use as a source keeps your uncommitted changes. The service runs the files as they are in the checkout now.
:::

## Switch the branches of a workspace

To move a workspace to other sources, use `lo set`. The resources keep their data.

1. Run the command with the new pairs. The forms are the same as for `lo new`:

   ```sh
   lo set shop-b storefront=main orders-api=feature/refund
   ```

2. Read the warnings. If the changed files include a migration, `lo set` warns you that you might need `lo db reset`. A migration is a `.sql` file, or a file in a directory named `migrations` or `migrate`.
3. If you need a clean database, run `lo db reset <workspace> <resource>`. See [Resources](/localspace/guides/resources/).

`lo set` works in this order:

1. It fetches and finds the new sources.
2. It compares the previous commit and the new commit of each repository.
3. It finds how each service of the repository runs from the new source.
4. It stops each running service that must restart, and removes the previous owned worktree. If another workspace uses that worktree, `lo set` keeps it and prints a warning.
5. It creates the new worktree and starts the services again.

The template decides which services restart. Set `on_switch` on a service to `restart`, `rebuild`, or `none`. The default is `restart`. A service rebuilds when a changed file matches one of its `rebuild_on` patterns. A pattern that ends in `/` matches a directory.

Only running services restart. A stopped service uses the new source at the next `lo up`.

### Unsaved work

`lo set` refuses to remove an owned worktree that holds unsaved work. Unsaved work is an uncommitted change, an untracked file, or a commit that is not on any remote. The error lists each one.

1. Go to the worktree that the error names.
2. Commit and push your work.
3. Run `lo set` again.

:::caution
Do not use `lo set --force` on a workspace that has work you did not push. The flag removes the previous owned worktree and deletes that work.
:::

### Cases that `lo set` refuses

`lo set` refuses these cases:

- The workspace runs from a worktree of a repository, which means that you started it with `lo up` in that worktree. Check out the other branch in the worktree instead.
- No service of the repository runs on your machine in this workspace, because the services are shared or run on a remote. Name a service of the repository to move it to your machine, or create a new workspace.
- You give no pair and no `--attr`. `lo set` needs at least one.

## Related

- [`lo new`](/localspace/reference/cli/lo-new/), [`lo set`](/localspace/reference/cli/lo-set/), and [`lo template branches`](/localspace/reference/cli/lo-template-branches/) list all the flags.
- [`lo commits`](/localspace/reference/cli/lo-commits/) shows the branch, the checkout, and the unsaved work of a service.
- [`lo rm`](/localspace/reference/cli/lo-rm/) removes the owned worktrees of a workspace that no other workspace uses. It refuses while one holds unsaved work.
- [Write a template](/localspace/guides/templates/) shows `defaults.ref` and `repos:`.
- [Use services that run elsewhere](/localspace/guides/remote-services/) explains how to use a remote.
