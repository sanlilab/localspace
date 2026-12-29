# localspace for coding agents

localspace (`lo`) runs isolated copies of a multi-repository system on this machine. Each copy is a workspace with
separate sources, ports, databases and env. Use a workspace to run and test your change. Your change does not collide
with other agents.

If your client has the MCP server of lo (`lo mcp`), its tools do the same as the commands below. The tools check the
arguments. The tool `guide` gives this guide.

To write or change a template, or the `.localspace.yaml` of a repository, run `lo skill template`. It prints a second
guide for that work. With MCP, call `guide` with `topic` set to `template`.

Each command takes `--json`. Read stdout as JSON. If lo refuses a command, it exits with a non-zero code and prints
`{"error": {"code": ..., "message": ...}}`. These are the codes:

| Code          | Meaning                                                                                          | Action                                |
| ------------- | ------------------------------------------------------------------------------------------------ | ------------------------------------- |
| `invalid`     | The request or the template is incorrect                                                         | Correct the arguments or the template |
| `not_found`   | There is no such workspace, template, service or resource                                        | Find the name with `lo ls --json`     |
| `conflict`    | The state refuses the request: a name is in use, there is unsaved work, or the workspace is busy | Read the message. Do not force it     |
| `unavailable` | Docker, a git remote or a plugin is down                                                         | Report it. Try again after some time  |

Each `--force` deletes or breaks something. Run it only after the user agrees.

## Find your workspace

- `lo ls --json` lists all workspaces. A workspace has `name`, `status`, `sources`, `services`, `resources` and, if the
  template has parts external to the workspace, `external`. Each source has a `path`, which is the checkout that it runs
  from. Each service has `hostPort` and `publicUrl`.
- If you work in a git worktree of a repository with `.localspace.yaml`, run `lo up` there with no name. It makes and
  starts the workspace with the name of your branch (`feature/x` becomes `feature-x`). It runs your worktree in place.
- `lo template ls --json` lists the templates. If `lo template ls` finds none, it prints the directories that it searched. A template
  is the file `<directory>/<name>/localspace.yaml`. The directory is `templates` in the localspace home: `~/.localspace/templates`, or `$LOCALSPACE_HOME/templates` if that variable is set. `lo template ls` prints it.
- To use a template, run `lo new <name> --template <t> <service>=<your-branch>`, then `lo up <name>`. To select the
  branch of each repo with one word, use `--match <word>`. A repo that has no such branch takes the branch of the
  template, and `lo new` prints a warning that names it. If the warning says `any repo`, check the word.
  `lo new` also takes `--env`, `--share`, `--own` and `--isolation`. See `lo new --help`.
- To see what `lo new` and `lo up` need before you run them, add `--dry-run --json` to `lo new`. It changes nothing.
  If `ready` is false, `problems` lists what is missing, such as a program or a secret. Show the problems to the user.
  The output gives the paths of secrets and never the values.
- To check only the secrets, run `lo secret check --template <template> --json`. It exits with 1 if one is missing.
- To get only some services of a large template, add `--service <name>` for each to `lo new`. A service that
  you name runs on this machine, also when its template has a default remote. To keep it on the remote,
  add the pair `<service>=remote:<remote>`. A service that only comes along stays on its default remote. `lo ls <ws> --absent`
  lists the others, one on each line. `lo up <ws> --service <name>` adds one later and starts it, and `lo set <ws> <name>=<branch>`
  adds it on a branch. A workspace without a selection gets a service that is new in its template at the next `lo up`,
  with its worktree, or on its default remote. If a service needs one that the workspace does not have, `lo` refuses with `conflict` and names
  it. Run the command again with `--with-deps` to add it too, or with `--no-deps` to go on without it.
- To get the services of one job from more than one template, use a profile. `lo profiles` lists the profiles, and
  `lo profiles <profile>` shows its services and what they need. `lo new <name> --profile <profile> --up` makes and
  starts one workspace for each template: `<name>-<template>`, or `<name>` if there is only one template. All have the
  context `<name>`. A pair changes one service, for example `<service>=local` or `<service>=<your-branch>`.
  `lo up --context <name>` and `lo down --context <name>` start and stop all of them. `lo diff` and `lo restart`
  take `--context` too. The JSON of `lo new --profile` and of a command with `--context` is a list.
- A workspace can have a development context, such as a ticket key. `lo ls --json` shows it as `context`. `lo new
--context <name>` sets it, and `--match <word>` sets it to the word. `lo set <name> --context <name>` changes it, and
  an empty name clears it. A part with a source `context: same` reaches the workspace of the other template that has
  the same context.
- `lo new` prints each source with its ref, how lo selected it (`explicit`, `match` or `default`) and where lo found it:
  - `worktree`: a worktree has the branch. lo uses it in place and does not remove it.
  - `local`: a local branch that no worktree has. lo makes a worktree for it.
  - `origin`: the branch is on the remote. lo makes a worktree for it.
