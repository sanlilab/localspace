package contract

// Graph is what runs on this machine as a picture: a group per workspace and per shared instance holding its
// services and resources, and a link for every reference from a service to what it uses.
type Graph struct {
	Groups []GraphGroup `json:"groups"`
	Links  []GraphLink  `json:"links"`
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
}

// GraphNode is one service or resource, with where it answers.
type GraphNode struct {
	// ID is "<group ID>/<name>".
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Kind      string  `json:"kind"` // service or resource
	Framework string  `json:"framework,omitempty"`
	Run       RunKind `json:"run,omitempty"`
	Status    string  `json:"status"`
	// Address is its public URL's host, else 127.0.0.1:<port>; empty when it has neither.
	Address string `json:"address,omitempty"`
}

// GraphLink is a service referencing a service or resource, by node IDs.
type GraphLink struct {
	From string `json:"from"`
	To   string `json:"to"`
}
