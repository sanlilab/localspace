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

// Profiles reads from the template in file which services each profile has, by the name of the profile. It reads
// nothing else, so a mistake elsewhere in the template does not hide a profile.
func Profiles(file string) (map[string][]string, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read the profiles: %w", err)
	}

	var t struct {
		Services map[string]struct {
			Profiles []string `yaml:"profiles"`
		} `yaml:"services"`
	}

	if err = yaml.Unmarshal(src, &t); err != nil {
		return nil, contract.Errorf(contract.Invalid, "read the profiles in %s: %w", file, err)
	}

	out := map[string][]string{}

	for _, service := range slices.Sorted(maps.Keys(t.Services)) {
		for _, profile := range lo.Uniq(t.Services[service].Profiles) {
			out[profile] = append(out[profile], service)
		}
	}

	return out, nil
}

// checkProfiles refuses the name of a profile that is not like the other names in a template.
func (c *checker) checkProfiles(at func(...string) []string, s Service) {
	if c.mode == WorktreeMode && len(s.Profiles) > 0 {
		c.addf(at("profiles"), "profiles are not used in %s; lo new --profile finds them in templates", RepoFileName)

		return
	}

	for i, name := range s.Profiles {
		if !keyPattern.MatchString(name) {
			c.addf(at("profiles", strconv.Itoa(i)), "profile %q must be lowercase letters, digits and dashes", name)
		}
	}
}
