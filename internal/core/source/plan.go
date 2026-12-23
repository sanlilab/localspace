package source

import (
	"context"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/remote"
	"github.com/sanlilab/localspace/internal/core/template"
	"github.com/sanlilab/localspace/sdk"
)

// Planned is what [Resolve] would do with one repository.
type Planned struct {
	// Source is the source it would choose. Its Commit is empty when the branch is not on this machine yet.
	Source contract.Source
	// Clone means that it would clone the repository first.
	Clone bool
	// Err is why it would refuse.
	Err error
}

// Plan is [Resolve] as a preview: it clones and fetches nothing, and asks each origin for its branches instead, all at
// once. The error is for picks that fit no repository; what is wrong with one repository is in its [Planned], such as
// an origin that does not answer before ctx ends.
func Plan(
	ctx context.Context,
	t template.Template,
	packages []string,
	picks map[string]string,
	match string,
) ([]Planned, error) {
	services := servicesByRepo(t, packages)

	explicit, err := pickedRefs(t, picks)
	if err != nil {
		return nil, err
	}

	out := make([]Planned, len(services))

	var wg sync.WaitGroup

	for i, repo := range slices.Sorted(maps.Keys(services)) {
		wg.Go(func() {
			p := planRepo(ctx, t, newResolver(t, match), repo, explicit[repo])
			p.Source.Repo, p.Source.Services = repo, services[repo]
			out[i] = p
		})
	}

	wg.Wait()

	return out, nil
}

func planRepo(ctx context.Context, t template.Template, r resolver, repo, explicit string) Planned {
	if isPath(explicit) {
		s, err := checkoutAt(ctx, repo, config.ExpandHome(explicit))

		return Planned{Source: s, Err: err}
	}

	g, url := repoGit{dir: t.RepoDir(repo)}, t.Repos[repo].URL

	if url != "" {
		cloned, err := isClone(ctx, url, g.dir)
		if err != nil {
			return Planned{Err: err}
		}

		if !cloned {
			return r.planClone(ctx, repo, url, explicit)
		}
	}

	if _, err := g.run(ctx, "rev-parse", "--git-dir"); err != nil {
		return Planned{Err: contract.Errorf(contract.NotFound, "repo %s: %s is not a git repository", repo, g.dir)}
	}

	remotes, err := g.lines(ctx, "remote")
	if err != nil {
		return Planned{Err: err}
	}

	hasOrigin := slices.Contains(remotes, origin)
	if hasOrigin {
		if r.heads, err = headsOf(ctx, g, repo, origin); err != nil {
			return Planned{Err: err}
		}
	}

	s, err := r.locate(ctx, g, repo, explicit, hasOrigin)

	// A branch that origin has and this machine did not fetch yet.
	if e, ok := errors.AsType[*contract.Error](
		err,
	); ok && e.Code == contract.NotFound &&
		slices.Contains(r.heads, s.Ref) {
		s.Location, err = contract.OnOrigin, nil
	}

	// One that this machine fetched and origin has no more.
	if err == nil && hasOrigin && s.Location == contract.OnOrigin && !slices.Contains(r.heads, s.Ref) {
		err = contract.Errorf(contract.NotFound, "repo %s has no branch %s on origin any more", repo, s.Ref)
	}

	return Planned{Source: s, Err: err}
}

// planClone is the plan of a repository that is not on this machine: every branch of it is on origin.
func (r resolver) planClone(ctx context.Context, repo, url, explicit string) Planned {
	p := Planned{Clone: true, Source: contract.Source{Location: contract.OnOrigin}}

	// git needs a directory to run in, and the clone has none yet.
	g := repoGit{dir: os.TempDir()}

	if r.heads, p.Err = headsOf(ctx, g, repo, url); p.Err != nil {
		return p
	}

	p.Source.Ref, p.Source.ChosenBy, p.Err = r.pick(repo, explicit, r.filterHeads())
	if p.Err == nil && !slices.Contains(r.heads, p.Source.Ref) {
		p.Err = contract.Errorf(
			contract.NotFound,
			"repo %s has no branch %s on %s",
			repo,
			p.Source.Ref,
			remote.Hide(url),
		)
	}

	return p
}

// filterHeads are the branches of origin that match, none without a match.
func (r resolver) filterHeads() []string {
	if r.matcher == nil {
		return nil
	}

	return r.filter(r.heads)
}

// headsOf asks from, a URL or the name of a remote of g, for its branches; it writes nothing to g.
func headsOf(ctx context.Context, g repoGit, repo, from string) ([]string, error) {
	args := []string{"ls-remote", "--heads", "--", from}
	cmd := g.command(ctx, args...)
	// git reaches from through a program of its own, such as ssh, which would wait on for an answer without git.
	sdk.EndGroupOnCancel(cmd)

	out, err := output(cmd, args)
	if err != nil {
		// git repeats the URL, which may hold a password.
		shown := remote.Hide(from)

		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, contract.Errorf(contract.Unavailable, "repo %s: %s does not answer", repo, shown)
		}

		return nil, contract.Errorf(contract.Unavailable, "repo %s: %s does not tell its branches: %s", repo, shown,
			strings.ReplaceAll(err.Error(), from, shown))
	}

	heads := []string{}

	for line := range strings.SplitSeq(out, "\n") {
		if _, branch, ok := strings.Cut(line, "\trefs/heads/"); ok {
			heads = append(heads, branch)
		}
	}

	return heads, nil
}
