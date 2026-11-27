package pluginhost

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
	"golang.org/x/mod/semver"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

const (
	// DefaultReleases is the GitHub API of the repository whose releases carry the official plugins.
	DefaultReleases = "https://api.github.com/repos/sanlilab/localspace"
	// checksumsFile is the release asset with every asset's sha256, as `shasum -a 256` prints them.
	checksumsFile   = "checksums.txt"
	downloadTimeout = 5 * time.Minute
	dirMode         = 0o700
	binaryMode      = 0o755
)

var (
	pluginName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	// describeSuffix marks a version git describe made for a commit after a tag: a development build.
	describeSuffix = regexp.MustCompile(`-\d+-g[0-9a-f]+(-dirty)?$|-dirty$`)
)

// AssetName is the release asset of plugin name built for goos/goarch.
func AssetName(name, goos, goarch string) string {
	return filePrefix + name + "_" + goos + "_" + goarch
}

// installer puts plugins into dir, refusing one whose providers collide with a built-in's or another plugin's.
type installer struct {
	dir      string
	env      []string
	releases string
	builtins map[string]bool
	plugins  []*process
}

type installFlags struct {
	name    string
	sha256  string
	release string
}

func (in *installer) commands(i do.Injector) []*cobra.Command {
	var f installFlags

	install := &cobra.Command{
		Use:   "install <name|url|file>",
		Short: "Install a plugin: an official one by name from this lo's release, or a binary from a URL or a file",
		Long: "Install a plugin into the plugins directory, replacing one of the same name.\n\n" +
			"A name (pm2) downloads the plugin built for this machine from the GitHub release of this lo's version and\n" +
			"checks it against the release's checksums.txt; GITHUB_TOKEN or GH_TOKEN is sent when set. A URL or a file\n" +
			"path with a slash (./lo-plugin-pm2) installs that binary, checked against --sha256 when given.",
		Args: cobra.ExactArgs(1),
		RunE: kernel.Handle(
			func(cmd *cobra.Command, args []string) (pluginInfo, error) {
				return in.install(cmd.Context(), i, cmd.Root(), args[0], f)
			},
			func(w io.Writer, info pluginInfo) error {
				_, err := fmt.Fprintf(w, "installed %s\n  provides: %s\n  commands: %s\n", info.Path,
					strings.Join(info.Provides, ", "), strings.Join(info.Commands, ", "))

				return err
			},
		),
	}
	install.Flags().StringVar(&f.name, "name", "",
		"the plugin's name, for a URL or a file not named lo-plugin-<name>[_<os>_<arch>]")
	install.Flags().StringVar(&f.sha256, "sha256", "", "the sha256 a URL's or a file's binary must have")
	install.Flags().StringVar(&f.release, "release", "",
		"the release to install a named plugin from, such as v0.5.0; defaults to this lo's version")

	rm := &cobra.Command{
		Use:   "rm <name>",
		Short: "Remove an installed plugin",
		Args:  cobra.ExactArgs(1),
		RunE: kernel.Handle(
			func(_ *cobra.Command, args []string) (string, error) { return in.remove(args[0]) },
			func(w io.Writer, p string) error {
				_, err := fmt.Fprintf(w, "removed %s\n", p)

				return err
			},
		),
	}

	return []*cobra.Command{install, rm}
}

func (in *installer) install(
	ctx context.Context,
	i do.Injector,
	root *cobra.Command,
	arg string,
	f installFlags,
) (pluginInfo, error) {
	var (
		name, sum string
		body      io.ReadCloser
		err       error
	)

	switch {
	case strings.HasPrefix(arg, "https://") || strings.HasPrefix(arg, "http://"):
		u, parseErr := url.Parse(arg)
		if parseErr != nil {
			return pluginInfo{}, contract.Errorf(contract.Invalid, "read URL %s: %w", arg, parseErr)
		}

		name, sum = nameOf(path.Base(u.Path), f.name), f.sha256
		body, err = download(ctx, arg, nil)
	case strings.ContainsRune(arg, filepath.Separator):
		name, sum = nameOf(filepath.Base(arg), f.name), f.sha256
		body, err = os.Open(arg)
	default:
		name = arg
		body, sum, err = in.fromRelease(ctx, i, name, f.release)
	}

	if err != nil {
		return pluginInfo{}, err
	}

	defer func() { _ = body.Close() }()

	if !pluginName.MatchString(name) {
		return pluginInfo{}, contract.Errorf(contract.Invalid,
			"cannot tell the plugin's name from %s; give it with --name, such as --name pm2", arg)
	}

	return in.put(name, body, sum, root)
}

// nameOf is the plugin name of a file called lo-plugin-<name>[_<os>_<arch>], unless the user gave one.
func nameOf(base, given string) string {
	if given != "" {
		return given
	}

	name, ok := strings.CutPrefix(base, filePrefix)
	if !ok {
		return ""
	}

	name, _, _ = strings.Cut(name, "_")

	return name
}

