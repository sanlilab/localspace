package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/env"
	"github.com/sanlilab/localspace/internal/core/remote"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// Prefixes of the source an external part resolved to, as its readers record it.
const (
	sourceWorkspace = "workspace:"
	sourceRemote    = "remote:"
	sourceURL       = "url:"
)

// noLinksKey marks a context whose loads leave external parts that reach other workspaces unresolved: a load of a
// workspace for what one of its services gives, which must not follow that workspace's own parts in turn.
type noLinksKey struct{}

// upChainKey holds the ids of the workspaces whose start is under way in a context, so a start that external parts
// lead back to a workspace already starting does not start it again.
type upChainKey struct{}

// togetherKey holds the names of the workspaces that one call makes, starts or stops.
type togetherKey struct{}

// withTogether is ctx for a call that makes, starts or stops the workspaces called names, one after the other.
func withTogether(ctx context.Context, names []string) context.Context {
	return context.WithValue(ctx, togetherKey{}, names)
}

// together reports whether the workspace called name is one of them. An external part that can reach it reaches it,
// although it does not run yet or fails.
func together(ctx context.Context, name string) bool {
	names, _ := ctx.Value(togetherKey{}).([]string)

	return slices.Contains(names, name)
}

// laterKey holds the names of those workspaces that start after the one that starts now.
type laterKey struct{}

// startsFirst reports whether a start of services of l first starts what part reaches in workspace other: the part has
// start: true. One that starts in the same call has a turn of its own. Only services that wait for it bring it forward.
func startsFirst(ctx context.Context, l *loaded, services []string, part, other string) bool {
	if !together(ctx, other) {
		return l.base.External[part].Start
	}

	later, _ := ctx.Value(laterKey{}).([]string)

	return slices.Contains(later, other) && waitFor(l.t, services, part)
}

// waitFor reports whether one of services has name in its depends_on.
func waitFor(t template.Template, services []string, name string) bool {
	return slices.ContainsFunc(services, func(s string) bool { return slices.Contains(t.Services[s].DependsOn, name) })
}

// wanted is a workspace that a source looks for: its template, and either the ref its service runs from or its
// development context.
type wanted struct {
	template string
	ref      string
	context  string
}

// describe says which workspaces w stands for, after its template: "on main", or "in context ABC-123".
func (w wanted) describe() string {
	if w.context != "" {
		return "in context " + w.context
	}

	return "on " + w.ref
}

// link is a service of another workspace that an external part reaches.
type link struct {
	row     db.Workspace
	service string
	// status is the status of the service in its workspace: its unit's, or remote when it runs on a remote there.
	status string
	// url is how the host reaches it, as a view shows it.
	url    string
	target env.Target
}

// available reports whether the linked service answers now.
func (k *link) available() bool {
	return k.status == contract.UnitRunning || k.status == contract.UnitRemote
}

// mergedAttrs is base with over laid on it; nil when both are empty.
func mergedAttrs(base, over map[string]string) map[string]string {
	if len(base) == 0 && len(over) == 0 {
		return nil
	}

	out := make(map[string]string, len(base)+len(over))
	maps.Copy(out, base)
	maps.Copy(out, over)

	return out
}

// externalUse is external part name of a workspace as far as its template and the workspace's choice ch decide it:
// a part with one URL, a picked remote source or URL, or a part whose sources the core tries against the other
// workspaces.
func externalUse(name string, e template.External, ch remoteChoice) (remoteUse, error) {
	u := remoteUse{name: name, own: true}

	switch {
	case ch.url != "":
		u.url, u.attrs, u.picked = ch.url, e.Attrs, shownURL(ch.url)
		u.source, u.label = sourceURL+ch.url, u.picked
	case ch.name != "":
		s, listed := e.Named(ch.name)
		if !listed {
			return u, contract.Errorf(contract.Conflict,
				"%s is set to the remote source %s, which the template does not list any more; set it to %s", name,
				ch.name, remote.Auto)
		}

		u.url, u.ready, u.attrs = s.URL, s.Ready, mergedAttrs(e.Attrs, s.Attrs)
		u.picked = remote.Prefix + ch.name
		u.source, u.label = sourceRemote+ch.name, u.picked
	case len(e.From) == 0:
		u.url, u.ready, u.attrs, u.source = e.URL, e.Ready, e.Attrs, sourceURL+e.URL
	default:
		u.pending, u.pin = true, ch.workspace
		if ch.workspace != "" {
			u.picked = remote.WorkspacePrefix + ch.workspace
		}
	}

	return u, nil
}

