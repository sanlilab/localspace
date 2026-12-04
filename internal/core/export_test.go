package core

import "time"

// SetRemoteWait makes a start wait that long for a remote that a service depends on, for a test that has one that
// does not answer.
func (c *Core) SetRemoteWait(d time.Duration) { c.remoteWait = d }