// put writes the binary into the plugins directory as lo-plugin-<name> once it checks out: its sha256 matches sum
// (when given), it answers localspace's handshake, and nothing else provides what it provides. The binary replaces
// an earlier one by rename, so a running copy of the old one, such as the pm2 plugin's shim, keeps its file.
func (in *installer) put(name string, body io.Reader, sum string, root *cobra.Command) (pluginInfo, error) {
	if err := os.MkdirAll(in.dir, dirMode); err != nil {
		return pluginInfo{}, fmt.Errorf("create %s: %w", in.dir, err)
	}

	tmp, err := os.CreateTemp(in.dir, ".installing-"+name+"-*")
	if err != nil {
		return pluginInfo{}, fmt.Errorf("write the plugin: %w", err)
	}

	defer func() { _ = os.Remove(tmp.Name()) }()

	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, h), body)

	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return pluginInfo{}, fmt.Errorf("write the plugin: %w", err)
	}

	if got := hex.EncodeToString(h.Sum(nil)); sum != "" && !strings.EqualFold(got, sum) {
		return pluginInfo{}, contract.Errorf(contract.Conflict,
			"the plugin %s has sha256 %s, not %s; nothing was installed", name, got, sum)
	}

	if err = os.Chmod(tmp.Name(), binaryMode); err != nil {
		return pluginInfo{}, fmt.Errorf("make the plugin executable: %w", err)
	}

	p := &process{path: tmp.Name(), name: name, env: in.env}

	d, err := p.describe()
	if err != nil {
		return pluginInfo{}, contract.Errorf(
			contract.Invalid,
			"%s is no localspace plugin of this version: %w",
			name,
			err,
		)
	}

	if err = in.collides(name, d, root); err != nil {
		return pluginInfo{}, err
	}

	final := filepath.Join(in.dir, filePrefix+name)
	if err = os.Rename(tmp.Name(), final); err != nil {
		return pluginInfo{}, fmt.Errorf("install the plugin: %w", err)
	}

	p.path, p.desc = final, d

	return infoOf(p), nil
}

// collides refuses a plugin that provides what a built-in or another installed plugin provides, or that adds a
// command lo already has: lo would not start with both, so not even to remove the plugin.
func (in *installer) collides(name string, d description, root *cobra.Command) error {
	for _, pr := range d.Provides {
		service := pr.Point + "." + pr.Name
		if in.builtins[service] {
			return contract.Errorf(
				contract.Conflict,
				"plugin %s provides %s, which lo has built in; nothing was installed",
				name,
				service,
			)
		}

		for _, other := range in.plugins {
			if other.name != name && slices.Contains(other.desc.Provides, pr) {
				return contract.Errorf(contract.Conflict,
					"plugin %s provides %s, which the installed %s provides too; nothing was installed", name, service,
					other.path)
			}
		}
	}

	taken := in.commandsBesides(name, root)

	for _, c := range d.Commands {
		if use := commandName(c.Use); taken[use] {
			return contract.Errorf(contract.Conflict,
				"plugin %s adds the command %q, which lo already has; nothing was installed", name, use)
		}
	}

	return nil
}

// commandsBesides is every command name and alias of lo but those of the installed plugin name, which the new one
// replaces.
func (in *installer) commandsBesides(name string, root *cobra.Command) map[string]bool {
	taken := map[string]bool{}

	for _, c := range root.Commands() {
		for _, n := range append([]string{c.Name()}, c.Aliases...) {
			taken[n] = true
		}
	}

	for _, p := range in.plugins {
		if p.name == name {
			for _, c := range p.desc.Commands {
				delete(taken, commandName(c.Use))
			}
		}
	}

	return taken
}

// commandName is the name a command's use line gives it, as cobra reads it.
func commandName(use string) string {
	name, _, _ := strings.Cut(use, " ")

	return name
}

func (in *installer) remove(name string) (string, error) {
	if !pluginName.MatchString(name) {
		return "", contract.Errorf(contract.Invalid, "%q is no plugin name", name)
	}

	p := filepath.Join(in.dir, filePrefix+name)
	if err := os.Remove(p); errors.Is(err, os.ErrNotExist) {
		return "", contract.Errorf(contract.NotFound, "no plugin %s in %s", name, in.dir)
	} else if err != nil {
		return "", fmt.Errorf("remove %s: %w", p, err)
	}

	return p, nil
}

