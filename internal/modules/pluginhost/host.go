package pluginhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/samber/do/v2"
	"github.com/samber/lo"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/release"
	"github.com/sanlilab/localspace/sdk"
)

// host keeps the plugins of this lo: those found at boot and those installed since. It provides what a plugin
// installed later declares as soon as it lands, so a running `lo ui serve` uses it without a restart. It is the
// injector's [contract.Plugins].
type host struct {
	dir      string
	env      []string
	releases string
	injector do.Injector
	// builtins are the services the built-in modules provide, which no plugin may provide.
	builtins map[string]bool
	// commands are the commands lo had when the plugins registered, with `lo plugin`, which no plugin may add.
	commands map[string]bool

	mu      sync.Mutex
	plugins []*process
}

// List implements [contract.Plugins]: the plugins in the directory now, providing what one installed by another lo
// process, such as `lo plugin install` beside `lo ui serve`, declares. The list is where the problem of a plugin
// shows, so it starts again the ones that were broken, in case what broke them is fixed.
func (h *host) List(ctx context.Context) ([]contract.Plugin, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if err := h.sync(true); err != nil {
		return nil, err
	}

	users, err := h.users(ctx)
	if err != nil {
		return nil, err
	}

	out := lo.Map(h.plugins, func(p *process, _ int) contract.Plugin { return infoOf(p, users) })

	return out, nil
}

