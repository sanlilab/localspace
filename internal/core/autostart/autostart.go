// Package autostart installs the supervisor as a service of the user's login: a launchd agent on macOS and a
// systemd user unit on Linux. The service runs `lo supervise` at login and again when it exits.
package autostart

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// Kinds of service managers.
	kindLaunchd = "launchd"
	kindSystemd = "systemd"

	label    = "dev.sanlilab.localspace.supervise"
	unitName = "localspace-supervise"

	// bootstrapTries is how often launchd gets to load the agent: it can still hold the one that bootout removed.
	bootstrapTries = 5
	bootstrapWait  = 200 * time.Millisecond

	dirMode  = 0o750
	fileMode = 0o600
	suffix   = 8
)

// Spec is what the service runs.
type Spec struct {
	// Exe is the lo the service runs; see [Executable].
	Exe string
	// Home is LOCALSPACE_HOME and Config is XDG_CONFIG_HOME as they are now, empty when not set. A service with a
	// Home has its own name, so a test home never replaces the service of the real one.
	Home, Config string
	// Path is PATH as it is now: the supervisor starts services with the environment it has, and a login service
	// starts with little more than /usr/bin:/bin.
	Path string
	// Log is the file that the service's output goes to.
	Log string
}

// Find says where the service of spec is, whether this machine can run one, and whether it is installed.
func Find(spec Spec) contract.SupervisorService {
	svc := contract.SupervisorService{Supported: true}

	home, err := os.UserHomeDir()
	if err != nil {
		svc.Supported, svc.Note = false, "cannot find your home directory: "+err.Error()

		return svc
	}

	switch runtime.GOOS {
	case "darwin":
		svc.Kind, svc.Name = kindLaunchd, name(label, ".", spec)
		svc.File = filepath.Join(home, "Library", "LaunchAgents", svc.Name+".plist")
	case "linux":
		svc.Kind, svc.Name = kindSystemd, name(unitName, "-", spec)+".service"
		svc.File = filepath.Join(home, ".config", "systemd", "user", svc.Name)

		if _, lookErr := exec.LookPath("systemctl"); lookErr != nil {
			svc.Supported, svc.Note = false, "systemctl is not on the PATH; run lo supervise in a terminal instead"
		}
	default:
		svc.Supported = false
		svc.Note = "a login service is not available on " + runtime.GOOS + "; run lo supervise in a terminal instead"

		return svc
	}

	_, statErr := os.Stat(svc.File)
	svc.Installed = statErr == nil

	return svc
}

// name is base, with a short hash of the home after sep when the home is not the default.
func name(base, sep string, spec Spec) string {
	if spec.Home == "" {
		return base
	}

	sum := sha256.Sum256([]byte(spec.Home))

	return base + sep + hex.EncodeToString(sum[:])[:suffix]
}

// Install writes the service and starts it; a service that is installed already is replaced.
func Install(ctx context.Context, spec Spec) (contract.SupervisorService, error) {
	svc := Find(spec)
	if !svc.Supported {
		return svc, contract.Errorf(contract.Unavailable, "%s", svc.Note)
	}

	var err error

	switch svc.Kind {
	case kindLaunchd:
		err = installLaunchd(ctx, svc, spec)
	default:
		err = installSystemd(ctx, svc, spec)
	}

	if err != nil {
		return svc, err
	}

	svc.Installed = true

	return svc, nil
}

// Uninstall stops the service and deletes it. A service that is not installed is no error, but a machine that cannot
// run one refuses.
func Uninstall(ctx context.Context, spec Spec) (contract.SupervisorService, error) {
	svc := Find(spec)
	if !svc.Supported {
		return svc, contract.Errorf(contract.Unavailable, "%s", svc.Note)
	}

	if !svc.Installed {
		return svc, nil
	}

	var err error

	switch svc.Kind {
	case kindLaunchd:
		err = uninstallLaunchd(ctx, svc)
	default:
		err = uninstallSystemd(ctx, svc)
	}

	if err != nil {
		return svc, err
	}

	svc.Installed = false

	return svc, nil
}

