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

// What a usage sample measures.
const (
	// UsageMemory is a running unit's resident memory.
	UsageMemory = "memory"
	// UsageVolume is what a resource's volumes hold.
	UsageVolume = "volume"
	// UsageWorktree is what a worktree localspace created for a repository holds on disk.
	UsageWorktree = "worktree"
)

// UsageConfig is whether localspace records what workspaces use, for each template's averages and the warning
// before a start this machine looks short for. Off, nothing is recorded, shown or asked.
type UsageConfig struct {
	Record bool `json:"record"`
}

// TemplateUsage is what a workspace of a template uses on average, from the samples localspace recorded of its
// workspaces.
type TemplateUsage struct {
	// Memory sums the average memory of each service and resource: a workspace with everything running.
	Memory uint64 `json:"memory"`
	// Disk sums the average size of each worktree localspace creates and each resource's volumes.
	Disk  uint64        `json:"disk"`
	Units []UnitAverage `json:"units"`
}

// UnitAverage is the average and the most of one measure of a template's service, resource or repository.
type UnitAverage struct {
	// Unit is a service or resource for memory and volume, a repository for worktree.
	Unit string `json:"unit"`
	// Kind is UsageMemory, UsageVolume or UsageWorktree.
	Kind    string `json:"kind"`
	Average uint64 `json:"average"`
	Peak    uint64 `json:"peak"`
	Samples int    `json:"samples"`
}

// StartNeed is what starting a workspace takes on average, from earlier runs of its template, against what this
// machine has free. Units already running, and worktrees and volumes that already exist, take nothing more. With
// nothing recorded, or recording off, both needs are zero and the start is never short.
type StartNeed struct {
	Workspace string `json:"workspace"`
	Template  string `json:"template"`
	// Memory is the average memory of the units the start runs.
	Memory     uint64 `json:"memory"`
	MemoryFree uint64 `json:"memoryFree"`
	// Disk is the average size of the worktrees and volumes the start creates; DiskFree is what the filesystem of
	// localspace's home has free.
	Disk     uint64 `json:"disk"`
	DiskFree uint64 `json:"diskFree"`
	// Short says the machine has less memory or disk free than the start takes; up refuses until told to start
	// anyway.
	Short bool `json:"short"`
	// Reason says what is short, for people, such as "shop uses 3.2GiB of memory on average; 3GiB is free".
	Reason string `json:"reason,omitempty"`
}

// ShortError is Up's refusal of a start the machine looks short for; [UpRequest].Anyway starts it all the same.
type ShortError struct {
	Need StartNeed
}

func (e *ShortError) Error() string { return e.Need.Reason }
