package core

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// limitEvery is how often the supervisor measures a unit whose memory limit it holds: measuring a process group
// takes a second, so it is rarer than a look.
const limitEvery = 10 * time.Second

// limitSupport is what the pinned engine does with the limits of units that run as kind: nothing for an engine that
// does not tell, which is also what an engine that is missing does.
func (c *Core) limitSupport(engine string, kind contract.RunKind) contract.LimitSupport {
	none := contract.LimitSupport{Memory: contract.LimitNone, CPU: contract.LimitNone}

	e, err := c.engine(engine)
	if err != nil {
		return none
	}

	if l, ok := e.(contract.Limiter); ok {
		return l.Limits(kind)
	}

	return none
}

// warnLimits tells the user which limits of the started services nothing holds them to.
func (c *Core) warnLimits(ru *run, started []string) {
	for _, name := range started {
		memory, cpus := ru.l.t.Services[name].LimitValues()
		if (memory == 0 && cpus == 0) || slices.Contains(ru.failed, name) {
			continue
		}

		kind := ru.l.t.Services[name].RunKind()
		support := c.limitSupport(ru.l.units[name].Engine, kind)

		for _, limit := range []struct {
			name string
			set  bool
			mode contract.LimitMode
		}{{"memory", memory > 0, support.Memory}, {"cpus", cpus > 0, support.CPU}} {
			if limit.set && limit.mode == contract.LimitNone {
				ru.warnings = append(ru.warnings,
					fmt.Sprintf("%s: the %s limit has no effect on a %s service", name, limit.name, kind))
			}
		}
	}
}

// watchesMemory reports whether the supervisor holds svc to a memory limit: it runs as a process, which no engine
// holds to one by itself.
func watchesMemory(svc template.Service) bool {
	memory, _ := svc.LimitValues()

	return memory > 0 && svc.RunKind() == contract.RunProcess
}

// overMemory measures running unit u when its time has come, and stops it when it uses more memory than its limit.
// It reports whether it stopped the unit.
func (s *supervisor) overMemory(
	ctx context.Context,
	row db.Workspace,
	u db.Unit,
	svc template.Service,
	w *watch,
	rules template.RestartRules,
) bool {
	limit, _ := svc.LimitValues()
	if !watchesMemory(svc) || time.Since(w.measured) < limitEvery {
		return false
	}

	w.measured = time.Now()

	used, ok := s.c.memoryOf(ctx, u, svc)
	if !ok || used <= limit {
		return false
	}

	if s.c.stopOverMemory(ctx, row, u, rules, used, limit) {
		return true
	}

	// Another operation held the workspace: measure again at the next look, not in limitEvery.
	w.measured = time.Time{}

	return false
}

// memoryOf is the memory unit u uses, measured as lo stats does; false when its engine does not hold the unit to a
// memory limit through the supervisor, or cannot measure it.
func (c *Core) memoryOf(ctx context.Context, u db.Unit, svc template.Service) (uint64, bool) {
	e, err := c.engine(u.Engine)
	if err != nil {
		return 0, false
	}

	limiter, isLimiter := e.(contract.Limiter)
	stater, isStater := e.(contract.Stater)

	if !isLimiter || !isStater || limiter.Limits(svc.RunKind()).Memory != contract.LimitWatched {
		return 0, false
	}

	stats, err := stater.Stats(ctx, u.Endpoint, []contract.Handle{handleOf(u)})
	if err != nil {
		return 0, false
	}

	st, ok := stats[0]

	return st.Memory, ok
}

// stopOverMemory stops unit u, which uses used bytes against a limit of limit, and records it failed. With a
// restart policy it reads exited instead, and the supervisor starts it again under the same rules as for an exit.
func (c *Core) stopOverMemory(
	ctx context.Context,
	row db.Workspace,
	u db.Unit,
	rules template.RestartRules,
	used, limit uint64,
) bool {
	row, u, unlock, ok := c.holdUnit(ctx, row, u)
	if !ok {
		return false
	}
	defer unlock()

	if u.Status != contract.UnitRunning || c.stopUnit(ctx, row, u) != nil {
		return false
	}

	msg := fmt.Sprintf("%s used %s, over its memory limit of %s", u.Name, bytesSize(used), bytesSize(limit))
	status, typ := contract.UnitFailed, contract.EventUnitFailed

	if rules.OnFailure {
		status, typ = contract.UnitExited, contract.EventUnitExited
	}

	if c.setUnitStatus(ctx, nil, u, status, typ, msg) == nil {
		c.notify(ctx, row.Name+": "+msg)
	}

	_ = c.runningStatus(ctx, row)

	return true
}
