package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConversationOrderSyncRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	p := &Proxy{}

	// 1. Initial GET returns default activity mode and updatedAtMs == 0
	rec := httptest.NewRecorder()
	p.HandleConversationOrder(rec, httptest.NewRequest(http.MethodGet, "/gateway/conversation-order", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var initial ConversationOrderStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &initial); err != nil {
		t.Fatalf("unmarshal initial: %v", err)
	}
	if initial.OrderMode != ConversationOrderModeActivity || initial.UpdatedAtMs != 0 {
		t.Fatalf("unexpected initial state: %+v", initial)
	}
	if initial.WebProjectsFolderSortBy != "last_updated" {
		t.Fatalf("expected default webProjectsFolderSortBy=last_updated, got %q", initial.WebProjectsFolderSortBy)
	}

	// 2. iOS posts canonical folder IDs and per-folder conversation order
	iosPatch := map[string]interface{}{
		"orderMode":         "creation",
		"pinnedFolderIds":   []string{"project:pid-rec", "chat"},
		"customFolderOrder": []string{"project:pid-mgy", "project:pid-rec", "chat"},
		"customConversationOrder": map[string][]string{
			"project:pid-rec": {"cid-2", "cid-1"},
			"chat":            {"cid-chat-1"},
		},
	}
	body, _ := json.Marshal(iosPatch)
	rec2 := httptest.NewRecorder()
	p.HandleConversationOrder(rec2, httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", bytes.NewReader(body)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 on POST, got %d: %s", rec2.Code, rec2.Body.String())
	}
	var afterIOS ConversationOrderStatusResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &afterIOS); err != nil {
		t.Fatalf("unmarshal afterIOS: %v", err)
	}
	if afterIOS.OrderMode != "creation" || afterIOS.UpdatedAtMs <= 0 {
		t.Fatalf("unexpected afterIOS: %+v", afterIOS)
	}
	if len(afterIOS.WebProjectsOrder) != 2 || afterIOS.WebProjectsOrder[0] != "pid-mgy" || afterIOS.WebProjectsOrder[1] != "pid-rec" {
		t.Fatalf("unexpected WebProjectsOrder: %+v", afterIOS.WebProjectsOrder)
	}
	if afterIOS.WebProjectsFolderSortBy != "custom" {
		t.Fatalf("expected webProjectsFolderSortBy=custom, got %q", afterIOS.WebProjectsFolderSortBy)
	}

	// 3. Web posts updated flat conversation order and switches back to activity
	webPatch := map[string]interface{}{
		"orderMode":                    "activity",
		"webProjectsFolderSortBy":      "last_updated",
		"webProjectsConversationOrder": []string{"cid-1", "cid-2", "cid-new"},
	}
	webBody, _ := json.Marshal(webPatch)
	rec3 := httptest.NewRecorder()
	p.HandleConversationOrder(rec3, httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", bytes.NewReader(webBody)))
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 on Web POST, got %d", rec3.Code)
	}
	var afterWeb ConversationOrderStatusResponse
	if err := json.Unmarshal(rec3.Body.Bytes(), &afterWeb); err != nil {
		t.Fatalf("unmarshal afterWeb: %v", err)
	}
	if afterWeb.OrderMode != "activity" {
		t.Fatalf("expected activity mode, got %q", afterWeb.OrderMode)
	}
	if gotRec := afterWeb.CustomConversationOrder["project:pid-rec"]; len(gotRec) != 2 || gotRec[0] != "cid-1" || gotRec[1] != "cid-2" {
		t.Fatalf("expected project:pid-rec re-ranked to [cid-1 cid-2], got %+v", gotRec)
	}
	if gotFlat := afterWeb.CustomConversationOrder["__flat__"]; len(gotFlat) != 4 || gotFlat[0] != "cid-1" || gotFlat[1] != "cid-2" || gotFlat[2] != "cid-new" || gotFlat[3] != "cid-chat-1" {
		t.Fatalf("expected __flat__ to preserve other folder order while ranking [cid-1 cid-2 cid-new cid-chat-1], got %+v", gotFlat)
	}
}