// checkPins refuses a pick of an external part to a workspace that does not exist, or to workspace self.
func (c *Core) checkPins(ctx context.Context, self string, p placement) error {
	for _, part := range slices.Sorted(maps.Keys(p.remote)) {
		name := p.remote[part].workspace
		if name == "" {
			continue
		}

		if name == self {
			return contract.Errorf(contract.Invalid, "%s=%s%s: a workspace cannot reach its own service this way",
				part, remote.WorkspacePrefix, name)
		}

		if _, err := c.workspaceRow(ctx, name); err != nil {
			return err
		}
	}

	return nil
}

// linkParts resolves the pending external parts of uses for the workspace row, whose sources are sources: to a
// service of another workspace, a remote source, or a problem that says why none is available.
func (c *Core) linkParts(
	ctx context.Context,
	row db.Workspace,
	sources []db.Source,
	t template.Template,
	uses map[string]remoteUse,
) {
	if ctx.Value(noLinksKey{}) != nil {
		return
	}

	for _, name := range slices.Sorted(maps.Keys(uses)) {
		if u := uses[name]; u.pending {
			uses[name] = c.linkPart(ctx, row, sources, name, t.External[name], u)
		}
	}
}

// linkPart resolves pending part name: to the workspace it is pinned to, else to the first of its sources that is
// available.
func (c *Core) linkPart(
	ctx context.Context,
	row db.Workspace,
	sources []db.Source,
	name string,
	e template.External,
	u remoteUse,
) remoteUse {
	u.pending = false

	if u.pin != "" {
		target, err := c.workspaceRow(ctx, u.pin)
		if err != nil {
			u.problem = fmt.Sprintf("%s is set to workspace %s, which does not exist; set it to %s", name, u.pin,
				remote.Auto)

			return u
		}

		return c.withLink(ctx, u, e, target)
	}

	var tried []string

	for _, s := range e.From {
		var (
			r    remoteUse
			why  string
			done bool
		)

		if s.Workspace == nil {
			r = urlSource(name, e, s, u.extra)
			done = s.Ready == "" || c.reachable(ctx, row, name, r, false) == nil
			why = r.label + " does not answer"
		} else {
			r, why, done = c.tryWorkspace(ctx, row, sources, name, e, *s.Workspace, u)
		}

		if done {
			return r
		}

		tried = append(tried, why)
	}

	u.problem = fmt.Sprintf("no source of %s is available: %s", name, strings.Join(tried, "; "))

	return u
}

// tryWorkspace tries workspace source ws of part name: done with the use it settles on, which may hold a problem
// that ends the search, else why the source is not available.
func (c *Core) tryWorkspace(
	ctx context.Context,
	row db.Workspace,
	sources []db.Source,
	name string,
	e template.External,
	ws template.WorkspaceSource,
	u remoteUse,
) (remoteUse, string, bool) {
	w := wanted{template: ws.Template, ref: ws.Ref, context: ws.Context}

	switch {
	case w.context == template.ContextSame && row.Context == "":
		return u, fmt.Sprintf("%s has no context to match workspaces of %s with", row.Name, w.template), false
	case w.context == template.ContextSame:
		w.context = row.Context
	case w.ref == template.RefSame:
		w.ref = sameRef(sources, ws.Repo)
	}

	found, err := c.findWorkspaces(ctx, row, w, e.Service)
	if err != nil {
		u.problem = err.Error()

		return u, "", true
	}

	switch len(found) {
	case 0:
		if !e.Create || w.context != "" {
			return u, fmt.Sprintf("no workspace of %s %s runs %s", w.template, w.describe(), e.Service), false
		}

		u.create = &w
		u.problem = fmt.Sprintf("no workspace of %s runs %s %s yet; lo up makes one", w.template, e.Service,
			w.describe())

		return u, "", true
	case 1:
		lu := c.withLink(ctx, u, e, found[0])
		if lu.problem == "" && (lu.link.available() || e.Start || together(ctx, found[0].Name)) {
			return lu, "", true
		}

		return u, fmt.Sprintf("workspace %s does not run %s", found[0].Name, e.Service), false
	default:
		u.problem = fmt.Sprintf("workspaces %s all run %s of %s %s; set %s to one of them with workspace:<name>",
			strings.Join(workspaceNames(found), ", "), e.Service, w.template, w.describe(), name)

		return u, "", true
	}
}

