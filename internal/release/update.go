package release

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// NoticeEvery is how long the newest release stays cached, so a command asks for it once a day at most.
	NoticeEvery = 24 * time.Hour
	// NoticeTimeout bounds the look for a newer release at the end of a command.
	NoticeTimeout = 2 * time.Second
	cacheFile     = "update.json"
	cacheMode     = 0o600
)

// IsRelease reports whether version is that of a released build, such as v0.5.0. A development build has another
// kind of version: "dev", a pseudo-version that Go makes for a build of a commit, or a git describe such as
// v0.5.0-3-gabc1234-dirty. Each of them has a pre-release part or build metadata, which a release tag has not.
func IsRelease(version string) bool {
	v := withV(version)

	return semver.IsValid(v) && semver.Prerelease(v) == "" && semver.Build(v) == ""
}

// Compare says whether latest is newer than current; a build that is not a release says so instead. Tags and
// versions compare with or without their leading v, as people write both.
func Compare(current, latest string) (bool, string) {
	if !IsRelease(current) {
		return false, fmt.Sprintf("this is a development build (%s); the latest release is %s", current, latest)
	}

	return semver.Compare(withV(latest), withV(current)) > 0, ""
}

func withV(v string) string {
	if strings.HasPrefix(v, "v") {
		return v
	}

	return "v" + v
}

// Cache is what the last look for a newer release found, and when that look was. It lives in the home directory, so
// each machine, and each test home, asks on its own.
type Cache struct {
	Checked time.Time         `json:"checked"`
	Latest  *contract.Release `json:"latest,omitempty"`
	// News are the releases newer than the lo that looked, the newest first, with their notes. Only a look that
	// shows them fills it, so it may end before Latest.
	News []contract.Release `json:"news,omitempty"`
	// Noticed is when a command last had the chance to print [Notice].
	Noticed time.Time `json:"noticed,omitzero"`
}

// ReadCache reads the cache of the home directory; a missing or damaged file is an empty cache.
func ReadCache(home string) Cache {
	var c Cache

	if b, err := os.ReadFile(filepath.Join(home, cacheFile)); err == nil && json.Unmarshal(b, &c) != nil {
		return Cache{}
	}

	return c
}

// Save writes the cache; a failure is no reason to fail the command that wanted it, so it is not reported.
func (c Cache) Save(home string) {
	b, err := json.Marshal(c)
	if err != nil {
		return
	}

	if err = os.MkdirAll(home, 0o700); err == nil {
		_ = os.WriteFile(filepath.Join(home, cacheFile), b, cacheMode)
	}
}

// Newer is the cached release when it is newer than version, else nil.
func (c Cache) Newer(version string) *contract.Release {
	if c.Latest == nil {
		return nil
	}

	if newer, _ := Compare(version, c.Latest.Version); !newer {
		return nil
	}

	return c.Latest
}

// NewsFor are the cached releases newer than version, the newest first: with the notes of each when a look read
// them, else only the newest release.
func (c Cache) NewsFor(version string) []contract.Release {
	latest := c.Newer(version)

	switch {
	case latest == nil:
		return nil
	case !c.hasNews():
		return []contract.Release{*latest}
	}

	return slices.DeleteFunc(slices.Clone(c.News), func(r contract.Release) bool {
		newer, _ := Compare(version, r.Version)

		return !newer
	})
}

// hasNews reports whether News goes up to Latest.
func (c Cache) hasNews() bool {
	return c.Latest != nil && len(c.News) > 0 && c.News[0].Version == c.Latest.Version
}

// Found saves latest as the newest release, which a look at now found, in the cache of the home directory.
func Found(home string, latest Release, now time.Time) Cache {
	cache := ReadCache(home)
	info := latest.Info()
	cache.Latest, cache.Checked = &info, now
	cache.Save(home)

	return cache
}

// Look asks api for the newest release and, when it is newer than version, for the notes of each release since, and
// caches both. A look that finds the newest release but not the notes is no failure.
func Look(ctx context.Context, api, home, version string, now time.Time) (Cache, error) {
	latest, err := Latest(ctx, api)
	if err != nil {
		return Cache{}, err
	}

	cache := Found(home, latest, now)
	if cache.Newer(version) == nil {
		return cache, nil
	}

	if since, sinceErr := Since(ctx, api, version); sinceErr == nil {
		cache.News = make([]contract.Release, 0, len(since))
		for _, r := range since {
			cache.News = append(cache.News, r.Info())
		}

		cache.Save(home)
	}

	return cache, nil
}

// Refresh is [Look] for a program that keeps running: it asks only when the last look is older than [NoticeEvery],
// or found a newer release without its notes. A development build never asks.
func Refresh(ctx context.Context, api, home, version string, now time.Time) {
	if !IsRelease(version) {
		return
	}

	cache := ReadCache(home)
	if now.Sub(cache.Checked) < NoticeEvery && (cache.Newer(version) == nil || cache.hasNews()) {
		return
	}

	if _, err := Look(ctx, api, home, version, now); err != nil {
		cache.Checked = now
		cache.Save(home)
	}
}

// Notice is the line to print at the end of a command when a release newer than version is out: "" when it is not,
// when version is a development build, or when a command had the chance less than [NoticeEvery] ago. It asks for the
// newest release unless something else did in that time. A look that fails still counts as one, so an offline
// machine does not wait for the timeout in each command.
func Notice(ctx context.Context, api, home, version string, now time.Time) string {
	if !IsRelease(version) {
		return ""
	}

	cache := ReadCache(home)
	if now.Sub(cache.Noticed) < NoticeEvery {
		return ""
	}

	if now.Sub(cache.Checked) >= NoticeEvery {
		look, cancel := context.WithTimeout(ctx, NoticeTimeout)
		defer cancel()

		if latest, err := Latest(look, api); err == nil {
			info := latest.Info()
			cache.Latest = &info
		}

		cache.Checked = now
	}

	cache.Noticed = now
	cache.Save(home)

	if r := cache.Newer(version); r != nil {
		return fmt.Sprintf("lo %s is available (you have %s): lo self-update", r.Version, version)
	}

	return ""
}