// users maps each provider to what uses it, as the core records it; a lo without the core, as in a test, has no
// workspaces.
func (h *host) users(ctx context.Context) (map[string][]string, error) {
	u, err := do.InvokeNamed[contract.ProviderUsers](h.injector, contract.UsersService)
	if errors.Is(err, do.ErrServiceNotFound) {
		return map[string][]string{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read what uses the plugins: %w", err)
	}

	return u.ProviderUsers(ctx) //nolint:wrapcheck // the core's errors name what failed
}

// sync reads the plugins directory again and settles the plugins that are new or changed since; retry also starts
// again the ones that were broken.
func (h *host) sync(retry bool) error {
	found, err := discover(h.dir, h.env, retry)
	if err != nil {
		return err
	}

	for i, f := range found {
		if old := h.byName(f.name); old != nil && old.desc.same(f.desc) {
			found[i] = old
		}
	}

	for _, old := range h.plugins {
		if !slices.Contains(found, old) {
			h.unbind(old)
		}
	}

	h.plugins = found
	h.settle()

	return nil
}

func (h *host) byName(name string) *process {
	for _, p := range h.plugins {
		if p.name == name {
			return p
		}
	}

	return nil
}

// settle decides, for each plugin that lo does not use yet, whether it can, and provides what the ones it can use
// declare. A plugin that is broken, or that conflicts with lo or with another installed plugin, is left out with
// its problem. Two plugins that claim the same thing are both left out, rather than one silently winning; a plugin
// that lo uses already keeps what it provides when another one claims it later.
func (h *host) settle() {
	for _, p := range h.plugins {
		if p.used {
			continue
		}

		if p.problem = p.desc.Broken; p.problem == "" {
			p.problem = h.conflict(p.name, p.desc)
		}

		if p.problem != "" {
			continue
		}

		for _, pr := range p.desc.Provides {
			binder(pr.Point)(h.injector, p, pr)
		}

		p.used = true
	}
}

// unbind withdraws p's providers, if it provides them, and stops its process, so a command that needs one says it
// is not installed.
func (h *host) unbind(p *process) {
	if p.used {
		for _, pr := range p.desc.Provides {
			_ = do.ShutdownNamed(h.injector, pr.service())
		}

		p.used = false
	}

	_ = p.Shutdown(context.Background())
}

// binder returns what provides pr of plugin p as the service that the core invokes, replacing an earlier binding of
// that service; nil when this lo has no extension point called point.
func binder(point string) func(i do.Injector, p *process, pr provided) {
	switch point {
	case sdk.PointEngine:
		return func(i do.Injector, p *process, pr provided) {
			do.OverrideNamedValue[contract.Engine](i, pr.service(), &remoteEngine{p: p, name: pr.Name})
		}
	case sdk.PointResource:
		return func(i do.Injector, p *process, pr provided) {
			do.OverrideNamedValue[contract.Resource](i, pr.service(), &remoteResource{p: p, name: pr.Name})
		}
	case sdk.PointSecret:
		return func(i do.Injector, p *process, pr provided) {
			do.OverrideNamedValue[contract.Secret](i, pr.service(), &remoteSecret{p: p, name: pr.Name})
		}
	case sdk.PointProxy:
		return func(i do.Injector, p *process, pr provided) {
			do.OverrideNamedValue[contract.Proxy](i, pr.service(), &remoteProxy{p: p, name: pr.Name})
		}
	case sdk.PointTool:
		return func(i do.Injector, p *process, pr provided) {
			for _, t := range p.desc.Tools {
				if t.Name == pr.Name {
					do.OverrideNamedValue[contract.Tool](i, pr.service(), &remoteTool{p: p, spec: contract.ToolSpec(t)})
				}
			}
		}
	default:
		return nil
	}
}

// Install implements [contract.Plugins]: an official plugin by name from the GitHub release of lo's version, or a
// binary from a URL or a file.
func (h *host) Install(ctx context.Context, req contract.PluginInstall) (contract.Plugin, error) {
	var (
		name, sum string
		body      io.ReadCloser
		err       error
	)

	src := req.Source

	switch {
	case src == "":
		return contract.Plugin{}, contract.Errorf(contract.Invalid, "name a plugin, a URL or a file to install")
	case strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://"):
		u, parseErr := url.Parse(src)
		if parseErr != nil {
			return contract.Plugin{}, contract.Errorf(contract.Invalid, "read URL %s: %w", src, parseErr)
		}

		name, sum = nameOf(path.Base(u.Path), req.Name), req.SHA256
		body, err = release.Download(ctx, src, nil)
	case strings.ContainsRune(src, filepath.Separator):
		name, sum = nameOf(filepath.Base(src), req.Name), req.SHA256
		body, err = os.Open(src)
	default:
		name = src
		body, sum, err = h.fromRelease(ctx, name, req.Release)
	}

	if err != nil {
		return contract.Plugin{}, err
	}

	defer func() { _ = body.Close() }()

	if !pluginName.MatchString(name) {
		return contract.Plugin{}, contract.Errorf(contract.Invalid,
			"cannot tell the plugin's name from %s; give it with --name, such as --name pm2", src)
	}

	return h.put(ctx, name, body, sum)
}

// put writes the binary into the plugins directory as lo-plugin-<name> once it checks out: its sha256 matches sum
// (when given), it answers localspace's handshake, and nothing keeps lo from using it, as [host.conflict] tells.
// The binary replaces an earlier one by rename, so a running copy of the old one, such as the pm2 plugin's shim,
// keeps its file. Then its providers are provided.
func (h *host) put(ctx context.Context, name string, body io.Reader, sum string) (contract.Plugin, error) {
	if err := os.MkdirAll(h.dir, dirMode); err != nil {
		return contract.Plugin{}, fmt.Errorf("create %s: %w", h.dir, err)
	}

	tmp, err := os.CreateTemp(h.dir, ".installing-"+name+"-*")
	if err != nil {
		return contract.Plugin{}, fmt.Errorf("write the plugin: %w", err)
	}

	defer func() { _ = os.Remove(tmp.Name()) }()

	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, hash), body)

	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return contract.Plugin{}, fmt.Errorf("write the plugin: %w", err)
	}

	if got := hex.EncodeToString(hash.Sum(nil)); sum != "" && !strings.EqualFold(got, sum) {
		return contract.Plugin{}, contract.Errorf(contract.Conflict,
			"the plugin %s has sha256 %s, not %s; nothing was installed", name, got, sum)
	}

	if err = os.Chmod(tmp.Name(), binaryMode); err != nil {
		return contract.Plugin{}, fmt.Errorf("make the plugin executable: %w", err)
	}

	p := &process{path: tmp.Name(), name: name, env: h.env}

	d, err := p.describe()
	if err != nil {
		return contract.Plugin{}, contract.Errorf(contract.Invalid, "%s is no localspace plugin of this version: %w",
			name, err)
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if conflict := h.conflict(name, d); conflict != "" {
		return contract.Plugin{}, contract.Errorf(contract.Conflict, "plugin %s %s; nothing was installed", name,
			conflict)
	}

	final := filepath.Join(h.dir, filePrefix+name)
	if err = os.Rename(tmp.Name(), final); err != nil {
		return contract.Plugin{}, fmt.Errorf("install the plugin: %w", err)
	}

	if info, statErr := os.Stat(final); statErr == nil {
		d.ModTime, d.Size = info.ModTime(), info.Size()
	}

	if old := h.byName(name); old != nil {
		h.unbind(old)
		h.plugins = slices.DeleteFunc(h.plugins, func(q *process) bool { return q == old })
	}

	p.path, p.desc = final, d
	h.plugins = append(h.plugins, p)
	h.settle()

	users, err := h.users(ctx)
	if err != nil {
		return contract.Plugin{}, err
	}

	return infoOf(p, users), nil
}

