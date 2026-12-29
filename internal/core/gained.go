package core

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
)

// placeGained places what the template of l gained since the workspace was created, as [Core.New] places it: a new
// repository gets a source, and what has a default remote runs there. It places the services that a start of names,
// all of them when there are none, needs, and reads l again. A service that has a unit but no source, because its
// template gave it a repository later, gets the source too. picks are the branches and remotes that the request
// gives.
func (c *Core) placeGained(ctx context.Context, l *loaded, names []string, picks map[string]string) error {
	if l.row.Mode == contract.ModeWorktree {
		return nil
	}

	selected, err := c.store.Q().ListWorkspaceServices(ctx, l.row.ID)
	if err != nil {
		return fmt.Errorf("read the services of %s: %w", l.row.Name, err)
	}

	needed := l.neededBy(names)
	gained := lo.Filter(needed, func(name string, _ int) bool { return len(selected) == 0 && l.lacks(name) })
	unsourced := lo.Filter(needed, func(name string, _ int) bool {
		s := l.base.Services[name]

		return lo.HasKey(l.units, name) && s.FromSource() && !hasSource(l, s.Repo) && picks[name] == ""
	})

	// Those run here already, so a default remote does not take them away.
	picks = lo.Assign(lo.SliceToMap(unsourced, func(name string) (string, string) { return name, localPick }), picks)

	placed, err := placeRequest(l.full, picks, nil)
	if err != nil {
		return err
	}

	added := slices.Concat(gained, unsourced)
	away := lo.Filter(slices.Sorted(maps.Keys(l.base.Resources)), func(name string, _ int) bool {
		return l.lacks(name) && placed.isAway(name)
	})

	if len(added) == 0 && len(away) == 0 {
		return nil
	}

	if err = c.installServices(ctx, l, l.base, added, placed); err != nil {
		return fmt.Errorf("add %s, which the template of %s gained: %w",
			strings.Join(slices.Concat(added, away), " and "), l.row.Name, err)
	}

	fresh, err := c.load(ctx, l.row)
	if err != nil {
		return err
	}

	*l = *fresh

	return c.syncUnits(ctx, l, gained)
}

// lacks reports whether l has nothing recorded for name, a service or resource of its template: no unit or resource of
// its own, no shared instance and no remote.
func (l *loaded) lacks(name string) bool {
	return !lo.HasKey(l.units, name) && !lo.HasKey(l.resources, name) && !isShared(l, name) && !l.away(name)
}

// neededBy are the services among names, all of l when there are none, with those that they need, sorted. What a
// service that runs elsewhere needs is not needed here.
func (l *loaded) neededBy(names []string) []string {
	if len(names) == 0 {
		return slices.Sorted(maps.Keys(l.base.Services))
	}

	in := map[string]bool{}

	for queue := slices.Clone(names); len(queue) > 0; queue = queue[1:] {
		name := queue[0]
		if !lo.HasKey(l.base.Services, name) || in[name] {
			continue
		}

		in[name] = true

		if !l.away(name) {
			queue = append(queue, l.base.NeedsOf(name)...)
		}
	}

	return slices.Sorted(maps.Keys(in))
}

// withResources are services of l, with the resources that they reach.
func (l *loaded) withResources(services []string) []string {
	return lo.Uniq(slices.Concat(services, lo.FlatMap(services, func(name string, _ int) []string {
		return l.base.ResourcesOf(name)
	})))
}
