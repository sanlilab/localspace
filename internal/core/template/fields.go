package template

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Repo is a git repository services run code from: the path of its checkout, or the URL localspace clones it from,
// and the ref it uses when nothing else chooses one, which takes the place of defaults.ref. A repo with a URL and no
// path is cloned into the machine's repos directory; with both, into path.
//
//	repos:
//	  api: ~/code/api
//	  web: git@github.com:acme/web.git
//	  frontend: {path: ~/code/frontend, ref: release/next}
//	  booking: {url: https://bitbucket.org/acme/booking.git, ref: main}
type Repo struct {
	Path string `yaml:"path"`
	URL  string `yaml:"url"`
	Ref  string `yaml:"ref"`
}

// scpURL is git's scp-like form of an SSH URL, user@host:path, which has no scheme.
var scpURL = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[^/]`)

// IsGitURL reports whether s is a URL git clones from: https://, http://, ssh://, git:// or file:// with a path, or
// the scp-like user@host:owner/repo.
func IsGitURL(s string) bool {
	if scpURL.MatchString(s) {
		return true
	}

	u, err := url.Parse(s)
	if err != nil || strings.Trim(u.Path, "/") == "" {
		return false
	}

	switch u.Scheme {
	case "https", "http", "ssh", "git":
		return u.Host != ""
	case "file":
		return true
	}

	return false
}

// UnmarshalYAML reads a repo written as a path or a git URL, or as a mapping of path, url and ref.
func (r *Repo) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if IsGitURL(n.Value) {
			r.URL = n.Value
		} else {
			r.Path = n.Value
		}

		return nil
	}

	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: a repo is a path or a git URL, or a mapping of path, url and ref", n.Line)
	}

	// The template decoder's strictness does not reach a custom type, so the keys are checked here.
	for i := 0; i < len(n.Content); i += 2 {
		if key := n.Content[i]; !slices.Contains([]string{"path", "url", "ref"}, key.Value) {
			return fmt.Errorf("line %d: unknown field %q in repo; it takes path, url and ref", key.Line, key.Value)
		}
	}

	type plain Repo

	return n.Decode((*plain)(r))
}

// Install is the install step of a process service, which runs before its setup: by default the one discovery
// finds, such as npm ci; a command in its place; or none.
//
//	install: npm install --legacy-peer-deps
//	install: false
type Install struct {
	Command string
	// Skip drops the install step, so setup does all the work.
	Skip bool
}

// UnmarshalYAML reads install written as a command or as false.
func (i *Install) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		switch n.ShortTag() {
		case "!!str":
			i.Command = n.Value

			return nil
		case "!!bool":
			var on bool
			if err := n.Decode(&on); err != nil {
				return err
			}

			if !on {
				i.Skip = true

				return nil
			}
		}
	}

	return fmt.Errorf("line %d: install is a command, or false for no install step", n.Line)
}

// IsZero reports install left to discovery.
func (i Install) IsZero() bool {
	return i == Install{}
}

// Step is the install that runs given found, what discovery found.
func (i Install) Step(found string) string {
	switch {
	case i.Skip:
		return ""
	case i.Command != "":
		return i.Command
	}

	return found
}
