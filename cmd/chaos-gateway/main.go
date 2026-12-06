package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"antigravity-mobile/web"
)

const (
	defaultChaosCode  = "CHAOS-000000"
	defaultChaosToken = "chaos-device-token-multigravity-stress-001"
	defaultDeviceID   = "chaos-dev-001"
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// ChaosStats tracks live telemetry for test oracles.
type ChaosStats struct {
	TotalRequests     int64 `json:"totalRequests"`
	InjectedHTTPError int64 `json:"injectedHttpErrors"`
	InjectedCorrupt   int64 `json:"injectedCorruptJson"`
	Injected401       int64 `json:"injected401"`
	WSDrops           int64 `json:"wsDrops"`
	ActiveEventsWS    int64 `json:"activeEventsWs"`
	ActiveStreamWS    int64 `json:"activeStreamWs"`
	MessagesSent      int64 `json:"messagesSent"`
}

// ChaosServer is a controllable Multigravity mock gateway for high-intensity
// Web, iOS Simulator, and Android Emulator boundary & stability testing.
type ChaosServer struct {
	mu           sync.RWMutex
	pairCode     string
	validToken   string
	baseURL      string
	seed         int64
	rng          *rand.Rand
	faults       FaultConfig
	projects     []ChaosProject
	convs        []*ChaosConversation
	convByID     map[string]*ChaosConversation
	drafts       map[string]map[string]any
	rev          uint64
	streamRev    uint64
	eventClients map[*wsClient]struct{}
	streamConns  map[*wsClient]string // client -> cascadeId
	stats        ChaosStats
	nextID       int
}

type wsClient struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (c *wsClient) writeJSON(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.conn.WriteJSON(v)
}

func (c *wsClient) closeNow() {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.Close()
}

// NewChaosServer initializes a ChaosServer with the requested initial scenario.
func NewChaosServer(scenario, pairCode, baseURL string, seed int64) *ChaosServer {
	if pairCode == "" {
		pairCode = defaultChaosCode
	}
	if seed == 0 {
		seed = 42
	}
	s := &ChaosServer{
		pairCode:     pairCode,
		validToken:   defaultChaosToken,
		baseURL:      baseURL,
		seed:         seed,
		rng:          rand.New(rand.NewSource(seed)),
		drafts:       make(map[string]map[string]any),
		eventClients: make(map[*wsClient]struct{}),
		streamConns:  make(map[*wsClient]string),
		rev:          1,
		streamRev:    1,
		nextID:       1000,
	}
	s.applyScenarioLocked(scenario, seed)
	return s
}

func (s *ChaosServer) applyScenarioLocked(name string, seed int64) {
	if seed != 0 {
		s.seed = seed
		s.rng = rand.New(rand.NewSource(seed))
	}
	projects, convs, cfg := buildScenario(name, s.seed)
	s.projects = projects
	s.convs = convs
	s.convByID = make(map[string]*ChaosConversation, len(convs))
	for _, c := range convs {
		s.convByID[c.ID] = c
	}
	s.faults = cfg
	s.rev++
}

func (s *ChaosServer) Handler() http.Handler {
	mux := http.NewServeMux()
	webHandler := web.Handler()

	// Chaos control plane (never auth-gated, never fault-injected)
	mux.HandleFunc("/_chaos/state", s.handleChaosState)
	mux.HandleFunc("/_chaos/scenario", s.handleChaosScenario)
	mux.HandleFunc("/_chaos/faults", s.handleChaosFaults)
	mux.HandleFunc("/_chaos/reset", s.handleChaosReset)
	mux.HandleFunc("/_chaos/trigger", s.handleChaosTrigger)

	// Health & Version
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "chaos": true})
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ready": true, "chaos": true})
	})
	mux.HandleFunc("/api/v1/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"version": "1.3.2-chaos", "gateway": "multigravity-chaos"})
	})

	// Auth & Pairing
	mux.HandleFunc("/api/v1/auth/pair", s.handlePair)
	mux.HandleFunc("/api/v1/auth/unpair", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/v1/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/v1/auth/endpoints", s.handleEndpoints)
	mux.HandleFunc("/api/v1/auth/ws-ticket", s.handleWSTicket)
	mux.HandleFunc("/api/v1/devices", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"devices": []map[string]any{{"device_id": defaultDeviceID, "device_name": "Chaos Client", "platform": "test"}},
		})
	})
	mux.HandleFunc("/api/v1/device/push-token", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true})
	})

	// WebSocket channels
	mux.HandleFunc("/gateway/events", s.handleEventsWS)
	mux.HandleFunc("/gateway/cascade/stream", s.handleStreamWS)

	// Gateway REST & RPC APIs (protected + chaos fault injectable)
	mux.HandleFunc("/gateway/", s.withChaos(s.handleGatewayREST))
	mux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/", s.withChaos(s.handleLanguageServerRPC))
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/", s.withChaos(s.handleLanguageServerRPC))
	mux.HandleFunc("/api/v1/cockpit/", s.withChaos(s.handleCockpit))
	mux.HandleFunc("/api/v1/files/", s.withChaos(s.handleFiles))
	mux.HandleFunc("/api/v1/attachments", s.withChaos(s.handleAttachments))
	mux.HandleFunc("/api/v1/attachments/", s.withChaos(s.handleAttachments))

	// Web PWA static files
	mux.HandleFunc("/pwa", func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		webHandler.ServeHTTP(w, r2)
	})
	mux.Handle("/", webHandler)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&s.stats.TotalRequests, 1)
		// CORS headers for convenient cross-origin Playwright / debugging
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Device-Token, X-Client-Message-Id, X-Cascade-Id, X-File-Name")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, HEAD")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *ChaosServer) isAuthorized(r *http.Request) bool {
	if tok := strings.TrimSpace(r.Header.Get("X-Device-Token")); tok != "" && tok == s.validToken {
		return true
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(auth, "Bearer ") {
		if strings.TrimSpace(strings.TrimPrefix(auth, "Bearer ")) == s.validToken {
			return true
		}
	}
	if c, err := r.Cookie("agy_dt"); err == nil && c.Value == s.validToken {
		return true
	}
	if q := r.URL.Query().Get("token"); q == s.validToken {
		return true
	}
	if q := r.URL.Query().Get("ticket"); strings.HasPrefix(q, "chaos-ticket-") {
		return true
	}
	return false
}

func (s *ChaosServer) withChaos(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Auth check
		if !s.isAuthorized(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}

		// Snapshot fault knobs
		s.mu.Lock()
		f := s.faults
		trigger401 := false
		if f.AuthExpireOnce {
			s.faults.AuthExpireOnce = false
			trigger401 = true
		}
		var rollErr, rollCorrupt float64
		var extraLatency int
		if f.ErrorRate > 0 {
			rollErr = s.rng.Float64()
		}
		if f.CorruptJSONRate > 0 {
			rollCorrupt = s.rng.Float64()
		}
		if f.JitterMs > 0 {
			extraLatency = s.rng.Intn(f.JitterMs + 1)
		}
		s.mu.Unlock()

		// Artificial latency
		if delay := f.LatencyMs + extraLatency; delay > 0 {
			select {
			case <-time.After(time.Duration(delay) * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}

		// One-shot 401 expiry injection
		if trigger401 {
			atomic.AddInt64(&s.stats.Injected401, 1)
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "token_expired_chaos"})
			return
		}

		// Random 502 / 503 / 429 injection (skip status endpoint so link indicator can still stabilize when needed)
		if f.ErrorRate > 0 && rollErr < f.ErrorRate && r.URL.Path != "/gateway/status" {
			atomic.AddInt64(&s.stats.InjectedHTTPError, 1)
			codes := []int{http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusTooManyRequests}
			code := codes[int(rollErr*1000)%len(codes)]
			w.Header().Set("X-Mgy-Error", "chaos_injected_error")
			writeJSON(w, code, map[string]any{"error": "chaos injected fault", "status": code})
			return
		}

		// Truncated / malformed JSON injection
		if f.CorruptJSONRate > 0 && rollCorrupt < f.CorruptJSONRate && r.URL.Path != "/gateway/status" {
			atomic.AddInt64(&s.stats.InjectedCorrupt, 1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"cascadeId":"broken","messages":[{"id":"m1","text":"trun`))
			return
		}

		next(w, r)
	}
}

// ---- Auth Handlers ----

func (s *ChaosServer) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		PairingCode string `json:"pairing_code"`
		DeviceName  string `json:"device_name"`
		Platform    string `json:"platform"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	code := strings.TrimSpace(req.PairingCode)
	if code == "" || (!strings.EqualFold(code, s.pairCode) && code != "000000") {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid pairing code"})
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "agy_dt",
		Value:    s.validToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400 * 30,
	})

	base := s.effectiveBaseURL(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"device_id":    defaultDeviceID,
		"device_token": s.validToken,
		"os":           "darwin",
		"platform":     "darwin",
		"gateway_id":   "gw-chaos-local-01",
		"gateway_name": "Multigravity Chaos Gateway",
		"endpoints": []map[string]any{
			{"type": "lan", "url": base},
		},
	})
}

func (s *ChaosServer) handleEndpoints(w http.ResponseWriter, r *http.Request) {
	base := s.effectiveBaseURL(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"endpoints": []map[string]any{{"type": "lan", "url": base}},
	})
}

func (s *ChaosServer) handleWSTicket(w http.ResponseWriter, r *http.Request) {
	if !s.isAuthorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ticket":     fmt.Sprintf("chaos-ticket-%d", time.Now().UnixNano()),
		"expires_in": 60,
	})
}

func (s *ChaosServer) effectiveBaseURL(r *http.Request) string {
	if s.baseURL != "" {
		return strings.TrimRight(s.baseURL, "/")
	}
	host := r.Host
	if host == "" {
		host = "127.0.0.1:58999"
	}
	return "http://" + host
}

// ---- Control Plane (/_chaos/*) ----

func (s *ChaosServer) handleChaosState(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	f := s.faults
	convCount := len(s.convs)
	projCount := len(s.projects)
	rev := s.rev
	s.mu.RUnlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"scenario":          f.Scenario,
		"faults":            f,
		"conversationCount": convCount,
		"projectCount":      projCount,
		"rev":               rev,
		"stats": ChaosStats{
			TotalRequests:     atomic.LoadInt64(&s.stats.TotalRequests),
			InjectedHTTPError: atomic.LoadInt64(&s.stats.InjectedHTTPError),
			InjectedCorrupt:   atomic.LoadInt64(&s.stats.InjectedCorrupt),
			Injected401:       atomic.LoadInt64(&s.stats.Injected401),
			WSDrops:           atomic.LoadInt64(&s.stats.WSDrops),
			ActiveEventsWS:    atomic.LoadInt64(&s.stats.ActiveEventsWS),
			ActiveStreamWS:    atomic.LoadInt64(&s.stats.ActiveStreamWS),
			MessagesSent:      atomic.LoadInt64(&s.stats.MessagesSent),
		},
	})
}

func (s *ChaosServer) handleChaosScenario(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scenario string `json:"scenario"`
		Seed     int64  `json:"seed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	s.mu.Lock()
	s.applyScenarioLocked(req.Scenario, req.Seed)
	rev := s.rev
	convCount := len(s.convs)
	f := s.faults
	s.mu.Unlock()

	s.broadcastEvent(map[string]any{
		"type":    "changed",
		"rev":     rev,
		"ts":      time.Now().UnixMilli(),
		"desktop": "ok",
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"scenario":          f.Scenario,
		"faults":            f,
		"conversationCount": convCount,
		"rev":               rev,
	})
}

func (s *ChaosServer) handleChaosFaults(w http.ResponseWriter, r *http.Request) {
	var patch map[string]any
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	s.mu.Lock()
	if v, ok := patch["errorRate"].(float64); ok {
		s.faults.ErrorRate = v
	}
	if v, ok := patch["latencyMs"].(float64); ok {
		s.faults.LatencyMs = int(v)
	}
	if v, ok := patch["jitterMs"].(float64); ok {
		s.faults.JitterMs = int(v)
	}
	if v, ok := patch["corruptJsonRate"].(float64); ok {
		s.faults.CorruptJSONRate = v
	}
	if v, ok := patch["wsDropIntervalMs"].(float64); ok {
		s.faults.WSDropIntervalMs = int(v)
	}
	if v, ok := patch["wsBlackhole"].(bool); ok {
		s.faults.WSBlackhole = v
	}
	if v, ok := patch["streamBurstHz"].(float64); ok {
		s.faults.StreamBurstHz = int(v)
	}
	if v, ok := patch["outOfOrderDelta"].(bool); ok {
		s.faults.OutOfOrderDelta = v
	}
	if v, ok := patch["authExpireOnce"].(bool); ok {
		s.faults.AuthExpireOnce = v
	}
	if v, ok := patch["searchTorture"].(bool); ok {
		s.faults.SearchTorture = v
	}
	f := s.faults
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "faults": f})
}

