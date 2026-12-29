package proxy

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/testutil"
)

func TestCloudFilesContentAndRawReadFileFlow(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	cloudID := "c1a2b3c4-1111-4222-8333-444455556666"
	localID := "d1a2b3c4-1111-4222-8333-444455556666"

	// Create a local conversation file so localID is unambiguously local.
	convDir := filepath.Join(tmpHome, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(convDir, localID+".db"), []byte("sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create a local phone-uploaded attachment inside Multigravity Inbox.
	inboxDir, err := AttachmentInboxDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	inboxFile := filepath.Join(inboxDir, "0123456789abcdef-note.md")
	if err := os.WriteFile(inboxFile, []byte("# Local Inbox Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var readFileCalls int32
	var statUriCalls int32
	var snapshotCalls int32
	var readFileUnimplemented int32

	chunkedDoc := "# 云端项目设计文档\n\n第一段内容。\n" + strings.Repeat("第二段续读内容。", 20)
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x00, 0x00, 0x0d}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					cloudID: map[string]interface{}{
						"trajectoryId": cloudID,
						"cloud":        true,
						"workspaces": []map[string]interface{}{
							{"workspaceFolderAbsoluteUri": "file:///home/antigravity/project"},
						},
					},
					localID: map[string]interface{}{
						"trajectoryId": localID,
						"cloud":        false,
					},
				},
			})

		case strings.HasSuffix(r.URL.Path, "/ReadFile"):
			atomic.AddInt32(&readFileCalls, 1)
			if atomic.LoadInt32(&readFileUnimplemented) == 1 {
				w.WriteHeader(http.StatusNotImplemented)
				_, _ = w.Write([]byte(`{"code":"unimplemented","message":"ReadFile not implemented"}`))
				return
			}
			var req struct {
				URI            string `json:"uri"`
				ConversationID string `json:"conversationId"`
				UserInitiated  bool   `json:"userInitiated"`
				Offset         int64  `json:"offset"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.ConversationID != cloudID {
				t.Errorf("ReadFile unexpectedly called for non-cloud conversation %q", req.ConversationID)
				w.WriteHeader(http.StatusForbidden)
				return
			}

			switch req.URI {
			case "file:///home/antigravity/project/docs/design.md":
				raw := []byte(chunkedDoc)
				const partSize = 32
				start := int(req.Offset)
				if start >= len(raw) {
					_ = json.NewEncoder(w).Encode(map[string]interface{}{"content": "", "truncated": false})
					return
				}
				end := start + partSize
				truncated := true
				if end >= len(raw) {
					end = len(raw)
					truncated = false
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"content":   base64.StdEncoding.EncodeToString(raw[start:end]),
					"truncated": truncated,
				})

			case "file:///home/antigravity/notes.md":
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"content":   base64.StdEncoding.EncodeToString([]byte("# Home Note")),
					"truncated": false,
				})

			case "file:///home/antigravity/project/assets/diagram.png":
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"content":   base64.StdEncoding.EncodeToString(pngBytes),
					"truncated": false,
				})

			case "file:///home/antigravity/project/keynote.key":
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"content":   base64.StdEncoding.EncodeToString([]byte("-----BEGIN OPENSSH PRIVATE KEY-----\nsecret")),
					"truncated": false,
				})

			default:
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":"not_found","message":"file does not exist"}`))
			}

		case strings.HasSuffix(r.URL.Path, "/StatUri"):
			atomic.AddInt32(&statUriCalls, 1)
			var req struct {
				URI            string `json:"uri"`
				ConversationID string `json:"conversationId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.ConversationID == cloudID && req.URI == "file:///home/antigravity/project/stat_only.md" {
				content := []byte("# Loaded via StatUri fallback")
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"normalizedUri": req.URI,
					"size":          strconv.Itoa(len(content)),
					"content":       base64.StdEncoding.EncodeToString(content),
				})
				return
			}
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"not_found","message":"no such file"}`))

		case strings.HasSuffix(r.URL.Path, "/GetArtifactSnapshots"):
			atomic.AddInt32(&snapshotCalls, 1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"artifactSnapshots": []map[string]interface{}{
					{
						"artifactName":        "walkthrough.md",
						"artifactAbsoluteUri": "file:///home/antigravity/.gemini/antigravity/brain/" + cloudID + "/walkthrough.md",
						"content":             "# Old Snapshot",
					},
					{
						"artifactName":        "walkthrough.md",
						"artifactAbsoluteUri": "file:///home/antigravity/.gemini/antigravity/brain/" + cloudID + "/walkthrough.md",
						"content":             "# Latest Cloud Walkthrough\n\nAll checks passed.",
						"artifactMetadata": map[string]interface{}{
							"summary":         "Cloud walkthrough summary",
							"requestFeedback": true,
							"userFacing":      true,
						},
					},
				},
			})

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

	// 1. Cold-start cloud cascade discovery + full file:///home/antigravity URI with #L fragment + chunked ReadFile.
	t.Run("cloud_md_chunked_and_cold_discovery", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/content?uri="+url.QueryEscape("file:///home/antigravity/project/docs/design.md#L10-L20")+"&cascade_id="+cloudID, nil)
		rr := httptest.NewRecorder()
		p.HandleFileContent(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
		}
		var res FileContentResult
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if res.Content != chunkedDoc {
			t.Fatalf("content mismatch: got %q, want %q", res.Content, chunkedDoc)
		}
		if res.Filename != "design.md" {
			t.Fatalf("expected filename design.md, got %q", res.Filename)
		}
	})

	// 2. Repo-root leading-slash, relative path, and tilde path resolution against cloud workspace.
	t.Run("cloud_relative_repo_root_and_tilde_paths", func(t *testing.T) {
		for _, tc := range []struct {
			uri  string
			want string
		}{
			{uri: "/docs/design.md", want: chunkedDoc},
			{uri: "docs/design.md", want: chunkedDoc},
			{uri: "project/docs/design.md", want: chunkedDoc},
			{uri: "~/notes.md", want: "# Home Note"},
		} {
			req := httptest.NewRequest(http.MethodGet,
				"/api/v1/files/content?uri="+url.QueryEscape(tc.uri)+"&cascade_id="+cloudID, nil)
			rr := httptest.NewRecorder()
			p.HandleFileContent(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("uri=%q: expected 200, got %d: %s", tc.uri, rr.Code, rr.Body.String())
			}
			var res FileContentResult
			if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
				t.Fatalf("uri=%q unmarshal: %v", tc.uri, err)
			}
			if res.Content != tc.want {
				t.Fatalf("uri=%q: content mismatch", tc.uri)
			}
		}
	})

	// 3. GetArtifactSnapshots fallback when ReadFile returns 404 for a cloud brain artifact.
	t.Run("cloud_artifact_snapshot_fallback", func(t *testing.T) {
		beforeSnap := atomic.LoadInt32(&snapshotCalls)
		uri := "file:///home/antigravity/.gemini/antigravity/brain/" + cloudID + "/walkthrough.md"
		req := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/content?uri="+url.QueryEscape(uri)+"&cascade_id="+cloudID, nil)
		rr := httptest.NewRecorder()
		p.HandleFileContent(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 via snapshot fallback, got %d: %s", rr.Code, rr.Body.String())
		}
		var res FileContentResult
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if res.Content != "# Latest Cloud Walkthrough\n\nAll checks passed." {
			t.Fatalf("unexpected snapshot content: %q", res.Content)
		}
		if res.Summary != "Cloud walkthrough summary" || !res.RequestFeedback || !res.UserFacing {
			t.Fatalf("unexpected snapshot metadata: %+v", res)
		}
		if atomic.LoadInt32(&snapshotCalls) <= beforeSnap {
			t.Fatalf("expected GetArtifactSnapshots to be invoked")
		}
	})

	// 4. HandleFileRaw download for cloud .md and binary .png.
	t.Run("cloud_raw_download_md_and_binary", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/raw?uri="+url.QueryEscape("file:///home/antigravity/project/docs/design.md")+"&cascade_id="+cloudID+"&download=1", nil)
		rr := httptest.NewRecorder()
		p.HandleFileRaw(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("md raw expected 200, got %d: %s", rr.Code, rr.Body.String())
		}
		if rr.Body.String() != chunkedDoc {
			t.Fatalf("md raw body mismatch")
		}
		if cd := rr.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, "design.md") {
			t.Fatalf("unexpected Content-Disposition: %q", cd)
		}

		pngReq := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/raw?uri="+url.QueryEscape("file:///home/antigravity/project/assets/diagram.png")+"&cascade_id="+cloudID, nil)
		pngRR := httptest.NewRecorder()
		p.HandleFileRaw(pngRR, pngReq)
		if pngRR.Code != http.StatusOK {
			t.Fatalf("png raw expected 200, got %d: %s", pngRR.Code, pngRR.Body.String())
		}
		if string(pngRR.Body.Bytes()) != string(pngBytes) {
			t.Fatalf("png raw bytes mismatch")
		}
	})

	// 5. StatUri fallback when upstream returns 501 Unimplemented on ReadFile.
	t.Run("cloud_stat_uri_fallback_on_unimplemented", func(t *testing.T) {
		atomic.StoreInt32(&readFileUnimplemented, 1)
		t.Cleanup(func() { atomic.StoreInt32(&readFileUnimplemented, 0) })
		beforeStat := atomic.LoadInt32(&statUriCalls)
		req := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/content?uri="+url.QueryEscape("file:///home/antigravity/project/stat_only.md")+"&cascade_id="+cloudID, nil)
		rr := httptest.NewRecorder()
		p.HandleFileContent(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 via StatUri fallback, got %d: %s", rr.Code, rr.Body.String())
		}
		var res FileContentResult
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if res.Content != "# Loaded via StatUri fallback" {
			t.Fatalf("unexpected StatUri content: %q", res.Content)
		}
		if atomic.LoadInt32(&statUriCalls) <= beforeStat {
			t.Fatalf("expected StatUri fallback to be called")
		}
	})

	// 6. Local phone-uploaded Inbox attachment still resolves locally even inside a cloud cascade.
	t.Run("cloud_local_inbox_attachment_stays_local", func(t *testing.T) {
		beforeCalls := atomic.LoadInt32(&readFileCalls)
		req := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/content?uri="+url.QueryEscape("file://"+inboxFile)+"&cascade_id="+cloudID, nil)
		rr := httptest.NewRecorder()
		p.HandleFileContent(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 for local inbox file, got %d: %s", rr.Code, rr.Body.String())
		}
		if atomic.LoadInt32(&readFileCalls) != beforeCalls {
			t.Fatalf("local inbox attachment should not invoke remote ReadFile")
		}
	})

	// 7. Security: sensitive paths, traversal, schemes, and private-key headers are strictly 403 on cloud cascades.
	t.Run("cloud_security_blocks_sensitive_and_traversal", func(t *testing.T) {
		beforeCalls := atomic.LoadInt32(&readFileCalls)
		blocked := []string{
			"file:///home/antigravity/.ssh/id_rsa",
			"file:///home/antigravity/project/.env",
			"file:///home/antigravity/project/.env.production",
			"file:///etc/passwd",
			"file:///proc/self/environ",
			"file:///home/antigravity/../../etc/passwd",
			"../../etc/passwd",
			"http://169.254.169.254/latest/meta-data/",
			"~/.aws/credentials",
		}
		for _, u := range blocked {
			for _, ep := range []string{"/api/v1/files/content", "/api/v1/files/raw"} {
				req := httptest.NewRequest(http.MethodGet, ep+"?uri="+url.QueryEscape(u)+"&cascade_id="+cloudID, nil)
				rr := httptest.NewRecorder()
				if ep == "/api/v1/files/content" {
					p.HandleFileContent(rr, req)
				} else {
					p.HandleFileRaw(rr, req)
				}
				if rr.Code != http.StatusForbidden {
					t.Fatalf("%s uri=%q: expected 403, got %d (%s)", ep, u, rr.Code, rr.Body.String())
				}
				if rr.Header().Get(HeaderMgyError) != ErrCodeFileAccessRestricted {
					t.Fatalf("%s uri=%q: missing X-Mgy-Error=%s", ep, u, ErrCodeFileAccessRestricted)
				}
			}
		}
		if atomic.LoadInt32(&readFileCalls) != beforeCalls {
			t.Fatalf("blocked paths must never invoke upstream ReadFile (delta=%d)", atomic.LoadInt32(&readFileCalls)-beforeCalls)
		}

		// A .key file whose content contains a PEM/OpenSSH private key banner must be blocked (403) on raw download,
		// and text preview must also refuse it without leaking bytes.
		keyRawReq := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/raw?uri="+url.QueryEscape("file:///home/antigravity/project/keynote.key")+"&cascade_id="+cloudID, nil)
		keyRawRR := httptest.NewRecorder()
		p.HandleFileRaw(keyRawRR, keyRawReq)
		if keyRawRR.Code != http.StatusForbidden {
			t.Fatalf("private key banner raw download expected 403, got %d (%s)", keyRawRR.Code, keyRawRR.Body.String())
		}
		if keyRawRR.Header().Get(HeaderMgyError) != ErrCodeFileAccessRestricted {
			t.Fatalf("private key banner raw download missing X-Mgy-Error=%s", ErrCodeFileAccessRestricted)
		}

		keyContentReq := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/content?uri="+url.QueryEscape("file:///home/antigravity/project/keynote.key")+"&cascade_id="+cloudID, nil)
		keyContentRR := httptest.NewRecorder()
		p.HandleFileContent(keyContentRR, keyContentReq)
		if keyContentRR.Code == http.StatusOK || strings.Contains(keyContentRR.Body.String(), "PRIVATE KEY") {
			t.Fatalf("keynote.key text preview must not succeed or leak content: status=%d", keyContentRR.Code)
		}
	})

	// 8. Security: local (non-cloud) cascade MUST NEVER bypass IsSafeReadableFilePath via upstream ReadFile.
	t.Run("local_cascade_never_bypasses_allowlist_via_readfile", func(t *testing.T) {
		beforeCalls := atomic.LoadInt32(&readFileCalls)
		req := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/content?uri="+url.QueryEscape("file:///home/antigravity/project/docs/design.md")+"&cascade_id="+localID, nil)
		rr := httptest.NewRecorder()
		p.HandleFileContent(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("local cascade outside allowlist expected 403, got %d: %s", rr.Code, rr.Body.String())
		}
		if atomic.LoadInt32(&readFileCalls) != beforeCalls {
			t.Fatalf("local cascade must never invoke upstream ReadFile")
		}
	})

	// 9. Cross-session cloud <-> local file routing via explicit URI cascade ID and safe local fallback.
	t.Run("cross_session_cloud_and_local_routing", func(t *testing.T) {
		localBrainDir := filepath.Join(tmpHome, ".gemini", "antigravity", "brain", localID)
		if err := os.MkdirAll(localBrainDir, 0o755); err != nil {
			t.Fatal(err)
		}
		localBrainImg := filepath.Join(localBrainDir, "local_shot.png")
		if err := os.WriteFile(localBrainImg, pngBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		localHostDir := filepath.Join(tmpHome, "Pictures")
		if err := os.MkdirAll(localHostDir, 0o755); err != nil {
			t.Fatal(err)
		}
		localHostImg := filepath.Join(localHostDir, "host_shot.png")
		if err := os.WriteFile(localHostImg, pngBytes, 0o644); err != nil {
			t.Fatal(err)
		}

		// 9a. Cloud session requesting local session's brain image serves from local disk without calling ReadFile.
		beforeCalls := atomic.LoadInt32(&readFileCalls)
		reqCloudToLocalBrain := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/raw?uri="+url.QueryEscape("file://"+filepath.ToSlash(localBrainImg))+"&cascade_id="+cloudID, nil)
		rrCloudToLocalBrain := httptest.NewRecorder()
		p.HandleFileRaw(rrCloudToLocalBrain, reqCloudToLocalBrain)
		if rrCloudToLocalBrain.Code != http.StatusOK || string(rrCloudToLocalBrain.Body.Bytes()) != string(pngBytes) {
			t.Fatalf("cloud->local brain raw expected 200, got %d: %s", rrCloudToLocalBrain.Code, rrCloudToLocalBrain.Body.String())
		}
		if atomic.LoadInt32(&readFileCalls) != beforeCalls {
			t.Fatalf("cloud->local brain image must not invoke remote ReadFile")
		}

		// 9b. Cloud session requesting a safe local host file falls back to local disk when cloud ReadFile returns 404.
		reqCloudToLocalHost := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/raw?uri="+url.QueryEscape("file://"+filepath.ToSlash(localHostImg))+"&cascade_id="+cloudID, nil)
		rrCloudToLocalHost := httptest.NewRecorder()
		p.HandleFileRaw(rrCloudToLocalHost, reqCloudToLocalHost)
		if rrCloudToLocalHost.Code != http.StatusOK || string(rrCloudToLocalHost.Body.Bytes()) != string(pngBytes) {
			t.Fatalf("cloud->local host fallback expected 200, got %d: %s", rrCloudToLocalHost.Code, rrCloudToLocalHost.Body.String())
		}

		// 9c. Local session requesting cloud session's /static/artifacts/<cloudID>/... routes to cloud ReadFile/snapshot.
		reqLocalToCloudArtifact := httptest.NewRequest(http.MethodGet,
			"/api/v1/files/content?uri="+url.QueryEscape("/static/artifacts/"+cloudID+"/walkthrough.md")+"&cascade_id="+localID, nil)
		rrLocalToCloudArtifact := httptest.NewRecorder()
		p.HandleFileContent(rrLocalToCloudArtifact, reqLocalToCloudArtifact)
		if rrLocalToCloudArtifact.Code != http.StatusOK || !strings.Contains(rrLocalToCloudArtifact.Body.String(), "Latest Cloud Walkthrough") {
			t.Fatalf("local->cloud artifact expected 200, got %d: %s", rrLocalToCloudArtifact.Code, rrLocalToCloudArtifact.Body.String())
		}
	})
}

