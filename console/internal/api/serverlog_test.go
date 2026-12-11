package api

import (
	"bytes"
	"crypto/tls"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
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

func TestWithoutAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"http2: server: error reading preface from client 192.0.2.7:51234: read tcp 10.0.0.5:443->192.0.2.7:51234: i/o timeout": "http2: server: error reading preface from client <address>: read tcp <address>-><address>: i/o timeout",
		"http2: server connection error from [2001:db8::7]:51234: connection error: PROTOCOL_ERROR":                             "http2: server connection error from <address>: connection error: PROTOCOL_ERROR",
		"timeout waiting for SETTINGS frames from [fe80::1%eth0]:5353":                                                          "timeout waiting for SETTINGS frames from <address>",
		"http: Accept error: accept tcp [::]:443: too many open files; retrying in 5ms":                                         "http: Accept error: accept tcp <address>: too many open files; retrying in 5ms",
		"from fe80::1%eth0 and ::ffff:192.0.2.7 and 192.0.2.7.":                                                                 "from <address> and <address> and <address>.",
		"http: superfluous response.WriteHeader call from patai/console/internal/api.(*Server).ui (ui.go:12)":                   "http: superfluous response.WriteHeader call from patai/console/internal/api.(*Server).ui (ui.go:12)",
		"at 15:04:05, version 1.2.3, http: tls: x509: deadbeef":                                                                 "at 15:04:05, version 1.2.3, http: tls: x509: deadbeef",
		// tailscaled's own lines name its peers' direct addresses.
		"magicsock: disco: node [AbCdE] d:5e1e3f now using 198.51.100.23:41641 mtu=1360":                                     "magicsock: disco: node [AbCdE] d:5e1e3f now using <address> mtu=1360",
		"[v1] peer [AbCdE] endpoints changed: [198.51.100.23:41641 [2001:db8:85a3::8a2e:370:7334]:41641 192.168.1.23:41641]": "[v1] peer [AbCdE] endpoints changed: [<address> <address> <address>]",
		"New state: interfaces.State{defaultRoute=eth0 ifs={eth0:[192.168.1.40/24 fe80::4ab0:2dff:fe00:1/64]} v4=true}":      "New state: interfaces.State{defaultRoute=eth0 ifs={eth0:[<address>/24 <address>/64]} v4=true}",
		// sshd's, where they came from.
		"Connection closed by authenticating user admin 198.51.100.23 port 51234 [preauth]": "Connection closed by authenticating user admin <address> port 51234 [preauth]",
		"Accepted publickey for admin from 2001:db8::7 port 51234 ssh2: ED25519 SHA256:x":   "Accepted publickey for admin from <address> port 51234 ssh2: ED25519 SHA256:x",
		// What only looks like one stays: versions, times, a MAC, std::, a journal time.
		"v1.2.3.4 1.2.3.4.5 4a:b0:2d:ff:fe:00 std::vector 2026-12-11T15:04:05.000000Z": "v1.2.3.4 1.2.3.4.5 4a:b0:2d:ff:fe:00 std::vector 2026-12-11T15:04:05.000000Z",
	} {
		if got := withoutAddresses(in); got != want {
			t.Errorf("withoutAddresses(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}
