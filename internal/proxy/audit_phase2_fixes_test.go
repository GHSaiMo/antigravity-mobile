package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/testutil"
)

// #18-1: Windows UNC/SMB and mapped remote/optical/offline paths must be rejected BEFORE
// EvalSymlinks/Lstat unless explicitly matched without traversal by an admin-configured root.
func TestPhase2_WindowsRemotePathPreValidation(t *testing.T) {
	mockDriveType := func(root string) uint32 {
		switch strings.ToUpper(root) {
		case `C:\`, `D:\`:
			return winDriveFixed
		case `R:\`:
			return winDriveRAMDisk
		case `Z:\`:
			return winDriveRemote
		case `E:\`:
			return winDriveCDROM
		case `Y:\`:
			return winDriveNoRootDir
		default:
			return 0
		}
	}

	cases := []struct {
		name         string
		goos         string
		path         string
		allowedRoots []string
		wantBlocked  bool
	}{
		{"default blocks UNC backslash", "windows", `\\attacker.example\share\secret.txt`, nil, true},
		{"default blocks UNC forward slash", "windows", `//attacker.example/share/secret.txt`, nil, true},
		{"default blocks UNC mixed forward-backslash", "windows", `/\attacker.example/share/secret.txt`, nil, true},
		{"default blocks UNC mixed back-forwardslash", "windows", `\/attacker.example\share\secret.txt`, nil, true},
		{"default blocks mapped remote drive", "windows", `Z:\offline\file.txt`, []string{`C:\Users\alice`, `D:\`}, true},
		{"default blocks leading-slash remote drive", "windows", `/z:/offline/file.txt`, []string{`C:\Users\alice`}, true},
		{"default blocks optical drive", "windows", `E:\disc\file.txt`, nil, true},
		{"default blocks disconnected drive", "windows", `Y:\missing\file.txt`, nil, true},
		{"allows local fixed drive", "windows", `D:\Projects\app\main.go`, nil, false},
		{"allows local system drive", "windows", `C:\Users\alice\notes.md`, nil, false},
		{"allows RAM disk", "windows", `R:\scratch\out.txt`, nil, false},
		{"explicit UNC root allows child", "windows", `\\nas\team\docs\plan.md`, []string{`\\nas\team`}, false},
		{"explicit UNC root allows mixed-slash child", "windows", `/\nas/team/docs/plan.md`, []string{`\\nas\team`}, false},
		{"explicit UNC root blocks mixed-slash other host", "windows", `\/attacker/share/x`, []string{`\\nas\team`}, true},
		{"explicit UNC root blocks sibling prefix", "windows", `\\nas\team2\docs\plan.md`, []string{`\\nas\team`}, true},
		{"explicit UNC root blocks other host", "windows", `\\attacker\share\x`, []string{`\\nas\team`}, true},
		{"explicit UNC root blocks traversal", "windows", `\\nas\team\..\..\attacker\share\x`, []string{`\\nas\team`}, true},
		{"explicit mapped drive root allows child", "windows", `Z:\work\repo\a.go`, []string{`Z:\work`}, false},
		{"explicit mapped drive root allows leading-slash child", "windows", `/z:/work/repo/a.go`, []string{`Z:\work`}, false},
		{"explicit mapped drive root blocks sibling", "windows", `Z:\work2\repo\a.go`, []string{`Z:\work`}, true},
		{"explicit mapped drive root blocks traversal", "windows", `Z:\work\..\other\a.go`, []string{`Z:\work`}, true},
		{"darwin ignores Windows remote guard", "darwin", `\\attacker\share\x`, nil, false},
		{"linux ignores Windows remote guard", "linux", `Z:\offline\x`, nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := isBlockedWindowsRemotePathForOS(tc.goos, tc.path, tc.allowedRoots, mockDriveType)
			if got != tc.wantBlocked {
				t.Fatalf("isBlockedWindowsRemotePathForOS(%q, %q, %v) = %v, want %v",
					tc.goos, tc.path, tc.allowedRoots, got, tc.wantBlocked)
			}
		})
	}

	// Mixed-slash Win32 device/extended prefixes must also be caught by hasUnsafeWindowsPathSyntax.
	for _, devPath := range []string{`/\?\C:\Windows\System32`, `\/.\PhysicalDrive0`, `/\.\C:\secret`, `\/?\C:\secret`} {
		if !hasUnsafeWindowsPathSyntax(devPath, "windows") {
			t.Fatalf("expected hasUnsafeWindowsPathSyntax(%q, windows) = true", devPath)
		}
	}
}

// #18-2: Cloud remote URIs must resist %3f/%23 parser-differential traversal, uppercase schemes,
// double-encoding, and sensitive-filename suffix bypasses while keeping valid URIs working.
func TestPhase2_CloudRemoteURIParserDifferentialAndCaseInsensitive(t *testing.T) {
	if !isRemoteURI("VSCODE-REMOTE://ssh-remote+host/workspace/a.md") {
		t.Fatal("expected case-insensitive vscode-remote:// detection")
	}
	if !isRemoteURI("SSH://host/workspace/a.md") {
		t.Fatal("expected case-insensitive ssh:// detection")
	}

	blocked := []string{
		"vscode-remote://ssh-remote+host/workspace/a%3f/../../etc/passwd",
		"vscode-remote://ssh-remote+host/workspace/a%23/../../home/user/.ssh/id_rsa",
		"VSCODE-REMOTE://ssh-remote+host/workspace/a%3f/../../etc/passwd",
		"SSH://host/workspace/a%23/../../etc/passwd",
		"vscode-remote://ssh-remote+host/workspace/a%253f/%252e%252e/%252e%252e/etc/passwd",
		"vscode-remote://ssh-remote+host/workspace/a%252f%252e%252e%252f%25zz/etc/passwd",
		"vscode-remote://ssh-remote+host/workspace/a%3f../.env",
		"vscode-remote://ssh-remote+host/workspace/.env%3fx=1",
		"vscode-remote://ssh-remote+host/workspace/.env%23safe",
		"vscode-remote://ssh-remote+host/workspace/a?foo=/../../etc/passwd",
		"vscode-remote://ssh-remote+host/workspace/a#frag/../../etc/passwd",
		"ssh://host/etc/passwd%23safe",
		"file:///home/antigravity/project/.env#L1",
		"file:///home/antigravity/project/.env%3fx=1",
		"file:///home/antigravity/project/.env #L1",
		"file:///home/antigravity/project/.env.#L1",
		"file:///home/antigravity/dir#1/.env#L1",
		"file:///home/antigravity/dir#1/.env?x=1",
		"file:///home/antigravity/dir#1/.env%3fx=1",
	}

	// Verify Windows trailing-space safety for literal '#' filenames like "Report #1.md".
	if !hasUnsafeWindowsPathSyntax("/home/antigravity/project/Report ", "windows") {
		t.Fatal("expected trailing space segment to be rejected by hasUnsafeWindowsPathSyntax on windows")
	}
	if hasUnsafeWindowsPathSyntax("/home/antigravity/project/Report", "windows") {
		t.Fatal("expected trimmed prefix /home/antigravity/project/Report to be Windows-safe")
	}
	if hasUnsafeWindowsPathSyntax("/home/antigravity/project/Report #1.md", "windows") {
		t.Fatal("expected /home/antigravity/project/Report #1.md to be Windows-safe")
	}
	if err := validateCloudDelimiterPrefixes("/home/antigravity/project/Report #1.md"); err != nil {
		t.Fatalf("expected Report #1.md delimiter prefix validation to pass, got %v", err)
	}
	for _, badDelim := range []string{
		"/home/antigravity/dir#1/.env#L1",
		"/home/antigravity/dir#1/.env?x=1",
		"/home/antigravity/project/.env #L1",
		"/home/antigravity/project/.env.#L1",
	} {
		if err := validateCloudDelimiterPrefixes(badDelim); err == nil {
			t.Fatalf("expected validateCloudDelimiterPrefixes(%q) to fail", badDelim)
		}
	}

	cloudID := "c1a2b3c4-1111-4222-8333-444455556677"
	wsURIs := []string{"vscode-remote://ssh-remote+host/home/user/project"}
	for _, raw := range blocked {
		cands, err := buildCloudReadURICandidates(raw, cloudID, wsURIs, nil)
		if err == nil || len(cands) > 0 {
			t.Fatalf("blocked URI %q unexpectedly produced candidates=%v err=%v", raw, cands, err)
		}
	}

	// Legitimate remote URIs (including #L line hints and percent-encoded spaces) still work.
	validCases := []struct {
		raw  string
		want string
	}{
		{
			raw:  "vscode-remote://ssh-remote+host/home/user/project/design.md",
			want: "vscode-remote://ssh-remote+host/home/user/project/design.md",
		},
		{
			raw:  "vscode-remote://ssh-remote+host/home/user/project/design.md#L10-L20",
			want: "vscode-remote://ssh-remote+host/home/user/project/design.md",
		},
		{
			raw:  "VSCODE-REMOTE://ssh-remote+host/home/user/project/my%20file.md",
			want: "VSCODE-REMOTE://ssh-remote+host/home/user/project/my%20file.md",
		},
		{
			raw:  "file:///home/antigravity/project/Report #1.md",
			want: "file:///home/antigravity/project/Report%20%231.md",
		},
		{
			raw:  "file:///home/antigravity/project/100%25_report.md",
			want: "file:///home/antigravity/project/100%25_report.md",
		},
		{
			raw:  "vscode-remote://ssh-remote+host/home/user/project/100%25_report.md",
			want: "vscode-remote://ssh-remote+host/home/user/project/100%25_report.md",
		},
	}
	for _, tc := range validCases {
		cands, err := buildCloudReadURICandidates(tc.raw, cloudID, wsURIs, nil)
		if err != nil || len(cands) == 0 {
			t.Fatalf("valid URI %q failed: cands=%v err=%v", tc.raw, cands, err)
		}
		found := false
		for _, c := range cands {
			if c == tc.want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("valid URI %q candidates=%v missing expected %q", tc.raw, cands, tc.want)
		}
	}

	// End-to-end HTTP check: attacker payload must get 403 and NEVER invoke upstream ReadFile.
	tmpHome := testutil.TempHome(t)
	_ = tmpHome
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	var readFileCalls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					cloudID: map[string]interface{}{
						"trajectoryId": cloudID,
						"cloud":        true,
						"workspaces": []map[string]interface{}{
							{"workspaceFolderAbsoluteUri": "vscode-remote://ssh-remote+host/workspace"},
						},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/ReadFile"):
			readFileCalls.Add(1)
			http.Error(w, "should not be reached", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	for _, exploit := range []string{
		"vscode-remote://ssh-remote+host/workspace/a%3f/../../etc/passwd",
		"vscode-remote://ssh-remote+host/workspace/a%23/../../home/user/.ssh/id_rsa",
		"VSCODE-REMOTE://ssh-remote+host/workspace/.env%3fx=1",
		"file:///home/antigravity/dir#1/.env#L1",
		"file:///home/antigravity/dir#1/.env%3fx=1",
	} {
		req := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/raw?uri="+url.QueryEscape(exploit)+"&cascade_id="+cloudID, nil)
		rr := httptest.NewRecorder()
		p.HandleFileRaw(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("exploit %q expected 403, got %d (%s)", exploit, rr.Code, rr.Body.String())
		}
	}
	if readFileCalls.Load() != 0 {
		t.Fatalf("expected 0 upstream ReadFile calls for blocked remote URIs, got %d", readFileCalls.Load())
	}
}

// #18-3: HandleCascadeInteraction must normalize req.Type before both guest validation and switch
// so "ASK_QUESTION" / " ask_question " never fall through to default: interaction.Permission,
// while guests can never reach default: and non-guest legacy callers remain backward-compatible.
func TestPhase2_GuestInteractionNormalizationAndFailClosed(t *testing.T) {
	var mu sync.Mutex
	var lastInteraction map[string]interface{}
	var interactionCalls atomic.Int32

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectory": map[string]interface{}{
					"trajectoryId": "traj-guest-1",
					"steps": []map[string]interface{}{
						{"type": "CORTEX_STEP_TYPE_USER_INPUT"},
						{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE"},
						{
							"type": "CORTEX_STEP_TYPE_ASK_USER_QUESTION",
							"requestedInteraction": map[string]interface{}{
								"askQuestion": map[string]interface{}{
									"questions": []map[string]interface{}{{"question": "Continue?"}},
								},
							},
						},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/HandleCascadeUserInteraction"):
			interactionCalls.Add(1)
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			if inter, ok := body["interaction"].(map[string]interface{}); ok {
				lastInteraction = inter
			}
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	st := auth.NewGuestShareStore()
	t.Cleanup(st.Close)
	p.SetGuestShareHostConfig(GuestShareHostConfig{Store: st})

	sh, _, _, _, err := st.Create(auth.CreateGuestShareParams{
		CascadeID:     "cas-guest-1",
		FromStepIndex: 1,
		TTL:           time.Hour,
	})
	if err != nil {
		t.Fatalf("create guest share: %v", err)
	}

	// 1. Mixed-case / padded ASK_QUESTION must dispatch interaction.askQuestion, NEVER permission.
	for _, rawType := range []string{"ASK_QUESTION", " ask_question "} {
		mu.Lock()
		lastInteraction = nil
		mu.Unlock()

		payload := `{"cascadeId":"cas-guest-1","trajectoryId":"traj-guest-1","stepIndex":2,"type":` + strconv.Quote(rawType) + `,"allow":true,"scope":2,"writeInResponse":"yes"}`
		req := httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", bytes.NewBufferString(payload))
		req = req.WithContext(context.WithValue(req.Context(), auth.GuestShareContextKey, sh))
		rr := httptest.NewRecorder()
		p.HandleCascadeInteraction(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("guest type=%q expected 200, got %d: %s", rawType, rr.Code, rr.Body.String())
		}
		mu.Lock()
		got := lastInteraction
		mu.Unlock()
		if got["askQuestion"] == nil {
			t.Fatalf("guest type=%q expected askQuestion payload, got %+v", rawType, got)
		}
		if got["permission"] != nil {
			t.Fatalf("guest type=%q unexpectedly dispatched permission fallback: %+v", rawType, got)
		}
	}

	// 2. Non-ask_question or empty/unknown types from guest must fail closed with 403 and 0 upstream calls.
	beforeCalls := interactionCalls.Load()
	for _, badType := range []string{"permission", "PERMISSION", "run_command", "unknown_type", ""} {
		payload := `{"cascadeId":"cas-guest-1","trajectoryId":"traj-guest-1","stepIndex":2,"type":` + strconv.Quote(badType) + `,"allow":true}`
		req := httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", bytes.NewBufferString(payload))
		req = req.WithContext(context.WithValue(req.Context(), auth.GuestShareContextKey, sh))
		rr := httptest.NewRecorder()
		p.HandleCascadeInteraction(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("guest bad type=%q expected 403, got %d: %s", badType, rr.Code, rr.Body.String())
		}
	}
	if interactionCalls.Load() != beforeCalls {
		t.Fatalf("blocked guest interactions must not hit upstream (delta=%d)", interactionCalls.Load()-beforeCalls)
	}

	// 3. Host (non-guest) legacy empty type remains backward-compatible via default: permission.
	mu.Lock()
	lastInteraction = nil
	mu.Unlock()
	hostReq := httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction",
		bytes.NewBufferString(`{"cascadeId":"cas-guest-1","trajectoryId":"traj-guest-1","stepIndex":2,"type":"","allow":true,"scope":1}`))
	hostRR := httptest.NewRecorder()
	p.HandleCascadeInteraction(hostRR, hostReq)
	if hostRR.Code != http.StatusOK {
		t.Fatalf("host legacy interaction expected 200, got %d: %s", hostRR.Code, hostRR.Body.String())
	}
	mu.Lock()
	hostGot := lastInteraction
	mu.Unlock()
	if hostGot["permission"] == nil {
		t.Fatalf("expected host legacy empty type to preserve permission default fallback, got %+v", hostGot)
	}
}

// #18-4: Desktop Web ConnectRPC UpdateConversationAnnotations must sync active guest share
// PermissionMode and trigger stream touch notifications (for both permissionPreset & permission_preset),
// and enforce MGY_DISABLE_TURBO on snake_case permission_preset too.
func TestPhase2_UpdateConversationAnnotationsSyncsGuestSharePermission(t *testing.T) {
	testutil.TempHome(t)

	p := &Proxy{}
	t.Cleanup(p.Shutdown)
	st := auth.NewGuestShareStore()
	t.Cleanup(st.Close)
	p.SetGuestShareHostConfig(GuestShareHostConfig{Store: st})

	cid := "11111111-2222-3333-4444-555555555555"
	sh, _, _, _, err := st.Create(auth.CreateGuestShareParams{
		CascadeID:      cid,
		FromStepIndex:  0,
		PermissionMode: "default",
		TTL:            time.Hour,
	})
	if err != nil {
		t.Fatalf("create guest share: %v", err)
	}

	okRP := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})

	touchCh, unreg := p.registerStreamTouchListener(cid)
	defer unreg()

	// 1. camelCase permissionPreset -> turbo updates share & notifies stream touch
	req1 := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		bytes.NewBufferString(`{"cascadeId":"`+cid+`","annotations":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}`))
	rec1 := httptest.NewRecorder()
	p.handleUpdateConversationAnnotations(rec1, req1, okRP, req1.URL.Path)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}
	got1, ok := st.GetByID(sh.ShareID)
	if !ok || got1.PermissionMode != "turbo" {
		t.Fatalf("expected guest share permissionMode=turbo, got %+v", got1)
	}
	select {
	case <-touchCh:
	default:
		t.Fatal("expected stream touch notification after permissionPreset update")
	}

	// 2. snake_case permission_preset -> strict updates share & notifies stream touch
	req2 := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		bytes.NewBufferString(`{"cascadeId":"`+cid+`","annotations":{"permission_preset":"AGENT_PERMISSION_PRESET_REQUEST_REVIEW"}}`))
	rec2 := httptest.NewRecorder()
	p.handleUpdateConversationAnnotations(rec2, req2, okRP, req2.URL.Path)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for snake_case, got %d: %s", rec2.Code, rec2.Body.String())
	}
	got2, ok := st.GetByID(sh.ShareID)
	if !ok || got2.PermissionMode != "strict" {
		t.Fatalf("expected guest share permissionMode=strict, got %+v", got2)
	}
	select {
	case <-touchCh:
	default:
		t.Fatal("expected stream touch notification after snake_case permission_preset update")
	}

	// 3. MGY_DISABLE_TURBO must also block snake_case permission_preset=TURBO
	t.Setenv("MGY_DISABLE_TURBO", "1")
	req3 := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		bytes.NewBufferString(`{"cascadeId":"`+cid+`","annotations":{"permission_preset":"AGENT_PERMISSION_PRESET_TURBO"}}`))
	rec3 := httptest.NewRecorder()
	p.handleUpdateConversationAnnotations(rec3, req3, okRP, req3.URL.Path)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when MGY_DISABLE_TURBO=1 with snake_case permission_preset, got %d", rec3.Code)
	}
}

// #18-5: isWithinMemoryRoots & POST /gateway/memories delete must never allow deleting directory roots
// (~/.agents/rules, ~/.gemini/antigravity/memories, <ws>/.agents/rules), while allowing GEMINI.md and child .md files.
func TestPhase2_MemoryRootDirectoryCannotBeDeleted(t *testing.T) {
	home := testutil.TempHome(t)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	globalRulesDir := filepath.Join(home, ".agents", "rules")
	memoriesDir := filepath.Join(home, ".gemini", "antigravity", "memories")
	geminiMD := filepath.Join(home, ".gemini", "GEMINI.md")
	wsDir := filepath.Join(home, "proj")
	wsRulesDir := filepath.Join(wsDir, ".agents", "rules")
	wsRuleFile := filepath.Join(wsRulesDir, "keep.md")

	for _, d := range []string{globalRulesDir, memoriesDir, wsRulesDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(geminiMD, []byte("# Global"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wsRuleFile, []byte("# Rule"), 0o644); err != nil {
		t.Fatal(err)
	}

	roots := allowedMemoryRoots(wsDir)
	for _, dirRoot := range []string{globalRulesDir, memoriesDir, wsRulesDir} {
		if isWithinMemoryRoots(dirRoot, roots) {
			t.Fatalf("directory root %q must NOT pass isWithinMemoryRoots", dirRoot)
		}
	}
	if !isWithinMemoryRoots(geminiMD, roots) {
		t.Fatalf("file root %q should pass isWithinMemoryRoots", geminiMD)
	}
	if !isWithinMemoryRoots(wsRuleFile, roots) {
		t.Fatalf("child markdown file %q should pass isWithinMemoryRoots", wsRuleFile)
	}

	p := &Proxy{}
	t.Cleanup(p.Shutdown)
	body, _ := json.Marshal(map[string]string{
		"action":    "delete",
		"path":      globalRulesDir,
		"workspace": wsDir,
	})
	req := httptest.NewRequest(http.MethodPost, "/gateway/memories", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	p.HandleMemories(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("deleting memory root directory expected 403, got %d: %s", rr.Code, rr.Body.String())
	}
	if _, err := os.Stat(globalRulesDir); err != nil {
		t.Fatalf("memory root directory must still exist after rejected delete: %v", err)
	}
}

// #18-6: HandleCascadeSteps must reject out-of-scope guest cascadeId BEFORE any upstream RPC.
func TestPhase2_HandleCascadeStepsRejectsOutOfScopeGuestBeforeUpstream(t *testing.T) {
	var upstreamCalls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		http.Error(w, "should not hit upstream", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	sh := &auth.GuestShare{
		ShareID:       "sh-scope-1",
		CascadeID:     "cas-allowed",
		FromStepIndex: 2,
		Mode:          auth.GuestShareModeReadOnly,
		Status:        auth.GuestShareStatusActive,
	}
	req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps?cascadeId=cas-other&limit=20", nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.GuestShareContextKey, sh))
	rr := httptest.NewRecorder()
	p.HandleCascadeSteps(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("out-of-scope guest HandleCascadeSteps expected 403, got %d: %s", rr.Code, rr.Body.String())
	}
	if upstreamCalls.Load() != 0 {
		t.Fatalf("out-of-scope guest must be rejected before hitting upstream (calls=%d)", upstreamCalls.Load())
	}
}

// #18-7: cascadeStreamHub Subscribe/unsub must serialize SetActiveStream/ClearActiveStream under h.mu
// without races or wiping a live subscriber's active stream state.
func TestPhase2_StreamHubActiveStreamConcurrency(t *testing.T) {
	p := &Proxy{}
	t.Cleanup(p.Shutdown)
	hub := &cascadeStreamHub{}

	const cid = "cas-hub-race"
	key := cascadeStreamHubKey{cascadeID: cid, uiLang: "en"}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				_, unsub := hub.Subscribe(p, key, "Title")
				_, _ = p.ActiveStream()
				unsub()
			}
		}()
	}
	wg.Wait()

	// After all goroutines unsubscribe, active stream must be empty.
	if gotID, _ := p.ActiveStream(); gotID != "" {
		t.Fatalf("expected empty active stream after all unsubscribed, got %q", gotID)
	}

	// Sequential handoff: first unsub then second subscribe leaves active stream set to cid.
	_, unsub1 := hub.Subscribe(p, key, "First")
	unsub1()
	_, unsub2 := hub.Subscribe(p, key, "Second")
	if gotID, gotTitle := p.ActiveStream(); gotID != cid || gotTitle != "Second" {
		t.Fatalf("expected active stream (%q, Second), got (%q, %q)", cid, gotID, gotTitle)
	}
	unsub2()
	if gotID, _ := p.ActiveStream(); gotID != "" {
		t.Fatalf("expected empty active stream after final unsub, got %q", gotID)
	}
}

// #18-8: cachedSensitiveAntigravityDataDirs caches without re-allocating on steady state,
// invalidates on setActiveAntigravityDataDir / env change, and fallback search remains safe.
func TestPhase2_SensitiveAGDirsCacheAndFallbackSearchSafety(t *testing.T) {
	home := testutil.TempHome(t)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	dirs1 := cachedSensitiveAntigravityDataDirs()
	dirs2 := cachedSensitiveAntigravityDataDirs()
	if len(dirs1) == 0 || len(dirs1) != len(dirs2) || &dirs1[0] != &dirs2[0] {
		t.Fatalf("expected cachedSensitiveAntigravityDataDirs cache hit returning same backing slice")
	}

	customDir := filepath.Join(home, "custom-ag-data")
	if err := os.MkdirAll(filepath.Join(customDir, "daemon"), 0o755); err != nil {
		t.Fatal(err)
	}
	daemonFile := filepath.Join(customDir, "daemon", "ls_123.json")
	if err := os.WriteFile(daemonFile, []byte(`{"csrf":"secret"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	setActiveAntigravityDataDir(customDir)
	if IsSafeReadableFilePath(daemonFile) {
		t.Fatalf("expected daemon file under active Antigravity data dir to be blocked after cache invalidation")
	}

	// Verify fallback search still blocks sensitive files (.env, id_rsa) and symlinks while matching safe files.
	ws := filepath.Join(home, "search-ws")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "hello.txt"), []byte("NEEDLE_TOKEN_123\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".env"), []byte("API_KEY=NEEDLE_TOKEN_123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "id_rsa"), []byte("NEEDLE_TOKEN_123\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	codeHits := localFallbackCodeSearch(context.Background(), ws, "NEEDLE_TOKEN_123", false, true, 20)
	if len(codeHits) != 1 || filepath.Base(codeHits[0].Path) != "hello.txt" {
		t.Fatalf("unexpected fallback code search hits: %+v", codeHits)
	}
	fileHits := localFallbackFileSearch(context.Background(), ws, "", false, 20)
	for _, h := range fileHits {
		base := filepath.Base(h.Path)
		if base == ".env" || base == "id_rsa" {
			t.Fatalf("fallback file search leaked sensitive file %q", h.Path)
		}
	}
}

// #9-2: isBlockedAIAssistIP must block 198.18.0.0/15 (RFC 2544 / TUN Fake-IP) without affecting public IPs.
func TestPhase2_AIAssistBlocksFakeIP198_18(t *testing.T) {
	for _, ipStr := range []string{"198.18.0.1", "198.18.0.55", "198.19.255.254"} {
		if !isBlockedAIAssistIP(net.ParseIP(ipStr)) {
			t.Fatalf("expected %s (198.18.0.0/15) to be blocked", ipStr)
		}
	}
	for _, ipStr := range []string{"198.17.255.254", "198.20.0.1", "1.1.1.1"} {
		if isBlockedAIAssistIP(net.ParseIP(ipStr)) {
			t.Fatalf("expected public IP %s NOT to be blocked", ipStr)
		}
	}
}

// #9-3 & #9-5: HandleDesktopIndex must reference /js/e2ee.js?v=17 and honor CF-Visitor HTTPS
// for Secure cookies on both cold-miss and warm-cache paths.
func TestPhase2_DesktopIndexE2EEVersionAndCFVisitorSecureCookie(t *testing.T) {
	desktopIndexCacheMu.Lock()
	desktopIndexCacheHTML = make(map[string][]byte)
	desktopIndexCachePort = 0
	desktopIndexCacheToken = ""
	desktopIndexCacheMu.Unlock()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Antigravity</title></head><body><script>window.__APP_CONFIG__={"csrfToken":"orig","productName":"antigravity"};</script></body></html>`))
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "csrf-tok-test",
	}
	t.Cleanup(p.Shutdown)

	// 1. Cold miss with CF-Visitor HTTPS (no TLS, no X-Forwarded-Proto)
	reqCold := httptest.NewRequest(http.MethodGet, "/?lang=en&embed=1", nil)
	reqCold.Header.Set("CF-Visitor", `{"scheme":"https"}`)
	recCold := httptest.NewRecorder()
	p.HandleDesktopIndex(recCold, reqCold)
	if recCold.Code != http.StatusOK {
		t.Fatalf("cold desktop index expected 200, got %d", recCold.Code)
	}
	body := recCold.Body.String()
	if !strings.Contains(body, `/js/e2ee.js?v=17`) || strings.Contains(body, `/js/e2ee.js?v=10`) {
		t.Fatalf("expected /js/e2ee.js?v=17 in desktop index HTML")
	}
	coldCookies := recCold.Result().Cookies()
	if len(coldCookies) < 3 {
		t.Fatalf("expected at least 3 cookies (embed, lang, csrfToken), got %d", len(coldCookies))
	}
	for _, c := range coldCookies {
		if !c.Secure {
			t.Fatalf("cold cookie %q expected Secure=true under CF-Visitor HTTPS", c.Name)
		}
	}

	// 2. Warm cache hit with CF-Visitor HTTPS
	reqWarm := httptest.NewRequest(http.MethodGet, "/?lang=en&embed=1", nil)
	reqWarm.Header.Set("CF-Visitor", `{"scheme":"https"}`)
	recWarm := httptest.NewRecorder()
	p.HandleDesktopIndex(recWarm, reqWarm)
	if recWarm.Code != http.StatusOK {
		t.Fatalf("warm desktop index expected 200, got %d", recWarm.Code)
	}
	for _, c := range recWarm.Result().Cookies() {
		if !c.Secure {
			t.Fatalf("warm cached cookie %q expected Secure=true under CF-Visitor HTTPS", c.Name)
		}
	}

	// 3. Plain HTTP without CF-Visitor / X-Forwarded-Proto keeps Secure=false
	reqHTTP := httptest.NewRequest(http.MethodGet, "/?lang=en&embed=1", nil)
	recHTTP := httptest.NewRecorder()
	p.HandleDesktopIndex(recHTTP, reqHTTP)
	if recHTTP.Code != http.StatusOK {
		t.Fatalf("plain HTTP desktop index expected 200, got %d", recHTTP.Code)
	}
	for _, c := range recHTTP.Result().Cookies() {
		if c.Secure {
			t.Fatalf("plain HTTP cookie %q expected Secure=false", c.Name)
		}
	}
}
