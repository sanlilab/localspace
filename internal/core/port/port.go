// Package port allocates host ports from the configured range. An allocation is recorded in state per
// owner and name, so a workspace keeps its ports across restarts.
package port

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"syscall"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// DefaultRange is used when machine settings name no ports.
const DefaultRange = "20000-29999"

const maxPort = 65535

// ParseRange reads a "lo-hi" range; empty means [DefaultRange].
func ParseRange(s string) (int, int, error) {
	if s == "" {
		s = DefaultRange
	}

	loText, hiText, found := strings.Cut(s, "-")
	lo, loErr := strconv.Atoi(strings.TrimSpace(loText))
	hi, hiErr := strconv.Atoi(strings.TrimSpace(hiText))

	if !found || loErr != nil || hiErr != nil || lo < 1 || hi > maxPort || lo > hi {
		return 0, 0, contract.Errorf(contract.Invalid, "ports %q must be a range such as %s", s, DefaultRange)
	}

	return lo, hi, nil
}

// Allocate returns the port recorded for owner and name, or records and returns the lowest port in [lo, hi] that
// no one holds in state and that is free on both loopback addresses right now.
func Allocate(ctx context.Context, store *state.Store, owner, name string, lo, hi int) (int, error) {
	var port int

	err := store.Tx(ctx, func(q *db.Queries) error {
		existing, err := q.GetPort(ctx, db.GetPortParams{Owner: owner, Name: name})

		switch {
		case err == nil:
			port = int(existing)

			return nil
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("read port of %s/%s: %w", owner, name, err)
		}

		taken, err := q.ListPorts(ctx)
		if err != nil {
			return fmt.Errorf("read ports: %w", err)
		}

		held := make(map[int64]bool, len(taken))
		for _, p := range taken {
			held[p] = true
		}

		for p := lo; p <= hi; p++ {
			if held[int64(p)] || !Free(ctx, p) {
				continue
			}

			if err = q.InsertPort(ctx, db.InsertPortParams{Port: int64(p), Owner: owner, Name: name}); err != nil {
				return fmt.Errorf("record port %d: %w", p, err)
			}

			port = p

			return nil
		}

		return contract.Errorf(contract.Unavailable, "no free port in %d-%d", lo, hi)
	})

	return port, err
}

// Release forgets every port of owner.
func Release(ctx context.Context, q *db.Queries, owner string) error {
	if err := q.DeletePortsByOwner(ctx, owner); err != nil {
		return fmt.Errorf("release ports of %s: %w", owner, err)
	}

	return nil
}

// Free reports whether nothing listens on port on 127.0.0.1, nor on ::1 where the machine has IPv6.
func Free(ctx context.Context, port int) bool {
	var lc net.ListenConfig

	l4, err := lc.Listen(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}

	defer func() { _ = l4.Close() }()

	l6, err := lc.Listen(ctx, "tcp6", net.JoinHostPort("::1", strconv.Itoa(port)))
	if err != nil {
		return errors.Is(err, syscall.EADDRNOTAVAIL) || errors.Is(err, syscall.EAFNOSUPPORT)
	}

	_ = l6.Close()

	return true
}
