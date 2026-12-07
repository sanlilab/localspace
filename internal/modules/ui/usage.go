package ui

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// usagePeriod is how often usage is sampled while a page watches it; usageKept samples make two minutes.
	usagePeriod = 2 * time.Second
	usageKept   = 60
)

// sampler measures usage every usagePeriod while at least one page follows /api/usage, and keeps the last
// usageKept samples so a page that opens sees the recent past at once. Nobody watching, nothing is measured:
// `docker stats` costs CPU that a dashboard left in the background should not.
type sampler struct {
	core contract.Core
	// work runs the measuring, so that it ends with the server.
	work *work

	mu      sync.Mutex
	history []contract.Usage
	subs    map[chan contract.Usage]struct{}
	running bool
}

func newSampler(core contract.Core, w *work) *sampler {
	return &sampler{core: core, work: w, subs: map[chan contract.Usage]struct{}{}}
}

// subscribe returns the samples kept so far and a channel of the next ones; cancel stops them.
func (s *sampler) subscribe() ([]contract.Usage, <-chan contract.Usage, func()) {
	ch := make(chan contract.Usage, 1)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.subs[ch] = struct{}{}

	if !s.running {
		if done, ok := s.work.start(); ok {
			s.running = true

			go func() {
				defer done()

				s.loop(s.work.ctx)
			}()
		}
	}

	return append([]contract.Usage(nil), s.history...), ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		delete(s.subs, ch)
	}
}

// loop measures until no page follows the samples, or ctx ends.
func (s *sampler) loop(ctx context.Context) {
	for {
		started := time.Now()

		usage, err := s.core.Usage(ctx)

		s.mu.Lock()

		if err == nil {
			s.history = append(s.history, usage)
			if len(s.history) > usageKept {
				s.history = s.history[len(s.history)-usageKept:]
			}

			for ch := range s.subs {
				select {
				case ch <- usage:
				default: // a slow page skips a sample rather than holding up the others
				}
			}
		}

		if len(s.subs) == 0 || ctx.Err() != nil {
			s.running = false
			s.mu.Unlock()

			return
		}

		s.mu.Unlock()

		select {
		case <-ctx.Done():
		case <-time.After(time.Until(started.Add(usagePeriod))):
		}
	}
}

// usage streams usage samples as unnamed events: the kept ones first, then each new one.
func (a *api) usage(w http.ResponseWriter, r *http.Request) {
	history, next, cancel := a.sampler.subscribe()
	defer cancel()

	s := startSSE(w)
	for _, u := range history {
		if s.send("", "", u) != nil {
			return
		}
	}

	beat := time.NewTicker(heartbeatPeriod)
	defer beat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case u := <-next:
			if s.send("", "", u) != nil {
				return
			}
		case <-beat.C:
			if s.heartbeat() != nil {
				return
			}
		}
	}
}
