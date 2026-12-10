package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func newAuditTestProxy(t *testing.T, port int, csrf string) *Proxy {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		Port:      port,
		CSRFToken: csrf,
		IsHealthy: true,
	}})
	t.Cleanup(p.Shutdown)
	p.mu.Lock()
	p.activePort = port
	p.activeToken = csrf
	p.mu.Unlock()
	return p
}

// TestReverseProxyPathTraversalAndMethodBypass verifies SEC-01:
// /voice/*, /static/artifacts/*, /voice/health, and DisableTurbo RPC checks reject
// path traversal, percent-encoded separator/dot smuggling, and disallowed HTTP methods.
func TestReverseProxyPathTraversalAndMethodBypass(t *testing.T) {
	var upstreamHits atomic.Int32
	var lastUpstreamPath atomic.Value
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Audit-Attack") == "1" {
			upstreamHits.Add(1)
			lastUpstreamPath.Store(r.Method + " " + r.URL.Path)
		}
		switch r.URL.Path {
		case "/voice/chats":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"chats":[]}`))
		case "/voice/health":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ready":true}`))
		case "/static/artifacts/cid-1/hello.txt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("ok"))
		default:
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<h1>unexpected upstream hit</h1>"))
		}
	}))
	defer upstream.Close()

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	p := newAuditTestProxy(t, port, "test-csrf")

	// 1. Legitimate /voice/chats, /voice/health, and GET /static/artifacts/* still work.
	for _, tc := range []struct {
		method string
		target string
	}{
		{http.MethodGet, "/voice/chats?conversation_id=cid-1"},
		{http.MethodGet, "/voice/health"},
		{http.MethodGet, "/static/artifacts/cid-1/hello.txt"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.target, nil)
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("legitimate %s %s returned %d, body=%s", tc.method, tc.target, rec.Code, rec.Body.String())
		}
	}

	// 2. Traversal / encoded-dot / encoded-slash escapes on /voice/* and /static/artifacts/* must NOT hit upstream.
	upstreamHits.Store(0)
	attackCases := []struct {
		name    string
		method  string
		path    string
		rawPath string
		want    int
	}{
		{
			name:   "voice traversal to artifact html (XSS bypass)",
			method: http.MethodGet,
			path:   "/voice/../static/artifacts/cid-1/poc.html",
			want:   http.StatusBadRequest,
		},
		{
			name:    "voice percent-encoded traversal to CreateTerminal",
			method:  http.MethodPost,
			path:    "/voice/../exa.language_server_pb.LanguageServerService/CreateTerminal",
			rawPath: "/voice/%2e%2e/exa.language_server_pb.LanguageServerService/CreateTerminal",
			want:    http.StatusBadRequest,
		},
		{
			name:    "voice encoded slash smuggling",
			method:  http.MethodPost,
			path:    "/voice/chats/foo",
			rawPath: "/voice/chats%2ffoo",
			want:    http.StatusBadRequest,
		},
		{
			name:   "voice backslash smuggling",
			method: http.MethodGet,
			path:   `/voice/..\static\artifacts\cid-1\poc.html`,
			want:   http.StatusBadRequest,
		},
		{
			name:   "artifact POST method smuggling",
			method: http.MethodPost,
			path:   "/static/artifacts/cid-1/hello.txt",
			want:   http.StatusMethodNotAllowed,
		},
		{
			name:    "artifact percent-encoded traversal to RPC",
			method:  http.MethodGet,
			path:    "/static/artifacts/../../exa.language_server_pb.LanguageServerService/GetAuthStatus",
			rawPath: "/static/artifacts/%2e%2e/%2e%2e/exa.language_server_pb.LanguageServerService/GetAuthStatus",
			want:    http.StatusBadRequest,
		},
		{
			name:   "voice health POST rejected",
			method: http.MethodPost,
			path:   "/voice/health",
			want:   http.StatusMethodNotAllowed,
		},
	}

	for _, tc := range attackCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://127.0.0.1:8080/placeholder", nil)
			req.Header.Set("X-Audit-Attack", "1")
			req.URL.Path = tc.path
			req.URL.RawPath = tc.rawPath
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s: status = %d, want %d (body=%s)", tc.name, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
	if hits := upstreamHits.Load(); hits != 0 {
		t.Fatalf("blocked reverse-proxy attack requests reached upstream %d times (last=%v)", hits, lastUpstreamPath.Load())
	}

	// 3. Non-POST methods must fail closed on DisableTurbo-protected RPCs.
	t.Setenv("MGY_DISABLE_TURBO", "1")
	for _, rpcPath := range []string{
		"/api/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings",
		"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		"/api/exa.language_server_pb.LanguageServerService/SetCascadeTrajectoryMetadata",
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, rpcPath+"?connect=v1&encoding=json&message=%7B%22preset%22%3A%22AGENT_PERMISSION_PRESET_TURBO%22%7D", nil)
		req.Header.Set("X-Audit-Attack", "1")
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("GET %s under MGY_DISABLE_TURBO=1 returned %d, want 403", rpcPath, rec.Code)
		}
	}
	if hits := upstreamHits.Load(); hits != 0 {
		t.Fatalf("non-POST DisableTurbo bypass reached upstream %d times", hits)
	}
}

