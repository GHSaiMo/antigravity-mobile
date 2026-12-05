package proxy

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"

	"github.com/gorilla/websocket"
)

func setupIsolatedDraftEnv(t *testing.T) (*Proxy, string) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsInFlightSends = make(map[cloudDraftClaimKey]cloudDraftSendClaim)
	draftsMu.Unlock()

	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	return p, tmp
}

func doDraftPut(t *testing.T, p *Proxy, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/gateway/drafts", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	p.HandleDrafts(rec, req)
	return rec
}

func TestRoamingDrafts_LifecycleAndPersistence(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// Save conv draft
	rec := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-1",
		"baseRev":     0,
		"deviceId":    "mac-1",
		"deviceLabel": "Mac Chrome",
		"text":        "hello world",
		"attachments": []map[string]any{
			{"attachmentId": "0123456789abcdef", "kind": "image", "filename": "a.png", "mimeType": "image/png", "sha256": "aaaa"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var putResp struct {
		Status    string        `json:"status"`
		GlobalRev uint64        `json:"globalRev"`
		Draft     *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &putResp); err != nil {
		t.Fatal(err)
	}
	if putResp.Status != "ok" || putResp.Draft == nil || putResp.Draft.Rev != 1 {
		t.Fatalf("unexpected putResp: %+v", putResp)
	}

	// Idempotent repeat write must not bump rev
	rec2 := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-1",
		"baseRev":  1,
		"deviceId": "mac-1",
		"text":     "hello world",
		"attachments": []map[string]any{
			{"attachmentId": "0123456789abcdef", "kind": "image", "filename": "a.png", "mimeType": "image/png", "sha256": "aaaa"},
		},
	})
	var putResp2 struct {
		Draft *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &putResp2)
	if putResp2.Draft.Rev != 1 {
		t.Fatalf("expected idempotent rev=1, got %d", putResp2.Draft.Rev)
	}

	// Reload from disk snapshot
	draftsMu.Lock()
	draftsLoaded = false
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	getReq := httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey=conv:cid-1", nil)
	getRec := httptest.NewRecorder()
	p.HandleDrafts(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d", getRec.Code)
	}
	var getResp struct {
		GlobalRev uint64        `json:"globalRev"`
		Draft     *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
		t.Fatal(err)
	}
	if getResp.Draft == nil || getResp.Draft.Text != "hello world" || len(getResp.Draft.Attachments) != 1 {
		t.Fatalf("reloaded draft mismatch: %+v", getResp.Draft)
	}
}

func TestRoamingDrafts_ORSetAttachmentsAndSmartMergeAnd409Conflict(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// Device A saves rev=1 with text "hello" + image A
	recA1 := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-merge",
		"baseRev":     0,
		"deviceId":    "ios-a",
		"deviceLabel": "XiaoBai iPhone",
		"text":        "hello",
		"attachments": []map[string]any{
			{"attachmentId": "1111111111111111", "kind": "image", "filename": "phone.png", "sha256": "sha-phone"},
		},
	})
	if recA1.Code != http.StatusOK {
		t.Fatalf("A1 failed: %d", recA1.Code)
	}

	// Device B (stale baseRev=0) extends prefix "hello world" and adds image B -> auto-merge with OR-Set union!
	recB1 := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-merge",
		"baseRev":     0,
		"deviceId":    "mac-b",
		"deviceLabel": "Mac Chrome",
		"text":        "hello world",
		"attachments": []map[string]any{
			{"attachmentId": "2222222222222222", "kind": "image", "filename": "mac.png", "sha256": "sha-mac"},
		},
	})
	if recB1.Code != http.StatusOK {
		t.Fatalf("B1 prefix auto-merge status=%d body=%s", recB1.Code, recB1.Body.String())
	}
	var b1Resp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(recB1.Body.Bytes(), &b1Resp)
	if b1Resp.Status != "merged" || b1Resp.Draft.Text != "hello world" || len(b1Resp.Draft.Attachments) != 2 {
		t.Fatalf("expected merged text + 2 unioned attachments, got %+v", b1Resp)
	}

	// Device A (stale baseRev=1) edits divergently ("goodbye") and adds image C -> must return 409 Conflict!
	recConflict := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-merge",
		"baseRev":     1,
		"deviceId":    "ios-a",
		"deviceLabel": "XiaoBai iPhone",
		"text":        "goodbye",
		"attachments": []map[string]any{
			{"attachmentId": "3333333333333333", "kind": "image", "filename": "c.png", "sha256": "sha-c"},
		},
	})
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict, got %d body=%s", recConflict.Code, recConflict.Body.String())
	}
	var conflictResp struct {
		Status            string            `json:"status"`
		ServerDraft       *RoamingDraft     `json:"serverDraft"`
		MergedAttachments []DraftAttachment `json:"mergedAttachments"`
	}
	_ = json.Unmarshal(recConflict.Body.Bytes(), &conflictResp)
	if conflictResp.Status != "conflict" || conflictResp.ServerDraft == nil || conflictResp.ServerDraft.Text != "hello world" {
		t.Fatalf("unexpected conflict response: %+v", conflictResp)
	}
	if len(conflictResp.MergedAttachments) != 3 {
		t.Fatalf("expected 3 mergedAttachments (union of both devices), got %d", len(conflictResp.MergedAttachments))
	}

	// Device A resolves via force: true (e.g. user clicked "合并两版")
	recForce := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-merge",
		"baseRev":     conflictResp.ServerDraft.Rev,
		"deviceId":    "ios-a",
		"deviceLabel": "XiaoBai iPhone",
		"text":        "hello world\n---\ngoodbye",
		"attachments": conflictResp.MergedAttachments,
		"force":       true,
	})
	if recForce.Code != http.StatusOK {
		t.Fatalf("force resolve failed: %d", recForce.Code)
	}
}

