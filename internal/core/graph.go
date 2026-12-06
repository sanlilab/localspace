package core

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
)

// Graph implements [contract.Core]: every workspace and shared instance as a group of its services and resources,
// and a link for each reference a service makes in its env or mounts.
func (c *Core) Graph(ctx context.Context) (contract.Graph, error) {
	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return contract.Graph{}, fmt.Errorf("read workspaces: %w", err)
	}

	instances, err := c.SharedList(ctx)
	if err != nil {
		return contract.Graph{}, err
	}

	g := graphBuilder{groups: map[string]*contract.GraphGroup{}, links: map[contract.GraphLink]bool{}}
	for _, inst := range instances {
		id := sharedGroup(inst.Service + "@" + inst.Ref)
		g.groups[id] = &contract.GraphGroup{
			ID: id, Name: inst.Service + "@" + inst.Ref, Kind: contract.GroupShared, Status: inst.Status,
			Nodes: []contract.GraphNode{}, Users: inst.Users,
		}
	}

	for _, listed := range rows {
		row, reconcileErr := c.reconcile(ctx, listed)
		if reconcileErr != nil {
			return contract.Graph{}, reconcileErr
		}

		ws, viewErr := c.view(ctx, row)
		if viewErr != nil {
			return contract.Graph{}, viewErr
		}

		t, loadErr := c.loadTemplate(row.TemplateDir, row.TemplateFile, modeOf(row))
		if loadErr != nil {
			return contract.Graph{}, loadErr
		}

		g.workspace(ws)

		for _, name := range slices.Sorted(maps.Keys(t.Services)) {
			if g.isRemote(ws, name) {
				continue
			}

			for _, target := range slices.Sorted(maps.Keys(t.Services[name].Reaches())) {
				g.link(g.nodeOf(ws, name), g.nodeOf(ws, target))
			}
		}
	}

	out := g.graph()
	out.Proxy = c.graphProxy(ctx)

	if out.Proxy.Unused {
		out.Links = slices.DeleteFunc(
			out.Links,
			func(l contract.GraphLink) bool { return l.From == contract.GraphProxyID },
		)
	}

	return out, nil
}

// graphProxy is the proxy as it is now: what its container does (running, stopped, or missing when it never started
// or was removed) and the ports it listens on, or will listen on.
func (c *Core) graphProxy(ctx context.Context) contract.GraphProxy {
	p := contract.GraphProxy{Name: c.proxySettings().Provider, Status: contract.UnitMissing}
	ports := c.proxyPorts(ctx)

	if proxy, err := c.proxy(); err == nil {
		status, statusErr := proxy.Status(ctx)

		switch {
		case statusErr != nil:
			p.Status = contract.UnitStopped
		case status.State == contract.UnitRunning:
			p.Status, ports = contract.UnitRunning, status.Ports
		default:
			p.Status = status.State
		}
	}

	set := c.proxySettings()

	p.Address = fmt.Sprintf("*.%s:%d · :%d https", set.Domain, ports.HTTP, ports.HTTPS)

	if set.Address == config.AddressIP {
		p.Unused, p.Address = true, "not used: ip mode"
	}

	return p
}

func sharedGroup(instance string) string { return "shared:" + instance }

// graphBuilder gathers nodes into groups and links, each once, however many workspaces name them.
type graphBuilder struct {
	groups map[string]*contract.GraphGroup
	links  map[contract.GraphLink]bool
	// where maps a workspace's unit to its node, in the workspace or in a shared instance.
	where map[string]string
}

