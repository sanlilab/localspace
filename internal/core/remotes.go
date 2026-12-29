package core

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/env"
	"github.com/sanlilab/localspace/internal/core/ready"
	"github.com/sanlilab/localspace/internal/core/ref"
	"github.com/sanlilab/localspace/internal/core/remote"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

const (
	// localPick is what a pick says to run a service or resource here, at the repo's own ref, when its workspace or
	// template has it on a remote.
	localPick = "local"
	// remoteFresh is how long an answer to a ready check holds before a read asks again.
	remoteFresh = 10 * time.Second
	// remoteProbe is how long a read waits for a remote to answer.
	remoteProbe = 2 * time.Second
	// remoteWait is how long a start waits for a remote that a service depends on.
	remoteWait = 15 * time.Second
)

// remoteChoice is where a service or resource runs when it runs elsewhere in a workspace: a remote of the template,
// by name, or a URL entered for the workspace, which may be a ${secret:...} reference that holds one. For an external
// part it may instead name the workspace whose service the part reaches.
type remoteChoice struct {
	name      string
	url       string
	workspace string
}

// remoteUse is a service, a resource or a thing of the template that runs elsewhere in a workspace: what the
// template's remote or the entered URL says, with the workspace's own attributes laid over it. Values are as written;
// they may hold ${secret:...} and ${env:...}.
type remoteUse struct {
	// name is the remote of the template in use, empty for an entered URL. For a remote that has no local
	// counterpart it is the remote's own name.
	name  string
	url   string
	ready string
	attrs map[string]string
	// own is set for a remote of the template that has no local counterpart.
	own bool

	// pending is set for an external part whose sources are still to be tried against the other workspaces; pin is
	// the workspace the workspace set it to, and picked the named remote source or URL it was set to.
	pending bool
	pin     string
	picked  string
	// link is set when an external part reaches a service of another workspace.
	link *link
	// create is set when no workspace of a source is found yet and the part makes one at the next start.
	create *wanted
	// problem says why an external part has no source that is available.
	problem string
	// source names the source of an external part that won, as its readers record it; label is how it shows.
	source string
	label  string
	// extra are the attributes the workspace gives a pending part, laid over what its source gives.
	extra map[string]string
}

func (u remoteUse) env() *env.Remote {
	return &env.Remote{URL: u.url, Attrs: u.attrs}
}

// gives reports whether the remote gives attr to references: it lists it, or its URL holds it. A URL that is not
// known before it is read, because it holds a secret or a variable, is taken to give what a URL can. A service of
// another workspace, or a part whose source is not known yet, is taken to give what is read.
func (u remoteUse) gives(attr string, resource bool) bool {
	if _, listed := u.attrs[attr]; listed || u.pending || u.link != nil || u.problem != "" {
		return true
	}

	if strings.Contains(u.url, "${") {
		return remote.Gives(attr, resource)
	}

	_, ok := remote.Derive(u.url)[attr]

	return ok && (resource || remote.Gives(attr, false))
}

// placement is what a request decides about where services and resources run.
type placement struct {
	// remote are the ones that run elsewhere.
	remote map[string]remoteChoice
	// local are the ones the request says to run here, which a default remote would otherwise move.
	local map[string]bool
	// refs are the picks left over: a branch or a checkout path for a service or repo.
	refs map[string]string
}

// splitPicks separates the picks that name a remote from the branches and checkouts, which source resolution takes.
func splitPicks(t template.Template, picks map[string]string) (placement, error) {
	p := placement{remote: map[string]remoteChoice{}, local: map[string]bool{}, refs: map[string]string{}}

	for _, key := range slices.Sorted(maps.Keys(picks)) {
		if err := p.add(t, key, picks[key]); err != nil {
			return p, err
		}
	}

	return p, nil
}

