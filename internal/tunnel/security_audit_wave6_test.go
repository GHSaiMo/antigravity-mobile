package tunnel

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestCloudflaredDownloadClient_BlocksSSRFRedirectsAndNonPublicDial(t *testing.T) {
	// 1. Both mirror and official download clients must enforce CheckRedirect.
	mirrorClient := createDownloadHTTPClient("https://ghfast.top/https://github.com/cloudflare/cloudflared/releases/download/2026.11.1/cloudflared-linux-amd64")
	if mirrorClient.CheckRedirect == nil {
		t.Fatal("mirror download client missing CheckRedirect guard")
	}
	officialClient := createDownloadHTTPClient("https://github.com/cloudflare/cloudflared/releases/download/2026.11.1/cloudflared-linux-amd64")
	if officialClient.CheckRedirect == nil {
		t.Fatal("official download client missing CheckRedirect guard")
	}

	// 2. CheckRedirect blocks HTTP downgrade, localhost/.local, and non-public IP redirects.
	blockedRedirects := []string{
		"http://github.com/cloudflare/cloudflared/releases/download/2026.11.1/cloudflared-linux-amd64",
		"https://localhost/steal",
		"https://gateway.local/steal",
		"https://127.0.0.1:58900/healthz",
		"https://[::1]:58900/healthz",
		"https://169.254.169.254/latest/meta-data/",
		"https://10.0.0.1/internal",
		"https://192.168.1.1/admin",
		"https://100.64.0.1/cgnat",
	}
	for _, raw := range blockedRedirects {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if err := enforceCloudflaredHTTPSRedirect(&http.Request{URL: u}, []*http.Request{{}}); err == nil {
			t.Errorf("enforceCloudflaredHTTPSRedirect(%q) = nil, want rejection", raw)
		}
	}

	// Too many redirects (>= 10) must fail closed.
	okURL, _ := url.Parse("https://objects.githubusercontent.com/cloudflared-linux-amd64")
	if err := enforceCloudflaredHTTPSRedirect(&http.Request{URL: okURL}, make([]*http.Request, 10)); err == nil {
		t.Fatal("expected redirect chain of length 10 to be rejected")
	}
	if err := enforceCloudflaredHTTPSRedirect(&http.Request{URL: okURL}, []*http.Request{{}}); err != nil {
		t.Fatalf("expected public HTTPS redirect to succeed, got: %v", err)
	}

	// 3. Mirror transport DialContext blocks loopback/private/link-local literals and DNS rebinding.
	tr, ok := mirrorClient.Transport.(*http.Transport)
	if !ok || tr.DialContext == nil {
		t.Fatal("expected mirror *http.Transport with custom DialContext")
	}
	for _, addr := range []string{"127.0.0.1:443", "[::1]:443", "169.254.169.254:443", "192.168.50.1:443", "100.64.0.5:443", "localhost:443", "nas.local:443"} {
		if _, err := tr.DialContext(context.Background(), "tcp", addr); err == nil {
			t.Errorf("mirror DialContext(%q) succeeded, want non-public rejection", addr)
		}
	}

	origLookup := cloudflaredLookupIPFn
	t.Cleanup(func() { cloudflaredLookupIPFn = origLookup })
	cloudflaredLookupIPFn = func(_ context.Context, host string) ([]net.IPAddr, error) {
		if host == "rebind.example.test" {
			return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
		}
		return []net.IPAddr{{IP: net.ParseIP("169.254.169.254")}}, nil
	}
	_, err := tr.DialContext(context.Background(), "tcp", "rebind.example.test:443")
	if err == nil || !strings.Contains(err.Error(), "non-public IP") {
		t.Fatalf("DNS rebinding to 127.0.0.1: got err=%v, want non-public IP error", err)
	}
}