func (s *ChaosServer) handleChaosReset(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.applyScenarioLocked("baseline", s.seed)
	s.drafts = make(map[string]map[string]any)
	s.mu.Unlock()
	atomic.StoreInt64(&s.stats.InjectedHTTPError, 0)
	atomic.StoreInt64(&s.stats.InjectedCorrupt, 0)
	atomic.StoreInt64(&s.stats.Injected401, 0)
	atomic.StoreInt64(&s.stats.WSDrops, 0)
	atomic.StoreInt64(&s.stats.MessagesSent, 0)
	s.broadcastEvent(map[string]any{"type": "changed", "rev": s.bumpRev(), "ts": time.Now().UnixMilli(), "desktop": "ok"})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scenario": "baseline"})
}

func (s *ChaosServer) handleChaosTrigger(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action    string `json:"action"`
		CascadeID string `json:"cascadeId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	switch req.Action {
	case "drop_all_ws":
		dropped := s.dropAllWS()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dropped": dropped})
	case "broadcast_changed":
		rev := s.bumpRev()
		s.broadcastEvent(map[string]any{"type": "changed", "rev": rev, "ts": time.Now().UnixMilli(), "desktop": "ok"})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rev": rev})
	case "broadcast_draft_conflict":
		rev := s.bumpRev()
		cid := req.CascadeID
		if cid == "" {
			cid = "chaos-conv-1"
		}
		s.broadcastEvent(map[string]any{
			"type": "drafts_changed",
			"rev":  rev,
			"ts":   time.Now().UnixMilli(),
			"draft": map[string]any{
				"scopeKey":      "conv:" + cid,
				"text":          fmt.Sprintf("Remote conflicting draft update at rev %d", rev),
				"rev":           rev,
				"updatedAtMs":   time.Now().UnixMilli(),
				"sourceDevice":  "chaos-remote-peer",
				"clientNonce":   fmt.Sprintf("nonce-%d", rev),
				"attachmentIds": []string{},
			},
		})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rev": rev})
	case "broadcast_account_switch":
		rev := s.bumpRev()
		s.broadcastEvent(map[string]any{
			"type": "account_switched",
			"rev":  rev,
			"ts":   time.Now().UnixMilli(),
			"account": map[string]any{
				"email":  "chaos-alt@example.test",
				"epoch":  rev,
				"reason": "chaos_stress_trigger",
			},
		})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rev": rev})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown trigger action"})
	}
}

// ---- Gateway REST Handlers ----

func (s *ChaosServer) handleGatewayREST(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case path == "/gateway/status":
		s.mu.RLock()
		firstID, firstTitle := "", ""
		if len(s.convs) > 0 {
			firstID = s.convs[0].ID
			firstTitle = s.convs[0].Title
		}
		s.mu.RUnlock()
		resp := map[string]any{
			"status":                "connected",
			"os":                    "darwin",
			"platform":              "macOS (Chaos Stress Gateway)",
			"usedInterface":         "ChaosLoopback",
			"connectionDescription": "Multigravity Chaos Mock Gateway",
			"upstream": map[string]any{
				"pid":        99999,
				"port":       65020,
				"is_healthy": true,
				"version":    "2.38.0",
			},
			"compat": map[string]any{
				"version":     "2.38.0",
				"checked":     true,
				"coreOk":      true,
				"unavailable": []string{},
				"missingRpcs": []string{},
			},
		}
		if firstID != "" {
			resp["unified_cursor"] = map[string]any{
				"cascade_id": firstID,
				"title":      firstTitle,
				"source":     "desktop",
				"updated_at": time.Now().UTC().Format(time.RFC3339),
			}
		}
		writeJSON(w, http.StatusOK, resp)

	case path == "/gateway/models":
		writeJSON(w, http.StatusOK, map[string]any{
			"models": []map[string]any{
				{"id": "gemini-4-neon-xhigh", "name": "Gemini 4 Neon (XHigh)", "provider": "gemini", "enum": "MODEL_PLACEHOLDER_M535", "supportsImages": true, "thinking": true, "tag": "New"},
				{"id": "gemini-4-neon-high", "name": "Gemini 4 Neon (High)", "provider": "gemini", "enum": "MODEL_PLACEHOLDER_M532", "supportsImages": true, "thinking": true, "tag": "New"},
				{"id": "gemini-4-hydrogen-high", "name": "Gemini 4 Hydrogen (High)", "provider": "gemini", "enum": "MODEL_PLACEHOLDER_M525", "supportsImages": true, "thinking": true},
				{"id": "claude-opus-5-5-high", "name": "Claude Opus 5.5 (High)", "provider": "claude", "enum": "MODEL_PLACEHOLDER_M407", "supportsImages": true, "thinking": true},
			},
			"activeModel": "gemini-4-neon-high",
		})

	case path == "/gateway/model-preferences":
		writeJSON(w, http.StatusOK, map[string]any{"preferences": map[string]any{}})

	case path == "/gateway/projects":
		s.mu.RLock()
		out := make([]map[string]any, 0, len(s.projects))
		for _, p := range s.projects {
			cnt := 0
			for _, c := range s.convs {
				if c.WorkspaceURI == p.WorkspaceURI {
					cnt++
				}
			}
			out = append(out, map[string]any{
				"id":                p.ID,
				"name":              p.Name,
				"path":              p.Path,
				"workspaceUri":      p.WorkspaceURI,
				"gitBranch":         p.GitBranch,
				"conversationCount": cnt,
			})
		}
		s.mu.RUnlock()
		writeJSON(w, http.StatusOK, out)

	case path == "/gateway/cascade/messages":
		s.handleCascadeMessages(w, r)

	case path == "/gateway/cascade/steps":
		s.handleCascadeSteps(w, r)

	case path == "/gateway/cascade/new":
		s.handleCascadeNew(w, r)

	case path == "/gateway/cascade/interaction":
		s.handleCascadeInteraction(w, r)

	case path == "/gateway/drafts":
		s.handleDrafts(w, r)

	case path == "/gateway/slash-commands":
		writeJSON(w, http.StatusOK, map[string]any{
			"commands": []map[string]any{
				{"name": "plan", "description": "Plan before coding", "kind": "system"},
				{"name": "compact", "description": "Compact context", "kind": "system"},
				{"name": "swarm", "description": "Multi-agent swarm", "kind": "system"},
			},
		})

	case path == "/gateway/permissions" || path == "/gateway/cascade/permissions":
		writeJSON(w, http.StatusOK, map[string]any{"mode": "default", "preset": "sandbox"})

	case path == "/gateway/plugins":
		writeJSON(w, http.StatusOK, map[string]any{"plugins": []any{}, "providers": []any{}})

	case path == "/gateway/automations":
		writeJSON(w, http.StatusOK, map[string]any{"automations": []any{}, "events": []any{}})

	case path == "/gateway/workflow-templates":
		writeJSON(w, http.StatusOK, map[string]any{"templates": []any{}})

	case path == "/gateway/launchpad-shortcuts":
		writeJSON(w, http.StatusOK, map[string]any{"shortcuts": []any{}})

	case path == "/gateway/tasks/background":
		writeJSON(w, http.StatusOK, map[string]any{"tasks": []any{}})

	case path == "/gateway/git/status":
		writeJSON(w, http.StatusOK, map[string]any{
			"branch": "main",
			"dirty":  false,
			"files":  []any{},
		})

	case path == "/gateway/swarm":
		writeJSON(w, http.StatusOK, map[string]any{"active": false, "members": []any{}, "messages": []any{}})

	case path == "/gateway/ui-preferences":
		writeJSON(w, http.StatusOK, map[string]any{"rev": 1, "preferences": map[string]any{}})

	case path == "/gateway/conversation-order":
		writeJSON(w, http.StatusOK, map[string]any{"rev": 1, "order": []string{}})

	case path == "/gateway/hub/status":
		writeJSON(w, http.StatusOK, map[string]any{"mode": "standalone", "nodes": []any{}})

	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func (s *ChaosServer) handleCascadeMessages(w http.ResponseWriter, r *http.Request) {
	cid := r.URL.Query().Get("cascadeId")
	if cid == "" {
		cid = r.URL.Query().Get("cascade_id")
	}
	s.mu.RLock()
	c, ok := s.convByID[cid]
	if !ok {
		s.mu.RUnlock()
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "conversation not found"})
		return
	}
	slowDelay := c.SlowDelayMs
	s.mu.RUnlock()

	if slowDelay > 0 {
		select {
		case <-time.After(time.Duration(slowDelay) * time.Millisecond):
		case <-r.Context().Done():
			return
		}
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 30
	}
	offsetStr := r.URL.Query().Get("offset")

	s.mu.RLock()
	c, ok = s.convByID[cid]
	if !ok {
		s.mu.RUnlock()
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "conversation not found"})
		return
	}
	if strings.EqualFold(r.URL.Query().Get("fields"), "meta") {
		resp := map[string]any{
			"cascadeId":        c.ID,
			"status":           c.Status,
			"title":            c.Title,
			"totalSteps":       len(c.Messages),
			"lastModifiedTime": c.LastModified.Format(time.RFC3339),
			"turnOutline":      buildTurnOutline(c),
		}
		s.mu.RUnlock()
		writeJSON(w, http.StatusOK, resp)
		return
	}

	total := len(c.Messages)
	end := total
	if offsetStr != "" {
		if parsed, err := strconv.Atoi(offsetStr); err == nil && parsed >= 0 && parsed <= total {
			end = parsed
		}
	}
	start := max(0, end-limit)
	slice := append([]ChaosMessage(nil), c.Messages[start:end]...)
	resp := map[string]any{
		"cascadeId":              c.ID,
		"title":                  c.Title,
		"status":                 c.Status,
		"hasError":               c.HasError,
		"errorMessage":           c.ErrorMessage,
		"duration":               "4.2s",
		"totalSteps":             total,
		"totalTools":             3,
		"totalMessages":          total,
		"hasMore":                start > 0,
		"nextOffset":             start,
		"workspaceUri":           c.WorkspaceURI,
		"canProceed":             c.CanProceed,
		"runningTasks":           nonNilSlice(c.RunningTasks),
		"queuedMessages":         nonNilSlice(c.QueuedMessages),
		"activeModel":            c.ModelID,
		"activeModelName":        c.ModelName,
		"modelDisplayName":       c.ModelName,
		"desktopActiveModel":     c.ModelID,
		"desktopActiveModelName": c.ModelName,
		"startedAt":              c.StartedAt,
		"messages":               slice,
		"turnOutline":            buildTurnOutline(c),
	}
	if c.PendingInteraction != nil {
		resp["pendingInteraction"] = c.PendingInteraction
	}
	if c.ActiveFocus != "" {
		resp["activeFocus"] = c.ActiveFocus
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, resp)
}

func (s *ChaosServer) handleCascadeSteps(w http.ResponseWriter, r *http.Request) {
	cid := r.URL.Query().Get("cascadeId")
	s.mu.RLock()
	c, ok := s.convByID[cid]
	if !ok {
		s.mu.RUnlock()
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "conversation not found"})
		return
	}
	steps := buildTrajectorySteps(c)
	s.mu.RUnlock()

	total := len(steps)
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 120
	}
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := min(total, offset+limit)
	writeJSON(w, http.StatusOK, map[string]any{
		"cascadeId":    cid,
		"steps":        steps[offset:end],
		"offset":       offset,
		"totalSteps":   total,
		"hasMoreSteps": offset > 0,
	})
}

func (s *ChaosServer) handleCascadeNew(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Workspace    string `json:"workspace"`
		WorkspaceURI string `json:"workspaceUri"`
		Model        string `json:"model"`
		Prompt       string `json:"prompt"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	ws := body.WorkspaceURI
	if ws == "" {
		ws = body.Workspace
	}
	s.mu.Lock()
	s.nextID++
	cid := fmt.Sprintf("chaos-new-%d", s.nextID)
	now := time.Now().UTC()
	title := strings.TrimSpace(body.Prompt)
	if title == "" {
		title = "New Chaos Session " + strconv.Itoa(s.nextID)
	}
	if len([]rune(title)) > 48 {
		title = string([]rune(title)[:48]) + "…"
	}
	c := &ChaosConversation{
		ID:            cid,
		Title:         title,
		WorkspaceURI:  ws,
		WorkspaceName: "antigravity-mobile",
		Status:        "CASCADE_RUN_STATUS_IDLE",
		ModelID:       "gemini-4-neon-high",
		ModelName:     "Gemini 4 Neon (High)",
		StartedAt:     now.Format(time.RFC3339),
		LastModified:  now,
		Messages:      []ChaosMessage{},
	}
	if strings.TrimSpace(body.Prompt) != "" {
		c.Messages = append(c.Messages, ChaosMessage{
			ID:        cid + "-u0",
			Type:      "user",
			Role:      "user",
			Text:      body.Prompt,
			Content:   body.Prompt,
			StepIndex: 0,
			Timestamp: now.Format(time.RFC3339),
		}, ChaosMessage{
			ID:        cid + "-a1",
			Type:      "agent",
			Role:      "assistant",
			Text:      "Chaos gateway acknowledged prompt: `" + body.Prompt + "`",
			Content:   "Chaos gateway acknowledged prompt: `" + body.Prompt + "`",
			StepIndex: 1,
			Timestamp: now.Add(time.Second).Format(time.RFC3339),
			Model:     c.ModelID,
			ModelName: c.ModelName,
		})
	}
	s.convs = append([]*ChaosConversation{c}, s.convs...)
	s.convByID[cid] = c
	rev := s.rev + 1
	s.rev = rev
	s.mu.Unlock()

	s.broadcastEvent(map[string]any{"type": "changed", "rev": rev, "ts": time.Now().UnixMilli(), "desktop": "ok"})
	writeJSON(w, http.StatusOK, map[string]any{"cascadeId": cid})
}