// add records the pick key=value: where a service or resource runs, or a ref for source resolution.
func (p placement) add(t template.Template, key, value string) error {
	if e, isExternal := t.External[key]; isExternal {
		return p.addExternal(key, value, e)
	}

	kind, name := remote.KindOf(value)
	s, isService := t.Services[key]
	res, isResource := t.Resources[key]

	if !isService && !isResource {
		if kind != remote.Ref {
			return contract.Errorf(contract.Invalid,
				"%s=%s: only a service, a resource or an external part runs elsewhere; a repo takes a branch or a "+
					"checkout path", key, remote.Hide(value))
		}

		p.refs[key] = value

		return nil
	}

	switch kind {
	case remote.Template:
		remotes := remotesOf(s.Remotes, res.Remotes)
		if _, listed := remotes[name]; !listed {
			return contract.Errorf(contract.Invalid, "%s=%s: %s lists %s", key, value, key, remoteNames(remotes))
		}

		p.remote[key] = remoteChoice{name: name}
	case remote.Entered:
		if err := checkEntered(key, value); err != nil {
			return err
		}

		p.remote[key] = remoteChoice{url: value}
	case remote.Workspace:
		return contract.Errorf(contract.Invalid,
			"%s=%s: only an external part reaches another workspace; %s takes remote:<name>, a URL, or %s", key,
			value, key, localPick)
	case remote.Ref:
		if isResource && value != localPick {
			return contract.Errorf(contract.Invalid,
				"%s=%s: a resource takes remote:<name>, a URL, or %s to run it here", key, value, localPick)
		}

		p.local[key] = true
		if isService && value != localPick {
			p.refs[key] = value
		}
	}

	return nil
}

// addExternal records the pick key=value for external part e: a workspace, a named remote source, a URL, or auto,
// which gives the part back to the order of its sources.
func (p placement) addExternal(key, value string, e template.External) error {
	kind, name := remote.KindOf(value)

	switch kind {
	case remote.Template:
		if _, listed := e.Named(name); !listed {
			names := "no named remote sources"
			if rn := e.RemoteNames(); len(rn) > 0 {
				names = "the remote sources " + strings.Join(rn, ", ")
			}

			return contract.Errorf(contract.Invalid, "%s=%s: %s lists %s", key, value, key, names)
		}

		p.remote[key] = remoteChoice{name: name}
	case remote.Entered:
		if err := checkEntered(key, value); err != nil {
			return err
		}

		p.remote[key] = remoteChoice{url: value}
	case remote.Workspace:
		if !e.Linked() || name == "" {
			return contract.Errorf(contract.Invalid,
				"%s=%s: %s reaches no workspace; it takes remote:<name>, a URL, or %s", key, value, key, remote.Auto)
		}

		p.remote[key] = remoteChoice{workspace: name}
	case remote.Ref:
		if value != remote.Auto {
			return contract.Errorf(contract.Invalid,
				"%s=%s: %s is external; it takes workspace:<name>, remote:<name>, a URL, or %s", key, value, key,
				remote.Auto)
		}

		p.local[key] = true
	}

	return nil
}

// remotesOf is the remotes of whichever of a service and a resource of one name the template has.
func remotesOf(service, resource map[string]template.Remote) map[string]template.Remote {
	if service != nil {
		return service
	}

	return resource
}

func remoteNames(remotes map[string]template.Remote) string {
	if len(remotes) == 0 {
		return "no remotes"
	}

	return "the remotes " + strings.Join(slices.Sorted(maps.Keys(remotes)), ", ")
}

// checkEntered refuses an entered URL that has no host. A ${secret:...} reference is read when it is used.
func checkEntered(unit, value string) error {
	if remote.IsSecret(value) {
		return nil
	}

	if u, err := url.Parse(value); err != nil || u.Host == "" {
		return contract.Errorf(contract.Invalid, "%s=%s: not a URL with a host", unit, remote.Hide(value))
	}

	return nil
}

// placeRequest decides where each service and resource of a new workspace runs: what its picks say, else the default
// remote of its template, unless own or a local pick keeps it here.
func placeRequest(t template.Template, picks map[string]string, own []string) (placement, error) {
	p, err := splitPicks(t, picks)
	if err != nil {
		return p, err
	}

	for _, name := range own {
		if _, away := p.remote[name]; away {
			return p, contract.Errorf(contract.Invalid, "%s is in --own and is also picked as a remote", name)
		}
	}

	for _, name := range slices.Sorted(maps.Keys(t.Services)) {
		if def := t.Services[name].Default; def != "" && !p.local[name] && !slices.Contains(own, name) {
			if _, chosen := p.remote[name]; !chosen {
				p.remote[name] = remoteChoice{name: def}
			}
		}
	}

	for _, name := range slices.Sorted(maps.Keys(t.Resources)) {
		if def := t.Resources[name].Default; def != "" && !p.local[name] {
			if _, chosen := p.remote[name]; !chosen {
				p.remote[name] = remoteChoice{name: def}
			}
		}
	}

	return p, nil
}