// TestCompileSafeSearchRegexpBlocksComplexityDoS verifies SEC-02:
// pathological nested quantifiers are rejected in O(pattern_len) before regexp.Compile,
// while ordinary code search regexes compile and match normally.
func TestCompileSafeSearchRegexpBlocksComplexityDoS(t *testing.T) {
	// Valid code-search patterns still succeed.
	validPatterns := []string{
		`func\s+Handle[A-Z]\w+\(`,
		`TODO|FIXME`,
		`[a-z0-9_]{1,32}\.go$`,
	}
	for _, pat := range validPatterns {
		re, err := compileSafeSearchRegexp(pat, true)
		if err != nil || re == nil {
			t.Fatalf("expected valid pattern %q to compile, got err=%v", pat, err)
		}
	}

	// Pathological patterns must fail fast with an error.
	badPatterns := []string{
		`(a{100}){100}`,
		`((a{20}){20}){20}`,
		`a{1001}`,
		strings.Repeat("(", 20) + "a" + strings.Repeat(")", 20),
		strings.Repeat("a", maxCodeSearchRegexLen+1),
	}
	for _, pat := range badPatterns {
		start := time.Now()
		re, err := compileSafeSearchRegexp(pat, false)
		if err == nil || re != nil {
			t.Fatalf("expected pathological regex %q to be rejected", pat)
		}
		if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
			t.Fatalf("rejecting %q took %v (expected <200ms)", pat, elapsed)
		}
	}
}

// TestTryUpstreamNarrationCapsAudioBuffer verifies SEC-04:
// oversized upstream narration audio streams abort cleanly instead of growing memory unbounded.
func TestTryUpstreamNarrationCapsAudioBuffer(t *testing.T) {
	chunkBytes := bytes.Repeat([]byte{'A'}, 1024*1024) // 1 MiB per chunk
	b64Chunk := base64.StdEncoding.EncodeToString(chunkBytes)
	payload, _ := json.Marshal(map[string]any{
		"audioChunk": map[string]any{
			"mimeType": "audio/mpeg",
			"data":     b64Chunk,
		},
	})
	var frame bytes.Buffer
	frame.WriteByte(0)
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(payload)))
	frame.Write(lenBuf[:])
	frame.Write(payload)
	oneFrame := frame.Bytes()

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/connect+json")
		w.WriteHeader(http.StatusOK)
		// Stream 20 MiB (> 16 MiB cap).
		for i := 0; i < 20; i++ {
			if _, err := w.Write(oneFrame); err != nil {
				return
			}
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
		}
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())
	p := newAuditTestProxy(t, port, "csrf")

	audio, mime := p.tryUpstreamNarration(context.Background(), "hello")
	if len(audio) != 0 || mime != "" {
		t.Fatalf("expected oversized narration stream to abort with empty audio, got %d bytes (%q)", len(audio), mime)
	}
}

