package template

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sanlilab/localspace/internal/config"
)

// Names a host takes: the workspace's slug and the service's name.
const (
	placeholderWorkspace = "{workspace}"
	placeholderService   = "{service}"
	// sampleWorkspace stands for a workspace in the messages about a host; it is not a real one.
	sampleWorkspace = "shop-a"
	// longestLabel is a DNS label's length limit, which a workspace's slug may reach.
	longestLabel = 63
	// longestHost is the length limit of a host name.
	longestHost = 253
)

// placeholder is anything in braces, which a host may carry only as {workspace} or {service}.
var placeholder = regexp.MustCompile(`\{[^{}]*\}`)

// HostFor is the host name of service name in workspace, the slug of the workspace's name: the service's host with
// {workspace} and {service} replaced. It is empty when the service has no host of its own.
func (s Service) HostFor(name, workspace string) string {
	if s.Host == "" {
		return ""
	}

	return strings.NewReplacer(placeholderService, name, placeholderWorkspace, workspace).Replace(s.Host)
}

// HasFixedHost reports whether s has a host that every workspace of the template shares, one without {workspace}.
func (s Service) HasFixedHost() bool {
	return s.Host != "" && !strings.Contains(s.Host, placeholderWorkspace)
}

func (c *checker) checkDomains() {
	for _, d := range c.t.Domains {
		if err := config.ValidateDNSDomain(d); err != nil {
			c.addf([]string{"domains"}, "%s", err)
		}
	}
}

// servicePath is the place of a field of service name in the file, for a problem.
func servicePath(name string, field ...string) []string {
	return append([]string{"services", name}, field...)
}

// checkHosts checks the host of each service: it names an exposed service, is a valid host name under one of the
// template's domains, and no two services make the same name.
func (c *checker) checkHosts() {
	owner := map[string]string{}

	for _, name := range slices.Sorted(maps.Keys(c.t.Services)) {
		s := c.t.Services[name]
		if s.Host == "" {
			continue
		}

		at := servicePath(name, "host")

		if !s.Expose {
			c.addf(at, "host is the public name of an exposed service; add expose: true to %q", name)
		}

		if msg := hostProblem(s, name); msg != "" {
			c.addf(at, "%s", msg)

			continue
		}

		host := s.HostFor(name, sampleWorkspace)

		if !slices.ContainsFunc(c.t.Domains, func(d string) bool { return strings.HasSuffix(host, "."+d) }) {
			c.addf(at, "host %q must be under one of the domains of the template, listed under domains", s.Host)
		}

		if other, dup := owner[host]; dup {
			c.addf(at, "services %q and %q have the same host %q", other, name, host)
		}

		owner[host] = name
	}
}

// checkAliases checks the aliases of each service: they belong to an exposed service, each is a valid lowercase host
// name under one of the template's domains, and no two services share an alias or name it as their host.
func (c *checker) checkAliases() {
	owner := map[string]string{}
	hosts := map[string]bool{}

	for name, s := range c.t.Services {
		if s.Host != "" {
			hosts[s.Host], hosts[s.HostFor(name, sampleWorkspace)] = true, true
		}
	}

	for _, name := range slices.Sorted(maps.Keys(c.t.Services)) {
		s := c.t.Services[name]
		if len(s.Aliases) == 0 {
			continue
		}

		if !s.Expose {
			c.addf(servicePath(name, "aliases"),
				"aliases are the fixed names of an exposed service; add expose: true to %q", name)
		}

		for i, alias := range s.Aliases {
			at := servicePath(name, "aliases", strconv.Itoa(i))

			if msg := aliasProblem(alias, c.t.Domains); msg != "" {
				c.addf(at, "%s", msg)

				continue
			}

			switch other, dup := owner[alias]; {
			case dup && other == name:
				c.addf(at, "alias %q is listed twice", alias)
			case dup:
				c.addf(at, "services %q and %q have the same alias %q", other, name, alias)
			case hosts[alias]:
				c.addf(at, "alias %q is the host of a service; an alias is a name besides the hosts", alias)
			}

			owner[alias] = name
		}
	}
}

// aliasProblem says what makes alias not a host name under one of domains, or "" when it is one.
func aliasProblem(alias string, domains []string) string {
	switch {
	case alias == "":
		return "an alias is a host name, such as sso.acme.com"
	case placeholder.MatchString(alias):
		return "alias " + alias + " is one fixed name: it has no " + placeholderWorkspace + " or " + placeholderService
	case strings.ToLower(alias) != alias:
		return "alias " + alias + " must be lowercase"
	case len(alias) > longestHost:
		return "alias " + alias + " is longer than 253 characters"
	}

	for label := range strings.SplitSeq(alias, ".") {
		if !validLabel(label) {
			return "alias " + alias + " is not a valid host name: use lowercase letters, digits and dashes, in labels " +
				"separated by dots"
		}
	}

	if !slices.ContainsFunc(domains, func(d string) bool { return strings.HasSuffix(alias, "."+d) }) {
		return "alias " + alias + " must be under one of the domains of the template, listed under domains"
	}

	return ""
}

// hostProblem says what makes the host of s, for service name, not a valid host name, or "" when it is one.
func hostProblem(s Service, name string) string {
	if p := placeholder.FindString(
		strings.NewReplacer(placeholderService, "", placeholderWorkspace, "").Replace(s.Host),
	); p != "" {
		return "unknown " + p + " in host; use " + placeholderWorkspace + " or " + placeholderService
	}

	host := s.HostFor(name, sampleWorkspace)

	if strings.ToLower(host) != host {
		return "host " + s.Host + " must be lowercase"
	}

	for label := range strings.SplitSeq(host, ".") {
		if !validLabel(label) {
			return "host " + s.Host + " is not a valid host name: use lowercase letters, digits and dashes, in labels " +
				"separated by dots"
		}
	}

	// A workspace's slug is up to 63 characters; the name must still fit then.
	if len(s.HostFor(name, strings.Repeat("w", longestLabel))) > longestHost {
		return "host " + s.Host + " is longer than 253 characters for a workspace with a long name"
	}

	return ""
}

// validLabel reports whether label is a DNS label.
func validLabel(label string) bool {
	return config.ValidateSuffix(label) == nil
}
