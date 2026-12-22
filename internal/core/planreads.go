package core

import (
	"context"
	"maps"
	"os"
	"slices"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/ref"
	"github.com/sanlilab/localspace/internal/core/template"
)

// readers are the secrets and the variables of the shell that services read, each with those services.
type readers struct {
	secrets, variables map[string][]string
}

// add records what value, read for service, reads. follow gives the value that another unit gives for a reference to
// it; nil when value stands alone, such as the URL of a remote.
func (rd readers) add(service, value string, follow func(ref.Ref) string) {
	refs, _ := ref.Scan(value)

	for _, r := range refs {
		switch {
		case r.Kind == ref.Secret:
			rd.secrets[r.Path] = appendNew(rd.secrets[r.Path], service)
		case r.Kind == ref.Env:
			rd.variables[r.Name] = appendNew(rd.variables[r.Name], service)
		case r.Kind == ref.Attr && follow != nil:
			rd.add(service, follow(r), nil)
		}
	}
}

func appendNew(names []string, name string) []string {
	if slices.Contains(names, name) {
		return names
	}

	return append(names, name)
}

// readsOf are what the services here read, in their env and through the units that their env refers to. envs are the
// values the request gives in place of the template's.
func readsOf(
	t template.Template,
	here []string,
	uses map[string]remoteUse,
	envs map[string]map[string]string,
) readers {
	rd := readers{secrets: map[string][]string{}, variables: map[string][]string{}}

	follow := func(r ref.Ref) string {
		u, away := uses[r.Name]
		if !away {
			return t.Services[r.Name].Attrs[r.Attr]
		}

		if v, listed := u.attrs[r.Attr]; listed {
			return v
		}

		return u.url
	}

	for _, name := range here {
		s := t.Services[name]

		for _, value := range mergedAttrs(s.Env, envs[name]) {
			rd.add(name, value, follow)
		}

		// A start waits for the ready check of a remote, at its URL.
		for _, dep := range s.DependsOn {
			if u := uses[dep]; u.ready != "" {
				rd.add(name, u.url, nil)
			}
		}
	}

	return rd
}

// reads lists the secrets and variables that a start reads, and whether this machine has them.
func (p *planner) reads(ctx context.Context) {
	rd := readsOf(p.d.t, p.d.here, p.uses, p.r.Env)

	for _, name := range slices.Sorted(maps.Keys(rd.variables)) {
		out := contract.PlanVariable{Name: name, Status: contract.PlanOK, UsedBy: rd.variables[name]}

		if _, ok := os.LookupEnv(name); !ok {
			out.Status = contract.PlanMissing
			p.problem("env " + name + " is not set")
		}

		p.out.Variables = append(p.out.Variables, out)
	}

	if len(rd.secrets) == 0 {
		return
	}

	// The paths only: a plan reads no value.
	stored, err := p.c.Secrets(ctx)
	if err != nil {
		p.problem("the secret store does not list its secrets: " + err.Error())
	}

	for _, path := range slices.Sorted(maps.Keys(rd.secrets)) {
		out := contract.PlanSecret{Path: path, Status: contract.PlanOK, UsedBy: rd.secrets[path]}

		switch {
		case err != nil:
			out.Status = contract.PlanUnknown
		case !slices.Contains(stored, path):
			out.Status = contract.PlanMissing
			p.problem("secret " + path + " is not stored: lo secret set " + path)
		}

		p.out.Secrets = append(p.out.Secrets, out)
	}
}
