package proxy

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/logx"
)

func TestHandleDiagnosticLogs(t *testing.T) {
	logx.DefaultRingBuffer().Reset()
	var sink bytes.Buffer
	logx.Init(&sink)
	log.Printf("diag test line one")
	log.Printf("diag test line two token=super_secret_value")

	insp := &stubDiscoverer{info: &inspector.InstanceInfo{IsHealthy: true}}
	p := NewProxy(insp)
	p.SetGatewayIdentity("gw-test-1", "TestMac")
	p.SetGatewayVersion("1.3.0")

	// Reject non-GET
	postRec := httptest.NewRecorder()
	p.ServeHTTP(postRec, httptest.NewRequest(http.MethodPost, "/gateway/diagnostics/logs", nil))
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST, got %d", postRec.Code)
	}

	// Fetch sanitized logs
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/diagnostics/logs?lines=50", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp GatewayDiagnosticLogsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.GatewayVersion != "1.3.0" {
		t.Errorf("expected gateway_version=1.3.0, got %q", resp.GatewayVersion)
	}
	if !resp.UpstreamConnected {
		t.Errorf("expected upstream_connected=true")
	}
	joined := strings.Join(resp.Lines, "\n")
	if !strings.Contains(joined, "diag test line one") {
		t.Errorf("expected buffered log line in response, got: %v", resp.Lines)
	}
	if strings.Contains(joined, "super_secret_value") {
		t.Errorf("expected secret token to be redacted, got: %q", joined)
	}
}
