package ui

import (
	"context"
	"net/http"
	"sync"

	"github.com/sanlilab/localspace/internal/contract"
)

// work is what the pages start that outlives their request: a state change, which a closed tab must not stop
// halfway, and the usage samples. It runs on ctx, the server's, so the end of the server ends it as Ctrl-C ends a
// command, and the server waits for it before the store closes.
type work struct {
	ctx context.Context

	mu      sync.Mutex
	stopped bool
	running sync.WaitGroup
}

func newWork(ctx context.Context) *work {
	return &work{ctx: ctx}
}

// start counts one piece of work and returns the func that ends it. It refuses once wait has begun: work that
// started then would run on after the store closes.
func (w *work) start() (func(), bool) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.stopped {
		return nil, false
	}

	w.running.Add(1)

	return w.running.Done, true
}

// wait returns once all the work has ended.
func (w *work) wait() {
	w.mu.Lock()
	w.stopped = true
	w.mu.Unlock()

	w.running.Wait()
}

// changes counts each request that changes state, all but GET and HEAD, until it has answered.
func (w *work) changes(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next.ServeHTTP(rw, r)

			return
		}

		done, ok := w.start()
		if !ok {
			respond(rw, nil, contract.Errorf(contract.Unavailable, "the dashboard is stopping"))

			return
		}

		defer done()

		next.ServeHTTP(rw, r)
	})
}
