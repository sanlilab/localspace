---
title: Debug a workspace
description: Find the cause when a service does not start or does not work, using the logs, the environment, the commits, and the checks of lo.
---

A workspace can fail in several ways. A service can crash, a reference can have the wrong value, or the machine can run short of memory. This guide lists the commands that help you find the cause. Work through the sections in order.

The guide uses the word unit for a service or a resource of a workspace. The names of the units are the names in the template.

Each command accepts `--json`, which prints the result as JSON, so a coding agent can use it. See [coding agents](/localspace/guides/coding-agents/).

## See the state of the workspaces

1. Run `lo ls`. The table shows the status of each workspace and how many of its services are running, for example `2/3 running`.
2. If `lo up` fails, read its output. After the status, it prints one line for each unit that failed:

   ```text
   failed: booking (lo logs shop-a booking)
   ```

   The line includes the command that shows the log of the unit. When a unit fails, `lo up` exits with code 1.

## Keep a service running

A service can exit, or it can stay up and stop answering. Two fields of the template handle these cases:

- `restart: on-failure` starts a service again when it exits. See [restart](/localspace/reference/template/#restart).
- `health: /health` checks a service while it runs. See [health](/localspace/reference/template/#health).

### The supervisor

A program called the supervisor does this work. One supervisor runs on a machine, and you can start it in these ways:

- `lo ui` starts it together with the dashboard.
- `lo mcp` starts it while a coding agent is connected, if no supervisor is running.
- `lo supervise` runs it in a terminal.
- `lo supervise --install` installs it as a login service. The service starts when you log in, and starts again if it exits.

The login service is a launchd agent on macOS and a systemd user unit on Linux. It writes the output of the supervisor to `logs/supervise.log` in the localspace home. Windows has no login service, so run `lo supervise` in a terminal there. To remove the service, run `lo supervise --uninstall`. `lo setup` also offers to install it, and the **Supervisor** section of **Settings** in the dashboard has a switch for it.

The supervisor also watches the shared instances. A service of a shared instance follows the `restart`, `health`, and `limits` of the template service that it runs. Its events go to the history of the shared instance.

If a supervisor stops, another one takes over within 30 seconds. If a service has `restart` or `health` and no supervisor is running, `lo up` and `lo restart` show a warning.

### Memory limits and notifications

A service can also use too much memory. To limit it, set `limits: {memory: 512m}` on the service. For a process, the supervisor stops the service when it goes over the limit. See [limits](/localspace/reference/template/#limits).

The supervisor shows a desktop notification when a service fails after its restarts, becomes unhealthy, goes over its memory limit, or is healthy again. It shows one notification for each event. macOS uses `osascript`. Linux uses `notify-send` if it is on the `PATH`, and shows nothing if it is not. To turn the notifications off, set `notify: {enabled: false}` in the [machine settings](/localspace/reference/config/#notify).

### What the status shows

`lo ls <workspace>` shows the result in the status of the service:

```text
service api  process  running (unhealthy: GET http://127.0.0.1:20001/health: 503 Service Unavailable), restarted 2×
```

`lo ls` shows a workspace with an unhealthy service as `3/4 running, 1 unhealthy`. A service that exits too many times in the window gets the status `failed`. To find the cause, read `lo logs` and `lo runs`. A service that you stopped stays stopped.

## Read the logs

To print the logs of all the units of a workspace, run `lo logs <workspace>`. To print only the logs of some units, name them.

```sh
lo logs shop-a booking
lo logs shop-a booking customer-db -f
```

Each line starts with the name of the unit and a bar. The command has these options:

- `-f` or `--follow` keeps printing new lines.
- `--json` prints one JSON object for each line, with the fields `unit` and `line`.

The output has no color codes when it goes to a file or a pipe, or when `NO_COLOR` is set.

## Read the log of an earlier run

When a service starts again, localspace keeps the log of the run that ended. If the service crashed, the crash is in that log, so this is the best place to find the reason.

1. Run `lo runs <workspace> <unit>`. The table shows each earlier run with its ID, start time, end time, and size.
2. To print the log of one run, run `lo runs <workspace> <unit> <run>`.
3. To delete all the runs of the unit, run `lo runs <workspace> <unit> --rm`. To delete only one run, add its run ID.

localspace keeps up to 20 runs for each unit. To change this number, edit the machine settings:

```yaml title="~/.localspace/config.yaml"
logs:
  history: true
  keep: 20
```

To keep no earlier logs, set `history: false`.

## Check the environment of a service

A wrong value in the environment is a common cause of a crash. To see the environment, run `lo env <workspace> <service>`. The command prints each variable of the service with the value that its references resolved to. It masks secrets. To print the secret values, add `--reveal`.

If a value comes from a `.env` file in the checkout of the service, `lo doctor` can show the conflict. See [Run the checks of lo](#run-the-checks-of-lo).

## Compare a service with its template

A service reads its command, setup, env, ports, and mounts when it starts. After you change the template or a secret, a running service keeps the earlier values. To see the differences, run `lo diff <workspace>`:

```sh
lo diff shop-a
```

```text
booking
  command: "npm start" -> "npm run dev"
  env.API_KEY: changed (secret)
  env.MODE: "dev" -> "prod"

A restart changes: booking
```

Each line shows a field, the value that the service started with, and the value that it would get now. A secret shows only as changed, added, or removed. To see only some services, name them after the workspace. `lo diff` always exits with 0. With `--json`, it prints the same differences as JSON.

To compare all the workspaces of a development context, such as the ones of a profile, run `lo diff --context <context>`. It shows each service with its workspace, such as `shop-a-backend/payment`.

To apply the differences, run `lo restart <workspace> --changed`. See [Restart only what changed](#restart-only-what-changed). The dashboard shows the same differences in the Changes tab of the service. A stopped service has no differences, because it reads the template when it starts.

`lo diff` compares the fields that come from the template, the secrets, and the external parts: the command, the setup, the env, the ports, and the mounts. An external part is something that the services use but that lives outside the workspace. A command that localspace discovers in the code of the service is not one of these fields.

## Restart only what changed

To restart the services that `lo diff` lists, and no others, run `lo restart` with `--changed`:

```sh
lo restart shop-a --changed
```

- A stopped service stays stopped, even if a service that restarts depends on it.
- A change in the code of a service does not count. To restart a service after you change its code, name it with `--service`.
- A service that cannot start again now keeps running with its earlier values. For example, a service that uses an external part cannot start while that part does not run. A warning tells the reason.
- Shared instances do not restart.

To do this in all the workspaces of a development context, use `--context`:

```sh
lo restart --context shop-a --changed
```

`lo` goes through the workspaces in the order that `lo up --context` starts them, so a backend comes before the frontend that uses it. Without `--changed`, all the services of these workspaces restart.

If nothing changed, the command restarts nothing.

## Run a command in a service

Run `lo exec <workspace> <service> -- <command> [args ...]`. The command runs in the directory of the service with its environment. If the service runs as a container, the command runs in the container.

```sh
lo exec shop-a booking -- npm test
```

`lo exec` exits with the exit code of the command. Use it for tests or for a single check, such as a connection to the database.

## See the CPU and the memory

Run `lo stats`. The command shows the CPU and memory use of the machine and of each engine, which is the part of localspace that runs services as processes or containers. It then lists the running units with their workspace. To see only the units of one workspace, add its name.

Use `lo stats` to find a unit that uses too much memory.

## Check the code of a service

If a service runs code that you do not recognize, find out where the code comes from with these commands:

- `lo commits <workspace> <service>` prints the repository, the ref, and the checkout of the service. It lists the changes that are not saved elsewhere, and the latest commits. To change the number of commits, use `-n <number>`. The default is 20.
- `lo commit <workspace> <service> <sha>` prints one commit: its message, the files that it changed, and its patch.

## See the references

Run `lo graph`. The command prints each workspace and shared instance with its services and resources. Below each service or resource, it lists what that service or resource references. The first line shows the proxy and the services that it serves. Use the graph to find a reference that points to the wrong unit.

The flow page of the dashboard shows the same graph.

## Open the code in an editor

1. Run `lo editors <workspace> <service>`. The list shows the editors, IDEs, file managers, and terminals on your machine. The suggested IDE is marked.
2. Run `lo edit <workspace> <service>`. The command opens the directory of the service in the suggested IDE.
3. To use another app, add its ID: `lo edit <workspace> <service> --in <id>`.

## Run the checks of lo

Run `lo doctor`. The command runs the checks of all the modules and prints `ok` or `FAIL` for each. If a check fails, it exits with code 1. The checks include these:

| Check         | What it finds                                                                                                                                                                      |
| ------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `git`         | A missing `git`.                                                                                                                                                                   |
| `config`      | A machine settings file that has errors.                                                                                                                                           |
| `templates`   | A template with problems. Run `lo template validate <template>` to see them.                                                                                                       |
| `worktrees`   | A source whose checkout is missing from the disk. A source is the branch or checkout that a repository of a workspace runs from.                                                   |
| `env files`   | A key in a `.env` or `.env.local` file that the workspace also sets. The application can end up reading the value from the file.                                                   |
| `daemon`      | A Docker daemon that does not answer.                                                                                                                                              |
| `plugins`     | A plugin that `lo` does not use, with the reason. For example, the plugin is broken, or it claims a name that `lo` or another plugin has. To remove it, run `lo plugin rm <name>`. |
| `permissions` | A `secrets/` directory that other users can read. The message gives the `chmod` command that fixes it.                                                                             |
| `psql`        | A missing `psql` when the `postgres` resources use a server of your own. localspace needs `psql` to load the seeds there.                                                          |
| `shell`       | A missing `/bin/sh`, which the `native` engine needs.                                                                                                                              |

## Start when the machine is short of memory

`lo up` compares the average memory and disk use of the workspace with the free memory and free disk space of your machine. localspace calculates the average from earlier runs of the template. If your machine has less than the average, `lo up` stops before it starts any unit. The message shows the figures, for example:

```text
shop uses 3.2GiB of memory on average and 3GiB is free
```

In a terminal, `lo up` asks whether to start anyway. To start, type `y`. In a script, the command fails with the code `conflict`. To start without the question, add `--yes`:

```sh
lo up shop-a --yes
```

To turn this check off, set `usage: {record: false}` in the machine settings. localspace then records no usage and does not ask.

## Related

- [Public URLs](/localspace/guides/public-urls/) if a URL does not open.
- [Resources](/localspace/guides/resources/) if a database is empty or has errors.
- [Errors](/localspace/reference/errors/)
- [`lo logs`](/localspace/reference/cli/lo-logs/), [`lo runs`](/localspace/reference/cli/lo-runs/), and [`lo doctor`](/localspace/reference/cli/lo-doctor/)
