package port

import (
	"context"
	"net"
	"os"
	"syscall"
	"testing"
)

// A port this process may not bind, such as 443 on macOS, is not busy: a container engine publishes it through a
// privileged helper. Unless something answers on it, then it is busy whatever the bind says.
func TestAPortThisProcessMayNotBindIsFreeUnlessSomethingAnswers(t *testing.T) {
	t.Parallel()

	denied := func(context.Context, string, string) (net.Listener, error) {
		return nil, &net.OpError{Op: "listen", Net: "tcp4", Err: os.NewSyscallError("bind", syscall.EACCES)}
	}

	var lc net.ListenConfig

	busy, err := lc.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	defer busy.Close()

	quiet, err := lc.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	quietPort := quiet.Addr().(*net.TCPAddr).Port
	_ = quiet.Close()

	if !free(t.Context(), quietPort, denied) {
		t.Error("a port nothing answers on is busy because this process may not bind it")
	}

	if free(t.Context(), busy.Addr().(*net.TCPAddr).Port, denied) {
		t.Error("a port something answers on is free because this process may not bind it")
	}
}
