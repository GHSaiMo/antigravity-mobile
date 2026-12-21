package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"antigravity-mobile/internal/testutil"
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
	recentlyDispatchedMap = make(map[string][]dispatchedQueueMarker)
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
	if txt, _ := merged["text"].(string); !strings.Contains(txt, "[1] (图片1) 第一条指令") || !strings.Contains(txt, "[2] (图片2) 第二条指令") {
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

func TestMergedDispatchMultiAssetAttributionAndConsolidation(t *testing.T) {
	resetQueueCoordForTest(t)
	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	cid := "cid-multi-asset"

	attVidLine := "- /Users/dev/Inbox/2026-12/0123456789abcdef-ScreenRecording_07-13.mp4 (mp4, 3.9 MB)"
	attPdfLine := "- /Users/dev/Inbox/2026-12/fedcba9876543210-spec.pdf (pdf, 1.2 MB)"

	p.EnqueueManagedQueueItem(cid, "cmid-1", "MODEL_A", map[string]interface{}{
		"cascadeId": cid,
		"items":     []interface{}{map[string]interface{}{"text": "先看这两张图和规格文档\n\n" + attachmentHeader + "\n" + attPdfLine}},
		"media": []interface{}{
			map[string]interface{}{"inlineData": "QUFB", "mimeType": "image/jpeg"},
			map[string]interface{}{"inlineData": "QkJC", "mimeType": "image/png"},
		},
	})
	p.EnqueueManagedQueueItem(cid, "cmid-2", "MODEL_A", map[string]interface{}{
		"cascadeId": cid,
		"items":     []interface{}{map[string]interface{}{"text": "展开正常，收起不正常\n\n" + attachmentHeader + "\n" + attVidLine}},
		"media": []interface{}{
			// Staged copy of the same video should NOT double-count!
			map[string]interface{}{"uri": "file:///Users/dev/Inbox/.tmp/media-1/0123456789abcdef-ScreenRecording_07-13.mp4", "mimeType": "video/mp4"},
		},
	})
	p.EnqueueManagedQueueItem(cid, "cmid-3", "MODEL_B", map[string]interface{}{
		"cascadeId": cid,
		"items":     []interface{}{map[string]interface{}{"text": ""}},
		"media": []interface{}{
			map[string]interface{}{"inlineData": "Q0ND", "mimeType": "image/webp"},
		},
	})

	queueCoordMu.Lock()
	entries := append([]managedQueueEntry(nil), managedQueues[cid]...)
	queueCoordMu.Unlock()

	merged, model := buildMergedDispatchPayload(entries)
	if model != "MODEL_B" {
		t.Fatalf("model = %q, want MODEL_B", model)
	}
	txt, _ := merged["text"].(string)
	if !strings.Contains(txt, "[1] (图片1、图片2、文档1: spec.pdf) 先看这两张图和规格文档") {
		t.Fatalf("entry 1 missing clear image+doc attribution: %q", txt)
	}
	if !strings.Contains(txt, "[2] (视频1: ScreenRecording_07-13.mp4) 展开正常，收起不正常") {
		t.Fatalf("entry 2 missing deduplicated video attribution: %q", txt)
	}
	if !strings.Contains(txt, "[3] (图片3)") {
		t.Fatalf("media-only entry 3 missing or misnumbered: %q", txt)
	}
	// Attachment header must appear ONLY ONCE, consolidated at the very end!
	if count := strings.Count(txt, attachmentHeader); count != 1 {
		t.Fatalf("expected exactly 1 consolidated attachment header, got %d in %q", count, txt)
	}
	headerPos := strings.Index(txt, attachmentHeader)
	entry3Pos := strings.Index(txt, "[3] (图片3)")
	if headerPos < entry3Pos {
		t.Fatalf("attachment header must follow all numbered entries: header=%d entry3=%d", headerPos, entry3Pos)
	}
	if !strings.Contains(txt[headerPos:], attPdfLine) || !strings.Contains(txt[headerPos:], attVidLine) {
		t.Fatalf("consolidated attachment block missing files: %q", txt[headerPos:])
	}
	if mergedItems, ok := merged["items"].([]interface{}); ok {
		for _, it := range mergedItems {
			if m, ok := it.(map[string]interface{}); ok && len(m) == 1 {
				if tVal, isStr := m["text"].(string); isStr && tVal == "" {
					t.Fatalf("merged items must not carry stray empty text entry: %#v", mergedItems)
				}
			}
		}
	}
}

func TestManagedQueueFIFOGuardrailPreventsLineJumping(t *testing.T) {
	resetQueueCoordForTest(t)
	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	cid := "cid-fifo-guard"

	// Existing queued item 1
	p.EnqueueManagedQueueItem(cid, "cmid-1", "MODEL_A", map[string]interface{}{
		"cascadeId": cid,
		"items":     []interface{}{map[string]interface{}{"text": "先发的任务"}},
	})

	// A newer normal message WITHOUT deliveryStrategy must NOT jump ahead of managed queue!
	normalMsg := map[string]interface{}{
		"cascadeId": cid,
		"items":     []interface{}{map[string]interface{}{"text": "后发的需求"}},
	}
	if !shouldHoldInManagedQueue(p, cid, normalMsg, false) {
		t.Fatalf("expected normal message without deliveryStrategy to be held in FIFO order when queue is non-empty")
	}

	// Explicit force-immediate (deliveryStrategy=1) is still allowed to bypass as user override.
	forceImmediateMsg := map[string]interface{}{
		"cascadeId":        cid,
		"deliveryStrategy": 1,
		"items":            []interface{}{map[string]interface{}{"text": "强行插队"}},
	}
	if shouldHoldInManagedQueue(p, cid, forceImmediateMsg, true) {
		t.Fatalf("expected explicit deliveryStrategy=1 force-immediate to bypass queue hold")
	}
}

func TestFilterQueuedMessagesMatchesMergedDispatchAndDispatchedMarker(t *testing.T) {
	resetQueueCoordForTest(t)
	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	cid := "cid-dedup-merged"

	q1 := QueuedMessageItem{ID: "mgyq-1", ClientMessageID: "cid-1", Text: "临时加个需求，删掉左上角那个步骤悬浮"}
	q2 := QueuedMessageItem{ID: "mgyq-2", ClientMessageID: "cid-2", Text: "展开队列的往上推正常了，收起队列往下不正常\n\n" + attachmentHeader + "\n- /tmp/a.mp4 (mp4, 3.9 MB)"}

	// Merged user message entered trajectory with a brand-new dispatch clientMessageId
	allMsgs := []CascadeMessageItem{
		{
			ID:              "step-10",
			Type:            "user",
			ClientMessageID: "dispatch-merged-999",
			Text:            "[1] 临时加个需求，删掉左上角那个步骤悬浮\n\n[2] (视频1: a.mp4) 展开队列的往上推正常了，收起队列往下不正常\n\n" + attachmentHeader + "\n- /tmp/a.mp4 (mp4, 3.9 MB)",
		},
	}
	remaining := p.FilterQueuedMessagesAgainstTrajectory(cid, []QueuedMessageItem{q1, q2}, nil, allMsgs)
	if len(remaining) != 0 {
		t.Fatalf("expected merged items to be filtered once merged prompt is in trajectory, got %+v", remaining)
	}

	// Recently dispatched marker suppresses stale upstream echo immediately before trajectory updates
	queueCoordMu.Lock()
	recordDispatchedEntriesLocked(cid, []managedQueueEntry{{ID: "mgyq-3", ClientMessageID: "cid-3", Text: "刚点立即发送的条目"}})
	queueCoordMu.Unlock()
	mergedOut := p.MergeWithManagedQueuedMessages(cid, []QueuedMessageItem{{ID: "upstream-echo", ClientMessageID: "cid-3", Text: "刚点立即发送的条目"}})
	if len(mergedOut) != 0 {
		t.Fatalf("expected recently dispatched item to be suppressed immediately, got %+v", mergedOut)
	}
}

func TestManagedQueueDisabledByDefaultPreservesClassicPassthrough(t *testing.T) {
	resetQueueCoordForTest(t)
	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}, queueStopCh: make(chan struct{})}
	defer p.stopManagedQueueWatcher()

	if p.GetManagedQueueEnabled() {
		t.Fatalf("expected managedQueueEnabled to default to false")
	}
	msg := map[string]interface{}{
		"cascadeId":        "cid-classic-default",
		"deliveryStrategy": 2,
		"items":            []interface{}{map[string]interface{}{"text": "hello"}},
	}
	if shouldHoldInManagedQueue(p, "cid-classic-default", msg, true) {
		t.Fatalf("expected classic passthrough (shouldHoldInManagedQueue=false) when managedQueueEnabled is false")
	}

	p.SetManagedQueueEnabled(true)
	if !p.GetManagedQueueEnabled() {
		t.Fatalf("expected managedQueueEnabled to persist true")
	}
	if !shouldHoldInManagedQueue(p, "cid-classic-default", msg, true) {
		t.Fatalf("expected managed queue hold once managedQueueEnabled is true")
	}
}

