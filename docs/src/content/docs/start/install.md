---
title: Install
description: Install lo on macOS, Linux, or Windows, set up your machine, and check that the installation works.
---

This page shows you how to install localspace and set up your machine. You do this once for each machine.

## Requirements

localspace runs on macOS, Linux, and Windows, on amd64 and arm64 processors. Windows has some limits, which are listed in [Install lo on Windows](#install-lo-on-windows).

You need these programs:

- `git`. Each source of a workspace is a git branch or checkout.
- Docker. It runs the services that have a Dockerfile, and resources such as Postgres and Redis. OrbStack, Docker Desktop, colima, or any other `docker` CLI context works.

The proxy that serves the public URLs and the DNS server of localspace both run in containers. Docker must be running when you start a workspace that exposes a service.

## Install lo with brew

On macOS and Linux, install `lo` with Homebrew. The tap is this repository, so you add it by its address once, then install the formula.

```sh
brew tap sanlilab/localspace https://github.com/sanlilab/localspace
brew install localspace
```

The formula installs `localspace` and the `lo` link into the `bin` directory of Homebrew. It has builds for macOS and Linux, on amd64 and arm64.

To update `lo`, run `brew upgrade localspace`.

## Install lo from a release

If you do not use Homebrew, run the install script:

```sh
curl -fsSL https://raw.githubusercontent.com/sanlilab/localspace/main/docs/public/install.sh | sh
```

The script downloads the release for your system, checks it against `checksums.txt`, and installs `localspace` and the `lo` link into `~/.local/bin`. To read the script before you run it, open [`install.sh`](https://github.com/sanlilab/localspace/blob/main/docs/public/install.sh). To install into a different directory, set `LOCALSPACE_BIN_DIR`:

```sh
curl -fsSL https://raw.githubusercontent.com/sanlilab/localspace/main/docs/public/install.sh | LOCALSPACE_BIN_DIR=~/bin sh
```

1. If the script tells you to add the directory to your `PATH`, add it, then open a new shell.
2. Run `lo version`. The command prints the version of `lo`.

The file is named `localspace`, and `lo` is a link to it. Both names run the same program.

## Install lo on Windows

Each release has a file for Windows: `localspace_windows_amd64.exe` or `localspace_windows_arm64.exe`. This PowerShell script downloads the file for your processor, verifies the checksum, and installs `lo.exe` into `%LOCALAPPDATA%\localspace`.

```powershell
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$file = "localspace_windows_$arch.exe"
$base = "https://github.com/sanlilab/localspace/releases/latest/download"
$dir = "$env:LOCALAPPDATA\localspace"
New-Item -ItemType Directory -Force $dir | Out-Null
Invoke-WebRequest "$base/$file" -OutFile "$dir\$file"
Invoke-WebRequest "$base/checksums.txt" -OutFile "$dir\checksums.txt"
$want = ((Select-String -Path "$dir\checksums.txt" -Pattern $file).Line -split " ")[0]
if ((Get-FileHash "$dir\$file").Hash -ne $want) { throw "The checksum of $file is not correct." }
Move-Item -Force "$dir\$file" "$dir\lo.exe"
```

1. Run the script in PowerShell.
2. Add `%LOCALAPPDATA%\localspace` to your `PATH`, then open a new terminal.
3. Run `lo version`. The command prints the version of `lo`.

### Limits on Windows

The Windows version is new. Its unit tests run in CI on a Windows machine, but a full workspace is not tested there. These parts do not work on Windows:

- **Host processes.** localspace runs commands through `/bin/sh`, which Windows does not have. Services that run as host processes do not start, and the `setup`, `ready`, and `check` commands do not run.
- **Machine setup.** `lo setup`, `lo proxy dns setup`, and `lo proxy trust` change nothing on the system. Names in the `.lo` domain do not resolve to your machine, and your system does not trust the certificates of the proxy.
- **Dashboard terminals.** The terminals in the dashboard do not open.
- **Browser launch.** `lo ui` does not open the browser. Open the address that it prints.
- **pm2.** The `pm2` plugin is not available.

Services that have an image or a Dockerfile, and all resources, work. They use the `docker` command, which Docker Desktop for Windows provides.

## Set up the machine

Public URLs such as `https://storefront.shop-a.lo` need two things on your machine:

- Names in the `.lo` domain must resolve to your machine.
- Your system must trust the certificates of the proxy.

`lo setup` does both.

1. Run `lo setup`.
2. At the `sudo` prompt, enter your password. Before `sudo` runs a command, `lo` shows you that command.

`sudo` asks for your password once. With it, `lo setup` makes these changes:

- It writes the resolver file of the domain. Names in the `.lo` domain then go to the DNS server of localspace, which runs in a container.
- It adds the local certificate authority of the proxy to the trust store of your system.

If your machine is already set up, `lo setup` prints `This machine is set up.` and changes nothing.

:::note
The proxy creates its certificate authority when it first serves an HTTPS URL. If `lo setup` reports that the certificate authority does not exist yet, run `lo up` for a workspace that exposes a service, then run `lo setup` again.
:::

If a browser still warns about certificates, restart the browser. Firefox has its own trust store and does not use the trust store of your system.

### Choose crash recovery and notifications

After the `sudo` steps, `lo setup` asks two questions when it runs in a terminal. The default answer to both is yes.

| Question                                                                                     | What yes does                                                                                                 | When the question is skipped                                     |
| -------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| `Start services again when they crash, also after this computer restarts? [Y/n]`             | Installs the supervisor as a login service. The service starts when you log in, and starts again if it exits. | The service is already installed, or your system cannot run one. |
| `Show a notification when a service crashes, turns unhealthy or uses too much memory? [Y/n]` | Saves the answer in the `notify` setting.                                                                     | The setting is already in `config.yaml`.                         |

To answer without a prompt, pass `--supervise` or `--no-supervise`, and `--notify` or `--no-notify`.

You can change both choices later:

- For the service, run `lo supervise --install` or `lo supervise --uninstall`.
- In the dashboard, the **Supervisor** section of **Settings** has a switch for each choice.

For details, see [Keep a service running](/localspace/guides/debug/#keep-a-service-running). To change the domain or other proxy settings, see [Machine settings](/localspace/reference/config/).

## Update lo

To replace `lo` with the newest release, run `lo self-update`:

```sh
lo self-update
```

You can also update in the dashboard. See [update in the dashboard](/localspace/guides/dashboard/#update-localspace).

The command shows its progress as a bar. It downloads the file for your system and verifies it against the `checksums.txt` of the release. It runs the new file once, then replaces the file of `lo`. It also replaces each plugin that you installed, if the release has a build of that plugin.

If the dashboard runs, the command restarts it with the new version on the same port. Reload its page in the browser. A terminal that is open in the dashboard closes. If you started `lo ui serve` in a terminal, it ends there, and the new one runs in the background.

If `lo supervise` runs as a login service, the command restarts it for you. If `lo supervise` runs in a terminal, restart it there.

- To see whether a newer release is out without changing anything, run `lo self-update --check`.
- If Homebrew installed `lo`, `lo self-update` does not replace it. Run `brew upgrade localspace`, then `lo ui stop` and `lo ui` to restart the dashboard.
- To see the version of `lo` and the directories that it uses, run `lo about`. With `--check`, the command also asks GitHub for the newest release.

### Update notices

While the dashboard runs, it checks for a newer release once every 24 hours, and shows the **Update available** button when one is out.

At most once every 24 hours, a command also checks when it finishes. If one is out, the command prints one line on stderr, for example:

```text
lo v0.5.1 is available (you have v0.5.0): lo self-update
```

The line is not part of JSON output, and it does not appear when stderr is not a terminal. A development build does not check for releases.

To turn the check off, set `updates.check` to `false` in the [machine settings](/localspace/reference/config/#updates), or set the variable `LOCALSPACE_NO_UPDATE_CHECK` to `1`.

## Add shell completion

`lo completion <shell>` prints a completion script for `bash`, `zsh`, `fish`, or `powershell`. The script completes the names of commands, flags, workspaces, services, and templates.

To use completion in the current shell only, load the script:

```sh
source <(lo completion zsh)
```

To use completion in every new shell, write the script to the directory where your shell reads completions. These commands are for zsh. For the other shells, run `lo completion <shell> --help`.

```sh
# macOS
lo completion zsh > $(brew --prefix)/share/zsh/site-functions/_lo

# Linux
lo completion zsh > "${fpath[1]}/_lo"
```

Open a new shell to load the script. If completion is not turned on in your zsh, add `autoload -U compinit; compinit` to `~/.zshrc`.

## Check the installation

To check that the installation works, run `lo doctor`:

```sh
lo doctor
```

Each line of the output starts with `ok` or shows the problem that the check found. The checks include these:

- `git` runs.
- The machine settings file is valid.
- Each template is valid.
- The checkout of each recorded source exists.
- The Docker daemon answers.

If a check fails, `lo doctor` exits with code 1.

## Next step

[Run your first workspace](/localspace/start/first-workspace/).
