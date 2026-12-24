package auth

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// acceptableHostname reports whether a Host/Origin hostname may be served with address-based trust.
// Only loopback/private/link-local IP literals, localhost, *.localhost, and mDNS (.local) pass;
// public IP literals, public/DDNS domains, and arbitrary DNS names (e.g. an attacker domain rebound
// to 127.0.0.1 or a reverse-proxied public domain) never qualify for unauthenticated implicit trust (CRIT-01).
func acceptableHostname(h string) bool {
	h = strings.ToLower(strings.Trim(strings.TrimSpace(h), "[]"))
	if h == "" {
		return false
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") {
		return true
	}
	return false
}

func isLoopbackHostname(h string) bool {
	h = strings.ToLower(strings.Trim(strings.TrimSpace(h), "[]"))
	if h == "" {
		return false
	}
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

func sameOriginPort(u *url.URL, reqHost string) bool {
	if u == nil || u.Hostname() == "" {
		return false
	}
	reqHost = strings.TrimSpace(reqHost)
	if reqHost == "" {
		return false
	}
	reqPort := ""
	if _, p, err := net.SplitHostPort(reqHost); err == nil {
		reqPort = p
	}
	uPort := u.Port()
	if uPort == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			uPort = "443"
		case "http":
			uPort = "80"
		}
	}
	if reqPort == "" {
		return (strings.EqualFold(u.Scheme, "https") && uPort == "443") ||
			(strings.EqualFold(u.Scheme, "http") && uPort == "80")
	}
	return uPort == reqPort
}