func TestRoamingDrafts_SentTombstonePreventsGhostResurrection(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// Device A writes rev=1
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-sent",
		"baseRev":  0,
		"deviceId": "ios-a",
		"text":     "please fix bug",
	})

	// Gateway marks sent (e.g. Device B sent the message) -> rev=2, deleted=true, deletedReason="sent"
	p.MarkDraftSent("cid-sent", "session:sess-1")

	// Offline Device A reconnects and tries to flush pre-send draft with stale baseRev=1
	recStale := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-sent",
		"baseRev":  1,
		"deviceId": "ios-a",
		"text":     "please fix bug (offline typo fix)",
	})
	if recStale.Code != http.StatusOK {
		t.Fatalf("stale sent flush code=%d", recStale.Code)
	}
	var staleResp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(recStale.Body.Bytes(), &staleResp)
	if staleResp.Status != "superseded_by_sent" || staleResp.Draft == nil || !staleResp.Draft.Deleted || staleResp.Draft.DeletedReason != "sent" {
		t.Fatalf("expected superseded_by_sent tombstone, got %+v", staleResp)
	}

	// After adopting rev=2, typing a brand new draft with baseRev=2 succeeds cleanly
	recFresh := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-sent",
		"baseRev":  staleResp.Draft.Rev,
		"deviceId": "ios-a",
		"text":     "next follow-up question",
	})
	if recFresh.Code != http.StatusOK {
		t.Fatalf("fresh post-send draft code=%d", recFresh.Code)
	}
	var freshResp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(recFresh.Body.Bytes(), &freshResp)
	if freshResp.Status != "ok" || freshResp.Draft.Deleted || freshResp.Draft.Text != "next follow-up question" {
		t.Fatalf("unexpected fresh draft: %+v", freshResp)
	}
}

func TestRoamingDrafts_JanitorProtectionAndAttachmentReadAndWSEvent(t *testing.T) {
	p, tmp := setupIsolatedDraftEnv(t)

	// Upload a test text attachment via POST /api/v1/attachments
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", strings.NewReader("draft attachment body"))
	upReq.Header.Set("X-File-Name", "notes.txt")
	upRec := httptest.NewRecorder()
	p.HandleAttachmentUpload(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("upload failed: %d %s", upRec.Code, upRec.Body.String())
	}
	var att Attachment
	if err := json.Unmarshal(upRec.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}

	// Also upload an unreferenced attachment
	upReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", strings.NewReader("orphan attachment body"))
	upReq2.Header.Set("X-File-Name", "orphan.txt")
	upRec2 := httptest.NewRecorder()
	p.HandleAttachmentUpload(upRec2, upReq2)
	var attOrphan Attachment
	_ = json.Unmarshal(upRec2.Body.Bytes(), &attOrphan)

	// Reference att in an active draft
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "session:draft-1",
		"baseRev":  0,
		"deviceId": "mac-1",
		"text":     "see file",
		"attachments": []map[string]any{
			{"attachmentId": att.ID, "kind": att.Kind, "filename": att.Name},
		},
	})

	// GET /api/v1/attachments/{id} returns bytes
	rdReq := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+att.ID, nil)
	rdRec := httptest.NewRecorder()
	p.HandleAttachmentRead(rdRec, rdReq)
	if rdRec.Code != http.StatusOK || rdRec.Body.String() != "draft attachment body" {
		t.Fatalf("attachment read failed: %d %q", rdRec.Code, rdRec.Body.String())
	}

	// Age both files past TTL and run CleanupInbox: referenced draft file MUST survive, orphan MUST be deleted!
	oldTime := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(att.Path, oldTime, oldTime)
	_ = os.Chtimes(attOrphan.Path, oldTime, oldTime)

	inbox := filepath.Join(tmp, "Inbox")
	removed := CleanupInbox(inbox, 24*time.Hour)
	if removed != 1 {
		t.Fatalf("expected 1 orphan removed, got %d", removed)
	}
	if _, err := os.Stat(att.Path); err != nil {
		t.Fatalf("protected draft attachment was wrongly removed: %v", err)
	}
	if _, err := os.Stat(attOrphan.Path); !os.IsNotExist(err) {
		t.Fatalf("orphan attachment should have been removed")
	}

	// Verify /gateway/events WebSocket receives drafts_changed frame in real time
	gw := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	defer gw.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	frames := make(chan eventsFrame, 8)
	go func() {
		defer close(frames)
		for {
			var f eventsFrame
			if err := conn.ReadJSON(&f); err != nil {
				return
			}
			frames <- f
		}
	}()

	// Drain hello
	select {
	case f := <-frames:
		if f.Type != "hello" {
			t.Fatalf("first frame = %q, want hello", f.Type)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for hello")
	}

	// Mutate draft -> expect drafts_changed frame
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey":    "new:home",
		"baseRev":     0,
		"deviceId":    "mac-ws",
		"deviceLabel": "Mac Safari",
		"text":        "live push test",
	})

	deadline := time.After(2 * time.Second)
	for {
		select {
		case f := <-frames:
			if f.Type == "drafts_changed" {
				if f.Draft == nil || f.Draft.ScopeKey != "new:home" || f.Draft.Rev != 1 {
					t.Fatalf("unexpected draft event: %+v", f.Draft)
				}
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for drafts_changed WS frame")
		}
	}
}

