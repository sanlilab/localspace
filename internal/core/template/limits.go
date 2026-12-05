package template

import (
	"github.com/docker/go-units"
)

// Limits cap what a service may use, as written.
//
//	limits: {memory: 512m, cpus: 1.5}
type Limits struct {
	// Memory is a size with a unit: k, m or g, also written kb, mb or gb, in any case.
	Memory string `yaml:"memory"`
	// CPUs is how many cores the service may use, more than 0; 1.5 is a core and a half.
	CPUs *float64 `yaml:"cpus"`
}

// LimitValues are the limits of s: the most memory in bytes and the most CPUs, each 0 for no limit.
func (s Service) LimitValues() (uint64, float64) {
	if s.Limits == nil {
		return 0, 0
	}

	var cpus float64
	if s.Limits.CPUs != nil {
		cpus = *s.Limits.CPUs
	}

	memory, err := units.RAMInBytes(s.Limits.Memory)
	if err != nil || memory < 0 {
		return 0, cpus
	}

	return uint64(memory), cpus
}

// checkLimits checks the limits of s: a size with a unit, and CPUs above zero.
func (c *checker) checkLimits(at func(...string) []string, s Service) {
	l := s.Limits
	if l == nil {
		return
	}

	if l.Memory != "" {
		if n, err := units.RAMInBytes(l.Memory); err != nil || n <= 0 {
			c.addf(at("limits", "memory"), "memory %q is not a size, such as 512m or 2g", l.Memory)
		}
	}

	if l.CPUs != nil && *l.CPUs <= 0 {
		c.addf(at("limits", "cpus"), "cpus must be more than zero, such as 0.5 or 2")
	}

	if l.Memory == "" && l.CPUs == nil {
		c.addf(at("limits"), "limits sets memory, cpus, or both")
	}
}
