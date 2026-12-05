---
title: Debug a workspace
description: Find the cause when a service does not start or does not work, with the logs, the environment, the commits and the checks of lo.
---

A workspace can fail in different ways. A service can crash, a reference can have an incorrect value, or the machine can be short of memory. This guide gives the commands that find the cause. Use the sections in the order that they have here.

Each command takes `--json`, which prints the result as JSON. A coding agent can use it. See [coding agents](/localspace/guides/coding-agents/).

## See the state of the workspaces

1. Run `lo ls`. The table shows the status of each workspace and how many services run, for example `2/3 running`.
2. If `lo up` fails, read its output. After the status, it prints one line for each unit that failed:

   ```text
   failed: booking (lo logs shop-a booking)
   ```

   The line gives the command that shows the log of the unit. `lo up` exits with the code 1 when a unit fails.

The services and resources of a workspace are its units. The names of the units are the names in the template.

## Keep a service running

A service can exit, or it can stay up and stop answering. Two fields of the template handle this. `restart: on-failure` starts a service again when it exits. `health: /health` checks a service while it runs. See [restart](/localspace/reference/template/#restart) and [health](/localspace/reference/template/#health).

A supervisor does this work. One supervisor runs on a machine, and these start it:

- `lo ui` starts it with the dashboard.
- `lo mcp` starts it while a coding agent is connected, if no supervisor runs.
- `lo supervise` runs it in a terminal.
- `lo supervise --install` installs it as a service of your login. The service starts when you log in and starts again when it exits.

The service is a launchd agent on macOS and a systemd user unit on Linux. Windows has no login service, so run `lo supervise` in a terminal there. `lo supervise --uninstall` removes the service. `lo setup` also offers to install it, and the **Supervisor** page of the dashboard has a switch for it.

The supervisor also watches the shared instances. A service of a shared instance follows the `restart`, `health` and `limits` of the template service that it runs. The events go to the history of the shared instance.

If a supervisor stops, a different one takes over in 30 seconds. `lo up` and `lo restart` show a warning when a service has `restart` or `health` and no supervisor runs.

A service can also use too much memory. Set `limits: {memory: 512m}` on the service. For a process, the supervisor stops the service when it goes over the limit. See [limits](/localspace/reference/template/#limits).

The supervisor shows a desktop notification when a service fails after its restarts, becomes unhealthy, goes over its memory limit, or is healthy again. It shows one notification for each event. macOS uses `osascript`. Linux uses `notify-send` when it is on the `PATH`, and shows nothing when it is not. To turn the notifications off, set `notify: {enabled: false}` in the [machine settings](/localspace/reference/config/#notify).

`lo ls <workspace>` shows the result in the status of the service:

```text
service api  process  running (unhealthy: GET http://127.0.0.1:20001/health: 503 Service Unavailable), restarted 2×
```

`lo ls` shows a workspace with an unhealthy service as `3/4 running, 1 unhealthy`. A service that exits too many times in the window gets the status `failed`. Read `lo logs` and `lo runs` to find the cause. A service that you stopped stays stopped.

## Read the logs

Run `lo logs <workspace>` to print the logs of all the units of the workspace. Name one or more units to print only their logs.

```sh
lo logs shop-a booking
lo logs shop-a booking customer-db -f
```

Each line starts with the name of the unit and a bar. Use these options:

- `-f` or `--follow` keeps printing new lines.
- `--json` prints one JSON object for each line, with the fields `unit` and `line`.

The output has no color codes when it goes to a file, to a pipe, or when `NO_COLOR` is set.

## Read the log of an earlier run

When a service starts again, localspace keeps the log of the run that ended. A service that crashed has its crash in that log. This is the best place to find the reason.

1. Run `lo runs <workspace> <unit>`. The table shows each earlier run with its ID, its start time, its end time and its size.
2. Run `lo runs <workspace> <unit> <run>` to print the log of one run.
3. Run `lo runs <workspace> <unit> --rm` to delete all the runs of the unit. Add a run ID to delete only that run.

localspace keeps up to 20 runs for each unit. Change this in the machine settings:

```yaml title="~/.localspace/config.yaml"
logs:
  history: true
  keep: 20
```

Set `history: false` to keep no earlier logs.

## Check the environment of a service

An incorrect value in the environment is a frequent cause of a crash. Run `lo env <workspace> <service>`. It prints each variable of the service with the values that the references gave. It masks the secrets. Add `--reveal` to print the secret values.

If a value comes from a `.env` file in the source, `lo doctor` can show the conflict. See the checks below.

## Compare a service with its template

A service reads its command, setup, env, ports and mounts when it starts. After you change the template or a secret, a service that runs keeps the earlier values. Run `lo diff <workspace>` to see them:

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

Each line gives a field with the value that the service started with and the value that it gets now. A secret shows only as changed, added or removed. Name services after the workspace to see only those. `lo diff` always exits with 0. It prints the same differences as `--json`.

Run `lo restart <workspace> --service <service>` to apply them. The dashboard shows the same in the Changes tab of the service. A service that does not run has no differences, because it reads the template when it starts.

`lo diff` compares the fields that the template, the secrets and the external parts give: the command, the setup, the env, the ports and the mounts. A command that discovery finds in the source is not one of these fields.

## Run a command in a service

Run `lo exec <workspace> <service> -- <command> [args ...]`. The command runs in the directory of the service with its environment. If the service runs as a container, the command runs in the container.

```sh
lo exec shop-a booking -- npm test
```

`lo exec` ends with the exit code of the command. Use it for tests or for a one-time check, such as a connection to the database.

## See the CPU and the memory

Run `lo stats`. It shows the CPU and the memory of the machine and of each engine. Then it shows the units that run, with their workspace. Add a workspace name to see only its units.

Use `lo stats` to find a unit that uses too much memory.

## Check the code of a service

If a service runs code that you do not know, find out where the code comes from.

- `lo commits <workspace> <service>` prints the repository, the ref and the checkout of the service. It lists the changes that are not saved elsewhere, and the latest commits. Use `-n <number>` to change the number of commits. The default is 20.
- `lo commit <workspace> <service> <sha>` prints one commit: its message, the files that it changed and its patch.

## See the references

Run `lo graph`. It prints each workspace and shared instance with its services and resources. Below each item, it gives the items that it references. The first line shows the proxy and the services that it serves. Use it to find a reference that goes to the incorrect unit.

The flow page of the dashboard shows the same graph.

## Open the code in an editor

1. Run `lo editors <workspace> <service>`. The list shows the editors, IDEs, file managers and terminals on your machine. The suggested IDE has a mark.
2. Run `lo edit <workspace> <service>`. It opens the directory of the service in the suggested IDE.
3. To use a different app, add its ID: `lo edit <workspace> <service> --in <id>`.

## Run the checks of lo

Run `lo doctor`. It runs the checks of all the modules and prints `ok` or `FAIL` for each. It exits with the code 1 if a check fails. The checks include these items:

| Check       | It finds                                                                                                             |
| ----------- | -------------------------------------------------------------------------------------------------------------------- |
| `git`       | A missing `git`.                                                                                                     |
| `config`    | A machine settings file that has errors.                                                                             |
| `templates` | A template with problems. Run `lo template validate <template>` to see them.                                         |
| `worktrees` | A source of which the checkout is not on the disk.                                                                   |
| `env files` | A key in a `.env` or `.env.local` file that the workspace also sets. The application can read the value of the file. |
| `daemon`    | A Docker daemon that does not answer.                                                                                |
| `shell`     | A missing `/bin/sh`, which the `native` engine must have.                                                            |

## Start when the machine is short of memory

`lo up` compares the average memory and disk use of the workspace with the free memory and the free disk space of your machine. localspace takes the average from the earlier runs of the template. If your machine has less than the average, `lo up` stops before it starts a unit. The message gives the figures, for example:

```text
shop uses 3.2GiB of memory on average and 3GiB is free
```

In a terminal, `lo up` prompts you to start anyway. Type `y` to start. In a script, the command fails with the code `conflict`. Add `--yes` to start without the question:

```sh
lo up shop-a --yes
```

To stop this check, set `usage: {record: false}` in the machine settings. localspace then records no usage and does not prompt.

## Related

- [Public URLs](/localspace/guides/public-urls/) if a URL does not open.
- [Resources](/localspace/guides/resources/) if a database is empty or has errors.
- [Errors](/localspace/reference/errors/)
- [`lo logs`](/localspace/reference/cli/lo-logs/), [`lo runs`](/localspace/reference/cli/lo-runs/) and [`lo doctor`](/localspace/reference/cli/lo-doctor/)
