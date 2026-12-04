# localspace for coding agents

localspace (`lo`) runs isolated copies of a multi-repository system on this machine. Each copy is a workspace with
separate sources, ports, databases and env. Use a workspace to run and test your change. Your change does not collide
with other agents.

If your client has the MCP server of lo (`lo mcp`), its tools do the same as the commands below. The tools check the
arguments.

To write or change a template, or the `.localspace.yaml` of a repository, run `lo skill template`. It prints a second
guide for that work.

Each command takes `--json`. Read stdout as JSON. If lo refuses a command, it exits with a non-zero code and prints
`{"error": {"code": ..., "message": ...}}`. These are the codes:

| Code | Meaning | Action |
| --- | --- | --- |
| `invalid` | The request or the template is incorrect | Correct the arguments or the template |
| `not_found` | There is no such workspace, template, service or resource | Find the name with `lo ls --json` |
| `conflict` | The state refuses the request: a name is in use, there is unsaved work, or the workspace is busy | Read the message. Do not force it |
| `unavailable` | Docker, a git remote or a plugin is down | Report it. Try again after some time |

## Find your workspace

- `lo ls --json` lists all workspaces. A workspace has `name`, `status`, `sources`, `services`, `resources` and, if the
  template has parts external to the workspace, `external`. Each source has a `path`, which is the checkout that it runs
  from. Each service has `hostPort` and `publicUrl`.
- If you work in a git worktree of a repository with `.localspace.yaml`, run `lo up` there with no name. It makes and
  starts the workspace with the name of your branch (`feature/x` becomes `feature-x`). It runs your worktree in place.
- To use a template, run `lo new <name> --template <t> <service>=<your-branch>`, then `lo up <name>`. If your
  worktree is on that branch, lo uses the worktree in place.
- To change the branch of a service in a workspace, run `lo set <name> <service>=<branch>`. lo keeps the data and
  restarts the service. It refuses if a worktree that it must replace holds unsaved work.
- A remote is a deployment off this machine, such as a copy on staging. A service or a resource can use one. lo does
  not start or stop it. A service or a resource with a `remote` in `lo ls --json` has no process on this machine. Do
  not run `lo exec` or `lo logs` for it. To use one, add `<service>=remote:<name>` or `<service>=<url>` to `lo new` or
  `lo set`.
- A part in `external` is a part that the services use and that has no service or resource in the template. It has a
  `status`. If it is a remote, it has a `url`. The status is `reachable` or `unreachable` if the remote has a check,
  if not `remote`.
- A part can also reach a service of a workspace of a different template on this machine. It then has `workspace` and
  `service`, and its status is the status of that service. `source` is the source that won: `workspace:<name>`,
  `remote:<name>` or a URL. `pick` is the choice that someone made for the workspace. It is empty if the part follows
  the order of the template.
- A part with the status `unreachable` or `unresolved` has a `problem`. Tell the user.
- To select the source of a part, run `lo set <ws> <part>=workspace:<name>`, `<part>=remote:<name>` or `<part>=<url>`.
  Run `lo set <ws> <part>=auto` to follow the order of the template again. lo restarts the services that read the part.
- `lo up` starts the linked workspace if the part has `start: true`. It makes the workspace if the part has
  `create: true`. If that workspace does not start, `lo up` reports the part as failed, and the services that have
  it in `depends_on` do not start.
- A service with `restartFor` in `lo ls --json` reads a part that now resolves to a different source. Run
  `lo restart <ws> --service <name>` to use the new source. The output of `lo up` shows `(restart for <part>)`.
- A service with `users` is in use. Each user has `workspace`, `service`, `part` and `running`. These are services
  of other workspaces that reach it.

## Run, read, test

- `lo up <ws>` starts all units and waits until each service is ready. Progress goes to stderr. If a unit fails,
  `lo up` exits with 1 and lists the unit in `failed`.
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
- `lo db reset <ws> <resource> --yes` makes a database again from its seed. Use it when your migrations must start
  from a clean state.
- `lo down <ws>` stops all units. It keeps the worktrees and the data.
- `lo down <ws>` and `lo rm <ws>` refuse with `conflict` while a running service of a different workspace uses
  `<ws>`. The message names those services. Stop those workspaces first. Do not run `lo down <ws> --force` unless the
  user agrees. The services that use `<ws>` fail when it stops.

## Clean up safely

- `lo rm <ws>` refuses if a worktree that lo made holds uncommitted or unpushed work, and it lists that work. Commit and
  push, then run `lo rm` again.
- Do not run `lo rm --force`. It deletes unsaved work. Do not remove a worktree that localspace did not make. lo does
  not touch your worktrees.
