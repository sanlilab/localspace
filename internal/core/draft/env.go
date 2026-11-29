package draft

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
)

// resolveEnv turns each service's variables that address a database or another service into references, so each
// workspace gets its own. Other variables stay where they are: a dotenv file is still read by the service, only a
// compose file's literal values need copying.
func (d *drafter) resolveEnv() {
	for _, s := range d.sortedServices() {
		seen := map[string]bool{}

		for _, v := range s.vars {
			if seen[v.key] || v.key == portKey {
				continue
			}

			seen[v.key] = true

			if value, why, ok := d.reference(s, v); ok {
				s.env = append(s.env, envVar{key: v.key, value: value, why: why})
			} else if v.compose && !strings.Contains(v.value, "${") {
				s.env = append(s.env, envVar{key: v.key, value: v.value})
			}
		}

		slices.SortFunc(s.env, func(a, b envVar) int { return strings.Compare(a.key, b.key) })
	}
}

// reference is the reference that replaces v of service s, and why when it is a guess; false when v addresses
// nothing of the draft.
func (d *drafter) reference(s *service, v foundVar) (string, string, bool) {
	u, err := url.Parse(v.value)
	if err != nil || u.Host == "" {
		return "", "", false
	}

	switch u.Scheme {
	case "postgres", "postgresql":
		return d.resourceReference(s, v, u, kindPostgres)
	case "redis", "rediss":
		return d.resourceReference(s, v, u, kindRedis)
	case "mongodb", "mongodb+srv":
		return d.resourceReference(s, v, u, kindMongo)
	case "http", "https":
		return d.serviceReference(s, v, u)
	}

	return "", "", false
}

// resourceReference is ${res.url} for the resource v's URL addresses: by its compose name or published port, else
// the only resource of kind, else a new one.
func (d *drafter) resourceReference(s *service, v foundVar, u *url.URL, kind string) (string, string, bool) {
	port := urlPort(u)
	why := ""

	var match *resource

	for _, r := range d.resources {
		if r.kind == kind &&
			(slices.Contains(r.hosts, u.Hostname()) || local(u.Hostname()) && slices.Contains(r.published, port)) {
			match = r

			break
		}
	}

	if match == nil {
		match = d.onlyComposeResource(kind)
		if match != nil {
			why = fmt.Sprintf("%s is %s; the only %s resource", v.from, u.Host, kind)
		}
	}

	if match == nil {
		suffix := "-db"
		if kind == kindRedis {
			suffix = "-redis"
		}

		match = &resource{
			name: d.unique(s.name + suffix), kind: kind,
			why: fmt.Sprintf("%s in %s is a %s URL; no version found, the provider's default", v.key, v.from, kind),
		}
		d.resources = append(d.resources, match)
	}

	value := "${" + match.name + ".url}"
	d.reportEnv(s, v, u, value, why)

	return value, why, true
}

// onlyComposeResource is the one resource of kind a compose file runs, nil when there are none or several. A
// resource drafted for one service's URL is its own, as each service of a system usually has its own database.
func (d *drafter) onlyComposeResource(kind string) *resource {
	var only *resource

	for _, r := range d.resources {
		if r.kind != kind || len(r.hosts) == 0 {
			continue
		}

		if only != nil {
			return nil
		}

		only = r
	}

	return only
}

// serviceReference is ${svc.internal_url}, or public_url for a variable the browser reads, of the service v's URL
// addresses on this machine or by its compose name; an S3 server's URL is its resource's.
func (d *drafter) serviceReference(s *service, v foundVar, u *url.URL) (string, string, bool) {
	host, port := u.Hostname(), urlPort(u)
	if !local(host) && !d.composeHost(host) {
		return "", "", false
	}

	prefix := u.Scheme + "://" + u.Host
	rest, ok := strings.CutPrefix(v.value, prefix)

	if !ok {
		return "", "", false
	}

	for _, r := range d.resources {
		if r.kind == kindS3 && (slices.Contains(r.hosts, host) || slices.Contains(r.published, port)) {
			value := "${" + r.name + ".url}" + rest
			d.reportEnv(s, v, u, value, "")

			return value, "", true
		}
	}

	target := d.listener(s, host, port)
	if target == nil {
		d.guessf("env %s %s=%s addresses no service found here; left to %s", s.name, v.key, u.Host, v.from)

		return "", "", false
	}

	attr, why := "internal_url", ""
	if browserRead(v.key) {
		attr = "public_url"

		if !target.expose.v {
			target.expose = guessed[bool]{v: true, why: fmt.Sprintf("%s of %s is read by the browser", v.key, s.name)}
		}
	}

	value := "${" + target.name + "." + attr + "}" + rest
	d.reportEnv(s, v, u, value, why)

	return value, why, true
}

// listener is the service other than s that host:port reaches: by its compose name, else by the port it listens
// on or publishes.
func (d *drafter) listener(s *service, host string, port int) *service {
	for _, t := range d.services {
		if t != s && slices.Contains(t.hosts, host) && t.port.v > 0 {
			return t
		}
	}

	for _, t := range d.services {
		if t != s && (t.port.v == port || slices.Contains(t.published, port)) {
			return t
		}
	}

	return nil
}

func (d *drafter) composeHost(host string) bool {
	return slices.ContainsFunc(d.services, func(s *service) bool { return slices.Contains(s.hosts, host) }) ||
		slices.ContainsFunc(d.resources, func(r *resource) bool { return slices.Contains(r.hosts, host) })
}

func (d *drafter) reportEnv(s *service, v foundVar, u *url.URL, value, why string) {
	status := contract.DraftCertain
	if why != "" {
		status = contract.DraftGuess
	}

	d.finish(status, fmt.Sprintf("env %s %s=%s → %s", s.name, v.key, u.Host, value))
}

// browserRead reports whether a variable is built into code the browser runs, by the prefixes bundlers expose.
func browserRead(key string) bool {
	for _, prefix := range []string{"VITE_", "NEXT_PUBLIC_", "NUXT_PUBLIC_", "PUBLIC_", "REACT_APP_", "EXPO_PUBLIC_"} {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}

	return false
}

func local(host string) bool {
	switch host {
	case "localhost", "127.0.0.1", "0.0.0.0", "::1", "host.docker.internal":
		return true
	}

	return false
}

func urlPort(u *url.URL) int {
	if p, err := strconv.Atoi(u.Port()); err == nil {
		return p
	}

	return defaultPorts()[u.Scheme]
}

// defaultPorts are the ports a URL of each scheme means when it names none.
//
//nolint:mnd // the protocols' well-known ports
func defaultPorts() map[string]int {
	return map[string]int{
		"http": 80, "https": 443, "postgres": 5432, "postgresql": 5432, "redis": 6379, "rediss": 6379,
		"mongodb": 27017,
	}
}