// conflict says what keeps lo from using a plugin called name that declares d: a provider that lo has built in,
// that another installed plugin provides too, or of an extension point that this lo does not have, or a command
// that lo or another installed plugin has. It is empty when nothing does. Another plugin counts whether lo uses it
// or not, so two that claim the same thing both conflict.
func (h *host) conflict(name string, d description) string {
	for _, pr := range d.Provides {
		service := pr.service()

		switch {
		case binder(pr.Point) == nil:
			return fmt.Sprintf("provides %s, which is no extension point of this lo", service)
		case h.builtins[service]:
			return fmt.Sprintf("provides %s, which lo has built in", service)
		}

		for _, other := range h.plugins {
			if other.name != name && slices.Contains(other.desc.Provides, pr) {
				return fmt.Sprintf("provides %s, which the installed plugin %s provides too", service, other.name)
			}
		}
	}

	taken, own := h.commandsOfLo(name), map[string]bool{}

	for _, c := range d.Commands {
		use := commandName(c.Use)

		if own[use] {
			return fmt.Sprintf("adds the command %q twice", use)
		}

		own[use] = true

		for _, other := range h.plugins {
			if other.name != name && other.addsCommand(use) {
				return fmt.Sprintf("adds the command %q, which the installed plugin %s adds too", use, other.name)
			}
		}

		if taken[use] {
			return fmt.Sprintf("adds the command %q, which lo already has", use)
		}
	}

	return ""
}

// commandsOfLo is every command name and alias that lo has apart from what the plugin called name added to it.
func (h *host) commandsOfLo(name string) map[string]bool {
	taken := map[string]bool{}

	// Once lo has started, the kernel knows every command it has: lo's own, with those of modules registered after
	// this one, and those that the plugins added when lo started.
	if names, err := do.InvokeNamed[kernel.Commands](h.injector, kernel.CommandsService); err == nil {
		for _, n := range names {
			taken[n] = true
		}
	}

	// Among those, the ones that the plugin itself added are free: a new copy of it replaces them.
	if p := h.byName(name); p != nil {
		for _, c := range p.desc.Commands {
			delete(taken, commandName(c.Use))
		}
	}

	maps.Copy(taken, h.commands)

	return taken
}

// commandName is the name a command's use line gives it, as cobra reads it.
func commandName(use string) string {
	name, _, _ := strings.Cut(use, " ")

	return name
}

// Remove implements [contract.Plugins]: the binary is deleted and its providers are withdrawn. A plugin something
// still runs on, or whose resources something still has, is refused: a workspace keeps the engine it was created
// with, so it would be left unable to start or stop. Any file that the list shows is removed by the name the list
// gives it, whether lo uses it or not.
func (h *host) Remove(ctx context.Context, name string) (contract.Plugin, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	// A plugin another lo process installed is known once the directory is read again.
	if err := h.sync(false); err != nil {
		return contract.Plugin{}, err
	}

	p := h.byName(name)
	if p == nil {
		return contract.Plugin{}, contract.Errorf(contract.NotFound, "no plugin %s in %s", name, h.dir)
	}

	users, err := h.users(ctx)
	if err != nil {
		return contract.Plugin{}, err
	}

	if info := infoOf(p, users); len(info.UsedBy) > 0 {
		return contract.Plugin{}, contract.Errorf(contract.Conflict,
			"plugin %s is in use by %s; remove those first (lo rm, lo shared rm)", name,
			strings.Join(info.UsedBy, ", "))
	}

	if err = os.Remove(p.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return contract.Plugin{}, fmt.Errorf("remove %s: %w", p.path, err)
	}

	info := infoOf(p, nil)

	h.unbind(p)
	h.plugins = slices.DeleteFunc(h.plugins, func(q *process) bool { return q == p })
	// A plugin that only conflicted with this one is used from now on.
	h.settle()

	return info, nil
}

func (h *host) doctorCheck(ctx context.Context, _ do.Injector) error {
	plugins, err := h.List(ctx)
	if err != nil {
		return err
	}

	var unused []string

	for _, p := range plugins {
		if p.Problem != "" {
			unused = append(unused, fmt.Sprintf("%s (%s)", p.Name, p.Problem))
		}
	}

	if len(unused) == 0 {
		return nil
	}

	return fmt.Errorf("lo does not use %s; lo plugin rm removes one", strings.Join(unused, ", "))
}

