package pushrelay

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExtractClientIP_RequiresCFRayForCFConnectingIP(t *testing.T) {
	srv, err := NewServer(Config{
		TrustedProxyCIDRs: mustParseCIDRs([]string{"192.168.50.0/24"}),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// 1. Trusted non-Cloudflare reverse proxy without CF-Ray: MUST ignore spoofable CF-Connecting-IP.
	reqNoRay := httptest.NewRequest(http.MethodPost, "/api/v1/push/apns/alert", nil)
	reqNoRay.RemoteAddr = "192.168.50.10:54321"
	reqNoRay.Header.Set("CF-Connecting-IP", "203.0.113.99")
	if got := srv.extractClientIP(reqNoRay); got != "192.168.50.10" {
		t.Fatalf("extractClientIP without CF-Ray = %q, want peer IP 192.168.50.10", got)
	}

	// 2. Trusted Cloudflare proxy with CF-Ray present: MUST honor CF-Connecting-IP.
	reqWithRay := httptest.NewRequest(http.MethodPost, "/api/v1/push/apns/alert", nil)
	reqWithRay.RemoteAddr = "192.168.50.10:54321"
	reqWithRay.Header.Set("CF-Connecting-IP", "203.0.113.99")
	reqWithRay.Header.Set("CF-Ray", "8abc1234-SJC")
	if got := srv.extractClientIP(reqWithRay); got != "203.0.113.99" {
		t.Fatalf("extractClientIP with CF-Ray = %q, want 203.0.113.99", got)
	}

	// 3. Untrusted direct peer with CF-Ray + CF-Connecting-IP: MUST ignore both.
	reqUntrusted := httptest.NewRequest(http.MethodPost, "/api/v1/push/apns/alert", nil)
	reqUntrusted.RemoteAddr = "198.51.100.22:54321"
	reqUntrusted.Header.Set("CF-Connecting-IP", "203.0.113.99")
	reqUntrusted.Header.Set("CF-Ray", "8abc1234-SJC")
	if got := srv.extractClientIP(reqUntrusted); got != "198.51.100.22" {
		t.Fatalf("extractClientIP untrusted peer = %q, want 198.51.100.22", got)
	}
}
