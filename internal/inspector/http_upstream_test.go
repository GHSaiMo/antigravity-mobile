package inspector

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func startFakeHTTPUpstream(t *testing.T, expectedCSRF string) (int, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/exa.language_server_pb.LanguageServerService/GetStatus" {
			http.NotFound(w, r)
			return
		}
		if expectedCSRF != "" && r.Header.Get("x-codeium-csrf-token") != expectedCSRF {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":"unauthenticated","message":"unauthenticated: missing CSRF token"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	_, portStr, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("atoi port: %v", err)
	}
	return port, srv
}

func TestInspector_ManagedCLI_HTTPOnlyUpstream(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	clearDaemonDiscoveryFileCache()

	const csrf = "11111111-2222-4333-8444-555555555555"
	httpPort, _ := startFakeHTTPUpstream(t, csrf)

	insp := NewScopedInspector(time.Hour, ScopeCLIOnly)
	insp.SetManagedCandidateProvider(func() *ManagedCandidate {
		return &ManagedCandidate{
			PID:       424242,
			CSRFToken: csrf,
			IsCLI:     true,
		}
	})
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		if pid == 424242 {
			return []int{httpPort}, nil
		}
		return nil, nil
	}
	insp.lookupCmdlinesFn = func(pids []int) map[int]string {
		out := make(map[int]string, len(pids))
		for _, pid := range pids {
			if pid == 424242 {
				out[pid] = "/usr/local/bin/agy --csrf_token=" + csrf + " remote-control serve"
			}
		}
		return out
	}

	info := insp.Scan()
	if info == nil {
		t.Fatalf("expected managed HTTP-only agy CLI upstream to connect, got nil (reason=%s)", insp.LastFailureReason())
	}
	if !info.IsHealthy {
		t.Fatalf("expected healthy instance, got %+v", info)
	}
	if info.Port != httpPort {
		t.Fatalf("expected port %d, got %d", httpPort, info.Port)
	}
	if info.UpstreamScheme() != "http" {
		t.Fatalf("expected scheme http, got %q", info.UpstreamScheme())
	}
	if info.UpstreamBaseURL() != "http://127.0.0.1:"+strconv.Itoa(httpPort) {
		t.Fatalf("unexpected base URL: %s", info.UpstreamBaseURL())
	}
	if !info.IsCLI {
		t.Fatalf("expected IsCLI=true")
	}

	// Subsequent scan must preserve stickiness and re-verify over plain HTTP.
	info2 := insp.Scan()
	if info2 == nil || info2.Port != httpPort || info2.UpstreamScheme() != "http" {
		t.Fatalf("expected sticky HTTP instance on re-scan, got %+v", info2)
	}
}

func TestInspector_DaemonDiscovery_HTTPOnlyAndProbeDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	clearDaemonDiscoveryFileCache()

	const csrf = "aaaa1111-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	httpPort, _ := startFakeHTTPUpstream(t, csrf)

	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	daemonDir := filepath.Join(cliDir, "daemon")
	if err := os.MkdirAll(daemonDir, 0o700); err != nil {
		t.Fatalf("mkdir daemon: %v", err)
	}

	// Mirrors agy v1.5.32 / Server 2.41.1 hub_4400.json format (httpsPort=0, httpPort=<port>).
	payload, _ := json.Marshal(map[string]any{
		"pid":           515151,
		"httpsPort":     0,
		"httpPort":      httpPort,
		"lsVersion":     "2.41.1",
		"csrfToken":     csrf,
		"subclientType": "hub",
	})
	if err := os.WriteFile(filepath.Join(daemonDir, "hub_4400.json"), payload, 0o600); err != nil {
		t.Fatalf("write hub json: %v", err)
	}

	// Invalid file with both ports zero must be ignored.
	badPayload, _ := json.Marshal(map[string]any{
		"pid":       515152,
		"httpsPort": 0,
		"httpPort":  0,
		"csrfToken": "bad",
	})
	if err := os.WriteFile(filepath.Join(daemonDir, "ls_bad.json"), badPayload, 0o600); err != nil {
		t.Fatalf("write bad json: %v", err)
	}

	// ProbeDaemonDir must report Running=true with HTTPPort populated.
	origProbe := probeDaemonCmdlines
	probeDaemonCmdlines = func(pids []int) map[int]string {
		out := make(map[int]string, len(pids))
		for _, pid := range pids {
			if pid == 515151 {
				out[pid] = "/usr/local/bin/agy --hub --csrf_token=" + csrf
			}
		}
		return out
	}
	t.Cleanup(func() { probeDaemonCmdlines = origProbe })

	st := ProbeDaemonDir(cliDir)
	if !st.Running || st.PID != 515151 || st.HTTPSPort != 0 || st.HTTPPort != httpPort || st.LSVersion != "2.41.1" {
		t.Fatalf("unexpected ProbeDaemonDir status: %+v", st)
	}

	// Inspector.Scan must discover and verify the HTTP-only daemon candidate.
	insp := NewInspector(time.Hour)
	insp.lookupCmdlinesFn = probeDaemonCmdlines
	info := insp.Scan()
	if info == nil {
		t.Fatalf("expected HTTP-only daemon candidate to connect, got nil (reason=%s)", insp.LastFailureReason())
	}
	if info.Port != httpPort || info.UpstreamScheme() != "http" || info.Version != "2.41.1" {
		t.Fatalf("unexpected discovered instance: %+v", info)
	}
}
