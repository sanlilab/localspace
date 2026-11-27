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
	s, dir, rev, err := c.serviceCheckout(ctx, name, service)
	if err != nil {
		return contract.SourceHistory{}, err
	}

	h := contract.SourceHistory{Service: service, Source: sourceOf(s), Unsaved: []string{}}
	h.Source.Remote = c.remote(ctx, s.RepoDir)

	if rev == headRev {
		if h.Unsaved, err = source.Unsaved(ctx, dir); err != nil {
			return h, err
		}
	}

	if h.Commits, err = source.Log(ctx, dir, rev, limit); err != nil {
		return h, err
	}

	return h, nil
}

// ServiceCommit implements [contract.Core]: the commit as the service's checkout, else its repository, has it.
func (c *Core) ServiceCommit(ctx context.Context, name, service, sha string) (contract.CommitDetail, error) {
	_, dir, _, err := c.serviceCheckout(ctx, name, service)
	if err != nil {
		return contract.CommitDetail{}, err
	}

	return source.Show(ctx, dir, sha)
}

// headRev is the revision of a checkout's history: what it has checked out now.
const headRev = "HEAD"

// serviceCheckout finds the source of service in workspace name and where to read its history: its checkout at HEAD
// when one exists, else its repository at the recorded commit.
func (c *Core) serviceCheckout(ctx context.Context, name, service string) (db.Source, string, string, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return db.Source{}, "", "", err
	}

	sources, err := c.store.Q().ListSources(ctx, row.ID)
	if err != nil {
		return db.Source{}, "", "", err
	}

	idx := slices.IndexFunc(sources, func(s db.Source) bool {
		return slices.Contains(strings.Split(s.Services, servicesJoinSep), service)
	})
	if idx < 0 {
		return db.Source{}, "", "", contract.Errorf(contract.NotFound,
			"workspace %s has no source for %s; a shared service's source is its shared instance's", name, service)
	}

	s := sources[idx]

	for _, checkout := range []string{s.Path, s.Worktree} {
		if checkout != "" && exists(checkout) {
			return s, checkout, headRev, nil
		}
	}

	return s, s.RepoDir, s.CommitSha, nil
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
