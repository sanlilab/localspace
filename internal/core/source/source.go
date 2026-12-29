// Package source decides where each repository's code comes from in a workspace and where that ref is found. It
// only reads git state and fetches from origin; making worktrees is a later step, so a refusal here leaves nothing
// half-made.
package source

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/template"
)

const origin = "origin"

// Resolve chooses a source for every repository that a service of t runs from, and for packages, the repositories
// that hold only code the services use. picks maps a service or repository
// name to a branch, or to a path of an existing checkout; match is the --match text, or "". A repository the
// template gives by URL is cloned first when its clone is not there yet. Every repository with an origin remote is
// fetched first, and a failed fetch stops resolution rather than falling back to the default.
func Resolve(
	ctx context.Context,
	t template.Template,
	packages []string,
	picks map[string]string,
	match string,
) ([]contract.Source, error) {
	services := servicesByRepo(t, packages)

	explicit, err := pickedRefs(t, picks)
	if err != nil {
		return nil, err
	}

	r := newResolver(t, match)

	sources := make([]contract.Source, 0, len(services))

	for _, repo := range slices.Sorted(maps.Keys(services)) {
		if !isPath(explicit[repo]) {
			if err = cloneOf(ctx, t, repo); err != nil {
				return nil, err
			}
		}

		s, resolveErr := r.resolve(ctx, repo, t.RepoDir(repo), explicit[repo])
		if resolveErr != nil {
			return nil, resolveErr
		}

		s.Services = services[repo]
		sources = append(sources, s)
	}

	return sources, nil
}

// Chosen are the sources that [Resolve] would choose without a match, as far as picks and t alone tell: the ref of
// each repository, which is empty when neither gives one. It looks for no ref, and asks no origin.
func Chosen(
	ctx context.Context,
	t template.Template,
	packages []string,
	picks map[string]string,
) ([]contract.Source, error) {
	services := servicesByRepo(t, packages)

	explicit, err := pickedRefs(t, picks)
	if err != nil {
		return nil, err
	}

	out := make([]contract.Source, 0, len(services))

	for _, repo := range slices.Sorted(maps.Keys(services)) {
		s := contract.Source{Repo: repo, Ref: cmp.Or(explicit[repo], t.Repos[repo].Ref, t.Defaults.Ref)}

		if isPath(explicit[repo]) {
			if s, err = checkoutAt(ctx, repo, config.ExpandHome(explicit[repo])); err != nil {
				return nil, err
			}
		}

		out = append(out, s)
	}

	return out, nil
}

// servicesByRepo groups the services that run code from a repo, with no service for one of packages that none runs
// from; image services have no source.
func servicesByRepo(t template.Template, packages []string) map[string][]string {
	byRepo := map[string][]string{}

	for _, repo := range packages {
		byRepo[repo] = []string{}
	}

	for _, name := range slices.Sorted(maps.Keys(t.Services)) {
		if s := t.Services[name]; s.FromSource() {
			byRepo[s.Repo] = append(byRepo[s.Repo], name)
		}
	}

	return byRepo
}

// pickedRefs turns service=ref and repo=ref picks into one ref per repository.
func pickedRefs(t template.Template, picks map[string]string) (map[string]string, error) {
	refs := map[string]string{}
	pickedBy := map[string]string{}

	for _, key := range slices.Sorted(maps.Keys(picks)) {
		repo := key
		if s, isService := t.Services[key]; isService {
			if !s.FromSource() {
				return nil, contract.Errorf(contract.Invalid, "%s runs the image %s; it has no source to pick a ref of",
					key, s.Image)
			}

			repo = s.Repo
		} else if _, isRepo := t.Repos[key]; !isRepo {
			return nil, contract.Errorf(contract.Invalid, "%q is neither a service nor a repo of the template", key)
		}

		if prev, ok := refs[repo]; ok && prev != picks[key] {
			return nil, contract.Errorf(contract.Invalid,
				"repo %s would get both %s (from %s) and %s (from %s); services of one repo share its source",
				repo, prev, pickedBy[repo], picks[key], key)
		}

		refs[repo], pickedBy[repo] = picks[key], key
	}

	return refs, nil
}

