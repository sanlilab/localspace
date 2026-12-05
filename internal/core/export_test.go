package core

import (
	"context"
	"time"
)

// SetRemoteWait makes a start wait that long for a remote that a service depends on, for a test that has one that
// does not answer.
func (c *Core) SetRemoteWait(d time.Duration) { c.remoteWait = d }

// NewSupervisor returns a function that makes the supervisor look at every workspace once and waits until each look
// has ended, for a test that drives the supervisor by hand.
func (c *Core) NewSupervisor() func(context.Context) {
	s := newSupervisor(c)

	return func(ctx context.Context) {
		s.tick(ctx)
		s.wg.Wait()
	}
}