// resolveUses turns choices and workspace attributes into what each unit that runs elsewhere is, together with the
// template's remotes that have no local counterpart. A choice of a unit the template no longer has is dropped.
func resolveUses(
	t template.Template,
	choices map[string]remoteChoice,
	attrs map[string]map[string]string,
) (map[string]remoteUse, error) {
	out := map[string]remoteUse{}

	for _, unit := range slices.Sorted(maps.Keys(choices)) {
		ch := choices[unit]

		s, isService := t.Services[unit]
		res, isResource := t.Resources[unit]

		if !isService && !isResource {
			continue
		}

		if ch.name == "" {
			out[unit] = remoteUse{url: ch.url}

			continue
		}

		rm, listed := remotesOf(s.Remotes, res.Remotes)[ch.name]
		if !listed {
			return nil, contract.Errorf(contract.Conflict,
				"%s runs on the remote %s, which the template does not list any more", unit, ch.name)
		}

		out[unit] = remoteUse{name: ch.name, url: rm.URL, ready: rm.Ready, attrs: rm.Attrs}
	}

	for _, name := range slices.Sorted(maps.Keys(t.External)) {
		u, err := externalUse(name, t.External[name], choices[name])
		if err != nil {
			return nil, err
		}

		out[name] = u
	}

	for unit, set := range attrs {
		u, ok := out[unit]
		if !ok {
			continue
		}

		if u.pending {
			u.extra = set
		} else {
			u.attrs = mergedAttrs(u.attrs, set)
		}

		out[unit] = u
	}

	return out, nil
}

// readRemoteRows reads the remote choices and attributes recorded for workspace id.
func readRemoteRows(
	ctx context.Context,
	q *db.Queries,
	id string,
) (map[string]remoteChoice, map[string]map[string]string, error) {
	rows, err := q.ListRemoteChoices(ctx, id)
	if err != nil {
		return nil, nil, fmt.Errorf("read remotes: %w", err)
	}

	attrRows, err := q.ListRemoteAttrs(ctx, id)
	if err != nil {
		return nil, nil, fmt.Errorf("read remote attributes: %w", err)
	}

	choices := make(map[string]remoteChoice, len(rows))
	for _, r := range rows {
		choices[r.Unit] = remoteChoice{name: r.Remote, url: r.Url, workspace: r.Workspace}
	}

	attrs := map[string]map[string]string{}

	for _, a := range attrRows {
		if attrs[a.Unit] == nil {
			attrs[a.Unit] = map[string]string{}
		}

		attrs[a.Unit][a.Attr] = a.Value
	}

	return choices, attrs, nil
}

// readRemoteUses reads the remotes of workspace id, as its recorded choices and attributes and template t say.
func readRemoteUses(ctx context.Context, q *db.Queries, id string, t template.Template) (map[string]remoteUse, error) {
	choices, attrs, err := readRemoteRows(ctx, q, id)
	if err != nil {
		return nil, err
	}

	return resolveUses(t, choices, attrs)
}

// recordRemotes inserts the choices and attributes of a workspace.
func recordRemotes(
	ctx context.Context,
	q *db.Queries,
	id string,
	choices map[string]remoteChoice,
	attrs map[string]map[string]string,
) error {
	for _, unit := range slices.Sorted(maps.Keys(choices)) {
		if err := q.SetRemoteChoice(ctx, db.SetRemoteChoiceParams{
			WorkspaceID: id, Unit: unit, Remote: choices[unit].name, Url: choices[unit].url,
			Workspace: choices[unit].workspace,
		}); err != nil {
			return fmt.Errorf("record the remote of %s: %w", unit, err)
		}
	}

	for _, unit := range slices.Sorted(maps.Keys(attrs)) {
		for _, attr := range slices.Sorted(maps.Keys(attrs[unit])) {
			if err := q.SetRemoteAttr(ctx, db.SetRemoteAttrParams{
				WorkspaceID: id, Unit: unit, Attr: attr, Value: attrs[unit][attr],
			}); err != nil {
				return fmt.Errorf("record %s.%s: %w", unit, attr, err)
			}
		}
	}

	return nil
}