func TestHandleAttachmentRead_XSSDefensesAndDownloadLimits(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	uploadBytes := func(name string, data []byte) Attachment {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader(data))
		req.Header.Set("X-File-Name", name)
		rec := httptest.NewRecorder()
		p.HandleAttachmentUpload(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("upload %s failed: %d %s", name, rec.Code, rec.Body.String())
		}
		var att Attachment
		if err := json.Unmarshal(rec.Body.Bytes(), &att); err != nil {
			t.Fatal(err)
		}
		return att
	}

	svgAtt := uploadBytes("xss.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	htmlAtt := uploadBytes("evil.html", []byte(`<!doctype html><script>alert(document.cookie)</script>`))

	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	pngAtt := uploadBytes("safe.png", pngBuf.Bytes())

	// 1. SVG & HTML must force Content-Disposition: attachment + sandbox CSP + nosniff
	for _, tc := range []struct {
		name string
		att  Attachment
	}{
		{"svg", svgAtt},
		{"html", htmlAtt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+tc.att.ID, nil)
			rec := httptest.NewRecorder()
			p.HandleAttachmentRead(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d, want 200", rec.Code)
			}
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options=%q, want nosniff", got)
			}
			if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") {
				t.Errorf("Content-Disposition=%q, want attachment;", cd)
			}
			csp := rec.Header().Get("Content-Security-Policy")
			if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "sandbox") {
				t.Errorf("CSP=%q, want default-src 'none' + sandbox", csp)
			}
		})
	}

	// 2. Safe raster PNG is served inline with strict no-script sandbox CSP + nosniff
	pngReq := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+pngAtt.ID, nil)
	pngRec := httptest.NewRecorder()
	p.HandleAttachmentRead(pngRec, pngReq)
	if pngRec.Code != http.StatusOK {
		t.Fatalf("png status=%d", pngRec.Code)
	}
	if pngRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("png missing nosniff")
	}
	if !strings.HasPrefix(pngRec.Header().Get("Content-Disposition"), "inline;") {
		t.Errorf("png Content-Disposition=%q, want inline;", pngRec.Header().Get("Content-Disposition"))
	}
	if csp := pngRec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'none'") || !strings.Contains(csp, "sandbox") {
		t.Errorf("png CSP=%q, want script-src 'none' + sandbox", csp)
	}

	// 3. Relay raw download limit (> 64 MiB) is rejected with 413 before streaming
	bigAtt := uploadBytes("huge.bin", []byte("placeholder"))
	if err := os.Truncate(bigAtt.Path, 70<<20); err != nil {
		t.Fatal(err)
	}
	relayReq := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+bigAtt.ID, nil)
	relayReq = relayReq.WithContext(e2ee.WithRelayTransport(relayReq.Context()))
	relayRec := httptest.NewRecorder()
	p.HandleAttachmentRead(relayRec, relayReq)
	if relayRec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(relayRec.Body.String(), "relay_response_too_large") {
		t.Fatalf("expected 413 relay_response_too_large, got %d: %s", relayRec.Code, relayRec.Body.String())
	}
}

