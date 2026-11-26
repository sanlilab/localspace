package source

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"slices"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/template"
)

// Branches lists what a workspace form offers for each repository of t: its local and origin branches, and the
// branch an empty choice takes with match. It reads git as it is, without fetching, so it stays fast for a form;
// Resolve fetches when the workspace is created.
func Branches(ctx context.Context, t template.Template, match string) ([]contract.RepoBranches, error) {
	r := resolver{defaultRef: t.Defaults.Ref}
	if match != "" {
		r.match = match
		r.matcher = regexp.MustCompile(`(?i)(^|/)` + regexp.QuoteMeta(match) + `([-_./]|$)`)
	}

	services := servicesByRepo(t)
	out := make([]contract.RepoBranches, 0, len(services))

	for _, repo := range slices.Sorted(maps.Keys(services)) {
		b := contract.RepoBranches{Repo: repo, Services: services[repo], Branches: []string{}}
		g := repoGit{dir: ExpandHome(t.Repos[repo])}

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