// workspace adds a workspace's group, and its shared units to their instances' groups.
func (g *graphBuilder) workspace(ws contract.Workspace) {
	if g.where == nil {
		g.where = map[string]string{}
	}

	group := &contract.GraphGroup{
		ID: ws.Name, Name: ws.Name, Kind: contract.GroupWorkspace, Status: ws.Status, Nodes: []contract.GraphNode{},
	}
	g.groups[group.ID] = group

	for _, s := range ws.Services {
		node := contract.GraphNode{
			Name: s.Name, Kind: kindService, Framework: s.Framework, Run: s.Run, Status: s.Status,
			Health: s.Health, HealthReason: s.HealthReason, Restarts: s.Restarts,
			Address: address(s.PublicURL, s.HostPort), Public: s.PublicURL != "", Aliases: s.Aliases,
		}
		if s.NextURL != "" {
			node.NextAddress = address(s.NextURL, s.HostPort)
		}

		if s.Remote != nil {
			node.Remote, node.Address = s.Remote, s.Remote.URL
		}

		if id := g.place(ws, group, s.Shared, node); node.Public {
			g.link(contract.GraphProxyID, id)
		}
	}

	for _, r := range ws.Resources {
		node := contract.GraphNode{
			Name: r.Name, Kind: kindResource, Framework: r.Kind, Status: r.Status, Address: address("", r.HostPort),
			Server: serverOf(r),
		}
		if node.Address == "" && r.Server != "" {
			node.Address = r.Server
		}

		if r.Remote != nil {
			node.Remote, node.Address, node.Server = r.Remote, r.Remote.URL, nil
		}

		g.place(ws, group, r.Shared, node)
	}

	for i := range ws.External {
		r := ws.External[i]

		addr := r.URL
		if r.Workspace != "" {
			addr = strings.TrimSpace(r.Workspace + "/" + r.Service + " " + r.URL)
		}

		g.place(ws, group, "", contract.GraphNode{
			Name: r.Name, Kind: contract.NodeRemote, Status: r.Status, Address: addr, Remote: &r,
		})
	}
}

// isRemote reports whether service name of ws runs elsewhere, which makes it a node with no references of its own.
func (g *graphBuilder) isRemote(ws contract.Workspace, name string) bool {
	return slices.ContainsFunc(ws.Services, func(s contract.ServiceState) bool {
		return s.Name == name && s.Remote != nil
	})
}

// serverOf is the server a resource lives on: its own instance, the user's server, or the one localspace runs for
// database isolation, one per kind and major version.
func serverOf(r contract.ResourceState) *contract.GraphServer {
	kind := r.Kind
	if r.Version > 0 {
		kind += " " + strconv.Itoa(r.Version)
	}

	switch {
	case r.Isolation != contract.Database:
		return &contract.GraphServer{Name: kind + " · own instance"}
	case r.Server != "":
		return &contract.GraphServer{ID: "server:" + r.Server, Name: kind + " · " + r.Server}
	default:
		return &contract.GraphServer{
			ID: "localspace:" + r.Kind + "-" + strconv.Itoa(r.Version), Name: kind + " · localspace server",
		}
	}
}

// place puts a node in its workspace's group, or in its shared instance's group once.
func (g *graphBuilder) place(
	ws contract.Workspace, own *contract.GraphGroup, shared string, node contract.GraphNode,
) string {
	group := own
	if shared != "" {
		if sg, ok := g.groups[sharedGroup(shared)]; ok {
			group = sg
		}
	}

	node.ID = group.ID + "/" + node.Name
	g.where[ws.Name+"/"+node.Name] = node.ID

	if !slices.ContainsFunc(group.Nodes, func(n contract.GraphNode) bool { return n.ID == node.ID }) {
		group.Nodes = append(group.Nodes, node)
	}

	return node.ID
}

func (g *graphBuilder) nodeOf(ws contract.Workspace, name string) string {
	return g.where[ws.Name+"/"+name]
}

func (g *graphBuilder) link(from, to string) {
	if from != "" && to != "" && from != to {
		g.links[contract.GraphLink{From: from, To: to}] = true
	}
}

func (g *graphBuilder) graph() contract.Graph {
	out := contract.Graph{Groups: []contract.GraphGroup{}, Links: []contract.GraphLink{}}

	// A shared instance no workspace uses has no unit to show, only a header the layout cannot size.
	for _, id := range slices.Sorted(maps.Keys(g.groups)) {
		if group := g.groups[id]; len(group.Nodes) > 0 {
			out.Groups = append(out.Groups, *group)
		}
	}

	out.Links = slices.SortedFunc(maps.Keys(g.links), func(a, b contract.GraphLink) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})

	return out
}

// address is where a unit answers: its public URL's host, else its port on loopback.
func address(publicURL string, hostPort int) string {
	if u, err := url.Parse(publicURL); err == nil && u.Host != "" {
		return u.Host
	}

	if hostPort > 0 {
		return loopback4 + ":" + strconv.Itoa(hostPort)
	}

	return ""
}
