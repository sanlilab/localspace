package contract

import (
	"context"
	"time"
)

// Stats is what a running unit uses.
type Stats struct {
	// CPU is the percent of one core, so a unit busy on two cores reports 200.
	CPU float64 `json:"cpu"`
	// Memory is the resident memory in bytes; MemoryLimit the most it may use, zero when unlimited.
	Memory      uint64 `json:"memory"`
	MemoryLimit uint64 `json:"memoryLimit,omitzero"`
}

// Capacity is the CPUs and memory available to an engine's units.
type Capacity struct {
	CPUs   int    `json:"cpus"`
	Memory uint64 `json:"memory"`
}

// Stater is an engine that reports what its units use; units of an engine that is not one show no usage.
type Stater interface {
	// Stats measures the units of handles that run, keyed by their index in handles.
	Stats(ctx context.Context, endpoint string, handles []Handle) (map[int]Stats, error)
	// Capacity is what the engine's units at endpoint can use, such as Docker's VM; zero when they share the host's.
	Capacity(ctx context.Context, endpoint string) (Capacity, error)
}

// UnitUsage is what one unit uses.
type UnitUsage struct {
	// Owner is a workspace ID, a shared instance ID, or proxy, server or checkout for localspace's own units.
	Owner       string  `json:"owner"`
	Unit        string  `json:"unit"`
	CPU         float64 `json:"cpu"`
	Memory      uint64  `json:"memory"`
	MemoryLimit uint64  `json:"memoryLimit,omitzero"`
}

// EngineUsage is what one engine's units use together, and what it has.
type EngineUsage struct {
	Engine   string  `json:"engine"`
	Endpoint string  `json:"endpoint,omitempty"`
	CPU      float64 `json:"cpu"`
	Memory   uint64  `json:"memory"`
	// Capacity is zero when the engine's units share the host's.
	Capacity Capacity `json:"capacity"`
}

// HostUsage is what the whole machine uses, localspace or not.
type HostUsage struct {
	CPUs int `json:"cpus"`
	// CPU is the percent of all cores.
	CPU         float64 `json:"cpu"`
	Memory      uint64  `json:"memory"`
	MemoryTotal uint64  `json:"memoryTotal"`
}

// Usage is one sample of what every running unit, each engine and the machine use.
type Usage struct {
	At      time.Time     `json:"at"`
	Host    HostUsage     `json:"host"`
	Engines []EngineUsage `json:"engines"`
	Units   []UnitUsage   `json:"units"`
}
