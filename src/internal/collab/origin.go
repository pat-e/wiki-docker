package collab

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// SameOrigin reports whether a WebSocket handshake comes from this site's own pages. Browsers send cookies with
// cross-site WebSocket requests and apply no CORS checks to them, so the server has to look at the Origin.
//
// Host headers seen behind a reverse proxy vary: the proxy may pass the public host on or move it to
// X-Forwarded-Host. Host and port must both match; a host without a port means the scheme's default, so behind a
// proxy that drops a non-standard port, appURL (the configured public address) has to name it.
func SameOrigin(r *http.Request, appURL string, trustProxy bool) bool {
	raw := r.Header.Get("Origin")
	if raw == "" { // not a browser
		return true
	}
	origin, err := url.Parse(raw)
	if err != nil || origin.Host == "" {
		return false
	}
	originName, originPort := splitHost(origin.Host, origin.Scheme)

	matches := func(host string) bool {
		host = strings.TrimSpace(host)
		if host == "" {
			return false
		}
		name, port := splitHost(host, origin.Scheme)
		return strings.EqualFold(name, originName) && port == originPort
	}

	if matches(r.Host) {
		return true
	}
	if trustProxy {
		// With several proxies in a row, the first entry is the host the browser asked for.
		forwarded, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Host"), ",")
		if matches(forwarded) {
			return true
		}
	}
	if app, err := url.Parse(appURL); err == nil && app.Host != "" && app.Scheme == origin.Scheme {
		return matches(app.Host)
	}
	return false
}

func splitHost(host, scheme string) (name, port string) {
	if n, p, err := net.SplitHostPort(host); err == nil {
		return n, p
	}
	name = strings.Trim(host, "[]")
	if scheme == "https" {
		return name, "443"
	}
	return name, "80"
}
