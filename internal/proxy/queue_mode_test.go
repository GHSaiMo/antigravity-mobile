package proxy

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func resetQueueCoordForTest(t *testing.T) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))
	queueCoordMu.Lock()
	queueCoordLoaded = false
	queueCoordDir = ""
	queueModesByCascade = make(map[string]string)
	managedQueues = make(map[string][]managedQueueEntry)
	dispatchingCascades = make(map[string]bool)
	dispatchBackoff = make(map[string]time.Time)
	queueCoordMu.Unlock()
}

func TestQueueModeDefaultAndToggle(t *testing.T) {
	resetQueueCoordForTest(t)
	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	cid := "cid-queue-mode-1"

	if got := p.GetQueueMode(cid); got != QueueModeMerge {
		t.Fatalf("default queue mode = %q, want %q", got, QueueModeMerge)
	}

	// Switch to sequential via HTTP handler
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/gateway/queue-mode", strings.NewReader(`{"cascadeId":"cid-queue-mode-1","mode":"sequential"}`))
	p.HandleQueueMode(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /gateway/queue-mode status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := p.GetQueueMode(cid); got != QueueModeSequential {
		t.Fatalf("after PUT sequential, mode = %q, want %q", got, QueueModeSequential)
	}

	// GET confirms sequential
	recGet := httptest.NewRecorder()
	p.HandleQueueMode(recGet, httptest.NewRequest(http.MethodGet, "/gateway/queue-mode?cascadeId=cid-queue-mode-1", nil))
	var getResp map[string]any
	if err := json.Unmarshal(recGet.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("decode GET response: %v", err)
	}
	if getResp["mode"] != QueueModeSequential {
		t.Fatalf("GET mode = %v, want sequential", getResp["mode"])
	}
}

func TestManagedQueueEnqueueMergeAndDelete(t *testing.T) {
	resetQueueCoordForTest(t)
	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	cid := "cid-merge-1"

	q1 := p.EnqueueManagedQueueItem(cid, "cmid-1", "MODEL_A", map[string]interface{}{
		"cascadeId": cid,
		"items":     []interface{}{map[string]interface{}{"text": "第一条指令"}},
		"media":     []interface{}{map[string]interface{}{"inlineData": "QUFB", "mimeType": "image/jpeg"}},
	})
	q2 := p.EnqueueManagedQueueItem(cid, "cmid-2", "MODEL_B", map[string]interface{}{
		"cascadeId": cid,
		"items":     []interface{}{map[string]interface{}{"text": "第二条指令"}},
		"media":     []interface{}{map[string]interface{}{"inlineData": "QkJC", "mimeType": "image/png"}},
	})

	items := p.GetManagedQueuedMessages(cid)
	if len(items) != 2 {
		t.Fatalf("expected 2 managed queue items, got %d", len(items))
	}

	// Merge builds one combined payload preserving both texts and both media entries
	queueCoordMu.Lock()
	entries := append([]managedQueueEntry(nil), managedQueues[cid]...)
	queueCoordMu.Unlock()
	merged, model := buildMergedDispatchPayload(entries)
	if model != "MODEL_B" {
		t.Fatalf("merged targetModel = %q, want MODEL_B", model)
	}
	if txt, _ := merged["text"].(string); !strings.Contains(txt, "[1] 第一条指令（对应附图：图1）") || !strings.Contains(txt, "[2] 第二条指令（对应附图：图2）") {
		t.Fatalf("merged text missing numbered image correspondence: %q", txt)
	}
	if mediaList, _ := merged["media"].([]interface{}); len(mediaList) != 2 {
		t.Fatalf("merged media count = %d, want 2", len(mediaList))
	}

	// Non-image video URIs must never leak into QueuedMessageItem.ImageURLs
	qVid := p.EnqueueManagedQueueItem(cid, "cmid-vid", "MODEL_B", map[string]interface{}{
		"cascadeId": cid,
		"items":     []interface{}{map[string]interface{}{"text": "视频反馈"}},
		"media":     []interface{}{map[string]interface{}{"uri": "file:///tmp/demo.mp4", "mimeType": "video/mp4"}},
	})
	if len(qVid.ImageURLs) != 0 || len(qVid.Media) != 0 {
		t.Fatalf("video attachment leaked into queued image preview: media=%v urls=%v", qVid.Media, qVid.ImageURLs)
	}
	_ = p.RemoveManagedQueueItem(cid, qVid.ID, "")

	// Deleting q1 by ID and q2 by clientMessageId empties the queue
	if !p.RemoveManagedQueueItem(cid, q1.ID, "") {
		t.Fatalf("expected RemoveManagedQueueItem by ID to succeed")
	}
	if !p.RemoveManagedQueueItem(cid, "", q2.ClientMessageID) {
		t.Fatalf("expected RemoveManagedQueueItem by clientMessageId to succeed")
	}
	if got := p.GetManagedQueuedMessages(cid); len(got) != 0 {
		t.Fatalf("expected empty managed queue after removals, got %d", len(got))
	}
}

func TestHydrateMediaAttachmentIDs(t *testing.T) {
	resetQueueCoordForTest(t)
	inbox, err := AttachmentInboxDir()
	if err != nil {
		t.Fatalf("AttachmentInboxDir: %v", err)
	}

	// Write a tiny valid 1x1 PNG into Inbox under <yyyy-MM>/<id16>-photo.png
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	attID := "0123456789abcdef"
	subDir := filepath.Join(inbox, "2026-12")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	filePath := filepath.Join(subDir, attID+"-photo.png")
	if err := os.WriteFile(filePath, pngBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png: %v", err)
	}

	rawMap := map[string]interface{}{
		"cascadeId":          "cid-img-hydrate",
		"items":              []interface{}{map[string]interface{}{"text": "check image"}},
		"mediaAttachmentIds": []interface{}{attID},
	}
	changed, err := applyAttachmentsToMessage(rawMap)
	if err != nil {
		t.Fatalf("applyAttachmentsToMessage error: %v", err)
	}
	if !changed {
		t.Fatalf("expected applyAttachmentsToMessage to report changed=true")
	}
	if _, stillHas := rawMap["mediaAttachmentIds"]; stillHas {
		t.Fatalf("expected mediaAttachmentIds to be stripped")
	}
	mediaList, _ := rawMap["media"].([]interface{})
	if len(mediaList) != 1 {
		t.Fatalf("expected 1 hydrated media entry, got %d", len(mediaList))
	}
	m0, _ := mediaList[0].(map[string]interface{})
	wantB64 := base64.StdEncoding.EncodeToString(pngBuf.Bytes())
	if m0["inlineData"] != wantB64 {
		t.Fatalf("hydrated inlineData mismatch")
	}
	if m0["mimeType"] != "image/png" {
		t.Fatalf("hydrated mimeType = %v, want image/png", m0["mimeType"])
	}
}

func TestMarkDraftSentFromPayloadPreservesNewerDivergedDraft(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	cid := "cid-slow-send-preserve"
	scope := "conv:" + cid

	// User already started typing a brand-new follow-up ("另外用户") while prior slow message was in-flight.
	rNew := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 0, "deviceId": "ios-1", "deviceLabel": "iPhone",
		"text": "另外用户",
	})
	if rNew.Code != http.StatusOK {
		t.Fatalf("save new draft status=%d", rNew.Code)
	}

	// Prior slow message ("旧的长消息内容") finishes and triggers MarkDraftSentFromPayload.
	oldSendPayload := []byte(`{"cascadeId":"cid-slow-send-preserve","items":[{"text":"旧的长消息内容"}]}`)
	p.MarkDraftSentFromPayload(cid, oldSendPayload)

	draftsMu.Lock()
	d := draftsStore[scope]
	draftsMu.Unlock()
	if d == nil || d.Deleted || d.Text != "另外用户" {
		t.Fatalf("expected newer diverged draft '另外用户' to survive slow send completion, got %+v", d)
	}

	// Sending a message that actually matches "另外用户" DOES tombstone it.
	matchingPayload := []byte(`{"cascadeId":"cid-slow-send-preserve","items":[{"text":"另外用户"}]}`)
	p.MarkDraftSentFromPayload(cid, matchingPayload)
	draftsMu.Lock()
	dAfter := draftsStore[scope]
	draftsMu.Unlock()
	if dAfter == nil || !dAfter.Deleted || dAfter.DeletedReason != "sent" {
		t.Fatalf("expected matching draft to be tombstoned as sent, got %+v", dAfter)
	}
}
