package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
)

// namedRepos is how many repositories the warning of [withoutMatch] names before it counts them.
const namedRepos = 3

// withoutMatch warns about the repositories of sources where --match found no branch, so that they take the branch
// that the template gives. A word that no repository knows is often a wrong word.
func withoutMatch(match string, sources []contract.Source) []string {
	if match == "" {
		return nil
	}

	names := func(by contract.ChosenBy) []string {
		return lo.Uniq(lo.FilterMap(sources, func(s contract.Source, _ int) (string, bool) {
			return s.Repo, s.ChosenBy == by
		}))
	}

	missed, found := names(contract.ChosenByDefault), names(contract.ChosenByMatch)

	where := strings.Join(missed, ", ")

	switch {
	case len(missed) == 0:
		return nil
	case len(missed) == 1:
		at := slices.IndexFunc(sources, func(s contract.Source) bool { return s.ChosenBy == contract.ChosenByDefault })

		return []string{
			fmt.Sprintf("no branch with %s in %s: it takes %s, as the template says", match, where, sources[at].Ref),
		}
	case len(found) == 0:
		where = "any repo"
	case len(missed) > namedRepos:
		where = fmt.Sprintf("%d of %d repos", len(missed), len(missed)+len(found))
	}

	return []string{fmt.Sprintf("no branch with %s in %s: they take the branch that the template says", match, where)}
}

func sourcesOf(list []contract.Workspace) []contract.Source {
	return lo.FlatMap(list, func(ws contract.Workspace, _ int) []contract.Source { return ws.Sources })
}
