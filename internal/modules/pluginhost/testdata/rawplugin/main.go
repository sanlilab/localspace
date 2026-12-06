// Command rawplugin is a plugin that answers lo without the sdk's Serve, as one built with another sdk does: it
// declares the providers in RAWPLUGIN_PROVIDES, each as point.name, and the commands in RAWPLUGIN_COMMANDS, which
// may be what the sdk never declares. It provides and runs nothing.
package main

import (
	"context"
	"os"
	"strings"

	"github.com/hashicorp/go-plugin"

	"github.com/sanlilab/localspace/sdk"
	"github.com/sanlilab/localspace/sdk/pluginv1"
)

type server struct {
	pluginv1.UnimplementedPluginServer
}

func (server) Describe(context.Context, *pluginv1.DescribeRequest) (*pluginv1.Description, error) {
	d := &pluginv1.Description{}

	for _, provided := range strings.Fields(os.Getenv("RAWPLUGIN_PROVIDES")) {
		point, name, _ := strings.Cut(provided, ".")
		d.Provides = append(d.Provides, &pluginv1.Provided{Point: point, Name: name})
	}

	for _, use := range strings.Fields(os.Getenv("RAWPLUGIN_COMMANDS")) {
		d.Commands = append(d.Commands, &pluginv1.CommandSpec{Use: use})
	}

	return d, nil
}

func main() {
	plugin.Serve(&plugin.ServeConfig{
		HandshakeConfig: sdk.Handshake(),
		Plugins:         plugin.PluginSet{sdk.PluginName: &sdk.GRPCPlugin{Impl: server{}}},
		GRPCServer:      plugin.DefaultGRPCServer,
	})
}