// ImplicitTrustRequestOK gates loopback/LAN trust on request-level evidence that the request was
// not issued by a hostile web page or another local/LAN port: a non-empty Host must be a local IP/
// localhost/mDNS name (anti DNS rebinding), cross-site/same-site requests are rejected on all
// state-changing methods and non-navigate fetches, and any Origin header (even on GET/WebSocket/SSE)
// must align in both host and port with r.Host (allowing loopback alias matching on identical port).
// Native clients and curl send no Origin/Sec-Fetch-Site and are unaffected.
func ImplicitTrustRequestOK(r *http.Request) bool {
	if r == nil {
		return false
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		return false
	}
	reqHostname := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		reqHostname = h
	}
	reqHostname = strings.Trim(reqHostname, "[]")
	if !acceptableHostname(reqHostname) {
		return false
	}

	isReadOnly := r.Method == http.MethodGet || r.Method == http.MethodHead
	rawSFS, multiSFS := singleNonEmptyHeaderValue(r, "Sec-Fetch-Site")
	rawSFM, multiSFM := singleNonEmptyHeaderValue(r, "Sec-Fetch-Mode")
	if multiSFS || multiSFM {
		return false
	}
	sfs := strings.ToLower(rawSFS)
	sfm := strings.ToLower(rawSFM)
	switch sfs {
	case "", "same-origin", "none":
		// Allowed
	case "cross-site", "same-site":
		// Reject unconditionally on non-GET/non-HEAD (blocks cross-site form POSTs and cross-port
		// dev-server writes); on GET/HEAD allow only top-level browser navigations.
		if !isReadOnly || sfm != "navigate" {
			return false
		}
	default:
		return false
	}

	origin, multiOrigin := singleNonEmptyHeaderValue(r, "Origin")
	if multiOrigin {
		return false
	}
	if origin == "" {
		return true
	}
	if isConfiguredAllowedOrigin(origin) {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Hostname() == "" {
		return false // includes "null"
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	originHost := strings.Trim(u.Hostname(), "[]")
	if !acceptableHostname(originHost) {
		return false
	}
	if isLoopbackHostname(originHost) && isLoopbackHostname(reqHostname) {
		return sameOriginPort(u, r.Host)
	}
	return sameOriginHost(u, r.Host)
}

func isConfiguredAllowedOrigin(origin string) bool {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.User != nil || u.Hostname() == "" {
		return false
	}
	for _, env := range []string{"MULTIGRAVITY_ALLOWED_ORIGINS", "ALLOWED_ORIGINS"} {
		for _, o := range strings.Split(os.Getenv(env), ",") {
			if au, err := url.Parse(strings.TrimSpace(o)); err == nil && au.User == nil && au.Hostname() != "" {
				if strings.EqualFold(au.Scheme, u.Scheme) && strings.EqualFold(au.Host, u.Host) {
					return true
				}
			}
		}
	}
	return false
}

func sameOriginHost(u *url.URL, reqHost string) bool {
	return sameOriginHostForRequest(u, reqHost, false, false)
}

func sameOriginHostForRequest(u *url.URL, reqHost string, reqIsHTTPS, reqIsExplicitHTTP bool) bool {
	if u == nil || u.User != nil || u.Hostname() == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	if reqIsHTTPS && scheme != "https" {
		return false
	}
	if reqIsExplicitHTTP && scheme != "http" {
		return false
	}
	reqHost = strings.TrimSpace(reqHost)
	if reqHost == "" {
		return false
	}
	reqHostname := reqHost
	reqPort := ""
	if h, p, err := net.SplitHostPort(reqHost); err == nil {
		reqHostname = h
		reqPort = p
	}
	reqHostname = strings.Trim(reqHostname, "[]")
	if !strings.EqualFold(u.Hostname(), reqHostname) {
		return false
	}
	uPort := u.Port()
	if uPort == "" {
		switch scheme {
		case "https":
			uPort = "443"
		case "http":
			uPort = "80"
		}
	}
	if reqPort == "" {
		if reqIsHTTPS {
			return uPort == "443"
		}
		if reqIsExplicitHTTP {
			return uPort == "80"
		}
		return uPort == "80" || uPort == "443"
	}
	return uPort == reqPort
}

func requestOriginSchemeHints(r *http.Request) (isHTTPS, isExplicitHTTP bool) {
	if r == nil {
		return false, false
	}
	if requestIsHTTPS(r) {
		return true, false
	}
	if strings.EqualFold(rightmostForwardedProto(r), "http") {
		return false, true
	}
	return false, false
}

// CookieWriteCSRFOK enforces same-origin protection for state-changing requests
// authenticated via session cookies (SEC-08). Native mobile clients using
// Authorization: Bearer tokens or non-browser callers with no Fetch/Origin
// metadata are unaffected.
func CookieWriteCSRFOK(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}

	origin, multiOrigin := singleNonEmptyHeaderValue(r, "Origin")
	if multiOrigin {
		return false
	}
	if origin != "" && isConfiguredAllowedOrigin(origin) {
		return true
	}

	rawSFS, multiSFS := singleNonEmptyHeaderValue(r, "Sec-Fetch-Site")
	if multiSFS {
		return false
	}
	if sfs := strings.ToLower(rawSFS); sfs != "" {
		if sfs != "same-origin" && sfs != "none" {
			return false
		}
	}

	reqHTTPS, reqExplicitHTTP := requestOriginSchemeHints(r)

	if origin != "" {
		if origin == "null" {
			return false
		}
		u, err := url.Parse(origin)
		if err != nil || u.User != nil || u.Hostname() == "" {
			return false
		}
		return sameOriginHostForRequest(u, r.Host, reqHTTPS, reqExplicitHTTP)
	}

	ref, multiRef := singleNonEmptyHeaderValue(r, "Referer")
	if multiRef {
		return false
	}
	if ref != "" {
		if isConfiguredAllowedOrigin(ref) {
			return true
		}
		u, err := url.Parse(ref)
		if err != nil || u.User != nil || u.Hostname() == "" {
			return false
		}
		return sameOriginHostForRequest(u, r.Host, reqHTTPS, reqExplicitHTTP)
	}

	return true
}

// CookieWSOriginOK enforces strict same-origin verification on WebSocket upgrade requests
// authenticated via browser session cookies (with no Bearer token and no one-time ?ticket=).
// This blocks Cross-Site WebSocket Hijacking (CSWSH), including from sibling subdomains sharing
// the same parent eTLD+1 such as *.jiuge.space where SameSite=Lax cookies are sent (HIGH-01).
func CookieWSOriginOK(r *http.Request) bool {
	if r == nil {
		return false
	}
	origin, multiOrigin := singleNonEmptyHeaderValue(r, "Origin")
	if multiOrigin || origin == "" || origin == "null" {
		return false
	}
	if isConfiguredAllowedOrigin(origin) {
		return true
	}
	rawSFS, multiSFS := singleNonEmptyHeaderValue(r, "Sec-Fetch-Site")
	if multiSFS {
		return false
	}
	if sfs := strings.ToLower(rawSFS); sfs != "" {
		if sfs != "same-origin" && sfs != "none" {
			return false
		}
	}
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Hostname() == "" {
		return false
	}
	reqHTTPS, reqExplicitHTTP := requestOriginSchemeHints(r)
	return sameOriginHostForRequest(u, r.Host, reqHTTPS, reqExplicitHTTP)
}
