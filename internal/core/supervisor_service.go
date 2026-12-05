package core

import (
	"context"
	"os"
	"path/filepath"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/autostart"
)

// supervisorSpec is what a login service of this machine's supervisor runs with: the environment that sets the home
// and the configuration directory, so that the service reads what this lo reads.
func (c *Core) supervisorSpec() autostart.Spec {
	return autostart.Spec{
		Home: os.Getenv("LOCALSPACE_HOME"), Config: os.Getenv("XDG_CONFIG_HOME"), Path: os.Getenv("PATH"),
		Log: filepath.Join(c.home, "logs", "supervise.log"),
	}
}

// supervisorService is the supervisor's login service, and whether a supervisor runs now.
func (c *Core) supervisorService() contract.SupervisorService {
	svc := autostart.Find(c.supervisorSpec())
	svc.Running = c.supervised()

	return svc
}

// SetSupervisor implements [contract.Core].
func (c *Core) SetSupervisor(ctx context.Context, s contract.SupervisorConfig) (contract.Settings, error) {
	spec := c.supervisorSpec()

	if !s.Installed {
		if _, err := autostart.Uninstall(ctx, spec); err != nil {
			return contract.Settings{}, err
		}

		return c.Settings(ctx)
	}

	var err error
	if spec.Exe, err = autostart.Executable(); err != nil {
		return contract.Settings{}, err
	}

	if _, err = autostart.Install(ctx, spec); err != nil {
		return contract.Settings{}, err
	}

	return c.Settings(ctx)
}
