localspace runs isolated copies of a multi-repository system on this machine. Each copy is a workspace with separate
sources, ports, databases and env. Use a workspace to run and test your change. Your change does not collide with other
agents.

- Call `guide` one time before you use localspace. It returns the full guide for agents, with the rules of the
  commands. Call `guide` with `topic` set to `template` before you write or change a template.
- Find your workspace with `workspaces`.
- If you work in a git worktree of a repository with `.localspace.yaml`, call `up` with `dir` set to the worktree. It
  makes and starts the workspace with the name of your branch, and it runs your worktree in place.
- In all other cases, call `new_workspace` from a template with your branch, then call `up`. `templates` lists the
  templates. To select the branch of each repo with one word, give `match`. `new_workspace` also takes `env`, `share`,
  `own` and `isolation`.
- A profile is a set of services for one job, of one or more templates. `profiles` lists the profiles. With `profile`,
  it also shows the services and resources that those services need. To get them, give `profile` to `new_workspace` in
  place of `template`. The call makes one workspace for each template, and `name` is the context of all of them. Then
  call `up` with `context`.
- `new_workspace_plan` takes the arguments of `new_workspace` except `name` and `profile`, and changes nothing. If
  `ready` is false, `problems` lists what this machine does not have. Show it to the user.
- `up` waits until each service is ready. A unit in `failed` did not start. Read its output with `logs`. If it crashed,
  call `logs` with `runs: true` and the unit. A oneshot service that completed has the status `done`.
- A service with `health` in its template has `health` in the JSON of the workspace: `healthy` or `unhealthy`, and
  `healthReason` gives the reason. `restarts` is how many times localspace started the service again after it
  exited. A service that keeps exiting gets the status `failed`. Something must run `lo ui`, `lo supervise` or `lo mcp`
  for this to work.
- `up` refuses and starts nothing if a process service must have a program, a library or a version that this machine
  does not have. The message lists each missing item with a hint. Show it to the user. Do not install system programs
  yourself.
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
- A workspace can have a `context`, such as a ticket key. A part with a source `context: same` reaches the workspace
  of the other template that has the same context. Give `context` to `new_workspace`, or to `set` to change it. An
  empty `context` clears it.
- `up` and `set` start the workspace that a part reaches if the part has `start: true`. After `auto`, that workspace
  keeps running. If no service uses it, call `down` on it.
- A service with `changes` started with other values than its template gives it now. Each change has a `field`, the
  value it `was` and the value it has `now`. A secret shows as masked. A change with the field `external.<part>` is a
  part that now resolves to a different source. Call `restart` to apply the changes. A service with `users` is in use
  by services of other workspaces.
- `down` and `remove_workspace` refuse with `conflict` while a running service of a different workspace uses the
  workspace. Show the message to the user. Call `down` with `force: true` only if the user agrees.
- Check a template with `templates`. Give `template` for a template, or `dir` for a repository with
  `.localspace.yaml`. It lists problems with a line and a column.
- Save the data of the resources of a workspace with `snapshot`, for example before a migration. The resources must
  run. `workspaces` with `snapshots: true` lists the snapshots. `db_reset` with `snapshot` restores a resource from one,
  and it replaces the data of the resource.
- Run tests with `exec` in the service. The command has the env and the directory of the service, or it runs in the
  container of the service. A test run can leave untracked files, such as `__pycache__`. `remove_workspace` counts them
  as unsaved work, so delete them first.
- If a call fails, it returns {"error": {"code", "message"}}. These are the codes:
  - `invalid`: correct the arguments.
  - `not_found`: find the name with `workspaces`.
  - `conflict`: the state refuses the call. Read the message. Do not work around it.
  - `unavailable`: Docker, a git remote or a plugin is down. Report it.
- `remove_workspace` refuses if a worktree that it made holds uncommitted or unpushed work. Commit and push first. Do
  not delete a worktree that localspace did not make.
- A force option deletes or breaks something. Use it only after the user agrees.
