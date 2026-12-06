package core

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// caTrustCommand is what someone runs, once, to make this machine trust the proxy's local CA.
	caTrustCommand = "lo proxy trust"
	// linuxCAPath is where update-ca-certificates picks the CA up, as the trust command copies it.
	linuxCAPath = "/usr/local/share/ca-certificates/localspace.crt"
)

// CA implements [contract.Core]: the proxy's local CA, exported, and whether this machine trusts it; nil when the
// proxy has not made one yet (it makes it on its first start).
func (c *Core) CA(ctx context.Context) (*contract.CAStatus, error) {
	t, err := c.TrustCA(ctx)
	if err != nil {
		if e, ok := errors.AsType[*contract.Error](err); ok && e.Code == contract.Conflict {
			return nil, nil //nolint:nilnil // no CA yet is an answer, not a failure
		}

		return nil, err
	}

	status := &contract.CAStatus{
		Path: t.Path, Trusted: caTrusted(ctx, runtime.GOOS, t.Path), Needed: c.httpsUsed(ctx),
	}
	if !status.Trusted {
		status.Setup, status.Runs = caTrustCommand, t.Command
	}

	return status, nil
}

// httpsUsed reports whether any public URL is HTTPS: in domain mode, when HTTPS is the settings' default or a
// workspace's template asks for it. State it cannot read counts as using it, so the setup still offers the CA.
func (c *Core) httpsUsed(ctx context.Context) bool {
	set := c.proxySettings()
	if set.Address == config.AddressIP {
		return false
	}

	if set.HTTPS {
		return true
	}

	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return true
	}

	for _, row := range rows {
		l, loadErr := c.load(ctx, row)
		if loadErr == nil && l.t.TLS(false) {
			return true
		}
	}

	return false
}

// caTrusted reports whether the system trusts the CA certificate at path: on macOS the keychain verifies it, on Linux
// the copy the trust command makes is the same certificate.
func caTrusted(ctx context.Context, goos, path string) bool {
	switch goos {
	case goosDarwin:
		return exec.CommandContext(ctx, "security", "verify-cert", "-c", path).Run() == nil
	case goosLinux:
		want, err := os.ReadFile(path)
		if err != nil {
			return false
		}

		have, err := os.ReadFile(linuxCAPath)

		return err == nil && bytes.Equal(bytes.TrimSpace(have), bytes.TrimSpace(want))
	default:
		return false
	}
}

// warnUntrustedCA tells the user that browsers refuse the HTTPS URLs of the workspace: the proxy's CA is not trusted
// on this machine, as after the first start of the proxy, or after its data volume was removed (docker system prune
// --volumes) and it made a new CA.
func (c *Core) warnUntrustedCA(ctx context.Context, ru *run) {
	set := c.proxySettings()
	if set.Address != config.AddressDomain || !ru.l.t.TLS(set.HTTPS) || !exposes(ru.l) {
		return
	}

	t, err := c.TrustCA(ctx)
	if err != nil || caTrusted(ctx, runtime.GOOS, t.Path) {
		return
	}

	ru.warnings = append(ru.warnings,
		"browsers do not trust the HTTPS URLs: this machine does not trust the proxy's CA; run lo setup")
}

// exposes reports whether a service of l has a public URL.
func exposes(l *loaded) bool {
	for _, s := range l.t.Services {
		if s.Expose {
			return true
		}
	}

	return false
}
