package proxy

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/testutil"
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

func TestHandleClientDiagnosticReportsAndLogsIntegration(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	logx.DefaultRingBuffer().Reset()
	var sink bytes.Buffer
	logx.Init(&sink)

	insp := &stubDiscoverer{info: &inspector.InstanceInfo{IsHealthy: true}}
	p := NewProxy(insp)
	p.SetGatewayIdentity("gw-test-2", "TestMac")
	p.SetGatewayVersion("1.3.3")

	mainThread := true
	payload := map[string]any{
		"reports": []map[string]any{
			{
				"id":          "ios-crash-1",
				"platform":    "iOS",
				"os_version":  "iOS 27.2",
				"device":      "iPhone18,1",
				"app_version": "1.3.3 (120)",
				"kind":        "signal",
				"title":       "SIGTRAP on main thread token=secret_title_val",
				"screen":      "Chat",
				"main_thread": mainThread,
				"summary":     "signal=SIGTRAP user=alice@example.com\nframe 0: SwiftUI",
				"recent_logs": []string{
					"12:00:01 [ERROR][File] fetchFileContent failed Authorization: Bearer secret_bearer_token",
				},
			},
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	postRec := httptest.NewRecorder()
	p.ServeHTTP(postRec, httptest.NewRequest(http.MethodPost, "/gateway/diagnostics/client-reports", bytes.NewReader(bodyBytes)))
	if postRec.Code != http.StatusOK {
		t.Fatalf("expected 200 posting client report, got %d: %s", postRec.Code, postRec.Body.String())
	}

	// Idempotent re-POST of same ID should deduplicate
	postRec2 := httptest.NewRecorder()
	p.ServeHTTP(postRec2, httptest.NewRequest(http.MethodPost, "/gateway/diagnostics/client-reports", bytes.NewReader(bodyBytes)))
	if postRec2.Code != http.StatusOK {
		t.Fatalf("expected 200 on duplicate POST, got %d", postRec2.Code)
	}

	getRec := httptest.NewRecorder()
	p.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/gateway/diagnostics/client-reports?limit=10", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 getting client reports, got %d: %s", getRec.Code, getRec.Body.String())
	}
	var listResp struct {
		Reports []ClientDiagnosticReport `json:"reports"`
		Count   int                      `json:"count"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode client reports: %v", err)
	}
	if listResp.Count != 1 || len(listResp.Reports) != 1 {
		t.Fatalf("expected 1 deduplicated report, got count=%d len=%d", listResp.Count, len(listResp.Reports))
	}
	rep := listResp.Reports[0]
	if rep.ID != "ios-crash-1" || rep.Platform != "iOS" || rep.Kind != "signal" {
		t.Errorf("unexpected report metadata: %+v", rep)
	}
	if rep.MainThread == nil || !*rep.MainThread {
		t.Errorf("expected main_thread=true")
	}
	if strings.Contains(rep.Title, "secret_title_val") ||
		strings.Contains(rep.Summary, "alice@example.com") ||
		strings.Contains(strings.Join(rep.RecentLogs, "\n"), "secret_bearer_token") {
		t.Errorf("expected secrets and emails to be redacted, got %+v", rep)
	}

	logsRec := httptest.NewRecorder()
	p.ServeHTTP(logsRec, httptest.NewRequest(http.MethodGet, "/gateway/diagnostics/logs?lines=50", nil))
	if logsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 getting diagnostic logs, got %d", logsRec.Code)
	}
	var logsResp GatewayDiagnosticLogsResponse
	if err := json.Unmarshal(logsRec.Body.Bytes(), &logsResp); err != nil {
		t.Fatalf("decode logs response: %v", err)
	}
	if len(logsResp.ClientReports) != 1 || logsResp.ClientReports[0].ID != "ios-crash-1" {
		t.Errorf("expected client_reports in diagnostics/logs response, got %+v", logsResp.ClientReports)
	}
	if !strings.Contains(strings.Join(logsResp.Lines, "\n"), "[DiagClient] archived client report") {
		t.Errorf("expected DiagClient breadcrumb in gateway logs, got: %v", logsResp.Lines)
	}

	missRec := httptest.NewRecorder()
	missingPath := filepath.Join(tmpHome, "missing.md")
	p.HandleFileContent(missRec, httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(missingPath), nil))
	if missRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing file, got %d: %s", missRec.Code, missRec.Body.String())
	}
	linesAfter, _ := logx.DefaultRingBuffer().RecentSanitizedLines(20)
	if !strings.Contains(strings.Join(linesAfter, "\n"), "[Files] content failed") {
		t.Errorf("expected [Files] content failed log line, got: %v", linesAfter)
	}
}
