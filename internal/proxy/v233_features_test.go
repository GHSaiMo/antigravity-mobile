package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkspaceTrustEndpoints(t *testing.T) {
	var trustedState atomic.Bool
	var lastSetPaths []string

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetProjectTrustStatus"):
			_, _ = fmt.Fprintf(w, `{"status":{"isProjectTrusted":%v,"hasBlockedItems":%v,"folders":[{"folderUri":"file:///tmp/demo","path":"/tmp/demo","trusted":%v}]}}`,
				trustedState.Load(), !trustedState.Load(), trustedState.Load())
		case strings.HasSuffix(r.URL.Path, "/SetWorkspaceTrust"):
			var body struct {
				ProjectID string   `json:"projectId"`
				Paths     []string `json:"paths"`
				Trusted   bool     `json:"trusted"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			lastSetPaths = body.Paths
			trustedState.Store(body.Trusted)
			_, _ = fmt.Fprintf(w, `{"status":{"isProjectTrusted":%v,"hasBlockedItems":false,"folders":[{"folderUri":"file:///tmp/demo","path":"/tmp/demo","trusted":%v}]}}`,
				body.Trusted, body.Trusted)
		default:
			http.NotFound(w, r)
		}
	})

	// Pure chat / outside-of-project returns trusted=true without RPC error.
	recPure := httptest.NewRecorder()
	p.ServeHTTP(recPure, httptest.NewRequest(http.MethodGet, "/gateway/projects/trust?projectId=outside-of-project", nil))
	if recPure.Code != http.StatusOK || !strings.Contains(recPure.Body.String(), `"isProjectTrusted":true`) {
		t.Fatalf("expected outside-of-project trusted, got %d %s", recPure.Code, recPure.Body.String())
	}

	// Untrusted project check.
	recGet := httptest.NewRecorder()
	p.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/gateway/projects/trust?projectId=proj-1", nil))
	if recGet.Code != http.StatusOK || !strings.Contains(recGet.Body.String(), `"isProjectTrusted":false`) {
		t.Fatalf("expected untrusted status, got %d %s", recGet.Code, recGet.Body.String())
	}

	// Grant trust with auto-discovered paths.
	recPost := httptest.NewRecorder()
	reqPost := httptest.NewRequest(http.MethodPost, "/gateway/projects/trust", strings.NewReader(`{"projectId":"proj-1","trusted":true}`))
	p.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusOK || !strings.Contains(recPost.Body.String(), `"isProjectTrusted":true`) {
		t.Fatalf("expected trusted after POST, got %d %s", recPost.Code, recPost.Body.String())
	}
	if len(lastSetPaths) != 1 || lastSetPaths[0] != "/tmp/demo" {
		t.Fatalf("expected auto-discovered path /tmp/demo, got %v", lastSetPaths)
	}
}

func TestGitHubPullRequestsBatchEndpointAndURLParser(t *testing.T) {
	t.Setenv("MGY_DISABLE_GH_CLI", "1")
	ref, ok := ParseGitHubPRURL("https://github.com/octocat/hello-world/pull/42/files#diff-1")
	if !ok || ref.Host != "github.com" || ref.Owner != "octocat" || ref.Repo != "hello-world" || ref.Number != 42 {
		t.Fatalf("unexpected ParseGitHubPRURL result: %+v ok=%v", ref, ok)
	}

	var calls atomic.Int32
	// Clear ref cache before test
	gitPRRefCacheMu.Lock()
	gitPRRefCache = make(map[string]gitPRRefCacheEntry)
	gitPRRefCacheMu.Unlock()

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetGitHubPullRequests") {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"statuses": [{
					"ref": {"host": "github.com", "owner": "octocat", "repo": "hello-world", "number": 42},
					"url": "https://github.com/octocat/hello-world/pull/42",
					"title": "Add awesome PR pills",
					"state": "GITHUB_PULL_REQUEST_STATE_OPEN",
					"authorLogin": "octocat",
					"headRefName": "feat/pr-pills",
					"baseRefName": "main",
					"body": "Implements PR pill status badges."
				}]
			}`))
			return
		}
		http.NotFound(w, r)
	})
	body := `{"urls":["https://github.com/octocat/hello-world/pull/42","https://github.com/octocat/hello-world/pull/42"]}`
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/gateway/github/pull-requests", strings.NewReader(body)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	var res struct {
		PullRequests []GitPullRequestItem `json:"pullRequests"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.PullRequests) != 1 || res.PullRequests[0].State != "OPEN" || res.PullRequests[0].Title != "Add awesome PR pills" {
		t.Fatalf("unexpected pullRequests: %+v", res.PullRequests)
	}

	// Second request hits cache.
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/gateway/github/pull-requests", strings.NewReader(body)))
	if rec2.Code != http.StatusOK || calls.Load() != 1 {
		t.Fatalf("expected 1 upstream RPC call (cached on 2nd), got %d", calls.Load())
	}
}

func TestFastGitBranchAndCachedListPR(t *testing.T) {
	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/feat/v233\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "packages", "app")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	root, branch := findGitRepoRootFast(sub)
	if filepath.Clean(root) != filepath.Clean(dir) || branch != "feat/v233" {
		t.Fatalf("got root=%q branch=%q, want %q feat/v233", root, branch, dir)
	}

	gitPRCacheMu.Lock()
	gitPRCache[fmt.Sprintf("9999|%s|feat/v233", filepath.Clean(dir))] = gitPRCacheEntry{
		prs: []GitPullRequestItem{
			{Number: 12, State: "OPEN", HeadRefName: "feat/v233", Title: "V2.33 support"},
		},
		fetchedAt: time.Now(),
	}
	gitPRCacheMu.Unlock()

	gotBranch, pr, _, needsWarmup := cachedWorkspacePullRequest([]string{"file://" + sub}, 9999)
	if needsWarmup || gotBranch != "feat/v233" || pr == nil || pr.Number != 12 {
		t.Fatalf("expected cached PR #12 on feat/v233, got branch=%q pr=%+v needsWarmup=%v", gotBranch, pr, needsWarmup)
	}
}

func TestBtwSideQuestionLifecycleAndHiddenFromMainList(t *testing.T) {
	var startType, sentParentMsg string
	var startBase map[string]interface{}
	var replyCount atomic.Int32
	var canceledID string
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			startType, _ = body["trajectoryType"].(string)
			startBase, _ = body["baseTrajectoryIdentifier"].(map[string]interface{})
			_, _ = w.Write([]byte(`{"cascadeId":"side-q-1"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body struct {
				CascadeID string `json:"cascadeId"`
				Items     []struct {
					Text string `json:"text"`
					Item *struct {
						TextBlock *struct {
							Content string `json:"content"`
							Label   string `json:"label"`
						} `json:"textBlock"`
					} `json:"item"`
				} `json:"items"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(body.Items) > 0 && sentParentMsg == "" {
				var parts []string
				for _, it := range body.Items {
					if it.Item != nil && it.Item.TextBlock != nil {
						parts = append(parts, "[textBlock:"+it.Item.TextBlock.Label+"]"+it.Item.TextBlock.Content)
					} else if it.Text != "" {
						parts = append(parts, it.Text)
					}
				}
				sentParentMsg = strings.Join(parts, "")
			}
			replyCount.Add(1)
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/CancelCascadeInvocation"):
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			canceledID = body.CascadeID
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"main-conv": {
						"status":"CASCADE_RUN_STATUS_IDLE",
						"stepCount":4,
						"summary":"Main Conv",
						"annotations":{
							"title":"Main Conv",
							"sideQuestionCascadeIds":["side-q-1"],
							"sideQuestionTitles":{"side-q-1":"Nord Palette Meaning"}
						}
					},
					"side-q-1": {
						"status":"CASCADE_RUN_STATUS_IDLE",
						"stepCount":7,
						"summary":"Quick Side Q",
						"trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
					}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.CascadeID == "main-conv" {
				_, _ = w.Write([]byte(`{
					"trajectory": {
						"cascadeId": "main-conv",
						"trajectoryType": "CORTEX_TRAJECTORY_TYPE_CASCADE",
						"steps": [
							{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Turn 1"}]}},
							{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"PARENT_SECRET_HISTORY_1"}},
							{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Turn 2"}]}},
							{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"PARENT_SECRET_HISTORY_2"}}
						]
					},
					"status": "CASCADE_RUN_STATUS_IDLE"
				}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"trajectory": {
					"cascadeId": "side-q-1",
					"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
					"parentReferences": [{
						"conversationId": "main-conv",
						"stepIndex": 1,
						"referenceType": "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK",
						"trajectoryType": "CORTEX_TRAJECTORY_TYPE_CASCADE"
					}],
					"steps": [
						{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Turn 1"}]}},
						{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"PARENT_SECRET_HISTORY_1"}},
						{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"message":"Above is the conversation history from the parent conversation; what follows is a side question (/btw) branched from that conversation."}},
						{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"What is Nord?"}]}},
						{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Nord is an arctic dark palette."}}
					]
				},
				"status": "CASCADE_RUN_STATUS_IDLE"
			}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	defer defaultBtwTracker.remove("side-q-1")

	// Start side question anchored at stepIndex=1 via forkFrom.
	startRec := httptest.NewRecorder()
	p.ServeHTTP(startRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(`{
		"parentCascadeId": "main-conv",
		"stepIndex": 1,
		"question": "What is Nord?",
		"quote": "#2E3440"
	}`)))
	if startRec.Code != http.StatusOK || startType != "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" {
		t.Fatalf("btw/start failed: code=%d startType=%q body=%s", startRec.Code, startType, startRec.Body.String())
	}
	forkFrom, _ := startBase["forkFrom"].(map[string]interface{})
	if forkFrom == nil || forkFrom["cascadeId"] != "main-conv" || forkFrom["stepIndex"] != float64(1) || forkFrom["referenceType"] != "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK" {
		t.Fatalf("expected baseTrajectoryIdentifier.forkFrom(main-conv, 1, FORK), got: %+v", startBase)
	}
	if !strings.Contains(sentParentMsg, "[textBlock:Quote]#2E3440") || !strings.Contains(sentParentMsg, "What is Nord?") {
		t.Fatalf("unexpected native textBlock btw prompt: %q", sentParentMsg)
	}

	// Verify status endpoint returns ONLY branch messages after forkStepIndex=1 (never parent history!).
	statusRec := httptest.NewRecorder()
	p.ServeHTTP(statusRec, httptest.NewRequest(http.MethodGet, "/gateway/btw/status?cascadeId=side-q-1", nil))
	statusBody := statusRec.Body.String()
	if statusRec.Code != http.StatusOK || !strings.Contains(statusBody, "Nord is an arctic dark palette.") || !strings.Contains(statusBody, "insertText") {
		t.Fatalf("btw/status unexpected: code=%d body=%s", statusRec.Code, statusBody)
	}
	if strings.Contains(statusBody, "PARENT_SECRET_HISTORY_1") || strings.Contains(statusBody, "Parent Turn 1") {
		t.Fatalf("btw/status leaked shared parent history: %s", statusBody)
	}

	// Verify /gateway/btw/reply and /gateway/btw/cancel.
	replyRec := httptest.NewRecorder()
	p.ServeHTTP(replyRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/reply", strings.NewReader(`{"cascadeId":"side-q-1","message":"Follow-up?"}`)))
	if replyRec.Code != http.StatusOK || replyCount.Load() < 2 {
		t.Fatalf("btw/reply failed: code=%d count=%d body=%s", replyRec.Code, replyCount.Load(), replyRec.Body.String())
	}
	cancelRec := httptest.NewRecorder()
	p.ServeHTTP(cancelRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/cancel", strings.NewReader(`{"cascadeId":"side-q-1"}`)))
	if cancelRec.Code != http.StatusOK || canceledID != "side-q-1" {
		t.Fatalf("btw/cancel failed: code=%d canceled=%q", cancelRec.Code, canceledID)
	}

	// Verify list endpoint returns tracked side question with forkStepIndex and clean preview.
	listRec := httptest.NewRecorder()
	p.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/gateway/btw/list?cascadeId=main-conv", nil))
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "side-q-1") {
		t.Fatalf("btw/list unexpected: code=%d body=%s", listRec.Code, listRec.Body.String())
	}

	// Verify parent /gateway/cascade/messages returns anchored inline SideQuestions card.
	parentMsgsRec := httptest.NewRecorder()
	p.ServeHTTP(parentMsgsRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId=main-conv", nil))
	if parentMsgsRec.Code != http.StatusOK {
		t.Fatalf("parent cascade-messages failed: %d %s", parentMsgsRec.Code, parentMsgsRec.Body.String())
	}
	var parentResp CascadeMessagesResponse
	if err := json.Unmarshal(parentMsgsRec.Body.Bytes(), &parentResp); err != nil {
		t.Fatal(err)
	}
	if len(parentResp.SideQuestions) != 1 || parentResp.SideQuestions[0].CascadeID != "side-q-1" || parentResp.SideQuestions[0].ForkStepIndex != 1 {
		t.Fatalf("expected 1 inline side question anchored at step 1, got: %+v", parentResp.SideQuestions)
	}
	if parentResp.SideQuestions[0].AnchorMessageID != "step-1" {
		t.Fatalf("expected anchorMessageId=step-1, got %q", parentResp.SideQuestions[0].AnchorMessageID)
	}

	// Verify side-question /gateway/cascade/messages returns BranchOrigin metadata.
	sideMsgsRec := httptest.NewRecorder()
	p.ServeHTTP(sideMsgsRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId=side-q-1", nil))
	var sideResp CascadeMessagesResponse
	if err := json.Unmarshal(sideMsgsRec.Body.Bytes(), &sideResp); err != nil {
		t.Fatal(err)
	}
	if sideResp.BranchOrigin == nil || !sideResp.BranchOrigin.IsSideQuestion || sideResp.BranchOrigin.ParentCascadeID != "main-conv" || sideResp.BranchOrigin.ForkStepIndex != 1 || sideResp.BranchOrigin.ForkTurnNumber != 1 {
		t.Fatalf("unexpected sideResp.BranchOrigin: %+v", sideResp.BranchOrigin)
	}

	// Verify desktop non-/api/ GetAllCascadeTrajectories still hides side-q-1 as a top-level entry.
	desktopRec := httptest.NewRecorder()
	desktopReq := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	p.ServeHTTP(desktopRec, desktopReq)
	var desktopEnv struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(desktopRec.Body.Bytes(), &desktopEnv); err != nil {
		t.Fatal(err)
	}
	if desktopRec.Code != http.StatusOK || desktopEnv.TrajectorySummaries["main-conv"] == nil || desktopEnv.TrajectorySummaries["side-q-1"] != nil {
		t.Fatalf("expected desktop list to contain main-conv and hide side-q-1 entry, got: %s", desktopRec.Body.String())
	}

	// Verify mobile /api/ GetAllCascadeTrajectories KEEPS side-q-1 with branchParentId & isSideQuestion.
	mobileRec := httptest.NewRecorder()
	mobileReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	p.ServeHTTP(mobileRec, mobileReq)
	var mobileEnv struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(mobileRec.Body.Bytes(), &mobileEnv); err != nil {
		t.Fatal(err)
	}
	sideSummary := mobileEnv.TrajectorySummaries["side-q-1"]
	if mobileRec.Code != http.StatusOK || sideSummary == nil || sideSummary["isSideQuestion"] != true || sideSummary["branchParentId"] != "main-conv" || sideSummary["branchParentTitle"] != "Main Conv" {
		t.Fatalf("expected mobile /api/ list to keep enriched side-q-1 branch, got: %s", mobileRec.Body.String())
	}
}

func TestBtwStartAndReplyContextItemsAndImageValidation(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	routerPath := filepath.Join(home, "router.go")
	if err := os.WriteFile(routerPath, []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hubDir := filepath.Join(home, "hub")
	if err := os.MkdirAll(hubDir, 0o700); err != nil {
		t.Fatal(err)
	}
	routerURI := filePathToURI(routerPath)
	hubURI := filePathToURI(hubDir)

	var startCalls atomic.Int32
	var lastItems []interface{}
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			startCalls.Add(1)
			_, _ = w.Write([]byte(`{"cascadeId":"side-ctx-1"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			lastItems, _ = body["items"].([]interface{})
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	defer defaultBtwTracker.remove("side-ctx-1")

	// 1. Corrupt inline image in /gateway/btw/start must fail fast BEFORE calling StartCascade.
	badRec := httptest.NewRecorder()
	p.ServeHTTP(badRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(`{
		"parentCascadeId":"main-1",
		"question":"check image",
		"media":[{"mimeType":"image/png","inlineData":"not-valid-base64!!!"}]
	}`)))
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("corrupt media should return 400, got %d %s", badRec.Code, badRec.Body.String())
	}
	if startCalls.Load() != 0 {
		t.Fatalf("StartCascade must not be called for invalid media, calls=%d", startCalls.Load())
	}

	// 2. /gateway/btw/start with contextItems (even with empty question) succeeds and normalizes TextOrScopeItem.
	okRec := httptest.NewRecorder()
	p.ServeHTTP(okRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(fmt.Sprintf(`{
		"parentCascadeId":"main-1",
		"question":"",
		"contextItems":[{"type":"file","label":"router.go","uri":%q}]
	}`, routerURI))))
	if okRec.Code != http.StatusOK {
		t.Fatalf("btw/start with contextItems failed: %d %s", okRec.Code, okRec.Body.String())
	}
	if !strings.Contains(okRec.Body.String(), `"title":"@router.go"`) {
		t.Fatalf("expected fallback title @router.go, got %s", okRec.Body.String())
	}
	foundFileScope := false
	for _, it := range lastItems {
		m, _ := it.(map[string]interface{})
		inner, _ := m["item"].(map[string]interface{})
		fileObj, _ := inner["file"].(map[string]interface{})
		if absURI, _ := fileObj["absoluteUri"].(string); strings.EqualFold(absURI, routerURI) {
			foundFileScope = true
		}
	}
	if !foundFileScope {
		t.Fatalf("expected normalized file scope item in SendUserCascadeMessage, got %+v", lastItems)
	}

	// 3. /gateway/btw/reply also normalizes contextItems.
	lastItems = nil
	repRec := httptest.NewRecorder()
	p.ServeHTTP(repRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/reply", strings.NewReader(fmt.Sprintf(`{
		"cascadeId":"side-ctx-1",
		"message":"inspect dir",
		"contextItems":[{"type":"directory","label":"hub","uri":%q}]
	}`, hubURI))))
	if repRec.Code != http.StatusOK {
		t.Fatalf("btw/reply with contextItems failed: %d %s", repRec.Code, repRec.Body.String())
	}
	foundDirScope := false
	for _, it := range lastItems {
		m, _ := it.(map[string]interface{})
		inner, _ := m["item"].(map[string]interface{})
		dirObj, _ := inner["directory"].(map[string]interface{})
		if absURI, _ := dirObj["absoluteUri"].(string); strings.EqualFold(absURI, hubURI) {
			foundDirScope = true
		}
	}
	if !foundDirScope {
		t.Fatalf("expected normalized directory scope item in btw/reply, got %+v", lastItems)
	}
}

func TestLargeMedia200MBLimitsAndAMR(t *testing.T) {
	setupInbox(t)
	tmpData := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpData)
	ResetFileTransferPrefsCache()
	t.Cleanup(ResetFileTransferPrefsCache)
	// Without explicit MGY_MAX_UPLOAD_MB override, all file kinds follow FileTransferPrefs.MaxUploadMB (default 200 MB).
	t.Setenv("MGY_MAX_UPLOAD_MB", "")
	if got := maxUploadBytesForKind("audio"); got != 200*1024*1024 {
		t.Fatalf("audio maxUploadBytes = %d, want 200MB", got)
	}
	if got := maxUploadBytesForKind("video"); got != 200*1024*1024 {
		t.Fatalf("video maxUploadBytes = %d, want 200MB", got)
	}
	if got := maxUploadBytesForKind("document"); got != 200*1024*1024 {
		t.Fatalf("document maxUploadBytes = %d, want 200MB", got)
	}

	if !supportsNativeAttachment(Attachment{Kind: "audio", Size: 180 * 1024 * 1024}) {
		t.Fatalf("expected 180MB audio to support native media attachment")
	}
	if supportsNativeAttachment(Attachment{Kind: "document", Size: 25 * 1024 * 1024}) {
		t.Fatalf("expected 25MB document to exceed 20MB native non-media cap")
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader([]byte("#!AMR\nhello")))
	req.Header.Set("X-File-Name", url.PathEscape("voice-note.amr"))
	rec := httptest.NewRecorder()
	(&Proxy{}).HandleAttachmentUpload(rec, req)
	att := decodeAttachment(t, rec)
	if att.Kind != "audio" || att.Mime != "audio/amr" {
		t.Fatalf("expected audio/amr for .amr, got kind=%q mime=%q", att.Kind, att.Mime)
	}
}

func TestExtractBranchOriginDoesNotMisclassifyCompactedCascade(t *testing.T) {
	raw := &upstreamTrajectoryResp{}
	raw.Trajectory.CascadeID = "normal-compacted-conv"
	raw.Trajectory.TrajectoryType = "CORTEX_TRAJECTORY_TYPE_CASCADE"
	var step1 TrajectoryStep
	if err := json.Unmarshal([]byte(`{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"message":"<CONTEXT_SUMMARY>Discussing side question and parent conversation behavior.</CONTEXT_SUMMARY>"}}`), &step1); err != nil {
		t.Fatal(err)
	}
	steps := []TrajectoryStep{
		{Type: "CORTEX_STEP_TYPE_USER_INPUT"},
		step1,
	}
	if origin := extractBranchOrigin(raw, steps); origin != nil {
		t.Fatalf("normal CASCADE with summary mentioning side question must not be classified as branch, got %+v", origin)
	}
}

func TestBuildTrajectoryMessagesSetsStepIndexOnToolsAndRespectsBranchBoundary(t *testing.T) {
	var rawSteps []TrajectoryStep
	if err := json.Unmarshal([]byte(`[
		{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Q1"}]}},
		{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","runCommand":{"commandLine":"ls"}},
		{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Parent A1"}},
		{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","runCommand":{"commandLine":"pwd"}},
		{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"message":"Above is the conversation history from the parent conversation; what follows is a side question (/btw) branched from that conversation."}},
		{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Side Q?"}]}},
		{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","runCommand":{"commandLine":"date"}},
		{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Side A"}}
	]`), &rawSteps); err != nil {
		t.Fatal(err)
	}

	msgs, totalTools := buildTrajectoryMessages(rawSteps)
	if totalTools != 3 {
		t.Fatalf("totalTools = %d, want 3", totalTools)
	}
	// Expect: user(0), tools(1), agent(2), tools(3), user(5), tools(6), agent(7)
	if len(msgs) != 7 {
		t.Fatalf("got %d messages, want 7: %+v", len(msgs), msgs)
	}
	wantTypes := []string{"user", "tools", "agent", "tools", "user", "tools", "agent"}
	wantSteps := []int{0, 1, 2, 3, 5, 6, 7}
	for i := range wantTypes {
		if msgs[i].Type != wantTypes[i] {
			t.Fatalf("msg[%d].Type = %q, want %q", i, msgs[i].Type, wantTypes[i])
		}
		gotStep, ok := messageBranchStepIndex(msgs[i])
		if !ok || gotStep != wantSteps[i] {
			t.Fatalf("messageBranchStepIndex(msg[%d]) = (%d, %v), want (%d, true)", i, gotStep, ok, wantSteps[i])
		}
	}

	raw := &upstreamTrajectoryResp{}
	raw.Trajectory.CascadeID = "side-tools-test"
	raw.Trajectory.TrajectoryType = "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
	raw.Trajectory.Steps = rawSteps
	det := (&Proxy{}).ParseTrajectoryDetails(raw)
	if det.BranchOrigin == nil || det.BranchOrigin.ForkStepIndex != 3 {
		t.Fatalf("unexpected BranchOrigin: %+v", det.BranchOrigin)
	}
	_, branchMsgs, q, _, ans, _, turns := extractSideQuestionBranchMessages(raw, det, BtwSideQuestionEntry{})
	if q != "Side Q?" || ans != "Side A" || turns != 1 {
		t.Fatalf("unexpected branch summary: q=%q ans=%q turns=%d", q, ans, turns)
	}
	if len(branchMsgs) != 3 || branchMsgs[0].Type != "user" || branchMsgs[1].Type != "tools" || branchMsgs[2].Type != "agent" {
		t.Fatalf("expected only post-fork messages [user, tools, agent], got %+v", branchMsgs)
	}
}

func TestResolveSideQuestionForkStepIndexSnapsToTurnBoundary(t *testing.T) {
	steps := []TrajectoryStep{
		{Type: "CORTEX_STEP_TYPE_USER_INPUT"},       // 0: Turn 1 user
		{Type: "CORTEX_STEP_TYPE_RUN_COMMAND"},      // 1: Turn 1 tool
		{Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE"}, // 2: Turn 1 interim agent
		{Type: "CORTEX_STEP_TYPE_RUN_COMMAND"},      // 3: Turn 1 tool
		{Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE"}, // 4: Turn 1 end (boundary)
		{Type: "CORTEX_STEP_TYPE_USER_INPUT"},       // 5: Turn 2 user
		{Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE"}, // 6: Turn 2 end (tail)
	}

	cases := []struct {
		name        string
		requested   int
		wantStep    int
		wantForkObj bool
	}{
		{"turn1_user_snaps_to_turn1_end", 0, 4, true},
		{"turn1_mid_agent_snaps_to_turn1_end", 2, 4, true},
		{"turn1_end_stays_at_boundary", 4, 4, true},
		{"latest_turn_user_uses_cascadeId", 5, 6, false},
		{"latest_turn_tail_uses_cascadeId", 6, 6, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotStep, gotFork := resolveSideQuestionForkStepIndex(steps, tc.requested)
			if gotStep != tc.wantStep || gotFork != tc.wantForkObj {
				t.Fatalf("resolveSideQuestionForkStepIndex(%d) = (%d, %v), want (%d, %v)",
					tc.requested, gotStep, gotFork, tc.wantStep, tc.wantForkObj)
			}
		})
	}
}

func TestCompactSidePreviewMarkdownCleanup(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		maxRunes int
		want     string
	}{
		{
			name:     "preserves_inline_cjk_bold",
			input:    "一句话定性：**这是一场由南京市秦淮区（白下高新区）政府园区主导的“以赛引才、以赛招商”型早期创业孵化赛**（属于 2026 首届）",
			maxRunes: 140,
			want:     "一句话定性：**这是一场由南京市秦淮区（白下高新区）政府园区主导的“以赛引才、以赛招商”型早期创业孵化赛**（属于 2026 首届）",
		},
		{
			name:     "strips_headings_quotes_fences_and_bullets",
			input:    "### 核心结论\n> **重点**：支持 `SwiftUI`\n- **第一点**：[详情](https://example.com)\n* 第二点\n```swift\nlet x = 1\n```",
			maxRunes: 140,
			want:     "核心结论 **重点**：支持 `SwiftUI` • **第一点**：[详情](https://example.com) • 第二点 let x = 1",
		},
		{
			name:     "closes_truncated_bold_before_ellipsis",
			input:    "一句话定性：**这是一段非常长的加粗总结文字内容",
			maxRunes: 16,
			want:     "一句话定性：**这是一段非常长的**…",
		},
		{
			name:     "repairs_truncated_markdown_link",
			input:    "参见 [秦淮硅巷方案](https://example.com/very/long/path)",
			maxRunes: 22,
			want:     "参见 秦淮硅巷方案…",
		},
		{
			name:     "closes_truncated_inline_code",
			input:    "调用 `compactSidePreviewLongName` 完成清理",
			maxRunes: 15,
			want:     "调用 `compactSide`…",
		},
		{
			name:     "ignores_bold_inside_code_and_drops_empty_trailing_delim",
			input:    "示例 `a **b` 结束 **",
			maxRunes: 140,
			want:     "示例 `a **b` 结束",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := compactSidePreview(tc.input, tc.maxRunes)
			if got != tc.want {
				t.Fatalf("compactSidePreview(%q, %d) = %q, want %q", tc.input, tc.maxRunes, got, tc.want)
			}
		})
	}
}

func TestBtwAttachmentValidationSchemaAndErrorHeaders(t *testing.T) {
	setupInbox(t)
	att := decodeAttachment(t, upload(t, "notes.pdf", []byte("%PDF-1.7\nside note")))

	var startCalls atomic.Int32
	var sendMode atomic.Int32 // 0=ok, 1=429 rate_limited
	var startMode atomic.Int32 // 0=ok, 1=503 upstream_proxy_error
	var lastSendBody map[string]interface{}

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			startCalls.Add(1)
			if startMode.Load() == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"code":"unavailable","message":"ls unavailable"}`))
				return
			}
			_, _ = w.Write([]byte(`{"cascadeId":"side-att-1"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			lastSendBody = body
			if sendMode.Load() == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"code":"resource_exhausted","message":"rate limit exceeded"}`))
				return
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	defer defaultBtwTracker.remove("side-att-1")

	// 1. Invalid attachment ID in /gateway/btw/start MUST fail BEFORE StartCascade and set X-Mgy-Error.
	badStart := httptest.NewRecorder()
	p.ServeHTTP(badStart, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(`{
		"parentCascadeId":"main-1",
		"question":"check attachment",
		"attachments":[{"id":"0123456789abcdef"}]
	}`)))
	if badStart.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid attachment, got %d %s", badStart.Code, badStart.Body.String())
	}
	if startCalls.Load() != 0 {
		t.Fatalf("StartCascade must NOT be called when attachments are invalid (calls=%d)", startCalls.Load())
	}
	if gotErr := badStart.Header().Get(HeaderMgyError); gotErr != ErrCodeInvalidAttachments {
		t.Fatalf("expected X-Mgy-Error=%q, got %q", ErrCodeInvalidAttachments, gotErr)
	}

	// 2. Attachment-only /gateway/btw/start (empty question/quote) must populate items & media WITHOUT injecting top-level "text".
	lastSendBody = nil
	okStart := httptest.NewRecorder()
	p.ServeHTTP(okStart, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(`{
		"parentCascadeId":"main-1",
		"question":"",
		"attachments":[{"id":"`+att.ID+`"}]
	}`)))
	if okStart.Code != http.StatusOK {
		t.Fatalf("attachment-only btw/start failed: %d %s", okStart.Code, okStart.Body.String())
	}
	if startCalls.Load() != 1 {
		t.Fatalf("expected exactly 1 StartCascade call, got %d", startCalls.Load())
	}
	if _, hasTopText := lastSendBody["text"]; hasTopText {
		t.Fatalf("attachment-only /btw must NOT inject non-protobuf top-level 'text' field: %+v", lastSendBody)
	}
	if _, hasAtts := lastSendBody["attachments"]; hasAtts {
		t.Fatalf("attachments field must be stripped before upstream RPC: %+v", lastSendBody)
	}
	items, _ := lastSendBody["items"].([]interface{})
	if len(items) != 1 {
		t.Fatalf("expected 1 synthesized text item for attachment block, got %+v", lastSendBody["items"])
	}
	if media, _ := lastSendBody["media"].([]interface{}); len(media) != 1 {
		t.Fatalf("expected 1 staged native media entry, got %+v", lastSendBody["media"])
	}

	// 3. Invalid attachment ID in /gateway/btw/reply sets X-Mgy-Error=invalid_attachments.
	badReply := httptest.NewRecorder()
	p.ServeHTTP(badReply, httptest.NewRequest(http.MethodPost, "/gateway/btw/reply", strings.NewReader(`{
		"cascadeId":"side-att-1",
		"message":"check",
		"attachments":[{"id":"0123456789abcdef"}]
	}`)))
	if badReply.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid reply attachment, got %d %s", badReply.Code, badReply.Body.String())
	}
	if gotErr := badReply.Header().Get(HeaderMgyError); gotErr != ErrCodeInvalidAttachments {
		t.Fatalf("expected reply X-Mgy-Error=%q, got %q", ErrCodeInvalidAttachments, gotErr)
	}

	// 4. Attachment-only /gateway/btw/reply also avoids injecting top-level "text".
	lastSendBody = nil
	okReply := httptest.NewRecorder()
	p.ServeHTTP(okReply, httptest.NewRequest(http.MethodPost, "/gateway/btw/reply", strings.NewReader(`{
		"cascadeId":"side-att-1",
		"message":"",
		"attachments":[{"id":"`+att.ID+`"}]
	}`)))
	if okReply.Code != http.StatusOK {
		t.Fatalf("attachment-only btw/reply failed: %d %s", okReply.Code, okReply.Body.String())
	}
	if _, hasTopText := lastSendBody["text"]; hasTopText {
		t.Fatalf("attachment-only btw/reply must NOT inject top-level 'text' field: %+v", lastSendBody)
	}

	// 5. Upstream errors on /btw/start and /btw/reply annotate X-Mgy-Error header.
	sendMode.Store(1)
	rateRec := httptest.NewRecorder()
	p.ServeHTTP(rateRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/reply", strings.NewReader(`{
		"cascadeId":"side-att-1",
		"message":"hello"
	}`)))
	if rateRec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rateRec.Code)
	}
	if gotErr := rateRec.Header().Get(HeaderMgyError); gotErr != ErrCodeUpstreamRateLimited {
		t.Fatalf("expected X-Mgy-Error=%q on 429 reply, got %q", ErrCodeUpstreamRateLimited, gotErr)
	}

	sendMode.Store(0)
	startMode.Store(1)
	unavailRec := httptest.NewRecorder()
	p.ServeHTTP(unavailRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(`{
		"parentCascadeId":"main-1",
		"question":"hello"
	}`)))
	if unavailRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", unavailRec.Code)
	}
	if gotErr := unavailRec.Header().Get(HeaderMgyError); gotErr != ErrCodeUpstreamProxyError {
		t.Fatalf("expected X-Mgy-Error=%q on 503 StartCascade, got %q", ErrCodeUpstreamProxyError, gotErr)
	}
}

func TestFormatBtwInsertTextPreservesLongAnswerWithoutTruncation(t *testing.T) {
	longAnswer := strings.Repeat("详细排查结论与建议段落内容。", 300) + "\n最后一行验证结尾-END"
	if len([]rune(longAnswer)) <= 1600 {
		t.Fatalf("expected test answer > 1600 runes, got %d", len([]rune(longAnswer)))
	}
	formatted := formatBtwInsertText("side-12345678", "深度分析", "怎么修", longAnswer)
	if !strings.Contains(formatted, "最后一行验证结尾-END") {
		t.Fatalf("formatBtwInsertText truncated long answer: len=%d", len(formatted))
	}
	if !strings.Contains(formatted, "> "+strings.Split(longAnswer, "\n")[0]) {
		t.Fatalf("expected blockquoted full first line in formatted insertText")
	}
}

func TestBtwStart_ExplicitLightweightModelOverridesOrchestratorParent(t *testing.T) {
	parentID := "parent-orch-btw-model-test"
	sideID := "side-light-btw-model-test"
	defer defaultBtwTracker.remove(sideID)

	parentCfg := json.RawMessage(`{
		"plannerConfig": {
			"planModel": "MODEL_PLACEHOLDER_M532",
			"requestedModel": {"model": "MODEL_PLACEHOLDER_M532"},
			"modelName": "gemini-pro-orchestrator-neon-high",
			"planExecuteConfig": {"executionModel": "MODEL_PLACEHOLDER_M427"}
		}
	}`)
	SetCascadeModel(parentID, "gemini-pro-orchestrator-neon-high", parentCfg)
	SetCascadePlanExecute(parentID, true)
	defer SetCascadePlanExecute(parentID, false)
	defer SetCascadePlanExecute(sideID, false)

	var capturedSend map[string]interface{}
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			_, _ = w.Write([]byte(`{"cascadeId":"` + sideID + `"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			_ = json.NewDecoder(r.Body).Decode(&capturedSend)
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{"trajectory":{"cascadeId":"` + sideID + `","steps":[]}}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(`{
		"parentCascadeId": "`+parentID+`",
		"question": "快速确认下这个函数签名",
		"model": "gemini-4-carbon-low"
	}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	var startResp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &startResp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if startResp["cascadeId"] != sideID {
		t.Fatalf("expected cascadeId=%q, got %+v", sideID, startResp)
	}
	if startResp["model"] != "gemini-4-carbon-low" {
		t.Fatalf("expected response model=gemini-4-carbon-low, got %+v", startResp["model"])
	}

	// Verify SendUserCascadeMessage applied lightweight model and stripped parent Orchestrator planExecuteConfig.
	wantEnum := liveModels.resolveSendableModelForUpstream("gemini-4-carbon-low", false).Enum
	cfgMap, _ := capturedSend["cascadeConfig"].(map[string]interface{})
	plannerMap, _ := cfgMap["plannerConfig"].(map[string]interface{})
	if wantEnum == "" || plannerMap["planModel"] != wantEnum || plannerMap["modelName"] != "gemini-4-carbon-low" {
		t.Fatalf("expected planModel=%q modelName=gemini-4-carbon-low, got %+v", wantEnum, plannerMap)
	}
	if _, hasPlanExec := plannerMap["planExecuteConfig"]; hasPlanExec {
		t.Fatalf("expected planExecuteConfig stripped for lightweight /btw model, got %+v", plannerMap)
	}
	if cascadeConfigHasPlanExecute(cfgMap) {
		t.Fatalf("expected cascadeConfigHasPlanExecute=false for lightweight /btw model")
	}
	specMap, _ := capturedSend["customAgentSpec"].(map[string]interface{})
	builtinMap, _ := specMap["builtinAgent"].(map[string]interface{})
	defaultAgent, _ := builtinMap["defaultAgent"].(map[string]interface{})
	if pe, ok := defaultAgent["planExecute"].(bool); !ok || pe {
		t.Fatalf("expected customAgentSpec.builtinAgent.defaultAgent.planExecute=false, got %+v", capturedSend["customAgentSpec"])
	}

	// Side cascade records lightweight model; parent cascade stays untouched as Orchestrator.
	if gotSideModel, _ := GetCascadeModel(sideID); gotSideModel != "gemini-4-carbon-low" {
		t.Fatalf("expected side cascade model=gemini-4-carbon-low, got %q", gotSideModel)
	}
	if IsCascadePlanExecute(sideID) {
		t.Fatalf("expected side cascade planExecute=false")
	}
	if gotParentModel, _ := GetCascadeModel(parentID); gotParentModel != "gemini-pro-orchestrator-neon-high" {
		t.Fatalf("parent cascade model was mutated to %q", gotParentModel)
	}
	if !IsCascadePlanExecute(parentID) {
		t.Fatalf("parent cascade planExecute was unexpectedly cleared")
	}
}