type resolver struct {
	defaultRef string
	// repos give the refs repos name for themselves, which take the place of defaultRef.
	repos   map[string]template.Repo
	match   string
	matcher *regexp.Regexp
	// heads are the branches of origin as origin tells them, when it was asked; nil reads them as last fetched.
	heads []string
}

// newResolver picks refs for t's repositories: the branch that matches match, when one does, else the default.
func newResolver(t template.Template, match string) resolver {
	r := resolver{defaultRef: t.Defaults.Ref, repos: t.Repos}

	if match != "" {
		r.match = match
		r.matcher = regexp.MustCompile(`(?i)(^|/)` + regexp.QuoteMeta(match) + `([-_./]|$)`)
	}

	return r
}

func (r resolver) resolve(ctx context.Context, repo, dir, explicit string) (contract.Source, error) {
	if isPath(explicit) {
		return checkoutAt(ctx, repo, config.ExpandHome(explicit))
	}

	g := repoGit{dir: dir}

	if _, err := g.run(ctx, "rev-parse", "--git-dir"); err != nil {
		return contract.Source{}, contract.Errorf(contract.NotFound, "repo %s: %s is not a git repository", repo, dir)
	}

	remotes, err := g.lines(ctx, "remote")
	if err != nil {
		return contract.Source{}, fmt.Errorf("repo %s: %w", repo, err)
	}

	hasOrigin := slices.Contains(remotes, origin)
	if hasOrigin {
		if _, fetchErr := g.run(ctx, "fetch", "--quiet", "--prune", origin); fetchErr != nil {
			return contract.Source{}, contract.Errorf(contract.Unavailable,
				"repo %s: fetching origin failed, so its branches are unknown: %w", repo, fetchErr)
		}
	}

	return r.locate(ctx, g, repo, explicit, hasOrigin)
}

// locate chooses the ref of repo and finds it in g, as g is.
func (r resolver) locate(
	ctx context.Context,
	g repoGit,
	repo, explicit string,
	hasOrigin bool,
) (contract.Source, error) {
	ref, chosenBy, err := r.choose(ctx, g, repo, explicit, hasOrigin)
	if err != nil {
		return contract.Source{}, err
	}

	s := contract.Source{Repo: repo, Ref: ref, ChosenBy: chosenBy}

	if chosenBy == contract.ChosenByDefault {
		return locateDefault(ctx, g, s, hasOrigin)
	}

	return locateBranch(ctx, g, s, hasOrigin)
}

// choose picks the ref: the explicit one, else the only branch --match finds (local branches first, then origin),
// else the repo's own ref in the template, else the template's default.
func (r resolver) choose(
	ctx context.Context,
	g repoGit,
	repo, explicit string,
	hasOrigin bool,
) (string, contract.ChosenBy, error) {
	var found []string

	if explicit == "" && r.matcher != nil {
		var err error
		if found, err = r.matching(ctx, g, hasOrigin); err != nil {
			return "", "", fmt.Errorf("repo %s: %w", repo, err)
		}
	}

	return r.pick(repo, explicit, found)
}

// pick is [resolver.choose] once the branches that match are found.
func (r resolver) pick(repo, explicit string, found []string) (string, contract.ChosenBy, error) {
	switch {
	case explicit != "":
		return explicit, contract.ChosenExplicitly, nil
	case len(found) == 1:
		return found[0], contract.ChosenByMatch, nil
	case len(found) > 1:
		return "", "", contract.Errorf(contract.Conflict,
			"repo %s: --match %s finds %s; choose one with %s=<branch>",
			repo, r.match, strings.Join(found, ", "), repo)
	}

	ref := cmp.Or(r.repos[repo].Ref, r.defaultRef)
	if ref == "" {
		return "", "", contract.Errorf(contract.Invalid,
			"repo %s: nothing chose a ref, and the template has no repos.%s.ref or defaults.ref", repo, repo)
	}

	return ref, contract.ChosenByDefault, nil
}

