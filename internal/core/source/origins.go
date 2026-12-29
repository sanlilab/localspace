package source

import (
	"context"
	"sync"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// originFresh is how long an answer of an origin holds. A form asks again with each letter that the user types.
	originFresh = 30 * time.Second
	// originsAtOnce is how many origins are asked at the same time. An SSH server drops connections beyond a few.
	originsAtOnce = 10
)

// Origins asks origins for their branches, and holds each answer for a while.
type Origins struct {
	slots chan struct{}

	mu sync.Mutex
	// asked has the last question to the origin of each repository directory.
	asked map[string]*question
}

// question is what an origin was asked. The fields after done are set when done closes.
type question struct {
	done  chan struct{}
	at    time.Time
	heads []string
	err   error
}

// NewOrigins returns an Origins that asked nothing yet.
func NewOrigins() *Origins {
	return &Origins{slots: make(chan struct{}, originsAtOnce), asked: map[string]*question{}}
}

// heads are the branches that the origin of repo has now. An origin that does not answer within wait is an error.
func (o *Origins) heads(ctx context.Context, g repoGit, repo string, wait time.Duration) ([]string, error) {
	q := o.question(ctx, g, repo, wait)

	// A question can wait for a slot behind others that get no answer.
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	select {
	case <-q.done:
		return q.heads, q.err
	case <-ctx.Done():
		return nil, contract.Errorf(contract.Unavailable, "repo %s: %w", repo, ctx.Err())
	}
}

// question is the one that is open or still fresh for g, else a new one. It goes on when ctx ends, for whoever asks
// next.
func (o *Origins) question(ctx context.Context, g repoGit, repo string, wait time.Duration) *question {
	o.mu.Lock()
	defer o.mu.Unlock()

	if q, ok := o.asked[g.dir]; ok && !q.old() {
		return q
	}

	q := &question{done: make(chan struct{})}
	o.asked[g.dir] = q

	go func() {
		o.slots <- struct{}{}
		defer func() { <-o.slots }()

		asking, cancel := context.WithTimeout(context.WithoutCancel(ctx), wait)
		defer cancel()

		q.heads, q.err = headsOf(asking, g, repo, origin)
		q.at = time.Now()
		close(q.done)
	}()

	return q
}

// old reports whether q has an answer that is not fresh any more.
func (q *question) old() bool {
	select {
	case <-q.done:
		return time.Since(q.at) > originFresh
	default:
		return false
	}
}
