// Package draft drafts a template from the git repositories under a directory, for `lo init`. It
// reads only the directory it is given, as an [fs.FS]: compose files first, then .env files, then workspace files
// for the services of a monorepo, and last what package discover finds in each service's directory. Every value it
// infers rather than reads goes into the YAML with a `# lo init:` comment, so a person knows what to review.
package draft

import (
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
)

// Input is what a draft needs besides the files.
type Input struct {
	// Name is the template's name, for the header and the next command it suggests.
	Name string
	// Root is the absolute path of the directory the files are, for the paths under repos; Home, when Root is
	// under it, is written as ~/.
	Root string
	Home string
	Now  time.Time
}

// Progress receives each step twice: running, then finished.
type Progress func(contract.DraftStep)

// Result is a drafted template.
type Result struct {
	YAML []byte
	// Guesses is how many `# lo init:` comments YAML holds.
	Guesses int
	// Steps are the finished steps, in order.
	Steps []contract.DraftStep
}

// guessed is a value and, when it was inferred rather than read, why: the text of its `# lo init:` comment.
type guessed[T any] struct {
	v   T
	why string
}

type repo struct {
	name string
	// dir is the repository's directory in the files, "." for their root.
	dir string
}

// service is a service of the draft: built from a source in a repo, or an image.
type service struct {
	name  string
	repo  string
	dir   string
	image string
	found discover.Result
	port  guessed[int]
	// portFrom says where a port that was read came from, such as ".env PORT".
	portFrom string
	expose   guessed[bool]
	// hosts are the names a compose file gives it, which other services' URLs use; published its host ports.
	hosts     []string
	published []int
	// vars are its env as found, compose first; env what the template sets.
	vars  []foundVar
	env   []envVar
	notes []string
}

func (s *service) fromSource() bool { return s.image == "" }

// foundVar is a variable as a compose file or a dotenv file sets it.
type foundVar struct {
	key, value string
	// from is the file, such as compose.yaml or .env.example; compose says it came from a compose file, whose
	// variables only compose passes to the service.
	from    string
	compose bool
}

type envVar struct {
	key, value, why string
}

type resource struct {
	name      string
	kind      string
	version   guessed[int]
	why       string
	hosts     []string
	published []int
}

type drafter struct {
	fsys      fs.FS
	in        Input
	progress  Progress
	steps     []contract.DraftStep
	repos     []repo
	services  []*service
	resources []*resource
	// covered are the repos a compose file builds services from, which are not read again.
	covered map[string]bool
}

// Make drafts the template of the repositories in fsys, reporting each step to progress. The error is for files
// with no git repository in them, of which no template can be drafted.
func Make(fsys fs.FS, in Input, progress Progress) (Result, error) {
	d := &drafter{fsys: fsys, in: in, progress: progress, covered: map[string]bool{}}

	d.begin("looking for git repositories")
	d.repos = findRepos(fsys, filepath.Base(in.Root))

	if len(d.repos) == 0 {
		return Result{}, contract.Errorf(contract.Invalid,
			"no git repository in %s or below it; run lo init in a repository or in the directory that holds them",
			in.Root)
	}

	d.finish(contract.DraftCertain, fmt.Sprintf("%d git %s: %s", len(d.repos),
		plural(len(d.repos), "repository", "repositories"), strings.Join(repoNames(d.repos), ", ")))

	d.readCompose()
	d.readRepos()
	d.readServices()
	d.resolveEnv()

	out, guesses, err := render(d)
	if err != nil {
		return Result{}, err
	}

	return Result{YAML: out, Guesses: guesses, Steps: d.steps}, nil
}

func (d *drafter) begin(text string) {
	if d.progress != nil {
		d.progress(contract.DraftStep{Status: contract.DraftRunning, Text: text})
	}
}

func (d *drafter) finish(status contract.DraftStatus, text string) {
	step := contract.DraftStep{Status: status, Text: text}
	d.steps = append(d.steps, step)

	if d.progress != nil {
		d.progress(step)
	}
}

// guess is a finished step that is a guess, or something left out.
func (d *drafter) guessf(format string, args ...any) {
	d.finish(contract.DraftGuess, fmt.Sprintf(format, args...))
}

// taken reports whether a service or resource is called name: both become host names, so they share one space.
func (d *drafter) taken(name string) bool {
	return slices.ContainsFunc(d.services, func(s *service) bool { return s.name == name }) ||
		slices.ContainsFunc(d.resources, func(r *resource) bool { return r.name == name })
}

// unique is name as a key no service or resource has yet: name-2, name-3 after the first.
func (d *drafter) unique(name string) string {
	name = key(name)
	if !d.taken(name) {
		return name
	}

	for n := 2; ; n++ {
		if candidate := fmt.Sprintf("%s-%d", name, n); !d.taken(candidate) {
			return candidate
		}
	}
}

func (d *drafter) repoNamed(name string) *repo {
	for i := range d.repos {
		if d.repos[i].name == name {
			return &d.repos[i]
		}
	}

	return nil
}

func (d *drafter) sortedServices() []*service {
	return slices.SortedFunc(
		slices.Values(d.services),
		func(a, b *service) int { return strings.Compare(a.name, b.name) },
	)
}

func repoNames(repos []repo) []string {
	names := make([]string, 0, len(repos))
	for _, r := range repos {
		names = append(names, r.name)
	}

	return names
}

// key turns name into a service or resource key, a DNS label: lowercase letters, digits and dashes.
func key(name string) string {
	var b strings.Builder

	dash := false

	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)

			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')

			dash = true
		}
	}

	const maxLabel = 63

	out := strings.TrimRight(b.String(), "-")
	if len(out) > maxLabel {
		out = strings.TrimRight(out[:maxLabel], "-")
	}

	if out == "" {
		return "app"
	}

	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
