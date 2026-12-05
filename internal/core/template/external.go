package template

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/sanlilab/localspace/internal/core/remote"
)

// RefSame is the ref of a workspace source that stands for the branch the consuming workspace runs.
const RefSame = "same"

// ContextSame is the context of a workspace source that stands for the development context of the consuming
// workspace.
const ContextSame = "same"

// External is what the template's services use from outside the workspace, with no service or resource of the
// template behind it. It is one remote, given by its URL, or an ordered list of sources in From, the first that is
// available winning: a service of another workspace on this machine, or a remote.
//
//	external:
//	  stripe:
//	    url: https://api.stripe.com
//	  api:
//	    from:
//	      - workspace: {template: backend, ref: same}
//	      - workspace: {template: backend, ref: main}
//	      - {name: staging, url: https://api.staging.acme.com}
//	    service: api
//	    start: true
type External struct {
	// Remote is the part when it has no From. With From, only its Attrs count: they give what a source lacks.
	Remote `yaml:",inline"`

	// From are the sources to try, in order.
	From []Source `yaml:"from"`
	// Service is the service a workspace source reaches.
	Service string `yaml:"service"`
	// Start starts a workspace source that is found stopped, and so makes it available.
	Start bool `yaml:"start"`
	// Create makes the workspace of a workspace source that is not found, from its template on its ref, and starts it.
	Create bool `yaml:"create"`
}

// Source is one place an external part can come from: a workspace, or a remote given by its URL.
type Source struct {
	Remote `yaml:",inline"`

	Workspace *WorkspaceSource `yaml:"workspace"`
	// Name names a remote source, which a workspace picks as remote:<name>.
	Name string `yaml:"name"`
}

// WorkspaceSource finds a workspace by what it is, not by its name: its template, and either the ref of the
// repository its service runs from, or its development context.
type WorkspaceSource struct {
	// Template is the template of the workspace; in worktree mode it is the name of the repository.
	Template string `yaml:"template"`
	// Ref is a branch, or [RefSame] for the branch of the consuming workspace.
	Ref string `yaml:"ref"`
	// Context is the development context of the workspace: [ContextSame] for the context of the consuming workspace,
	// or a fixed one. It matches workspaces with no repository too. A source has a Ref or a Context.
	Context string `yaml:"context"`
	// Repo is the repository of the consuming workspace whose branch [RefSame] reads, when it has several.
	Repo string `yaml:"repo"`
}

// Linked reports whether the part has a workspace source.
func (e External) Linked() bool {
	return slices.ContainsFunc(e.From, func(s Source) bool { return s.Workspace != nil })
}

// Named is the remote source of the part called name.
func (e External) Named(name string) (Source, bool) {
	i := slices.IndexFunc(e.From, func(s Source) bool { return s.Workspace == nil && s.Name == name })
	if i < 0 {
		return Source{}, false
	}

	return e.From[i], true
}

// RemoteNames are the names of the named remote sources of the part, in order.
func (e External) RemoteNames() []string {
	var out []string

	for _, s := range e.From {
		if s.Workspace == nil && s.Name != "" {
			out = append(out, s.Name)
		}
	}

	return out
}

// checkExternal checks what the template's services use from outside the workspace.
func (c *checker) checkExternal() {
	for _, name := range slices.Sorted(maps.Keys(c.t.External)) {
		at := []string{"external", name}
		e := c.t.External[name]

		c.checkKey(at, name)

		_, isService := c.t.Services[name]
		_, isResource := c.t.Resources[name]

		if isService || isResource {
			c.addf(at, "%q is external and also a service or resource, so references to it are ambiguous", name)
		}

		if len(e.From) == 0 {
			c.checkRemote(at, name, e.Remote)

			if e.Service != "" || e.Start || e.Create {
				c.addf(at, "service, start and create go with a workspace source in from")
			}

			continue
		}

		c.checkSources(at, name, e)
	}
}

