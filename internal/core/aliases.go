package core

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// aliasTarget is an alias of a template and the service of a workspace that a checkout points it at.
type aliasTarget struct {
	host    string
	service string
}

// heldAliases are the aliases that workspace row answers now, each with its service: the holds that the template t
// still lists for that service, so an alias a template dropped reaches nothing.
func (c *Core) heldAliases(ctx context.Context, row db.Workspace, t template.Template) (map[string]string, error) {
	holds, err := c.store.Q().ListAliasHoldsOf(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("read aliases of %s: %w", row.Name, err)
	}

	out := map[string]string{}

	for _, h := range holds {
		if s, ok := t.Services[h.Service]; ok && s.Expose && slices.Contains(s.Aliases, h.Host) {
			out[h.Host] = h.Service
		}
	}

	return out, nil
}

// showAliases lists on each of services the aliases that workspace row answers for it; a template that no longer
// loads, or a read that fails, lists none.
func (c *Core) showAliases(
	ctx context.Context,
	row db.Workspace,
	t template.Template,
	services []contract.ServiceState,
) {
	held, err := c.heldAliases(ctx, row, t)
	if err != nil {
		return
	}

	for i := range services {
		services[i].Aliases = aliasesOf(held, services[i].Name)
	}
}

// aliasesOf are the aliases of held, host to service, that reach service name, sorted.
func aliasesOf(held map[string]string, name string) []string {
	var out []string

	for host, svc := range held {
		if svc == name {
			out = append(out, host)
		}
	}

	slices.Sort(out)

	return out
}

// aliasTargets are the aliases of l's template with the services they reach, sorted by host: those of the exposed
// services that run in l, not those that run elsewhere.
func aliasTargets(l *loaded) []aliasTarget {
	var out []aliasTarget

	for _, name := range slices.Sorted(maps.Keys(l.t.Services)) {
		s := l.t.Services[name]
		if !s.Expose || l.away(name) {
			continue
		}

		for _, host := range s.Aliases {
			out = append(out, aliasTarget{host: host, service: name})
		}
	}

	slices.SortFunc(out, func(a, b aliasTarget) int { return strings.Compare(a.host, b.host) })

	return out
}

// heldAlias names the workspace of an alias hold.
func (c *Core) heldAlias(ctx context.Context, h db.AliasHold) contract.HeldAlias {
	return contract.HeldAlias{Host: h.Host, Workspace: c.workspaceName(ctx, h.WorkspaceID), Service: h.Service}
}

// workspaceName is the name of workspace id, or the id when it is gone.
func (c *Core) workspaceName(ctx context.Context, id string) string {
	if ws, err := c.store.Q().GetWorkspaceByID(ctx, id); err == nil {
		return ws.Name
	}

	return id
}

// frees reports whether a checkout of l that points the aliases of targets frees hold h: it is an alias of l's
// template that l no longer lists.
func frees(h db.AliasHold, l *loaded, targets []aliasTarget) bool {
	listed := func(t aliasTarget) bool { return t.host == h.Host }

	return h.Template == l.row.Template && !slices.ContainsFunc(targets, listed)
}

// planAliases are the aliases a checkout of l would point at its services, with the workspace each comes from, and
// the aliases of the same template that it would free because l does not list them.
func (c *Core) planAliases(
	ctx context.Context,
	l *loaded,
	targets []aliasTarget,
) ([]contract.PlannedAlias, []contract.HeldAlias, error) {
	holds, err := c.store.Q().ListAliasHolds(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("read aliases: %w", err)
	}

	byHost := lo.KeyBy(holds, func(h db.AliasHold) string { return h.Host })
	planned := make([]contract.PlannedAlias, 0, len(targets))

	for _, t := range targets {
		p := contract.PlannedAlias{Host: t.host, Service: t.service}

		if h, ok := byHost[t.host]; ok && (h.WorkspaceID != l.row.ID || h.Service != t.service) {
			from := c.heldAlias(ctx, h)
			p.From = &from
		}

		planned = append(planned, p)
	}

	var freed []contract.HeldAlias

	for _, h := range holds {
		if frees(h, l, targets) {
			freed = append(freed, c.heldAlias(ctx, h))
		}
	}

	return planned, freed, nil
}

// holdAliases points the aliases of l's template at targets, taking each from the workspace that had it, and frees
// the template's other aliases that something held. It leaves every service running.
func (c *Core) holdAliases(ctx context.Context, l *loaded, targets []aliasTarget) error {
	q := c.store.Q()

	holds, err := q.ListAliasHolds(ctx)
	if err != nil {
		return fmt.Errorf("read aliases: %w", err)
	}

	for _, h := range holds {
		if frees(h, l, targets) {
			if err = q.DeleteAliasHold(ctx, h.Host); err != nil {
				return fmt.Errorf("free alias %s: %w", h.Host, err)
			}
		}
	}

	for _, t := range targets {
		if err = q.PutAliasHold(ctx, db.PutAliasHoldParams{
			Host: t.host, Template: l.row.Template, WorkspaceID: l.row.ID, Service: t.service,
		}); err != nil {
			return fmt.Errorf("point alias %s at %s: %w", t.host, l.row.Name, err)
		}
	}

	return nil
}

// heldAll are the checkouts of this machine: the canonical ports forwarded and the aliases pointed at a workspace.
func (c *Core) heldAll(ctx context.Context) (contract.Held, error) {
	rows, err := c.store.Q().ListCheckouts(ctx)
	if err != nil {
		return contract.Held{}, fmt.Errorf("read checkouts: %w", err)
	}

	holds, err := c.store.Q().ListAliasHolds(ctx)
	if err != nil {
		return contract.Held{}, fmt.Errorf("read aliases: %w", err)
	}

	return contract.Held{
		Ports:   c.held(ctx, rows),
		Aliases: lo.Map(holds, func(h db.AliasHold, _ int) contract.HeldAlias { return c.heldAlias(ctx, h) }),
	}, nil
}
