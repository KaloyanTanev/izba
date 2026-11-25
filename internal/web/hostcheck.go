package web

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// hostAllowList rejects requests whose Host header is not a name the app is
// meant to be reached by, answering 421 Misdirected Request. It closes DNS
// rebinding: a hostile page that rebinds its own name to the LAN address of
// the server would otherwise be same-origin to it, and Go's cross-origin
// protection (which trusts same-host requests) would let it post.
//
// Allowed: localhost, loopback, private and link-local addresses, ULA IPv6,
// and *.local names. extra adds more hosts; "*" in extra disables the check.
// The port is ignored.
func hostAllowList(extra []string) func(http.Handler) http.Handler {
	allowed := map[string]bool{}
	any := false
	for _, h := range extra {
		h = strings.ToLower(strings.TrimSpace(h))
		switch h {
		case "":
		case "*":
			any = true
		default:
			allowed[hostOnly(h)] = true
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !any {
				host := hostOnly(strings.ToLower(r.Host))
				if !allowed[host] && !defaultHost(host) {
					http.Error(w, "Misdirected request: host not allowed (see ALLOWED_HOSTS)", http.StatusMisdirectedRequest)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// hostOnly strips the port and the brackets of an IPv6 literal, and a trailing dot.
func hostOnly(hostport string) string {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	return host
}

func defaultHost(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".local") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.WithZone("").Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}
