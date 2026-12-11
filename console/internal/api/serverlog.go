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

// addresses finds IP addresses in text: IPv6 in brackets, then bare (with a zone, or IPv4 at its end), then IPv4, each
// with its port if it has one. A match counts only if it parses, and only if it isn't part of something longer: a
// version like v1.2.3.4, a time like 15:04:05, C++'s std::.
var addresses = []struct {
	find      *regexp.Regexp
	before    string // characters that can't come just before one
	following string // characters that can't come just after one
}{
	{regexp.MustCompile(`\[[0-9A-Fa-f:.]+(?:%[0-9A-Za-z_.-]+)?\](?::\d{1,5})?`), "", "0123456789"},
	{regexp.MustCompile(`[0-9A-Fa-f]{0,4}(?::[0-9A-Fa-f]{0,4}){1,6}:(?:\d{1,3}(?:\.\d{1,3}){3}|[0-9A-Fa-f]{0,4})(?:%[0-9A-Za-z_-]+)?`),
		wordy + ".:", wordy + ":"},
	{regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}(?::\d{1,5})?`), wordy + ".", wordy},
}

const wordy = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz_"

// withoutAddresses puts "<address>" for each IP address in text, with its port if it has one.
func withoutAddresses(text string) string {
	for _, a := range addresses {
		var out strings.Builder
		last := 0
		for _, m := range a.find.FindAllStringIndex(text, -1) {
			start, end := m[0], m[1]
			if start > 0 && strings.IndexByte(a.before, text[start-1]) >= 0 ||
				end < len(text) && strings.IndexByte(a.following, text[end]) >= 0 ||
				// A full stop ends a sentence, or goes on to a longer number.
				end+1 < len(text) && text[end] == '.' && text[end+1] >= '0' && text[end+1] <= '9' ||
				!isAddress(text[start:end]) {
				continue
			}
			out.WriteString(text[last:start])
			out.WriteString("<address>")
			last = end
		}
		if last > 0 {
			out.WriteString(text[last:])
			text = out.String()
		}
	}
	return text
}

func isAddress(s string) bool {
	if _, err := netip.ParseAddrPort(s); err == nil {
		return true
	}
	_, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(s, "["), "]"))
	return err == nil
}
