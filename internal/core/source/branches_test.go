package source_test

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/template"
)

// The form shows what lo new takes, and lo new fetches first: a branch that a teammate pushed since the last fetch
// counts, and one that was deleted does not.
func TestBranchesAreThoseThatOriginHasNow(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	payment := newRepo(t, root, "payment")
	remote, teammate := filepath.Join(root, "payment.git"), filepath.Join(root, "teammate")

	git(t, payment, "push", "--quiet", "origin", "develop:feature/ABC-122-old")
	git(t, payment, "fetch", "--quiet")
	git(t, root, "clone", "--quiet", remote, teammate)
	git(t, teammate, "push", "--quiet", "origin", "origin/develop:refs/heads/feature/ABC-123-new")
	git(t, teammate, "push", "--quiet", "origin", "--delete", "feature/ABC-122-old")

	tmpl := template.Template{
		Defaults: template.Defaults{Ref: "develop"},
		Repos:    map[string]template.Repo{"payment": {Path: payment}},
		Services: map[string]template.Service{"payment": {Repo: "payment"}},
	}

	list := func(o *source.Origins, match string) contract.RepoBranches {
		t.Helper()

		out, err := o.Branches(t.Context(), tmpl, match, time.Minute)
		if err != nil || len(out) != 1 {
			t.Fatalf("got %+v, %v", out, err)
		}

		return out[0]
	}

	origins := source.NewOrigins()

	b := list(origins, "ABC-123")
	if !slices.Equal(b.Branches, []string{"develop", "feature/ABC-123-new"}) {
		t.Errorf("branches %q", b.Branches)
	}

	if b.Default != "feature/ABC-123-new" || !b.Matched || b.Problem != "" {
		t.Errorf("the match takes %+v", b)
	}

	if b = list(origins, "ABC-999"); b.Default != "develop" || b.Matched || b.Problem != "" {
		t.Errorf("a word that finds nothing takes %+v", b)
	}

	if err := os.Rename(remote, remote+".gone"); err != nil {
		t.Fatal(err)
	}

	if b = list(origins, "ABC-123"); !b.Matched || b.Problem != "" {
		t.Errorf("the next letter of the word asked origin again: %+v", b)
	}

	// The last fetch still knows the deleted branch.
	if b = list(source.NewOrigins(), "ABC-122"); b.Default != "feature/ABC-122-old" ||
		!strings.Contains(b.Problem, "last fetch") {
		t.Errorf("without origin: %+v", b)
	}
}

// A template with many repositories on a server that never answers, as without the VPN, holds the form up once and not
// once for each group of questions.
func TestBranchesOfManySilentOriginsTakeOneWait(t *testing.T) {
	t.Parallel()

	silent, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = silent.Close() })

	const (
		repos = 40
		wait  = 2 * time.Second
	)

	root := t.TempDir()
	tmpl := template.Template{
		Defaults: template.Defaults{Ref: "develop"},
		Repos:    map[string]template.Repo{},
		Services: map[string]template.Service{},
	}

	for i := range repos {
		name := fmt.Sprintf("repo-%d", i)
		dir := filepath.Join(root, name)
		git(t, root, "init", "--quiet", dir)
		git(t, dir, "remote", "add", "origin", "http://"+silent.Addr().String()+"/"+name+".git")

		tmpl.Repos[name] = template.Repo{Path: dir}
		tmpl.Services[name] = template.Service{Repo: name}
	}

	start := time.Now()

	out, err := source.NewOrigins().Branches(t.Context(), tmpl, "", wait)
	if took := time.Since(start); err != nil || len(out) != repos || took > 3*wait {
		t.Fatalf("%d repos after %s, %v", len(out), took, err)
	}

	for _, b := range out {
		if !strings.Contains(b.Problem, "last fetch") {
			t.Errorf("%s: %q", b.Repo, b.Problem)
		}
	}
}
