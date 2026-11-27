package core

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/samber/do/v2"
	"golang.org/x/mod/semver"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// latestRelease is where localspace's releases are published; the update check asks it for the newest one.
const (
	latestRelease = "https://api.github.com/repos/sanlilab/localspace/releases/latest"
	checkTimeout  = 5 * time.Second
)

// About implements [contract.Core]: this binary's version and where localspace keeps things, and with check, the
// newest published release and whether it is newer.
func (c *Core) About(ctx context.Context, check bool) (contract.About, error) {
	v, err := do.InvokeNamed[kernel.VersionInfo](c.i, kernel.VersionService)
	if err != nil {
		return contract.About{}, err
	}

	dir, err := config.Dir()
	if err != nil {
		return contract.About{}, err
	}

	about := contract.About{
		Version: v.Version, Commit: v.Commit, Go: v.Go, OS: v.OS, Arch: v.Arch,
		Home: c.home, Config: filepath.Join(dir, "config.yaml"),
	}

	if !check {
		return about, nil
	}

	latest, err := fetchLatest(ctx, v.Version)
	if err != nil {
		// A check that cannot tell is a result to show, not a failure of about: the rest of it still holds.
		about.Check = err.Error()

		return about, nil //nolint:nilerr // see above
	}

	about.Latest = latest
	about.Update, about.Check = compareRelease(v.Version, latest.Version)

	return about, nil
}

// compareRelease says whether latest is newer than current; a build that is not a release says so instead. Tags
// and versions compare with or without their leading v, as people write both.
func compareRelease(current, latest string) (bool, string) {
	cur, last := withV(current), withV(latest)
	if !semver.IsValid(cur) {
		return false, fmt.Sprintf("this is a development build (%s); the latest release is %s", current, latest)
	}

	return semver.Compare(last, cur) > 0, ""
}

func withV(v string) string {
	if strings.HasPrefix(v, "v") {
		return v
	}

	return "v" + v
}

// fetchLatest asks the release host for the newest release; an error says why the check could not tell.
func fetchLatest(ctx context.Context, version string) (*contract.Release, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestRelease, http.NoBody)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "localspace/"+version)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach the release host: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("no release of localspace is published yet")
	}

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the release host answered %s", res.Status)
	}

	var body struct {
		Tag       string    `json:"tag_name"`
		URL       string    `json:"html_url"`
		Published time.Time `json:"published_at"`
	}
	if err = json.UnmarshalRead(res.Body, &body); err != nil {
		return nil, fmt.Errorf("read the latest release: %w", err)
	}

	return &contract.Release{Version: body.Tag, URL: body.URL, Published: body.Published}, nil
}