// urlSource is remote source s of part name, with the attributes of the part and of the workspace laid around its
// own.
func urlSource(name string, e template.External, s template.Source, extra map[string]string) remoteUse {
	r := remoteUse{
		name: name, url: s.URL, ready: s.Ready, attrs: mergedAttrs(mergedAttrs(e.Attrs, s.Attrs), extra), own: true,
		source: sourceURL + s.URL, label: shownURL(s.URL),
	}

	if s.Name != "" {
		r.source, r.label = sourceRemote+s.Name, remote.Prefix+s.Name
	}

	return r
}

func workspaceNames(rows []db.Workspace) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Name
	}

	return out
}

// sameRef is the branch a workspace whose sources are sources runs: the ref of repo, or of its one source.
func sameRef(sources []db.Source, repo string) string {
	for _, s := range sources {
		if s.Repo == repo || (repo == "" && len(sources) == 1) {
			return s.Ref
		}
	}

	return ""
}

// findWorkspaces are the workspaces other than self of template w.template that have service: those whose service
// runs from w.ref, or those in context w.context.
func (c *Core) findWorkspaces(
	ctx context.Context,
	self db.Workspace,
	w wanted,
	service string,
) ([]db.Workspace, error) {
	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("read workspaces: %w", err)
	}

	var out []db.Workspace

	for _, row := range rows {
		if row.ID == self.ID || row.Template != w.template {
			continue
		}

		found, matchErr := c.matches(ctx, row, w, service)
		if matchErr != nil {
			return nil, matchErr
		}

		if found {
			out = append(out, row)
		}
	}

	return out, nil
}

// matches reports whether workspace row, of the template w asks for, has service in the context or on the ref w asks
// for.
func (c *Core) matches(ctx context.Context, row db.Workspace, w wanted, service string) (bool, error) {
	q := c.store.Q()

	if w.context != "" {
		if row.Context != w.context {
			return false, nil
		}

		_, err := q.GetUnit(ctx, db.GetUnitParams{Owner: row.ID, Name: service})
		if errors.Is(err, sql.ErrNoRows) {
			// A workspace has no unit of a service that a shared instance runs for it.
			shared, sharedErr := q.ListSharedOf(ctx, row.ID)

			return slices.ContainsFunc(shared, func(inst db.SharedInstance) bool {
				return inst.Service == service
			}), sharedErr
		}

		if err != nil {
			return false, fmt.Errorf("read units of %s: %w", row.Name, err)
		}

		return true, nil
	}

	sources, err := q.ListSources(ctx, row.ID)
	if err != nil {
		return false, fmt.Errorf("read sources of %s: %w", row.Name, err)
	}

	return slices.ContainsFunc(sources, func(s db.Source) bool {
		return s.Ref == w.ref && slices.Contains(servicesOf(s), service)
	}), nil
}

// withLink is u reaching service e.Service of workspace target, or a problem that says why it cannot.
func (c *Core) withLink(ctx context.Context, u remoteUse, e template.External, target db.Workspace) remoteUse {
	tl, err := c.load(context.WithValue(ctx, noLinksKey{}, true), target)
	if err != nil {
		u.problem = fmt.Sprintf("workspace %s: %v", target.Name, err)

		return u
	}

	s, ok := tl.t.Services[e.Service]
	if !ok {
		u.problem = fmt.Sprintf("workspace %s has no service %s", target.Name, e.Service)

		return u
	}

	k := &link{row: target, service: e.Service}
	attrs := mergedAttrs(mergedAttrs(e.Attrs, s.Attrs), u.extra)

	if tl.away(e.Service) {
		r := tl.remotes[e.Service]
		k.status, k.url = contract.UnitRemote, shownURL(r.url)
		k.target = env.Target{
			Kind:   env.KindService,
			Remote: &env.Remote{URL: r.url, Attrs: mergedAttrs(r.attrs, attrs)},
		}
	} else {
		unit, _ := tl.serviceUnit(e.Service)

		k.status = unit.Status
		if k.status == "" {
			k.status = contract.UnitStopped
		}

		// The consumer reaches it through the host, whatever it runs as in its workspace.
		k.target = env.Target{
			Kind: env.KindService, Run: contract.RunProcess, HostPort: int(unit.HostPort.Int64),
			Loopback: unit.Loopback.String, Attrs: attrs, Linked: true,
			PublicURL: c.publicURL(ctx, tl, e.Service), PublicPort: c.publicPort(ctx, tl, e.Service),
		}

		if k.target.HostPort == 0 {
			k.target.Problem = fmt.Sprintf("workspace %s has not started %s yet", target.Name, e.Service)
		} else {
			addr := env.Address(contract.RunProcess, "", k.target)
			k.url = "http://" + net.JoinHostPort(addr.Host, strconv.Itoa(addr.Port))
		}
	}

	u.link, u.attrs = k, attrs
	u.source = sourceWorkspace + target.ID + "/" + e.Service
	u.label = remote.WorkspacePrefix + target.Name

	return u
}

