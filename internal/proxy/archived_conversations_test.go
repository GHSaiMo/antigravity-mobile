package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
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