// checkSources checks part name, which lists its sources in from.
func (c *checker) checkSources(at []string, name string, e External) {
	if e.URL != "" || e.Ready != "" {
		c.addf(at, "%s lists its sources in from, so a url and its ready go on a source", name)
	}

	c.checkAttrs(at, e.Attrs)

	seen := map[string]bool{}

	for i, s := range e.From {
		path := append(slices.Clone(at), "from", strconv.Itoa(i))

		switch {
		case s.Workspace != nil && (s.URL != "" || s.Ready != "" || s.Name != "" || len(s.Attrs) > 0):
			c.addf(path, "a source is a workspace or a url, not both")
		case s.Workspace != nil:
			c.checkWorkspaceSource(append(path, "workspace"), *s.Workspace)
		default:
			label := fmt.Sprintf("source %d of %s", i+1, name)

			if s.Name != "" {
				label = s.Name
				c.checkKey(append(slices.Clone(path), "name"), s.Name)

				if seen[s.Name] {
					c.addf(append(path, "name"), "%s names two sources %q", name, s.Name)
				}

				seen[s.Name] = true
			}

			c.checkRemote(path, label, s.Remote)
		}
	}

	c.checkCreate(at, e)

	switch linked := e.Linked(); {
	case linked && e.Service == "":
		c.addf(at, "%s reaches a service of a workspace; name it in service", name)
	case !linked && (e.Service != "" || e.Start || e.Create):
		c.addf(at, "service, start and create go with a workspace source in from")
	}
}

// checkCreate refuses create on a part whose workspace sources all match a context: there is no ref to make a
// workspace on.
func (c *checker) checkCreate(at []string, e External) {
	if e.Create && e.Linked() && !slices.ContainsFunc(e.From, func(s Source) bool {
		return s.Workspace != nil && s.Workspace.Context == ""
	}) {
		c.addf(append(slices.Clone(at), "create"),
			"create makes a workspace on a ref; a source with a context has none")
	}
}

// checkAttrs checks the names and values of attributes listed at path.
func (c *checker) checkAttrs(path []string, attrs map[string]string) {
	for _, attr := range slices.Sorted(maps.Keys(attrs)) {
		attrPath := append(slices.Clone(path), "attrs", attr)

		if !attrPattern.MatchString(attr) {
			c.addf(attrPath, "%q is not an attribute name: use letters, digits and _", attr)
		}

		c.checkPlainValue(attrPath, attrs[attr])
	}
}

// checkWorkspaceSource checks a source that finds a workspace by its template and ref.
func (c *checker) checkWorkspaceSource(path []string, w WorkspaceSource) {
	if w.Template == "" {
		c.addf(path, "a workspace source needs the template of the workspace")
	}

	switch {
	case w.Context != "":
		c.checkContextSource(path, w)
	case w.Ref == "":
		c.addf(path, "a workspace source needs a ref: %s, or a branch such as main, or a context", RefSame)
	case w.Repo != "" && w.Ref != RefSame:
		c.addf(append(path, "repo"), "repo says whose branch ref: %s reads; ref %s needs none", RefSame, w.Ref)
	case w.Repo != "" && c.mode == WorktreeMode:
		c.addf(append(path, "repo"), "repo is not used in %s; ref: %s reads the worktree's branch", RepoFileName,
			RefSame)
	case w.Repo != "":
		if _, ok := c.t.Repos[w.Repo]; !ok {
			c.addf(append(path, "repo"), "unknown repo %q; repos are listed under repos", w.Repo)
		}
	case w.Ref == RefSame && c.mode == TemplateMode && len(c.t.Repos) > 1:
		c.addf(path, "ref: %s reads the branch of one repo; name it in repo, one of %s", RefSame,
			strings.Join(slices.Sorted(maps.Keys(c.t.Repos)), ", "))
	}
}

// checkContextSource checks a workspace source that matches by development context.
func (c *checker) checkContextSource(path []string, w WorkspaceSource) {
	switch {
	case w.Ref != "":
		c.addf(append(path, "ref"), "a workspace source matches by ref or by context, not both")
	case w.Repo != "":
		c.addf(append(path, "repo"), "repo goes with ref: %s; a context needs none", RefSame)
	case w.Context != ContextSame && !contextName.MatchString(w.Context):
		c.addf(append(path, "context"),
			"%q is not a context: use %s, or letters, digits, '.', '_' and '-'", w.Context, ContextSame)
	}
}

// checkExternalReference returns what is wrong with reading attr from external part name, or "".
func checkExternalReference(name, attr string, e External) string {
	if _, listed := e.Attrs[attr]; listed || remote.Gives(attr, false) {
		return ""
	}

	// A service of a workspace gives its own attributes, which the template cannot see.
	if e.Linked() {
		return ""
	}

	for _, s := range e.From {
		if _, listed := s.Attrs[attr]; !listed {
			return fmt.Sprintf("a source of %q has no %s; use %s, or list it in its attrs", name, attr,
				strings.Join(remote.ServiceAttrs(), ", "))
		}
	}

	if len(e.From) > 0 {
		return ""
	}

	return fmt.Sprintf("remote %q has no %s; use %s, or list it in its attrs", name, attr,
		strings.Join(remote.ServiceAttrs(), ", "))
}
