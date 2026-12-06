package core

import (
	"context"
	"os/exec"
	"runtime"
	"strings"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
)

// notify shows text as a desktop notification, when the settings have them on. It does not wait for the notification.
func (c *Core) notify(ctx context.Context, text string) {
	if c.notifier != nil && c.settings.Get().Notify.On() {
		c.notifier(ctx, text)
	}
}

// SetNotify implements [contract.Core].
func (c *Core) SetNotify(ctx context.Context, n contract.NotifyConfig) (contract.Settings, error) {
	if err := c.settings.SaveNotify(config.NotifySettings{Enabled: &n.Enabled}); err != nil {
		return contract.Settings{}, err
	}

	return c.Settings(ctx)
}

// desktopNotify shows text with the notification tool of the system: osascript on macOS, notify-send on Linux when
// it is there. A system without one shows nothing.
func desktopNotify(ctx context.Context, text string) {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext( //nolint:gosec // G204: a fixed program; the text is escaped into a string literal.
			context.WithoutCancel(ctx), "osascript", "-e",
			`display notification "`+appleScriptEscape(text)+`" with title "localspace"`,
		)
	case goosLinux:
		path, err := exec.LookPath("notify-send")
		if err != nil {
			return
		}

		cmd = exec.CommandContext(context.WithoutCancel(ctx), path, "--app-name=localspace", "localspace", text)
	default:
		return
	}

	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

// appleScriptEscape is s as the inside of an AppleScript string literal: backslash and quote escaped, and a new line
// as a space, which the literal cannot hold.
func appleScriptEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", " ", "\n", " ").Replace(s)
}

// notifyConfig is the notification setting as the settings page shows it.
func (c *Core) notifyConfig() contract.NotifyConfig {
	n := c.settings.Get().Notify

	return contract.NotifyConfig{Enabled: n.On(), Set: n.Enabled != nil}
}
