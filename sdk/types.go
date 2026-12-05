// Package sdk is how localspace plugins are written: the types the protocol carries, the provider interfaces a
// plugin implements, and [Serve], which runs a plugin. The types mirror localspace's internal contract types with
// identical JSON, which is what crosses the wire (api/localspace/plugin/v1/plugin.proto).
package sdk

import (
	"encoding/json"
	"fmt"
)

// ProtocolVersion is the plugin protocol's version; localspace refuses a plugin built for another.
const ProtocolVersion = 1

// Code classifies an [Error].
type Code string

// Error codes, as localspace's CLI and API report them.
const (
	Invalid     Code = "invalid"
	NotFound    Code = "not_found"
	Conflict    Code = "conflict"
	Unavailable Code = "unavailable"
)

// Error is a failure with a code localspace reports as its own.
type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// Errorf is an [*Error] with code and a formatted message.
func Errorf(code Code, format string, a ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, a...)}
}

// RunKind is how a service runs.
type RunKind string

// Run kinds.
const (
	RunContainer RunKind = "container"
	RunProcess   RunKind = "process"
)

// Mount is a volume or host path mounted into a container.
type Mount struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	Bind     bool   `json:"bind"`
	ReadOnly bool   `json:"readOnly"`
	// External is a named volume of the user's that the engine neither creates with a label nor removes.
	External bool `json:"external,omitempty"`
}

// PortMap publishes container port Container on host port Host of 127.0.0.1.
type PortMap struct {
	Host      int `json:"host"`
	Container int `json:"container"`
}

// Unit is one thing an engine runs.
type Unit struct {
	Owner       string            `json:"owner"`
	Name        string            `json:"name"`
	Group       string            `json:"group"`
	Endpoint    string            `json:"endpoint"`
	Dir         string            `json:"dir"`
	Network     string            `json:"network"`
	Image       string            `json:"image"`
	Command     string            `json:"command"`
	Args        []string          `json:"args"`
	Entrypoint  []string          `json:"entrypoint,omitempty"`
	Env         map[string]string `json:"env"`
	Port        int               `json:"port"`
	HostPort    int               `json:"hostPort"`
	BindHost    string            `json:"bindHost"`
	HostNames   []string          `json:"hostNames"`
	Publish     []int             `json:"publish"`
	PublishUDP  []int             `json:"publishUdp"`
	Ports       []PortMap         `json:"ports,omitempty"`
	Mounts      []Mount           `json:"mounts"`
	Networks    []string          `json:"networks"`
	HostNetwork bool              `json:"hostNetwork"`
	NoCache     bool              `json:"noCache"`
	LogFile     string            `json:"logFile"`
	Platform    string            `json:"platform,omitempty"`
	WorkingDir  string            `json:"workingDir,omitempty"`
	CapAdd      []string          `json:"capAdd,omitempty"`
	// MemoryBytes is the most memory the unit may use, and CPUs the most cores; 0 for no limit.
	MemoryBytes uint64  `json:"memoryBytes,omitzero"`
	CPUs        float64 `json:"cpus,omitzero"`
}

// LimitMode is what an engine does with one limit of a unit: it holds the unit to it, or localspace's supervisor
// watches the unit and stops it when it goes over, or nothing holds it.
type LimitMode string

// Limit modes.
const (
	LimitEnforced LimitMode = "enforced"
	LimitWatched  LimitMode = "watched"
	LimitNone     LimitMode = "none"
)

// LimitSupport is what an engine does with the limits of units that run as a kind.
type LimitSupport struct {
	Memory LimitMode `json:"memory"`
	CPU    LimitMode `json:"cpu"`
}

// Handle identifies a unit an engine started.
type Handle map[string]string

// Stats is what a running unit uses: CPU in percent of one core, memory in bytes.
type Stats struct {
	CPU         float64 `json:"cpu"`
	Memory      uint64  `json:"memory"`
	MemoryLimit uint64  `json:"memoryLimit,omitzero"`
}

