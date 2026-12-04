package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/net/publicsuffix"

	"github.com/sanlilab/localspace/internal/contract"
)

// DNSSettings choose the domains, besides the proxy's, that localspace's DNS server answers on this machine.
type DNSSettings struct {
	Domains []DNSDomain `yaml:"domains"`
}

// DNSDomain is a domain the DNS server answers the names of workspaces under, and the template that asked for it.
//
//	domains:
//	  - acme.com
//	  - {name: foo.bar.com, template: shop}
type DNSDomain struct {
	Name string `yaml:"name"`
	// Template is the template that asked for the domain; empty when someone added it by hand.
	Template string `yaml:"template"`
}

// UnmarshalYAML reads a domain written as a name or as a mapping of name and template.
func (d *DNSDomain) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		d.Name = n.Value

		return nil
	}

	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: a domain is a name, or a mapping of name and template", n.Line)
	}

	// The settings decoder's strictness does not reach a custom type, so the keys are checked here.
	for i := 0; i < len(n.Content); i += 2 {
		if key := n.Content[i]; !slices.Contains([]string{"name", "template"}, key.Value) {
			return fmt.Errorf("line %d: unknown field %q in a domain; it takes name and template", key.Line, key.Value)
		}
	}

	type plain DNSDomain

	return n.Decode((*plain)(d))
}

// MarshalYAML writes a domain as a name, or as a mapping when a template asked for it.
func (d DNSDomain) MarshalYAML() (any, error) {
	if d.Template == "" {
		return d.Name, nil
	}

	type plain DNSDomain

	return plain(d), nil
}

// Names are the domains' names.
func (d DNSSettings) Names() []string {
	out := make([]string, len(d.Domains))
	for i, dom := range d.Domains {
		out[i] = dom.Name
	}

	return out
}

// NeedsServer reports whether the DNS server must run: in domain mode, when the proxy's domain needs it or an
// extra domain is set.
func (d DNSSettings) NeedsServer(p ProxySettings) bool {
	return p.Address == AddressDomain && (p.NeedsDNS() || len(d.Domains) > 0)
}

// Covers reports whether the domains answer names under domain: it is one of them or lies under one.
func Covers(domains []string, domain string) bool {
	return slices.ContainsFunc(domains, func(d string) bool { return Under(domain, d) })
}

// Under reports whether name is domain or a name under it.
func Under(name, domain string) bool {
	return name == domain || strings.HasSuffix(name, "."+domain)
}

// Validate checks the domains of d against the proxy's, which has its defaults filled: each is a valid domain, and
// none is repeated or is the proxy's own.
func (d DNSSettings) Validate(p ProxySettings) error {
	seen := map[string]bool{}

	for _, dom := range d.Domains {
		if err := ValidateDNSDomain(dom.Name); err != nil {
			return contract.Errorf(contract.Invalid, "dns.domains: %w", err)
		}

		if seen[dom.Name] {
			return contract.Errorf(contract.Invalid, "dns.domains: %s is listed twice", dom.Name)
		}

		if dom.Name == p.Domain {
			return contract.Errorf(contract.Invalid,
				"dns.domains: %s is the proxy's domain, which has its own rule", dom.Name)
		}

		seen[dom.Name] = true
	}

	return nil
}

// DNS host name limits: a name is at most 253 characters in labels of at most 63.
const (
	maxHostName = 253
	maxLabel    = 63
	// maxDomain is the longest domain that leaves room for a service label and a workspace label of 63 characters.
	maxDomain = maxHostName - 2*(maxLabel+1)
)

// ValidateSuffix checks a domain that host names go under: one or more lowercase DNS labels, no trailing dot, and
// short enough that the longest service and workspace labels still fit before it in 253 characters.
func ValidateSuffix(domain string) error {
	if domain == "" {
		return errors.New("a domain must not be empty")
	}

	for label := range strings.SplitSeq(domain, ".") {
		if !dnsLabel.MatchString(label) {
			return fmt.Errorf(
				"domain %q must be DNS labels with dots between them: lowercase letters, digits and dashes, "+
					"at most 63 characters each, no dot at the end, such as lo or acme.com",
				domain,
			)
		}
	}

	if len(domain) > maxDomain {
		return fmt.Errorf("domain %q is longer than %d characters, so the longest host names would not fit in %d",
			domain, maxDomain, maxHostName)
	}

	return nil
}

// ValidateDNSDomain checks a domain the DNS server answers: a valid suffix that is not a public suffix, such as com
// or co.uk, since that would take every name under it.
func ValidateDNSDomain(domain string) error {
	if err := ValidateSuffix(domain); err != nil {
		return err
	}

	if suffix, _ := publicsuffix.PublicSuffix(domain); suffix == domain {
		return fmt.Errorf("domain %q is a public suffix; use a domain registered under one, such as acme.%s",
			domain, domain)
	}

	return nil
}

// Registrable reports whether domain is a registrable domain, such as acme.com, not a name under one.
func Registrable(domain string) bool {
	d, err := publicsuffix.EffectiveTLDPlusOne(domain)

	return err == nil && d == domain
}

// HSTSPreloaded reports whether browsers refuse plain HTTP for names under domain: its top-level domain is on the
// preload list.
func HSTSPreloaded(domain string) bool {
	tld := domain[strings.LastIndex(domain, ".")+1:]

	return slices.Contains(
		[]string{"dev", "app", "page", "new", "foo", "bank", "chrome", "google", "gle", "play", "youtube"}, tld)
}
