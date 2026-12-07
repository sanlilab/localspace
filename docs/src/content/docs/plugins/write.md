---
title: Write a plugin
description: How to write, build, and install a plugin that adds an engine, a secret store, a proxy, a resource kind, a command, or an MCP tool to lo.
---

A plugin adds an engine, a secret store, a proxy, a resource kind, commands, or MCP tools to `lo`, without any change to `lo` itself. A plugin is an ordinary executable. `lo` starts it when a command uses it, and talks to it over gRPC.

This page shows how to write a plugin in Go with the `sdk` module. The repository has two examples:

- [`sdk/examples/envsecret`](https://github.com/sanlilab/localspace/blob/main/sdk/examples/envsecret/main.go) is a secret store, a command, and an MCP tool.
- [`cmd/lo-plugin-pm2`](https://github.com/sanlilab/localspace/blob/main/cmd/lo-plugin-pm2) is an engine.

To see where plugins fit in the code, read [architecture](/localspace/concepts/architecture/).

:::caution
Plugins are experimental. The plugin protocol and the SDK can change between releases. A plugin that works with this version of `lo` can stop working with the next release.
:::

## The entry point is main

A plugin has no exported symbol and no special function. `main` calls `sdk.Serve` with everything that the plugin provides, each under a name. `Serve` returns when `lo` is done with the plugin.

```go
package main

import "github.com/sanlilab/localspace/sdk"

func main() {
	sdk.Serve(sdk.Plugin{
		Engines:  map[string]sdk.Engine{"myengine": myEngine{}},                   // engine.myengine
		Secrets:  map[string]sdk.Secret{"env": envSecret{}},                       // secret.env
		Proxies:  map[string]sdk.Proxy{"traefik": traefik{}},                      // proxy.traefik
		Commands: map[string]sdk.Command{"hello": {Short: "Say hello", Run: hello}}, // lo hello
		Tools:    map[string]sdk.Tool{"myengine_ps": {Description: "…", Run: ps}},   // an MCP tool of lo mcp
	})
}
```

Fill in only the maps that the plugin uses. `main` is a normal program, so it can do other work before `Serve`. For example, the pm2 plugin runs as a stop shim when you call it as `lo-plugin-pm2 shim <command>`. In all other cases, it serves.

The module of the plugin imports only `github.com/sanlilab/localspace/sdk`. Do not import the `internal/` packages of `lo`.

## The lifecycle

```mermaid
sequenceDiagram
  participant L as lo
  participant P as lo-plugin-name
  L->>P: start the binary with LOCALSPACE_PLUGIN=v1
  P-->>L: go-plugin handshake: protocol version, gRPC address
  L->>P: Describe
  P-->>L: the providers and the commands of the plugin
  L->>P: Invoke, Stream or Exec, as the command needs
  Note over L,P: the process stops when the lo command ends
```

The life of a plugin process has these parts:

- **Handshake.** `Serve` uses the handshake of HashiCorp go-plugin. If the binary starts without `LOCALSPACE_PLUGIN=v1`, it says that it is a plugin and exits. `lo` refuses a plugin that was built for a different protocol version (`sdk.ProtocolVersion`).
- **`Describe`.** `lo` calls it once for each binary, and caches the answer by the size and modification time of the file. Starting `lo` does not run a plugin that did not change.
- **Calls.** `Invoke` calls a method of a provider by name. The arguments are JSON, and `Serve` passes the call to your Go method. A tool uses the point `tool`, the method `Call`, and the arguments in `input`. The logs of an engine and the output of a command come back through `Stream`. The `exec` of an engine uses the two-way `Exec` stream. The wire format is in [`plugin.proto`](https://github.com/sanlilab/localspace/blob/main/api/localspace/plugin/v1/plugin.proto). `lo` asks some questions without a context, such as `Runs`, `HostAlias`, and `Limits` of an engine, `URL` and `Upstream` of a proxy, and `Attributes` of a resource. Answer them from memory. `lo` waits 5 seconds for each answer, and 10 seconds for the plugin to start.
- **Lifetime.** The process lives for one `lo` command. Anything that must live longer, such as containers, a pm2 daemon, or a server, runs in a separate process. The plugin finds it again from the handle or the state that `lo` gives.
- **Output.** localspace does not show the stdout and stderr of the plugin. To report a problem, return an error.

## Extension points

Each extension point is a Go interface in the `sdk` package. It matches the contract of `lo` that has the same name, and the types of the `sdk` have the same JSON as the types of `lo`. To learn what each method does, read the comments in [`internal/contract`](https://github.com/sanlilab/localspace/blob/main/internal/contract).

| Map in `sdk.Plugin` | Interface                                                    | Selected by                                                             | Notes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| ------------------- | ------------------------------------------------------------ | ----------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Engines`           | `sdk.Engine`, with `sdk.Stater` and `sdk.Limiter` as options | `engines.container` or `engines.process` in `~/.localspace/config.yaml` | `Runs` reports the run kinds that the engine accepts. To show CPU and memory in `lo stats` and in the dashboard, implement `Stater`. To report how the engine holds a service to its `limits`, implement `Limiter`: `enforced`, `watched` (the supervisor stops a service that uses too much memory), or `none`. Without `Limiter`, `lo up` warns that the limits have no effect. `Exec` gets no terminal. A plugin cannot run one-off containers (`RunOnce`), so seeds and setup commands must run on a built-in container engine. |
| `Secrets`           | `sdk.Secret`                                                 | `secrets:` in `config.yaml`                                             | Resolves `${secret:path}`. localspace masks the values as it masks all secrets.                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `Proxies`           | `sdk.Proxy`                                                  | `proxy: {provider: …}` in `config.yaml`                                 | `lo` selects the ports and gives them to the plugin. Do not assume the configured ports.                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `Resources`         | `sdk.Resource`                                               | `kind:` in a template                                                   | `Attributes` lists the values that references can read, such as `${db.url}`. After you install the plugin, the template checker accepts the kind and checks the references against this list. A resource provider gets no engine. It returns containers as `sdk.Unit` and talks to servers.                                                                                                                                                                                                                                         |
| `Commands`          | `sdk.Command`                                                | The name of the command                                                 | `Run(ctx, args, stdout)` gets the arguments after the name. `lo` does not send stdin.                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `Tools`             | `sdk.Tool`                                                   | The name of the tool, `[a-zA-Z0-9_-]{1,64}`                             | `lo mcp` shows the tool to coding agents alongside its built-in tools. See [MCP tools](#mcp-tools).                                                                                                                                                                                                                                                                                                                                                                                                                                 |

`lo` refuses to install a plugin if one of its providers, commands, or tools has a name that a built-in or another plugin already uses. If you put the file in place by hand, `lo` starts but does not use the plugin. If two plugins claim the same name, `lo` uses neither of them. A plugin that `lo` already uses keeps its names when another plugin claims them later. `lo` also does not use a file that cannot describe itself, such as a plugin for another version of `lo`. `lo plugin ls`, `lo doctor`, and the **Plugins** section of the **Settings** page say why `lo` does not use a plugin.

## What a plugin cannot provide yet

Some optional interfaces of the built-in providers have no counterpart in the SDK yet. A plugin has these limits:

- An engine cannot run a container service with `oneshot`. `lo up` fails with the code `invalid`.
- An engine does not report the size of its volumes, and it cannot save a volume for a snapshot.
- A resource kind cannot be saved in a snapshot. `lo snapshot` lists the resource as skipped.
- A resource kind reports no default version. Where localspace lists the resources of a template, it shows no version for a resource that does not set one.
- `lo proxy restart` refuses a proxy from a plugin. Restart the proxy the way that the plugin describes.

## Engines must check ownership

An engine must not stop, remove, or report on something by its name alone. `Start` returns an `sdk.Handle`, a `map[string]string` that `lo` stores. `Status`, `Stop`, and `Remove` get the handle back. Before they act, they must verify that the live entry is the one that the plugin started for that unit. A unit is a service or a resource server that an engine runs. For this check, they use a marker that the plugin set at the start, such as a label or an environment variable.

These rules apply:

- If the entry is gone, `Status` returns `sdk.UnitMissing`. `Stop` and `Remove` do nothing.
- If the entry belongs to another owner, return `sdk.Errorf(sdk.Conflict, …)` and leave the entry alone.
- `Start` can replace a stopped entry that the plugin created with the name of the unit. It must not replace an entry that it did not create.

Name the entries `ls-<owner>-<unit>`, as the built-in engines do. Then two workspaces never share a name. For a complete engine with integration tests, read [`cmd/lo-plugin-pm2/engine.go`](https://github.com/sanlilab/localspace/blob/main/cmd/lo-plugin-pm2/engine.go). The rules are also in [safety](/localspace/concepts/safety/).

## Engines must end a cancelled exec

When the context of `Exec` ends, `Exec` must end the command and all the processes that it started, and then return. The context ends, for example, when an agent gives up on a call through `lo mcp`. A test runner with workers, or a server that the command started, must not keep running after the call.

`lo` sends the cancel over the `Exec` stream, then waits up to 15 seconds for the plugin to report that it is done. Your `Exec` sees the cancel as the end of its `ctx`.

How you end the processes depends on where they run:

- An engine that runs the command on this machine calls `sdk.EndGroupOnCancel(cmd)` on its `exec.CommandContext`. The command then runs in a separate process group, and the group gets a kill signal when `ctx` ends. On Windows, `taskkill` ends the process tree of the command. `exec.CommandContext` alone kills only the command, and its children keep running.
- An engine whose units run somewhere else, such as a container, a VM, or a remote machine, must end the processes there. Killing a local client is rarely enough. A killed `docker exec` leaves its command in the container (moby/moby#9098). The Docker engine of `lo` gives each exec a marker variable that its processes inherit, and it kills the processes that carry the variable.

## MCP tools

`lo mcp` shows each tool to the MCP client of an agent. These rules apply to a tool:

- `InputSchema` is the JSON Schema (draft 2020-12) of the arguments object. Its `"type"` must be `"object"`. `lo` refuses to install a plugin that has a tool of another type. If such a plugin is already in place, `lo` does not use it, and `lo plugin ls` says why. A nil schema accepts any object.
- `Run` gets the arguments as JSON. `lo` does not check them, so `Run` must check them.
- The result goes to the agent as JSON. An `*sdk.Error` reaches the agent as the error of the tool, with its code, as `lo --json` shows it.
- The description is the only text that the model reads. Write what the tool does and when to call it.
- A tool runs in the process of the plugin, as a command does. The process lives as long as the session of `lo mcp`.
- Set `Effect` to `sdk.ToolReads`, `sdk.ToolChanges`, or `sdk.ToolDestroys`. Agent clients run a reading tool without a prompt, and they show a prompt before a tool that destroys. If a tool has no effect, `lo` treats it as a tool that can destroy anything.

```go
Tools: map[string]sdk.Tool{
	"env_secret": {
		Description: "Say which environment variable holds a ${secret:path} and whether it is set, never its value.",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"path": map[string]any{"type": "string"}},
			"required":   []string{"path"},
		},
		Effect: sdk.ToolReads,
		Run:    func(ctx context.Context, input json.RawMessage) (any, error) { … },
	},
},
```

## Errors

To give `lo` an error code, return `sdk.Errorf(code, format, args…)`, which is an `*sdk.Error`. `lo` reports the code as its own code in the CLI, in `--json`, and in the API of the dashboard.

| Code              | Meaning                                                                                                       |
| ----------------- | ------------------------------------------------------------------------------------------------------------- |
| `sdk.Invalid`     | The request is not valid, for example an incorrect argument or an operation that the plugin does not support. |
| `sdk.NotFound`    | The requested thing does not exist.                                                                           |
| `sdk.Conflict`    | The thing exists, but it does not belong to the plugin or its state refuses the operation.                    |
| `sdk.Unavailable` | A tool or a service that the plugin uses does not answer or is not installed.                                 |

All other errors reach the user as `plugin <name>: <message>`.

## Build, install and try

1. Build the plugin:

   ```sh
   go build -o lo-plugin-hello .
   ```

2. Install it. The path must contain a slash. The name of the plugin comes from `lo-plugin-<name>`.

   ```sh
   lo plugin install ./lo-plugin-hello
   ```

3. List what the plugin provides and the commands that it adds:

   ```sh
   lo plugin ls
   ```

4. Run a command of the plugin:

   ```sh
   lo hello
   ```

To update the plugin, install it again. To remove it, run `lo plugin rm hello`.

To ship a binary to other users, publish it with its SHA-256 sum. Users then install it like this:

```sh
lo plugin install https://example.com/lo-plugin-hello_darwin_arm64 --sha256 <sum>
```

For all the options, see [`lo plugin install`](/localspace/reference/cli/lo-plugin-install/).

### Test a plugin

In a test, run the kernel of `lo` with `pluginhost.Module{Dir: …}`, where the directory holds the built plugin. The file [`internal/modules/pluginhost/pluginhost_test.go`](https://github.com/sanlilab/localspace/blob/main/internal/modules/pluginhost/pluginhost_test.go) shows how.

A plugin that drives a real tool, such as pm2 or a container CLI, must have tests against that tool. Put them behind the `integration` build tag, and skip the test when the tool is not installed.

## Official plugins

An official plugin lives in this repository as `cmd/lo-plugin-<name>`, and it ships with each `lo` release. To add one, follow these steps:

1. Add the name of the plugin to `PLUGINS` in the `Makefile`.
2. Push a release tag. The release workflow runs `make release`, which builds the plugin for all platforms and puts it, with its checksum, in the assets of the release.
3. Users install the plugin with `lo plugin install <name>`.
