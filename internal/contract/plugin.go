package contract

import (
	"context"
	"encoding/json"
)

// Plugin is an installed plugin, as `lo plugin ls` and the dashboard's settings show it.
type Plugin struct {
	// Name is the plugin's name, lo-plugin-<name>.
	Name string `json:"name"`
	Path string `json:"path"`
	// Provides lists its providers as point.name, such as engine.pm2.
	Provides []string `json:"provides"`
	// Commands are the commands it adds to lo.
	Commands []string `json:"commands"`
	Protocol int      `json:"protocol"`
	// UsedBy are the workspaces and shared instances whose units or resources run on what it provides; a plugin
	// in use is not removed.
	UsedBy []string `json:"usedBy"`
	// Problem says why lo does not use the plugin: the file is no plugin of this lo, or it claims a provider or a
	// command that lo or another plugin has. It is empty for a plugin lo uses; one with a problem provides nothing.
	Problem string `json:"problem,omitempty"`
}

// UsersService is the injector name of the [ProviderUsers] the core provides.
const UsersService = "core.users"

// ProviderUsers tells what uses each provider, so that a plugin providing one is not removed from under it.
type ProviderUsers interface {
	// ProviderUsers maps a provider (engine.pm2, resource.mysql) to the workspaces and shared instances whose units
	// run on it or whose resources it provides, and localspace's own units by what they are.
	ProviderUsers(ctx context.Context) (map[string][]string, error)
}

// PluginInstall is what to install, as `lo plugin install` takes it: an official plugin's name, a URL or a file.
type PluginInstall struct {
	Source string `json:"source"`
	// Name names a plugin from a URL or a file not called lo-plugin-<name>.
	Name string `json:"name,omitempty"`
	// SHA256 is what a URL's or a file's binary must hash to.
	SHA256 string `json:"sha256,omitempty"`
	// Release is the release a named plugin comes from; empty means lo's version.
	Release string `json:"release,omitempty"`
}

// PluginsService is the injector name of the [Plugins] the pluginhost module provides.
const PluginsService = "pluginhost"

// Plugins lists, installs and removes plugins. A plugin installed while lo runs, such as under `lo ui serve`,
// provides its engines, resources, secret stores and proxies at once; one removed stops providing them at once.
type Plugins interface {
	List(ctx context.Context) ([]Plugin, error)
	Install(ctx context.Context, req PluginInstall) (Plugin, error)
	// Remove deletes plugin name and returns what it was.
	Remove(ctx context.Context, name string) (Plugin, error)
}

// ToolPrefix starts the injector name of every [Tool]: tool.<name>.
const ToolPrefix = "tool."

// Tool is a tool coding agents call through lo's MCP server, `lo mcp`. The mcp module provides lo's own under
// tool.<name>, and plugins theirs; a name is taken once.
type Tool interface {
	Spec() ToolSpec
	// Call runs the tool with its arguments, a JSON object its input schema describes, and returns its result as
	// JSON. An [Error] reaches the agent as the tool's error, with its code. A long call tells its steps to
	// progress as they happen.
	Call(ctx context.Context, input json.RawMessage, progress ToolProgress) (json.RawMessage, error)
}

// ToolProgress tells the agent one step of a long call, such as a unit starting; it does nothing when the agent's
// client did not ask for progress.
type ToolProgress func(message string)

// ToolSpec is what an agent sees of a [Tool].
type ToolSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// InputSchema is the JSON Schema (draft 2020-12) of the arguments object.
	InputSchema json.RawMessage `json:"inputSchema"`
	// Effect is what the tool does to the machine; agents' clients ask before a call that may change or destroy.
	Effect ToolEffect `json:"effect,omitempty"`
}

// ToolEffect is what a tool does to the machine, which lo mcp tells clients as the tool's MCP annotations.
type ToolEffect string

// Tool effects. A tool that declares none may change and destroy anything, as MCP assumes.
const (
	// ToolReads changes nothing: it lists, reads and measures.
	ToolReads ToolEffect = "read"
	// ToolChanges changes state but loses no data: it starts, stops or creates.
	ToolChanges ToolEffect = "change"
	// ToolDestroys may lose data: it removes or re-creates.
	ToolDestroys ToolEffect = "destroy"
)

// MCPService is the injector name of the [MCP] the mcp module provides.
const MCPService = "mcp"

// MCP describes lo's MCP server and turns it on and off, as the dashboard's settings do.
type MCP interface {
	// Info is whether the server is on, how an agent's client starts it and the tools a session started now offers.
	Info(ctx context.Context) (MCPInfo, error)
	// SetEnabled turns the server on or off in the machine settings. Off, `lo mcp` does not start, and sessions
	// already running refuse every call.
	SetEnabled(ctx context.Context, enabled bool) (MCPInfo, error)
}

// MCPInfo is whether lo's MCP server is on, how to register it in an agent's client and what it offers.
type MCPInfo struct {
	Enabled bool `json:"enabled"`
	// Command is the absolute path of this lo binary; the client runs it with the argument mcp. A path works
	// in clients that do not get the shell's PATH.
	Command string    `json:"command"`
	Tools   []MCPTool `json:"tools"`
}

// MCPTool is one tool of lo's MCP server.
type MCPTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Plugin is the plugin that adds it; empty for lo's own.
	Plugin string     `json:"plugin,omitempty"`
	Effect ToolEffect `json:"effect,omitempty"`
}

// DashboardService is the injector name of the [Dashboard] the ui module provides.
const DashboardService = "ui"

// Dashboard is the web dashboard's server, `lo ui serve`, as other modules reach it.
type Dashboard interface {
	// Stop ends the server of this home and returns once it has ended; ran says whether one ran.
	Stop(ctx context.Context) (ran bool, err error)
	// Restart has the lo at exe serve in place of the server of this home, on the same port, and returns once it
	// answers; ran says whether a server ran. Without one it starts none.
	Restart(ctx context.Context, exe string) (ran bool, err error)
}