func TestRoamingDrafts_PreservesDesktopRichTextWhenNilFromPlainClient(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	const richPayload = `{"root":{"children":[{"type":"paragraph","children":[{"type":"text","text":"hello @main.go"}]}]}}`
	// 1. Desktop saves canonical text + Lexical richText sidecar
	rec1 := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-rich",
		"baseRev":     0,
		"deviceId":    "desktop-1",
		"deviceLabel": "Mac Desktop",
		"text":        "hello @main.go",
		"richText": map[string]any{
			"format":      "lexical-v1",
			"payloadJson": richPayload,
		},
	})
	if rec1.Code != http.StatusOK {
		t.Fatalf("desktop put status=%d: %s", rec1.Code, rec1.Body.String())
	}

	// 2. Mobile plain-text client adds an attachment with identical text and richText=nil
	rec2 := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-rich",
		"baseRev":     1,
		"deviceId":    "ios-1",
		"deviceLabel": "iPhone",
		"text":        "hello @main.go",
		"attachments": []map[string]any{
			{"attachmentId": "0123456789abcdef", "kind": "image", "filename": "shot.png", "sha256": "abc"},
		},
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("mobile put status=%d: %s", rec2.Code, rec2.Body.String())
	}
	var resp2 struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
		t.Fatal(err)
	}
	if resp2.Draft == nil || resp2.Draft.RichText == nil || resp2.Draft.RichText.PayloadJSON != richPayload {
		t.Fatalf("expected Desktop richText to be preserved, got %+v", resp2.Draft)
	}

	// 3. When mobile actually edits the canonical text, stale richText is cleared
	rec3 := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-rich",
		"baseRev":  resp2.Draft.Rev,
		"deviceId": "ios-1",
		"text":     "hello edited text",
	})
	var resp3 struct {
		Draft *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(rec3.Body.Bytes(), &resp3)
	if resp3.Draft == nil || resp3.Draft.RichText != nil {
		t.Fatalf("expected richText cleared after text change, got %+v", resp3.Draft)
	}
}

func TestExtractCascadeIDFromBinaryBody_64KBWindowAndNewHomeCleanup(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// UUID placed past byte 1024 (at byte 5000) must still be extracted within the 64 KB window
	const cid = "12345678-9abc-def0-1234-56789abcdef0"
	buf := bytes.Repeat([]byte("A"), 5000)
	buf = append(buf, []byte(cid)...)
	buf = append(buf, []byte(" please deploy the release now")...)
	if got := extractCascadeIDFromBinaryBody(buf); got != cid {
		t.Fatalf("extractCascadeIDFromBinaryBody(offset 5000) = %q, want %q", got, cid)
	}

	// Create matching new:home draft and an unrelated new:project draft
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "new:home",
		"baseRev":  0,
		"deviceId": "mac-1",
		"text":     "please deploy the release now",
	})
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "new:project:other-proj",
		"baseRev":  0,
		"deviceId": "mac-1",
		"text":     "completely unrelated draft",
	})

	p.MarkDraftSentFromPayload(cid, buf)

	draftsMu.Lock()
	home := cloneDraft(draftsStore["new:home"])
	other := cloneDraft(draftsStore["new:project:other-proj"])
	conv := cloneDraft(draftsStore["conv:"+cid])
	draftsMu.Unlock()

	if conv == nil || !conv.Deleted || conv.DeletedReason != "sent" {
		t.Fatalf("expected conv draft sent tombstone, got %+v", conv)
	}
	if home == nil || !home.Deleted || home.DeletedReason != "sent" {
		t.Fatalf("expected matching new:home draft tombstoned as sent, got %+v", home)
	}
	if other == nil || other.Deleted {
		t.Fatalf("unrelated new:project draft must NOT be cleared, got %+v", other)
	}
}

