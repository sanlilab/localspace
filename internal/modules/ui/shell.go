package ui

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"

	"github.com/coder/websocket"
	"github.com/creack/pty"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// shellScript starts the user's shell where there is one (a process runs on the host), else bash, else sh.
	shellScript = `if [ -n "$SHELL" ] && [ -x "$SHELL" ]; then exec "$SHELL" -l; ` +
		`elif command -v bash >/dev/null 2>&1; then exec bash -l; else exec sh -l; fi`
	// shellProtocol is the WebSocket subprotocol of a terminal (dashboard/src/components/terminal/shell-view.tsx).
	shellProtocol  = "lo.shell"
	shellBuffer    = 32 << 10
	shellReadLimit = 1 << 20
	shellCols      = 80
	shellRows      = 24
)

// shellSize is the text message the page sends when its terminal resizes.
type shellSize struct {
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// shell is GET /api/workspaces/{ws}/services/{svc}/shell: a WebSocket to a shell in the service, inside its container
// or in its directory with its env. It runs `lo exec <ws> <svc> -- sh` on a pseudo-terminal, so the shell is what the
// CLI gives. Binary messages carry the terminal's bytes both ways; a text message resizes it.
func (a *api) shell(w http.ResponseWriter, r *http.Request) {
	ws, svc := r.PathValue("ws"), r.PathValue("svc")
	// Names never start with a dash; one that does would reach lo exec as a flag.
	if strings.HasPrefix(ws, "-") || strings.HasPrefix(svc, "-") {
		writeError(w, contract.Errorf(contract.Invalid, "no workspace %s with a service %s", ws, svc),
			http.StatusBadRequest)

		return
	}

	a.serveTerminal(w, r, []string{"exec", ws, svc, "--", "/bin/sh", "-c", shellScript})
}

// dnsSetup is GET /api/settings/dns/setup: a WebSocket to `lo proxy dns setup` on a pseudo-terminal, so the settings
// page can run the one-time resolver setup and sudo asks for the password in the page's terminal.
func (a *api) dnsSetup(w http.ResponseWriter, r *http.Request) {
	a.serveTerminal(w, r, dnsArgs("setup"))
}

// dnsRemove is GET /api/settings/dns/domains/{domain}/remove: a WebSocket to `lo proxy dns rm` on a pseudo-terminal,
// where sudo asks for the password that deletes the domain's resolver file.
func (a *api) dnsRemove(w http.ResponseWriter, r *http.Request) {
	// The -- keeps a domain that starts with a dash from reaching lo as a flag.
	a.serveTerminal(w, r, dnsArgs("rm", "--", r.PathValue("domain")))
}

// proxyArg is the lo command the terminals of the DNS and the CA settings run under.
const proxyArg = "proxy"

// dnsArgs is the argument list of `lo proxy dns <args>`.
func dnsArgs(args ...string) []string { return append([]string{proxyArg, "dns"}, args...) }

// caTrust is GET /api/settings/ca/trust: a WebSocket to `lo proxy trust` on a pseudo-terminal, where sudo asks for the
// password that adds the proxy's local CA to the system's trust store.
func (a *api) caTrust(w http.ResponseWriter, r *http.Request) {
	a.serveTerminal(w, r, []string{proxyArg, "trust"})
}

// setup is GET /api/settings/setup: a WebSocket to `lo setup` on a pseudo-terminal, the machine's one-time setup with
// one password prompt.
func (a *api) setup(w http.ResponseWriter, r *http.Request) {
	a.serveTerminal(w, r, []string{"setup"})
}

// serveTerminal runs lo with argv on a pseudo-terminal behind a WebSocket: binary messages carry the terminal's bytes
// both ways; a text message resizes it. The command ends when the page goes, and the socket closes when it ends.
func (a *api) serveTerminal(w http.ResponseWriter, r *http.Request, argv []string) {
	self, err := os.Executable()
	if err != nil {
		writeError(w, err, http.StatusInternalServerError)

		return
	}

	// Accept refuses a page from another origin, as the guard does for state changes. It answers with the
	// subprotocol the page speaks, never the one that carried the session: a browser ends a socket whose server
	// chose none of the subprotocols it offered.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{shellProtocol}})
	if err != nil {
		return
	}

	defer func() { _ = conn.CloseNow() }()

	conn.SetReadLimit(shellReadLimit)

	runOnSocket(r.Context(), conn, func(ctx context.Context) *exec.Cmd {
		cmd := exec.CommandContext(ctx, self, argv...) //nolint:gosec // G204: lo runs itself, as lo ui serve does.
		cmd.Env = append(os.Environ(), "TERM=xterm-256color")

		return cmd
	})
}

// runOnSocket runs the command that command makes on a pseudo-terminal and pumps it through conn until the page goes,
// which ends the command, or the command ends, which closes the socket with the reason "ended".
func runOnSocket(parent context.Context, conn *websocket.Conn, command func(context.Context) *exec.Cmd) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	cmd := command(ctx)

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: shellCols, Rows: shellRows})
	if err != nil {
		_ = conn.Close(websocket.StatusInternalError, "start: "+err.Error())

		return
	}

	defer func() { _ = ptmx.Close() }()

	// When the command ends, the socket closes with "ended". Cancelling the read below instead would make the
	// WebSocket library drop the connection, which the page shows as [disconnected].
	output := make(chan struct{})

	go func() {
		defer close(output)

		_ = copyToSocket(ctx, conn, ptmx)
		_ = conn.Close(websocket.StatusNormalClosure, "ended")
	}()

	copyFromSocket(ctx, conn, ptmx)
	cancel()
	_ = cmd.Wait()
	// A process the command left behind may hold the terminal open; closing it ends the copy above.
	_ = ptmx.Close()
	<-output
}

// copyToSocket sends what the shell writes until it ends; a pseudo-terminal reports its end as an error.
func copyToSocket(ctx context.Context, conn *websocket.Conn, ptmx io.Reader) error {
	buf := make([]byte, shellBuffer)

	for {
		n, err := ptmx.Read(buf)
		if n > 0 {
			if writeErr := conn.Write(ctx, websocket.MessageBinary, buf[:n]); writeErr != nil {
				return writeErr
			}
		}

		if err != nil {
			return err
		}
	}
}

// copyFromSocket types what the page sends into the shell and resizes it, until the page or the shell goes.
func copyFromSocket(ctx context.Context, conn *websocket.Conn, ptmx *os.File) {
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			return
		}

		if typ == websocket.MessageText {
			var size shellSize
			if json.Unmarshal(data, &size) == nil && size.Cols > 0 && size.Rows > 0 {
				_ = pty.Setsize(ptmx, &pty.Winsize{Cols: size.Cols, Rows: size.Rows})
			}

			continue
		}

		if _, err = ptmx.Write(data); err != nil && !errors.Is(err, os.ErrClosed) {
			return
		}
	}
}