// Stop stops the service until the next login, or until Install starts it again, and reports whether it ran. A
// service that is not installed is no error.
func Stop(ctx context.Context, spec Spec) (bool, error) {
	svc := Find(spec)
	if !svc.Supported || !svc.Installed {
		return false, nil
	}

	if svc.Kind == kindLaunchd {
		// bootout fails for an agent that is not loaded: one that is stopped already.
		return run(ctx, "launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), svc.Name)) == nil, nil
	}

	if err := run(ctx, "systemctl", "--user", "stop", svc.Name); err != nil {
		return false, contract.Errorf(contract.Unavailable, "stop %s: %w", svc.Name, err)
	}

	return true, nil
}

func installLaunchd(ctx context.Context, svc contract.SupervisorService, spec Spec) error {
	if err := writeService(svc.File, spec.Log, Plist(svc.Name, spec)); err != nil {
		return err
	}

	domain := fmt.Sprintf("gui/%d", os.Getuid())
	// An agent that is loaded already has to go first: bootstrap refuses to load it twice.
	_ = run(ctx, "launchctl", "bootout", domain+"/"+svc.Name)

	var err error

	for range bootstrapTries {
		if err = run(ctx, "launchctl", "bootstrap", domain, svc.File); err == nil {
			return nil
		}

		select {
		case <-ctx.Done():
			return err
		case <-time.After(bootstrapWait):
		}
	}

	return contract.Errorf(contract.Unavailable, "load the agent %s: %w", svc.Name, err)
}

func uninstallLaunchd(ctx context.Context, svc contract.SupervisorService) error {
	// An agent that was never loaded, or was stopped by hand, makes bootout fail; the file still has to go.
	_ = run(ctx, "launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), svc.Name))

	return removeFile(svc.File)
}

func installSystemd(ctx context.Context, svc contract.SupervisorService, spec Spec) error {
	if err := run(ctx, "systemctl", "--user", "show-environment"); err != nil {
		return contract.Errorf(contract.Unavailable,
			"no systemd user session here (%w); run lo supervise in a terminal instead", err)
	}

	if err := writeService(svc.File, spec.Log, Unit(spec)); err != nil {
		return err
	}

	if err := run(ctx, "systemctl", "--user", "daemon-reload"); err != nil {
		return contract.Errorf(contract.Unavailable, "reload systemd: %w", err)
	}

	if err := run(ctx, "systemctl", "--user", "enable", "--now", svc.Name); err != nil {
		return contract.Errorf(contract.Unavailable, "enable %s: %w", svc.Name, err)
	}

	// enable --now leaves a unit that already ran with the file it had before.
	if err := run(ctx, "systemctl", "--user", "restart", svc.Name); err != nil {
		return contract.Errorf(contract.Unavailable, "restart %s: %w", svc.Name, err)
	}

	return nil
}

func uninstallSystemd(ctx context.Context, svc contract.SupervisorService) error {
	_ = run(ctx, "systemctl", "--user", "disable", "--now", svc.Name)

	if err := removeFile(svc.File); err != nil {
		return err
	}

	_ = run(ctx, "systemctl", "--user", "daemon-reload")

	return nil
}

func writeService(file, log, content string) error {
	for _, dir := range []string{filepath.Dir(file), filepath.Dir(log)} {
		if err := os.MkdirAll(dir, dirMode); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}

	if err := os.WriteFile(file, []byte(content), fileMode); err != nil {
		return fmt.Errorf("write %s: %w", file, err)
	}

	return nil
}

func removeFile(file string) error {
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", file, err)
	}

	return nil
}

// run runs a command that the service manager gives, and puts what it printed into its error.
func run(ctx context.Context, program string, args ...string) error {
	out, err := exec.CommandContext(ctx, program, args...).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%s %s: %w: %s", program, args[0], err, msg)
		}

		return fmt.Errorf("%s %s: %w", program, args[0], err)
	}

	return nil
}

// env is the variables of the service, in the order they are written.
func env(spec Spec) [][2]string {
	var out [][2]string

	for _, kv := range [][2]string{{"LOCALSPACE_HOME", spec.Home}, {"XDG_CONFIG_HOME", spec.Config}, {"PATH", spec.Path}} {
		if kv[1] != "" {
			out = append(out, kv)
		}
	}

	return out
}

// Plist is the launchd agent of name: lo supervise at login, and again whenever it exits.
func Plist(name string, spec Spec) string {
	var b bytes.Buffer

	str := func(indent, s string) {
		b.WriteString(indent + "<string>")
		_ = xml.EscapeText(&b, []byte(s))
		b.WriteString("</string>\n")
	}
	key := func(indent, k string) {
		b.WriteString(indent + "<key>")
		_ = xml.EscapeText(&b, []byte(k))
		b.WriteString("</key>\n")
	}

	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`)
	key("\t", "Label")
	str("\t", name)
	key("\t", "ProgramArguments")
	b.WriteString("\t<array>\n")
	str("\t\t", spec.Exe)
	str("\t\t", "supervise")
	b.WriteString("\t</array>\n\t<key>RunAtLoad</key>\n\t<true/>\n\t<key>KeepAlive</key>\n\t<true/>\n")

	if vars := env(spec); len(vars) > 0 {
		key("\t", "EnvironmentVariables")
		b.WriteString("\t<dict>\n")

		for _, kv := range vars {
			key("\t\t", kv[0])
			str("\t\t", kv[1])
		}

		b.WriteString("\t</dict>\n")
	}

	for _, k := range []string{"StandardOutPath", "StandardErrorPath"} {
		key("\t", k)
		str("\t", spec.Log)
	}

	b.WriteString("</dict>\n</plist>\n")

	return b.String()
}

// Unit is the systemd user unit: lo supervise at login, and again whenever it exits.
func Unit(spec Spec) string {
	var b strings.Builder

	b.WriteString("[Unit]\nDescription=localspace supervisor\n\n[Service]\n")
	fmt.Fprintf(&b, "ExecStart=%s supervise\n", quote(spec.Exe))

	for _, kv := range env(spec) {
		fmt.Fprintf(&b, "Environment=%s\n", quote(kv[0]+"="+kv[1]))
	}

	fmt.Fprintf(&b, "StandardOutput=append:%s\nStandardError=append:%s\n", spec.Log, spec.Log)
	b.WriteString("Restart=always\nRestartSec=5\n\n[Install]\nWantedBy=default.target\n")

	return b.String()
}

// quote is s as one word of a systemd unit file: double quotes, and \ " and % written as the file reads them.
func quote(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%").Replace(s)

	return `"` + s + `"`
}

// Executable is the lo that a service runs: the one that runs now, with its links followed. One that Homebrew
// installed is in a Cellar directory named after its version, which an upgrade removes, so the service runs the
// link in Homebrew's bin directory instead.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("find the lo that runs: %w", err)
	}

	if resolved, linkErr := filepath.EvalSymlinks(exe); linkErr == nil {
		exe = resolved
	}

	if prefix, _, ok := strings.Cut(exe, "/Cellar/"); ok {
		link := filepath.Join(prefix, "bin", "lo")
		if _, statErr := os.Stat(link); statErr == nil {
			return link, nil
		}
	}

	return exe, nil
}