func TestRoamingDrafts_SameDeviceStaleClearRejectedAndHistoryPreserved(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	scope := "conv:stale-clear-guard-1"
	att := DraftAttachment{AttachmentID: "abcdef0123456789", Kind: "image", Filename: "pic.png", MimeType: "image/png", SizeBytes: 1234}

	// 1. Save rev=1 then rev=2 with 200+ chars and 1 image
	r1 := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 0, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
		"text": "initial text",
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("r1 status=%d", r1.Code)
	}
	longText := strings.Repeat("important prompt text ", 10)
	r2 := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
		"text": longText, "attachments": []DraftAttachment{att},
	})
	if r2.Code != http.StatusOK {
		t.Fatalf("r2 status=%d", r2.Code)
	}

	// 2. Stale empty clear from SAME deviceId (baseRev=1 < rev=2) MUST return 409 Conflict, NOT wipe!
	rStaleClear := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
		"text": "", "clear": true,
	})
	if rStaleClear.Code != http.StatusConflict {
		t.Fatalf("expected 409 for stale same-device clear, got %d: %s", rStaleClear.Code, rStaleClear.Body.String())
	}

	// 3. Stale simultaneous text+attachment drop from SAME deviceId (baseRev=1 < rev=2) MUST NOT silently wipe!
	rStaleDrop := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
		"text": "stale short", "attachments": []DraftAttachment{},
	})
	if rStaleDrop.Code != http.StatusConflict {
		t.Fatalf("expected 409 for stale same-device text+attachment drop, got %d: %s", rStaleDrop.Code, rStaleDrop.Body.String())
	}

	// 4. Legitimate clear (baseRev=2) succeeds AND preserves prior draft in drafts_history.jsonl
	rClear := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 2, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
		"text": "", "clear": true, "reason": "cleared",
	})
	if rClear.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid clear, got %d: %s", rClear.Code, rClear.Body.String())
	}
	histRaw, err := os.ReadFile(draftsHistoryFilePath())
	if err != nil {
		t.Fatalf("expected drafts_history.jsonl to be written, err=%v", err)
	}
	if !strings.Contains(string(histRaw), "important prompt text") || !strings.Contains(string(histRaw), "abcdef0123456789") {
		t.Fatalf("expected drafts_history.jsonl to contain cleared text & attachment, got: %s", string(histRaw))
	}
}

func TestClearSentDraftTombstoneForCascadeAfterRevert(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	cid := "cid-revert-tombstone-test"
	scope := "conv:" + cid

	// 1. Save an initial draft and then mark it as sent (creating the "sent" tombstone).
	r1 := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 0, "deviceId": "ios-1", "deviceLabel": "iPhone",
		"text": "hello world",
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("r1 status=%d body=%s", r1.Code, r1.Body.String())
	}
	p.MarkDraftSent(cid, "")

	// 2. Simulate cascade revert/undo clearing the "sent" tombstone.
	p.ClearSentDraftTombstoneForCascade(cid)

	// 3. Restored prompt pushed with stale baseRev=1 must succeed (not superseded_by_sent!).
	rRestore := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "ios-1", "deviceLabel": "iPhone",
		"text": "hello world",
	})
	if rRestore.Code != http.StatusOK {
		t.Fatalf("expected 200 after ClearSentDraftTombstoneForCascade, got %d: %s", rRestore.Code, rRestore.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rRestore.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["status"] == "superseded_by_sent" {
		t.Fatalf("expected restored prompt to be saved, got superseded_by_sent: %s", rRestore.Body.String())
	}
	draftMap, _ := resp["draft"].(map[string]any)
	if draftMap == nil || draftMap["text"] != "hello world" || draftMap["deleted"] == true {
		t.Fatalf("expected non-deleted restored draft text, got: %s", rRestore.Body.String())
	}
}

func TestCloudDraftDirectSend_HydratesTextImageFileAndMarksSent(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	inbox := filepath.Join(tmp, "Inbox")
	t.Setenv("MGY_INBOX_DIR", inbox)

	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsInFlightSends = make(map[cloudDraftClaimKey]cloudDraftSendClaim)
	draftsMu.Unlock()

	subDir := filepath.Join(inbox, "2026-12")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Seed a real 1x1 PNG image attachment + a real text document in Inbox.
	imgID := "a1b2c3d4e5f60718"
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, imgID+"-shot.png"), pngBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	docID := "1122334455667788"
	if err := os.WriteFile(filepath.Join(subDir, docID+"-spec.md"), []byte("# spec"), 0o600); err != nil {
		t.Fatal(err)
	}

	var captured map[string]interface{}
	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			_ = json.NewDecoder(r.Body).Decode(&captured)
		}
		_, _ = w.Write([]byte(`{}`))
	})

	cid := "cid-cloud-send-1"
	scope := "conv:" + cid
	putRec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scope,
		"baseRev":     0,
		"deviceId":    "ios-1",
		"deviceLabel": "iPhone",
		"text":        "请分析这张截图和文档",
		"attachments": []map[string]any{
			{"attachmentId": imgID, "kind": "image", "filename": "shot.png", "mimeType": "image/png"},
			{"attachmentId": docID, "kind": "file", "filename": "spec.md", "mimeType": "text/markdown"},
		},
	})
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT draft failed: %d %s", putRec.Code, putRec.Body.String())
	}
	var putJSON map[string]any
	if err := json.Unmarshal(putRec.Body.Bytes(), &putJSON); err != nil || putJSON["cloudDraftSend"] != true {
		t.Fatalf("expected cloudDraftSend=true in PUT response, got %s", putRec.Body.String())
	}

	// 1. Mismatched draftRev must return 409 draft_stale so client safely falls back.
	staleReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"`+cid+`","draftScopeKey":"`+scope+`","useCloudDraft":true,"draftRev":99}`))
	staleReq.Header.Set("Content-Type", "application/json")
	staleRec := httptest.NewRecorder()
	p.ServeHTTP(staleRec, staleReq)
	if staleRec.Code != http.StatusConflict || staleRec.Header().Get(HeaderMgyError) != ErrCodeDraftStale {
		t.Fatalf("expected 409 draft_stale, got %d hdr=%q body=%s", staleRec.Code, staleRec.Header().Get(HeaderMgyError), staleRec.Body.String())
	}

	// 2. Matching rev=1 sends lightweight body, hydrates text + image + attachment block, strips gateway fields, marks draft sent.
	sendReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"`+cid+`","draftScopeKey":"`+scope+`","useCloudDraft":true,"draftRev":1}`))
	sendReq.Header.Set("Content-Type", "application/json")
	sendReq.Header.Set("X-Client-Message-Id", "cmsg-cloud-1")
	sendRec := httptest.NewRecorder()
	p.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != http.StatusOK {
		t.Fatalf("cloud draft send failed: %d %s", sendRec.Code, sendRec.Body.String())
	}
	if captured == nil {
		t.Fatalf("expected upstream SendUserCascadeMessage to be called")
	}
	for _, forbidden := range []string{"useCloudDraft", "draftRev", "draftScopeKey", "mediaAttachmentIds", "attachments"} {
		if _, exists := captured[forbidden]; exists {
			t.Fatalf("upstream must not receive gateway field %q: %+v", forbidden, captured)
		}
	}
	items, _ := captured["items"].([]interface{})
	if len(items) == 0 {
		t.Fatalf("expected hydrated items[], got %+v", captured)
	}
	itemText, _ := items[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(itemText, "请分析这张截图和文档") || !strings.Contains(itemText, "spec.md") {
		t.Fatalf("expected hydrated draft text + attachment path, got %q", itemText)
	}
	mediaList, _ := captured["media"].([]interface{})
	if len(mediaList) == 0 {
		t.Fatalf("expected hydrated PNG media[], got %+v", captured)
	}

	// Draft must now be marked deleted/sent.
	draftsMu.Lock()
	after := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	if after == nil || !after.Deleted || after.DeletedReason != "sent" {
		t.Fatalf("expected cloud draft tombstoned as sent, got %+v", after)
	}
}

