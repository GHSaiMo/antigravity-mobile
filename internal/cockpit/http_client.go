package cockpit

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	localProxyCacheMu     sync.Mutex
	localProxyCachedURL   *url.URL
	localProxyCachedUntil time.Time
)

func cockpitTransportProxy(req *http.Request) (*url.URL, error) {
	if req != nil && req.URL != nil {
		h := strings.ToLower(strings.TrimSpace(req.URL.Hostname()))
		if h == "127.0.0.1" || h == "localhost" || h == "::1" {
			return nil, nil
		}
	}
	if envURL, err := http.ProxyFromEnvironment(req); err != nil || envURL != nil {
		return envURL, err
	}
	if cfg, err := getCockpitConfig(); err == nil && cfg != nil && cfg.GlobalProxyEnabled {
		p := strings.TrimSpace(cfg.GlobalProxyURL)
		if isSafeProxyURL(p) {
			if u, uErr := url.Parse(p); uErr == nil && u.Host != "" {
				return u, nil
			}
		}
	}
	now := time.Now()
	localProxyCacheMu.Lock()
	if now.Before(localProxyCachedUntil) {
		u := localProxyCachedURL
		localProxyCacheMu.Unlock()
		return u, nil
	}
	localProxyCacheMu.Unlock()

	var detected *url.URL
	if IsProxyPortListening(7890, 150*time.Millisecond) {
		detected, _ = url.Parse("http://127.0.0.1:7890")
	}

	localProxyCacheMu.Lock()
	localProxyCachedURL = detected
	localProxyCachedUntil = now.Add(30 * time.Second)
	localProxyCacheMu.Unlock()
	return detected, nil
}

var cockpitHTTPClient = &http.Client{
	Timeout: 15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
	Transport: &http.Transport{
		Proxy:               cockpitTransportProxy,
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
	},
}

func truncateCockpitErrSnippet(body []byte, maxLen int) string {
	s := strings.TrimSpace(string(body))
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	if maxLen > 0 && len(s) > maxLen {
		return s[:maxLen] + "..."
	}
	return s
}
