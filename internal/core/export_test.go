package core

import (
	"context"
	"time"
)

// SetRemoteWait makes a start wait that long for a remote that a service depends on, for a test that has one that
// does not answer.
func (c *Core) SetRemoteWait(d time.Duration) { c.remoteWait = d }

// SetOriginWait makes a plan wait that long for the origins of its repositories, for a test that has one that does
// not answer.
func (c *Core) SetOriginWait(d time.Duration) { c.originWait = d }

// SetFree makes the machine have that much memory free, and more disk than any test takes.
func (c *Core) SetFree(memory uint64) {
	c.free = func(context.Context, string) (uint64, uint64, error) { return memory, 1 << 60, nil }
}

// NewSupervisor returns a function that makes the supervisor look at every workspace once and waits until each look
// has ended, for a test that drives the supervisor by hand.
func (c *Core) NewSupervisor() func(context.Context) {
	return c.NewSupervisorClock(time.Now)
}

// NewSupervisorClock is [Core.NewSupervisor] with a clock that a test sets, for the waits of the supervisor.
func (c *Core) NewSupervisorClock(now func() time.Time) func(context.Context) {
	s := newSupervisor(c)
	s.now = now

	return func(ctx context.Context) {
		s.tick(ctx)
		s.wg.Wait()
	}
}

// SetNotifier makes the core pass its desktop notifications to fn, for a test that looks at them.
func (c *Core) SetNotifier(fn func(ctx context.Context, text string)) { c.notifier = fn }
