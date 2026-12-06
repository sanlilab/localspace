package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/docker/go-units"

	"github.com/sanlilab/localspace/internal/contract"
)

// statsLine is one container in `docker stats --format '{{json .}}'`.
type statsLine struct {
	ID       string `json:"ID"`
	CPUPerc  string `json:"CPUPerc"`
	MemUsage string `json:"MemUsage"` // "48.1MiB / 7.66GiB"
}

// Stats implements [contract.Stater] with one `docker stats --no-stream` for all handles.
func (e Engine) Stats(ctx context.Context, endpoint string, handles []contract.Handle) (map[int]contract.Stats, error) {
	byID := map[string]int{}
	args := []string{"stats", "--no-stream", "--no-trunc", formatFlag, "{{json .}}"}

	for i, h := range handles {
		if id := h[keyID]; id != "" {
			byID[id] = i
			args = append(args, id)
		}
	}

	out := map[int]contract.Stats{}
	if len(byID) == 0 {
		return out, nil
	}

	// A container that is gone fails the whole call, so measure the others one at a time then, all at once: each
	// call samples for about two seconds.
	stdout, err := e.run(ctx, endpoint, nil, nil, args...)
	if err != nil {
		var (
			wg  sync.WaitGroup
			mu  sync.Mutex
			all strings.Builder
		)

		for id := range byID {
			wg.Go(func() {
				one, oneErr := e.run(ctx, endpoint, nil, nil, append(args[:5:5], id)...)
				if oneErr != nil {
					return
				}

				mu.Lock()
				defer mu.Unlock()

				all.WriteString(one + "\n")
			})
		}

		wg.Wait()

		stdout = all.String()
	}

	for line := range strings.Lines(stdout) {
		var s statsLine
		if json.Unmarshal([]byte(line), &s) != nil {
			continue
		}

		i, ok := byID[s.ID]
		if !ok {
			continue
		}

		out[i] = parseStats(s)
	}

	return out, nil
}

func parseStats(s statsLine) contract.Stats {
	var st contract.Stats

	st.CPU, _ = strconv.ParseFloat(strings.TrimSuffix(s.CPUPerc, "%"), 64)

	used, limit, _ := strings.Cut(s.MemUsage, "/")
	if n, err := units.RAMInBytes(strings.TrimSpace(used)); err == nil && n > 0 {
		st.Memory = uint64(n)
	}

	if n, err := units.RAMInBytes(strings.TrimSpace(limit)); err == nil && n > 0 {
		st.MemoryLimit = uint64(n)
	}

	return st
}

// Capacity implements [contract.Stater]: the CPUs and memory of the machine the Docker daemon runs on, which is a
// VM on macOS.
func (e Engine) Capacity(ctx context.Context, endpoint string) (contract.Capacity, error) {
	out, err := e.run(ctx, endpoint, nil, nil, "info", formatFlag, "{{.NCPU}} {{.MemTotal}}")
	if err != nil {
		return contract.Capacity{}, err
	}

	var c contract.Capacity
	if _, err = fmt.Sscan(out, &c.CPUs, &c.Memory); err != nil {
		return contract.Capacity{}, fmt.Errorf("read docker info %q: %w", out, err)
	}

	return c, nil
}

// Limits implements [contract.Limiter]: docker holds a container to both limits.
func (Engine) Limits(contract.RunKind) contract.LimitSupport {
	return contract.LimitSupport{Memory: contract.LimitEnforced, CPU: contract.LimitEnforced}
}
