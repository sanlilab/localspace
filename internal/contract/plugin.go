package contract

import "context"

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
