package template

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/sanlilab/localspace/internal/core/ref"
	"github.com/sanlilab/localspace/internal/core/remote"
)

// attrPattern is what an attribute's name looks like: a word a reference can read after the dot.
var attrPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Remote is a deployment of a service or resource that already runs elsewhere. localspace never starts, stops or
// removes it: references to the service or resource read its URL and attributes instead.
//
//	remotes:
//	  staging:
//	    url: https://booking.staging.acme.com
//	    ready: /health
//	    attrs: {api_key: ${secret:booking/staging_key}}
type Remote struct {
	// URL is where it answers. It may hold ${secret:...} and ${env:...}.
	URL string `yaml:"url"`
	// Ready says when it is reachable: a path such as /health, which gets an HTTP request with a status below 400,
	// or any other text, a shell command that exits 0. Without it nothing checks.
	Ready string `yaml:"ready"`
	// Attrs are the attributes that references read besides those its URL gives.
	Attrs map[string]string `yaml:"attrs"`
}

// RemoteNames are the names of the remotes of service s, sorted.
func (s Service) RemoteNames() []string {
	return slices.Sorted(maps.Keys(s.Remotes))
}

// RemoteNames are the names of the remotes of resource r, sorted.
func (r Resource) RemoteNames() []string {
	return slices.Sorted(maps.Keys(r.Remotes))
}

// checkExternal checks what the template's services use from outside the workspace.
func (c *checker) checkExternal() {
	for _, name := range slices.Sorted(maps.Keys(c.t.External)) {
		at := []string{"external", name}
		r := c.t.External[name]

		c.checkKey(at, name)

		_, isService := c.t.Services[name]
		_, isResource := c.t.Resources[name]

		if isService || isResource {
			c.addf(at, "%q is external and also a service or resource, so references to it are ambiguous", name)
		}

		c.checkRemote(at, name, r)
	}
}

func (c *checker) checkServiceRemotes(at func(...string) []string, name string, s Service) {
	for _, attr := range slices.Sorted(maps.Keys(s.Attrs)) {
		path := at("attrs", attr)

		switch {
		case !attrPattern.MatchString(attr):
			c.addf(path, "%q is not an attribute name: use letters, digits and _", attr)
		case remote.Gives(attr, false):
			c.addf(path, "%s is a built-in attribute of a service", attr)
		}

		c.checkPlainValue(path, s.Attrs[attr])
	}

	c.checkDefault(at, name, s.Default, s.RemoteNames())

	if s.Default != "" && s.Shared {
		c.addf(at("default"), "%s is shared by default and also uses a remote by default; keep one of them", name)
	}

	for _, rname := range s.RemoteNames() {
		path := at("remotes", rname)
		r := s.Remotes[rname]

		c.checkKey(path, rname)
		c.checkRemote(path, rname, r)

		for _, attr := range slices.Sorted(maps.Keys(s.Attrs)) {
			if _, given := r.Attrs[attr]; !given && !remote.Gives(attr, false) {
				c.addf(path, "remote %q of %s gives no %s, which %s has; add it to attrs", rname, name, attr, name)
			}
		}
	}
}

func (c *checker) checkResourceRemotes(at func(...string) []string, name string, r Resource) {
	c.checkDefault(at, name, r.Default, r.RemoteNames())

	if len(r.Remotes) > 0 && r.Kind == kindVolume {
		c.addf(at("remotes"), "a volume holds files in this machine's engine; it cannot run elsewhere")
	}

	for _, rname := range r.RemoteNames() {
		path := at("remotes", rname)

		c.checkKey(path, rname)
		c.checkRemote(path, rname, r.Remotes[rname])
		c.checkResourceReads(path, name, r.Remotes[rname])
	}
}

// checkDefault refuses a default that names no remote of the service or resource name.
func (c *checker) checkDefault(at func(...string) []string, name, def string, remotes []string) {
	if def == "" || slices.Contains(remotes, def) {
		return
	}

	if len(remotes) == 0 {
		c.addf(at("default"), "default names %q, but %s lists no remotes", def, name)

		return
	}

	c.addf(at("default"), "default names %q, which is not a remote of %s; it has %s", def, name,
		strings.Join(remotes, ", "))
}

// checkRemote checks what every remote needs: a URL, and values that resolve on this machine.
func (c *checker) checkRemote(path []string, name string, r Remote) {
	switch {
	case r.URL == "":
		c.addf(path, "remote %q needs a url", name)
	case !strings.Contains(r.URL, "${") && !remote.IsURL(r.URL):
		c.addf(append(slices.Clone(path), "url"), "url %q is not a URL with a scheme, such as https://host", r.URL)
	default:
		c.checkPlainValue(append(slices.Clone(path), "url"), r.URL)
	}

	for _, attr := range slices.Sorted(maps.Keys(r.Attrs)) {
		attrPath := append(slices.Clone(path), "attrs", attr)

		if !attrPattern.MatchString(attr) {
			c.addf(attrPath, "%q is not an attribute name: use letters, digits and _", attr)
		}

		c.checkPlainValue(attrPath, r.Attrs[attr])
	}
}

// checkResourceReads refuses a remote of resource name that cannot give an attribute of its kind that some env value
// reads: its URL gives url, host, port and name, and its attrs the rest.
func (c *checker) checkResourceReads(path []string, name string, r Remote) {
	for _, attr := range c.readAttrs(name) {
		if _, listed := r.Attrs[attr]; listed || remote.Gives(attr, true) {
			continue
		}

		c.addf(path, "remote of %s gives no %s, which an env value reads; add it to attrs", name, attr)
	}
}

// readAttrs are the attributes that the env values of the template's services read from name, sorted.
func (c *checker) readAttrs(name string) []string {
	seen := map[string]bool{}

	for _, s := range c.t.Services {
		for _, v := range s.Env {
			refs, _ := ref.Scan(v)
			for _, r := range refs {
				if r.Kind == ref.Attr && r.Name == name && r.Attr != "" {
					seen[r.Attr] = true
				}
			}
		}
	}

	return slices.Sorted(maps.Keys(seen))
}

// checkPlainValue checks a value that is read without a service or resource around it: it may hold ${secret:...}
// and ${env:...}, and nothing that depends on a unit of a workspace.
func (c *checker) checkPlainValue(path []string, value string) {
	refs, err := ref.Scan(value)

	for _, r := range refs {
		switch r.Kind {
		case ref.Secret, ref.Env:
			if msg := c.checkReference(r); msg != "" {
				c.addf(path, "%s", msg)
			}
		default:
			c.addf(path, "%s: a remote or an attribute may use ${secret:...} and ${env:...} only", r.Raw)
		}
	}

	if err != nil {
		c.addf(path, "%s", err.Error())
	}
}

// checkRemoteReference returns what is wrong with reading attr from the external part name, or "".
func checkRemoteReference(name, attr string, r Remote) string {
	if _, listed := r.Attrs[attr]; listed || remote.Gives(attr, false) {
		return ""
	}

	return fmt.Sprintf("remote %q has no %s; use %s, or list it in its attrs", name, attr,
		strings.Join(remote.ServiceAttrs(), ", "))
}

// GivesLocally reports whether service name gives attr to references when it runs here: it is one of its attrs, or a
// built-in attribute the service has what it takes for.
func (s Service) GivesLocally(name, attr string) bool {
	if _, listed := s.Attrs[attr]; listed {
		return true
	}

	return localServiceProblem(name, attr, s) == ""
}
