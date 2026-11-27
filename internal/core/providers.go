package core

import (
	"context"
	"fmt"
	"slices"

	"github.com/sanlilab/localspace/internal/contract"
)

var _ contract.ProviderUsers = (*Core)(nil)

// ProviderUsers implements [contract.ProviderUsers]: units record the engine they are pinned to and resources the
// provider that created them, so both name what still needs a plugin.
func (c *Core) ProviderUsers(ctx context.Context) (map[string][]string, error) {
	rows, err := c.store.Q().ListProviderUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("read units and resources: %w", err)
	}

	out := map[string][]string{}

	for _, r := range rows {
		name := r.UserName
		if name == "" {
			name = c.ownUnits(r.Owner)
		}

		if !slices.Contains(out[r.Provider], name) {
			out[r.Provider] = append(out[r.Provider], name)
		}
	}

	return out, nil
}

// ownUnits names an owner of units that is localspace itself rather than a workspace or a shared instance.
func (c *Core) ownUnits(owner string) string {
	switch owner {
	case proxyOwner, c.scoped(proxyOwner):
		return "localspace's proxy"
	case serverOwner, c.scoped(serverOwner):
		return "localspace's shared resource servers"
	case checkoutOwner, c.scoped(checkoutOwner):
		return "lo checkout's forwarders"
	default:
		return owner
	}
}
