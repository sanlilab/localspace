---
title: Files and environment
description: The directories and files that localspace uses, the environment variables that lo reads, and the variables that localspace sets in services.
---

localspace keeps all its files in one directory, the localspace home. The files that you edit are there too. To see the paths on your machine, run [`lo about`](/localspace/reference/cli/lo-about/).

## The localspace home

The localspace home is `$LOCALSPACE_HOME`. If `LOCALSPACE_HOME` is not set, the home is `~/.localspace`. localspace creates the directory when it needs it, and only your user can read it.

The home contains the files that you edit:

| Path          | Content                                                                                                                                                                             |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `config.yaml` | The [machine settings](/localspace/reference/config/). The file is optional.                                                                                                        |
| `templates/`  | The templates. Each subdirectory that has a `localspace.yaml` is a template. The machine setting [`templates`](/localspace/reference/config/#templates) can name other directories. |

The home also contains the files that localspace creates and manages:

| Path                                        | Content                                                                                                                                                                                                                                                                                                                        |
| ------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `localspace.db`                             | The state database (SQLite). It records the workspaces, the sources, the units, the ports, and the usage samples.                                                                                                                                                                                                              |
| `worktrees/<workspace>/<repo>`              | The worktrees that localspace created for a workspace. The directory of a shared instance is `worktrees/shared/<id>/<repo>`. If a different workspace still uses the directory of a repository, the new one is `<repo>-2`. The machine setting [`dirs`](/localspace/reference/config/#dirs) can move them.                     |
| `repos/<repository>`                        | The clones of the repos that a template gives with a `url`. See [clones](/localspace/reference/template/#clones). The machine setting [`dirs`](/localspace/reference/config/#dirs) can move them.                                                                                                                              |
| `logs/<workspace>/<unit>.log`               | The log of the latest run of a unit. `<workspace>` is the [slug](#directory-names) of the workspace. The directory of a shared instance is `logs/shared-<id>/`.                                                                                                                                                                |
| `logs/<workspace>/history/<unit>/<run>.log` | The log of an earlier run. The file name is the start time of the run, such as `20261129T195800Z.log`. See the machine setting [`logs`](/localspace/reference/config/#logs).                                                                                                                                                   |
| `logs/ui.log`                               | The log of the dashboard server.                                                                                                                                                                                                                                                                                               |
| `logs/supervise.log`                        | The output of the supervisor when it runs as a login service. See [keep a service running](/localspace/guides/debug/#keep-a-service-running).                                                                                                                                                                                  |
| `plugins/`                                  | The installed plugins, as executables named `lo-plugin-<name>`.                                                                                                                                                                                                                                                                |
| `secrets/`                                  | The secrets of the `file` secret store: one file for each secret, named by its path. The directory has the mode `0700` and each file has the mode `0600`.                                                                                                                                                                      |
| `ui.token`                                  | The token of the dashboard. `lo` uses it to get sign-in codes.                                                                                                                                                                                                                                                                 |
| `ui.json`                                   | The address of the running dashboard server. localspace deletes it when the server stops.                                                                                                                                                                                                                                      |
| `ui-sessions.json`                          | The sessions of the dashboard: the browsers that signed in. To sign them out, run [`lo ui sessions rm`](/localspace/reference/cli/lo-ui-sessions-rm/).                                                                                                                                                                         |
| `ca/root.crt`                               | The certificate of the local certificate authority of the proxy. It signs the HTTPS public URLs.                                                                                                                                                                                                                               |
| `proxy/`                                    | The configuration files of the proxy.                                                                                                                                                                                                                                                                                          |
| `dns/`                                      | The files of the DNS server of localspace.                                                                                                                                                                                                                                                                                     |
| `locks/`                                    | The lock files that stop two commands from changing one workspace at the same time. `locks/<id>.lock` belongs to a workspace or a shared instance, and `lo rm` deletes it. One lock file shows that a supervisor is running, and `locks/ui.lock` allows one dashboard server for each home.                                    |
| `snapshots/<id>/<name>/`                    | The [snapshots](/localspace/guides/resources/) of a workspace. Each snapshot has a `manifest.json` and one `<resource>.dump` file for each resource that it saved. The directories have the mode `0700` and the files have the mode `0600`. `<id>` is the ID of the workspace. `lo rm` deletes the snapshots of the workspace. |
| `workspaces/<id>/init/<resource>/`          | The initialization scripts of a `postgres` instance. `<id>` is the ID of the workspace in the state database.                                                                                                                                                                                                                  |

:::caution
Do not delete files in the localspace home while workspaces exist. The state database is the only record of the workspaces, the worktrees, and the ports. To remove a workspace, use `lo rm`.
:::

### Directory names

The directories of a workspace in `worktrees/` and `logs/` use the slug of the workspace name. The slug is the name in lowercase, with each `.` and `_` replaced by `-`. For example, the workspace `Shop_A` has the slug `shop-a`. `lo new` refuses a name if a directory with its slug already exists and does not only hold worktrees that others use, or if a shared instance has the same slug. `lo rm` deletes these directories, with the logs of all earlier runs. It keeps a worktree that others use.

### Files outside the home

If you install the supervisor as a login service, with `lo supervise --install` or [`lo setup`](/localspace/reference/cli/lo-setup/), localspace writes a file that starts the supervisor when you sign in. On macOS, the file is `~/Library/LaunchAgents/<name>.plist`. On Linux, the file is `~/.config/systemd/user/<name>.service`.

The Docker objects that localspace creates have names that start with `ls-`. A localspace home that is not `~/.localspace` has a separate proxy, separate shared servers, and separate networks. Their names have a suffix that is derived from the path of the home. Two homes on one machine do not stop each other's containers.

## Move from the previous location

Earlier versions kept `config.yaml` and `templates/` in `~/.config/localspace`. The first time `lo` starts after the update, it moves that directory to `~/.localspace`. It updates the previous path in `config.yaml` and in the templates of the workspaces, and it tells you about the move once.

The move does not happen when `LOCALSPACE_HOME` or `XDG_CONFIG_HOME` has a value.

## Environment variables that lo reads

| Variable                     | Meaning                                                                                                                                                  |
| ---------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `LOCALSPACE_HOME`            | The path of the localspace home. It moves `config.yaml`, `templates/`, and all the state. The default is `~/.localspace`.                                |
| `XDG_CONFIG_HOME`            | Optional. When it has a value, `config.yaml` and `templates/` are in `$XDG_CONFIG_HOME/localspace`. The state stays in the home.                         |
| `HOME`                       | The home directory of the user. localspace uses it for `~/` in paths and for the default directories.                                                    |
| `NO_COLOR`                   | When it has a value, `lo` writes plain text, and localspace does not set the color variables in services.                                                |
| `LOCALSPACE_NO_UPDATE_CHECK` | When it has a value, `lo` and the dashboard do not look for a newer release. See the machine setting [`updates`](/localspace/reference/config/#updates). |
| `GITHUB_TOKEN`, `GH_TOKEN`   | A token that `lo plugin install` sends to GitHub. `GITHUB_TOKEN` has priority. You need it to install from a private repository.                         |
| `PM2_HOME`                   | The pm2 directory. The `pm2` plugin uses it. The default is `~/.pm2`.                                                                                    |
| `<NAME>`                     | Any variable that a template reads with `${env:<NAME>}`. See [references](/localspace/reference/references/).                                            |

Host processes that localspace starts also get the variables of the `lo` process. The `env` of a service overrides a variable of the same name.

## Variables that localspace sets in services

localspace builds the environment of a service from the `env` of the template, the overrides of the workspace, and the flags of the run. Then it sets the variables in this table. See [references](/localspace/reference/references/#where-references-work).

| Variable                                     | Value                                                                                                                                                                                                                                                                                                                                          | When                                                               |
| -------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| `PORT`                                       | The port of the service. It is the port in the container for a container, and the host port for a process. It overrides a `PORT` of the template.                                                                                                                                                                                              | The service has a `port`.                                          |
| `LOCALSPACE_WORKSPACE`                       | The name of the workspace.                                                                                                                                                                                                                                                                                                                     | Always.                                                            |
| `LOCALSPACE_SERVICE`                         | The name of the service.                                                                                                                                                                                                                                                                                                                       | Always.                                                            |
| `LOCALSPACE_CA_FILE`                         | The path of the certificate of the local certificate authority: a host path for a process, `/etc/localspace/ca.crt` for a container.                                                                                                                                                                                                           | The proxy `address` is `domain` and the certificate exists.        |
| `NODE_EXTRA_CA_CERTS`                        | The same path as `LOCALSPACE_CA_FILE`. Node adds the certificate to its trusted certificates. If your environment already sets `NODE_EXTRA_CA_CERTS` to a file, a process gets a file that holds the certificates of your file and then the local certificate, so a company certificate stays trusted. The template can set a different value. | The same as `LOCALSPACE_CA_FILE`.                                  |
| `FORCE_COLOR`, `CLICOLOR_FORCE`, `PY_COLORS` | `1`. They make the tools in the service write colors to the log. The `env` of the service can set a different value.                                                                                                                                                                                                                           | `NO_COLOR` is not set in `lo` and not in the `env` of the service. |

`lo env <workspace> <service>` prints the resolved environment of a service. It hides the secret values. See [`lo env`](/localspace/reference/cli/lo-env/).

Runtimes other than Node replace their whole list of trusted certificates when they read a variable that names a certificate file. For this reason, localspace does not set those variables. The service reads `LOCALSPACE_CA_FILE` and sets them itself.
