package api

import (
	"crypto/tls"
	"log"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"
)

// HTTPServer is how patai-api serves each of its ports.
func HTTPServer(addr string, h http.Handler, conf *tls.Config) *http.Server {
	return &http.Server{Addr: addr, Handler: h, TLSConfig: conf, ReadHeaderTimeout: 10 * time.Second, ErrorLog: ServerLog()}
}

// Go's HTTP server writes its errors to the journal, which a support file carries, and some name the client: "http: TLS
// handshake error from <address>" for every browser that doesn't trust the unit's certificate yet, a panic serving one,
// and HTTP/2's connection errors (privacy audit, gap 104). ServerLog is the servers' ErrorLog: it drops the handshake
// errors, which only say a browser said no, and puts "<address>" for any IP address in the rest.
func ServerLog() *log.Logger {
	return log.New(serverLog{out: log.Default()}, "", 0)
}

type serverLog struct {
	out *log.Logger
}

const handshakeError = "http: TLS handshake error from "

func (l serverLog) Write(p []byte) (int, error) {
	line := string(p)
	if strings.HasPrefix(line, handshakeError) {
		return len(p), nil
	}
	l.out.Print(withoutAddresses(line))
	return len(p), nil
}

// addressLike are runs that could be an address: IPv4, IPv6 with a zone, either with a port.
var addressLike = regexp.MustCompile(`[0-9A-Za-z.:%\[\]]+`)

// withoutAddresses puts "<address>" for each IP address in text, with its port if it has one.
func withoutAddresses(text string) string {
	return addressLike.ReplaceAllStringFunc(text, func(run string) string {
		// A run can end in the colon or full stop after it: "from 192.0.2.7:51234: EOF".
		core := strings.TrimRight(run, ":.")
		if isAddress(core) {
			return "<address>" + run[len(core):]
		}
		return run
	})
}

func isAddress(s string) bool {
	if _, err := netip.ParseAddrPort(s); err == nil {
		return true
	}
	_, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(s, "["), "]"))
	return err == nil
}
