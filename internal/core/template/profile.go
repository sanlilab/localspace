package template

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"

	"github.com/samber/lo"
	"go.yaml.in/yaml/v3"

	"github.com/sanlilab/localspace/internal/contract"
)

// Profiles reads from the template in file what each profile has of it, by the name of the profile. It reads
// nothing else, so a mistake elsewhere in the template does not hide a profile.
func Profiles(file string) (map[string]contract.ProfileTemplate, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read the profiles: %w", err)
	}

	var t struct {
		Profiles []string `yaml:"profiles"`
		Services map[string]struct {
			Profiles []string `yaml:"profiles"`
		} `yaml:"services"`
	}

	if err = yaml.Unmarshal(src, &t); err != nil {
		return nil, contract.Errorf(contract.Invalid, "read the profiles in %s: %w", file, err)
	}

	out := map[string]contract.ProfileTemplate{}
	services := slices.Sorted(maps.Keys(t.Services))

	for _, service := range services {
		for _, profile := range lo.Uniq(t.Services[service].Profiles) {
			out[profile] = contract.ProfileTemplate{Services: append(out[profile].Services, service)}
		}
	}

	for _, profile := range t.Profiles {
		out[profile] = contract.ProfileTemplate{Services: services, All: true}
	}

	return out, nil
}

// checkProfiles refuses the name of a profile that is not like the other names in a template.
func (c *checker) checkProfiles(at func(...string) []string, profiles []string) {
	if c.mode == WorktreeMode && len(profiles) > 0 {
		c.addf(at("profiles"), "profiles are not used in %s; lo new --profile finds them in templates", RepoFileName)

		return
	}

	for i, name := range profiles {
		if !keyPattern.MatchString(name) {
			c.addf(at("profiles", strconv.Itoa(i)), "profile %q must be lowercase letters, digits and dashes", name)
		}
	}
}