- To change the branch of a service in a workspace, run `lo set <name> <service>=<branch>`. lo keeps the data and
  restarts the service. It refuses if a worktree that it must replace holds unsaved work.
- `lo ls --json` also shows the status `done` for a oneshot service that ran to completion. A service that lists it in
  `depends_on` starts after it.
- `lo shared ls` lists the shared instances, which are services that some workspaces share (`--share`). `lo graph`
  shows which workspace reaches which service.

## Remotes and external parts

- A remote is a deployment off this machine. A service or a resource that has a `remote` in `lo ls --json` has no
  process here. Do not run `lo exec` or `lo logs` for it.
- A part in `external` has no service or resource in the template. It has a `status` and a `url`. It can also reach a
  service of a workspace of a different template: it then has `workspace`, `service` and `source`.
- A part with the status `unreachable` or `unresolved` has a `problem`. Tell the user.
- To select the source of a part, run `lo set <ws> <part>=workspace:<name>`, `<part>=remote:<name>` or
  `<part>=<url>`. Run `lo set <ws> <part>=auto` to follow the order of the template again. `pick` shows the selection.
- `lo up` starts the linked workspace if the part has `start: true`. `lo set` does the same. After
  `<part>=auto`, that workspace keeps running. If no service uses it, run `lo down` on it.
- A service with `changes` started with other values than its template gives it now. A change with the field
  `external.<part>` is a part that now resolves to a different source. Run `lo diff <ws>` to see the values. Run
  `lo restart <ws> --changed` to restart only the services with changes. A stopped service stays stopped. For all the
  workspaces of a context, use `--context <name>` in place of `<ws>`.
- A service with `users` is in use by services of other workspaces.

## Run, read, test

- `lo up <ws>` starts all units and waits until each service is ready. Progress goes to stderr. If a unit fails,
  `lo up` exits with 1 and lists the unit in `failed`.
- localspace selects the host port of each service. A process reads it in `$PORT`. See `hostPort` in `lo ls --json`.
- If this machine has less free memory or disk than the workspace used on average, `lo up` refuses with `conflict`
  and tells which is short. Tell the user. Run `lo up <ws> --yes` only if the user agrees to start it anyway.
- If the template has domains that this machine does not answer, `lo new` and `lo up` refuse with `conflict` and name
  them. Tell the user. Run again with `--yes` only if the user agrees to add the domains.
- `lo env <ws> <service> --json` prints the resolved env of a service. It masks secrets.
- `lo logs <ws> [unit ...] -f --json` streams log lines, one JSON object for each line. Output that goes to a file has
  no color codes.
- `lo stats <ws> --json` shows the CPU and memory that each service and resource uses now.
- `lo runs <ws> <service>` lists the logs of earlier runs of the service. lo keeps a log each time the service starts
  again. Add a run ID to print one log. The log shows the reason for a crash.
- `lo restart <ws> --service <name>` stops and starts one service again.
- `lo commits <ws> <service> --json` shows the branch, the checkout, the unsaved work and the latest commits of a
  service.
- `lo exec <ws> <service> -- <command> [args ...]` runs your tests in the directory of the service with its env, or in
  its container. lo exits with the exit code of the command.
- A test run can leave untracked files in the checkout, such as `__pycache__`. `lo rm` counts them as unsaved work.
  Delete them, or add them to `.gitignore`, before you run `lo rm`.
- `lo db reset <ws> <resource> --yes` makes a database again from its seed. Use it when your migrations must start
  from a clean state.
- `lo snapshot <ws> [name]` saves the data of the resources, for example before a migration. The resources must run.
  `lo snapshot ls [ws]` lists the snapshots. `lo restore <ws> <name> [resource ...] --yes` puts the data back. The
  services that use the resources stop and start again. `lo rm` deletes the snapshots of the workspace.
- `lo down <ws>` stops all units. It keeps the worktrees and the data.
- `lo down <ws>` and `lo rm <ws>` refuse with `conflict` while a running service of a different workspace uses
  `<ws>`. The message names those services. Stop those workspaces first. The services that use `<ws>` fail when it
  stops.

## Clean up safely

- `lo rm <ws>` stops the workspace if it runs. It refuses if a worktree that lo made holds uncommitted or unpushed
  work, and it lists that work. Commit and push, then run `lo rm` again. If the repository has no remote, you cannot
  push: tell the user, and run `lo rm --force` only if the user agrees.
- Two workspaces on the same branch of a repository run from one worktree. If a different workspace uses the worktree,
  `lo rm` and `lo set` keep it and print a warning that names the users. Do not delete that directory.
- These flags skip a refusal. Use them only after the user agrees:
  - `lo rm --force` deletes unsaved work.
  - `lo set --force` replaces a worktree that holds unsaved work.
  - `lo down --force` stops a workspace that other workspaces use.
- Do not remove a worktree that localspace did not make. lo does not touch your worktrees.
