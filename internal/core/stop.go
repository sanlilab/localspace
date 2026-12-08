package core

import (
	"context"
	"errors"
	"fmt"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/autostart"
)

// Stop implements [contract.Core]. The supervisor goes first, so that nothing starts a service again while the
// workspaces stop; the proxy and the DNS server go last, once no route needs them.
func (c *Core) Stop(ctx context.Context) (contract.Stopped, error) {
	var (
		out  contract.Stopped
		errs []error
		err  error
	)

	if out.Supervisor, err = autostart.Stop(ctx, c.supervisorSpec()); err != nil {
		errs = append(errs, err)
	}

	list, err := c.List(ctx)
	if err != nil {
		return out, errors.Join(append(errs, err)...)
	}

	for _, ws := range list {
		if ws.Status == contract.StatusCreated || ws.Status == contract.StatusDown {
			continue
		}

		// Every workspace stops, so one that another reaches through an external part goes too.
		if _, err = c.Down(ctx, ws.Name, nil, true); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ws.Name, err))

			continue
		}

		out.Workspaces = append(out.Workspaces, ws.Name)
	}

	if out.Checkout, err = c.ReleaseCheckout(ctx); err != nil {
		errs = append(errs, fmt.Errorf("checkout: %w", err))
	}

	if out.DNS, err = c.removeDNSContainer(ctx); err != nil {
		errs = append(errs, contract.Errorf(contract.Unavailable, "dns: %w", err))
	}

	if out.Proxy, err = c.stopProxy(ctx); err != nil {
		errs = append(errs, err)
	}

	return out, errors.Join(errs...)
}

// stopProxy removes the proxy when it runs and lo can remove it, and reports whether it did. The next lo up that
// exposes a service starts it again.
func (c *Core) stopProxy(ctx context.Context) (bool, error) {
	p, err := c.proxy()
	if err != nil {
		return false, nil //nolint:nilerr // no proxy is configured, so none runs.
	}

	remover, ok := p.(contract.ProxyRemover)
	if !ok {
		return false, nil
	}

	status, err := p.Status(ctx)
	if err != nil {
		return false, contract.Errorf(contract.Unavailable, "proxy: %w", err)
	}

	if status.State != contract.UnitRunning {
		return false, nil
	}

	return true, c.removeProxy(ctx, remover)
}
