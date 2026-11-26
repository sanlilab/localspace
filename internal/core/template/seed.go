package template

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"
)

// Seed is what fills a resource once it is created: a file the resource loads itself (a .sql dump, a .tar.gz
// archive), a command run in one of the services that use it (php artisan db:seed, bin/rails db:seed, npx prisma db
// seed), or both, the file first.
//
//	seed: seeds/booking.sql
//	seed: {run: php artisan migrate --seed --force, service: booking}
type Seed struct {
	File string `yaml:"file"`
	// Run is the command; it runs in Service's directory or container with Service's env, after Service's setup.
	Run     string `yaml:"run"`
	Service string `yaml:"service"`
}

// UnmarshalYAML reads a seed written as a file path or as a mapping of file, run and service.
func (s *Seed) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		s.File = n.Value

		return nil
	}

	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: a seed is a file path, or a mapping of file, run and service", n.Line)
	}

	// The template decoder's strictness does not reach a custom type, so the keys are checked here.
	for i := 0; i < len(n.Content); i += 2 {
		if key := n.Content[i]; !slices.Contains([]string{"file", "run", "service"}, key.Value) {
			return fmt.Errorf("line %d: unknown field %q in seed; it takes file, run and service", key.Line, key.Value)
		}
	}

	type plain Seed

	return n.Decode((*plain)(s))
}

// IsZero reports a resource without a seed.
func (s Seed) IsZero() bool {
	return s == Seed{}
}
