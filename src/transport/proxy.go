package transport

import (
	"context"
	"net"
	"net/http"
)

type contextKey uint8

const (
	unixConnection contextKey = iota
	proxyHTTPS
)

// UnixConnContext authenticates the transport, never a client-supplied header.
func UnixConnContext(path string) func(context.Context, net.Conn) context.Context {
	return func(ctx context.Context, conn net.Conn) context.Context {
		addr, ok := conn.LocalAddr().(*net.UnixAddr)
		if ok && addr.Net == "unix" && addr.Name == path {
			return context.WithValue(ctx, unixConnection, true)
		}
		return ctx
	}
}

func IsHTTPS(r *http.Request) bool {
	secure, _ := r.Context().Value(proxyHTTPS).(bool)
	return r.TLS != nil || secure
}

// UnixProxy trusts only Nginx requests through the permission-restricted socket.
// Nginx must overwrite these two headers, not append caller-supplied values.
func UnixProxy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		trusted, _ := r.Context().Value(unixConnection).(bool)
		if !trusted {
			http.Error(w, "invalid proxy connection", http.StatusBadRequest)
			return
		}
		peers, schemes := r.Header.Values("X-Real-IP"), r.Header.Values("X-Forwarded-Proto")
		// Operational checks are accessible locally without impersonating HTTPS.
		if len(peers) == 0 && len(schemes) == 0 && (r.Method == "GET" || r.Method == "HEAD") && (r.URL.Path == "/healthz" || r.URL.Path == "/readyz" || r.URL.Path == "/metrics") {
			next.ServeHTTP(w, r)
			return
		}
		if len(peers) != 1 || len(schemes) != 1 || schemes[0] != "https" || net.ParseIP(peers[0]) == nil {
			http.Error(w, "invalid proxy headers", http.StatusBadRequest)
			return
		}
		r = r.Clone(context.WithValue(r.Context(), proxyHTTPS, true))
		r.RemoteAddr = net.JoinHostPort(net.ParseIP(peers[0]).String(), "0")
		for _, header := range []string{"X-Real-IP", "X-Forwarded-Proto", "X-Forwarded-For", "Forwarded"} {
			r.Header.Del(header)
		}
		next.ServeHTTP(w, r)
	})
}