func TestHardeningMediaMimeAndCrossConvDraftAndDismissedWaiting(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// 1. Cross-conversation draft scope mismatch rejected
	raw := map[string]interface{}{
		"cascadeId":     "cid-target",
		"useCloudDraft": true,
	}
	if _, _, rel, err := HydrateCloudDraftForSend(raw, "cid-target", "conv:cid-other"); err == nil {
		if rel != nil {
			rel()
		}
		t.Fatalf("expected cross-conversation draftScopeKey mismatch to fail")
	}

	// 2. WAITING + interactionDismissed must NOT resurrect ACTION when needsInput=false
	st := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":               "CASCADE_RUN_STATUS_WAITING_FOR_USER",
		"needsInput":           false,
		"interactionDismissed": true,
	}, 0, time.Now())
	if st.ResolvedStatus == ResolvedStatusAction {
		t.Fatalf("expected dismissed WAITING interaction not to stay ACTION, got %+v", st)
	}

	// 3. Image-only draft is cleanly tombstoned via MarkDraftSentFromPayloadWithMediaIDs
	cid := "cid-img-only-draft"
	scope := "conv:" + cid
	rec := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 0, "deviceId": "ios-1", "deviceLabel": "iPhone",
		"text": "",
		"attachments": []map[string]any{
			{"attachmentId": "0123456789abcdef", "filename": "shot.png", "mimeType": "image/png", "kind": "image"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("doDraftPut failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	hydratedPayload := []byte(`{"cascadeId":"` + cid + `","media":[{"inlineData":"AAAA","mimeType":"image/png"}]}`)
	p.MarkDraftSentFromPayloadWithMediaIDs(cid, hydratedPayload, []string{"0123456789abcdef"})
	draftsMu.Lock()
	got := draftsStore[scope]
	draftsMu.Unlock()
	if got == nil || !got.Deleted || got.DeletedReason != "sent" {
		t.Fatalf("expected image-only draft to be tombstoned after send, got %+v", got)
	}
}

func TestMergedDispatchLocalizedAttachmentTags(t *testing.T) {
	resetQueueCoordForTest(t)
	attPdf := "- /Users/dev/Inbox/2026-12/fedcba9876543210-spec.pdf (pdf, 1.2 MB)"
	attVid := "- /Users/dev/Inbox/2026-12/0123456789abcdef-clip.mp4 (mp4, 3.9 MB)"
	cases := []struct {
		lang      string
		wantFirst string
		wantSec   string
	}{
		{"vi", "[1] (Ảnh1, Ảnh2, Tài liệu1: spec.pdf) Check", "[2] (Video1: clip.mp4) Next"},
		{"ko", "[1] (이미지1, 이미지2, 문서1: spec.pdf) Check", "[2] (동영상1: clip.mp4) Next"},
		{"pt-BR", "[1] (Imagem1, Imagem2, Documento1: spec.pdf) Check", "[2] (Vídeo1: clip.mp4) Next"},
		{"ru", "[1] (Изображение 1, Изображение 2, Документ 1: spec.pdf) Check", "[2] (Видео 1: clip.mp4) Next"},
		{"es", "[1] (Imagen 1, Imagen 2, Documento 1: spec.pdf) Check", "[2] (Video 1: clip.mp4) Next"},
		{"de", "[1] (Bild 1, Bild 2, Dokument 1: spec.pdf) Check", "[2] (Video 1: clip.mp4) Next"},
		{"fr", "[1] (Image 1, Image 2, Document 1: spec.pdf) Check", "[2] (Vidéo 1: clip.mp4) Next"},
		{"id", "[1] (Gambar 1, Gambar 2, Dokumen 1: spec.pdf) Check", "[2] (Video 1: clip.mp4) Next"},
		{"in-ID", "[1] (Gambar 1, Gambar 2, Dokumen 1: spec.pdf) Check", "[2] (Video 1: clip.mp4) Next"},
		{"th", "[1] (รูปภาพ 1, รูปภาพ 2, เอกสาร 1: spec.pdf) Check", "[2] (วิดีโอ 1: clip.mp4) Next"},
		{"it", "[1] (Immagine 1, Immagine 2, Documento 1: spec.pdf) Check", "[2] (Video 1: clip.mp4) Next"},
		{"pl", "[1] (Obraz 1, Obraz 2, Dokument 1: spec.pdf) Check", "[2] (Wideo 1: clip.mp4) Next"},
		{"ar", "[1] (صورة 1، صورة 2، مستند 1: spec.pdf) Check", "[2] (فيديو 1: clip.mp4) Next"},
		{"uk", "[1] (Зображення 1, Зображення 2, Документ 1: spec.pdf) Check", "[2] (Відео 1: clip.mp4) Next"},
		{"he", "[1] (תמונה 1, תמונה 2, מסמך 1: spec.pdf) Check", "[2] (וידאו 1: clip.mp4) Next"},
		{"iw-IL", "[1] (תמונה 1, תמונה 2, מסמך 1: spec.pdf) Check", "[2] (וידאו 1: clip.mp4) Next"},
		{"ms", "[1] (Imej 1, Imej 2, Dokumen 1: spec.pdf) Check", "[2] (Video 1: clip.mp4) Next"},
		{"en", "[1] (Image1, Image2, Document1: spec.pdf) Check", "[2] (Video1: clip.mp4) Next"},
	}
	for _, tc := range cases {
		entries := []managedQueueEntry{
			{
				ID:     "q1",
				Text:   "Check\n\n" + attachmentHeader + "\n" + attPdf,
				UILang: tc.lang,
				Payload: map[string]interface{}{
					"items": []interface{}{map[string]interface{}{"text": "Check\n\n" + attachmentHeader + "\n" + attPdf}},
					"media": []interface{}{
						map[string]interface{}{"inlineData": "QUFB", "mimeType": "image/jpeg"},
						map[string]interface{}{"inlineData": "QkJC", "mimeType": "image/png"},
					},
				},
			},
			{
				ID:     "q2",
				Text:   "Next\n\n" + attachmentHeader + "\n" + attVid,
				UILang: tc.lang,
				Payload: map[string]interface{}{
					"items": []interface{}{map[string]interface{}{"text": "Next\n\n" + attachmentHeader + "\n" + attVid}},
				},
			},
		}
		merged, _ := buildMergedDispatchPayload(entries)
		txt, _ := merged["text"].(string)
		if !strings.Contains(txt, tc.wantFirst) || !strings.Contains(txt, tc.wantSec) {
			t.Fatalf("lang=%s merged text=%q, want %q and %q", tc.lang, txt, tc.wantFirst, tc.wantSec)
		}
	}
}

func TestManagedQueue_PausedByRevertGuardsDispatchAndPurgesOnDelete(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	queueCoordMu.Lock()
	queueCoordLoaded = false
	queueCoordMu.Unlock()

	const cid = "cid-revert-pause-guard"
	p := &Proxy{}

	// Without queued items, PauseManagedQueueForRevert must be a no-op (no stale disk bloat).
	if p.PauseManagedQueueForRevert(cid) {
		t.Fatal("expected PauseManagedQueueForRevert to return false when queue is empty")
	}

	// Enqueue one managed item and pause for revert.
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	managedQueues[cid] = []managedQueueEntry{{ID: "q-pause-1", Text: "follow-up"}}
	queueCoordMu.Unlock()

	if !p.PauseManagedQueueForRevert(cid) {
		t.Fatal("expected PauseManagedQueueForRevert to return true when queue is non-empty")
	}
	if sig := p.ManagedQueueSignature(cid); !strings.HasPrefix(sig, "P|") {
		t.Fatalf("expected paused signature prefix P|, got %q", sig)
	}

	// Clearing deleted cascade state must remove pausedByRevert too.
	ClearManagedQueueStateForCascade(cid)
	if sig := p.ManagedQueueSignature(cid); sig != "" {
		t.Fatalf("expected empty signature after ClearManagedQueueStateForCascade, got %q", sig)
	}
}

func TestDesktopMessageDeliveryStrategy_SyncReadWriteAndMendelFallback(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	resetDesktopDeliveryStrategyStateForTest()
	defer resetDesktopDeliveryStrategyStateForTest()
	queueCoordMu.Lock()
	queueCoordLoaded = false
	queueCoordMu.Unlock()

	p := &Proxy{}

	// 1. No config.json and Mendel flag unset -> fallback default is "queue".
	if got := p.GetMessageDeliveryStrategy(); got != MessageDeliveryStrategyQueue {
		t.Fatalf("default deliveryStrategy = %q, want %q", got, MessageDeliveryStrategyQueue)
	}

	// 2. Mendel flag enable-send-immediately-by-default=true controls unspecified config.
	setMendelSendImmediatelyByDefault(true)
	if got := p.GetMessageDeliveryStrategy(); got != MessageDeliveryStrategyImmediate {
		t.Fatalf("mendel-enabled deliveryStrategy = %q, want %q", got, MessageDeliveryStrategyImmediate)
	}

	// 3. Explicit Desktop config.json overrides Mendel flag.
	cfgPath := resolveLocalGeminiConfigPath()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"themeMode":"THEME_MODE_LIGHT","queuedMessageDeliveryStrategy":"MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE"}}`), 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	invalidateDesktopDeliveryStrategyCache()
	if got := p.GetMessageDeliveryStrategy(); got != MessageDeliveryStrategyQueue {
		t.Fatalf("explicit WHEN_IDLE config deliveryStrategy = %q, want %q", got, MessageDeliveryStrategyQueue)
	}

	// 4. PUT /gateway/queue-mode with deliveryStrategy="immediate" writes config.json while preserving unrelated keys.
	putReq := httptest.NewRequest(http.MethodPut, "/gateway/queue-mode", strings.NewReader(`{"deliveryStrategy":"immediate"}`))
	putRec := httptest.NewRecorder()
	p.HandleQueueMode(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT /gateway/queue-mode status=%d body=%s", putRec.Code, putRec.Body.String())
	}
	var putResp map[string]interface{}
	if err := json.Unmarshal(putRec.Body.Bytes(), &putResp); err != nil {
		t.Fatalf("unmarshal put response: %v", err)
	}
	if putResp["deliveryStrategy"] != MessageDeliveryStrategyImmediate {
		t.Fatalf("putResp deliveryStrategy = %v, want immediate", putResp["deliveryStrategy"])
	}
	rawCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read config.json: %v", err)
	}
	var cfgDoc map[string]interface{}
	if err := json.Unmarshal(rawCfg, &cfgDoc); err != nil {
		t.Fatalf("unmarshal config.json: %v", err)
	}
	us := cfgDoc["userSettings"].(map[string]interface{})
	if us["themeMode"] != "THEME_MODE_LIGHT" {
		t.Fatalf("unrelated userSettings overwritten: %+v", us)
	}
	if us["queuedMessageDeliveryStrategy"] != upstreamDeliveryStrategyNextInvocation {
		t.Fatalf("persisted queuedMessageDeliveryStrategy = %v, want %s", us["queuedMessageDeliveryStrategy"], upstreamDeliveryStrategyNextInvocation)
	}

	// 5. GET /gateway/queue-mode returns synced deliveryStrategy alongside managed queue fields.
	getReq := httptest.NewRequest(http.MethodGet, "/gateway/queue-mode?cascadeId=cid-sync-1", nil)
	getRec := httptest.NewRecorder()
	p.HandleQueueMode(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/queue-mode status=%d", getRec.Code)
	}
	var getResp map[string]interface{}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("unmarshal get response: %v", err)
	}
	if getResp["deliveryStrategy"] != MessageDeliveryStrategyImmediate {
		t.Fatalf("getResp deliveryStrategy = %v, want immediate", getResp["deliveryStrategy"])
	}

	// 6. StreamUpdatePayload.Fingerprint changes when DeliveryStrategy changes.
	fpQueue := (&StreamUpdatePayload{DeliveryStrategy: MessageDeliveryStrategyQueue}).Fingerprint()
	fpImm := (&StreamUpdatePayload{DeliveryStrategy: MessageDeliveryStrategyImmediate}).Fingerprint()
	if fpQueue == fpImm {
		t.Fatalf("expected Fingerprint to differ between queue and immediate, got identical %q", fpQueue)
	}

	// 7. Invalid deliveryStrategy returns 400.
	badReq := httptest.NewRequest(http.MethodPut, "/gateway/queue-mode", strings.NewReader(`{"deliveryStrategy":"bogus"}`))
	badRec := httptest.NewRecorder()
	p.HandleQueueMode(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid deliveryStrategy status=%d, want 400", badRec.Code)
	}
}

func TestDesktopMessageDeliveryStrategy_CallsUpstreamJetboxWriteState(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	resetDesktopDeliveryStrategyStateForTest()
	defer resetDesktopDeliveryStrategyStateForTest()

	var capturedEnum string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/JetboxWriteState") {
			var body struct {
				UserConfig struct {
					UserSettings struct {
						QueuedMessageDeliveryStrategy string `json:"queuedMessageDeliveryStrategy"`
					} `json:"userSettings"`
				} `json:"userConfig"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			capturedEnum = body.UserConfig.UserSettings.QueuedMessageDeliveryStrategy
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	p := &Proxy{
		activePort:  port,
		activeToken: "tok",
		shortClient: srv.Client(),
	}

	got, err := p.SetMessageDeliveryStrategy(context.Background(), "immediate")
	if err != nil {
		t.Fatalf("SetMessageDeliveryStrategy: %v", err)
	}
	if got != MessageDeliveryStrategyImmediate {
		t.Fatalf("got=%q, want immediate", got)
	}
	if capturedEnum != upstreamDeliveryStrategyNextInvocation {
		t.Fatalf("JetboxWriteState enum = %q, want %q", capturedEnum, upstreamDeliveryStrategyNextInvocation)
	}
}