// Capacity is the CPUs and memory available to an engine's units.
type Capacity struct {
	CPUs   int    `json:"cpus"`
	Memory uint64 `json:"memory"`
}

// Unit statuses an engine reports.
const (
	UnitRunning = "running"
	UnitExited  = "exited"
	UnitMissing = "missing"
)

// Isolation is how a resource is isolated per workspace.
type Isolation string

// Isolations.
const (
	Instance Isolation = "instance"
	Database Isolation = "database"
)

// ResourceSpec is one resource of one owner.
type ResourceSpec struct {
	Owner        string    `json:"owner"`
	Name         string    `json:"name"`
	Kind         string    `json:"kind"`
	Version      int       `json:"version"`
	Seed         string    `json:"seed"`
	ReadonlyRole bool      `json:"readonlyRole"`
	Isolation    Isolation `json:"isolation"`
	Template     string    `json:"template"`
	// Image replaces the kind's official image for an instance, such as pgvector/pgvector:pg16; "" keeps it.
	Image string `json:"image,omitempty"`
}

// Server is a resource's server as localspace reaches it.
type Server struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	URL  string `json:"url"`
}

// Address is how one consumer reaches a server.
type Address struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

// Provision is where a resource is provided. Plugins get no engine: a resource provider describes containers and
// talks to servers, it never runs anything itself.
type Provision struct {
	Endpoint string `json:"endpoint"`
	Server   Server `json:"server"`
	Unit     Unit   `json:"unit"`
	Handle   Handle `json:"handle"`
}

// Route sends requests for Host to Upstream.
type Route struct {
	Host     string  `json:"host"`
	Upstream Address `json:"upstream"`
	TLS      bool    `json:"tls"`
}

// ProxyPorts are the host ports a proxy listens on; localspace chooses them and tells the proxy.
type ProxyPorts struct {
	HTTP  int `json:"http"`
	HTTPS int `json:"https"`
}

// ProxyStatus is what a proxy is doing now: State is running, stopped or missing; Ports are where a running proxy
// listens.
type ProxyStatus struct {
	State string     `json:"state"`
	Ports ProxyPorts `json:"ports"`
}

// CATrust is a proxy's local CA certificate and how to trust it.
type CATrust struct {
	Path    string `json:"path"`
	Command string `json:"command"`
}

// Args are the arguments of every method, as one JSON object; each method reads the fields it takes.
type Args struct {
	Unit      *Unit             `json:"unit,omitempty"`
	Handle    Handle            `json:"handle,omitempty"`
	Follow    bool              `json:"follow,omitempty"`
	Endpoint  string            `json:"endpoint,omitempty"`
	Owner     string            `json:"owner,omitempty"`
	Name      string            `json:"name,omitempty"`
	Path      string            `json:"path,omitempty"`
	Value     string            `json:"value,omitempty"`
	Routes    []Route           `json:"routes,omitempty"`
	Ports     ProxyPorts        `json:"ports,omitzero"`
	Host      string            `json:"host,omitempty"`
	TLS       bool              `json:"tls,omitempty"`
	Loopback  string            `json:"loopback,omitempty"`
	HostPort  int               `json:"hostPort,omitempty"`
	Spec      *ResourceSpec     `json:"spec,omitempty"`
	Home      string            `json:"home,omitempty"`
	Version   int               `json:"version,omitempty"`
	Provision *Provision        `json:"provision,omitempty"`
	Details   map[string]string `json:"details,omitempty"`
	Address   *Address          `json:"address,omitempty"`
	// Handles are the units an engine measures.
	Handles []Handle `json:"handles,omitempty"`
	// Run is the run kind an engine tells its limit support for.
	Run RunKind `json:"run,omitempty"`
	// Argv is the command an engine's Exec runs.
	Argv []string `json:"argv,omitempty"`
	// CommandArgs are a command's arguments.
	CommandArgs []string `json:"args,omitempty"`
	// Input is a tool's arguments object.
	Input json.RawMessage `json:"input,omitempty"`
}
