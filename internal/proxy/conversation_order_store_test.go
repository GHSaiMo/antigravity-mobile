package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestConversationOrderSyncRoundTrip(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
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
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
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

func TestConversationOrder_RestartRecoveryAndBaseRevCASAndHubSink(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")

	var sinkUpdatedAt int64
	SetHubConversationOrderChangeSink(func(updatedAtMs int64) {
		sinkUpdatedAt = updatedAtMs
	})
	defer SetHubConversationOrderChangeSink(nil)

	p := &Proxy{}
	patch1, _ := json.Marshal(map[string]any{
		"orderMode":          "creation",
		"expandedFolderIds":  []string{"project:p1", "chat"},
		"collapsedFolderIds": []string{"project:p2"},
	})
	rec1 := httptest.NewRecorder()
	p.HandleConversationOrder(rec1, httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", bytes.NewReader(patch1)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("patch1 status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	var st1 ConversationOrderStatusResponse
	if err := json.Unmarshal(rec1.Body.Bytes(), &st1); err != nil {
		t.Fatalf("unmarshal st1: %v", err)
	}
	if st1.Rev != 1 {
		t.Fatalf("expected Rev=1 after first change, got %d", st1.Rev)
	}
	if sinkUpdatedAt != st1.UpdatedAtMs || sinkUpdatedAt <= 0 {
		t.Fatalf("expected Hub conversation-order sink called with %d, got %d", st1.UpdatedAtMs, sinkUpdatedAt)
	}

	// Second change advances Rev to 2.
	patch2, _ := json.Marshal(map[string]any{
		"baseRev":   st1.Rev,
		"orderMode": "activity",
	})
	rec2 := httptest.NewRecorder()
	p.HandleConversationOrder(rec2, httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", bytes.NewReader(patch2)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("patch2 status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	var st2 ConversationOrderStatusResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &st2)
	if st2.Rev != 2 {
		t.Fatalf("expected Rev=2, got %d", st2.Rev)
	}

	// Stale baseRev=1 must return 409 Conflict with latest prefs and currentRev=2.
	stalePatch, _ := json.Marshal(map[string]any{
		"baseRev":   1,
		"orderMode": "creation",
	})
	recStale := httptest.NewRecorder()
	p.HandleConversationOrder(recStale, httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", bytes.NewReader(stalePatch)))
	if recStale.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on stale baseRev, got %d body=%s", recStale.Code, recStale.Body.String())
	}
	var conflictBody struct {
		Error      string                          `json:"error"`
		CurrentRev int64                           `json:"currentRev"`
		Prefs      ConversationOrderStatusResponse `json:"prefs"`
	}
	if err := json.Unmarshal(recStale.Body.Bytes(), &conflictBody); err != nil {
		t.Fatalf("unmarshal 409 body: %v", err)
	}
	if conflictBody.CurrentRev != 2 || conflictBody.Prefs.Rev != 2 {
		t.Fatalf("expected 409 body to include currentRev=2 and latest prefs, got %+v", conflictBody)
	}

	// Stale baseRev=0 must also return 409 Conflict once Rev has advanced past 0.
	staleZeroPatch, _ := json.Marshal(map[string]any{
		"baseRev":   0,
		"orderMode": "creation",
	})
	recZero := httptest.NewRecorder()
	p.HandleConversationOrder(recZero, httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", bytes.NewReader(staleZeroPatch)))
	if recZero.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on stale baseRev=0, got %d body=%s", recZero.Code, recZero.Body.String())
	}

	// Simulate disk file with overlapping expanded/collapsed entries and gateway restart.
	diskOverlap, _ := json.Marshal(ConversationOrderPrefs{
		OrderMode:          ConversationOrderModeActivity,
		ExpandedFolderIDs:  []string{"p1", "project:p1", "chat"},
		CollapsedFolderIDs: []string{"project:p1", "project:p2"},
		Rev:                7,
		UpdatedAtMs:        st2.UpdatedAtMs + 10,
	})
	if err := os.WriteFile(conversationOrderPrefsFilePath(), diskOverlap, 0o600); err != nil {
		t.Fatalf("write disk fixture: %v", err)
	}
	pRestart := &Proxy{}
	reloaded := pRestart.GetConversationOrderStatus()
	if reloaded.Rev != 7 {
		t.Fatalf("expected reloaded Rev=7, got %d", reloaded.Rev)
	}
	if len(reloaded.ExpandedFolderIDs) != 2 || reloaded.ExpandedFolderIDs[0] != "project:p1" || reloaded.ExpandedFolderIDs[1] != "chat" {
		t.Fatalf("expected canonicalized ExpandedFolderIDs after restart, got %v", reloaded.ExpandedFolderIDs)
	}
	if len(reloaded.CollapsedFolderIDs) != 1 || reloaded.CollapsedFolderIDs[0] != "project:p2" {
		t.Fatalf("expected mutually reconciled CollapsedFolderIDs [project:p2] after restart, got %v", reloaded.CollapsedFolderIDs)
	}
}

