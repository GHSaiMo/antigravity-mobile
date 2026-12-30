package proxy

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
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
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/testutil"
)

func makeValidTestPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	if _, err := rand.Read(img.Pix); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestScheduledPrompts_PayloadHardeningAndInlineMediaSpill(t *testing.T) {
	var startCalls atomic.Int32
	var sendPayload map[string]interface{}
	var mu sync.Mutex

	p, _ := newScheduledTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			startCalls.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"cascadeId":"bbbbbbbb-1111-2222-3333-444444444401"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			sendPayload = body
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	})

	cid := "22222222-3333-4444-5555-666666666601"
	deliverAt := time.Now().Add(2 * time.Hour).UnixMilli()

	// 1. Oversized HTTP body (>25 MiB) returns 413 instead of silent truncation.
	oversized := bytes.Repeat([]byte("a"), maxScheduledPromptBodyBytes+64)
	recBigBody := httptest.NewRecorder()
	p.HandleScheduledPrompts(recBigBody, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(oversized)))
	if recBigBody.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status=%d, want 413", recBigBody.Code)
	}
	if recBigBody.Header().Get(HeaderMgyError) != ErrCodePayloadTooLarge {
		t.Fatalf("oversized body X-Mgy-Error=%q, want %q", recBigBody.Header().Get(HeaderMgyError), ErrCodePayloadTooLarge)
	}

	// 2. Inline PNG + unknown keys + legacy images[] -> spilled to Inbox, unknown/legacy stripped, zero base64 in JSON/wire.
	pngBytes := makeValidTestPNG(t, 16, 16)
	pngB64 := base64.StdEncoding.EncodeToString(pngBytes)
	reqBody, _ := json.Marshal(map[string]interface{}{
		"cascadeId":   cid,
		"deliverAtMs": deliverAt,
		"text":        "Inspect this screenshot",
		"media": []map[string]interface{}{
			{"inlineData": pngB64, "mimeType": "image/png"},
		},
		"images": []map[string]interface{}{
			{"base64Data": pngB64, "mimeType": "image/png"},
		},
		"arbitraryEvilKey": strings.Repeat("Z", 1024),
	})
	recCreate := httptest.NewRecorder()
	p.HandleScheduledPrompts(recCreate, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(reqBody)))
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("create with inline PNG failed: status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		OK   bool                `json:"ok"`
		Item ScheduledPromptItem `json:"item"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil || !created.OK {
		t.Fatalf("unexpected create response: %s", recCreate.Body.String())
	}
	if len(created.Item.Media) != 0 {
		t.Fatalf("expected inline base64 NOT duplicated in wire Item.Media, got len=%d", len(created.Item.Media))
	}
	if len(created.Item.ImageURLs) != 1 || !strings.HasPrefix(created.Item.ImageURLs[0], "/api/v1/attachments/") {
		t.Fatalf("expected spilled Inbox URL in Item.ImageURLs, got %+v", created.Item.ImageURLs)
	}
	spilledID := strings.TrimPrefix(created.Item.ImageURLs[0], "/api/v1/attachments/")
	if prot := ActiveScheduledAttachmentIDs(); len(prot) == 0 {
		t.Fatalf("expected spilled attachment %s protected by ActiveScheduledAttachmentIDs", spilledID)
	} else if _, ok := prot[spilledID]; !ok {
		t.Fatalf("spilled attachment %s missing from ActiveScheduledAttachmentIDs: %+v", spilledID, prot)
	}

	// Verify persisted scheduled_prompts.json contains neither base64 nor unknown/legacy keys.
	diskBytes, err := os.ReadFile(scheduledPromptsFilePath(config.GetDataDir()))
	if err != nil {
		t.Fatalf("read scheduled_prompts.json: %v", err)
	}
	diskStr := string(diskBytes)
	if strings.Contains(diskStr, pngB64) {
		t.Fatal("scheduled_prompts.json must not store raw inlineData base64 after Inbox spill")
	}
	if strings.Contains(diskStr, "arbitraryEvilKey") || strings.Contains(diskStr, `"images"`) {
		t.Fatalf("scheduled_prompts.json retained disallowed keys: %s", diskStr)
	}

	// Verify Send Now re-hydrates the spilled Inbox image and dispatches upstream cleanly.
	recSend := httptest.NewRecorder()
	p.HandleScheduledPrompts(recSend, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts/"+created.Item.ID+"/send-now", nil))
	if recSend.Code != http.StatusOK {
		t.Fatalf("send-now failed: status=%d body=%s", recSend.Code, recSend.Body.String())
	}
	mu.Lock()
	gotMedia, _ := sendPayload["media"].([]interface{})
	mu.Unlock()
	if len(gotMedia) == 0 {
		t.Fatalf("expected hydrated media on upstream SendUserCascadeMessage, got %#v", sendPayload)
	}

	// 3. Per-entry size >512 KiB rejected with 413 BEFORE StartCascade on createNew=true.
	hugeText := strings.Repeat("x", maxScheduledPromptEntryBytes+1024)
	hugeNewReq, _ := json.Marshal(map[string]interface{}{
		"createNew":   true,
		"projectId":   "outside-of-project",
		"deliverAtMs": deliverAt,
		"text":        hugeText,
	})
	recHuge := httptest.NewRecorder()
	p.HandleScheduledPrompts(recHuge, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(hugeNewReq)))
	if recHuge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized entry status=%d body=%s, want 413", recHuge.Code, recHuge.Body.String())
	}
	if startCalls.Load() != 0 {
		t.Fatalf("StartCascade must not run for rejected oversized entry, got %d calls", startCalls.Load())
	}

	// 4. Oversized PUT update (>512 KiB entry) also rejected with 413.
	smallReq, _ := json.Marshal(map[string]interface{}{
		"cascadeId":   cid,
		"deliverAtMs": deliverAt,
		"text":        "Small prompt",
	})
	recSmall := httptest.NewRecorder()
	p.HandleScheduledPrompts(recSmall, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(smallReq)))
	if recSmall.Code != http.StatusCreated {
		t.Fatalf("create small prompt failed: %d", recSmall.Code)
	}
	var smallResp struct {
		Item ScheduledPromptItem `json:"item"`
	}
	_ = json.Unmarshal(recSmall.Body.Bytes(), &smallResp)

	updHugeRaw, _ := json.Marshal(map[string]interface{}{"text": hugeText})
	recUpdHuge := httptest.NewRecorder()
	p.HandleScheduledPrompts(recUpdHuge, httptest.NewRequest(http.MethodPut, "/gateway/scheduled-prompts/"+smallResp.Item.ID, bytes.NewReader(updHugeRaw)))
	if recUpdHuge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized update status=%d body=%s, want 413", recUpdHuge.Code, recUpdHuge.Body.String())
	}
}

func TestManagedQueue_LargeInlineMediaSpilledToInboxAndProtected(t *testing.T) {
	testutil.TempHome(t)
	resetQueueCoordForTest(t)
	p := &Proxy{queueStopCh: make(chan struct{})}
	t.Cleanup(p.stopManagedQueueWatcher)

	// Build a valid PNG whose base64 encoding exceeds maxManagedQueueInlineMediaB64Bytes (32 KiB).
	pngBytes := makeValidTestPNG(t, 160, 160)
	pngB64 := base64.StdEncoding.EncodeToString(pngBytes)
	if len(pngB64) <= maxManagedQueueInlineMediaB64Bytes {
		t.Fatalf("test PNG base64 too small (%d <= %d)", len(pngB64), maxManagedQueueInlineMediaB64Bytes)
	}

	cid := "cid-queue-spill-1"
	item := p.EnqueueManagedQueueItem(cid, "cmid-spill-1", "MODEL_A", map[string]interface{}{
		"cascadeId": cid,
		"items":     []interface{}{map[string]interface{}{"text": "Review large screenshot"}},
		"media":     []interface{}{map[string]interface{}{"inlineData": pngB64, "mimeType": "image/png"}},
		"images":    []interface{}{map[string]interface{}{"base64Data": pngB64, "mimeType": "image/png"}},
	})

	if len(item.Media) != 0 {
		t.Fatalf("expected large inline base64 stripped from QueuedMessageItem.Media, got len=%d", len(item.Media))
	}
	if len(item.ImageURLs) != 1 || !strings.HasPrefix(item.ImageURLs[0], "/api/v1/attachments/") {
		t.Fatalf("expected spilled Inbox URL in QueuedMessageItem.ImageURLs, got %+v", item.ImageURLs)
	}
	attID := strings.TrimPrefix(item.ImageURLs[0], "/api/v1/attachments/")
	prot := ActiveManagedQueueAttachmentIDs()
	if _, ok := prot[attID]; !ok {
		t.Fatalf("expected spilled attachment %s protected by ActiveManagedQueueAttachmentIDs, got %+v", attID, prot)
	}

	// Verify persisted managed_queue.json does not contain the multi-KB base64 payload or legacy images[].
	diskBytes, err := os.ReadFile(filepath.Join(config.GetDataDir(), "managed_queue.json"))
	if err != nil {
		t.Fatalf("read managed_queue.json: %v", err)
	}
	diskStr := string(diskBytes)
	if strings.Contains(diskStr, pngB64) || strings.Contains(diskStr, `"images"`) {
		t.Fatal("managed_queue.json must not retain spilled inlineData base64 or legacy images[]")
	}
}

func TestDualUpstream_GuestShareCallbacksAndShutdownRestore(t *testing.T) {
	testutil.TempHome(t)
	resetQueueCoordForTest(t)

	var desktopRestoredMu, cliRestoredMu sync.Mutex
	var desktopRestored, cliRestored []string

	newMockUpstream := func(isCLI bool, restoredMu *sync.Mutex, restored *[]string) (*Proxy, *httptest.Server) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
				var body struct {
					CascadeIDs []string `json:"cascadeIds"`
				}
				_ = json.NewDecoder(r.Body).Decode(&body)
				restoredMu.Lock()
				*restored = append(*restored, body.CascadeIDs...)
				restoredMu.Unlock()
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}))
		t.Cleanup(srv.Close)
		u, _ := url.Parse(srv.URL)
		port, _ := strconv.Atoi(u.Port())
		p := &Proxy{
			activePort:   port,
			activeScheme: "http",
			activeToken:  "csrf-tok",
			activeIsCLI:  isCLI,
			shortClient:  srv.Client(),
			mediumClient: srv.Client(),
			longClient:   srv.Client(),
			streamClient: srv.Client(),
			queueStopCh:  make(chan struct{}),
			schedStopCh:  make(chan struct{}),
		}
		t.Cleanup(func() {
			p.stopManagedQueueWatcher()
			p.stopScheduledPromptWatcher()
		})
		return p, srv
	}

	desktopProxy, _ := newMockUpstream(false, &desktopRestoredMu, &desktopRestored)
	cliProxy, _ := newMockUpstream(true, &cliRestoredMu, &cliRestored)
	desktopProxy.AddSiblingProxy(cliProxy)
	cliProxy.AddSiblingProxy(desktopProxy)

	st := auth.NewGuestShareStore()
	t.Cleanup(st.Close)

	var desktopDiscCalls, cliDiscCalls atomic.Int32
	// Register Desktop first, then CLI (matching cmd/gateway/router.go dual-mode boot order).
	desktopProxy.SetGuestShareHostConfig(GuestShareHostConfig{
		Store:          st,
		DisconnectE2EE: func(string) { desktopDiscCalls.Add(1) },
	})
	cliProxy.SetGuestShareHostConfig(GuestShareHostConfig{
		Store:          st,
		DisconnectE2EE: func(string) { cliDiscCalls.Add(1) },
	})

	// 1. Create a Desktop share and revoke it: Desktop's callbacks MUST survive CLI registration.
	desktopCID := "dddddddd-1111-2222-3333-444444444401"
	shDesktop, _, _, _, err := st.Create(auth.CreateGuestShareParams{
		CascadeID:                desktopCID,
		FromStepIndex:            0,
		TTL:                      30 * time.Minute,
		OriginalPermissionPreset: "auto",
		OwnerUpstream:            desktopProxy.guestShareOwnerKey(),
	})
	if err != nil {
		t.Fatalf("create desktop share: %v", err)
	}
	desktopProxy.EnqueueManagedQueueItem(desktopCID, guestQueueClientMsgPrefix+shDesktop.ShareID+":m1", "", map[string]interface{}{
		"items": []interface{}{map[string]interface{}{"text": "guest queued msg"}},
	})

	if _, ok := st.Revoke(shDesktop.ShareID); !ok {
		t.Fatal("Revoke desktop share returned false")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		desktopRestoredMu.Lock()
		n := len(desktopRestored)
		desktopRestoredMu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if desktopDiscCalls.Load() == 0 {
		t.Fatal("desktop guest share disconnect callback was overwritten by CLI proxy registration")
	}
	if got := desktopProxy.GetManagedQueuedMessages(desktopCID); len(got) != 0 {
		t.Fatalf("expected desktop guest managed queue cleared on revoke, got %d items", len(got))
	}
	desktopRestoredMu.Lock()
	gotDesktopRevoke := append([]string(nil), desktopRestored...)
	desktopRestored = nil
	desktopRestoredMu.Unlock()
	if len(gotDesktopRevoke) != 1 || gotDesktopRevoke[0] != desktopCID {
		t.Fatalf("expected Desktop permission restore for %s, got %+v", desktopCID, gotDesktopRevoke)
	}
	cliRestoredMu.Lock()
	gotCLISpurious := append([]string(nil), cliRestored...)
	cliRestoredMu.Unlock()
	if len(gotCLISpurious) != 0 {
		t.Fatalf("CLI proxy should not receive spurious permission restore RPC for Desktop cascade, got %+v", gotCLISpurious)
	}

	// 2. Shutdown restoration restores BOTH Desktop and CLI active shares on their owning upstreams.
	cliCID := "cccccccc-1111-2222-3333-444444444402"
	_, _, _, _, err = st.Create(auth.CreateGuestShareParams{
		CascadeID:                desktopCID,
		FromStepIndex:            0,
		TTL:                      30 * time.Minute,
		OriginalPermissionPreset: "auto",
		OwnerUpstream:            desktopProxy.guestShareOwnerKey(),
	})
	if err != nil {
		t.Fatalf("create desktop share 2: %v", err)
	}
	_, _, _, _, err = st.Create(auth.CreateGuestShareParams{
		CascadeID:                cliCID,
		FromStepIndex:            0,
		TTL:                      30 * time.Minute,
		OriginalPermissionPreset: "turbo",
		OwnerUpstream:            cliProxy.guestShareOwnerKey(),
	})
	if err != nil {
		t.Fatalf("create cli share: %v", err)
	}

	desktopProxy.RestoreGuestSharesOnShutdown()

	desktopRestoredMu.Lock()
	gotDesktopShutdown := append([]string(nil), desktopRestored...)
	desktopRestoredMu.Unlock()
	cliRestoredMu.Lock()
	gotCLIShutdown := append([]string(nil), cliRestored...)
	cliRestoredMu.Unlock()
	if len(gotDesktopShutdown) != 1 || gotDesktopShutdown[0] != desktopCID {
		t.Fatalf("shutdown Desktop restore = %+v, want [%s]", gotDesktopShutdown, desktopCID)
	}
	if len(gotCLIShutdown) != 1 || gotCLIShutdown[0] != cliCID {
		t.Fatalf("shutdown CLI restore = %+v, want [%s]", gotCLIShutdown, cliCID)
	}
}
