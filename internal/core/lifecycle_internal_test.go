package core

import (
	"context"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// forgetful is a keeper that notes that it was told to forget.
type forgetful struct{ told bool }

func (f *forgetful) Forget(context.Context, contract.Owner) error {
	f.told = true

	return nil
}

// An owner without an ID or a slug is forgotten by no keeper. A keeper deletes what it keeps under them, so it would
// delete what it keeps for every owner.
func TestForgetTellsNoKeeperOfAnOwnerWithoutAnIDOrASlug(t *testing.T) {
	t.Parallel()

	for _, o := range []contract.Owner{
		{Name: "shop-a", Slug: "shop-a"},
		{ID: "1f2e3d4c", Name: "shop-a"},
	} {
		probe := &forgetful{}
		step := lifecycle{owner: o, keepers: []keeper{{name: "probe", part: probe}}}

		if err := step.forget(t.Context()); err == nil || probe.told {
			t.Errorf("forget of %+v: error %v, keeper told %v; want an error and no keeper told", o, err, probe.told)
		}
	}
}