// away reports whether name runs elsewhere in l: a service or resource with a remote, not a remote of the
// template that has no local counterpart.
func (l *loaded) away(name string) bool {
	return isAway(l.remotes, name)
}

// checkPlacement refuses a placement that cannot work: a volume or a shared service that runs elsewhere, an
// attribute for something that does not, a seed that needs a service elsewhere, and a remote that lacks an attribute
// that a service running here reads.
func checkPlacement(
	t template.Template,
	p placement,
	attrs map[string]map[string]string,
	shared []string,
) error {
	if err := checkAway(t, p, shared); err != nil {
		return err
	}

	uses, err := resolveUses(t, p.remote, attrs)
	if err != nil {
		return err
	}

	if err = checkAttrs(t, uses, attrs); err != nil {
		return err
	}

	return checkReads(t, uses)
}

// checkAttrs refuses attributes for a unit that does not run elsewhere, and attributes that the URL gives, which a
// workspace changes by entering another URL.
func checkAttrs(t template.Template, uses map[string]remoteUse, attrs map[string]map[string]string) error {
	for _, unit := range slices.Sorted(maps.Keys(attrs)) {
		if _, ok := uses[unit]; !ok {
			return contract.Errorf(contract.Invalid,
				"--attr %s: %s does not run elsewhere in this workspace; pick a remote for it first", unit, unit)
		}

		_, isResource := t.Resources[unit]

		for _, attr := range slices.Sorted(maps.Keys(attrs[unit])) {
			if remote.Gives(attr, isResource) {
				return contract.Errorf(contract.Invalid,
					"--attr %s.%s: %s comes from the URL; set %s=<url> instead", unit, attr, attr, unit)
			}
		}
	}

	return nil
}

// withoutRemote is names less those that run elsewhere.
func withoutRemote(names []string, away map[string]remoteChoice) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		_, isAway := away[name]

		return isAway
	})
}

// runningHere are the services of t that p does not send elsewhere, sorted.
func runningHere(t template.Template, p placement) []string {
	return withoutRemote(slices.Sorted(maps.Keys(t.Services)), p.remote)
}

// checkIgnored refuses env and isolation choices for services and resources that run elsewhere, which have
// no env of their own and no instance to isolate.
func checkIgnored(p placement, envs map[string]map[string]string, isolation map[string]contract.Isolation) error {
	for _, svc := range slices.Sorted(maps.Keys(envs)) {
		if _, away := p.remote[svc]; away {
			return contract.Errorf(
				contract.Invalid,
				"--env %s: %s runs on a remote in this workspace and has no env",
				svc,
				svc,
			)
		}
	}

	for _, res := range slices.Sorted(maps.Keys(isolation)) {
		if _, away := p.remote[res]; away {
			return contract.Errorf(contract.Invalid,
				"--isolation %s: %s runs on a remote in this workspace and has nothing to isolate", res, res)
		}
	}

	return nil
}

func checkAway(t template.Template, p placement, shared []string) error {
	for _, unit := range slices.Sorted(maps.Keys(p.remote)) {
		if slices.Contains(shared, unit) {
			return contract.Errorf(
				contract.Invalid,
				"%s runs on a remote in this workspace, so it cannot be shared: a remote has no instance to share",
				unit,
			)
		}

		if res, isResource := t.Resources[unit]; isResource && res.Kind == "volume" {
			return contract.Errorf(
				contract.Invalid,
				"%s is a volume; it holds files in this machine's engine and has no remote",
				unit,
			)
		}
	}

	for _, name := range shared {
		for _, target := range slices.Sorted(maps.Keys(t.Services[name].Reaches())) {
			if _, away := p.remote[target]; away {
				return contract.Errorf(contract.Invalid,
					"%s is shared, so it cannot use %s, which runs on a remote in this workspace", name, target)
			}
		}
	}

	for _, name := range slices.Sorted(maps.Keys(t.Resources)) {
		seed := t.Resources[name].Seed
		_, resourceAway := p.remote[name]
		_, serviceAway := p.remote[seed.Service]

		if seed.Run != "" && !resourceAway && serviceAway {
			return contract.Errorf(
				contract.Invalid,
				"%s is seeded by a command that runs in %s, which runs on a remote in this workspace",
				name,
				seed.Service,
			)
		}
	}

	return nil
}