// TestLoopbackOAuthBlocksSiblingProxyPortAndRawPath verifies SEC-05:
// dual-mode sibling proxy ports and rawPath traversal are blocked during registration and forwarding.
func TestLoopbackOAuthBlocksSiblingProxyPortAndRawPath(t *testing.T) {
	mainProxy := newAuditTestProxy(t, 41001, "tok-main")
	siblingProxy := newAuditTestProxy(t, 42002, "tok-cli")
	mainProxy.AddSiblingProxy(siblingProxy)

	// Registration must refuse sibling language_server port 42002.
	authURL := "https://accounts.example.com/authorize?redirect_uri=" + url.QueryEscape("http://127.0.0.1:42002/oauth/callback")
	mainProxy.registerLoopbackOAuthTargetsFromAuthURL(authURL)
	if mainProxy.isRegisteredLoopbackOAuthTarget(42002, "/oauth/callback") {
		t.Fatalf("expected sibling proxy port 42002 to be excluded from loopback OAuth registration")
	}

	// Even if directly present in target map, validateLoopbackCallbackURL must reject sibling port.
	mainProxy.oauthLoopbackMu.Lock()
	if mainProxy.oauthLoopbackTargets == nil {
		mainProxy.oauthLoopbackTargets = make(map[oauthLoopbackKey]time.Time)
	}
	mainProxy.oauthLoopbackTargets[oauthLoopbackKey{port: 42002, path: "/oauth/callback"}] = time.Now().Add(5 * time.Minute)
	mainProxy.oauthLoopbackTargets[oauthLoopbackKey{port: 43003, path: "/oauth/callback"}] = time.Now().Add(5 * time.Minute)
	mainProxy.oauthLoopbackMu.Unlock()

	if _, err := mainProxy.validateLoopbackCallbackURL("http://127.0.0.1:42002/oauth/callback?code=abc", "127.0.0.1:58900"); err == nil {
		t.Fatalf("expected sibling proxy port 42002 to be rejected by validateLoopbackCallbackURL")
	}
	// Encoded traversal in RawPath must be rejected.
	if _, err := mainProxy.validateLoopbackCallbackURL("http://127.0.0.1:43003/oauth/%2e%2e/admin?code=abc", "127.0.0.1:58900"); err == nil {
		t.Fatalf("expected encoded traversal in callback URL to be rejected")
	}
	// Normal registered port succeeds and clears RawPath.
	got, err := mainProxy.validateLoopbackCallbackURL("http://localhost:43003/oauth/callback?code=abc", "127.0.0.1:58900")
	if err != nil {
		t.Fatalf("expected valid registered callback to succeed, got %v", err)
	}
	if got.Host != "127.0.0.1:43003" || got.RawPath != "" {
		t.Fatalf("unexpected normalized callback URL: host=%q rawPath=%q", got.Host, got.RawPath)
	}
}

// TestBackgroundTaskLogRejectsSymlinkEscape verifies SEC-06 (proxy):
// HandleBackgroundTaskLog rejects symlinked log files even when matched by upstream task logUri.
func TestBackgroundTaskLogRejectsSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX symlink test")
	}
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)

	secretDir := filepath.Join(tmpHome, ".ssh")
	if err := os.MkdirAll(secretDir, 0o700); err != nil {
		t.Fatal(err)
	}
	secretFile := filepath.Join(secretDir, "id_rsa")
	if err := os.WriteFile(secretFile, []byte("PRIVATE KEY MATERIAL"), 0o600); err != nil {
		t.Fatal(err)
	}

	logDir := filepath.Join(tmpHome, "tasks")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	symlinkLog := filepath.Join(logDir, "task-1.log")
	if err := os.Symlink(secretFile, symlinkLog); err != nil {
		t.Fatal(err)
	}

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tasks": []map[string]any{
				{
					"taskId": "task-1",
					"logUri": "file://" + symlinkLog,
				},
			},
		})
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	p := newAuditTestProxy(t, port, "csrf")

	reqBody := fmt.Sprintf(`{"taskId":"task-1","logUri":%q}`, "file://"+symlinkLog)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/gateway/tasks/background/log", strings.NewReader(reqBody))
	p.HandleBackgroundTaskLog(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for symlinked background task log, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "PRIVATE KEY MATERIAL") {
		t.Fatalf("secret leaked in background task log response")
	}
}

