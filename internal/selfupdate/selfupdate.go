// Package selfupdate replaces the running lo with the newest release, and the installed plugins that the release
// has a build of. It is `lo self-update`.
package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/autostart"
	"github.com/sanlilab/localspace/internal/hostproc"
	"github.com/sanlilab/localspace/internal/release"
)

const (
	// binaryMode is the mode of a new lo when the old one has none to copy.
	binaryMode = 0o755
	// probeTimeout bounds the run of a downloaded lo, which only prints its version.
	probeTimeout = 20 * time.Second
	// oldSuffix names the old lo that Windows keeps beside the new one until the next update.
	oldSuffix = ".old"
)

// Options say what to update and from where.
type Options struct {
	// API is the GitHub API of the repository with the releases; empty means [release.API].
	API string
	// Version is the version of the running lo.
	Version string
	// Home is where the cache of the newest release lives.
	Home string
	// Exe is the lo to replace, the running one when empty.
	Exe string
	// Check only looks, and changes nothing.
	Check bool
	// Plugins are the installed plugins, updated when the release has a build of them.
	Plugins []string
	// Restart makes the services that run lo use the new one, and says what it did; empty means [restartService].
	Restart func(context.Context) []string
	// Dashboard has the lo at exe serve in place of the dashboard that runs, and says whether one ran.
	Dashboard func(ctx context.Context, exe string) (ran bool, err error)
	// Progress hears how far the update is, more than once for a step; nil when nobody listens.
	Progress func(contract.UpdateProgress)
}

// at tells Progress that the update is at step.
func (o Options) at(step contract.UpdateStep) {
	o.tell(step, startOf(step))
}

func (o Options) tell(step contract.UpdateStep, percent int) {
	if o.Progress != nil {
		o.Progress(contract.UpdateProgress{Step: step, Percent: percent})
	}
}

// startOf is the percent of the update at which step starts. The download takes nearly all of the time.
func startOf(step contract.UpdateStep) int {
	switch step {
	case contract.UpdateDownload:
		return 0
	case contract.UpdateCheck:
		return 90 //nolint:mnd // see above
	case contract.UpdateInstall:
		return 93 //nolint:mnd // see above
	case contract.UpdatePlugins:
		return 95 //nolint:mnd // see above
	case contract.UpdateRestart:
		return 98 //nolint:mnd // see above
	}

	return 0
}

// Result is what happened.
type Result struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	// Newer says a release newer than Current exists.
	Newer bool `json:"newer"`
	// Updated says lo was replaced.
	Updated bool `json:"updated"`
	// Plugins are the plugins that were replaced.
	Plugins []string `json:"plugins,omitempty"`
	// Notes are what lo could not do and what the user does next.
	Notes []string `json:"notes,omitempty"`
}

// Run looks for the newest release and, unless o.Check is set, replaces lo and its plugins with it.
func Run(ctx context.Context, o Options) (Result, error) {
	if o.API == "" {
		o.API = release.API
	}

	rel, err := release.Latest(ctx, o.API)
	if err != nil {
		return Result{}, contract.Errorf(contract.Unavailable, "ask for the newest release: %w", err)
	}

	release.Found(o.Home, rel, time.Now())

	newer, note := release.Compare(o.Version, rel.Tag)
	res := Result{Current: o.Version, Latest: rel.Tag, Newer: newer}

	switch {
	case !release.IsRelease(o.Version) && o.Check:
		res.Notes = []string{note}

		return res, nil
	case !release.IsRelease(o.Version):
		return res, contract.Errorf(contract.Invalid, "%s; install a release to update", note)
	case !newer || o.Check:
		return res, nil
	}

	exe, err := executable(o.Exe)
	if err != nil {
		return res, err
	}

	if inHomebrew(exe) {
		return res, contract.Errorf(contract.Invalid,
			"this lo was installed with Homebrew, which updates it: run brew upgrade localspace")
	}

	if err = o.replace(ctx, exe, rel); err != nil {
		return res, err
	}

	res.Updated = true

	o.at(contract.UpdatePlugins)

	res.Plugins, res.Notes = updatePlugins(ctx, exe, rel, o.Plugins)

	o.at(contract.UpdateRestart)

	restart := o.Restart
	if restart == nil {
		restart = restartService
	}

	res.Notes = append(res.Notes, restart(ctx)...)
	// The dashboard goes last: a terminal of it, where this update may run, ends with it.
	res.Notes = append(res.Notes, restartDashboard(ctx, exe, o.Dashboard)...)

	return res, nil
}

