package contract

// Graph is what runs on this machine as a picture: the proxy requests enter by, a group per workspace and per shared
// instance holding its services and resources, and a link for every reference from a service to what it uses and from
// the proxy to every service it routes to.
type Graph struct {
	Proxy  GraphProxy   `json:"proxy"`
	Groups []GraphGroup `json:"groups"`
	Links  []GraphLink  `json:"links"`
}

// GraphProxyID is the proxy's ID in links.
const GraphProxyID = "proxy"

// GraphProxy is the proxy every public URL goes through.
type GraphProxy struct {
	// Name is the proxy's provider, such as caddy.
	Name string `json:"name"`
	// Address is where it listens, such as *.lo:7080.
	Address string `json:"address"`
	// Status is the proxy container's state: running, stopped, or missing when it never started or was removed.
	Status string `json:"status"`
	// Unused is set in ip mode, where services are reached at their own host ports and nothing routes through the
	// proxy.
	Unused bool `json:"unused,omitempty"`
}

// Kinds of graph groups.
const (
	GroupWorkspace = "workspace"
	GroupShared    = "shared"
)

// GraphGroup is a workspace or a shared instance and what it runs.
type GraphGroup struct {
	// ID is the workspace's name, or "shared:<service>@<ref>" for a shared instance.
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Kind   string      `json:"kind"`
	Status string      `json:"status"`
	Nodes  []GraphNode `json:"nodes"`
	// Users are the workspaces a shared instance serves; empty for a workspace.
	Users []string `json:"users,omitempty"`
}

// NodeRemote is the [GraphNode] kind of a remote that has no local counterpart.
const NodeRemote = "remote"

// GraphNode is one service or resource, with where it answers.
type GraphNode struct {
	// ID is "<group ID>/<name>".
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Kind      string  `json:"kind"` // service, resource, or remote for one that has no local counterpart
	Framework string  `json:"framework,omitempty"`
	Run       RunKind `json:"run,omitempty"`
	Status    string  `json:"status"`
	// Health, HealthReason and Restarts are those of the service.
	Health       string `json:"health,omitempty"`
	HealthReason string `json:"healthReason,omitempty"`
	Restarts     int    `json:"restarts,omitzero"`
	// Address is its public URL's host, else 127.0.0.1:<port>; empty when it has neither.
	Address string `json:"address,omitempty"`
	// NextAddress is the address a restart gives a running service when the settings changed since it started.
	NextAddress string `json:"nextAddress,omitempty"`
	// Public is a service with a public URL, which the proxy routes to.
	Public bool `json:"public,omitempty"`
	// Aliases are the fixed host names of the template that the service answers now, through a checkout.
	Aliases []string `json:"aliases,omitempty"`
	// Server is the server a resource lives on.
	Server *GraphServer `json:"server,omitempty"`
	// Remote is set for a service or resource that runs elsewhere, and a thing that only exists remotely.
	Remote *RemoteUnit `json:"remote,omitempty"`
}

// GraphServer is the server one or more resources live on.
type GraphServer struct {
	// ID is the same for resources on one server: "server:<address>" for the user's server, "localspace:<kind>-<version>"
	// for the one localspace runs for database isolation; empty for a resource's own instance.
	ID string `json:"id,omitempty"`
	// Name says what it is, such as "postgres 16 · own instance".
	Name string `json:"name"`
}

// GraphLink is a service referencing a service or resource, by node IDs.
type GraphLink struct {
	From string `json:"from"`
	To   string `json:"to"`
}
