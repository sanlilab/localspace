# Writing a plugin

A plugin adds an engine, a secret store, a proxy, a resource kind, commands or MCP tools to lo without changing lo
itself. It is an ordinary executable that lo starts when a command needs it and talks to over gRPC. This guide writes
one in Go with the `sdk` module. Worked examples: [`sdk/examples/envsecret`](../sdk/examples/envsecret/main.go) (a
secret store, a command and an MCP tool) and [`cmd/lo-plugin-pm2`](../cmd/lo-plugin-pm2) (an engine).

## The entry point is `main`

There is no exported symbol or special function. `main` calls `sdk.Serve` with what the plugin provides, keyed by
name; `Serve` returns when lo is done with the plugin.

```go
package main

import "github.com/sanlilab/localspace/sdk"

func main() {
	sdk.Serve(sdk.Plugin{
		Engines:  map[string]sdk.Engine{"podman": podman{}},                       // engine.podman
		Secrets:  map[string]sdk.Secret{"env": envSecret{}},                       // secret.env
		Proxies:  map[string]sdk.Proxy{"traefik": traefik{}},                      // proxy.traefik
		Commands: map[string]sdk.Command{"hello": {Short: "Say hello", Run: hello}}, // lo hello
		Tools:    map[string]sdk.Tool{"podman_ps": {Description: "…", Run: ps}},     // an MCP tool of lo mcp
	})
}
```

Fill in only what the plugin provides. `main` is a normal program, so it may do other things before `Serve`: the pm2
plugin runs as its own stop shim when called as `lo-plugin-pm2 shim <command>`, and serves otherwise.

The module depends on `github.com/sanlilab/localspace/sdk` only, never on lo's `internal/` packages.

## What lo does with it

```mermaid
sequenceDiagram
  participant L as lo
  participant P as lo-plugin-<name>
  L->>P: start the binary with LOCALSPACE_PLUGIN=v1
  P-->>L: go-plugin handshake: protocol version, gRPC address
  L->>P: Describe
  P-->>L: what it provides and the commands it adds
  L->>P: Invoke / Stream / Exec, as commands need them
  Note over L,P: the process stops when the lo command ends
```

- **Handshake.** `Serve` speaks HashiCorp go-plugin's handshake. Started without `LOCALSPACE_PLUGIN=v1`, the binary
  says it is a plugin and exits. A plugin built for another protocol version (`sdk.ProtocolVersion`) is refused.
- **Describe** runs once per binary: lo caches the answer by the file's size and modification time, so a boot starts
  no plugin that did not change.
- **Calls.** `Invoke` calls a provider method by name with its arguments as JSON, and `Serve` dispatches it to your
  Go method; a tool is called with point `tool`, method `Call` and its arguments in `input`. Engine logs and command
  output stream back through `Stream`; an engine's `exec` uses the two-way `Exec` stream. The wire format is
  [`plugin.proto`](../api/localspace/plugin/v1/plugin.proto).
- **Lifetime.** The process lives for one lo command. Anything that must outlive it (containers, a pm2 daemon, a
  server) lives outside the plugin process, and the plugin finds it again from the handle or state lo passes in.
- **Output.** The plugin's own stdout and stderr are not shown anywhere. Report problems by returning errors.

## Extension points

Each is a Go interface in the `sdk` package, mirroring lo's internal contract of the same name. The sdk types carry
the same JSON as lo's, so read the contract's comments in [`internal/contract`](../internal/contract) for what each
method must do.

| Map in `sdk.Plugin` | Interface | Chosen by | Notes |
| --- | --- | --- | --- |
| `Engines` | `sdk.Engine`, optionally `sdk.Stater` | `engines.container` / `engines.process` in `~/.config/localspace/config.yaml` | `Runs` says which run kinds it takes. Implement `Stater` to show CPU and memory in `lo stats` and the dashboard. `Exec` gets no terminal. Plugins cannot run one-off containers (`RunOnce`), so seeds and setup need a built-in container engine. |
| `Secrets` | `sdk.Secret` | `secrets:` in config.yaml | Resolves `${secret:path}`; values are masked like any secret. |
| `Proxies` | `sdk.Proxy` | `proxy: {provider: …}` in config.yaml | lo chooses the ports and passes them in; never assume the configured ones. |
| `Resources` | `sdk.Resource` | `kind:` in a template | `Attributes` lists what references may read (`${db.url}`); the template checker accepts the kind once the plugin is installed and checks references against that list, as for built-in kinds. A resource provider gets no engine: it describes containers as `sdk.Unit` and talks to servers. |
| `Commands` | `sdk.Command` | the command name | `Run(ctx, args, stdout)` gets the arguments after the name; stdin is not forwarded. |
| `Tools` | `sdk.Tool` | the tool name, `[a-zA-Z0-9_-]{1,64}` | Offered to coding agents by `lo mcp` beside lo's own tools; see below. |