func TestHydrateCloudDraftForSend_InFlightLockAndSameDeviceTextOnlyOCC(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	cid := "cid-inflight-occ-1"
	scope := "conv:" + cid

	// Save rev=1 then rev=2 text-only draft from same device.
	if r := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 0, "deviceId": "dev-1", "deviceLabel": "Phone",
		"text": "hello",
	}); r.Code != http.StatusOK {
		t.Fatalf("r1 status=%d", r.Code)
	}
	if r := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "dev-1", "deviceLabel": "Phone",
		"text": "hello world extended prompt",
	}); r.Code != http.StatusOK {
		t.Fatalf("r2 status=%d", r.Code)
	}

	// 1. Stale same-device text-only non-prefix shorter PUT (baseRev=1 < rev=2) must return 409 instead of wiping.
	rStaleDiverged := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "dev-1", "deviceLabel": "Phone",
		"text": "old short",
	})
	if rStaleDiverged.Code != http.StatusConflict {
		t.Fatalf("expected 409 for stale same-device shorter diverged text-only PUT, got %d: %s", rStaleDiverged.Code, rStaleDiverged.Body.String())
	}

	// 2. Stale same-device text-only prefix-shorter PUT must keep the longer server text via OCC merge.
	rStalePrefix := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "dev-1", "deviceLabel": "Phone",
		"text": "hello",
	})
	if rStalePrefix.Code != http.StatusOK {
		t.Fatalf("expected prefix auto-merge 200, got %d: %s", rStalePrefix.Code, rStalePrefix.Body.String())
	}
	draftsMu.Lock()
	cur := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	if cur == nil || cur.Text != "hello world extended prompt" {
		t.Fatalf("expected longer server text preserved, got %+v", cur)
	}

	// 3. HydrateCloudDraftForSend in-flight lock blocks concurrent second send for same (scope, rev) until released.
	payload1 := map[string]interface{}{"cascadeId": cid, "useCloudDraft": true, "draftRev": cur.Rev}
	hydrated1, _, release1, err1 := HydrateCloudDraftForSend(payload1, cid, scope)
	if err1 != nil || !hydrated1 {
		t.Fatalf("first HydrateCloudDraftForSend failed: hydrated=%v err=%v", hydrated1, err1)
	}

	payload2 := map[string]interface{}{"cascadeId": cid, "useCloudDraft": true, "draftRev": cur.Rev}
	hydrated2, _, release2, err2 := HydrateCloudDraftForSend(payload2, cid, scope)
	defer release2()
	if err2 == nil || hydrated2 {
		t.Fatalf("expected concurrent second HydrateCloudDraftForSend to fail with conflict, got hydrated=%v err=%v", hydrated2, err2)
	}

	// Releasing first claim allows retry to succeed cleanly.
	release1()
	payload3 := map[string]interface{}{"cascadeId": cid, "useCloudDraft": true, "draftRev": cur.Rev}
	hydrated3, _, release3, err3 := HydrateCloudDraftForSend(payload3, cid, scope)
	defer release3()
	if err3 != nil || !hydrated3 {
		t.Fatalf("expected retry after release to succeed, got hydrated=%v err=%v", hydrated3, err3)
	}
}

