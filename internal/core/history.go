package core

import (
	"context"
	"slices"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// ServiceSource implements [contract.Core]: the checkout's own history when the source is materialized, else the
// recorded commit's in its repository.
func (c *Core) ServiceSource(ctx context.Context, name, service string, limit int) (contract.SourceHistory, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return contract.SourceHistory{}, err
	}

	sources, err := c.store.Q().ListSources(ctx, row.ID)
	if err != nil {
		return contract.SourceHistory{}, err
	}

	idx := slices.IndexFunc(sources, func(s db.Source) bool {
		return slices.Contains(strings.Split(s.Services, servicesJoinSep), service)
	})
	if idx < 0 {
		return contract.SourceHistory{}, contract.Errorf(contract.NotFound,
			"workspace %s has no source for %s; a shared service's source is its shared instance's", name, service)
	}

	s := sources[idx]
	h := contract.SourceHistory{Service: service, Source: sourceOf(s), Unsaved: []string{}}
	h.Source.Remote = c.remote(ctx, s.RepoDir)

	dir, rev := s.RepoDir, s.CommitSha

	for _, checkout := range []string{s.Path, s.Worktree} {
		if checkout != "" && exists(checkout) {
			dir, rev = checkout, "HEAD"

			if h.Unsaved, err = source.Unsaved(ctx, checkout); err != nil {
				return h, err
			}

			break
		}
	}

	if h.Commits, err = source.Log(ctx, dir, rev, limit); err != nil {
		return h, err
	}

	return h, nil
}

// remote is the origin remote of the repository at dir, asked of git once per process.
func (c *Core) remote(ctx context.Context, dir string) contract.Remote {
	if v, ok := c.remotes.Load(dir); ok {
		if r, isRemote := v.(contract.Remote); isRemote {
			return r
		}
	}

	r := source.RemoteOf(ctx, dir)
	c.remotes.Store(dir, r)

	return r
}
