---
title: Install
description: Install lo on macOS, Linux or Windows, set up the machine, and make sure that the installation works.
---

This page tells how to install localspace and how to set up your machine for it. You do these tasks one time for each machine.

## Requirements

localspace runs on macOS, Linux and Windows, on amd64 and arm64 processors. Windows has some limits, which this page lists. These programs must be on your machine:

- `git`, because each source of a workspace is a git branch or checkout.
- Docker, for the services with a Dockerfile and for resources such as Postgres and Redis. OrbStack, Docker Desktop, colima or any `docker` CLI context works.

The proxy for public URLs runs in a container. The DNS server of localspace also runs in a container. Docker must run when you start a workspace with an exposed service.

## Install lo with brew

On macOS and Linux, Homebrew installs `lo`. The tap is this repository, so you add it with its address one time. Then you install the formula.

```sh
brew tap sanlilab/localspace https://github.com/sanlilab/localspace
brew install localspace
```

The formula installs `localspace` and the `lo` link in the `bin` directory of Homebrew. It has a build for macOS and Linux, on amd64 and arm64. To update `lo`, run `brew upgrade localspace`.

## Install lo from a release

If you do not use Homebrew, the script below downloads the release for your system, makes sure that the checksum is correct, and installs `lo` in `~/.local/bin`.

```bash
os=$(uname -s | tr A-Z a-z); arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
base=https://github.com/sanlilab/localspace/releases/latest/download
curl -fsSL -O "$base/localspace_${os}_${arch}" -O "$base/checksums.txt"
shasum -a 256 --check --ignore-missing checksums.txt
mkdir -p ~/.local/bin && install -m 755 "localspace_${os}_${arch}" ~/.local/bin/localspace
ln -sf localspace ~/.local/bin/lo
```

1. Run the script in a terminal.
2. Make sure that `~/.local/bin` is in your `PATH`.
3. Run `lo version`. It prints the version of `lo`.

The file is named `localspace`, and `lo` is a link to it. The two names run the same program.

## Install lo on Windows

The release has a file for Windows, `localspace_windows_amd64.exe` or `localspace_windows_arm64.exe`. The script below runs in PowerShell. It downloads the file for your processor, makes sure that the checksum is correct, and installs `lo.exe` in `%LOCALAPPDATA%\localspace`.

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
2. Add `%LOCALAPPDATA%\localspace` to your `PATH`, then start a new terminal.
3. Run `lo version`. It prints the version of `lo`.

The Windows version is new. Its unit tests run in CI on a Windows machine, but a full workspace is not tested there. These parts do not work on Windows:

- Commands run through `/bin/sh`, and Windows does not have it. Services that run as host processes do not start. The `setup`, `ready` and `check` commands do not run.
- `lo setup`, `lo proxy dns setup` and `lo proxy trust` do nothing for the system. The names in the `.lo` domain do not go to your machine, and your system does not trust the certificates of the proxy.
- The terminals in the dashboard do not open.
- `lo ui` does not open the browser. Open the address that it prints.
- The `pm2` plugin is not available.

Services with an image or a Dockerfile, and the resources, use the `docker` command. Docker Desktop for Windows supplies it.

## Set up the machine

Public URLs such as `https://storefront.shop-a.lo` must work on your machine. For this, two settings are necessary. The names in the `.lo` domain must go to your machine. Your system must trust the certificates of the proxy. `lo setup` does the two tasks.

1. Run `lo setup`.
2. Enter your password at the `sudo` prompt. `lo` shows the commands that `sudo` runs before it runs them.

`lo setup` does these tasks:

- It writes the resolver file of the domain, so that the names in the `.lo` domain go to the DNS server of localspace. The DNS server runs in a container.
- It adds the local certificate authority of the proxy to the trust store of your system.

`sudo` prompts for your password one time for the two tasks. If your machine is set up, `lo setup` prints `This machine is set up.` and changes nothing.

:::note
The proxy makes its certificate authority when it starts for the first time. If `lo setup` prints that the certificate authority is not there at this time, run `lo up` for a workspace with an exposed service, then run `lo setup` again.
:::

If a browser continues to warn about certificates, restart the browser. Firefox has a separate trust store and does not use the trust store of your system.

After the `sudo` tasks, `lo setup` shows two prompts when it runs in a terminal. Each prompt has the answer yes as its default.

- `Start services again when they crash, also after this computer restarts? [Y/n]`. Yes installs the supervisor as a service of your login. The service starts when you log in and starts again when it exits. The prompt does not show when the service is installed, or when your system cannot run one.
- `Show a notification when a service crashes, turns unhealthy or uses too much memory? [Y/n]`. The answer goes to the `notify` setting. The prompt does not show when the setting is in `config.yaml`.

The flags `--supervise`, `--no-supervise`, `--notify` and `--no-notify` give the answers, so that `lo setup` shows no prompt. You can change the two choices after the setup. Use `lo supervise --install` and `lo supervise --uninstall` for the service. The **Supervisor** page of the dashboard has a switch for each choice. See [keep a service running](/localspace/guides/debug/#keep-a-service-running).

To change the domain or the other proxy settings, see [machine settings](/localspace/reference/config/).

## Update lo

Run `lo self-update` to replace `lo` with the newest release:

```sh
lo self-update
```

The command downloads the file for your system and checks it against `checksums.txt` of the release. It runs the new file one time, and then it replaces the file of `lo`. It also replaces each plugin that you installed, when the release has a build of that plugin.

After the update, restart `lo ui serve`. If `lo supervise` runs as a service of your login, the command restarts it. If it runs in a terminal, restart it there.

- To see if a newer release is out, and change nothing, run `lo self-update --check`.
- If Homebrew installed `lo`, the command does not replace it. Run `brew upgrade localspace`.
- To see the version of `lo` and the directories that it uses, run `lo about`. With `--check`, the command also sends a request to GitHub for the newest release.

A command looks for a newer release at its end, but only one time in 24 hours. If a newer release is out, it prints one line on stderr, for example `lo v0.5.1 is available (you have v0.5.0): lo self-update`. The line is not in JSON output, and it does not show when stderr is not a terminal. To turn it off, set `updates.check` to `false` in the [machine settings](/localspace/reference/config/#updates), or set the variable `LOCALSPACE_NO_UPDATE_CHECK` to `1`. A development build does not look for a release.

## Add shell completion

`lo completion <shell>` prints a completion script for `bash`, `zsh`, `fish` or `powershell`. The script completes the names of commands and flags. It also completes the names of workspaces, services and templates.

To use completion in the current shell only, load the script:

```sh
source <(lo completion zsh)
```

To use completion in each new shell, write the script to the place where your shell reads completions. These commands are for zsh. Use `lo completion <shell> --help` for the other shells.

```sh
# macOS
lo completion zsh > $(brew --prefix)/share/zsh/site-functions/_lo

# Linux
lo completion zsh > "${fpath[1]}/_lo"
```

Start a new shell to load the script. If completion is not on in your zsh, add `autoload -U compinit; compinit` to `~/.zshrc`.

## Check the installation

Run `lo doctor` to make sure that the installation works:

```sh
lo doctor
```

The command runs the checks of each module. Each line starts with `ok` or shows the problem that the check found. The checks include these items:

- `git` runs.
- The machine settings file is valid.
- Each template is valid.
- The checkout of each recorded source is there.
- The Docker daemon answers.

`lo doctor` exits with code 1 if one check fails.

## Next step

[Run your first workspace](/localspace/start/first-workspace/).
