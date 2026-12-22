package template

import (
	"maps"
	"slices"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/core/ref"
)

// NeedsOf are the other services that service name depends on or reads in its env, sorted.
func (t Template) NeedsOf(name string) []string {
	s := t.Services[name]
	needs := s.References()

	for _, on := range s.DependsOn {
		needs[on] = true
	}

	return lo.Filter(slices.Sorted(maps.Keys(needs)), func(other string, _ int) bool {
		_, isService := t.Services[other]

		return isService && other != name
	})
}

// Only is t with no other services than names, as a workspace that has only those reads it: the resources that they
// use, the packages that they consume, and no wait for or variable of a service that is left out.
func (t Template) Only(names []string) Template {
	out := t
	out.Services = map[string]Service{}
	resources := map[string]bool{}

	for _, name := range names {
		s, ok := t.Services[name]
		if !ok {
			continue
		}

		for _, other := range slices.Concat(t.ResourcesOf(name), s.DependsOn) {
			resources[other] = true
		}

		out.Services[name] = s.without(func(other string) bool {
			_, isService := t.Services[other]

			return isService && !slices.Contains(names, other)
		})
	}

	out.Resources = lo.PickBy(t.Resources, func(name string, _ Resource) bool { return resources[name] })
	out.Packages = map[string]Package{}

	for name, p := range t.Packages {
		p.Consumers = lo.Filter(p.Consumers, func(s string, _ int) bool { return slices.Contains(names, s) })
		if len(p.Consumers) > 0 {
			out.Packages[name] = p
		}
	}

	return out
}

// without is s with nothing of the services that absent reports.
func (s Service) without(absent func(string) bool) Service {
	s.DependsOn = lo.Reject(s.DependsOn, func(name string, _ int) bool { return absent(name) })
	s.Env = lo.OmitBy(s.Env, func(_, value string) bool {
		refs, _ := ref.Scan(value)

		return slices.ContainsFunc(refs, func(r ref.Ref) bool { return r.Kind == ref.Attr && absent(r.Name) })
	})

	return s
}
