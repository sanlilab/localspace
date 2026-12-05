package pluginhost

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"runtime"
	"strings"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/release"
)

const (
	// DefaultReleases is the GitHub API of the repository whose releases carry the official plugins.
	DefaultReleases = release.API
	dirMode         = 0o700
	binaryMode      = 0o755
)

var pluginName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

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

// fromRelease downloads plugin name built for this machine from the release of this lo's version, or of release,
// and returns it with its sha256 from the release's checksums.
func (h *host) fromRelease(ctx context.Context, name, tag string) (io.ReadCloser, string, error) {
	if tag == "" {
		v, err := do.InvokeNamed[kernel.VersionInfo](h.injector, kernel.VersionService)
		if err != nil {
			return nil, "", fmt.Errorf("read the version of lo: %w", err)
		}

		tag = v.Version
	}

	if !release.IsRelease(tag) {
		return nil, "", contract.Errorf(contract.Invalid,
			"lo %q is a development build, which has no release to install %s from; give one with --release, or "+
				"install a binary you built: go build -o lo-plugin-%s ./cmd/lo-plugin-%s && lo plugin install ./lo-plugin-%s",
			tag, name, name, name, name)
	}

	rel, err := release.Tagged(ctx, h.releases, tag)
	if err != nil {
		if _, hasToken := release.Headers()["Authorization"]; !hasToken && release.IsNotFound(err) {
			return nil, "", contract.Errorf(contract.NotFound,
				"no release %s; if the repository is private, set GITHUB_TOKEN or GH_TOKEN", tag)
		}

		return nil, "", err
	}

	want := release.PluginAsset(name, runtime.GOOS, runtime.GOARCH)
	if !rel.Has(want) {
		var available []string

		for _, a := range rel.Assets {
			if n, ok := strings.CutSuffix(a.Name, "_"+runtime.GOOS+"_"+runtime.GOARCH); ok {
				available = append(available, strings.TrimPrefix(n, filePrefix))
			}
		}

		return nil, "", contract.Errorf(contract.NotFound, "release %s has no plugin %s for %s/%s; it has: %s",
			tag, name, runtime.GOOS, runtime.GOARCH, strings.Join(available, ", "))
	}

	return rel.Open(ctx, want)
}