func TestBuildCloudReadURICandidatesWindowsDrivePaths(t *testing.T) {
	wsURIs := []string{"file:///home/antigravity/project"}
	validInputs := []string{
		"file://C:/Users/alice/Pictures/host_shot.png",
		"file:///C:/Users/alice/Pictures/host_shot.png",
		`C:\Users\alice\Pictures\host_shot.png`,
	}
	for _, raw := range validInputs {
		cands, err := buildCloudReadURICandidates(raw, "00000000-0000-4000-8000-000000000101", wsURIs, nil)
		if err != nil {
			t.Fatalf("buildCloudReadURICandidates(%q) unexpected err: %v", raw, err)
		}
		if len(cands) != 1 || cands[0] != "file:///C:/Users/alice/Pictures/host_shot.png" {
			t.Fatalf("buildCloudReadURICandidates(%q) = %v, want [file:///C:/Users/alice/Pictures/host_shot.png]", raw, cands)
		}
		if hasUnsafeWindowsPathSyntax(stripFileSchemePrefix(cands[0]), "windows") {
			t.Fatalf("candidate %q fails Windows path syntax guard", cands[0])
		}
	}

	blockedInputs := []string{
		"file:///C:/Windows/System32/cmd.exe",
		"file://C:/Windows/win.ini",
		`C:\Windows\System32\drivers\etc\hosts`,
		"file://C:/Users/alice/.ssh/id_rsa",
		"file:///C:/Users/alice/Documents/.env",
	}
	for _, raw := range blockedInputs {
		cands, err := buildCloudReadURICandidates(raw, "00000000-0000-4000-8000-000000000101", wsURIs, nil)
		if !errors.Is(err, errAccessRestricted) {
			t.Fatalf("buildCloudReadURICandidates(%q) = (%v, %v), want errAccessRestricted", raw, cands, err)
		}
	}
}
