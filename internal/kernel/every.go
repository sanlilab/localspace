package kernel

import (
	"context"
	"time"
)

// Every calls fn each period until ctx ends; the first call comes one period from now.
func Every(ctx context.Context, period time.Duration, fn func()) {
	tick := time.NewTicker(period)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			fn()
		}
	}
}
