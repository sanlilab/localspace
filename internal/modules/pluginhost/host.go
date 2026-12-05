package pluginhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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

	mu      sync.Mutex
	plugins []*process
}

// List implements [contract.Plugins]: the plugins in the directory now, providing what one installed by another lo
// process, such as `lo plugin install` beside `lo ui serve`, declares.
func (h *host) List(ctx context.Context) ([]contract.Plugin, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if err := h.sync(); err != nil {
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

// sync reads the plugins directory again and provides what a plugin that is new or changed since declares, unless
// it collides with something; a plugin that collides is listed, and refused when lo next starts.
func (h *host) sync() error {
	found, err := discover(h.dir, h.env)
	if err != nil {
		return err
	}

	for i, f := range found {
		old := h.byName(f.name)
		if old != nil && old.desc.ModTime.Equal(f.desc.ModTime) && old.desc.Size == f.desc.Size {
			found[i] = old

			continue
		}

		if h.collides(f.name, f.desc) == nil {
			h.activate(f, old)
		}
	}

	for _, gone := range h.plugins {
		if !slices.ContainsFunc(found, func(p *process) bool { return p.name == gone.name }) {
			h.unbind(gone)
		}
	}

	h.plugins = found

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

// activate provides p's providers in place of what old, an earlier copy of the plugin, provided.
func (h *host) activate(p, old *process) {
	if old != nil {
		h.unbind(old)
	}

	for _, pr := range p.desc.Provides {
		_ = bind(h.injector, p, pr)
	}
}

// unbind withdraws p's providers, if it provides them, and stops its process, so a command that needs one says it
// is not installed.
func (h *host) unbind(p *process) {
	if p.bound {
		for _, pr := range p.desc.Provides {
			_ = do.ShutdownNamed(h.injector, pr.service())
		}

		p.bound = false
	}

	_ = p.Shutdown(context.Background())
}

// bind provides pr of plugin p, replacing an earlier binding of the same service.
func bind(i do.Injector, p *process, pr provided) error {
	p.bound = true
	service := pr.service()

	switch pr.Point {
	case sdk.PointEngine:
		do.OverrideNamedValue[contract.Engine](i, service, &remoteEngine{p: p, name: pr.Name})
	case sdk.PointResource:
		do.OverrideNamedValue[contract.Resource](i, service, &remoteResource{p: p, name: pr.Name})
	case sdk.PointSecret:
		do.OverrideNamedValue[contract.Secret](i, service, &remoteSecret{p: p, name: pr.Name})
	case sdk.PointProxy:
		do.OverrideNamedValue[contract.Proxy](i, service, &remoteProxy{p: p, name: pr.Name})
	case sdk.PointTool:
		for _, t := range p.desc.Tools {
			if t.Name == pr.Name {
				do.OverrideNamedValue[contract.Tool](i, service, &remoteTool{p: p, spec: contract.ToolSpec(t)})
			}
		}
	default:
		return fmt.Errorf("plugin %s provides %s, which is no extension point", p.path, service)
	}

	return nil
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
// (when given), it answers localspace's handshake, and nothing else provides what it provides or has its commands.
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

	if err = h.collides(name, d); err != nil {
		return contract.Plugin{}, err
	}

	final := filepath.Join(h.dir, filePrefix+name)
	if err = os.Rename(tmp.Name(), final); err != nil {
		return contract.Plugin{}, fmt.Errorf("install the plugin: %w", err)
	}

	if info, statErr := os.Stat(final); statErr == nil {
		d.ModTime, d.Size = info.ModTime(), info.Size()
	}

	p.path, p.desc = final, d
	old := h.byName(name)
	h.activate(p, old)

	h.plugins = append(slices.DeleteFunc(h.plugins, func(q *process) bool { return q == old }), p)

	users, err := h.users(ctx)
	if err != nil {
		return contract.Plugin{}, err
	}

	return infoOf(p, users), nil
}

// collides refuses a plugin that provides what a built-in or another installed plugin provides, or that adds a
// command lo already has: lo would not start with both, so not even to remove the plugin.
func (h *host) collides(name string, d description) error {
	for _, pr := range d.Provides {
		service := pr.service()
		if h.builtins[service] {
			return contract.Errorf(
				contract.Conflict,
				"plugin %s provides %s, which lo has built in; nothing was installed",
				name,
				service,
			)
		}

		for _, other := range h.plugins {
			if other.name != name && slices.Contains(other.desc.Provides, pr) {
				return contract.Errorf(contract.Conflict,
					"plugin %s provides %s, which the installed %s provides too; nothing was installed", name, service,
					other.path)
			}
		}
	}

	taken := h.commandsBesides(name)

	for _, c := range d.Commands {
		if use := commandName(c.Use); taken[use] {
			return contract.Errorf(contract.Conflict,
				"plugin %s adds the command %q, which lo already has; nothing was installed", name, use)
		}
	}

	return nil
}

// commandsBesides is every command name and alias of lo and of the installed plugins, but those of the plugin name,
// which the new one replaces.
func (h *host) commandsBesides(name string) map[string]bool {
	taken := map[string]bool{}

	if names, err := do.InvokeNamed[kernel.Commands](h.injector, kernel.CommandsService); err == nil {
		for _, n := range names {
			taken[n] = true
		}
	}

	for _, p := range h.plugins {
		for _, c := range p.desc.Commands {
			taken[commandName(c.Use)] = true
		}
	}

	if p := h.byName(name); p != nil {
		for _, c := range p.desc.Commands {
			delete(taken, commandName(c.Use))
		}
	}

	return taken
}

// commandName is the name a command's use line gives it, as cobra reads it.
func commandName(use string) string {
	name, _, _ := strings.Cut(use, " ")

	return name
}

// Remove implements [contract.Plugins]: the binary is deleted and its providers are withdrawn. A plugin something
// still runs on, or whose resources something still has, is refused: a workspace keeps the engine it was created
// with, so it would be left unable to start or stop.
func (h *host) Remove(ctx context.Context, name string) (contract.Plugin, error) {
	if !pluginName.MatchString(name) {
		return contract.Plugin{}, contract.Errorf(contract.Invalid, "%q is no plugin name", name)
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	// A plugin another lo process installed is known once the directory is read again.
	if err := h.sync(); err != nil {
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

	h.unbind(p)
	h.plugins = slices.DeleteFunc(h.plugins, func(q *process) bool { return q == p })

	return infoOf(p, nil), nil
}

// infoOf is what the dashboard and `lo plugin ls` show of p, with what uses its providers.
func infoOf(p *process, users map[string][]string) contract.Plugin {
	info := contract.Plugin{
		Name: p.name, Path: p.path, Provides: []string{}, Commands: []string{}, Protocol: sdk.ProtocolVersion,
		UsedBy: []string{},
	}

	for _, pr := range p.desc.Provides {
		service := pr.service()
		info.Provides = append(info.Provides, service)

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
	parent := &cobra.Command{Use: "plugin", Short: "List, install and remove plugins"}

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

	return err
}