// executable is the file of the running lo with its links followed, so that a link in a bin directory does not
// get replaced by a file.
func executable(given string) (string, error) {
	exe := given

	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return "", fmt.Errorf("find the running lo: %w", err)
		}
	}

	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("find the running lo: %w", err)
	}

	return resolved, nil
}

// Homebrew reports whether Homebrew installed the running lo, which only Homebrew then updates.
func Homebrew() bool {
	exe, err := executable("")

	return err == nil && inHomebrew(exe)
}

// inHomebrew reports whether exe is a file of a Homebrew Cellar, which brew replaces on its own.
func inHomebrew(exe string) bool {
	return strings.Contains(filepath.ToSlash(exe), "/Cellar/")
}

// replace downloads lo of rel for this machine, checks it against the sha256 of the release, runs it once to see it
// works here, and puts it in place of exe. The file lands by rename, so a lo that runs keeps its old file. Windows
// cannot replace a file that runs, so the old one is renamed aside first.
func (o Options) replace(ctx context.Context, exe string, rel release.Release) error {
	asset := release.BinaryAsset(runtime.GOOS, runtime.GOARCH)
	if !rel.Has(asset) {
		return contract.Errorf(contract.NotFound, "release %s has no %s", rel.Tag, asset)
	}

	o.at(contract.UpdateDownload)

	body, sum, err := rel.Open(ctx, asset)
	if err != nil {
		return err
	}

	defer func() { _ = body.Close() }()

	mode := os.FileMode(binaryMode)
	if info, statErr := os.Stat(exe); statErr == nil {
		mode = info.Mode().Perm()
	}

	tmp, err := os.CreateTemp(filepath.Dir(exe), ".lo-update-*"+filepath.Ext(exe))
	if err != nil {
		return contract.Errorf(contract.Unavailable, "write the new lo beside %s: %w", exe, err)
	}

	defer func() { _ = os.Remove(tmp.Name()) }()

	if err = fill(tmp, o.counted(body, rel.Size(asset)), sum, mode); err != nil {
		return err
	}

	o.at(contract.UpdateCheck)

	if err = probe(ctx, tmp.Name(), rel.Tag); err != nil {
		return err
	}

	o.at(contract.UpdateInstall)

	return swap(tmp.Name(), exe)
}

// counted is body, whose reads tell Progress how much of its size bytes came. Without a size there is nothing to tell.
func (o Options) counted(body io.Reader, size int64) io.Reader {
	if o.Progress == nil || size <= 0 {
		return body
	}

	return &counter{Reader: body, size: size, tell: func(percent int) { o.tell(contract.UpdateDownload, percent) }}
}

// counter tells each percent of the update that the reads of a download of size bytes reach.
type counter struct {
	io.Reader

	size, read int64
	told       int
	tell       func(percent int)
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.read += int64(n)

	end := startOf(contract.UpdateCheck)
	if percent := min(int(c.read*int64(end)/c.size), end); percent > c.told {
		c.told = percent
		c.tell(percent)
	}

	return n, err //nolint:wrapcheck // a reader hands on io.EOF as it is
}

// fill writes body into tmp and closes it, when body has the sha256 sum, and makes it executable.
func fill(tmp *os.File, body io.Reader, sum string, mode os.FileMode) error {
	hash := sha256.New()
	_, err := io.Copy(io.MultiWriter(tmp, hash), body)

	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return fmt.Errorf("download the new lo: %w", err)
	}

	if got := hex.EncodeToString(hash.Sum(nil)); !strings.EqualFold(got, sum) {
		return contract.Errorf(contract.Conflict, "the download has sha256 %s, not %s; nothing was changed", got, sum)
	}

	if err = os.Chmod(tmp.Name(), mode); err != nil {
		return fmt.Errorf("make the new lo executable: %w", err)
	}

	return nil
}

