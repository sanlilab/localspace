// Command localspace runs isolated local environments for systems that span several repositories. It is installed
// as both localspace and lo.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/core"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/modules/cli"
	"github.com/sanlilab/localspace/internal/modules/engine/docker"
	"github.com/sanlilab/localspace/internal/modules/engine/native"
	"github.com/sanlilab/localspace/internal/modules/mcp"
	"github.com/sanlilab/localspace/internal/modules/pluginhost"
	"github.com/sanlilab/localspace/internal/modules/proxy/caddy"
	"github.com/sanlilab/localspace/internal/modules/resource/mongo"
	"github.com/sanlilab/localspace/internal/modules/resource/postgres"
	"github.com/sanlilab/localspace/internal/modules/resource/redis"
	s3 "github.com/sanlilab/localspace/internal/modules/resource/s3"
	"github.com/sanlilab/localspace/internal/modules/resource/volume"
	secretfile "github.com/sanlilab/localspace/internal/modules/secret/file"
	"github.com/sanlilab/localspace/internal/modules/ui"
)

// version is set at release time with -ldflags "-X main.version=...".
var version string

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx)

	stop()
	os.Exit(code)
}

func run(ctx context.Context) int {
	relocate()

	k, err := newKernel(
		kernel.Options{Version: version, Stdout: os.Stdout, Stderr: os.Stderr, After: noticeAfter(os.Stderr)},
		pluginhost.Module{},
	)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "lo: %v\n", err)

		return 1
	}

	return k.Run(ctx, os.Args[1:])
}

// newKernel is lo: the kernel with every built-in module, and plugins, the installed ones that the plugin host finds.
func newKernel(opts kernel.Options, plugins pluginhost.Module) (*kernel.Kernel, error) {
	return kernel.New(
		opts,
		config.Module{},
		core.Module{},
		cli.Module{},
		secretfile.Module(),
		docker.Module(),
		native.Module(),
		postgres.Module(),
		redis.Module(),
		mongo.Module(),
		s3.Module(),
		volume.Module(),
		caddy.Module(),
		ui.Module{},
		mcp.Module{},
		plugins, // last: a plugin may not claim a built-in's name
	)
}

// relocate moves the configuration from ~/.config/localspace into ~/.localspace, where it now lives, and says so
// once. A failure leaves the old directory where it is and is told, not fatal.
func relocate() {
	r, moved, err := config.Relocate()

	switch {
	case err != nil:
		_, _ = fmt.Fprintf(os.Stderr, "lo: move the configuration to ~/.localspace: %v\n", err)
	case moved && len(r.Kept) > 0:
		_, _ = fmt.Fprintf(os.Stderr, "lo: moved the configuration from %s to %s; %s exist in both, so %s keeps them\n",
			r.From, r.To, strings.Join(r.Kept, ", "), r.From)
	case moved:
		_, _ = fmt.Fprintf(os.Stderr, "lo: moved the configuration from %s to %s\n", r.From, r.To)
	}
}
