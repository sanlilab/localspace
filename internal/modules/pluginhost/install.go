package pluginhost

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/samber/do/v2"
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

// releaseAsset is an asset of a GitHub release; URL is its API URL, which serves the file to a token for a private
// repository too.
type releaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// fromRelease downloads plugin name built for this machine from the release of this lo's version, or of release,
// and returns it with its sha256 from the release's checksums.
func (h *host) fromRelease(ctx context.Context, name, release string) (io.ReadCloser, string, error) {
	if release == "" {
		v, err := do.InvokeNamed[kernel.VersionInfo](h.injector, kernel.VersionService)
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

	resp, err := download(ctx, h.releases+"/releases/tags/"+url.PathEscape(release), headers)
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
