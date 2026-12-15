package proxy

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/testutil"
)

func TestAuditWave4_VideoMagicRejectsHLSAndFFConcatAndSymlink(t *testing.T) {
	dir := t.TempDir()

	hlsPath := filepath.Join(dir, "evil.mp4")
	if err := os.WriteFile(hlsPath, []byte("#EXTM3U\n#EXT-X-MEDIA-SEQUENCE:0\nhttp://127.0.0.1:8080/secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hasSafeLocalVideoMagic(hlsPath) {
		t.Fatal("expected HLS playlist spoofed as .mp4 to be rejected")
	}
	if _, ok := probeVideoMetadata(context.Background(), "/nonexistent/ffprobe", hlsPath); ok {
		t.Fatal("expected probeVideoMetadata to reject HLS file before invoking ffprobe")
	}
	if err := runVideoTranscode(context.Background(), "/nonexistent/ffmpeg", hlsPath, filepath.Join(dir, "out.mp4"), "scale=720:-2"); err == nil || !strings.Contains(err.Error(), "rejected non-video") {
		t.Fatalf("expected runVideoTranscode to reject HLS header early, got %v", err)
	}

	concatPath := filepath.Join(dir, "concat.mp4")
	if err := os.WriteFile(concatPath, []byte("ffconcat version 1.0\nfile /etc/passwd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hasSafeLocalVideoMagic(concatPath) {
		t.Fatal("expected ffconcat spoofed as .mp4 to be rejected")
	}

	// Valid ISO-BMFF MP4 magic passes; symlink to it must be rejected via O_NOFOLLOW.
	validPath := filepath.Join(dir, "real.mp4")
	mp4Hdr := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 0x00, 0x00, 0x00, 0x00}
	if err := os.WriteFile(validPath, mp4Hdr, 0o600); err != nil {
		t.Fatal(err)
	}
	if !hasSafeLocalVideoMagic(validPath) {
		t.Fatal("expected valid MP4 ftyp header to pass magic check")
	}
	symPath := filepath.Join(dir, "link.mp4")
	if err := os.Symlink(validPath, symPath); err == nil {
		if hasSafeLocalVideoMagic(symPath) {
			t.Fatal("expected symlink to video file to be rejected by O_NOFOLLOW")
		}
	}
}

func TestAuditWave4_GitDiscardFromSubdirUsesRepoTopLevel(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git required for regression test: %v", err)
	}
	repo := t.TempDir()
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", repo)

	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	runGit("config", "core.autocrlf", "false")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")

	subDir := filepath.Join(repo, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Commit sub/target.txt so it is a legitimate tracked file inside sub/.
	if err := os.WriteFile(filepath.Join(subDir, "target.txt"), []byte("keep-sub-tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "sub/target.txt")
	runGit("commit", "-m", "init")

	// Create an untracked file at repo root with the same basename ("target.txt").
	rootUntracked := filepath.Join(repo, "target.txt")
	if err := os.WriteFile(rootUntracked, []byte("untracked-at-root\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := &Proxy{}
	body, _ := json.Marshal(map[string]interface{}{
		"repoPath": subDir,
		"paths":    []string{"target.txt"},
	})
	rec := httptest.NewRecorder()
	p.HandleGitExtra(rec, httptest.NewRequest(http.MethodPost, "/gateway/git/discard", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on discard, got %d: %s", rec.Code, rec.Body.String())
	}

	// Tracked sub/target.txt must NOT be deleted; root untracked target.txt MUST be removed.
	gotSub, err := os.ReadFile(filepath.Join(subDir, "target.txt"))
	if err != nil || string(gotSub) != "keep-sub-tracked\n" {
		t.Fatalf("sub/target.txt was wrongly modified or deleted: err=%v content=%q", err, string(gotSub))
	}
	if _, err := os.Stat(rootUntracked); !os.IsNotExist(err) {
		t.Fatalf("expected root untracked target.txt to be removed, stat err=%v", err)
	}
}

func TestAuditWave4_ContextScopeSnakeCaseAndMentionsFiltering(t *testing.T) {
	home := testutil.TempHome(t)
	ws := filepath.Join(home, "Projects", "demo")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", ws)

	safeFile := filepath.Join(ws, "main.go")
	if err := os.WriteFile(safeFile, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envFile := filepath.Join(ws, ".env")
	if err := os.WriteFile(envFile, []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sshKey := filepath.Join(sshDir, "id_rsa")
	if err := os.WriteFile(sshKey, []byte("-----BEGIN OPENSSH PRIVATE KEY-----\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. validateRawScopeItems must reject proto3 snake_case text_block referencing sensitive/outside file
	// specifically via file_line_range.absolute_uri path validation (not empty-content early exit).
	snakePayload := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"item": map[string]interface{}{
					"text_block": map[string]interface{}{
						"content": "quoted snippet",
						"file_line_range": map[string]interface{}{
							"absolute_uri": filePathToURI(sshKey),
							"start_line":   1,
							"end_line":     5,
						},
						"display_label": "id_rsa",
					},
				},
			},
		},
	}
	if err := validateRawScopeItems(snakePayload); err == nil {
		t.Fatal("expected validateRawScopeItems to reject snake_case text_block pointing to ~/.ssh/id_rsa")
	} else if !strings.Contains(err.Error(), "context path not allowed") {
		t.Fatalf("expected path validation rejection (\"context path not allowed\"), got: %v", err)
	}

	// 1b. A valid workspace snake_case text_block + file_line_range must succeed and normalize to camelCase.
	validSnakeScope := map[string]interface{}{
		"text_block": map[string]interface{}{
			"content": "package main",
			"file_line_range": map[string]interface{}{
				"absolute_uri": filePathToURI(safeFile),
				"start_line":   1,
				"end_line":     1,
			},
			"display_label": "main.go",
		},
	}
	if err := validateRawScopeItems(map[string]interface{}{
		"items": []interface{}{map[string]interface{}{"item": validSnakeScope}},
	}); err != nil {
		t.Fatalf("expected valid workspace snake_case text_block to pass validation, got: %v", err)
	}
	normScope, err := sanitizeContextScopeItem(validSnakeScope)
	if err != nil {
		t.Fatalf("sanitizeContextScopeItem failed on valid snake_case text_block: %v", err)
	}
	tb, _ := normScope["textBlock"].(map[string]interface{})
	flr, _ := tb["fileLineRange"].(map[string]interface{})
	if tb == nil || flr == nil || flr["absoluteUri"] == "" || flr["startLine"] != 1 || flr["endLine"] != 1 || tb["displayLabel"] != "main.go" {
		t.Fatalf("expected camelCase normalization of snake_case text_block, got %+v", normScope)
	}

	// 2. validateRawScopeItems must reject javascript: link URLs.
	linkPayload := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"item": map[string]interface{}{
					"link": map[string]interface{}{
						"url": "javascript:alert(1)",
					},
				},
			},
		},
	}
	if err := validateRawScopeItems(linkPayload); err == nil {
		t.Fatal("expected validateRawScopeItems to reject javascript: link URL")
	}

	// 3. HandleContextMentions must filter out sensitive files returned by upstream GetMatchingContextScopeItems.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetMatchingContextScopeItems") {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"items": []map[string]interface{}{
					{"file": map[string]string{"absoluteUri": filePathToURI(safeFile)}},
					{"file": map[string]string{"absoluteUri": filePathToURI(envFile)}},
					{"file": map[string]string{"absoluteUri": filePathToURI(sshKey)}},
				},
			})
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	reqBody, _ := json.Marshal(map[string]interface{}{
		"cascadeId": "cid-1",
		"query":     "",
	})
	rec := httptest.NewRecorder()
	p.HandleContextMentions(rec, httptest.NewRequest(http.MethodPost, "/gateway/context/mentions", bytes.NewReader(reqBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleContextMentions status=%d body=%s", rec.Code, rec.Body.String())
	}
	bodyStr := rec.Body.String()
	if !strings.Contains(bodyStr, "main.go") {
		t.Fatalf("expected safe file main.go in mentions response: %s", bodyStr)
	}
	if strings.Contains(bodyStr, ".env") || strings.Contains(bodyStr, "id_rsa") {
		t.Fatalf("expected sensitive files filtered from mentions response, got: %s", bodyStr)
	}
}

func TestAuditWave4_WeChatArchiveRejectsSymlinkAndEntryBomb(t *testing.T) {
	dir := t.TempDir()

	// 1. Entry-count bomb (> maxWeChatZipEntries)
	bombZip := filepath.Join(dir, "bomb.zip")
	f, err := os.Create(bombZip)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for i := 0; i < maxWeChatZipEntries+1; i++ {
		if _, err := zw.Create(fmt.Sprintf("f%05d.txt", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseWeChatZipFile(bombZip); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Fatalf("expected entry-count bomb error, got %v", err)
	}

	// 2. Symlink ZIP rejected via openZipNoFollow (O_NOFOLLOW)
	realZip := filepath.Join(dir, "real.zip")
	rf, err := os.Create(realZip)
	if err != nil {
		t.Fatal(err)
	}
	rzw := zip.NewWriter(rf)
	w, _ := rzw.Create("note.txt")
	_, _ = w.Write([]byte("hello"))
	_ = rzw.Close()
	_ = rf.Close()

	symZip := filepath.Join(dir, "sym.zip")
	if err := os.Symlink(realZip, symZip); err == nil {
		if _, _, err := openZipNoFollow(symZip); err == nil {
			t.Fatal("expected openZipNoFollow to reject symlink ZIP")
		}
	}
}

func TestAuditWave4_NativeMemoryScopeRejectsTraversal(t *testing.T) {
	home := testutil.TempHome(t)
	_ = home

	for _, bad := range []string{"", ".", "..", "../.ssh", "a/b", "a\\b", ".hidden", "bad scope", "foo..bar/baz"} {
		if isValidNativeMemoryScope(bad) {
			t.Fatalf("expected isValidNativeMemoryScope(%q) == false", bad)
		}
	}
	for _, good := range []string{"default", "project_1.0-main", "WorkspaceA"} {
		if !isValidNativeMemoryScope(good) {
			t.Fatalf("expected isValidNativeMemoryScope(%q) == true", good)
		}
	}

	p := &Proxy{}
	body, _ := json.Marshal(map[string]string{
		"action":      "upsert",
		"scope":       "native",
		"nativeScope": "../../.ssh",
		"title":       "evil",
		"content":     "key",
	})
	rec := httptest.NewRecorder()
	p.HandleMemories(rec, httptest.NewRequest(http.MethodPost, "/gateway/memories", bytes.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for traversal nativeScope, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAuditWave4_ProjectTrustValidatesPaths(t *testing.T) {
	home := testutil.TempHome(t)
	allowed := filepath.Join(home, "Projects")
	if err := os.MkdirAll(allowed, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", allowed)

	outside := t.TempDir()
	p := &Proxy{}
	for _, badPath := range []string{"/", outside} {
		body, _ := json.Marshal(map[string]interface{}{
			"projectId": "proj-1",
			"paths":     []string{badPath},
			"trusted":   true,
		})
		rec := httptest.NewRecorder()
		p.HandleProjectTrust(rec, httptest.NewRequest(http.MethodPost, "/gateway/projects/trust", bytes.NewReader(body)))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for untrusted path %q, got %d: %s", badPath, rec.Code, rec.Body.String())
		}
	}
}

func TestAuditWave4_AttachmentNameSanitizesWindowsChars(t *testing.T) {
	got := sanitizeAttachmentName(`foo:bar*baz?"<x>|y.txt`)
	for _, bad := range []string{":", "*", "?", `"`, "<", ">", "|"} {
		if strings.Contains(got, bad) {
			t.Fatalf("sanitizeAttachmentName left illegal char %q in %q", bad, got)
		}
	}
}

func TestAuditWave4_SlowMediaSendRecoversAbortHandlerPanic(t *testing.T) {
	testutil.TempHome(t)

	// Upstream writes 200 OK with Content-Length: 100 then hijacks and drops connection mid-body,
	// forcing httputil.ReverseProxy to panic(http.ErrAbortHandler) inside the isEdgeSlowMedia goroutine.
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if hj, ok := w.(http.Hijacker); ok {
			conn, buf, err := hj.Hijack()
			if err == nil {
				_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{\"partial\":")
				_ = buf.Flush()
				_ = conn.Close()
				return
			}
		}
		w.WriteHeader(http.StatusInternalServerError)
	})
	t.Cleanup(p.Shutdown)

	gw := httptest.NewServer(http.HandlerFunc(p.ServeHTTP))
	t.Cleanup(gw.Close)

	payload, _ := json.Marshal(map[string]interface{}{
		"cascadeId":       "cid-abort-recover",
		"clientMessageId": "cmsg-abort-1",
		"items":           []map[string]string{{"text": "watch this"}},
		"media": []map[string]string{
			{"mimeType": "video/mp4", "uri": "file:///tmp/fake.mp4"},
		},
	})
	req, err := http.NewRequest(http.MethodPost, gw.URL+"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("CF-Ray", "audit-ray-1") // triggers isEdgeSlowMedia goroutine path

	resp, err := gw.Client().Do(req)
	if err != nil {
		t.Fatalf("gateway request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502 Bad Gateway after recovered http.ErrAbortHandler, got %d", resp.StatusCode)
	}
}

func TestAuditWave4_HashStepModeToolCallsAndIncrementalPreparingTools(t *testing.T) {
	s1 := &TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
		Status: "CORTEX_STEP_STATUS_GENERATING",
		PlannerResponse: &TrajectoryPlannerResponse{
			Response: "checking",
			ToolCalls: []TrajectoryPlannerToolCall{
				{ID: "tc-1", Name: "run_command", ArgumentsJson: `{"cmd":"ls"}`},
			},
		},
	}
	s2 := &TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
		Status: "CORTEX_STEP_STATUS_GENERATING",
		PlannerResponse: &TrajectoryPlannerResponse{
			Response: "checking",
			ToolCalls: []TrajectoryPlannerToolCall{
				{ID: "tc-1", Name: "run_command", ArgumentsJson: `{"cmd":"ls -la"}`},
			},
		},
	}
	if hashStepMode(s1, false) == hashStepMode(s2, false) {
		t.Fatal("expected hashStepMode(includePlannerText=false) to differ when PlannerResponse.ToolCalls changes")
	}

	// Place a PLANNER_RESPONSE with preparing ToolCalls right on checkpoint stride boundary (idx = stepParseCheckpointStride).
	steps := make([]TrajectoryStep, 0, stepParseCheckpointStride+2)
	for i := 0; i < stepParseCheckpointStride; i++ {
		steps = append(steps, TrajectoryStep{
			Type:   "CORTEX_STEP_TYPE_VIEW_FILE",
			Status: "CORTEX_STEP_STATUS_DONE",
			ViewFile: &struct {
				AbsolutePathURI string `json:"absolutePathUri,omitempty"`
				StartLine       int    `json:"startLine,omitempty"`
				EndLine         int    `json:"endLine,omitempty"`
			}{
				AbsolutePathURI: fmt.Sprintf("file:///tmp/f%d.go", i),
			},
		})
	}
	steps = append(steps, TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
		Status: "CORTEX_STEP_STATUS_GENERATING",
		PlannerResponse: &TrajectoryPlannerResponse{
			ToolCalls: []TrajectoryPlannerToolCall{
				{ID: "tc-boundary", Name: "view_file", ArgumentsJson: `{"AbsolutePath":"/tmp/target.go"}`},
			},
		},
	})
	hashes1 := make([]uint64, len(steps))
	for i := range steps {
		hashes1[i] = hashStepMode(&steps[i], true)
	}
	msgs1, _, cache1 := buildTrajectoryMessagesIncremental("cid-boundary", steps, hashes1, nil)
	if len(msgs1) == 0 {
		t.Fatal("expected initial parse to produce messages")
	}

	// Next poll: the child tool step materializes right after the planner step.
	steps2 := append(append([]TrajectoryStep(nil), steps...), TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_VIEW_FILE",
		Status: "CORTEX_STEP_STATUS_DONE",
		ViewFile: &struct {
			AbsolutePathURI string `json:"absolutePathUri,omitempty"`
			StartLine       int    `json:"startLine,omitempty"`
			EndLine         int    `json:"endLine,omitempty"`
		}{
			AbsolutePathURI: "file:///tmp/target.go",
		},
	})
	hashes2 := make([]uint64, len(steps2))
	for i := range steps2 {
		hashes2[i] = hashStepMode(&steps2[i], true)
	}
	msgsInc, _, _ := buildTrajectoryMessagesIncremental("cid-boundary", steps2, hashes2, cache1)
	msgsFull, _, _ := buildTrajectoryMessagesIncremental("cid-boundary", steps2, hashes2, nil)

	countPreparing := func(list []CascadeMessageItem) int {
		n := 0
		for _, m := range list {
			for _, td := range m.ToolDetails {
				if td.Status == "preparing" {
					n++
				}
			}
		}
		return n
	}
	if countPreparing(msgsInc) != 0 {
		t.Fatalf("incremental parse leaked preparing tool ghost(s): inc=%d full=%d", countPreparing(msgsInc), countPreparing(msgsFull))
	}
	if len(msgsInc) != len(msgsFull) {
		t.Fatalf("incremental parse message count mismatch: inc=%d full=%d", len(msgsInc), len(msgsFull))
	}
}

func TestAuditWave4_SubagentStaleIdleAndDaemonOnlyTasks(t *testing.T) {
	testutil.TempHome(t)

	now := time.Now().UTC()
	staleMod := now.Add(-12 * time.Hour).Format(time.RFC3339)
	recentMod := now.Add(-1 * time.Minute).Format(time.RFC3339)

	parentID := "parent-stale-sub"
	subID := "sub-stale-idle"
	daemonParentID := "parent-daemon-only"

	rawSummaries := map[string]interface{}{
		"trajectorySummaries": map[string]interface{}{
			parentID: map[string]interface{}{
				"summary":          "Parent Chat",
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"stepCount":        3,
				"lastModifiedTime": recentMod,
			},
			subID: map[string]interface{}{
				"summary":          "Stale Subagent",
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"stepCount":        2,
				"lastModifiedTime": staleMod,
				"trajectoryMetadata": map[string]interface{}{
					"parentConversationId": parentID,
				},
				// Pending async work flag on an old (>6h) IDLE subagent must not keep parent running forever.
				"runningTasks": []map[string]interface{}{{"id": "t1", "status": "RUNNING"}},
			},
			daemonParentID: map[string]interface{}{
				"summary":          "Daemon Only Chat",
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"stepCount":        4,
				"lastModifiedTime": recentMod,
				"hasRunningTasks":  true, // stale upstream flag from daemon-only task
			},
		},
	}
	bodyBytes, _ := json.Marshal(rawSummaries)
	entries, parsedIdx := parseAllTrajectoriesWithEntries(bodyBytes)

	// Seed fresh summary enrichment confirming daemonParentID has NO active non-daemon running tasks.
	defaultSummaryEnrichment.RecordFromDetails(daemonParentID, 4, recentMod, "CASCADE_RUN_STATUS_IDLE", TrajectoryDetails{
		RunningTasks: []RunningTaskItem{{ID: "daemon-1", CommandLine: "dev server", IsDaemon: true}},
	}, false)
	t.Cleanup(func() {
		defaultSummaryEnrichment.Invalidate(daemonParentID)
	})

	p := &Proxy{
		activePort:  12345,
		activeToken: "tok",
	}
	p.allTrajectories.port = 12345
	p.allTrajectories.token = "tok"
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.entries = entries
	p.allTrajectories.body = bodyBytes
	p.allTrajectories.parsed = parsedIdx

	summary := p.computeGatewaySummary(context.Background(), false)
	if summary == nil {
		t.Fatal("expected non-nil GatewaySummary")
	}
	if summary.RunningCount != 0 {
		t.Fatalf("expected RunningCount=0 (stale idle subagent ignored and daemon-only task cleared), got %d", summary.RunningCount)
	}
}

func TestAuditWave4_OverlayDiskReadStateClearsOmittedUnread(t *testing.T) {
	dir := t.TempDir()
	annDir := filepath.Join(dir, "annotations")
	if err := os.MkdirAll(annDir, 0o700); err != nil {
		t.Fatal(err)
	}
	const cid = "cid-unread-clear"
	viewTime := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	// Proto3 omits marked_as_unread when false; only last_user_view_time is written.
	pbtxt := fmt.Sprintf("last_user_view_time: {\n  seconds: %d\n}\n", viewTime.Unix())
	if err := os.WriteFile(filepath.Join(annDir, cid+".pbtxt"), []byte(pbtxt), 0o600); err != nil {
		t.Fatal(err)
	}
	invalidateAnnotationCache(cid)
	t.Cleanup(func() { invalidateAnnotationCache(cid) })

	summary := map[string]interface{}{
		"annotations": map[string]interface{}{
			"lastUserViewTime": viewTime.Format(time.RFC3339),
			"markedAsUnread":   true,
		},
	}
	overlayDiskReadStateInDirs([]string{dir}, cid, summary)
	ann, _ := summary["annotations"].(map[string]interface{})
	if ann == nil || ann["markedAsUnread"] != false {
		t.Fatalf("expected markedAsUnread to be cleared to false, got %+v", ann)
	}
}

func TestAuditWave4_DraftDeleteStaleBaseRevContracts(t *testing.T) {
	testutil.TempHome(t)
	draftsMu.Lock()
	draftsLoaded = false
	draftsStore = nil
	draftsGlobalRev = 0
	draftsMu.Unlock()

	p := &Proxy{}
	scopeSent := "conv:audit-draft-sent"

	// 1. PUT draft rev 1 -> mark sent (rev 2 tombstone) -> stale DELETE(baseRev=1) must return 200 superseded_by_sent.
	putBody, _ := json.Marshal(map[string]interface{}{
		"scopeKey":    scopeSent,
		"text":        "hello sent draft",
		"deviceId":    "devA",
		"deviceLabel": "Phone",
	})
	recPut := httptest.NewRecorder()
	p.HandleDrafts(recPut, httptest.NewRequest(http.MethodPut, "/gateway/drafts", bytes.NewReader(putBody)))
	if recPut.Code != http.StatusOK {
		t.Fatalf("PUT draft failed: %d %s", recPut.Code, recPut.Body.String())
	}

	MarkDraftSentFromPayload("audit-draft-sent", []byte(`{"text":"hello sent draft"}`), scopeSent)

	recDelSent := httptest.NewRecorder()
	p.HandleDrafts(recDelSent, httptest.NewRequest(
		http.MethodDelete,
		"/gateway/drafts?scopeKey="+url.QueryEscape(scopeSent)+"&baseRev=1&reason=cleared&deviceId=devA",
		nil,
	))
	if recDelSent.Code != http.StatusOK {
		t.Fatalf("expected 200 superseded_by_sent on stale DELETE against sent tombstone, got %d: %s", recDelSent.Code, recDelSent.Body.String())
	}
	var sentResp map[string]interface{}
	if err := json.Unmarshal(recDelSent.Body.Bytes(), &sentResp); err != nil || sentResp["status"] != "superseded_by_sent" {
		t.Fatalf("expected status=superseded_by_sent, got %s", recDelSent.Body.String())
	}
	draftsMu.Lock()
	tomb := draftsStore[scopeSent]
	draftsMu.Unlock()
	if tomb == nil || !tomb.Deleted || tomb.DeletedReason != "sent" || tomb.SentTextHash == "" {
		t.Fatalf("expected sent tombstone with SentTextHash preserved, got %+v", tomb)
	}

	// 2. Same-device stale DELETE against newer non-deleted draft must return 409 Conflict.
	scopeActive := "conv:audit-draft-active"
	for _, txt := range []string{"v1", "v2"} {
		b, _ := json.Marshal(map[string]interface{}{
			"scopeKey": scopeActive,
			"text":     txt,
			"deviceId": "devSame",
			"force":    true,
		})
		r := httptest.NewRecorder()
		p.HandleDrafts(r, httptest.NewRequest(http.MethodPut, "/gateway/drafts", bytes.NewReader(b)))
		if r.Code != http.StatusOK {
			t.Fatalf("PUT %s failed: %d %s", txt, r.Code, r.Body.String())
		}
	}
	recConflict := httptest.NewRecorder()
	p.HandleDrafts(recConflict, httptest.NewRequest(
		http.MethodDelete,
		"/gateway/drafts?scopeKey="+url.QueryEscape(scopeActive)+"&baseRev=1&reason=cleared&deviceId=devSame",
		nil,
	))
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on same-device stale DELETE, got %d: %s", recConflict.Code, recConflict.Body.String())
	}
}

func TestAuditWave4_CheckLibreDoesNotHoldMutexAcrossNetwork(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var closeOnce sync.Once
	t.Cleanup(func() { closeOnce.Do(func() { close(release) }) })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/languages" {
			select {
			case <-started:
			default:
				close(started)
			}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"code":"en"},{"code":"zh"}]`))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	p := &Proxy{aiAssistClient: srv.Client()}
	origin := &machineOrigin{sem: make(chan struct{}, 2)}
	req := machineRequest{
		translationSnapshot: translationSnapshot{
			mode: engineLibre,
			base: srv.URL,
		},
		proxy:  p,
		origin: origin,
		target: "zh",
	}

	errCh1 := make(chan error, 1)
	go func() {
		errCh1 <- req.checkLibre(context.Background())
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for /languages request to start")
	}

	// reset() acquires languagesMu; must NOT block while /languages HTTP request is in flight.
	resetDone := make(chan struct{})
	go func() {
		origin.reset()
		close(resetDone)
	}()
	select {
	case <-resetDone:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("origin.reset() blocked on languagesMu while /languages request was in flight")
	}

	// A second concurrent caller with a short timeout must abort promptly via ctx.Done().
	ctx2, cancel2 := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel2()
	if err := req.checkLibre(ctx2); err == nil {
		t.Fatal("expected second concurrent caller to return context deadline error")
	}

	closeOnce.Do(func() { close(release) })
	if err := <-errCh1; err != nil {
		t.Fatalf("first checkLibre failed unexpectedly: %v", err)
	}
}

func TestAuditWave4_DesktopLangAndInterceptorSafety(t *testing.T) {
	// Invalid q-values (NaN, Inf, >1, <0) must be ignored.
	if got := parseTopAcceptLanguageTag("ja;q=NaN, ko;q=Inf, fr;q=2.0, de;q=-0.5, es;q=0.8"); got != "es" {
		t.Fatalf("expected valid es to win over invalid q-values, got %q", got)
	}

	// Every non-English desktopTextInterceptorJS must guard dict lookups with own-property check
	// and use callback replacements to prevent $& / $$ / $' metacharacter expansion.
	nonEnglish := []string{
		i18n.LangZh, i18n.LangZhHant, i18n.LangJa, i18n.LangTr, i18n.LangVi,
		i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe,
		i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl,
		i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}
	for _, lang := range nonEnglish {
		js := desktopTextInterceptorJS(lang)
		if strings.Contains(js, "if (dict[tr])") {
			t.Fatalf("lang %q still uses unguarded dict[tr] lookup", lang)
		}
		if !strings.Contains(js, "Object.prototype.hasOwnProperty.call(dict, tr)") {
			t.Fatalf("lang %q missing Object.prototype.hasOwnProperty.call(dict, tr)", lang)
		}
		if strings.Contains(js, "text.replace(tr, \"") || strings.Contains(js, "text.replace(tr, dict[tr])") {
			t.Fatalf("lang %q still uses string replacement instead of callback in text.replace", lang)
		}
	}

	// desktopLangSwitcherJS must throttle MutationObserver and enforce idle disconnect timeout.
	swJS := desktopLangSwitcherJS(i18n.LangZh, "auto")
	if !strings.Contains(swJS, "requestAnimationFrame") || !strings.Contains(swJS, "idleTimer") {
		t.Fatalf("desktopLangSwitcherJS missing throttled rAF / idleTimer cleanup")
	}
}

func TestAuditWave4_ReactiveTimingAtomicAndStopAllDrains(t *testing.T) {
	// Concurrent atomic swap/load on reactive timing globals must be race-free under -race.
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = reactiveRetryBaseDelay.Load()
			_ = summariesBurstIdleDelay.Load()
			_ = agentStateStreamLinger.Load()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			prev := reactiveRetryBaseDelay.Swap(25 * time.Millisecond)
			reactiveRetryBaseDelay.Store(prev)
		}
	}()
	wg.Wait()

	// reactiveSummariesHub.StopAll() must drain spawned background goroutines cleanly.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/ListProjects") {
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code":"unimplemented"}`))
			return
		}
		w.Header().Set("Content-Type", "application/connect+json")
		w.WriteHeader(http.StatusOK)
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	p.summariesHub.EnsureStarted(p, port)
	time.Sleep(30 * time.Millisecond)
	p.summariesHub.StopAll()

	p.summariesHub.mu.Lock()
	remaining := len(p.summariesHub.activeDone)
	p.summariesHub.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected activeDone cleared after StopAll, got %d", remaining)
	}
}
