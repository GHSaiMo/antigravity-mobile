package updater

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestUpdater_EnforceHTTPSRedirectBlocksCGNAT(t *testing.T) {
	for _, raw := range []string{
		"https://100.64.0.1/release.tar.gz",
		"https://100.127.255.254/release.tar.gz",
		"https://127.0.0.1/release.tar.gz",
		"https://169.254.169.254/latest/meta-data",
		"http://github.com/org/repo/releases/download/v1.0.0/mgy",
	} {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatalf("NewRequest(%q): %v", raw, err)
		}
		if err := enforceHTTPSRedirect(req, nil); err == nil {
			t.Fatalf("enforceHTTPSRedirect(%q) unexpectedly succeeded", raw)
		}
	}

	okReq, _ := http.NewRequest(http.MethodGet, "https://github.com/org/repo/releases/download/v1.0.0/mgy", nil)
	if err := enforceHTTPSRedirect(okReq, nil); err != nil {
		t.Fatalf("enforceHTTPSRedirect(valid public HTTPS) failed: %v", err)
	}
}

func TestUpdater_SafePublicDialContextBlocksNonPublicDNSAndDisablesKeepAlives(t *testing.T) {
	origLookup := updaterLookupIPFn
	t.Cleanup(func() { updaterLookupIPFn = origLookup })

	dialFn := safePublicDialContext(&net.Dialer{})
	for _, forbiddenIP := range []string{"127.0.0.1", "10.0.0.5", "169.254.169.254", "100.64.1.2", "::1", "fc00::1"} {
		ip := forbiddenIP
		updaterLookupIPFn = func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP(ip)}}, nil
		}
		conn, err := dialFn(context.Background(), "tcp", "mirror.example.com:443")
		if err == nil {
			_ = conn.Close()
			t.Fatalf("safePublicDialContext allowed DNS resolving to non-public IP %s", ip)
		}
		if !strings.Contains(err.Error(), "non-public IP") {
			t.Fatalf("expected non-public IP rejection for %s, got: %v", ip, err)
		}
	}

	tr := (Options{}).newHTTPTransport("https://mirror.example.com/release.tar.gz", false)
	if !tr.DisableKeepAlives {
		t.Fatal("expected ephemeral updater HTTP transport to set DisableKeepAlives=true")
	}
	if tr.Proxy != nil {
		t.Fatal("expected mirror updater transport to bypass proxy and use safePublicDialContext")
	}
}
