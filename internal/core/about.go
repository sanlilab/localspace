package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/release"
)

// checkTimeout bounds `lo about --check`'s ask for the newest release.
const checkTimeout = 5 * time.Second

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
		// The last look that a command made, with no ask of the network: a newer release shows when one was found.
		if newer := release.ReadCache(c.home).Newer(v.Version); newer != nil {
			about.Latest, about.Update = newer, true
		}

		return about, nil
	}

	latest, err := fetchLatest(ctx)
	if err != nil {
		// A check that cannot tell is a result to show, not a failure of about: the rest of it still holds.
		about.Check = err.Error()

		return about, nil //nolint:nilerr // see above
	}

	about.Latest = latest
	about.Update, about.Check = release.Compare(v.Version, latest.Version)

	release.Cache{Checked: time.Now(), Latest: latest}.Save(c.home)

	return about, nil
}

// fetchLatest asks the release host for the newest release; an error says why the check could not tell.
func fetchLatest(ctx context.Context) (*contract.Release, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	latest, err := release.Latest(ctx, release.API)

	switch {
	case release.IsNotFound(err):
		return nil, errors.New("no release of localspace is published yet")
	case err != nil:
		return nil, fmt.Errorf("could not read the latest release from the release host: %w", err)
	}

	info := latest.Info()

	return &info, nil
}
