---
title: Use localspace with coding agents
description: Give a coding agent its own workspace through the lo skill guide or the lo MCP server.
---

A coding agent can run and test its change in a workspace. The workspace has its own ports, databases, and environment variables, so the agent does not collide with you or with other agents.

localspace gives an agent two ways to work:

- `lo skill` prints a guide. The agent reads it and runs `lo` commands.
- `lo mcp` is an MCP server. The agent calls the operations of localspace as tools, and each tool checks its arguments. The `guide` tool returns the same guide.

You can use both together.

## Give the guide to the agent

1. To read the guide yourself, run `lo skill`.
2. Tell the agent to run `lo skill` before it uses localspace.

The guide explains how the agent finds its workspace, starts it, reads logs, runs tests, and cleans up. It also shows where the templates are, how to select branches with `--match`, and what each `--force` does. `lo skill --json` prints the same text in the `markdown` field.

An agent that uses MCP has no shell to run `lo skill` in. The server tells it to call the `guide` tool before it uses localspace.

## Give the template guide to the agent

An agent can also write or change a template, or the `.localspace.yaml` file of a repository. For this work, `lo skill template` prints a second guide.

1. To read the guide yourself, run `lo skill template`.
2. Tell the agent to run `lo skill template` before it writes a template.

The guide explains where templates live, which fields the file has, and how references are written, with short examples. It tells the agent to check the file with `lo template validate <name>` and to read the [template reference](/localspace/reference/template/) for all fields. `lo skill template --json` prints the text in the `markdown` field. An unknown topic fails with the code `invalid`.

An agent that uses MCP calls the `guide` tool with `topic` set to `template`. The `templates` tool checks a template with `template`, or the `.localspace.yaml` of a repository with `dir`. In the CLI, the agent runs `lo template validate <name>` or `lo template validate <path>`.

## Turn on the MCP server

The MCP server is off by default. It lets an agent start and stop workspaces and run commands in services, so you decide whether to give agents that power. While the server is off, `lo mcp` stops and prints an error.

To turn the server on, use one of these two ways:

- Open the dashboard, go to **Settings** and **MCP**, and turn on **Serve coding agents**.
- Add this to `config.yaml`:

```yaml title="~/.localspace/config.yaml"
mcp:
  enabled: true
```

To turn the server off, use the same switch. Sessions that are running at that moment refuse every call immediately.

## Register the server in the agent