func TestAppendPendingImmediateUserMessages_DeduplicatesAndSplitsQueue(t *testing.T) {
	p := &Proxy{}
	const cid = "cid-pending-imm-test"
	defer ClearPendingMessagesCache(cid)

	// StreamAgentStateUpdates contains both a WHEN_IDLE queued item and a NEXT_INVOCATION immediate item.
	state := &upstreamAgentStateUpdate{}
	state.Update.PendingAgentMessages = []upstreamAgentMessage{
		{
			ID:               "msg-q-1",
			Content:          "queued later",
			DeliveryStrategy: "MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE",
			Timestamp:        "2026-12-12T10:00:05Z",
		},
		{
			ID:               "msg-imm-1",
			Content:          "send right after tool",
			DeliveryStrategy: "MESSAGE_DELIVERY_STRATEGY_NEXT_INVOCATION",
			Timestamp:        "2026-12-12T10:00:06Z",
		},
	}
	queued, imm := parseAgentStatePendingMessages(state)
	if len(queued) != 1 || queued[0].ID != "msg-q-1" {
		t.Fatalf("unexpected queued items: %+v", queued)
	}
	if len(imm) != 1 || imm[0].ID != "msg-imm-1" {
		t.Fatalf("unexpected immediate items: %+v", imm)
	}
	setLivePendingMessagesCacheWithImmediate(cid, queued, imm)

	baseMsgs := []CascadeMessageItem{
		{ID: "step-0", Type: "user", Role: "user", Text: "initial prompt", Timestamp: "2026-12-12T10:00:00Z"},
		{ID: "step-1", Type: "tools", Role: "assistant", Text: "running tool"},
	}
	merged := p.AppendPendingImmediateUserMessages(cid, nil, nil, baseMsgs)
	if len(merged) != 3 {
		t.Fatalf("expected 3 messages with pending immediate appended, got %d: %+v", len(merged), merged)
	}
	if merged[2].ID != "pending-imm-msg-imm-1" || merged[2].Text != "send right after tool" {
		t.Fatalf("unexpected appended immediate message: %+v", merged[2])
	}

	// Once absorbed into trajectory messages (later timestamp / matching text), it must not duplicate.
	absorbed := append(append([]CascadeMessageItem(nil), baseMsgs...), CascadeMessageItem{
		ID:        "step-2",
		Type:      "user",
		Role:      "user",
		Text:      "send right after tool",
		Timestamp: "2026-12-12T10:00:07Z",
	})
	deduped := p.AppendPendingImmediateUserMessages(cid, nil, nil, absorbed)
	if len(deduped) != len(absorbed) {
		t.Fatalf("expected absorbed message not to duplicate, got %d messages", len(deduped))
	}
}