// infoOf is what the dashboard and `lo plugin ls` show of p, with what uses its providers. Nothing uses those of a
// plugin that lo does not use: they come from elsewhere, or from nowhere.
func infoOf(p *process, users map[string][]string) contract.Plugin {
	info := contract.Plugin{
		Name: p.name, Path: p.path, Provides: []string{}, Commands: []string{}, Protocol: sdk.ProtocolVersion,
		UsedBy: []string{}, Problem: p.problem,
	}

	for _, pr := range p.desc.Provides {
		service := pr.service()
		info.Provides = append(info.Provides, service)

		if !p.used {
			continue
		}

		for _, u := range users[service] {
			if !slices.Contains(info.UsedBy, u) {
				info.UsedBy = append(info.UsedBy, u)
			}
		}
	}

	for _, c := range p.desc.Commands {
		info.Commands = append(info.Commands, c.Use)
	}

	return info
}

// pluginCommand is `lo plugin ls`, `lo plugin install` and `lo plugin rm`.
func (h *host) pluginCommand() *cobra.Command {
	parent := &cobra.Command{
		Use:   "plugin",
		Short: "List, install and remove plugins (experimental)",
		Long: "List, install and remove plugins. Plugins are experimental. The plugin protocol and the SDK can change " +
			"between releases. A plugin that works with this lo can stop working with the next release.",
	}

	ls := &cobra.Command{
		Use:   "ls",
		Short: "List installed plugins, the providers that each supplies and the commands that it adds",
		Args:  cobra.NoArgs,
		RunE: kernel.Handle(
			func(cmd *cobra.Command, _ []string) ([]contract.Plugin, error) { return h.List(cmd.Context()) },
			func(w io.Writer, infos []contract.Plugin) error {
				for _, info := range infos {
					if err := printPlugin(w, "", info); err != nil {
						return err
					}
				}

				return nil
			},
		),
	}

	var req contract.PluginInstall

	install := &cobra.Command{
		Use:   "install <name|url|file>",
		Short: "Install a plugin, an official one by name from the release of this lo, or a binary from a URL or a file",
		Long: "Install a plugin into the plugins directory and replace a plugin of the same name.\n\n" +
			"With a name such as `pm2`, lo downloads the plugin for this machine from the GitHub release of this version\n" +
			"of lo. It checks the download against `checksums.txt` of the release. If `GITHUB_TOKEN` or `GH_TOKEN` is set,\n" +
			"lo sends it. With a URL, or with a file path that has a slash, such as `./lo-plugin-pm2`, lo installs that\n" +
			"binary. If you give `--sha256`, lo checks the binary against it.",
		Args: cobra.ExactArgs(1),
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.Plugin, error) {
				req.Source = args[0]

				return h.Install(cmd.Context(), req)
			},
			func(w io.Writer, info contract.Plugin) error { return printPlugin(w, "installed ", info) },
		),
	}
	install.Flags().StringVar(&req.Name, "name", "",
		"the name of the plugin, if the URL or the file is not named lo-plugin-<name>[_<os>_<arch>]")
	install.Flags().StringVar(&req.SHA256, "sha256", "", "the sha256 that the binary of the URL or the file must have")
	install.Flags().StringVar(&req.Release, "release", "",
		"the release to install a named plugin from, such as v0.5.0 (default: the version of this lo)")

	rm := &cobra.Command{
		Use:   "rm <name>",
		Short: "Remove an installed plugin",
		Args:  cobra.ExactArgs(1),
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (contract.Plugin, error) {
				return h.Remove(cmd.Context(), args[0])
			},
			func(w io.Writer, p contract.Plugin) error {
				_, err := fmt.Fprintf(w, "removed %s\n", p.Path)

				return err
			},
		),
	}

	parent.AddCommand(ls, install, rm)

	return parent
}

func printPlugin(w io.Writer, prefix string, info contract.Plugin) error {
	_, err := fmt.Fprintf(w, "%s%s\n  provides: %s\n  commands: %s\n", prefix, info.Path,
		strings.Join(info.Provides, ", "), strings.Join(info.Commands, ", "))
	if err == nil && len(info.UsedBy) > 0 {
		_, err = fmt.Fprintf(w, "  used by: %s\n", strings.Join(info.UsedBy, ", "))
	}

	if err == nil && info.Problem != "" {
		_, err = fmt.Fprintf(w, "  not used: %s\n", info.Problem)
	}

	return err
}
