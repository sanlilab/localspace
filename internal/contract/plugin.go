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

// Tool is a tool coding agents call through lo's MCP server, `lo mcp`. The mcp module provides
// lo's own under tool.<name>, and plugins theirs; a name is taken once.
type Tool interface {
	Spec() ToolSpec
	// Call runs the tool with its arguments, a JSON object its input schema describes, and returns its result as
	// JSON. An [Error] reaches the agent as the tool's error, with its code.
	Call(ctx context.Context, input json.RawMessage) (json.RawMessage, error)
}

// ToolSpec is what an agent sees of a [Tool].
type ToolSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// InputSchema is the JSON Schema (draft 2020-12) of the arguments object.
	InputSchema json.RawMessage `json:"inputSchema"`
}
