package ui_test

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/modules/ui"
)

// eventsCore records events 1 to 4; only Events is called.
type eventsCore struct {
	contract.Core
}

func (eventsCore) Events(_ context.Context, after int64, limit int) ([]contract.Event, error) {
	var out []contract.Event

	for seq := after + 1; seq <= 4 && len(out) < limit; seq++ {
		out = append(out, contract.Event{Seq: seq, Type: contract.EventUnitReady, Owner: "ws"})
	}

	return out, nil
}

// A browser that loses the stream reconnects with Last-Event-ID; it must get exactly the events it missed, in
// order, or the dashboard shows a stale or doubled state.
func TestEventStreamResumesAfterLastEventID(t *testing.T) {
	t.Parallel()

	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	port := l.Addr().(*net.TCPAddr).Port
	h := ui.NewHandler(ui.Options{Core: eventsCore{}, Port: port, Token: token, Dist: fstest.MapFS{}})
	secret := signInWithToken(t, h, "127.0.0.1:"+strconv.Itoa(port))
	srv := httptest.NewUnstartedServer(h)
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("Last-Event-ID", "2")
	withSession(secret)(req)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer resp.Body.Close()

	var ids []int

	for scanner := bufio.NewScanner(resp.Body); len(ids) < 2 && scanner.Scan(); {
		if id, ok := strings.CutPrefix(scanner.Text(), "id: "); ok {
			n, _ := strconv.Atoi(id)
			ids = append(ids, n)
		}
	}

	if len(ids) != 2 || ids[0] != 3 || ids[1] != 4 {
		t.Fatalf("got ids %v, want [3 4]", ids)
	}
}
