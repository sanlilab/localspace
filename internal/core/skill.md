# localspace for coding agents

localspace (`lo`) runs isolated copies of a multi-repository system on this machine. Each copy is a workspace with
its own sources, ports, databases and env. Use it to run and test your change without colliding with other agents.

If your client has lo's MCP server (`lo mcp`), its tools do the same as the commands below, with checked arguments.

Every command takes `--json`; read stdout as JSON. A refusal exits non-zero and prints
`{"error": {"code": ..., "message": ...}}`. Codes:

| Code | Meaning | What to do |
| --- | --- | --- |
| `invalid` | The request or the template is wrong | Fix the arguments or the template |
| `not_found` | No such workspace, template, service or resource | Check the name with `lo ls --json` |
| `conflict` | State refuses it: a name taken, unsaved work, a busy workspace | Read the message; do not force |
| `unavailable` | Docker, a git remote or a plugin is down | Report it; retry later |

## Find your workspace

- `lo ls --json` lists every workspace: `name`, `status`, `sources` (each with `path`, the checkout it runs from),
  `services` (with `hostPort` and `publicUrl`) and `resources`.
- Working in a git worktree of a repository that has `.localspace.yaml`: run `lo up` there with no name. It creates
  and starts the workspace named after your branch (`feature/x` becomes `feature-x`) and runs your worktree in place.
- A workspace from a template: `lo new <name> --template <t> <service>=<your-branch>`, then `lo up <name>`. A branch
  already checked out in your worktree is used in place.

## Run, read, test

- `lo up <ws>` starts everything and waits until each service is ready; progress goes to stderr. Exit 1 lists the
  units that failed in `failed`.
- When this machine has less free memory or disk than the workspace used on average, `lo up` refuses with
  `conflict` and says what is short. Ask the user; run `lo up <ws> --yes` only if they agree to start it anyway.
- `lo env <ws> <service> --json` prints a service's resolved env (secrets masked).
- `lo logs <ws> [service ...] -f --json` streams log lines as one JSON object per line.
- `lo stats <ws> --json` shows the CPU and memory each of its services and resources uses now.
- `lo runs <ws> <service>` lists the logs of the service's earlier runs (kept each time it starts again); add a run
  ID to print one, which shows why a run crashed.
- `lo restart <ws> --service <name>` stops and starts one service again.
- `lo commits <ws> <service> --json` shows the branch, checkout, unsaved work and latest commits a service runs.
- `lo exec <ws> <service> -- <command> [args ...]` runs your tests in the service's directory with its env, or inside
  its container; lo exits with the command's exit code. `lo logs` output piped into a file has no color codes.
- `lo db reset <ws> <resource> --yes` re-creates a database from its seed when your migrations need a clean start.
- `lo down <ws>` stops everything and keeps worktrees and data.

## Clean up safely

- `lo rm <ws>` refuses while a worktree it created has uncommitted or unpushed work, and lists it. Commit and push,
  then run it again.
- Never run `lo rm --force`: it deletes unsaved work. Never remove a worktree localspace did not create; it never
  touches yours.
