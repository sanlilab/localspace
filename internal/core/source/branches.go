package source

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/template"
)

// Branches lists what a workspace form offers for each repository of t: its local branches and those that its origin
// has now, and the branch an empty choice takes with match. It clones a repository the template gives by URL when its
// clone is not there yet, and fetches nothing else: it asks each origin for the names, for at most wait. When an
// origin does not answer, the list has the branches of the last fetch, and says so.
func (o *Origins) Branches(
	ctx context.Context,
	t template.Template,
	match string,
	wait time.Duration,
) ([]contract.RepoBranches, error) {
	services := servicesByRepo(t, t.PackageRepos(slices.Collect(maps.Keys(t.Services))))
	out, errs := make([]contract.RepoBranches, len(services)), make([]error, len(services))

	var wg sync.WaitGroup

	for i, repo := range slices.Sorted(maps.Keys(services)) {
		out[i] = contract.RepoBranches{Repo: repo, Services: services[repo], Branches: []string{}}

		if err := cloneOf(ctx, t, repo); err != nil {
			out[i].Problem = err.Error()

			continue
		}

		g := repoGit{dir: t.RepoDir(repo)}
		if _, err := g.run(ctx, "rev-parse", "--git-dir"); err != nil {
			out[i].Problem = g.dir + " is not a git repository"

			continue
		}

		wg.Go(func() { errs[i] = o.fill(ctx, &out[i], newResolver(t, match), g, wait) })
	}

	wg.Wait()

	return out, errors.Join(errs...)
}

// fill sets what b tells about the repository g.
func (o *Origins) fill(
	ctx context.Context,
	b *contract.RepoBranches,
	r resolver,
	g repoGit,
	wait time.Duration,
) error {
	b.Remote = RemoteOf(ctx, g.dir)

	local, err := g.lines(ctx, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads")
	if err != nil {
		return err
	}

	remotes, err := g.lines(ctx, "remote")
	if err != nil {
		return err
	}

	hasOrigin := slices.Contains(remotes, origin)

	var onOrigin []string

	if hasOrigin {
		if r.heads, err = o.heads(ctx, g, b.Repo, wait); err != nil {
			b.Problem = "origin does not tell its branches; these are the ones of the last fetch"
		}

		if onOrigin, err = r.onOrigin(ctx, g); err != nil {
			return err
		}
	}

	b.Branches = slices.Compact(slices.Sorted(slices.Values(append(local, onOrigin...))))

	ref, chosenBy, err := r.choose(ctx, g, b.Repo, "", hasOrigin)
	if _, ok := errors.AsType[*contract.Error](err); ok {
		b.Problem = err.Error()

		return nil
	}

	b.Default, b.Matched = ref, chosenBy == contract.ChosenByMatch

	return err
}
