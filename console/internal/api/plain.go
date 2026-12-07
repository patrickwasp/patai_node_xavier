package api

import (
	"fmt"
	"html"
	"net"
	"net/http"
)

// Plain is port 80. It explains and links, and there's nothing else here: no API and no login, because
// plain HTTP on a LAN can't protect one. It links to the node's address, where its apps, Account and the console are.
func (s *Server) Plain() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if !s.hostAllowed(host) {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
			host = "[" + host + "]"
		}
		link := "https://" + html.EscapeString(host) + "/"
		where := fmt.Sprintf(`<p>This node is at <a href="%[1]s">%[1]s</a>.</p>`, link)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>%[1]s</title>
<style>body{font:18px/1.5 system-ui,sans-serif;max-width:38em;margin:3em auto;padding:0 1em}code{word-break:break-all}</style>
<h1>%[1]s</h1>
%[2]s
<p>Your browser will warn that the connection isn't private, because the certificate was made by the unit itself and
not by a public authority. Before you continue, check that the fingerprint your browser shows matches the one on the
unit's screen or card:</p>
<p><code>%[3]s</code></p>`, html.EscapeString(s.Hostname), where, html.EscapeString(s.Fingerprint))
		if s.TLS == nil {
			return
		}
		if owner, _ := s.TLS.Owner(); owner != nil {
			fmt.Fprint(w, "\n<p>Its owner also gave it a certificate for these names, which browsers that trust its issuer won't warn about:</p>\n<ul>")
			for _, name := range owner.Names {
				fmt.Fprintf(w, `<li><a href="https://%[1]s/">https://%[1]s/</a></li>`, html.EscapeString(name))
			}
			fmt.Fprint(w, "</ul>\n<p>This page can't prove it's the unit's, so check the address you end up at.</p>\n")
		}
	})
}
