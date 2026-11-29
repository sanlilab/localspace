---
title: lo plugin install
description: "Install a plugin, an official one by name from the release of this lo, or a binary from a URL or a file."
sidebar:
  label: plugin install
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Install a plugin into the plugins directory and replace a plugin of the same name.

With a name such as `pm2`, lo downloads the plugin for this machine from the GitHub release of this version
of lo. It checks the download against `checksums.txt` of the release. If `GITHUB_TOKEN` or `GH_TOKEN` is set,
lo sends it. With a URL, or with a file path that has a slash, such as `./lo-plugin-pm2`, lo installs that
binary. If you give `--sha256`, lo checks the binary against it.

## Usage

```sh
lo plugin install <name|url|file> [flags]
```

## Options

| Option | Description |
| --- | --- |
| `--name string` | The name of the plugin, if the URL or the file is not named lo-plugin-<name>[_<os>_<arch>]. |
| `--release string` | The release to install a named plugin from, such as v0.5.0 (default: the version of this lo). |
| `--sha256 string` | The sha256 that the binary of the URL or the file must have. |

## See also

- [lo plugin](/localspace/reference/cli/lo-plugin/)
