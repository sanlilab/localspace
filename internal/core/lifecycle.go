package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/samber/do/v2"
	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// keeper is one [contract.Keeper] as a step runs it, with the name that its errors carry: a module's as the injector
// names it, one of lo's own by what it keeps.
type keeper struct {
	name string
	part contract.Keeper
}

// ownKeepers are lo's own keepers, in the order a step runs them, after the modules'. They are part of the core
// and no services: a core on any injector, a test's too, so does what its keepers do, and no provider takes the
// place of one.
func (c *Core) ownKeepers() []keeper {
	return []keeper{
		{name: "usage", part: usageKeeper{c: c}},
		{name: "checkouts", part: checkoutKeeper{c: c}},
		{name: "snapshots", part: snapshotKeeper{c: c}},
		{name: "logs", part: logKeeper{c: c}},
	}
}

// lifecycle is one step in the life of an owner, with the keepers that hear of it. They are set when the step
// begins: a plugin installed or removed while it runs hears of the next one.
type lifecycle struct {
	owner   contract.Owner
	keepers []keeper
}

// lifecycle begins a step of what h holds: every module's keeper that the injector has now, by name, then lo's own.
// Only a holder begins one, so every keeper runs under the lock of the owner.
func (c *Core) lifecycle(h hold) lifecycle {
	var keepers []keeper

	for _, name := range c.services(contract.KeeperPrefix) {
		part, err := do.InvokeNamed[contract.Keeper](c.i, name)
		if err != nil {
			part = unbuilt{err: err}
		}

		keepers = append(keepers, keeper{name: name, part: part})
	}

	return lifecycle{owner: h.owner(), keepers: append(keepers, c.ownKeepers()...)}
}

// owner is what h holds as a keeper hears of it.
func (h hold) owner() contract.Owner {
	return contract.Owner{
		ID: h.row.ID, Name: h.row.Name, Slug: h.row.Slug, Shared: strings.HasPrefix(h.row.ID, sharedPrefix),
	}
}

// stopping shows every [contract.StopObserver] the units of the owner that a command is about to stop.
func (l lifecycle) stopping(ctx context.Context, units []db.Unit) {
	if len(units) == 0 {
		return
	}

	names := lo.Map(units, func(u db.Unit, _ int) string { return u.Name })

	for _, k := range l.keepers {
		if observer, ok := k.part.(contract.StopObserver); ok {
			observer.Stopping(ctx, l.owner, slices.Clone(names))
		}
	}
}

// release gives every [contract.Releaser] its last look at the owner, while all of it is still there. The first
// error refuses the removal: the releasers after it do not run. force lifts the refusal of no keeper, only that for
// a keeper that does not build: a broken module then keeps nobody from removing a workspace.
func (l lifecycle) release(ctx context.Context, force bool) error {
	for _, k := range l.keepers {
		releaser, ok := k.part.(contract.Releaser)
		if _, broken := k.part.(unbuilt); !ok || broken && force {
			continue
		}

		if err := releaser.Release(ctx, l.owner); err != nil {
			return fmt.Errorf("%s: %w", k.name, err)
		}
	}

	return nil
}

// forget has every keeper forget the owner, whatever the others return, and returns all that went wrong.
func (l lifecycle) forget(ctx context.Context) error {
	// A keeper deletes what it keeps under the ID or the slug: without one it would delete what it keeps for every
	// owner.
	if l.owner.ID == "" || l.owner.Slug == "" {
		return fmt.Errorf("%q has no ID or no slug, so nothing that is kept for it was deleted", l.owner.Name)
	}

	var errs []error

	for _, k := range l.keepers {
		if err := k.part.Forget(ctx, l.owner); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", k.name, err))
		}
	}

	return errors.Join(errs...)
}

// unbuilt stands for a module's keeper that the injector cannot build. lo cannot tell it of a removal, so it
// refuses one: what the module keeps for the owner then stays with the owner, until the keeper builds again. A forced
// removal goes ahead and says which keeper never heard of it.
type unbuilt struct{ err error }

// Release implements [contract.Releaser].
func (u unbuilt) Release(context.Context, contract.Owner) error { return u.err }

// Forget implements [contract.Keeper].
func (u unbuilt) Forget(context.Context, contract.Owner) error { return u.err }