// checkReads refuses what a service running here would fail to read: an attribute that the remote chosen for its
// target does not give, or that its target gives only through a remote while it runs here.
func checkReads(t template.Template, uses map[string]remoteUse) error {
	for _, name := range slices.Sorted(maps.Keys(t.Services)) {
		if u, away := uses[name]; away && !u.own {
			continue
		}

		reads := envReads(t.Services[name])

		for _, target := range slices.Sorted(maps.Keys(reads)) {
			for _, v := range reads[target] {
				if err := checkRead(t, uses, name, target, v); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func checkRead(t template.Template, uses map[string]remoteUse, consumer, target string, v contract.UsedVar) error {
	if u, away := uses[target]; away {
		_, isResource := t.Resources[target]
		if u.gives(v.Attr, isResource) {
			return nil
		}

		return contract.Errorf(contract.Invalid,
			"the remote of %s gives no %s, which %s reads in %s; add --attr %s.%s=<value>",
			target, v.Attr, consumer, v.Name, target, v.Attr)
	}

	if s, isService := t.Services[target]; isService && !s.GivesLocally(target, v.Attr) {
		return contract.Errorf(
			contract.Invalid,
			"%s runs here and has no %s, which %s reads in %s; run it on a remote instead",
			target,
			v.Attr,
			consumer,
			v.Name,
		)
	}

	return nil
}

// expandPlain reads the secrets and variables in a remote's URL or attribute.
func (c *Core) expandPlain(ctx context.Context, raw string) (string, error) {
	out, _, err := env.Plain(raw, func(path string) (string, error) { return c.resolveSecret(ctx, path) })

	return out, err
}

// shownURL is the URL of a remote as output shows it: its variables read, its secrets hidden.
func shownURL(raw string) string {
	read, err := ref.Expand(raw, func(r ref.Ref) (string, error) {
		if v, ok := os.LookupEnv(r.Name); ok && r.Kind == ref.Env {
			return v, nil
		}

		return r.Raw, nil
	})
	if err != nil {
		return remote.Hide(raw)
	}

	return remote.Hide(read)
}

// hideAttrs are the attributes of a remote as output shows them: their variables read, their secrets hidden.
func hideAttrs(attrs map[string]string) map[string]string {
	if len(attrs) == 0 {
		return nil
	}

	out := make(map[string]string, len(attrs))
	for name, value := range attrs {
		out[name] = shownURL(value)
	}

	return out
}

// reachEntry is what a ready check of a remote said, and of which remote.
type reachEntry struct {
	at    time.Time
	check string
	err   error
}

// remoteUnit is remote u of unit in row as output shows it. With a ready check it asks, unless an answer under
// remoteFresh old holds and fresh is not set.
func (c *Core) remoteUnit(
	ctx context.Context,
	row db.Workspace,
	unit string,
	u remoteUse,
	fresh bool,
) contract.RemoteUnit {
	if v, ok := partView(u); ok {
		return v
	}

	out := contract.RemoteUnit{
		Name: u.name, URL: shownURL(u.url), Status: contract.UnitRemote, Attrs: hideAttrs(u.attrs), Pick: u.picked,
	}
	if u.label != "" {
		out.Source = u.label
	}

	if u.ready == "" {
		return out
	}

	out.Status = contract.UnitReachable

	if err := c.reachable(ctx, row, unit, u, fresh); err != nil {
		out.Status, out.Problem = contract.UnitUnreachable, err.Error()
	}

	return out
}

// noProbeKey marks a context in which every remote counts as one that answers, for a caller that asks what a start
// reads and not whether it would work now.
type noProbeKey struct{}

// reachable asks the ready check of remote u, or repeats the answer it gave not long ago.
func (c *Core) reachable(ctx context.Context, row db.Workspace, unit string, u remoteUse, fresh bool) error {
	if ctx.Value(noProbeKey{}) != nil {
		return nil
	}

	key, check := row.ID+"/"+unit, u.name+"\x00"+u.url+"\x00"+u.ready

	if v, ok := c.reach.Load(key); ok && !fresh {
		if e, isEntry := v.(reachEntry); isEntry && e.check == check && time.Since(e.at) < remoteFresh {
			return e.err
		}
	}

	err := c.probeRemote(ctx, row, u, 0)
	c.reach.Store(key, reachEntry{at: time.Now(), check: check, err: err})

	return err
}

// probeRemote asks the ready check of remote u until it holds or wait has gone; without a wait it asks once. The
// error never holds a secret of the remote's URL.
func (c *Core) probeRemote(ctx context.Context, row db.Workspace, u remoteUse, wait time.Duration) error {
	resolved, err := c.expandPlain(ctx, u.url)
	if err != nil {
		return err
	}

	check := ready.Check{URL: resolved, Ready: u.ready, Dir: row.TemplateDir, Timeout: wait}

	if wait > 0 {
		_, err = ready.Wait(ctx, check)
	} else {
		probeCtx, cancel := context.WithTimeout(ctx, remoteProbe)
		defer cancel()

		err = ready.Probe(probeCtx, check)
	}

	if err == nil {
		return nil
	}

	return contract.Errorf(contract.Unavailable, "%s", strings.ReplaceAll(err.Error(), resolved, shownURL(u.url)))
}

// remoteStates reads every remote of l at once, a remote that is down not holding up the others.
func (c *Core) remoteStates(
	ctx context.Context,
	row db.Workspace,
	uses map[string]remoteUse,
	fresh bool,
) map[string]contract.RemoteUnit {
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = make(map[string]contract.RemoteUnit, len(uses))
	)

	for unit, u := range uses {
		wg.Go(func() {
			state := c.remoteUnit(ctx, row, unit, u, fresh)

			mu.Lock()
			out[unit] = state
			mu.Unlock()
		})
	}

	wg.Wait()

	return out
}

// waitRemotes waits until the remotes among deps answer their ready check, and returns the first that does not,
// with why. A remote waited for once is not waited for again in the same run.
func (c *Core) waitRemotes(ctx context.Context, ru *run, deps []string) (string, error) {
	for _, dep := range deps {
		u, away := ru.l.remotes[dep]
		if away {
			if err := linkedReady(u); err != nil {
				return dep, err
			}
		}

		if !away || u.ready == "" || u.link != nil {
			continue
		}

		if ru.remoteErr == nil {
			ru.remoteErr = map[string]error{}
		}

		err, seen := ru.remoteErr[dep]
		if !seen {
			err = c.probeRemote(ctx, ru.l.row, u, c.remoteWait)
			ru.remoteErr[dep] = err
		}

		if err != nil {
			return dep, err
		}
	}

	return "", nil
}

// refuseAway refuses an operation on service svc that needs it to run here, when it runs elsewhere.
func (l *loaded) refuseAway(svc string) error {
	if l.away(svc) {
		return contract.Errorf(
			contract.Invalid,
			"%s runs on a remote in workspace %s, not on this machine",
			svc,
			l.row.Name,
		)
	}

	return nil
}

// remoteViews are the services and resources of t that run elsewhere in row's workspace, and its remotes that have no
// local counterpart, as a view shows them, sorted by name.
func (c *Core) remoteViews(
	ctx context.Context,
	row db.Workspace,
	t template.Template,
	uses map[string]remoteUse,
) ([]contract.ServiceState, []contract.ResourceState, []contract.RemoteUnit) {
	states := c.remoteStates(ctx, row, uses, false)

	var (
		services  []contract.ServiceState
		resources []contract.ResourceState
		top       []contract.RemoteUnit
	)

	for _, name := range slices.Sorted(maps.Keys(uses)) {
		state := states[name]

		switch s, isService := t.Services[name]; {
		case uses[name].own:
			state.Name = name
			top = append(top, state)
		case isService:
			services = append(services, contract.ServiceState{
				Name: name, Image: s.Image, Status: state.Status, Remote: &state,
			})
		default:
			r := t.Resources[name]
			resources = append(resources, contract.ResourceState{
				Name: name, Kind: r.Kind, Version: r.Version, Status: state.Status, Remote: &state,
			})
		}
	}

	return services, resources, top
}

// isAway reports whether name runs elsewhere according to uses: a service or resource with a remote.
func isAway(uses map[string]remoteUse, name string) bool {
	u, ok := uses[name]

	return ok && !u.own
}

// sortedByName sorts items by the name key gives, which keeps the order a view had before remotes joined it.
func sortedByName[T any](items []T, key func(T) string) []T {
	slices.SortStableFunc(items, func(a, b T) int { return strings.Compare(key(a), key(b)) })

	return items
}