func makeBenchmarkStreamPayload(numSteps, numMessages int) StreamUpdatePayload {
	steps := make([]TrajectoryStep, numSteps)
	for i := 0; i < numSteps; i++ {
		switch i % 3 {
		case 0:
			steps[i] = TrajectoryStep{
				Type:   "CORTEX_STEP_TYPE_USER_INPUT",
				Status: "CORTEX_STEP_STATUS_DONE",
				UserInput: &TrajectoryUserInput{
					UserResponse: fmt.Sprintf("User prompt %d", i),
				},
			}
		case 1:
			exitCode := 0
			steps[i] = TrajectoryStep{
				Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
				Status: "CORTEX_STEP_STATUS_DONE",
				RunCommand: &TrajectoryRunCommand{
					CommandLine:  "go test ./internal/proxy/...",
					StdoutBuffer: strings.Repeat("PASS ok antigravity-mobile/internal/proxy\n", 10),
					ExitCode:     &exitCode,
				},
			}
		default:
			steps[i] = TrajectoryStep{
				Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status: "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &TrajectoryPlannerResponse{
					Response: strings.Repeat("Detailed assistant explanation paragraph. ", 40),
					Thinking: strings.Repeat("Step-by-step reasoning trace. ", 25),
				},
			}
		}
	}

	msgs := make([]CascadeMessageItem, numMessages)
	for i := 0; i < numMessages; i++ {
		stepIdx := i * 3
		tools := make([]ToolDetailItem, 6)
		for j := range tools {
			tools[j] = ToolDetailItem{
				Name:      "read_file",
				Summary:   fmt.Sprintf("Read file internal/proxy/file_%d_%d.go", i, j),
				Status:    "done",
				StepIndex: stepIdx + j,
				Kind:      "read",
				Title:     fmt.Sprintf("file_%d_%d.go", i, j),
				FileURI:   fmt.Sprintf("file:///workspace/internal/proxy/file_%d_%d.go", i, j),
			}
		}
		msgs[i] = CascadeMessageItem{
			ID:          fmt.Sprintf("msg-%d", i),
			Type:        "agent",
			Role:        "assistant",
			Text:        strings.Repeat(fmt.Sprintf("Assistant message %d body content. ", i), 50),
			Content:     strings.Repeat(fmt.Sprintf("Assistant message %d body content. ", i), 50),
			Thinking:    strings.Repeat(fmt.Sprintf("Internal thinking trace %d. ", i), 30),
			StepIndex:   &stepIdx,
			ToolCount:   len(tools),
			ToolNames:   []string{"read_file", "grep_search", "edit_file", "run_command"},
			ToolDetails: tools,
			ThinkingBlocks: []ThinkingBlockItem{
				{StepIndex: stepIdx, Text: strings.Repeat("Thought block content. ", 20), Duration: "1.4s", Status: "done"},
			},
			Model:     "MODEL_PLACEHOLDER_M318",
			ModelName: "Gemini 3.8 Flash",
		}
	}

	return StreamUpdatePayload{
		Type:          "update",
		CascadeID:     "bench-cascade-1",
		Title:         "Benchmark Conversation",
		Status:        "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps:    numSteps,
		TotalMessages: numMessages,
		Steps:         steps,
		Messages:      msgs,
	}
}

func BenchmarkStreamPayloadFingerprint_Legacy(b *testing.B) {
	payload := makeBenchmarkStreamPayload(500, 15)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = payload.Fingerprint()
	}
}

func BenchmarkStreamPayloadFingerprint_PrecomputedLightHashes(b *testing.B) {
	payload := makeBenchmarkStreamPayload(500, 15)
	lightHashes := computeStepLightHashesIncremental(payload.Steps, nil, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = payload.FingerprintWithStepLightHashes(lightHashes)
	}
}