// releaseAsset is an asset of a GitHub release; URL is its API URL, which serves the file to a token for a private
// repository too.
type releaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// fromRelease downloads plugin name built for this machine from the release of this lo's version, or of release,
// and returns it with its sha256 from the release's checksums.
func (in *installer) fromRelease(
	ctx context.Context,
	i do.Injector,
	name, release string,
) (io.ReadCloser, string, error) {
	if release == "" {
		v, err := do.InvokeNamed[kernel.VersionInfo](i, kernel.VersionService)
		if err != nil {
			return nil, "", fmt.Errorf("read the version of lo: %w", err)
		}

		release = v.Version
	}

	if !semver.IsValid(release) || describeSuffix.MatchString(release) {
		return nil, "", contract.Errorf(contract.Invalid,
			"lo %q is a development build, which has no release to install %s from; give one with --release, or "+
				"install a binary you built: go build -o lo-plugin-%s ./cmd/lo-plugin-%s && lo plugin install ./lo-plugin-%s",
			release, name, name, name, name)
	}

	headers := githubHeaders()

	resp, err := download(ctx, in.releases+"/releases/tags/"+url.PathEscape(release), headers)
	if err != nil {
		if _, hasToken := headers["Authorization"]; !hasToken && isNotFound(err) {
			return nil, "", contract.Errorf(contract.NotFound,
				"no release %s; if the repository is private, set GITHUB_TOKEN or GH_TOKEN", release)
		}

		return nil, "", err
	}

	var rel struct {
		Assets []releaseAsset `json:"assets"`
	}

	err = json.NewDecoder(resp).Decode(&rel)
	_ = resp.Close()

	if err != nil {
		return nil, "", fmt.Errorf("read release %s: %w", release, err)
	}

	want := AssetName(name, runtime.GOOS, runtime.GOARCH)
	byName := map[string]string{}

	var available []string

	for _, a := range rel.Assets {
		byName[a.Name] = a.URL
		if n, ok := strings.CutSuffix(a.Name, "_"+runtime.GOOS+"_"+runtime.GOARCH); ok {
			available = append(available, strings.TrimPrefix(n, filePrefix))
		}
	}

	if byName[want] == "" {
		return nil, "", contract.Errorf(contract.NotFound, "release %s has no plugin %s for %s/%s; it has: %s",
			release, name, runtime.GOOS, runtime.GOARCH, strings.Join(available, ", "))
	}

	if byName[checksumsFile] == "" {
		return nil, "", contract.Errorf(contract.NotFound, "release %s has no %s", release, checksumsFile)
	}

	headers["Accept"] = "application/octet-stream"

	sum, err := checksumOf(ctx, byName[checksumsFile], headers, want)
	if err != nil {
		return nil, "", err
	}

	body, err := download(ctx, byName[want], headers)

	return body, sum, err
}

func githubHeaders() map[string]string {
	h := map[string]string{"Accept": "application/vnd.github+json"}

	for _, k := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if t := os.Getenv(k); t != "" {
			h["Authorization"] = "Bearer " + t

			break
		}
	}

	return h
}

// checksumOf reads the sha256 of file from a checksums.txt, whose lines are "<sha256>  <file>".
func checksumOf(ctx context.Context, assetURL string, headers map[string]string, file string) (string, error) {
	body, err := download(ctx, assetURL, headers)
	if err != nil {
		return "", err
	}

	defer func() { _ = body.Close() }()

	s := bufio.NewScanner(body)
	for s.Scan() {
		if fields := strings.Fields(s.Text()); len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == file {
			return fields[0], nil
		}
	}

	if err = s.Err(); err != nil {
		return "", fmt.Errorf("read %s: %w", checksumsFile, err)
	}

	return "", contract.Errorf(contract.NotFound, "%s lists no %s", checksumsFile, file)
}

type httpStatusError struct {
	url    string
	status string
	code   int
	body   string
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("GET %s: %s %s", e.url, e.status, e.body)
}

func isNotFound(err error) bool {
	e, ok := errors.AsType[*httpStatusError](err)

	return ok && e.code == http.StatusNotFound
}

// download GETs u and returns its body, failing on any status but 2xx.
func download(ctx context.Context, u string, headers map[string]string) (io.ReadCloser, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		cancel()

		return nil, fmt.Errorf("request %s: %w", u, err)
	}

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()

		return nil, contract.Errorf(contract.Unavailable, "GET %s: %w", u, err)
	}

	if resp.StatusCode/100 != 2 { //nolint:mnd // 2xx
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512)) //nolint:mnd // enough of an error page
		_ = resp.Body.Close()

		cancel()

		return nil, &httpStatusError{
			url:    u,
			status: resp.Status,
			code:   resp.StatusCode,
			body:   string(bytes.TrimSpace(b)),
		}
	}

	return cancelOnClose{ReadCloser: resp.Body, cancel: cancel}, nil
}

type cancelOnClose struct {
	io.ReadCloser

	cancel context.CancelFunc
}

func (c cancelOnClose) Close() error {
	defer c.cancel()

	return c.ReadCloser.Close() //nolint:wrapcheck // closing a response body
}
