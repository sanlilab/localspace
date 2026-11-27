// Package volume is the built-in volume resource: a named container volume per workspace, extracted from a
// tarball seed when it is created, and mounted into services through their mounts field.
package volume

import (
	"context"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the name the resource is provided under.
const ServiceName = "resource.volume"

// attrName is the volume's name, the one attribute references read.
const attrName = "name"

// Module plugs the resource into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register provides the resource.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.Resource](r.Injector(), ServiceName, Resource{})

	return nil
}

// Resource implements [contract.Resource] for volumes.
type Resource struct{}

// Name is the volume's name, which services' mounts use too.
func Name(r contract.ResourceSpec) string {
	return "ls-" + r.Owner + "-" + r.Name
}

// Isolations implements [contract.Resource]: a volume always belongs to one workspace.
func (Resource) Isolations() []contract.Isolation { return []contract.Isolation{contract.Instance} }

// DefaultPort implements [contract.Resource]: a volume has no server.
func (Resource) DefaultPort() int { return 0 }

// Instance implements [contract.Resource]: there is nothing to run.
func (Resource) Instance(contract.ResourceSpec, string) (*contract.Unit, error) {
	return nil, nil //nolint:nilnil // no server is the answer for a volume
}

// SharedServer implements [contract.Resource]: volumes have no server.
func (Resource) SharedServer(int) (*contract.Unit, error) {
	return nil, nil //nolint:nilnil // no server is the answer for a volume
}

// Provide implements [contract.Resource]: creates the volume and, the first time, extracts the seed into it.
func (Resource) Provide(ctx context.Context, r contract.ResourceSpec, p contract.Provision) (map[string]string, error) {
	name := Name(r)

	created, err := p.Engine.EnsureVolume(ctx, p.Endpoint, r.Owner, name)
	if err != nil {
		return nil, err
	}

	if created && r.Seed != "" {
		u := contract.Unit{
			Owner: r.Owner, Name: r.Name + "-seed", Endpoint: p.Endpoint, Image: "alpine:3",
			Mounts: []contract.Mount{
				{Source: name, Target: "/data"},
				{Source: r.Seed, Target: "/seed.tgz", Bind: true, ReadOnly: true},
			},
		}

		if _, err = p.Engine.RunOnce(ctx, u, []string{"tar", "-xzf", "/seed.tgz", "-C", "/data"}, nil); err != nil {
			return nil, err
		}
	}

	return map[string]string{attrName: name}, nil
}

// Attributes implements [contract.Resource].
func (Resource) Attributes() []string { return []string{attrName} }

// References implements [contract.Resource].
func (Resource) References(r contract.ResourceSpec, _ map[string]string, _ contract.Address) map[string]string {
	return map[string]string{attrName: Name(r)}
}

// Drop implements [contract.Resource]: the core removes the volume through the engine, which checks its label.
func (Resource) Drop(context.Context, contract.ResourceSpec, contract.Provision, map[string]string) error {
	return nil
}