The agent starts `lo mcp` for each session, as a stdio server. You register the command once. While a session runs, `lo mcp` also starts the [supervisor](/localspace/guides/debug/#keep-a-service-running) if no supervisor is running.

1. Run the command for your agent:

   ```sh
   claude mcp add --scope user localspace -- lo mcp    # Claude Code
   codex mcp add localspace -- lo mcp                  # Codex
   ```

2. Start a new session of the agent.

Other clients, such as Cursor, read a JSON file. Add the server there:

```json title="mcp.json"
{
  "mcpServers": {
    "localspace": { "command": "lo", "args": ["mcp"] }
  }
}
```

If the client does not get the `PATH` of your shell, write the full path of `lo` in `command`. The **MCP** section of the dashboard shows the commands with the full path of your `lo`.

## Work in worktree mode

Worktree mode is the shortest path for an agent. The agent works in a git worktree of a repository that has a `.localspace.yaml` file.

1. In the worktree, run `lo up`, or call the `up` tool with `dir` set to the worktree.
2. localspace creates a workspace named after the branch. `feature/x` becomes `feature-x`.
3. The workspace runs the code of the worktree in place. It does not copy the code.

If the repository has no `.localspace.yaml`, the agent creates a workspace from a template. It runs `lo new <name> --template <template> <service>=<branch>` and then `lo up <name>`. The matching tools are `new_workspace` and `up`. See [branches](/localspace/guides/branches/) and [templates](/localspace/guides/templates/).

## Run and test

In a work cycle, the agent uses these commands and tools:

| Task                        | Command                | Tool                           |
| --------------------------- | ---------------------- | ------------------------------ |
| Read the guide              | `lo skill`             | `guide`                        |
| Find the workspace          | `lo ls --json`         | `workspaces`                   |
| Create the ones for a job   | `lo new --profile`     | `new_workspace` with `profile` |
| See what a new one needs    | `lo new --dry-run`     | `new_workspace_plan`           |
| Start it                    | `lo up`                | `up`                           |
| Read the logs               | `lo logs`              | `logs`                         |
| Find the reason for a crash | `lo runs`              | `logs` with `runs`             |
| Apply a changed template    | `lo restart --changed` | `restart`                      |
| Run the tests               | `lo exec`              | `exec`                         |
| Reset a database            | `lo db reset`          | `db_reset`                     |
| Save the data               | `lo snapshot`          | `snapshot`                     |
| Restore the data            | `lo restore`           | `db_reset` with `snapshot`     |
| Stop it                     | `lo down`              | `down`                         |

`up` waits until each service is ready. In the result, `failed` lists the units that did not start. A unit is a service or a resource server. For all tools, see [MCP tools](/localspace/reference/mcp/).

## Handle the start guard

If the machine has less free memory or disk than the workspace used on average, `up` refuses and starts nothing. This is the start guard. It prevents a start that would make the machine slow.

1. The agent shows the message to you. The message says which resource is short.
2. You decide whether the workspace must start anyway.
3. If you agree, the agent calls `up` again with `anyway: true`. In the CLI, the agent runs `lo up <workspace> --yes`.

The agent must not use `anyway` or `--yes` without your agreement. If localspace has no usage data, or if you turn off **Usage history**, the guard does not refuse.

## Handle errors

When a call fails, the tool result is an error. The CLI with `--json` prints the same text:

```json
{ "error": { "code": "conflict", "message": "..." } }
```

Each error has one of these codes:

| Code          | Meaning                                                       | What the agent does                                     |
| ------------- | ------------------------------------------------------------- | ------------------------------------------------------- |
| `invalid`     | The request or the template is incorrect.                     | Corrects the arguments or the template.                 |
| `not_found`   | The workspace, template, service, or resource does not exist. | Finds the name with `workspaces`.                       |
| `conflict`    | The state refuses the request.                                | Reads the message. It does not work around the refusal. |
| `unavailable` | Docker, a git remote, or a plugin is down.                    | Reports it.                                             |

For more, see [errors](/localspace/reference/errors/).

## Keep your work safe

The rules of localspace protect unsaved work, and they apply to agents too.

- `remove_workspace` and `lo rm` refuse if a worktree that localspace created holds uncommitted or unpushed work. The agent must commit and push, then call again.
- localspace does not touch a worktree that it did not create. An agent must not remove such a worktree.
- Each `--force` deletes or breaks something. The guide tells the agent to run it only after you agree.
- The only MCP tool with a force option is `down`. It stops a workspace that other workspaces use. `remove_workspace` and `set` have no force option.
- A test run can leave untracked files in a checkout, such as `__pycache__`. `lo rm` counts them as unsaved work, so the agent deletes them first.
- The `service` tool masks the values of secrets in the environment variables that it returns.
- Each tool has an effect: it reads, it changes, or it destroys. The client uses the effect to prompt you before it calls a tool that can lose data.

:::caution
Do not give an agent permission to run `lo rm --force`. It deletes work that you did not push.
:::

## Plugin tools

A plugin can add tools to the MCP server. They appear in the list in the **MCP** section, with the name of the plugin. If you install a plugin while a session runs, its tools are available from the next session. See [write a plugin](/localspace/plugins/write/).

## Related

- [MCP tools](/localspace/reference/mcp/)
- [`lo mcp`](/localspace/reference/cli/lo-mcp/) and [`lo skill`](/localspace/reference/cli/lo-skill/)
- [Safety](/localspace/concepts/safety/)
