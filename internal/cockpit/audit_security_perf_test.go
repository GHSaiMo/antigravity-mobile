package cockpit

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestLoopbackReportClientsIgnoreHTTPProxyAndRedirects verifies SEC-03:
// QueryReport and VerifyReportPort must bypass HTTP_PROXY (never leaking report_token)
// and refuse to follow HTTP 30x redirects.
func TestLoopbackReportClientsIgnoreHTTPProxyAndRedirects(t *testing.T) {
	var proxyHits atomic.Int32
	evilProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		http.Error(w, "proxy should never be contacted for loopback report", http.StatusBadGateway)
	}))
	defer evilProxy.Close()

	// Set HTTP_PROXY with empty NO_PROXY so http.DefaultTransport would route 127.0.0.1 through evilProxy.
	t.Setenv("HTTP_PROXY", evilProxy.URL)
	t.Setenv("http_proxy", evilProxy.URL)
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	// 1. QueryReport hits 127.0.0.1 directly even when HTTP_PROXY is set.
	var reportHits atomic.Int32
	reportSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reportHits.Add(1)
		if r.URL.Query().Get("token") != "super-secret-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("service: cockpit\n"))
	}))
	defer reportSrv.Close()

	u, err := url.Parse(reportSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	if err := QueryReport(port, "super-secret-token"); err != nil {
		t.Fatalf("QueryReport failed with HTTP_PROXY set: %v", err)
	}
	if reportHits.Load() != 1 {
		t.Fatalf("expected 1 direct loopback report hit, got %d", reportHits.Load())
	}
	if !VerifyReportPort(port, "", 2*time.Second) {
		t.Fatalf("VerifyReportPort failed with HTTP_PROXY set")
	}
	if proxyHits.Load() != 0 {
		t.Fatalf("HTTP_PROXY was contacted %d times for loopback Cockpit report (token leak risk)", proxyHits.Load())
	}

	// 2. Redirect target must never be followed (prevents token exfiltration via 302).
	var redirectTargetHits atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer redirectTarget.Close()

	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, redirectTarget.URL+"/steal", http.StatusFound)
	}))
	defer redirSrv.Close()
	ru, _ := url.Parse(redirSrv.URL)
	redirPort, _ := strconv.Atoi(ru.Port())

	if err := QueryReport(redirPort, "super-secret-token"); err == nil {
		t.Fatalf("expected QueryReport to fail on HTTP 302 redirect instead of following it")
	}
	if redirectTargetHits.Load() != 0 {
		t.Fatalf("QueryReport followed redirect %d times", redirectTargetHits.Load())
	}
}

// TestPureSQLiteBTreeDepthLimit verifies SEC-06 (cockpit):
// a crafted SQLite file with an interior B-tree chain deeper than maxSQLiteBTreeDepth
// returns an explicit error instead of risking stack overflow.
func TestPureSQLiteBTreeDepthLimit(t *testing.T) {
	const pageSize = 4096
	const chainLen = maxSQLiteBTreeDepth + 5

	dbPath := filepath.Join(t.TempDir(), "deep_btree.db")
	buf := make([]byte, pageSize*(chainLen+2))
	copy(buf[:16], sqliteMagicHeader)
	binary.BigEndian.PutUint16(buf[16:18], pageSize)
	buf[18] = 1
	buf[19] = 1
	buf[20] = 0 // reserved bytes

	// Build a chain of table B-tree interior pages (pageType 0x05):
	// page 1 -> rightMost page 2 -> page 3 -> ... -> page chainLen+1.
	for p := 1; p <= chainLen+1; p++ {
		pageStart := (p - 1) * pageSize
		hdrOff := pageStart
		if p == 1 {
			hdrOff += 100
		}
		buf[hdrOff] = 0x05 // Table B-Tree Interior Page
		binary.BigEndian.PutUint16(buf[hdrOff+3:hdrOff+5], 0)
		binary.BigEndian.PutUint32(buf[hdrOff+8:hdrOff+12], uint32(p+1))
	}

	if err := os.WriteFile(dbPath, buf, 0o600); err != nil {
		t.Fatal(err)
	}

	db, err := openPureSQLiteDB(dbPath)
	if err != nil {
		t.Fatalf("openPureSQLiteDB failed: %v", err)
	}
	defer db.Close()

	err = db.walkTableBTree(1, make(map[uint32]bool), func(sqliteRow) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "depth limit") {
		t.Fatalf("walkTableBTree expected depth limit error, got: %v", err)
	}

	_, _, err = db.lookupItemTableKeyBTree(1, make(map[uint32]bool), 0, 1, []bool{true, true}, "k")
	if err == nil || !strings.Contains(err.Error(), "depth limit") {
		t.Fatalf("lookupItemTableKeyBTree expected depth limit error, got: %v", err)
	}
}

