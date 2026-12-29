// Package release reads the GitHub releases of localspace: the newest release, the assets of a release with their
// checksums, and the versions that tell a newer release from this one. `lo self-update`, `lo plugin install`, `lo
// about` and the update notice use it.
package release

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
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// API is the GitHub API of the repository that publishes localspace's releases.
	API = "https://api.github.com/repos/sanlilab/localspace"
	// ChecksumsFile is the release asset with the sha256 of every other asset, as `shasum -a 256` prints them.
	ChecksumsFile   = "checksums.txt"
	downloadTimeout = 5 * time.Minute
	errorBodyLimit  = 512
	// sinceLimit is how many releases [Since] looks at.
	sinceLimit = 30
)

// PluginPrefix starts the name of a plugin's binary, lo-plugin-<name>.
const PluginPrefix = "lo-plugin-"

// PluginAsset is the release asset of plugin name built for goos/goarch.
func PluginAsset(name, goos, goarch string) string {
	return PluginPrefix + name + "_" + goos + "_" + goarch
}

// BinaryAsset is the release asset of lo built for goos/goarch, as the release names it: localspace_<os>_<arch>,
// with .exe on Windows.
func BinaryAsset(goos, goarch string) string {
	name := "localspace_" + goos + "_" + goarch
	if goos == "windows" {
		name += ".exe"
	}

	return name
}

// Asset is a file of a release; URL is its API URL, which serves the file to a token for a private repository too.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// Size is in bytes.
	Size int64 `json:"size"`
}

// Release is a published release of localspace.
type Release struct {
	Tag       string    `json:"tag_name"`
	URL       string    `json:"html_url"`
	Published time.Time `json:"published_at"`
	Assets    []Asset   `json:"assets"`
	// Body is the text of the release, from which [Notes] reads.
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// Latest asks api for its newest release.
func Latest(ctx context.Context, api string) (Release, error) {
	return get[Release](ctx, api+"/releases/latest")
}

// Since asks api for the releases newer than version, the newest first, among its last [sinceLimit].
func Since(ctx context.Context, api, version string) ([]Release, error) {
	all, err := get[[]Release](ctx, fmt.Sprintf("%s/releases?per_page=%d", api, sinceLimit))
	if err != nil {
		return nil, err
	}

	newer := slices.DeleteFunc(all, func(r Release) bool {
		is, _ := Compare(version, r.Tag)

		return r.Draft || r.Prerelease || !IsRelease(r.Tag) || !is
	})

	slices.SortFunc(newer, func(a, b Release) int { return semver.Compare(withV(b.Tag), withV(a.Tag)) })

	return newer, nil
}

// Tagged asks api for the release of tag.
func Tagged(ctx context.Context, api, tag string) (Release, error) {
	return get[Release](ctx, api+"/releases/tags/"+url.PathEscape(tag))
}

// get asks for u and reads the JSON of its answer.
func get[T any](ctx context.Context, u string) (T, error) {
	var v T

	body, err := Download(ctx, u, Headers())
	if err != nil {
		return v, err
	}

	defer func() { _ = body.Close() }()

	if err = json.NewDecoder(body).Decode(&v); err != nil {
		return v, fmt.Errorf("read the release from %s: %w", u, err)
	}

	return v, nil
}

// Info is the release as the contract shows it.
func (r Release) Info() contract.Release {
	return contract.Release{Version: r.Tag, URL: r.URL, Published: r.Published, Notes: Notes(r.Body)}
}

// Has reports whether the release has an asset called name.
func (r Release) Has(name string) bool {
	_, ok := r.asset(name)

	return ok
}

// Size is the size in bytes of the asset called name, 0 when the release has none or does not say.
func (r Release) Size(name string) int64 {
	a, _ := r.asset(name)

	return a.Size
}

func (r Release) asset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}

	return Asset{}, false
}

// Open downloads the asset called name and returns it with its sha256 from the release's checksums; the caller
// compares the two. A release without the asset or without checksums is refused.
func (r Release) Open(ctx context.Context, name string) (io.ReadCloser, string, error) {
	asset, ok := r.asset(name)
	if !ok {
		return nil, "", contract.Errorf(contract.NotFound, "release %s has no %s", r.Tag, name)
	}

	sums, ok := r.asset(ChecksumsFile)
	if !ok {
		return nil, "", contract.Errorf(contract.NotFound, "release %s has no %s", r.Tag, ChecksumsFile)
	}

	headers := Headers()
	headers["Accept"] = "application/octet-stream"

	sum, err := checksumOf(ctx, sums.URL, headers, name)
	if err != nil {
		return nil, "", err
	}

	body, err := Download(ctx, asset.URL, headers)

	return body, sum, err
}

// Headers are the headers of a request to GitHub: the token from GITHUB_TOKEN or GH_TOKEN, when set, lifts the rate
// limit and opens a private repository.
func Headers() map[string]string {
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
	body, err := Download(ctx, assetURL, headers)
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
		return "", fmt.Errorf("read %s: %w", ChecksumsFile, err)
	}

	return "", contract.Errorf(contract.NotFound, "%s lists no %s", ChecksumsFile, file)
}

// StatusError is a download that GitHub or another host answered with a status that is not 2xx.
type StatusError struct {
	URL    string
	Status string
	Code   int
	Body   string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("GET %s: %s %s", e.URL, e.Status, e.Body)
}

// IsNotFound reports whether err is a download the host answered with 404.
func IsNotFound(err error) bool {
	e, ok := errors.AsType[*StatusError](err)

	return ok && e.Code == http.StatusNotFound
}

// Download GETs u with headers and returns its body, failing on any status but 2xx.
func Download(ctx context.Context, u string, headers map[string]string) (io.ReadCloser, error) {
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
		b, _ := io.ReadAll(io.LimitReader(resp.Body, errorBodyLimit))
		_ = resp.Body.Close()

		cancel()

		return nil, &StatusError{URL: u, Status: resp.Status, Code: resp.StatusCode, Body: string(bytes.TrimSpace(b))}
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
