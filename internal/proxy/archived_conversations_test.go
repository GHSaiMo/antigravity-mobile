package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func newMockArchivedUpstreamProxy(t *testing.T, summaries map[string]map[string]interface{}) (*Proxy, func()) {
	t.Helper()
	payload, err := json.Marshal(map[string]interface{}{
		"trajectorySummaries": summaries,
	})
	if err != nil {
		t.Fatalf("marshal mock summaries: %v", err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "GetAllCascadeTrajectories") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload)
			return
		}
		http.NotFound(w, r)
	}))
	u, err := url.Parse(srv.URL)
	if err != nil {
		srv.Close()
		t.Fatalf("parse mock server url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		srv.Close()
		t.Fatalf("parse mock server port: %v", err)
	}

	stub := &stubDiscoverer{
		info: &inspector.InstanceInfo{
			PID:       99999,
			Port:      port,
			CSRFToken: "test-csrf-token",
			IsHealthy: true,
		},
	}
	p := NewProxy(stub)
	return p, srv.Close
}

func TestExcludeArchivedAndPaginatedArchivedConversations(t *testing.T) {
	summaries := map[string]map[string]interface{}{
		"active-1": {
			"summary":          "Active chat one",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        5,
			"createdTime":      "2026-12-01T10:00:00Z",
			"lastModifiedTime": "2026-12-04T10:00:00Z",
			"annotations": map[string]interface{}{
				"title":    "Active chat one",
				"archived": false,
			},
		},
		"subagent-archived": {
			"summary":          "Subagent work",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        3,
			"createdTime":      "2026-12-01T09:00:00Z",
			"lastModifiedTime": "2026-12-04T09:00:00Z",
			"annotations": map[string]interface{}{
				"title":    "Subagent work",
				"archived": true,
			},
			"trajectoryMetadata": map[string]interface{}{
				"parentConversationId": "active-1",
			},
		},
	}

	for i := 1; i <= 7; i++ {
		id := fmt.Sprintf("arch-%02d", i)
		created := time.Date(2026, 11, i, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
		modified := time.Date(2026, 11, 20-i, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
		title := fmt.Sprintf("Archived Topic %02d", i)
		if i == 3 {
			title = "Battery Drain Special Search"
		}
		summaries[id] = map[string]interface{}{
			"summary":          title,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        12,
			"createdTime":      created,
			"lastModifiedTime": modified,
			"annotations": map[string]interface{}{
				"title":    title,
				"archived": true,
			},
		}
	}

	p, cleanup := newMockArchivedUpstreamProxy(t, summaries)
	defer cleanup()

	// 1. Default GetAllCascadeTrajectories with X-Exclude-Archived: 1 returns ONLY active-1 + archivedCount=7.
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Exclude-Archived", "1")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Archived-Count"); got != "7" {
		t.Fatalf("expected X-Archived-Count=7, got %q", got)
	}
	var listResp struct {
		TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
		ArchivedCount       int                        `json:"archivedCount"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode active list: %v", err)
	}
	if listResp.ArchivedCount != 7 {
		t.Fatalf("expected archivedCount=7, got %d", listResp.ArchivedCount)
	}
	if len(listResp.TrajectorySummaries) != 1 {
		t.Fatalf("expected only 1 active summary, got %d: %v", len(listResp.TrajectorySummaries), listResp.TrajectorySummaries)
	}
	if _, ok := listResp.TrajectorySummaries["active-1"]; !ok {
		t.Fatalf("expected active-1 to be present")
	}

	// 2. Paginated GET /gateway/conversations/archived?limit=3&offset=0&sort=activity
	pageReq := httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=3&offset=0&sort=activity", nil)
	pageRec := httptest.NewRecorder()
	p.ServeHTTP(pageRec, pageReq)
	if pageRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from archived page 1, got %d: %s", pageRec.Code, pageRec.Body.String())
	}
	var page1 struct {
		TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
		OrderedIDs          []string                   `json:"orderedIds"`
		Total               int                        `json:"total"`
		Offset              int                        `json:"offset"`
		Limit               int                        `json:"limit"`
		HasMore             bool                       `json:"hasMore"`
		NextOffset          int                        `json:"nextOffset"`
	}
	if err := json.Unmarshal(pageRec.Body.Bytes(), &page1); err != nil {
		t.Fatalf("decode page 1: %v", err)
	}
	if page1.Total != 7 || len(page1.OrderedIDs) != 3 || !page1.HasMore || page1.NextOffset != 3 {
		t.Fatalf("unexpected page 1 metadata: %+v", page1)
	}
	// Activity desc: modified = Nov (20-i), so arch-01 (Nov 19), arch-02 (Nov 18), arch-03 (Nov 17)
	if strings.Join(page1.OrderedIDs, ",") != "arch-01,arch-02,arch-03" {
		t.Fatalf("unexpected activity order: %v", page1.OrderedIDs)
	}

	// 3. Sort by created desc: arch-07 (Nov 7), arch-06 (Nov 6), arch-05 (Nov 5)
	createdReq := httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=3&offset=0&sort=created", nil)
	createdRec := httptest.NewRecorder()
	p.ServeHTTP(createdRec, createdReq)
	var createdPage struct {
		OrderedIDs []string `json:"orderedIds"`
	}
	if err := json.Unmarshal(createdRec.Body.Bytes(), &createdPage); err != nil {
		t.Fatalf("decode created page: %v", err)
	}
	if strings.Join(createdPage.OrderedIDs, ",") != "arch-07,arch-06,arch-05" {
		t.Fatalf("unexpected created order: %v", createdPage.OrderedIDs)
	}

	// 4. Search filter q=battery matches only arch-03
	searchReq := httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=50&offset=0&q=battery", nil)
	searchRec := httptest.NewRecorder()
	p.ServeHTTP(searchRec, searchReq)
	var searchPage struct {
		OrderedIDs []string `json:"orderedIds"`
		Total      int      `json:"total"`
		HasMore    bool     `json:"hasMore"`
	}
	if err := json.Unmarshal(searchRec.Body.Bytes(), &searchPage); err != nil {
		t.Fatalf("decode search page: %v", err)
	}
	if searchPage.Total != 1 || searchPage.HasMore || len(searchPage.OrderedIDs) != 1 || searchPage.OrderedIDs[0] != "arch-03" {
		t.Fatalf("unexpected search page: %+v", searchPage)
	}
}

func TestArchivedConversations_SortByLastPromptWithFallback(t *testing.T) {
	summaries := map[string]map[string]interface{}{
		"bg-updated-old-prompt": {
			"summary":           "Old prompt updated by bg job",
			"status":            "CASCADE_RUN_STATUS_IDLE",
			"stepCount":         5,
			"createdTime":       "2026-12-01T08:00:00Z",
			"lastModifiedTime":  "2026-12-05T12:00:00Z",
			"lastUserInputTime": "2026-12-02T09:00:00Z",
			"annotations":       map[string]interface{}{"title": "BG", "archived": true},
		},
		"fresh-prompt": {
			"summary":           "Fresh prompt",
			"status":            "CASCADE_RUN_STATUS_IDLE",
			"stepCount":         3,
			"createdTime":       "2026-12-03T08:00:00Z",
			"lastModifiedTime":  "2026-12-04T10:00:00Z",
			"lastUserInputTime": "2026-12-04T09:50:00Z",
			"annotations":       map[string]interface{}{"title": "Fresh", "archived": true},
		},
		"missing-prompt-fallback": {
			"summary":          "No prompt field",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        2,
			"createdTime":      "2026-12-01T07:00:00Z",
			"lastModifiedTime": "2026-12-03T12:00:00Z",
			"annotations":      map[string]interface{}{"title": "Fallback", "archived": true},
		},
	}
	p, closeFn := newMockArchivedUpstreamProxy(t, summaries)
	defer closeFn()

	req := httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=10&offset=0&sort=last_prompt", nil)
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var page struct {
		OrderedIDs []string `json:"orderedIds"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// Expected: fresh-prompt (Dec 4 09:50) > missing-prompt-fallback (falls back to Dec 3 12:00) > bg-updated-old-prompt (Dec 2 09:00)
	want := "fresh-prompt,missing-prompt-fallback,bg-updated-old-prompt"
	if strings.Join(page.OrderedIDs, ",") != want {
		t.Fatalf("sort=last_prompt order=%v, want %s", page.OrderedIDs, want)
	}
}

func TestArchivedConversations_PreservesCloudEmptyDraftsTopLevelAndDiskTitles(t *testing.T) {
	home := testutil.TempHome(t)
	convDir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	annDir := filepath.Join(home, ".gemini", "antigravity", "annotations")
	if err := os.MkdirAll(convDir, 0o700); err != nil {
		t.Fatalf("mkdir convDir: %v", err)
	}
	if err := os.MkdirAll(annDir, 0o700); err != nil {
		t.Fatalf("mkdir annDir: %v", err)
	}

	localID := "11111111-1111-1111-1111-111111111111"
	cloudID := "22222222-2222-2222-2222-222222222222"
	emptyDraftID := "33333333-3333-3333-3333-333333333333"
	topLevelArchID := "44444444-4444-4444-4444-444444444444"
	subagentTopID := "55555555-5555-5555-5555-555555555555"

	// Create local .db files for local entries so diskConvIDs activates (simulating real host).
	// Deliberately do NOT create a local .db for cloudID!
	for _, id := range []string{localID, emptyDraftID, topLevelArchID} {
		if err := os.WriteFile(filepath.Join(convDir, id+".db"), []byte("db"), 0o600); err != nil {
			t.Fatalf("write fake db: %v", err)
		}
	}
	// Put a custom title only in .pbtxt for localID (omitted from upstream summary).
	if err := os.WriteFile(filepath.Join(annDir, localID+".pbtxt"), []byte(`title:"Custom Disk Vault Title" archived:true`+"\n"), 0o600); err != nil {
		t.Fatalf("write pbtxt: %v", err)
	}

	oldTS := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	summaries := map[string]map[string]interface{}{
		localID: {
			"summary":          "",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        6,
			"createdTime":      oldTS,
			"lastModifiedTime": "2026-12-04T12:00:00Z",
		},
		cloudID: {
			"summary":          "Cloud Archived Session",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        14,
			"cloud":            true,
			"createdTime":      oldTS,
			"lastModifiedTime": "2026-12-04T13:00:00Z",
			"annotations": map[string]interface{}{
				"title":    "Cloud Archived Session",
				"archived": true,
			},
		},
		emptyDraftID: {
			"summary":          "",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        0,
			"createdTime":      oldTS,
			"lastModifiedTime": "2026-12-04T11:00:00Z",
			"annotations": map[string]interface{}{
				"archived": true,
			},
		},
		topLevelArchID: {
			"summary":          "Top Level Archived Flag",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        4,
			"archived":         true,
			"createdTime":      oldTS,
			"lastModifiedTime": "2026-12-04T10:00:00Z",
		},
		subagentTopID: {
			"summary":              "Archived Top-Level Subagent",
			"status":               "CASCADE_RUN_STATUS_IDLE",
			"stepCount":            3,
			"parentConversationId": localID,
			"createdTime":          oldTS,
			"lastModifiedTime":     "2026-12-04T14:00:00Z",
			"annotations": map[string]interface{}{
				"archived": true,
			},
		},
	}

	p, cleanup := newMockArchivedUpstreamProxy(t, summaries)
	defer cleanup()

	// 1. GetAllCascadeTrajectories with X-Exclude-Archived: 1 must report archivedCount=4 (excluding top-level subagent).
	listReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	listReq.Header.Set("Content-Type", "application/json")
	listReq.Header.Set("X-Exclude-Archived", "1")
	listRec := httptest.NewRecorder()
	p.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	if got := listRec.Header().Get("X-Archived-Count"); got != "4" {
		t.Fatalf("expected X-Archived-Count=4, got %q", got)
	}

	// 2. Paginated /gateway/conversations/archived must return all 4 (including cloudID, emptyDraftID, topLevelArchID, localID).
	pageReq := httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=50&offset=0&sort=activity", nil)
	pageRec := httptest.NewRecorder()
	p.ServeHTTP(pageRec, pageReq)
	if pageRec.Code != http.StatusOK {
		t.Fatalf("archived page status=%d body=%s", pageRec.Code, pageRec.Body.String())
	}
	var pageResp struct {
		TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
		OrderedIDs          []string                   `json:"orderedIds"`
		Total               int                        `json:"total"`
	}
	if err := json.Unmarshal(pageRec.Body.Bytes(), &pageResp); err != nil {
		t.Fatalf("decode pageResp: %v", err)
	}
	if pageResp.Total != 4 || len(pageResp.OrderedIDs) != 4 {
		t.Fatalf("expected total=4 & 4 orderedIds, got total=%d ordered=%v", pageResp.Total, pageResp.OrderedIDs)
	}
	wantOrder := strings.Join([]string{cloudID, localID, emptyDraftID, topLevelArchID}, ",")
	if strings.Join(pageResp.OrderedIDs, ",") != wantOrder {
		t.Fatalf("unexpected archived order: got %v, want %s", pageResp.OrderedIDs, wantOrder)
	}

	// 3. Searching by a title stored only in disk .pbtxt must match localID.
	qReq := httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=50&offset=0&q=Vault", nil)
	qRec := httptest.NewRecorder()
	p.ServeHTTP(qRec, qReq)
	var qResp struct {
		OrderedIDs []string `json:"orderedIds"`
		Total      int      `json:"total"`
	}
	if err := json.Unmarshal(qRec.Body.Bytes(), &qResp); err != nil {
		t.Fatalf("decode qResp: %v", err)
	}
	if qResp.Total != 1 || len(qResp.OrderedIDs) != 1 || qResp.OrderedIDs[0] != localID {
		t.Fatalf("expected disk .pbtxt title search to match %s, got %+v", localID, qResp)
	}
}
