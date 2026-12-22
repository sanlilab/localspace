package source

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/template"
)

// Branches lists what a workspace form offers for each repository of t: its local and origin branches, and the
// branch an empty choice takes with match. It clones a repository the template gives by URL when its clone is not
// there yet, and else reads git as it is, without fetching, so it stays fast for a form; Resolve fetches when the
// workspace is created.
func Branches(ctx context.Context, t template.Template, match string) ([]contract.RepoBranches, error) {
	r := newResolver(t, match)

	services := servicesByRepo(t, t.PackageRepos(slices.Collect(maps.Keys(t.Services))))
	out := make([]contract.RepoBranches, 0, len(services))

	for _, repo := range slices.Sorted(maps.Keys(services)) {
		b := contract.RepoBranches{Repo: repo, Services: services[repo], Branches: []string{}}
		g := repoGit{dir: t.RepoDir(repo)}

		if err := cloneOf(ctx, t, repo); err != nil {
			b.Problem = err.Error()
			out = append(out, b)

			continue
		}

		if _, err := g.run(ctx, "rev-parse", "--git-dir"); err != nil {
			b.Problem = g.dir + " is not a git repository"
			out = append(out, b)

			continue
		}

		b.Remote = RemoteOf(ctx, g.dir)

		local, err := g.lines(ctx, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads")
		if err != nil {
			return nil, err
		}

		remote, err := g.lines(ctx, "for-each-ref", "--format=%(refname:lstrip=3)", "refs/remotes/"+origin)
		if err != nil {
			return nil, err
		}

		b.Branches = slices.Compact(slices.Sorted(slices.Values(slices.DeleteFunc(append(local, remote...),
			func(name string) bool { return name == "HEAD" }))))

		ref, _, err := r.choose(ctx, g, repo, "", len(remote) > 0)
		if err == nil {
			b.Default = ref
		} else if _, ok := errors.AsType[*contract.Error](err); ok {
			b.Problem = err.Error()
		} else {
			return nil, err
		}

		out = append(out, b)
	}

	return out, nil
}
