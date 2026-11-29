localspace runs isolated copies of a multi-repository system on this machine. Each copy is a workspace with its own
sources, ports, databases and env; use one to run and test your change without colliding with other agents.

- Find your workspace with `workspaces`. Working in a git worktree of a repository that has `.localspace.yaml`, call
  `up` with `dir` set to the worktree: it creates and starts the workspace named after your branch and runs your
  worktree in place. Otherwise `new_workspace` from a template with your branch, then `up`.
- `up` waits until every service is ready; units in `failed` did not start, so read them with `logs` and, for a
  crash, `log_runs`.
- `up` refuses, starting nothing, when this machine has less free memory or disk than the workspace used on average
  before. Show the user its message and ask whether to start anyway; call `up` again with `anyway: true` only when
  they agree.
- Run tests with `exec` in the service: it has the service's env and directory, or runs inside its container.
- A failed call returns {"error": {"code", "message"}}. `invalid`: fix the arguments; `not_found`: check the name with
  `workspaces`; `conflict`: the state refuses it, read the message and do not work around it; `unavailable`: Docker,
  a git remote or a plugin is down, report it.
- `remove_workspace` refuses while a worktree it created holds uncommitted or unpushed work. Commit and push first;
  never delete a worktree localspace did not create.
