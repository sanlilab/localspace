package release

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

// Cache is the newest release that a look found, and when that look was. It lives in the home directory, so each
// machine, and each test home, asks on its own.
type Cache struct {
	Checked time.Time         `json:"checked"`
	Latest  *contract.Release `json:"latest,omitempty"`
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

// Notice is the line to print at the end of a command when a release newer than version is out: "" when it is not,
// when version is a development build, or when the last look was less than [NoticeEvery] ago. A look that fails
// still counts as one, so an offline machine does not wait for the timeout in each command.
func Notice(ctx context.Context, api, home, version string, now time.Time) string {
	if !IsRelease(version) {
		return ""
	}

	cache := ReadCache(home)
	if now.Sub(cache.Checked) < NoticeEvery {
		return ""
	}

	ctx, cancel := context.WithTimeout(ctx, NoticeTimeout)
	defer cancel()

	if latest, err := Latest(ctx, api); err == nil {
		info := latest.Info()
		cache.Latest = &info
	}

	cache.Checked = now
	cache.Save(home)

	if r := cache.Newer(version); r != nil {
		return fmt.Sprintf("lo %s is available (you have %s): lo self-update", r.Version, version)
	}

	return ""
}