// TestGetCockpitConfigCacheInvalidatesOnDiskChangeAndEnvOverride verifies PERF-04:
// cached config isolates caller mutations, applies dynamic env overrides without polluting cache,
// and refreshes immediately on SaveCockpit* writes or external disk changes.
func TestGetCockpitConfigCacheInvalidatesOnDiskChangeAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", dir)
	t.Setenv("COCKPIT_REPORT_TOKEN", "")
	t.Setenv("COCKPIT_REPORT_PORT", "")
	invalidateCockpitConfigCache()
	t.Cleanup(invalidateCockpitConfigCache)

	cfgPath := filepath.Join(dir, "config.json")
	initial := `{"report_enabled":true,"report_port":18081,"report_token":"disk-tok-1","auto_refresh_minutes":5}`
	if err := os.WriteFile(cfgPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg1, err := getCockpitConfig()
	if err != nil {
		t.Fatalf("first getCockpitConfig failed: %v", err)
	}
	if cfg1.ReportToken != "disk-tok-1" || cfg1.ReportPort != 18081 || cfg1.AutoRefreshMinutes == nil || *cfg1.AutoRefreshMinutes != 5 {
		t.Fatalf("unexpected initial cfg: %+v", cfg1)
	}

	// Mutating returned struct and pointer must not corrupt cached base config.
	cfg1.ReportToken = "caller-mutated"
	*cfg1.AutoRefreshMinutes = 999
	cfg2, err := getCockpitConfig()
	if err != nil {
		t.Fatalf("cached getCockpitConfig failed: %v", err)
	}
	if cfg2.ReportToken != "disk-tok-1" || cfg2.AutoRefreshMinutes == nil || *cfg2.AutoRefreshMinutes != 5 {
		t.Fatalf("cache was polluted by caller mutation: %+v", cfg2)
	}

	// Dynamic env overrides take effect immediately on cache hit.
	t.Setenv("COCKPIT_REPORT_TOKEN", "env-override-tok")
	t.Setenv("COCKPIT_REPORT_PORT", "19999")
	cfgEnv, err := getCockpitConfig()
	if err != nil {
		t.Fatalf("env-override getCockpitConfig failed: %v", err)
	}
	if cfgEnv.ReportToken != "env-override-tok" || cfgEnv.ReportPort != 19999 {
		t.Fatalf("expected env overrides, got token=%q port=%d", cfgEnv.ReportToken, cfgEnv.ReportPort)
	}
	t.Setenv("COCKPIT_REPORT_TOKEN", "")
	t.Setenv("COCKPIT_REPORT_PORT", "")

	// In-process save invalidates cache immediately.
	if err := SaveCockpitAutoRefreshMinutes(15); err != nil {
		t.Fatalf("SaveCockpitAutoRefreshMinutes failed: %v", err)
	}
	cfgSaved, err := getCockpitConfig()
	if err != nil || cfgSaved.AutoRefreshMinutes == nil || *cfgSaved.AutoRefreshMinutes != 15 {
		t.Fatalf("expected auto_refresh_minutes=15 after save, got cfg=%+v err=%v", cfgSaved, err)
	}

	// External disk modification invalidates cache via mtime/size check.
	updated := `{"report_enabled":true,"report_port":18082,"report_token":"disk-tok-2-updated","auto_refresh_minutes":20}`
	if err := os.WriteFile(cfgPath, []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(cfgPath, future, future)

	cfgDisk, err := getCockpitConfig()
	if err != nil {
		t.Fatalf("post-disk-edit getCockpitConfig failed: %v", err)
	}
	if cfgDisk.ReportToken != "disk-tok-2-updated" || cfgDisk.ReportPort != 18082 || cfgDisk.AutoRefreshMinutes == nil || *cfgDisk.AutoRefreshMinutes != 20 {
		t.Fatalf("expected refreshed disk config, got %+v", cfgDisk)
	}
}

func BenchmarkGetCockpitConfig(b *testing.B) {
	dir := b.TempDir()
	b.Setenv("COCKPIT_TOOLS_DATA_DIR", dir)
	b.Setenv("COCKPIT_REPORT_TOKEN", "")
	b.Setenv("COCKPIT_REPORT_PORT", "")

	cfgJSON := `{
  "ws_enabled": true,
  "ws_port": 18082,
  "report_enabled": true,
  "report_port": 18081,
  "report_token": "benchmark-token-value",
  "auto_refresh_minutes": 10,
  "global_proxy_enabled": true,
  "global_proxy_url": "http://127.0.0.1:7890",
  "global_proxy_no_proxy": "localhost,127.0.0.1"
}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(cfgJSON), 0o600); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cfg, err := getCockpitConfig()
		if err != nil || cfg == nil || cfg.ReportPort != 18081 {
			b.Fatalf("unexpected getCockpitConfig result: cfg=%+v err=%v", cfg, err)
		}
	}
}