func TestRoamingDrafts_NonDraftCommandDoesNotManufacturePhantomTombstone(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	cid := "cid-compact-no-phantom"
	scope := "conv:" + cid

	// 1. User previously drafted and cleared this conversation (rev=1 -> cleared rev=2).
	if r := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 0, "deviceId": "ios-1", "deviceLabel": "iPhone",
		"text": "earlier draft",
	}); r.Code != http.StatusOK {
		t.Fatalf("seed draft failed: %d %s", r.Code, r.Body.String())
	}
	if r := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "ios-1", "deviceLabel": "iPhone",
		"text": "", "clear": true, "reason": "cleared",
	}); r.Code != http.StatusOK {
		t.Fatalf("clear draft failed: %d %s", r.Code, r.Body.String())
	}

	// 2. Non-draft /compact command completes (structured JSON with empty text & attachments, no draftScopeKey).
	compactPayload := []byte(`{"cascadeId":"` + cid + `","items":[{"item":{"slashCommand":{"name":"compact"}}}]}`)
	p.MarkDraftSentFromPayload(cid, compactPayload)

	draftsMu.Lock()
	afterCompact := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	if afterCompact == nil || afterCompact.Rev != 2 || afterCompact.DeletedReason != "cleared" {
		t.Fatalf("expected cleared draft rev=2 untouched by /compact, got %+v", afterCompact)
	}

	// 3. User immediately types "sssssss" with baseRev=2 -> MUST save cleanly (never superseded_by_sent!).
	rType := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 2, "deviceId": "ios-1", "deviceLabel": "iPhone",
		"text": "sssssss",
	})
	if rType.Code != http.StatusOK {
		t.Fatalf("post-compact typing failed: %d %s", rType.Code, rType.Body.String())
	}
	var resp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(rType.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Status != "ok" || resp.Draft == nil || resp.Draft.Text != "sssssss" || resp.Draft.Deleted {
		t.Fatalf("expected saved draft 'sssssss', got status=%q draft=%+v", resp.Status, resp.Draft)
	}
}

func TestRoamingDrafts_DivergedPostSendDraftNotWipedByStaleBaseRev(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	cid := "cid-diverged-post-send"
	scope := "conv:" + cid

	// 1. Draft "please fix the login bug" saved at rev=1, then sent -> tombstone rev=2 with SentTextPreview.
	if r := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 0, "deviceId": "ios-1", "deviceLabel": "iPhone",
		"text": "please fix the login bug",
	}); r.Code != http.StatusOK {
		t.Fatalf("seed draft failed: %d %s", r.Code, r.Body.String())
	}
	sentPayload := []byte(`{"cascadeId":"` + cid + `","items":[{"text":"please fix the login bug"}]}`)
	p.MarkDraftSentFromPayload(cid, sentPayload, scope)

	// 2. Stale offline ghost resurrection of the same sent prompt (baseRev=1) MUST still return superseded_by_sent.
	rGhost := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "mac-offline", "deviceLabel": "Mac",
		"text": "please fix the login bug (offline typo)",
	})
	var ghostResp struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(rGhost.Body.Bytes(), &ghostResp)
	if ghostResp.Status != "superseded_by_sent" {
		t.Fatalf("expected ghost resurrection superseded_by_sent, got %d %s", rGhost.Code, rGhost.Body.String())
	}

	// 3. Brand-new diverged typing ("sssssss") pushed with stale baseRev=1 MUST be saved instead of wiped!
	rFresh := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "ios-1", "deviceLabel": "iPhone",
		"text": "sssssss",
	})
	var freshResp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(rFresh.Body.Bytes(), &freshResp); err != nil {
		t.Fatalf("decode fresh response: %v", err)
	}
	if rFresh.Code != http.StatusOK || freshResp.Status != "ok" || freshResp.Draft == nil || freshResp.Draft.Text != "sssssss" || freshResp.Draft.Deleted {
		t.Fatalf("expected fresh diverged draft saved cleanly, got code=%d body=%s", rFresh.Code, rFresh.Body.String())
	}
}

