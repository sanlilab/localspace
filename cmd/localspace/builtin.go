package main

import (
	"slices"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/core"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/modules/cli"
	"github.com/sanlilab/localspace/internal/modules/engine/docker"
	"github.com/sanlilab/localspace/internal/modules/engine/native"
	"github.com/sanlilab/localspace/internal/modules/mcp"
	"github.com/sanlilab/localspace/internal/modules/proxy/caddy"
	"github.com/sanlilab/localspace/internal/modules/resource/mongo"
	"github.com/sanlilab/localspace/internal/modules/resource/postgres"
	"github.com/sanlilab/localspace/internal/modules/resource/redis"
	s3 "github.com/sanlilab/localspace/internal/modules/resource/s3"
	"github.com/sanlilab/localspace/internal/modules/resource/volume"
	secretfile "github.com/sanlilab/localspace/internal/modules/secret/file"
	"github.com/sanlilab/localspace/internal/modules/ui"
)

// builtin are the modules that every lo has, by kind, in the order the kernel registers them. A new one goes into
// the function of its kind. The modules never import each other, so this list, outside internal/modules, is where
// they meet.
func builtin() []kernel.Module {
	return slices.Concat(foundation(), secrets(), engines(), resources(), proxies(), surfaces())
}

// foundation is what the other modules stand on: the settings, the core, and the commands that call it.
func foundation() []kernel.Module {
	return []kernel.Module{config.Module{}, core.Module{}, cli.Module{}}
}

// secrets are the stores that ${secret:...} in a template reads.
func secrets() []kernel.Module {
	return []kernel.Module{secretfile.Module()}
}

// engines run the units of services and resources.
func engines() []kernel.Module {
	return []kernel.Module{docker.Module(), native.Module()}
}

// resources are the kinds a template's resources can be.
func resources() []kernel.Module {
	return []kernel.Module{postgres.Module(), redis.Module(), mongo.Module(), s3.Module(), volume.Module()}
}

// proxies give the services of workspaces their URLs.
func proxies() []kernel.Module {
	return []kernel.Module{caddy.Module()}
}

// surfaces are what people and agents use besides the commands: the dashboard and the MCP server.
func surfaces() []kernel.Module {
	return []kernel.Module{ui.Module{}, mcp.Module{}}
}