// linkTarget is how references read external part u: the service it reaches, its remote, or its problem.
func linkTarget(name string, u remoteUse) env.Target {
	switch {
	case u.link != nil:
		return u.link.target
	case u.pending:
		return env.Target{Kind: env.KindService, Problem: name + " is not resolved here"}
	case u.problem != "":
		return env.Target{Kind: env.KindService, Problem: u.problem}
	default:
		return env.Target{Kind: env.KindService, Remote: u.env()}
	}
}

// partView is external part u as a view shows it, when it reaches a workspace or has no source; ok is false for a
// part on a remote, which shows as remotes do.
func partView(u remoteUse) (contract.RemoteUnit, bool) {
	switch {
	case u.link != nil:
		return contract.RemoteUnit{
			Name: u.name, URL: u.link.url, Status: u.link.status, Attrs: hideAttrs(u.attrs),
			Workspace: u.link.row.Name, Service: u.link.service, Source: u.label, Pick: u.picked,
		}, true
	case u.problem != "" || u.pending:
		return contract.RemoteUnit{
			Name:    u.name,
			Status:  contract.UnitUnresolved,
			Problem: u.problem,
			Pick:    u.picked,
		}, true
	default:
		return contract.RemoteUnit{}, false
	}
}

// linkedReady says why external part u cannot be used by a service that depends on it now, or nil.
func linkedReady(u remoteUse) error {
	switch {
	case u.link != nil && !u.link.available():
		return contract.Errorf(contract.Unavailable, "workspace %s does not run %s (%s)", u.link.row.Name,
			u.link.service, u.link.status)
	case u.problem != "":
		return contract.Errorf(contract.Unavailable, "%s", u.problem)
	default:
		return nil
	}
}

// partsRead are the external parts of t that the services among names read or depend on, sorted.
func partsRead(t template.Template, names []string) []string {
	seen := map[string]bool{}

	for _, name := range names {
		s := t.Services[name]
		for target := range s.References() {
			seen[target] = true
		}

		for _, dep := range s.DependsOn {
			seen[dep] = true
		}
	}

	return slices.DeleteFunc(slices.Sorted(maps.Keys(seen)), func(name string) bool {
		_, isExternal := t.External[name]

		return !isExternal
	})
}

// upLinks makes ready what the external parts that services of l read reach before they start: it starts the
// workspace of a service that is stopped when the part says start, and makes and starts the workspace a part says to
// create. A part whose workspace does not start fails, and so do the services that depend on it.
func (c *Core) upLinks(ctx context.Context, l *loaded, ru *run, services []string, r contract.UpRequest) error {
	chain, _ := ctx.Value(upChainKey{}).([]string)
	ctx = context.WithValue(ctx, upChainKey{}, append(slices.Clone(chain), l.row.ID))

	changed := false

	for _, name := range partsRead(l.t, services) {
		u, e := l.remotes[name], l.base.External[name]

		var err error

		switch {
		case u.create != nil:
			err = c.makeLinked(ctx, l, *u.create, e.Service, r)
		case u.link != nil && !u.link.available() && !slices.Contains(chain, u.link.row.ID) &&
			startsFirst(ctx, l, services, name, u.link.row.Name):
			err = c.upLinked(ctx, u.link.row.Name, e.Service, r)
		default:
			continue
		}

		changed = true

		if err != nil {
			c.fail(ctx, ru, name, false, err)
		}
	}

	if !changed {
		return nil
	}

	return c.refresh(ctx, l)
}

// upLinked starts service of workspace name, and what it needs, for a consumer's start r.
func (c *Core) upLinked(ctx context.Context, name, service string, r contract.UpRequest) error {
	res, err := c.Up(ctx, contract.UpRequest{
		Name: name, Services: []string{service}, Progress: r.Progress,
		// The start of a context asked about the memory of all of them.
		Anyway: r.Anyway || together(ctx, name),
	})
	if err != nil {
		return fmt.Errorf("start workspace %s: %w", name, err)
	}

	if failure := res.Failure(); failure != nil {
		return fmt.Errorf("start workspace %s: %w", name, failure)
	}

	return nil
}