func TestAsyncMediaSendHandoff_ImmediateAckAndManagedQueueFIFO(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	inbox := filepath.Join(tmp, "Inbox")
	t.Setenv("MGY_INBOX_DIR", inbox)

	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsInFlightSends = make(map[cloudDraftClaimKey]cloudDraftSendClaim)
	draftsMu.Unlock()

	subDir := filepath.Join(inbox, "2026-12")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	imgID := "fedcba9876543210"
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 99, G: 88, B: 77, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, imgID+"-clip.png"), pngBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	upstreamStarted := make(chan struct{})
	releaseUpstream := make(chan struct{})
	upstreamDone := make(chan struct{})
	var upstreamCalls int
	var upstreamMu sync.Mutex

	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			upstreamMu.Lock()
			upstreamCalls++
			callNum := upstreamCalls
			upstreamMu.Unlock()
			if callNum == 1 {
				close(upstreamStarted)
				<-releaseUpstream
				defer close(upstreamDone)
			}
		}
		_, _ = w.Write([]byte(`{}`))
	})

	cid := "cid-async-media-1"
	scope := "conv:" + cid
	if r := doDraftPut(t, p, map[string]any{
		"scopeKey":    scope,
		"baseRev":     0,
		"deviceId":    "ios-1",
		"deviceLabel": "iPhone",
		"text":        "analyze this uploaded video clip",
		"attachments": []map[string]any{
			{"attachmentId": imgID, "kind": "image", "filename": "clip.png", "mimeType": "image/png"},
		},
	}); r.Code != http.StatusOK {
		t.Fatalf("PUT draft failed: %d %s", r.Code, r.Body.String())
	}

	// 1. Send with X-Mgy-Async-Media-Send: 1 -> must ACK immediately while upstream is still blocked!
	sendReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"`+cid+`","draftScopeKey":"`+scope+`","useCloudDraft":true,"draftRev":1}`))
	sendReq.Header.Set("Content-Type", "application/json")
	sendReq.Header.Set("X-Mgy-Async-Media-Send", "1")
	sendReq.Header.Set("X-Client-Message-Id", "cmsg-async-1")
	sendRec := httptest.NewRecorder()
	p.ServeHTTP(sendRec, sendReq)

	if sendRec.Code != http.StatusOK || sendRec.Header().Get("X-Mgy-Send-Accepted") != "async" {
		t.Fatalf("expected immediate async 200 ACK, got code=%d hdr=%q body=%s", sendRec.Code, sendRec.Header().Get("X-Mgy-Send-Accepted"), sendRec.Body.String())
	}
	if !p.hasAsyncMediaSend(cid) {
		t.Fatalf("expected hasAsyncMediaSend(%q) == true while upstream blocked", cid)
	}
	<-upstreamStarted

	// 2. While async media send is still ingesting upstream, a 2nd follow-up message must be held in Managed Queue FIFO.
	qReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"`+cid+`","items":[{"text":"follow up while video ingesting"}],"deliveryStrategy":2}`))
	qReq.Header.Set("Content-Type", "application/json")
	qReq.Header.Set("X-Mgy-Queue-Aware", "1")
	qReq.Header.Set("X-Client-Message-Id", "cmsg-async-2")
	qRec := httptest.NewRecorder()
	p.ServeHTTP(qRec, qReq)
	if qRec.Code != http.StatusOK {
		t.Fatalf("follow-up queued send failed: %d %s", qRec.Code, qRec.Body.String())
	}
	upstreamMu.Lock()
	callsDuringBlock := upstreamCalls
	upstreamMu.Unlock()
	if callsDuringBlock != 1 {
		t.Fatalf("expected follow-up held in managed queue (upstreamCalls=1), got %d", callsDuringBlock)
	}

	// 3. Release upstream -> async state clears cleanly and cloud draft is already tombstoned.
	close(releaseUpstream)
	<-upstreamDone
	deadline := time.Now().Add(2 * time.Second)
	for p.hasAsyncMediaSend(cid) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if p.hasAsyncMediaSend(cid) {
		t.Fatalf("expected hasAsyncMediaSend(%q) == false after upstream completion", cid)
	}
	draftsMu.Lock()
	after := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	if after == nil || !after.Deleted || after.DeletedReason != "sent" {
		t.Fatalf("expected cloud draft tombstoned as sent, got %+v", after)
	}
}
