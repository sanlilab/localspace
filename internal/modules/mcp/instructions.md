localspace runs isolated copies of a multi-repository system on this machine. Each copy is a workspace with separate
sources, ports, databases and env. Use a workspace to run and test your change. Your change does not collide with other
agents.

- Find your workspace with `workspaces`.
- If you work in a git worktree of a repository with `.localspace.yaml`, call `up` with `dir` set to the worktree. It
  makes and starts the workspace with the name of your branch, and it runs your worktree in place.
- In all other cases, call `new_workspace` from a template with your branch, then call `up`.
- `up` waits until each service is ready. A unit in `failed` did not start. Read its output with `logs`. If it crashed,
  read `log_runs`.
- `up` refuses and starts nothing if this machine has less free memory or disk than the workspace used on average.
  Show the message to the user and tell the user to decide if the workspace must start anyway. Call `up` again with
  `anyway: true` only if the user agrees.
- `new_workspace` and `up` refuse if the template wants localspace to answer a domain that this machine does not answer.
  Show the message to the user. Do not add the domain yourself. Call again after the user adds it.
- A remote is a deployment off this machine, for example a copy on staging. A service or a resource can use one.
  localspace does not start or stop it, and `exec` and `logs` do not work for it. The unit has a `remote` in the JSON
  of the workspace. To use one, give `remote:<name>` or a URL in `picks` of `new_workspace` or `set`.
- The workspace JSON has `external` if the template lists parts that are external to the workspace and that have no
  service or resource. Each part has a `status`. A remote has a `url`. A part can also reach a service of a workspace
  of a different template: it has `workspace`, `service` and `source`. A status of `unreachable` or `unresolved` has a
  `problem`. Show it to the user.
- To select the source of a part, give `workspace:<name>`, `remote:<name>` or a URL in `picks` of `new_workspace` or
  `set`. Give `auto` to follow the order of the template again.
- A service with `restartFor` reads a part that now resolves to a different source. Call `restart` to use it. A
  service with `users` is in use by services of other workspaces.
- `up` starts the workspace that a part reaches if the part has `start: true`. It makes the workspace if the part has
  `create: true`.
- `down` and `remove_workspace` refuse with `conflict` while a running service of a different workspace uses the
  workspace. Show the message to the user. Call `down` with `force: true` only if the user agrees.
- To write or change a template, or the `.localspace.yaml` of a repository, read the guide that the command
  `lo skill template` prints. Check a template with `validate_template`. It lists problems with a line and a column.
- Run tests with `exec` in the service. The command has the env and the directory of the service, or it runs in the
  container of the service.
- If a call fails, it returns {"error": {"code", "message"}}. These are the codes:
  - `invalid`: correct the arguments.
  - `not_found`: find the name with `workspaces`.
  - `conflict`: the state refuses the call. Read the message. Do not work around it.
  - `unavailable`: Docker, a git remote or a plugin is down. Report it.
- `remove_workspace` refuses if a worktree that it made holds uncommitted or unpushed work. Commit and push first. Do
  not delete a worktree that localspace did not make.