// makeLinked makes the workspace that a source of l wants, from its template with service on its ref, and starts it.
// The workspace is named after the ref, or after the template and the ref when the ref's name is taken.
func (c *Core) makeLinked(ctx context.Context, l *loaded, w wanted, service string, r contract.UpRequest) error {
	name := strings.ReplaceAll(w.ref, "/", "-")
	if _, err := c.workspaceRow(ctx, name); err == nil {
		name = w.template + "--" + name
	}

	if _, err := c.New(ctx, contract.NewRequest{
		Name: name, Template: w.template, Picks: map[string]string{service: w.ref},
	}); err != nil {
		return fmt.Errorf("make the workspace of %s on %s for %s: %w", w.template, w.ref, l.row.Name, err)
	}

	return c.upLinked(ctx, name, service, r)
}

// recordUses records which source each external part that service name of l reads resolved to as it starts.
func (c *Core) recordUses(ctx context.Context, l *loaded, name string) error {
	q := c.store.Q()

	if err := q.DeleteExternalUses(ctx, db.DeleteExternalUsesParams{WorkspaceID: l.row.ID, Service: name}); err != nil {
		return fmt.Errorf("forget what %s used: %w", name, err)
	}

	for _, part := range partsRead(l.t, []string{name}) {
		u := l.remotes[part]
		if u.source == "" {
			continue
		}

		p := db.SetExternalUseParams{WorkspaceID: l.row.ID, Service: name, Part: part, Source: u.source}
		if u.link != nil {
			p.TargetID, p.TargetService = u.link.row.ID, u.link.service
		}

		if err := q.SetExternalUse(ctx, p); err != nil {
			return fmt.Errorf("record what %s uses: %w", name, err)
		}
	}

	return nil
}

// checkUsers refuses to stop services of workspace row, all of them when services is empty, while a running service
// of another workspace reaches one of them through an external part. One that stops together with row does not count.
func (c *Core) checkUsers(ctx context.Context, row db.Workspace, services []string) error {
	users, err := c.store.Q().ListExternalUsers(ctx, row.ID)
	if err != nil {
		return fmt.Errorf("read who uses %s: %w", row.Name, err)
	}

	var names []string

	for _, u := range users {
		if together(ctx, u.Workspace) || len(services) > 0 && !slices.Contains(services, u.TargetService) {
			continue
		}

		if u.Status != contract.UnitRunning && !c.failedButRuns(ctx, u) {
			continue
		}

		names = append(names, fmt.Sprintf("%s/%s reads %s from %s", u.Workspace, u.Service, u.Part, u.TargetService))
	}

	if len(names) == 0 {
		return nil
	}

	return contract.Forceable(contract.Errorf(contract.Conflict,
		"%s is in use: %s; stop those first; --force stops it anyway, and they lose it", row.Name,
		strings.Join(names, ", ")))
}

// failedButRuns reports whether user is recorded as failed while its process still runs, as one does that never
// became ready.
func (c *Core) failedButRuns(ctx context.Context, user db.ListExternalUsersRow) bool {
	if user.Status != contract.UnitFailed {
		return false
	}

	row, err := c.workspaceRow(ctx, user.Workspace)
	if err != nil {
		return false
	}

	u, err := c.store.Q().GetUnit(ctx, db.GetUnitParams{Owner: row.ID, Name: user.Service})

	return err == nil && c.unitRuns(ctx, row, u)
}

// addUsers sets Users on the services of ws that services of other workspaces reached when they last started.
func (c *Core) addUsers(ctx context.Context, row db.Workspace, ws *contract.Workspace) {
	users, err := c.store.Q().ListExternalUsers(ctx, row.ID)
	if err != nil {
		return
	}

	for _, u := range users {
		i := slices.IndexFunc(ws.Services, func(s contract.ServiceState) bool { return s.Name == u.TargetService })
		if i < 0 {
			continue
		}

		ws.Services[i].Users = append(ws.Services[i].Users, contract.ExternalUser{
			Workspace: u.Workspace, Service: u.Service, Part: u.Part, Running: u.Status == contract.UnitRunning,
		})
	}
}