// TestSlashCommandsSnapshotDoesNotHoldLockAcrossRPC verifies PERF-01:
// 1. Fresh cache readers do not block behind an in-flight force refresh RPC.
// 2. A short-timeout caller waiting on an in-flight refresh aborts promptly without cancelling sibling waiters.
// 3. Concurrent stale callers coalesce into a single upstream GetSlashCommands RPC.
func TestSlashCommandsSnapshotDoesNotHoldLockAcrossRPC(t *testing.T) {
	var rpcHits atomic.Int32
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSlashCommands") {
			rpcHits.Add(1)
			select {
			case started <- struct{}{}:
			default:
			}
			<-release
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"commands":[{"title":"Plan","description":"Make a plan","info":{"name":"plan","type":"COMMAND_TYPE_SYSTEM"}}]}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	p := newAuditTestProxy(t, port, "csrf")

	// Seed fresh cache entry so non-force readers can serve immediately even while force refresh is in flight.
	p.slashCache.mu.Lock()
	p.slashCache.options, p.slashCache.infoByName, p.slashCache.systemInfoByName, p.slashCache.syntheticNames = buildSlashCommandTablesFull(nil)
	p.slashCache.fetchedAt = time.Now()
	p.slashCache.mu.Unlock()

	var wg sync.WaitGroup
	var forceErr error
	var forceOpts []SlashCommandOption
	wg.Add(1)
	go func() {
		defer wg.Done()
		forceOpts, _, _, _, forceErr = p.slashCommandsSnapshotAll(context.Background(), true)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("timed out waiting for force refresh RPC to start")
	}

	// Non-force reader must not block on the in-flight force RPC (proving mutex is NOT held across HTTP I/O).
	readDone := make(chan error, 1)
	go func() {
		_, _, _, _, err := p.slashCommandsSnapshotAll(context.Background(), false)
		readDone <- err
	}()
	select {
	case err := <-readDone:
		if err != nil {
			close(release)
			t.Fatalf("fresh non-force reader failed: %v", err)
		}
	case <-time.After(200 * time.Millisecond):
		close(release)
		t.Fatal("fresh non-force reader blocked behind in-flight force refresh (mutex held across RPC)")
	}

	// A second force caller with a short timeout must return DeadlineExceeded quickly without aborting leader.
	shortCtx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	_, _, _, _, shortErr := p.slashCommandsSnapshotAll(shortCtx, true)
	if !errors.Is(shortErr, context.DeadlineExceeded) {
		close(release)
		t.Fatalf("expected context.DeadlineExceeded for short-timeout waiter, got %v", shortErr)
	}
	if time.Since(t0) > 250*time.Millisecond {
		close(release)
		t.Fatalf("short-timeout waiter blocked too long: %v", time.Since(t0))
	}

	// Another concurrent force caller should coalesce onto the same single in-flight RPC.
	var secondErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _, _, _, secondErr = p.slashCommandsSnapshotAll(context.Background(), true)
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()

	if forceErr != nil || secondErr != nil {
		t.Fatalf("coalesced force refreshes failed: first=%v second=%v", forceErr, secondErr)
	}
	if len(forceOpts) == 0 {
		t.Fatalf("expected refreshed slash commands, got empty slice")
	}
	if hits := rpcHits.Load(); hits != 1 {
		t.Fatalf("expected coalesced concurrent refreshes to issue exactly 1 upstream RPC, got %d", hits)
	}
}

// TestFingerprintWithStepLightHashesMatchesLegacy verifies PERF-02:
// FingerprintWithStepLightHashes produces bit-for-bit identical output to Fingerprint()
// for both full trajectories and paged windows [stepsBaseOffset:], and detects step mutations.
func TestFingerprintWithStepLightHashesMatchesLegacy(t *testing.T) {
	full := makeBenchmarkStreamPayload(60, 4)
	lightHashes := computeStepLightHashesIncremental(full.Steps, nil, 0)

	if got, want := full.FingerprintWithStepLightHashes(lightHashes), full.Fingerprint(); got != want {
		t.Fatalf("full window fingerprint mismatch:\n got: %s\nwant: %s", got, want)
	}

	// Paged window slice [25:]
	paged := full
	paged.Steps = full.Steps[25:]
	paged.StepsOffset = 25
	paged.HasMoreSteps = true
	if got, want := paged.FingerprintWithStepLightHashes(lightHashes[25:]), paged.Fingerprint(); got != want {
		t.Fatalf("paged window fingerprint mismatch:\n got: %s\nwant: %s", got, want)
	}

	// Mutating a step inside the paged window must change both fingerprints identically.
	prevPagedFP := paged.Fingerprint()
	mutatedSteps := append([]TrajectoryStep(nil), full.Steps...)
	mutatedSteps[40].Status = "CORTEX_STEP_STATUS_ERROR"
	mutatedHashes := computeStepLightHashesIncremental(mutatedSteps, lightHashes, 40)
	pagedMut := paged
	pagedMut.Steps = mutatedSteps[25:]
	gotMut := pagedMut.FingerprintWithStepLightHashes(mutatedHashes[25:])
	wantMut := pagedMut.Fingerprint()
	if gotMut != wantMut {
		t.Fatalf("mutated paged fingerprint mismatch:\n got: %s\nwant: %s", gotMut, wantMut)
	}
	if gotMut == prevPagedFP {
		t.Fatalf("expected step status mutation inside paged window to change fingerprint")
	}
}

