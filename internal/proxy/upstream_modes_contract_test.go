package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

// TestThreeModeUpstreamHTTPContractMatrix exercises a single mock TLS upstream switched
// across all three supported host modes (Desktop, IDE, agy CLI) and locks the HTTP
// contracts of /gateway/status, /gateway/desktop/update, /gateway/models,
// /gateway/upstream/launch, and Desktop Web HandleDesktopIndex (/).
func TestThreeModeUpstreamHTTPContractMatrix(t *testing.T) {
	testutil.TempHome(t)
	ClearDesktopStaticCache()
	liveModels.invalidate()
	t.Cleanup(func() {
		ClearDesktopStaticCache()
		liveModels.invalidate()
	})

	type mockModeBehavior struct {
		voiceHealthStatus int
		desktopIndexCode  int
		updateCurrentVer  string
		updateLatestVer   string
		updateAvailable   bool
	}

	var (
		modeMu   sync.RWMutex
		behavior = mockModeBehavior{
			voiceHealthStatus: http.StatusOK,
			desktopIndexCode:  http.StatusOK,
			updateCurrentVer:  "2.36.0",
			updateLatestVer:   "2.36.0",
			updateAvailable:   false,
		}
	)
	setBehavior := func(b mockModeBehavior) {
		modeMu.Lock()
		behavior = b
		modeMu.Unlock()
	}

	const testCSRF = "matrix-csrf-secret-token"
	mockLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		modeMu.RLock()
		b := behavior
		modeMu.RUnlock()

		switch r.URL.Path {
		case "/voice/health":
			w.WriteHeader(b.voiceHealthStatus)
			if b.voiceHealthStatus == http.StatusOK {
				_, _ = w.Write([]byte(`{"ok":true}`))
			}
		case "/":
			if b.desktopIndexCode != http.StatusOK {
				http.Error(w, "not found", b.desktopIndexCode)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><title>Antigravity</title><link rel="icon" href="/icon.png" /><link href="https://fonts.googleapis.com/css2?family=Inter" rel="stylesheet" /><script>window.__APP_CONFIG__={"csrfToken":"old-token","productName":"antigravity"};</script></head><body><script src="/main.js"></script></body></html>`))
		case "/exa.language_server_pb.LanguageServerService/GetUpdateStatus":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status": map[string]interface{}{
					"currentVersion":  b.updateCurrentVer,
					"latestVersion":   b.updateLatestVer,
					"updateAvailable": b.updateAvailable,
				},
			})
		case "/exa.language_server_pb.LanguageServerService/GetAvailableModels":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"response": {
					"defaultAgentModelId": "gemini-4-neon-high",
					"agentModelSorts": [{"displayName": "Recommended", "groups": [{"modelIds": ["gemini-4-neon-high", "gemini-4-hydrogen-high", "claude-opus-5-5-high", "gemini-pro-orchestrator-neon"]}]}],
					"models": {
						"gemini-4-neon-high": {"displayName": "Gemini 4 Neon (High)", "model": "MODEL_PLACEHOLDER_M532", "modelProvider": "MODEL_PROVIDER_GOOGLE", "recommended": true, "supportsImages": true, "supportsThinking": true, "maxTokens": "1048576"},
						"gemini-4-hydrogen-high": {"displayName": "Gemini 4 Hydrogen (High)", "model": "MODEL_PLACEHOLDER_M525", "modelProvider": "MODEL_PROVIDER_GOOGLE", "recommended": true, "supportsImages": true, "supportsThinking": true, "maxTokens": 1048576},
						"claude-opus-5-5-high": {"displayName": "Claude Opus 5.5 (High)", "model": "MODEL_PLACEHOLDER_M402", "modelProvider": "MODEL_PROVIDER_ANTHROPIC", "recommended": true, "supportsImages": true, "supportsThinking": true, "maxTokens": 250000},
						"gemini-pro-orchestrator-neon": {"displayName": "Orchestrator (Neon)", "model": "MODEL_PLACEHOLDER_M537", "modelProvider": "MODEL_PROVIDER_GOOGLE", "recommended": true, "supportsImages": true, "supportsThinking": true}
					}
				}
			}`))
		case "/exa.language_server_pb.LanguageServerService/GetUserStatus":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"userStatus":{"email":"matrix@example.com","name":"Matrix User"}}`))
		case "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer mockLS.Close()

	u, err := url.Parse(mockLS.URL)
	if err != nil {
		t.Fatalf("parse mock url: %v", err)
	}
	port, _ := strconv.Atoi(u.Port())

	homeDir := filepath.Join(t.TempDir(), "home")
	fakeBinDir := filepath.Join(homeDir, "opt", "Antigravity", "resources", "bin")
	origLookup := lookupProcessDetails
	detailsByPID := map[int]inspector.ProcessDetails{
		3001: {
			ExecutablePath: filepath.Join(fakeBinDir, "language_server"),
			CommandLine:    filepath.Join(fakeBinDir, "language_server") + " --csrf_token=" + testCSRF,
			Version:        "2.36.0",
		},
		3002: {
			ExecutablePath: filepath.Join(fakeBinDir, "language_server"),
			CommandLine:    filepath.Join(fakeBinDir, "language_server") + " --ide_name=antigravity --csrf_token=" + testCSRF,
			Version:        "2.36.0",
		},
		3003: {
			ExecutablePath: filepath.Join(homeDir, "bin", "agy"),
			CommandLine:    filepath.Join(homeDir, "bin", "agy") + " --csrf_token=" + testCSRF + " remote-control serve",
			Version:        "1.5.22",
		},
	}
	lookupProcessDetails = func(pid int) inspector.ProcessDetails {
		return detailsByPID[pid]
	}
	t.Cleanup(func() { lookupProcessDetails = origLookup })

	type matrixCase struct {
		name              string
		info              inspector.InstanceInfo
		behavior          mockModeBehavior
		preferCLI         bool
		wantIsCLI         bool
		wantVoiceUnavail  bool
		wantRemoteCalls   int
		wantUpdateAvail   bool
		wantLatestVersion string
		wantLaunchTarget  string
		wantIndexStatus   int
		wantIndexRedirect string
	}

	cases := []matrixCase{
		{
			name: "Desktop",
			info: inspector.InstanceInfo{
				PID:        3001,
				Port:       port,
				CSRFToken:  testCSRF,
				IsHealthy:  true,
				Version:    "2.36.0",
				AppDataDir: filepath.Join(homeDir, ".gemini", "antigravity"),
				IsCLI:      false,
			},
			behavior: mockModeBehavior{
				voiceHealthStatus: http.StatusOK,
				desktopIndexCode:  http.StatusOK,
				updateCurrentVer:  "2.36.0",
				updateLatestVer:   "2.36.0",
				updateAvailable:   false,
			},
			preferCLI:         false,
			wantIsCLI:         false,
			wantVoiceUnavail:  false,
			wantRemoteCalls:   1,
			wantUpdateAvail:   true,
			wantLatestVersion: "2.37.0",
			wantLaunchTarget:  "desktop",
			wantIndexStatus:   http.StatusOK,
		},
		{
			name: "IDE",
			info: inspector.InstanceInfo{
				PID:        3002,
				Port:       port,
				CSRFToken:  testCSRF,
				IsHealthy:  true,
				Version:    "2.36.0",
				AppDataDir: filepath.Join(homeDir, ".gemini", "antigravity"),
				IsCLI:      false,
			},
			behavior: mockModeBehavior{
				voiceHealthStatus: http.StatusOK,
				desktopIndexCode:  http.StatusOK,
				updateCurrentVer:  "2.36.0",
				updateLatestVer:   "2.36.0",
				updateAvailable:   false,
			},
			preferCLI:         false,
			wantIsCLI:         false,
			wantVoiceUnavail:  false,
			wantRemoteCalls:   1,
			wantUpdateAvail:   true,
			wantLatestVersion: "2.37.0",
			wantLaunchTarget:  "desktop",
			wantIndexStatus:   http.StatusOK,
		},
		{
			name: "agy CLI",
			info: inspector.InstanceInfo{
				PID:        3003,
				Port:       port,
				CSRFToken:  testCSRF,
				IsHealthy:  true,
				Version:    "1.5.22",
				AppDataDir: filepath.Join(homeDir, ".gemini", "antigravity-cli"),
				IsCLI:      true,
			},
			behavior: mockModeBehavior{
				voiceHealthStatus: http.StatusNotFound,
				desktopIndexCode:  http.StatusNotFound,
				updateCurrentVer:  "1.5.22",
				updateLatestVer:   "",
				updateAvailable:   false,
			},
			preferCLI:         true,
			wantIsCLI:         true,
			wantVoiceUnavail:  true,
			wantRemoteCalls:   0,
			wantUpdateAvail:   false,
			wantLatestVersion: "",
			wantLaunchTarget:  "cli",
			wantIndexStatus:   http.StatusFound,
			wantIndexRedirect: "/?view=pwa",
		},
	}

	disc := &dynamicDiscoverer{}
	p := NewProxy(disc)
	defer p.Shutdown()
	p.SetGatewayIdentity("gw-matrix-1", "Matrix Host")
	p.SetDeviceIDResolver(func(r *http.Request) string {
		if v := r.Header.Get("X-Test-Device-Id"); v != "" {
			return v
		}
		return "paired-device-1"
	})

	allowRemote := true
	var remoteUpdateCalls atomic.Int32
	p.desktopRemoteUpdateCheckFn = func(ctx context.Context, curVer string, force bool) (string, error) {
		remoteUpdateCalls.Add(1)
		return "2.37.0", nil
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ClearDesktopStaticCache()
			liveModels.invalidate()
			p.invalidateDesktopRemoteUpdateCache()
			remoteUpdateCalls.Store(0)
			setBehavior(tc.behavior)

			var desktopLaunches atomic.Int32
			cliWaker := &stubCLIWaker{
				preferCLI: tc.preferCLI,
				status:    inspector.CLISupervisorStatus{State: inspector.CLISupervisorIdle},
			}
			p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{
				AllowRemoteLaunch: &allowRemote,
				CLISupervisor:     cliWaker,
			})
			p.upstreamLaunch.mu.Lock()
			p.upstreamLaunch.inFlight = false
			p.upstreamLaunch.lastLaunch = time.Time{}
			p.upstreamLaunch.lastTarget = ""
			p.upstreamLaunch.cooldown = 30 * time.Second
			p.upstreamLaunch.launchingWindow = 20 * time.Second
			p.upstreamLaunch.probeDelays = []time.Duration{5 * time.Millisecond}
			p.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
				return inspector.DesktopLaunchCapability{CanLaunch: true, AppPath: "/Applications/Antigravity.app"}
			}
			p.upstreamLaunch.launchDesktopFn = func(opts inspector.DesktopLaunchOptions) error {
				desktopLaunches.Add(1)
				return nil
			}
			p.upstreamLaunch.mu.Unlock()

			// Switch active upstream to this mode.
			disc.mu.Lock()
			infoCopy := tc.info
			disc.cur = &infoCopy
			disc.reason = inspector.ReasonNone
			disc.mu.Unlock()
			p.updateUpstream(tc.info)
			p.refreshCompatibility(tc.info)

			if gotCLI := p.IsCLIUpstream(); gotCLI != tc.wantIsCLI {
				t.Fatalf("IsCLIUpstream() = %v, want %v", gotCLI, tc.wantIsCLI)
			}

			// 1. GET /gateway/status (connected)
			statusRec := httptest.NewRecorder()
			p.ServeHTTP(statusRec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
			if statusRec.Code != http.StatusOK {
				t.Fatalf("GET /gateway/status = %d body=%s", statusRec.Code, statusRec.Body.String())
			}
			if strings.Contains(statusRec.Body.String(), testCSRF) {
				t.Fatalf("GET /gateway/status must never leak CSRF token")
			}
			var st GatewayStatus
			if err := json.Unmarshal(statusRec.Body.Bytes(), &st); err != nil {
				t.Fatalf("decode /gateway/status: %v", err)
			}
			if st.Status != "connected" || st.Upstream == nil || st.Upstream.Version != tc.info.Version {
				t.Fatalf("unexpected connected /gateway/status: %+v", st)
			}
			if st.Compat == nil || !st.Compat.CoreOK {
				t.Fatalf("expected CoreOK compatibility, got %+v", st.Compat)
			}
			hasVoiceUnavail := false
			for _, id := range st.Compat.Unavailable {
				if id == FeatureVoiceCall {
					hasVoiceUnavail = true
				}
			}
			if hasVoiceUnavail != tc.wantVoiceUnavail {
				t.Fatalf("compat voice_call unavailable=%v, want %v (unavailable=%v)", hasVoiceUnavail, tc.wantVoiceUnavail, st.Compat.Unavailable)
			}

			// 2. GET /gateway/desktop/update?refresh=1
			updRec := httptest.NewRecorder()
			p.ServeHTTP(updRec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/update?refresh=1", nil))
			if updRec.Code != http.StatusOK {
				t.Fatalf("GET /gateway/desktop/update = %d body=%s", updRec.Code, updRec.Body.String())
			}
			var upd struct {
				OK              bool   `json:"ok"`
				CurrentVersion  string `json:"currentVersion"`
				LatestVersion   string `json:"latestVersion"`
				UpdateAvailable bool   `json:"updateAvailable"`
			}
			if err := json.Unmarshal(updRec.Body.Bytes(), &upd); err != nil {
				t.Fatalf("decode /gateway/desktop/update: %v", err)
			}
			if int(remoteUpdateCalls.Load()) != tc.wantRemoteCalls {
				t.Fatalf("remote update manifest calls = %d, want %d", remoteUpdateCalls.Load(), tc.wantRemoteCalls)
			}
			if !upd.OK || upd.CurrentVersion != tc.info.Version || upd.LatestVersion != tc.wantLatestVersion || upd.UpdateAvailable != tc.wantUpdateAvail {
				t.Fatalf("unexpected /gateway/desktop/update response: %+v", upd)
			}

			// 3. GET /gateway/models?refresh=1
			modRec := httptest.NewRecorder()
			p.ServeHTTP(modRec, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
			if modRec.Code != http.StatusOK {
				t.Fatalf("GET /gateway/models = %d body=%s", modRec.Code, modRec.Body.String())
			}
			var modelsResp ModelsResponse
			if err := json.Unmarshal(modRec.Body.Bytes(), &modelsResp); err != nil {
				t.Fatalf("decode /gateway/models: %v", err)
			}
			if !modelsResp.Live || len(modelsResp.Models) < 3 {
				t.Fatalf("expected live models response, got live=%v count=%d", modelsResp.Live, len(modelsResp.Models))
			}
			if modelsResp.Defaults["gemini"] == "" || modelsResp.Defaults["claude"] == "" {
				t.Fatalf("expected populated provider defaults, got %+v", modelsResp.Defaults)
			}
			foundStringMaxTokens := false
			for _, m := range modelsResp.Models {
				if m.ID == "gemini-4-neon-high" && m.MaxTokens == 1048576 {
					foundStringMaxTokens = true
				}
			}
			if !foundStringMaxTokens {
				t.Fatalf("expected gemini-4-neon-high with maxTokens=1048576 decoded from JSON string, got %+v", modelsResp.Models)
			}

			// 4. Desktop Web HandleDesktopIndex (/)
			idxReq := httptest.NewRequest(http.MethodGet, "/", nil)
			idxRec := httptest.NewRecorder()
			p.HandleDesktopIndex(idxRec, idxReq)
			if idxRec.Code != tc.wantIndexStatus {
				t.Fatalf("HandleDesktopIndex status = %d, want %d (body=%s)", idxRec.Code, tc.wantIndexStatus, idxRec.Body.String())
			}
			if tc.wantIndexStatus == http.StatusFound {
				if loc := idxRec.Header().Get("Location"); loc != tc.wantIndexRedirect {
					t.Fatalf("HandleDesktopIndex redirect Location = %q, want %q", loc, tc.wantIndexRedirect)
				}
				// Verify 404 did NOT poison desktopIndexCacheHTML: if upstream later serves 200, index loads cleanly.
				setBehavior(mockModeBehavior{
					voiceHealthStatus: tc.behavior.voiceHealthStatus,
					desktopIndexCode:  http.StatusOK,
					updateCurrentVer:  tc.behavior.updateCurrentVer,
					updateLatestVer:   tc.behavior.updateLatestVer,
					updateAvailable:   tc.behavior.updateAvailable,
				})
				idxRec2 := httptest.NewRecorder()
				p.HandleDesktopIndex(idxRec2, httptest.NewRequest(http.MethodGet, "/", nil))
				if idxRec2.Code != http.StatusOK || !strings.Contains(idxRec2.Body.String(), "<title>Multigravity</title>") {
					t.Fatalf("expected uncached recovery after 404 redirect, got %d", idxRec2.Code)
				}
			} else {
				html := idxRec.Body.String()
				if !strings.Contains(html, "<title>Multigravity</title>") || !strings.Contains(html, `/gateway/desktop-bundle.js?v=`) || !strings.Contains(html, `"csrfToken":"`+testCSRF+`"`) {
					t.Fatalf("HandleDesktopIndex missing expected Multigravity rewrites")
				}
			}

			// 5. POST /gateway/upstream/launch (connected -> already_running)
			launchConnRec := httptest.NewRecorder()
			p.ServeHTTP(launchConnRec, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
			if launchConnRec.Code != http.StatusOK {
				t.Fatalf("connected POST /gateway/upstream/launch = %d body=%s", launchConnRec.Code, launchConnRec.Body.String())
			}
			var launchConnResp UpstreamLaunchResponse
			if err := json.Unmarshal(launchConnRec.Body.Bytes(), &launchConnResp); err != nil {
				t.Fatalf("decode connected launch resp: %v", err)
			}
			if !launchConnResp.OK || launchConnResp.Status != "already_running" {
				t.Fatalf("expected already_running when connected, got %+v", launchConnResp)
			}

			// 6. Disconnected state: /gateway/status launch capability + /gateway/upstream/launch dispatch
			disc.mu.Lock()
			disc.cur = nil
			disc.reason = inspector.ReasonAntigravityNotRunning
			disc.mu.Unlock()
			p.updateUpstream(inspector.InstanceInfo{IsHealthy: false, Port: 0})

			// Unpaired TrustLAN device must be rejected 403.
			lanReq := httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil)
			lanReq.Header.Set("X-Test-Device-Id", "lan-192.168.1.50")
			lanRec := httptest.NewRecorder()
			p.ServeHTTP(lanRec, lanReq)
			if lanRec.Code != http.StatusForbidden {
				t.Fatalf("unpaired lan POST /gateway/upstream/launch = %d, want 403", lanRec.Code)
			}

			// Disconnected /gateway/status must advertise exact launch_target for this mode.
			discStatusRec := httptest.NewRecorder()
			p.ServeHTTP(discStatusRec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
			var discSt GatewayStatus
			if err := json.Unmarshal(discStatusRec.Body.Bytes(), &discSt); err != nil {
				t.Fatalf("decode disconnected /gateway/status: %v", err)
			}
			if discSt.Status != "disconnected" || discSt.UpstreamReason != inspector.ReasonAntigravityNotRunning ||
				!discSt.CanLaunchUpstream || discSt.LaunchTarget != tc.wantLaunchTarget {
				t.Fatalf("unexpected disconnected /gateway/status: %+v (want target=%q)", discSt, tc.wantLaunchTarget)
			}

			// Paired POST /gateway/upstream/launch dispatches to desktop launcher vs CLISupervisor.
			launchRec := httptest.NewRecorder()
			p.ServeHTTP(launchRec, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
			if launchRec.Code != http.StatusAccepted {
				t.Fatalf("disconnected POST /gateway/upstream/launch = %d body=%s, want 202", launchRec.Code, launchRec.Body.String())
			}
			var launchResp UpstreamLaunchResponse
			if err := json.Unmarshal(launchRec.Body.Bytes(), &launchResp); err != nil {
				t.Fatalf("decode launch resp: %v", err)
			}
			if !launchResp.OK || launchResp.Status != "launching" || launchResp.Target != tc.wantLaunchTarget {
				t.Fatalf("unexpected launch response: %+v (want target=%q)", launchResp, tc.wantLaunchTarget)
			}
			if tc.wantLaunchTarget == "cli" {
				if cliWaker.wakeupCount() != 1 || desktopLaunches.Load() != 0 {
					t.Fatalf("CLI mode must wake CLISupervisor only (cli=%d, desktop=%d)", cliWaker.wakeupCount(), desktopLaunches.Load())
				}
			} else {
				if desktopLaunches.Load() != 1 || cliWaker.wakeupCount() != 0 {
					t.Fatalf("Desktop/IDE mode must launch desktop app only (desktop=%d, cli=%d)", desktopLaunches.Load(), cliWaker.wakeupCount())
				}
			}
		})
	}
}
