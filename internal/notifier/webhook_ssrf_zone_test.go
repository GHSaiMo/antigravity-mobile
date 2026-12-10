package notifier

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"testing"
)

func TestWebhookSSRF_BlocksIPv6ZoneIdentifiers(t *testing.T) {
	opts := &WebhookDispatcherOptions{
		GatewayPort:    func() int { return 58900 },
		UpstreamLSPort: func() int { return 58901 },
	}

	blockedURLs := []string{
		"https://[fe80::1%25en0]/hook",
		"http://[fe80::1%25en0]/hook",
		"https://[fd00:ec2::254%25eth0]/latest/meta-data",
		"https://[::ffff:169.254.169.254%25eth0]/latest/meta-data",
		"http://[::1%25lo0]:58900/gateway/status",
		"https://[::1%25lo0]:58900/gateway/status",
		"http://[::1%25lo0]:58901/ls",
	}
	for _, raw := range blockedURLs {
		if err := ValidateWebhookURL(raw, opts); err == nil {
			t.Errorf("ValidateWebhookURL(%q) = nil, want SSRF/port error", raw)
		}
	}

	// Non-forbidden local port on zoned loopback remains valid for local webhook delivery.
	if err := ValidateWebhookURL("http://[::1%25lo0]:9999/hook", opts); err != nil {
		t.Errorf("ValidateWebhookURL non-forbidden local zoned loopback failed unexpectedly: %v", err)
	}

	d := NewWebhookDispatcher(nil, *opts)

	// safeProxyFunc must block link-local / IMDSv2 zoned IPv6 and bypass proxy for zoned loopback.
	prevProxy := proxyFromEnvFn
	proxyFromEnvFn = func(*http.Request) (*url.URL, error) {
		return url.Parse("http://proxy.example.com:8080")
	}
	defer func() { proxyFromEnvFn = prevProxy }()

	proxyFn := d.safeProxyFunc()
	for _, raw := range []string{
		"https://[fe80::1%25en0]/hook",
		"https://[fd00:ec2::254%25eth0]/latest",
		"https://[::ffff:169.254.169.254%25eth0]/latest",
	} {
		req, err := http.NewRequest(http.MethodPost, raw, nil)
		if err != nil {
			t.Fatalf("NewRequest(%q): %v", raw, err)
		}
		if _, err := proxyFn(req); err == nil {
			t.Errorf("safeProxyFunc(%q) = nil error, want blocked error", raw)
		}
	}

	reqLoop, err := http.NewRequest(http.MethodPost, "http://[::1%25lo0]:9999/hook", nil)
	if err != nil {
		t.Fatal(err)
	}
	pURL, pErr := proxyFn(reqLoop)
	if pErr != nil || pURL != nil {
		t.Fatalf("safeProxyFunc zoned loopback: got (%v, %v), want (nil, nil) direct bypass", pURL, pErr)
	}

	// safeDialContext must block dialing zoned link-local, IMDSv2, and forbidden gateway port.
	dialFn := d.safeDialContext(&net.Dialer{})
	for _, addr := range []string{
		"[fe80::1%en0]:443",
		"[fd00:ec2::254%eth0]:80",
		"[::ffff:169.254.169.254%eth0]:80",
		"[::1%lo0]:58900",
		"[::1%lo0]:58901",
	} {
		if conn, err := dialFn(context.Background(), "tcp", addr); err == nil {
			_ = conn.Close()
			t.Errorf("safeDialContext(%q) succeeded, want blocked error", addr)
		}
	}
}