func TestConversationOrderPinnedFolderCanonicalOrderAndAnnotationSync(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	p := &Proxy{}

	// 1. Pinned folders sent in alphabetical UUID order must be returned ordered by CustomFolderOrder.
	patch := map[string]interface{}{
		"orderMode":           "creation",
		"folderOrderAnchored": true,
		"pinnedFolderIds":     []string{"project:aaa-baiya", "project:bbb-mgy", "project:ccc-rec"},
		"customFolderOrder":   []string{"project:ccc-rec", "project:zzz-docker", "project:bbb-mgy", "project:aaa-baiya"},
	}
	body, _ := json.Marshal(patch)
	rec := httptest.NewRecorder()
	p.HandleConversationOrder(rec, httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var status ConversationOrderStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	wantPinned := []string{"project:ccc-rec", "project:bbb-mgy", "project:aaa-baiya"}
	if len(status.PinnedFolderIDs) != 3 || status.PinnedFolderIDs[0] != wantPinned[0] || status.PinnedFolderIDs[1] != wantPinned[1] || status.PinnedFolderIDs[2] != wantPinned[2] {
		t.Fatalf("expected PinnedFolderIDs ordered by CustomFolderOrder %v, got %v", wantPinned, status.PinnedFolderIDs)
	}
	wantWebPinned := []string{"ccc-rec", "bbb-mgy", "aaa-baiya"}
	if len(status.WebPinnedProjectIDs) != 3 || status.WebPinnedProjectIDs[0] != wantWebPinned[0] || status.WebPinnedProjectIDs[1] != wantWebPinned[1] || status.WebPinnedProjectIDs[2] != wantWebPinned[2] {
		t.Fatalf("expected WebPinnedProjectIDs %v, got %v", wantWebPinned, status.WebPinnedProjectIDs)
	}

	// 2. Desktop Web reordering pinned workspaces alone updates CustomFolderOrder relative positions.
	reorderPatch := map[string]interface{}{
		"webPinnedProjectIds": []string{"bbb-mgy", "ccc-rec", "aaa-baiya"},
	}
	reorderBody, _ := json.Marshal(reorderPatch)
	rec2 := httptest.NewRecorder()
	p.HandleConversationOrder(rec2, httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", bytes.NewReader(reorderBody)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec2.Code)
	}
	var afterReorder ConversationOrderStatusResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &afterReorder); err != nil {
		t.Fatalf("unmarshal afterReorder: %v", err)
	}
	if len(afterReorder.WebPinnedProjectIDs) != 3 || afterReorder.WebPinnedProjectIDs[0] != "bbb-mgy" || afterReorder.WebPinnedProjectIDs[1] != "ccc-rec" {
		t.Fatalf("expected reordered WebPinnedProjectIDs [bbb-mgy ccc-rec aaa-baiya], got %v", afterReorder.WebPinnedProjectIDs)
	}
	if len(afterReorder.CustomFolderOrder) != 4 || afterReorder.CustomFolderOrder[0] != "project:bbb-mgy" || afterReorder.CustomFolderOrder[1] != "project:zzz-docker" || afterReorder.CustomFolderOrder[2] != "project:ccc-rec" {
		t.Fatalf("expected CustomFolderOrder relative merge, got %v", afterReorder.CustomFolderOrder)
	}

	// 3. Annotation pin/unpin sync updates PinnedConversationOrder across all clients.
	p.SyncPinnedConversationFromAnnotation([]string{"cid-first"}, true)
	p.SyncPinnedConversationFromAnnotation([]string{"cid-second"}, true)
	stPinned := p.GetConversationOrderStatus()
	if len(stPinned.PinnedConversationOrder) != 2 || stPinned.PinnedConversationOrder[0] != "cid-second" || stPinned.PinnedConversationOrder[1] != "cid-first" {
		t.Fatalf("expected PinnedConversationOrder [cid-second cid-first], got %v", stPinned.PinnedConversationOrder)
	}
	p.SyncPinnedConversationFromAnnotation([]string{"cid-second"}, false)
	stUnpinned := p.GetConversationOrderStatus()
	if len(stUnpinned.PinnedConversationOrder) != 1 || stUnpinned.PinnedConversationOrder[0] != "cid-first" {
		t.Fatalf("expected PinnedConversationOrder [cid-first] after unpin, got %v", stUnpinned.PinnedConversationOrder)
	}

	// 4. Roaming folder expand/collapse sync (disjoint enforcement + Web projections)
	expBody, _ := json.Marshal(map[string]interface{}{
		"expandedFolderIds":  []string{"project:bbb-mgy", "chat"},
		"collapsedFolderIds": []string{"project:ccc-rec"},
	})
	recExp := httptest.NewRecorder()
	p.HandleConversationOrder(recExp, httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", bytes.NewReader(expBody)))
	if recExp.Code != http.StatusOK {
		t.Fatalf("expected 200 on expand/collapse patch, got %d", recExp.Code)
	}
	var stExp ConversationOrderStatusResponse
	if err := json.Unmarshal(recExp.Body.Bytes(), &stExp); err != nil {
		t.Fatalf("unmarshal stExp: %v", err)
	}
	if len(stExp.ExpandedFolderIDs) != 2 || stExp.ExpandedFolderIDs[0] != "project:bbb-mgy" || stExp.ExpandedFolderIDs[1] != "chat" {
		t.Fatalf("unexpected ExpandedFolderIDs: %v", stExp.ExpandedFolderIDs)
	}
	if len(stExp.WebExpandedProjectIDs) != 1 || stExp.WebExpandedProjectIDs[0] != "bbb-mgy" {
		t.Fatalf("unexpected WebExpandedProjectIDs: %v", stExp.WebExpandedProjectIDs)
	}
	if len(stExp.CollapsedFolderIDs) != 1 || stExp.CollapsedFolderIDs[0] != "project:ccc-rec" {
		t.Fatalf("unexpected CollapsedFolderIDs: %v", stExp.CollapsedFolderIDs)
	}
	// Moving ccc-rec into expanded removes it from collapsed automatically
	expBody2, _ := json.Marshal(map[string]interface{}{
		"webExpandedProjectIds": []string{"ccc-rec"},
	})
	recExp2 := httptest.NewRecorder()
	p.HandleConversationOrder(recExp2, httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", bytes.NewReader(expBody2)))
	var stExp2 ConversationOrderStatusResponse
	_ = json.Unmarshal(recExp2.Body.Bytes(), &stExp2)
	if len(stExp2.CollapsedFolderIDs) != 0 {
		t.Fatalf("expected project:ccc-rec removed from CollapsedFolderIDs after web expand, got %v", stExp2.CollapsedFolderIDs)
	}
}