func (s *ChaosServer) handleCascadeInteraction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CascadeID string `json:"cascadeId"`
		Allow     *bool  `json:"allow"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.mu.Lock()
	if c, ok := s.convByID[body.CascadeID]; ok {
		c.PendingInteraction = nil
		c.Status = "CASCADE_RUN_STATUS_IDLE"
		c.LastModified = time.Now().UTC()
		c.Messages = append(c.Messages, ChaosMessage{
			ID:        fmt.Sprintf("%s-int-%d", c.ID, len(c.Messages)),
			Type:      "agent",
			Role:      "assistant",
			Text:      "Interaction resolved in chaos gateway.",
			Content:   "Interaction resolved in chaos gateway.",
			StepIndex: len(c.Messages),
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Model:     c.ModelID,
			ModelName: c.ModelName,
		})
		s.rev++
	}
	rev := s.rev
	s.mu.Unlock()
	s.broadcastEvent(map[string]any{"type": "changed", "rev": rev, "ts": time.Now().UnixMilli(), "desktop": "ok"})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *ChaosServer) handleDrafts(w http.ResponseWriter, r *http.Request) {
	nowMs := time.Now().UnixMilli()
	switch r.Method {
	case http.MethodGet:
		scopeParam := strings.TrimSpace(r.URL.Query().Get("scopeKey"))
		s.mu.RLock()
		rev := s.rev
		if scopeParam != "" {
			d := s.drafts[scopeParam]
			s.mu.RUnlock()
			writeJSON(w, http.StatusOK, map[string]any{
				"globalRev":             rev,
				"rev":                   rev,
				"serverTimeMs":          nowMs,
				"cloudDraftSend":        true,
				"btwMediaAttachmentIds": true,
				"draft":                 d,
			})
			return
		}
		items := make(map[string]map[string]any, len(s.drafts))
		for k, v := range s.drafts {
			items[k] = v
		}
		s.mu.RUnlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"globalRev":             rev,
			"rev":                   rev,
			"serverTimeMs":          nowMs,
			"cloudDraftSend":        true,
			"btwMediaAttachmentIds": true,
			"drafts":                items,
		})
	case http.MethodPut, http.MethodPost:
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body == nil {
			body = map[string]any{}
		}
		scope, _ := body["scopeKey"].(string)
		if scope == "" {
			scope = "default"
		}
		s.mu.Lock()
		s.rev++
		body["scopeKey"] = scope
		body["rev"] = s.rev
		body["globalRev"] = s.rev
		body["updatedAtMs"] = nowMs
		s.drafts[scope] = body
		rev := s.rev
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"globalRev":    rev,
			"rev":          rev,
			"serverTimeMs": nowMs,
			"draft":        body,
		})
	case http.MethodDelete:
		scope := r.URL.Query().Get("scopeKey")
		s.mu.Lock()
		delete(s.drafts, scope)
		s.rev++
		rev := s.rev
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"globalRev":    rev,
			"rev":          rev,
			"serverTimeMs": nowMs,
		})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// ---- ConnectRPC LanguageServerService Handlers ----

func (s *ChaosServer) handleLanguageServerRPC(w http.ResponseWriter, r *http.Request) {
	rpc := r.URL.Path
	if idx := strings.LastIndex(rpc, "/"); idx >= 0 {
		rpc = rpc[idx+1:]
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	var obj map[string]any
	_ = json.Unmarshal(raw, &obj)

	switch rpc {
	case "GetAllCascadeTrajectories":
		s.mu.RLock()
		summaries := make(map[string]any, len(s.convs))
		for _, c := range s.convs {
			ann := map[string]any{
				"title":          c.Title,
				"markedAsUnread": c.Unread,
			}
			if c.Pinned {
				ann["pinned"] = true
			}
			entry := map[string]any{
				"trajectoryId":     c.ID,
				"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_CASCADE",
				"summary":          c.Title,
				"status":           c.Status,
				"stepCount":        len(c.Messages),
				"createdTime":      c.StartedAt,
				"lastModifiedTime": c.LastModified.Format(time.RFC3339),
				"workspaceName":    c.WorkspaceName,
				"annotations":      ann,
				"needsInput":       c.PendingInteraction != nil,
				"hasError":         c.HasError,
			}
			if c.WorkspaceURI != "" {
				entry["trajectoryMetadata"] = map[string]any{
					"createdAt":     c.StartedAt,
					"workspaceUris": []string{c.WorkspaceURI},
				}
				entry["workspaces"] = []map[string]any{
					{"workspaceFolderAbsoluteUri": c.WorkspaceURI},
				}
			}
			if c.ErrorMessage != "" {
				entry["errorMessage"] = c.ErrorMessage
			}
			if c.InjectEdgeNulls {
				entry["unknownFutureField"] = map[string]any{"nested": []any{1, nil, "ok"}}
				entry["summary"] = nil
			}
			summaries[c.ID] = entry
		}
		s.mu.RUnlock()
		writeJSON(w, http.StatusOK, map[string]any{"trajectorySummaries": summaries})

	case "SendUserCascadeMessage":
		cid, _ := obj["cascadeId"].(string)
		text := extractUserText(obj)
		atomic.AddInt64(&s.stats.MessagesSent, 1)
		s.mu.Lock()
		c, ok := s.convByID[cid]
		if ok {
			now := time.Now().UTC()
			c.Messages = append(c.Messages, ChaosMessage{
				ID:        fmt.Sprintf("%s-u-%d", cid, len(c.Messages)),
				Type:      "user",
				Role:      "user",
				Text:      text,
				Content:   text,
				StepIndex: len(c.Messages),
				Timestamp: now.Format(time.RFC3339),
			})
			c.Messages = append(c.Messages, ChaosMessage{
				ID:        fmt.Sprintf("%s-a-%d", cid, len(c.Messages)),
				Type:      "agent",
				Role:      "assistant",
				Text:      fmt.Sprintf("Echo [%d]: %s", len(c.Messages), text),
				Content:   fmt.Sprintf("Echo [%d]: %s", len(c.Messages), text),
				StepIndex: len(c.Messages),
				Timestamp: now.Add(200 * time.Millisecond).Format(time.RFC3339),
				Model:     c.ModelID,
				ModelName: c.ModelName,
			})
			c.LastModified = now
			s.rev++
		}
		rev := s.rev
		s.mu.Unlock()
		s.broadcastEvent(map[string]any{"type": "changed", "rev": rev, "ts": time.Now().UnixMilli(), "desktop": "ok"})
		writeJSON(w, http.StatusOK, map[string]any{})

	case "CancelCascadeInvocation":
		cid, _ := obj["cascadeId"].(string)
		s.mu.Lock()
		if c, ok := s.convByID[cid]; ok {
			c.Status = "CASCADE_RUN_STATUS_IDLE"
			c.ActiveFocus = ""
			s.rev++
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{})

	case "DeleteCascadeTrajectory":
		cid, _ := obj["cascadeId"].(string)
		s.mu.Lock()
		delete(s.convByID, cid)
		filtered := s.convs[:0]
		for _, c := range s.convs {
			if c.ID != cid {
				filtered = append(filtered, c)
			}
		}
		s.convs = filtered
		s.rev++
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{})

	case "UpdateConversationAnnotations":
		cid, _ := obj["cascadeId"].(string)
		ann, _ := obj["annotations"].(map[string]any)
		s.mu.Lock()
		if c, ok := s.convByID[cid]; ok && ann != nil {
			if t, ok := ann["title"].(string); ok {
				c.Title = t
			}
			if u, ok := ann["markedAsUnread"].(bool); ok {
				c.Unread = u
			}
			if p, ok := ann["pinned"].(bool); ok {
				c.Pinned = p
			}
			s.rev++
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{})

	case "SearchConversations":
		q, _ := obj["query"].(string)
		q = strings.TrimSpace(q)
		s.mu.RLock()
		torture := s.faults.SearchTorture
		results := make([]map[string]any, 0, 32)
		if q != "" {
			qLower := strings.ToLower(q)
			for _, c := range s.convs {
				if strings.Contains(strings.ToLower(c.Title), qLower) || strings.Contains(strings.ToLower(c.WorkspaceName), qLower) {
					results = append(results, map[string]any{
						"cascadeId":     c.ID,
						"title":         c.Title,
						"workspaceName": c.WorkspaceName,
						"snippet":       c.Title,
					})
					if torture {
						// Intentionally emit duplicate cascadeId + XSS + massive snippet to verify client dedup & stability
						results = append(results, map[string]any{
							"cascadeId":     c.ID,
							"title":         "<img src=x onerror=\"window.__mgyChaosXSS=true\">" + c.Title,
							"workspaceName": c.WorkspaceName,
							"snippet":       strings.Repeat(q+" [chaos-snippet] ", 60),
						})
					}
					if len(results) >= 60 {
						break
					}
				}
			}
		}
		s.mu.RUnlock()
		writeJSON(w, http.StatusOK, map[string]any{"results": results})

	case "ConvertTrajectoryToMarkdown":
		cid, _ := obj["cascadeId"].(string)
		if cid == "" {
			cid, _ = obj["conversationId"].(string)
		}
		writeJSON(w, http.StatusOK, map[string]any{"markdown": "# Exported Chaos Conversation " + cid})

	case "GetMcpServerStates":
		writeJSON(w, http.StatusOK, map[string]any{"states": []any{}})

	case "GetAllSkills":
		writeJSON(w, http.StatusOK, map[string]any{"skills": []any{}})

	default:
		writeJSON(w, http.StatusOK, map[string]any{})
	}
}

func (s *ChaosServer) handleCockpit(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/v1/cockpit/quotas", "/api/v1/cockpit/refresh":
		now := time.Now().UTC()
		reset5h := now.Add(3 * time.Hour).Format(time.RFC3339)
		reset7d := now.Add(5 * 24 * time.Hour).Format(time.RFC3339)
		writeJSON(w, http.StatusOK, map[string]any{
			"updated_at_ms": now.UnixMilli(),
			"active_email":  "chaos@multigravity.test",
			"accounts": []map[string]any{
				{
					"id":     "acc-chaos",
					"email":  "chaos@multigravity.test",
					"tier":   "ULTRA",
					"active": true,
					"gemini_5h": map[string]any{
						"remaining_fraction": 0.82,
						"remaining_percent":  82.0,
						"reset_time":         reset5h,
						"reset_friendly":     "3h 00m",
					},
					"gemini_weekly": map[string]any{
						"remaining_fraction": 0.74,
						"remaining_percent":  74.0,
						"reset_time":         reset7d,
						"reset_friendly":     "5d 0h",
					},
					"claude_5h": map[string]any{
						"remaining_fraction": 0.91,
						"remaining_percent":  91.0,
						"reset_time":         reset5h,
						"reset_friendly":     "3h 00m",
					},
					"claude_weekly": map[string]any{
						"remaining_fraction": 0.65,
						"remaining_percent":  65.0,
						"reset_time":         reset7d,
						"reset_friendly":     "5d 0h",
					},
				},
			},
		})
	case "/api/v1/cockpit/tokens/history":
		writeJSON(w, http.StatusOK, map[string]any{"days": []any{}, "totalTokens": 0})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func (s *ChaosServer) handleFiles(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("uri")
	if p == "" {
		p = r.URL.Query().Get("path")
	}
	if r.URL.Path == "/api/v1/files/content" {
		writeJSON(w, http.StatusOK, map[string]any{
			"uri":      p,
			"filename": "chaos_preview.md",
			"content":  "# Chaos File Preview\n\nLoaded safely for URI: `" + p + "`",
		})
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("Chaos raw file content"))
}

func (s *ChaosServer) handleAttachments(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 10<<20))
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   fmt.Sprintf("att-%d", time.Now().UnixNano()),
			"name": "chaos-upload.bin",
			"size": 128,
		})
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write([]byte("chaos-attachment"))
}

// ---- WebSocket Handlers ----

func (s *ChaosServer) handleEventsWS(w http.ResponseWriter, r *http.Request) {
	if !s.isAuthorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	cl := &wsClient{conn: conn}
	s.mu.Lock()
	s.eventClients[cl] = struct{}{}
	rev := s.rev
	f := s.faults
	s.mu.Unlock()
	atomic.AddInt64(&s.stats.ActiveEventsWS, 1)

	defer func() {
		s.mu.Lock()
		delete(s.eventClients, cl)
		s.mu.Unlock()
		atomic.AddInt64(&s.stats.ActiveEventsWS, -1)
		cl.closeNow()
	}()

	if !f.WSBlackhole {
		_ = cl.writeJSON(map[string]any{
			"type":    "hello",
			"rev":     rev,
			"ts":      time.Now().UnixMilli(),
			"desktop": "ok",
		})
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Reader goroutine to detect client close
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	beatTicker := time.NewTicker(4 * time.Second)
	defer beatTicker.Stop()

	var dropTimer <-chan time.Time
	if f.WSDropIntervalMs > 0 {
		t := time.NewTimer(time.Duration(f.WSDropIntervalMs) * time.Millisecond)
		defer t.Stop()
		dropTimer = t.C
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-dropTimer:
			atomic.AddInt64(&s.stats.WSDrops, 1)
			return
		case <-beatTicker.C:
			s.mu.RLock()
			curRev := s.rev
			bh := s.faults.WSBlackhole
			s.mu.RUnlock()
			if bh {
				continue
			}
			if err := cl.writeJSON(map[string]any{
				"type":    "beat",
				"rev":     curRev,
				"ts":      time.Now().UnixMilli(),
				"desktop": "ok",
			}); err != nil {
				return
			}
		}
	}
}

func (s *ChaosServer) handleStreamWS(w http.ResponseWriter, r *http.Request) {
	if !s.isAuthorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	cid := r.URL.Query().Get("cascadeId")
	wantSteps := r.URL.Query().Get("messages") == "0" || r.URL.Query().Get("format") != "messages"
	wantMessages := r.URL.Query().Get("messages") != "0"

	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	cl := &wsClient{conn: conn}
	s.mu.Lock()
	s.streamConns[cl] = cid
	f := s.faults
	c := s.convByID[cid]
	var slowDelay int
	if c != nil {
		slowDelay = c.SlowDelayMs
	}
	s.mu.Unlock()
	atomic.AddInt64(&s.stats.ActiveStreamWS, 1)

	defer func() {
		s.mu.Lock()
		delete(s.streamConns, cl)
		s.mu.Unlock()
		atomic.AddInt64(&s.stats.ActiveStreamWS, -1)
		cl.closeNow()
	}()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	if slowDelay > 0 {
		select {
		case <-time.After(time.Duration(slowDelay) * time.Millisecond):
		case <-ctx.Done():
			return
		}
	}

	// Send initial snapshot unless blackhole mode
	if !f.WSBlackhole {
		if initPayload, ok := s.buildStreamSnapshot(cid, "init", wantSteps, wantMessages); ok {
			if err := cl.writeJSON(initPayload); err != nil {
				return
			}
		} else {
			_ = cl.writeJSON(map[string]any{
				"type":      "error",
				"cascadeId": cid,
				"hasError":  true,
				"error":     "conversation not found",
			})
		}
	}

	hz := f.StreamBurstHz
	if hz <= 0 {
		hz = 2
	}
	interval := time.Second / time.Duration(hz)
	if interval < 15*time.Millisecond {
		interval = 15 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var dropTimer <-chan time.Time
	if f.WSDropIntervalMs > 0 {
		t := time.NewTimer(time.Duration(f.WSDropIntervalMs) * time.Millisecond)
		defer t.Stop()
		dropTimer = t.C
	}

	tickNum := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-dropTimer:
			atomic.AddInt64(&s.stats.WSDrops, 1)
			return
		case <-ticker.C:
			tickNum++
			s.mu.Lock()
			curFaults := s.faults
			conv, ok := s.convByID[cid]
			if !ok || curFaults.WSBlackhole {
				s.mu.Unlock()
				continue
			}
			isRunning := conv.Status == "CASCADE_RUN_STATUS_RUNNING"
			if isRunning && len(conv.Messages) > 0 {
				last := &conv.Messages[len(conv.Messages)-1]
				if last.Type == "agent" {
					// Append token chunk up to a safe cap so memory stays bounded while stressing re-renders
					if len(last.Text) < 24*1024 {
						chunk := fmt.Sprintf(" [Δ%d]", tickNum)
						last.Text += chunk
						last.Content = last.Text
					} else {
						last.Text = fmt.Sprintf("Streaming active diagnostic frames... cycle reset tick %d", tickNum)
						last.Content = last.Text
					}
					conv.LastModified = time.Now().UTC()
				}
			}
			s.mu.Unlock()

			if !isRunning {
				// Periodic noop keepalive
				if tickNum%10 == 0 {
					s.mu.RLock()
					rev := s.streamRev
					s.mu.RUnlock()
					if err := cl.writeJSON(map[string]any{"type": "noop", "cascadeId": cid, "rev": rev}); err != nil {
						return
					}
				}
				continue
			}

			payload, ok := s.buildStreamSnapshot(cid, "update", wantSteps, wantMessages)
			if !ok {
				continue
			}
			if err := cl.writeJSON(payload); err != nil {
				return
			}
			// Optionally inject a duplicate/stale rev frame to test client delta idempotency
			if curFaults.OutOfOrderDelta && tickNum%7 == 0 {
				dup := map[string]any{}
				for k, v := range payload {
					dup[k] = v
				}
				if rVal, ok := payload["rev"].(uint64); ok && rVal > 2 {
					dup["rev"] = rVal - 2
				}
				_ = cl.writeJSON(dup)
			}
		}
	}
}

func (s *ChaosServer) buildStreamSnapshot(cid, frameType string, wantSteps, wantMessages bool) (map[string]any, bool) {
	s.mu.Lock()
	c, ok := s.convByID[cid]
	if !ok {
		s.mu.Unlock()
		return nil, false
	}
	s.streamRev++
	rev := s.streamRev
	total := len(c.Messages)
	var msgs []ChaosMessage
	if wantMessages {
		start := max(0, total-40)
		msgs = append([]ChaosMessage(nil), c.Messages[start:]...)
	}
	var steps []map[string]any
	if wantSteps {
		allSteps := buildTrajectorySteps(c)
		start := max(0, len(allSteps)-120)
		steps = allSteps[start:]
	}
	payload := map[string]any{
		"type":                   frameType,
		"rev":                    rev,
		"cascadeId":              c.ID,
		"title":                  c.Title,
		"status":                 c.Status,
		"hasError":               c.HasError,
		"errorMessage":           c.ErrorMessage,
		"duration":               "4.2s",
		"totalSteps":             total,
		"stepsOffset":            max(0, total-len(steps)),
		"hasMoreSteps":           total > len(steps),
		"totalTools":             3,
		"totalMessages":          total,
		"hasMore":                wantMessages && total > len(msgs),
		"nextOffset":             max(0, total-len(msgs)),
		"workspaceUri":           c.WorkspaceURI,
		"isFullSnapshot":         true,
		"canProceed":             c.CanProceed,
		"runningTasks":           nonNilSlice(c.RunningTasks),
		"queuedMessages":         nonNilSlice(c.QueuedMessages),
		"activeModel":            c.ModelID,
		"activeModelName":        c.ModelName,
		"modelDisplayName":       c.ModelName,
		"desktopActiveModel":     c.ModelID,
		"desktopActiveModelName": c.ModelName,
		"startedAt":              c.StartedAt,
		"turnOutline":            buildTurnOutline(c),
	}
	if wantMessages {
		payload["messages"] = msgs
	}
	if wantSteps {
		payload["steps"] = steps
	}
	if c.PendingInteraction != nil {
		payload["pendingInteraction"] = c.PendingInteraction
	}
	if c.ActiveFocus != "" {
		payload["activeFocus"] = c.ActiveFocus
	}
	s.mu.Unlock()
	return payload, true
}

func (s *ChaosServer) broadcastEvent(frame map[string]any) {
	s.mu.RLock()
	clients := make([]*wsClient, 0, len(s.eventClients))
	for cl := range s.eventClients {
		clients = append(clients, cl)
	}
	s.mu.RUnlock()
	for _, cl := range clients {
		_ = cl.writeJSON(frame)
	}
}

func (s *ChaosServer) dropAllWS() int {
	s.mu.RLock()
	var targets []*wsClient
	for cl := range s.eventClients {
		targets = append(targets, cl)
	}
	for cl := range s.streamConns {
		targets = append(targets, cl)
	}
	s.mu.RUnlock()
	for _, cl := range targets {
		cl.closeNow()
		atomic.AddInt64(&s.stats.WSDrops, 1)
	}
	return len(targets)
}

func (s *ChaosServer) bumpRev() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rev++
	return s.rev
}

// ---- Helpers ----

func buildTrajectorySteps(c *ChaosConversation) []map[string]any {
	steps := make([]map[string]any, 0, len(c.Messages))
	for i, m := range c.Messages {
		meta := map[string]any{
			"createdAt": m.Timestamp,
		}
		if m.Model != "" {
			meta["generatorModel"] = m.Model
		}
		switch m.Type {
		case "user":
			steps = append(steps, map[string]any{
				"type":     "CORTEX_STEP_TYPE_USER_INPUT",
				"status":   "CORTEX_STEP_STATUS_DONE",
				"metadata": meta,
				"userInput": map[string]any{
					"userResponse": m.Text,
					"items":        []map[string]any{{"text": m.Text}},
				},
			})
		case "tools":
			steps = append(steps, map[string]any{
				"type":     "CORTEX_STEP_TYPE_RUN_COMMAND",
				"status":   "CORTEX_STEP_STATUS_DONE",
				"metadata": meta,
				"runCommand": map[string]any{
					"commandLine": "go test ./internal/proxy/...",
					"output":      m.Text,
				},
			})
		case "error":
			steps = append(steps, map[string]any{
				"type":     "CORTEX_STEP_TYPE_ERROR_MESSAGE",
				"status":   "CORTEX_STEP_STATUS_ERROR",
				"metadata": meta,
				"errorMessage": map[string]any{
					"error": map[string]any{"userErrorMessage": m.Text},
				},
			})
		default:
			st := "CORTEX_STEP_STATUS_DONE"
			if i == len(c.Messages)-1 && c.Status == "CASCADE_RUN_STATUS_RUNNING" {
				st = "CORTEX_STEP_STATUS_RUNNING"
			}
			steps = append(steps, map[string]any{
				"type":     "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				"status":   st,
				"metadata": meta,
				"plannerResponse": map[string]any{
					"response":         m.Text,
					"thinking":         m.Thinking,
					"thinkingDuration": m.ThinkingDuration,
				},
			})
		}
	}
	return steps
}

func buildTurnOutline(c *ChaosConversation) []map[string]any {
	outline := make([]map[string]any, 0, 8)
	turn := 0
	for i, m := range c.Messages {
		if m.Type == "user" {
			turn++
			summary := strings.ReplaceAll(m.Text, "\n", " ")
			if r := []rune(summary); len(r) > 48 {
				summary = string(r[:48]) + "…"
			}
			outline = append(outline, map[string]any{
				"turnIndex":      turn,
				"firstMessageId": m.ID,
				"messageOffset":  i,
				"messageCount":   1,
				"startStepIndex": m.StepIndex,
				"endStepIndex":   m.StepIndex,
				"promptSummary":  summary,
				"modelName":      c.ModelName,
			})
		}
	}
	return outline
}

func extractUserText(obj map[string]any) string {
	items, _ := obj["items"].([]any)
	var parts []string
	for _, raw := range items {
		if m, ok := raw.(map[string]any); ok {
			if t, ok := m["text"].(string); ok && t != "" {
				parts = append(parts, t)
			}
		}
	}
	return strings.Join(parts, "")
}

func nonNilSlice(in []map[string]any) []map[string]any {
	if in == nil {
		return []map[string]any{}
	}
	return in
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	host := flag.String("host", "127.0.0.1", "listen host")
	port := flag.Int("port", 58999, "listen port")
	scenario := flag.String("scenario", "baseline", "initial chaos scenario")
	pairCode := flag.String("code", defaultChaosCode, "pairing code")
	seed := flag.Int64("seed", 42, "deterministic PRNG seed")
	flag.Parse()

	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	baseURL := fmt.Sprintf("http://%s", addr)
	srv := NewChaosServer(*scenario, *pairCode, baseURL, *seed)

	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("chaos-gateway failed to listen on %s: %v", addr, err)
	}
	log.Printf("CHAOS_GATEWAY_READY url=http://%s code=%s scenario=%s seed=%d", ln.Addr().String(), *pairCode, *scenario, *seed)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}()

	if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatalf("chaos-gateway serve error: %v", err)
	}
}