// matching returns the local branches that match, or, when none does, the origin branches that match.
func (r resolver) matching(ctx context.Context, g repoGit, hasOrigin bool) ([]string, error) {
	local, err := g.lines(ctx, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads")
	if err != nil {
		return nil, err
	}

	if found := r.filter(local); len(found) > 0 || !hasOrigin {
		return found, nil
	}

	remote, err := r.onOrigin(ctx, g)

	return r.filter(remote), err
}

// onOrigin are the branches of origin: as origin told them, or without that as last fetched.
func (r resolver) onOrigin(ctx context.Context, g repoGit) ([]string, error) {
	if r.heads != nil {
		return r.heads, nil
	}

	fetched, err := g.lines(ctx, "for-each-ref", "--format=%(refname:lstrip=3)", "refs/remotes/"+origin)

	return slices.DeleteFunc(fetched, func(b string) bool { return b == "HEAD" }), err
}

func (r resolver) filter(branches []string) []string {
	return lo.Filter(branches, func(b string, _ int) bool { return r.matcher.MatchString(b) })
}

// locateDefault takes the default ref from origin, where it is always current, or from the local branch in a
// repository without origin.
func locateDefault(ctx context.Context, g repoGit, s contract.Source, hasOrigin bool) (contract.Source, error) {
	ref := "refs/heads/" + s.Ref
	s.Location = contract.Local

	if hasOrigin {
		ref = "refs/remotes/" + origin + "/" + s.Ref
		s.Location = contract.OnOrigin
	}

	found, err := g.hasRef(ctx, ref)
	if err != nil {
		return s, fmt.Errorf("repo %s: %w", s.Repo, err)
	}

	if !found {
		return s, contract.Errorf(contract.NotFound, "repo %s has no default ref %s", s.Repo, ref)
	}

	return withCommit(ctx, g, s, ref)
}

// locateBranch finds a chosen branch: checked out in a worktree, else local, else on origin.
func locateBranch(ctx context.Context, g repoGit, s contract.Source, hasOrigin bool) (contract.Source, error) {
	worktree, err := g.worktreeOf(ctx, s.Ref)
	if err != nil {
		return s, fmt.Errorf("repo %s: %w", s.Repo, err)
	}

	if worktree != "" {
		s.Location, s.Worktree = contract.InWorktree, worktree

		return withCommit(ctx, g, s, "refs/heads/"+s.Ref)
	}

	candidates := []struct {
		ref      string
		location contract.Location
	}{{"refs/heads/" + s.Ref, contract.Local}}

	if hasOrigin {
		candidates = append(candidates, struct {
			ref      string
			location contract.Location
		}{"refs/remotes/" + origin + "/" + s.Ref, contract.OnOrigin})
	}

	for _, c := range candidates {
		found, refErr := g.hasRef(ctx, c.ref)
		if refErr != nil {
			return s, fmt.Errorf("repo %s: %w", s.Repo, refErr)
		}

		if found {
			s.Location = c.location

			return withCommit(ctx, g, s, c.ref)
		}
	}

	return s, contract.Errorf(contract.NotFound, "repo %s has no branch %s locally or on origin", s.Repo, s.Ref)
}

func withCommit(ctx context.Context, g repoGit, s contract.Source, ref string) (contract.Source, error) {
	commit, err := g.run(ctx, "rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return s, fmt.Errorf("repo %s: %w", s.Repo, err)
	}

	s.Commit = commit

	return s, nil
}

// checkoutAt uses an existing checkout as it is: its current branch, or HEAD when detached.
func checkoutAt(ctx context.Context, repo, path string) (contract.Source, error) {
	g := repoGit{dir: path}

	branch, err := g.run(ctx, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return contract.Source{}, contract.Errorf(contract.NotFound, "repo %s: %s is not a git checkout", repo, path)
	}

	s := contract.Source{
		Repo: repo, Ref: branch, ChosenBy: contract.ChosenExplicitly, Location: contract.InWorktree, Worktree: path,
	}

	return withCommit(ctx, g, s, "HEAD")
}

// isPath tells a checkout path from a branch name: paths start with /, ~/, ./ or ../.
func isPath(ref string) bool {
	return strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "~/") ||
		strings.HasPrefix(ref, "./") || strings.HasPrefix(ref, "../")
}