// probe runs the downloaded lo to print its version, which tells a build for another machine, or a broken file,
// before it takes the place of the lo that works.
func probe(ctx context.Context, file, tag string) error {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	var out string

	err := hostproc.RetryBusy(func() error {
		var runErr error
		out, runErr = output(ctx, file, "version")

		return runErr
	})
	if err != nil {
		return contract.Errorf(
			contract.Unavailable,
			"the new lo does not run here (%w): %s; nothing was changed",
			err,
			out,
		)
	}

	if versionOf(out) != strings.TrimPrefix(tag, "v") {
		return contract.Errorf(contract.Conflict, "the new lo says %q, not %s; nothing was changed", out, tag)
	}

	return nil
}

// versionOf is the version in what `lo version` prints, "localspace v1.2.3 (commit) go1.27 os/arch", without its v.
func versionOf(out string) string {
	_, rest, _ := strings.Cut(out, " ")
	version, _, _ := strings.Cut(rest, " ")

	return strings.TrimPrefix(version, "v")
}

// swap puts the new file in the place of exe.
func swap(file, exe string) error {
	if runtime.GOOS == "windows" {
		old := exe + oldSuffix
		_ = os.Remove(old)

		if err := os.Rename(exe, old); err != nil {
			return fmt.Errorf("move the running lo aside: %w", err)
		}

		if err := os.Rename(file, exe); err != nil {
			_ = os.Rename(old, exe)

			return fmt.Errorf("put the new lo in place: %w", err)
		}

		return nil
	}

	if err := os.Rename(file, exe); err != nil {
		return contract.Errorf(contract.Unavailable, "put the new lo in place of %s: %w", exe, err)
	}

	return nil
}

// updatePlugins installs each of the plugins that rel has a build of, with the new lo, which checks the plugin against
// its own version. A plugin that fails is a note: the plugin of the old release stays.
func updatePlugins(ctx context.Context, exe string, rel release.Release, plugins []string) ([]string, []string) {
	var done, notes []string

	for _, name := range plugins {
		if !rel.Has(release.PluginAsset(name, runtime.GOOS, runtime.GOARCH)) {
			continue
		}

		out, err := output(ctx, exe, "plugin", "install", name, "--release", rel.Tag)
		if err != nil {
			notes = append(notes, fmt.Sprintf("plugin %s was not updated (%v): %s; run lo plugin install %s",
				name, err, out, name))

			continue
		}

		done = append(done, name)
	}

	return done, notes
}

// restartDashboard makes the dashboard that runs use the new lo at exe. It is a best effort.
func restartDashboard(
	ctx context.Context, exe string, restart func(context.Context, string) (bool, error),
) []string {
	ran, err := restart(ctx, exe)

	switch {
	case err != nil:
		return []string{fmt.Sprintf("the dashboard was not restarted (%v): run lo ui stop, then lo ui", err)}
	case ran:
		return []string{"the dashboard runs the new version now; reload its page in the browser"}
	default:
		return nil
	}
}

// restartService makes the supervisor's login service run the new lo, when this machine has one, and says what to do
// by hand otherwise. The restart is a best effort.
func restartService(ctx context.Context) []string {
	svc := serviceHere()
	if !svc.Installed {
		return []string{"restart lo supervise, if it runs in a terminal"}
	}

	var err error

	switch svc.Kind {
	case "launchd":
		_, err = output(ctx, "launchctl", "kickstart", "-k", fmt.Sprintf("gui/%d/%s", os.Getuid(), svc.Name))
	default:
		_, err = output(ctx, "systemctl", "--user", "restart", svc.Name)
	}

	if err != nil {
		return []string{fmt.Sprintf("restart the supervisor service %s: %v", svc.Name, err)}
	}

	return []string{"the supervisor service " + svc.Name + " runs the new version now"}
}

// output runs a program of the update, the new lo or the service manager, and returns what it printed.
func output(ctx context.Context, program string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, program, args...).CombinedOutput()

	return strings.TrimSpace(string(out)), err
}

// serviceHere is the supervisor's login service of this home.
func serviceHere() contract.SupervisorService {
	return autostart.Find(autostart.Spec{Home: os.Getenv("LOCALSPACE_HOME"), Config: os.Getenv("XDG_CONFIG_HOME")})
}
