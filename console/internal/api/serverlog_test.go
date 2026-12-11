package api

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

// lockedBuffer is a buffer a server's goroutines can write while a test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// logged serves h over TLS as patai-api does, runs client against it, and says what the server wrote to its error log
// and what of that reached the journal.
func logged(t *testing.T, h http.Handler, client func(srv *httptest.Server)) (wrote, kept string) {
	t.Helper()
	var seen, journal lockedBuffer
	srv := httptest.NewUnstartedServer(h)
	srv.Config = HTTPServer("", h, nil)
	if _, ok := srv.Config.ErrorLog.Writer().(serverLog); !ok {
		t.Fatal("patai-api's servers don't log through serverLog")
	}
	srv.Config.ErrorLog = log.New(io.MultiWriter(&seen, serverLog{out: log.New(&journal, "", 0)}), "", 0)
	srv.StartTLS()
	client(srv)
	// Close waits for every connection to end, after its line is written.
	srv.Close()
	return seen.String(), journal.String()
}

// A browser that doesn't trust the unit's certificate leaves nothing in the journal.
func TestAHandshakeRefusedIsntLogged(t *testing.T) {
	wrote, kept := logged(t, http.NotFoundHandler(), func(srv *httptest.Server) {
		conn, err := tls.Dial("tcp", srv.Listener.Addr().String(), &tls.Config{})
		if err == nil {
			conn.Close()
			t.Fatal("the test certificate was trusted")
		}
	})
	if !strings.HasPrefix(wrote, handshakeError+"127.0.0.1:") {
		t.Fatalf("Go's server no longer writes %q, so the filter misses it: %q", handshakeError, wrote)
	}
	if kept != "" {
		t.Fatalf("the journal got %q", kept)
	}
}

// A panic serving someone is logged, without their address.
func TestAPanicIsLoggedWithoutTheAddress(t *testing.T) {
	boom := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })
	wrote, kept := logged(t, boom, func(srv *httptest.Server) {
		if resp, err := srv.Client().Get(srv.URL); err == nil {
			resp.Body.Close()
		}
	})
	if !strings.Contains(wrote, "http: panic serving 127.0.0.1:") {
		t.Fatalf("the server wrote %q", wrote)
	}
	if !strings.HasPrefix(kept, "http: panic serving <address>: boom\n") || strings.Contains(kept, "127.0.0.1") {
		t.Fatalf("the journal got %q", kept)
	}
}

// The cases are shared with patai-rollback-report's own copy (tests/patai-rollback-report.py), so the two can't drift.
func TestWithoutAddresses(t *testing.T) {
	data, err := os.ReadFile("testdata/addresses.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases [][2]string
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := withoutAddresses(c[0]); got != c[1] {
			t.Errorf("withoutAddresses(%q)\n got %q\nwant %q", c[0], got, c[1])
		}
	}
}
