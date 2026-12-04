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
- A service or a resource with a `remote` runs elsewhere, for example on staging. localspace does not start or stop it,
  and `exec` and `logs` do not work for it. To use one, give `remote:<name>` or a URL in `picks` of `new_workspace` or
  `set`.
- Run tests with `exec` in the service. The command has the env and the directory of the service, or it runs in the
  container of the service.
- If a call fails, it returns {"error": {"code", "message"}}. These are the codes:
  - `invalid`: correct the arguments.
  - `not_found`: find the name with `workspaces`.
  - `conflict`: the state refuses the call. Read the message. Do not work around it.
  - `unavailable`: Docker, a git remote or a plugin is down. Report it.
- `remove_workspace` refuses if a worktree that it made holds uncommitted or unpushed work. Commit and push first. Do
  not delete a worktree that localspace did not make.
