package core

import (
	"slices"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// Databases on one server must land in one server frame, and a shared unit in its instance's group once, however
// many workspaces use it; otherwise the Flow page shows servers and instances that do not exist.
func TestGraphGroupsServersAndSharedUnits(t *testing.T) {
	t.Parallel()

	g := graphBuilder{groups: map[string]*contract.GraphGroup{}, links: map[contract.GraphLink]bool{}}
	shared := sharedGroup("customer@develop")
	g.groups[shared] = &contract.GraphGroup{ID: shared, Kind: contract.GroupShared, Nodes: []contract.GraphNode{}}
	unused := sharedGroup("s3@seaweedfs")
	g.groups[unused] = &contract.GraphGroup{ID: unused, Kind: contract.GroupShared, Nodes: []contract.GraphNode{}}

	for _, name := range []string{"shop-a", "shop-b"} {
		g.workspace(contract.Workspace{
			Name: name,
			Services: []contract.ServiceState{
				{Name: "booking", PublicURL: "http://booking." + name + ".localhost:7080"},
				{Name: "customer", Shared: "customer@develop"},
			},
			Resources: []contract.ResourceState{
				{Name: "booking-db", Kind: "postgres", Version: 16, Isolation: contract.Database},
				{Name: "strapi-db", Kind: "postgres", Version: 16, Isolation: contract.Instance},
			},
		})
	}

	out := g.graph()

	if n := len(g.groups[shared].Nodes); n != 1 {
		t.Fatalf("shared group has %d nodes, want customer once", n)
	}

	// A shared instance no workspace uses has nothing to draw; its empty box overlapped the proxy.
	if slices.ContainsFunc(out.Groups, func(gr contract.GraphGroup) bool { return gr.ID == unused }) {
		t.Fatal("the graph holds the group of a shared instance no workspace uses")
	}

	servers := map[string]string{}
	for _, n := range g.groups["shop-a"].Nodes {
		if n.Server != nil {
			servers[n.Name] = n.Server.ID
		}
	}

	if servers["booking-db"] != "localspace:postgres-16" || servers["strapi-db"] != "" {
		t.Fatalf("servers = %v, want booking-db on localspace:postgres-16 and strapi-db on its own instance", servers)
	}

	proxied := 0
	for _, l := range out.Links {
		if l.From == contract.GraphProxyID {
			proxied++
		}
	}

	if proxied != 2 {
		t.Fatalf("proxy links to %d services, want booking of each workspace", proxied)
	}
}