A provider name, command or tool another plugin or a built-in already has is refused at install, and would stop lo
from starting if the file were put in place by hand.

### Engines must check ownership

An engine never stops, removes or reports on something by name alone. `Start` returns an `sdk.Handle`, a
`map[string]string` lo stores; `Status`, `Stop` and `Remove` get it back and must verify that the live entry is still
the one the plugin started for that unit, by a marker it set at start (a label, an env value), before acting:

- the entry is gone: `Status` answers `sdk.UnitMissing`, `Stop` and `Remove` do nothing;
- the entry is someone else's: return `sdk.Errorf(sdk.Conflict, …)` and leave it alone;
- `Start` may replace a stopped entry of its own under the unit's name, never one it did not create.

Name entries `ls-<owner>-<unit>` as the built-in engines do, so two workspaces never share a name. See
`cmd/lo-plugin-pm2/engine.go` for a complete engine with its integration tests.

### Engines must end a cancelled exec

When the context of `Exec` ends, as when an agent gives up on a call through `lo mcp`, `Exec` must end the command
and every process it started before returning: a test runner's workers or a server the command launched must not
outlive the call. lo sends the cancel over the `Exec` stream and waits up to 15 seconds for the plugin to say it is
done; your `Exec` sees it as its `ctx` ending.

- An engine that runs the command on this machine calls `sdk.EndGroupOnCancel(cmd)` on its `exec.CommandContext`:
  the command runs in a process group of its own, killed whole when `ctx` ends. Killing the command alone, which
  is what `exec.CommandContext` does by itself, leaves its children running.
- An engine whose units run elsewhere (a container, a VM, a remote machine) must end them there. Killing a local
  client is rarely enough: a killed `docker exec` leaves its command running in the container (moby/moby#9098). lo's
  Docker engine gives each exec a marker variable its processes inherit, and kills those that carry it.

### MCP tools

`lo mcp` serves every tool to an agent's MCP client. A tool's `InputSchema` is the JSON Schema (draft 2020-12) of
its arguments object, so its `"type"` is `"object"`: lo refuses a plugin whose tool takes anything else, at install
and at boot. Nil takes any object. `Run` gets the arguments as JSON and must check them itself, since lo
passes them on unchecked. Its result is sent to the agent as JSON; an `*sdk.Error` reaches it as the tool's error
with its code, as `lo --json` prints one. Describe what the tool does and when to call it: the description is all
the model reads. Like a command, a tool runs in the plugin's process, which lives as long as `lo mcp`'s session.
Set `Effect` to `sdk.ToolReads`, `sdk.ToolChanges` or `sdk.ToolDestroys`: agents' clients run a reading tool without
asking and ask before one that destroys. A tool without an effect is treated as one that may destroy anything.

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

Return `sdk.Errorf(code, format, args…)` (an `*sdk.Error`) to give lo a code it reports as its own, in the CLI, in
`--json` and in the dashboard's API:

| Code | Means |
| --- | --- |
| `sdk.Invalid` | The request cannot work as asked (a wrong argument, an unsupported operation) |
| `sdk.NotFound` | What was asked for does not exist |
| `sdk.Conflict` | It exists but is not ours, or is in a state that refuses the operation |
| `sdk.Unavailable` | A tool or service the plugin needs does not answer or is not installed |

Any other error reaches the user as `plugin <name>: <message>`.

## Build, install, try

```bash
go build -o lo-plugin-hello .
lo plugin install ./lo-plugin-hello     # a path needs a slash; the name comes from lo-plugin-<name>
lo plugin ls                            # what it provides and the commands it adds
lo hello
```

Install again to update it; `lo plugin rm hello` removes it. To ship a binary for others, publish it with its sha256:
`lo plugin install https://…/lo-plugin-hello_darwin_arm64 --sha256 <sum>`.

In tests, run lo's kernel with `pluginhost.Module{Dir: …}` pointing at a directory holding the built plugin, as
`internal/modules/pluginhost/pluginhost_test.go` does. A plugin that drives a real tool (pm2, a container CLI) is
tested against it behind the `integration` build tag, skipping when the tool is missing.

## Official plugins

An official plugin lives in this repository as `cmd/lo-plugin-<name>` and ships with every lo release: add its name
to `PLUGINS` in the Makefile, and `make release`, which the release workflow runs for each tag, builds it for every
platform into the release's assets and `checksums.txt`. Users then install it with `lo plugin install <name>`.
