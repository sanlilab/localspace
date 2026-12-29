package cli_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// A word that finds no branch leaves a repository on the branch of the template, which nobody notices without a word.
func TestNewWarnsWhereTheMatchFindsNoBranch(t *testing.T) {
	t.Parallel()

	of := func(by contract.ChosenBy, repos ...string) []contract.Source {
		var out []contract.Source
		for _, repo := range repos {
			out = append(out, contract.Source{Repo: repo, Ref: "main", ChosenBy: by})
		}

		return out
	}

	found, picked := of(contract.ChosenByMatch, "backend"), of(contract.ChosenExplicitly, "settings")

	tests := map[string]struct {
		sources []contract.Source
		want    string
	}{
		"every repo has one": {append(picked, found...), ""},
		"one has none": {
			append(of(contract.ChosenByDefault, "frontend"), found...),
			"warning: no branch with ABC-123 in frontend: it takes main, as the template says",
		},
		"some have none": {
			append(of(contract.ChosenByDefault, "frontend", "mobile"), found...),
			"warning: no branch with ABC-123 in frontend, mobile: they take the branch that the template says",
		},
		"most have none": {
			append(of(contract.ChosenByDefault, "a", "b", "c", "d"), found...),
			"warning: no branch with ABC-123 in 4 of 5 repos: they take the branch that the template says",
		},
		"none has one": {
			of(contract.ChosenByDefault, "a", "b", "c", "d"),
			"warning: no branch with ABC-123 in any repo: they take the branch that the template says",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c := &checkoutCore{sources: tt.sources}

			args := []string{"new", "shop-a", "--template", "backend"}

			code, out, errOut := run(t, c, nil, append(slices.Clone(args), "--match", "ABC-123", "--json")...)
			if code != 0 || strings.TrimSpace(errOut) != tt.want || strings.Contains(out, "warning") {
				t.Errorf("exit %d, errors %q, output %q", code, errOut, out)
			}

			if _, _, errOut = run(t, c, nil, args...); errOut != "" {
				t.Errorf("without --match: %q", errOut)
			}
		})
	}
}