// TestStreamDelta2ReuseUnchangedBaseline verifies PERF-03:
// skipping redundant hashMessageItemNonText on unchanged messages preserves delta=2 baselines
// so subsequent prefix appends to earlier messages still emit TextAppend + TextBaseLen.
func TestStreamDelta2ReuseUnchangedBaseline(t *testing.T) {
	base := makeBenchmarkStreamPayload(10, 4)
	stepHashes := computeStepHashesIncremental(base.Steps, nil, 0)

	var ds streamDeltaState
	ds.deltaVersion = 2

	// Frame 1: init
	f1 := base
	f1.Type = "init"
	f1.Messages = append([]CascadeMessageItem(nil), base.Messages...)
	ds.applyWithStepHashes(&f1, stepHashes)

	// Frame 2: only msg-3 changes (msg-0..2 unchanged -> fast path copies baseline)
	f2 := base
	f2.Type = "update"
	f2.Messages = append([]CascadeMessageItem(nil), base.Messages...)
	f2.Messages[3].Text += " delta-tail"
	f2.Messages[3].Content = f2.Messages[3].Text
	ds.applyWithStepHashes(&f2, stepHashes)
	if len(f2.Messages) != 1 || f2.Messages[0].ID != "msg-3" || f2.Messages[0].TextAppend != " delta-tail" {
		t.Fatalf("frame 2 expected delta2 append on msg-3, got %+v", f2.Messages)
	}

	// Frame 3: now msg-0 (previously unchanged) receives a prefix append -> must still emit TextAppend!
	f3 := base
	f3.Type = "update"
	f3.Messages = append([]CascadeMessageItem(nil), base.Messages...)
	f3.Messages[3].Text += " delta-tail"
	f3.Messages[3].Content = f3.Messages[3].Text
	f3.Messages[0].Text += " late-append"
	f3.Messages[0].Content = f3.Messages[0].Text
	ds.applyWithStepHashes(&f3, stepHashes)
	if len(f3.Messages) != 1 || f3.Messages[0].ID != "msg-0" {
		t.Fatalf("frame 3 expected only msg-0 changed, got %+v", f3.Messages)
	}
	if f3.Messages[0].TextAppend != " late-append" || f3.Messages[0].TextBaseLen == nil || f3.Messages[0].Text != "" {
		t.Fatalf("frame 3 expected preserved delta2 append on msg-0, got append=%q baseLen=%v textLen=%d",
			f3.Messages[0].TextAppend, f3.Messages[0].TextBaseLen, len(f3.Messages[0].Text))
	}
}

func BenchmarkStreamDelta2ApplySteadyState(b *testing.B) {
	base := makeBenchmarkStreamPayload(120, 15)
	stepHashes := computeStepHashesIncremental(base.Steps, nil, 0)

	initPayload := base
	initPayload.Type = "init"
	initPayload.Messages = append([]CascadeMessageItem(nil), base.Messages...)
	initPayload.Steps = append([]TrajectoryStep(nil), base.Steps...)

	var ds streamDeltaState
	ds.deltaVersion = 2
	ds.applyWithStepHashes(&initPayload, stepHashes)

	tailIdx := len(base.Messages) - 1
	origText := base.Messages[tailIdx].Text

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cur := base
		cur.Type = "update"
		msgsCopy := make([]CascadeMessageItem, len(base.Messages))
		copy(msgsCopy, base.Messages)
		nextText := origText + strings.Repeat(" token", (i%16)+1)
		msgsCopy[tailIdx].Text = nextText
		msgsCopy[tailIdx].Content = nextText
		cur.Messages = msgsCopy
		cur.Steps = base.Steps
		ds.applyWithStepHashes(&cur, stepHashes)
	}
}
