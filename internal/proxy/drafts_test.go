package proxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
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
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/testutil"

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

func doDraftGet(t *testing.T, p *Proxy, query string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/gateway/drafts"+query, nil)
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
	tmp := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	inbox := filepath.Join(tmp, "Inbox")
	t.Setenv("MGY_INBOX_DIR", inbox)

	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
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
	if err := json.Unmarshal(putRec.Body.Bytes(), &putJSON); err != nil || putJSON["cloudDraftSend"] != true || putJSON["btwMediaAttachmentIds"] != true {
		t.Fatalf("expected cloudDraftSend=true and btwMediaAttachmentIds=true in PUT response, got %s", putRec.Body.String())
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

	// Draft must now be marked deleted/sent with exact sent fingerprint.
	draftsMu.Lock()
	after := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	if after == nil || !after.Deleted || after.DeletedReason != "sent" {
		t.Fatalf("expected cloud draft tombstoned as sent, got %+v", after)
	}
	if after.SentTextHash != hashDraftText("请分析这张截图和文档") {
		t.Fatalf("expected SentTextHash=%q, got %q", hashDraftText("请分析这张截图和文档"), after.SentTextHash)
	}
	if len(after.SentAttachmentIDs) != 2 {
		t.Fatalf("expected 2 SentAttachmentIDs, got %+v", after.SentAttachmentIDs)
	}
}

func TestRoamingDrafts_NonDraftCommandsSkipPhantomTombstoneAndPopulateWSSentFingerprint(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	var wsEvents []DraftChangeEvent
	var wsMu sync.Mutex
	prevSink := hubDraftSink
	SetHubDraftChangeSink(func(ev DraftChangeEvent) {
		wsMu.Lock()
		wsEvents = append(wsEvents, ev)
		wsMu.Unlock()
	})
	defer SetHubDraftChangeSink(prevSink)

	// 1. /compact and empty command on clean conv:* must NOT manufacture a phantom sent tombstone.
	cid := "cid-compact-clean"
	scope := "conv:" + cid
	p.MarkDraftSentFromPayload(cid, []byte(`{"cascadeId":"cid-compact-clean","items":[{"text":"/compact"}]}`))
	p.MarkDraftSentFromPayload(cid, []byte(`{"cascadeId":"cid-compact-clean","items":[{"text":"   "}]}`))

	draftsMu.Lock()
	phantom := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	if phantom != nil {
		t.Fatalf("expected no phantom tombstone after /compact or empty send, got %+v", phantom)
	}

	// Typing a fresh draft immediately after /compact with baseRev=0 succeeds cleanly.
	recNew := doDraftPut(t, p, map[string]any{
		"scopeKey": scope,
		"baseRev":  0,
		"deviceId": "web-1",
		"text":     "follow up right after compact",
	})
	if recNew.Code != http.StatusOK {
		t.Fatalf("expected 200 OK after /compact, got %d %s", recNew.Code, recNew.Body.String())
	}
	var newResp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(recNew.Body.Bytes(), &newResp); err != nil {
		t.Fatalf("decode newResp: %v", err)
	}
	if newResp.Status != "ok" || newResp.Draft == nil || newResp.Draft.Deleted {
		t.Fatalf("expected active ok draft after /compact, got %+v", newResp)
	}

	// 2. Sending a real message populates SentTextHash + SentAttachmentIDs on both stored tombstone and WS DraftChangeEvent.
	attID := "aabbccdd11223344"
	p.MarkDraftSentFromPayload(cid, []byte(`{"cascadeId":"cid-compact-clean","items":[{"text":"follow up right after compact"}],"mediaAttachmentIds":["`+attID+`"]}`), scope)

	draftsMu.Lock()
	tomb := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	wantHash := hashDraftText("follow up right after compact")
	if tomb == nil || !tomb.Deleted || tomb.DeletedReason != "sent" {
		t.Fatalf("expected sent tombstone, got %+v", tomb)
	}
	if tomb.SentTextHash != wantHash {
		t.Fatalf("expected SentTextHash=%q, got %q", wantHash, tomb.SentTextHash)
	}
	if len(tomb.SentAttachmentIDs) != 1 || tomb.SentAttachmentIDs[0] != attID {
		t.Fatalf("expected SentAttachmentIDs=[%s], got %+v", attID, tomb.SentAttachmentIDs)
	}

	wsMu.Lock()
	var sentEv *DraftChangeEvent
	for i := range wsEvents {
		if wsEvents[i].ScopeKey == scope && wsEvents[i].Deleted && wsEvents[i].DeletedReason == "sent" {
			evCopy := wsEvents[i]
			sentEv = &evCopy
		}
	}
	wsMu.Unlock()
	if sentEv == nil {
		t.Fatalf("expected WS DraftChangeEvent for sent tombstone, got %+v", wsEvents)
	}
	if sentEv.SentTextHash != wantHash || len(sentEv.SentAttachmentIDs) != 1 || sentEv.SentAttachmentIDs[0] != attID {
		t.Fatalf("expected WS DraftChangeEvent fingerprint (%q, [%s]), got %+v", wantHash, attID, sentEv)
	}
}

func TestCloudDraftDirectSend_ConcurrentInFlightReturns409DraftInFlight(t *testing.T) {
	tmp := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsInFlightSends = make(map[cloudDraftClaimKey]cloudDraftSendClaim)
	draftsMu.Unlock()

	upstreamStarted := make(chan struct{})
	releaseUpstream := make(chan struct{})
	var upstreamCalls int32

	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			if atomic.AddInt32(&upstreamCalls, 1) == 1 {
				close(upstreamStarted)
				<-releaseUpstream
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})

	cid := "cid-cloud-inflight-1"
	scope := "conv:" + cid
	putRec := doDraftPut(t, p, map[string]any{
		"scopeKey": scope,
		"baseRev":  0,
		"deviceId": "ios-1",
		"text":     "only send once",
	})
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT draft failed: %d %s", putRec.Code, putRec.Body.String())
	}

	body := `{"cascadeId":"` + cid + `","draftScopeKey":"` + scope + `","useCloudDraft":true,"draftRev":1}`
	firstDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		firstDone <- rec
	}()

	select {
	case <-upstreamStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first cloud draft send to enter upstream")
	}

	// Second concurrent send of the exact same (scope, rev) must get 409 draft_in_flight (not draft_stale!).
	secondReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(body))
	secondReq.Header.Set("Content-Type", "application/json")
	secondRec := httptest.NewRecorder()
	p.ServeHTTP(secondRec, secondReq)
	if secondRec.Code != http.StatusConflict || secondRec.Header().Get(HeaderMgyError) != ErrCodeDraftInFlight {
		t.Fatalf("expected 409 draft_in_flight, got %d hdr=%q body=%s", secondRec.Code, secondRec.Header().Get(HeaderMgyError), secondRec.Body.String())
	}

	close(releaseUpstream)
	firstRec := <-firstDone
	if firstRec.Code != http.StatusOK {
		t.Fatalf("expected first cloud draft send 200 OK, got %d %s", firstRec.Code, firstRec.Body.String())
	}
	if got := atomic.LoadInt32(&upstreamCalls); got != 1 {
		t.Fatalf("expected exactly 1 upstream SendUserCascadeMessage call, got %d", got)
	}

	// After completion, the claim is released and the draft is tombstoned -> subsequent rev=1 send returns draft_stale.
	thirdReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(body))
	thirdReq.Header.Set("Content-Type", "application/json")
	thirdRec := httptest.NewRecorder()
	p.ServeHTTP(thirdRec, thirdReq)
	if thirdRec.Code != http.StatusConflict || thirdRec.Header().Get(HeaderMgyError) != ErrCodeDraftStale {
		t.Fatalf("expected 409 draft_stale after completion, got %d hdr=%q body=%s", thirdRec.Code, thirdRec.Header().Get(HeaderMgyError), thirdRec.Body.String())
	}
}

func TestDeleteCascadeTrajectory_TombstonesActiveRoamingDraft(t *testing.T) {
	tmp := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsInFlightSends = make(map[cloudDraftClaimKey]cloudDraftSendClaim)
	draftsMu.Unlock()

	var upstreamStatus int32 = http.StatusOK
	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		code := int(atomic.LoadInt32(&upstreamStatus))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{}`))
	})

	const cid = "cid-delete-cleanup-1"
	const noDraftCID = "cid-delete-no-draft-2"
	scope := "conv:" + cid

	// 1. Seed an active iPhone draft on cid.
	putRec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scope,
		"baseRev":     0,
		"deviceId":    "ios-device-1",
		"deviceLabel": "iPhone",
		"text":        "unsent draft before delete",
	})
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT draft failed: %d %s", putRec.Code, putRec.Body.String())
	}

	// 2. Upstream delete failure (500) must NOT wipe the draft.
	atomic.StoreInt32(&upstreamStatus, http.StatusInternalServerError)
	failDelReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
	failDelReq.Header.Set("Content-Type", "application/json")
	failDelRec := httptest.NewRecorder()
	p.ServeHTTP(failDelRec, failDelReq)
	if failDelRec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on failed delete, got %d", failDelRec.Code)
	}
	draftsMu.Lock()
	stillActive := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	if stillActive == nil || stillActive.Deleted || stillActive.Text != "unsent draft before delete" {
		t.Fatalf("failed DeleteCascadeTrajectory must preserve active draft, got %+v", stillActive)
	}

	// 3. Successful DeleteCascadeTrajectory tombstones conv:<cid> with reason="deleted".
	atomic.StoreInt32(&upstreamStatus, http.StatusOK)
	okDelReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
	okDelReq.Header.Set("Content-Type", "application/json")
	okDelRec := httptest.NewRecorder()
	p.ServeHTTP(okDelRec, okDelReq)
	if okDelRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete, got %d %s", okDelRec.Code, okDelRec.Body.String())
	}
	draftsMu.Lock()
	afterDel := cloneDraft(draftsStore[scope])
	revAfterDel := draftsGlobalRev
	draftsMu.Unlock()
	if afterDel == nil || !afterDel.Deleted || afterDel.DeletedReason != "deleted" || afterDel.Rev != 2 {
		t.Fatalf("expected conv draft tombstoned with reason=deleted rev=2, got %+v", afterDel)
	}

	// 4. Deleting a conversation with NO existing draft must NOT manufacture a phantom tombstone or churn globalRev.
	noDraftReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+noDraftCID+`"}`))
	noDraftReq.Header.Set("Content-Type", "application/json")
	noDraftRec := httptest.NewRecorder()
	p.ServeHTTP(noDraftRec, noDraftReq)
	if noDraftRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on no-draft delete, got %d", noDraftRec.Code)
	}
	draftsMu.Lock()
	phantom := draftsStore["conv:"+noDraftCID]
	revAfterNoDraft := draftsGlobalRev
	draftsMu.Unlock()
	if phantom != nil || revAfterNoDraft != revAfterDel {
		t.Fatalf("deleting conversation without draft must not create tombstone or bump globalRev: phantom=%+v rev=%d->%d", phantom, revAfterDel, revAfterNoDraft)
	}
}

func TestRoamingDrafts_LongInsertedConclusionRoundTripAnd512KBLimit(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	const scope = "conv:parent-long-conclusion"

	// 1. Multi-KB (> 1600 chars, ~60 KB UTF-8) inserted conclusion must round-trip intact via PUT + GET.
	longText := "旁路深度结论：\n" + strings.Repeat("甲乙丙丁戊己庚辛壬癸", 2000) + "\n【END-MARKER】"
	if len([]rune(longText)) < 20000 {
		t.Fatalf("expected >20000 runes, got %d", len([]rune(longText)))
	}
	putRec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scope,
		"baseRev":     0,
		"deviceId":    "ios-long-1",
		"deviceLabel": "iPhone",
		"text":        longText,
	})
	if putRec.Code != http.StatusOK {
		t.Fatalf("long draft PUT failed: %d %s", putRec.Code, putRec.Body.String())
	}

	getRec := httptest.NewRecorder()
	p.HandleDrafts(getRec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+scope, nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("long draft GET failed: %d %s", getRec.Code, getRec.Body.String())
	}
	var got struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode GET draft failed: %v", err)
	}
	if got.Draft == nil || got.Draft.Text != longText {
		gotLen := 0
		if got.Draft != nil {
			gotLen = len(got.Draft.Text)
		}
		t.Fatalf("long draft text mismatch: got len=%d, want len=%d", gotLen, len(longText))
	}

	// 2. Oversized (> 512 KB UTF-8) draft must return HTTP 413 cleanly without corrupting existing draft.
	oversizedText := strings.Repeat("A", maxDraftTextBytes+1)
	overRec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scope,
		"baseRev":     1,
		"deviceId":    "ios-long-1",
		"deviceLabel": "iPhone",
		"text":        oversizedText,
	})
	if overRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized draft PUT = %d, want 413", overRec.Code)
	}
	draftsMu.Lock()
	preserved := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	if preserved == nil || preserved.Text != longText {
		t.Fatalf("rejected 413 PUT must preserve previously saved draft intact")
	}
}

func TestRoamingDrafts_ContextScopeMentionSelfHealOnPutAndLoad(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	fileMentionLexical := `{"root":{"type":"root","version":1,"children":[{"type":"paragraph","version":1,"children":[{"type":"contextScopeItemMention","version":1,"trigger":"@","value":"contextScopeItemMention","data":{"data":"{\"file\":{\"absoluteUri\":\"file:///Users/dev/repo/main.go\"}}"}},{"type":"text","text":" explain this","version":1}]}]}}`
	autoContextOnlyLexical := `{"root":{"type":"root","version":1,"children":[{"type":"paragraph","version":1,"children":[{"type":"contextScopeItemMention","version":1,"trigger":"@","value":"contextScopeItemMention","data":{"data":"{\"file\":{\"absoluteUri\":\"file:///Users/dev/repo/main.go\"}}","autoContext":"true"}},{"type":"text","text":" ","version":1}]}]}}`

	// 1. Legacy PUT with raw @contextScopeItemMention + lexical-v1 richText heals text, hash, richText.baseTextHash, and title.
	rec1 := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-mention-1",
		"baseRev":     0,
		"deviceId":    "desk-old",
		"deviceLabel": "Desktop Web",
		"text":        "@contextScopeItemMention explain this",
		"title":       "@contextScopeItemMention explain this",
		"richText": map[string]any{
			"format":       "lexical-v1",
			"baseTextHash": hashDraftText("@contextScopeItemMention explain this"),
			"payloadJson":  fileMentionLexical,
		},
	})
	if rec1.Code != http.StatusOK {
		t.Fatalf("healed PUT status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	var resp1 struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &resp1); err != nil {
		t.Fatal(err)
	}
	if resp1.Draft == nil || resp1.Draft.Text != "@main.go explain this" {
		t.Fatalf("expected healed text '@main.go explain this', got %+v", resp1.Draft)
	}
	if resp1.Draft.RichText == nil || resp1.Draft.RichText.BaseTextHash != hashDraftText("@main.go explain this") {
		t.Fatalf("expected richText.baseTextHash refreshed to match healed text, got %+v", resp1.Draft.RichText)
	}
	if strings.Contains(resp1.Draft.Title, "contextScopeItemMention") {
		t.Fatalf("expected title cleaned, got %q", resp1.Draft.Title)
	}

	// 2. Legacy PUT with autoContext-only lexical richText must NOT create a phantom draft or bump globalRev.
	revBeforeAuto := CurrentDraftsGlobalRev()
	recAuto := doDraftPut(t, p, map[string]any{
		"scopeKey":    "new:home",
		"baseRev":     0,
		"deviceId":    "desk-old",
		"deviceLabel": "Desktop Web",
		"text":        "@contextScopeItemMention ",
		"richText": map[string]any{
			"format":       "lexical-v1",
			"baseTextHash": hashDraftText("@contextScopeItemMention "),
			"payloadJson":  autoContextOnlyLexical,
		},
	})
	if recAuto.Code != http.StatusOK {
		t.Fatalf("autoContext PUT status=%d body=%s", recAuto.Code, recAuto.Body.String())
	}
	if CurrentDraftsGlobalRev() != revBeforeAuto {
		t.Fatalf("autoContext-only PUT must not bump globalRev (%d -> %d)", revBeforeAuto, CurrentDraftsGlobalRev())
	}
	draftsMu.Lock()
	phantomHome := draftsStore["new:home"]
	draftsMu.Unlock()
	if phantomHome != nil {
		t.Fatalf("expected no phantom new:home draft, got %+v", phantomHome)
	}

	// 3. Pure lone sentinel without richText also creates no phantom draft.
	recLone := doDraftPut(t, p, map[string]any{
		"scopeKey": "new:home",
		"baseRev":  0,
		"deviceId": "desk-old",
		"text":     "  @contextScopeItemMention  ",
	})
	if recLone.Code != http.StatusOK || CurrentDraftsGlobalRev() != revBeforeAuto {
		t.Fatalf("lone sentinel PUT must be a no-op: code=%d rev=%d", recLone.Code, CurrentDraftsGlobalRev())
	}

	// 4. Literal user-typed prose without lexical richText is preserved intact (zero false positives).
	recProse := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-prose",
		"baseRev":  0,
		"deviceId": "ios-1",
		"text":     "Fix @contextScopeItemMention draft bug",
	})
	if recProse.Code != http.StatusOK {
		t.Fatalf("literal prose PUT status=%d", recProse.Code)
	}
	var respProse struct {
		Draft *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(recProse.Body.Bytes(), &respProse)
	if respProse.Draft == nil || respProse.Draft.Text != "Fix @contextScopeItemMention draft bug" {
		t.Fatalf("literal user prose must remain intact, got %+v", respProse.Draft)
	}

	// 5. Disk-load self-healing: persisted drafts.json containing stale @contextScopeItemMention entries
	// heals automatically on startup and bumps rev/globalRev so incremental clients converge.
	diskSnap := draftsDiskSnapshot{
		Version:   1,
		GlobalRev: 10,
		Drafts: map[string]*RoamingDraft{
			"new:home": {
				ScopeKey:  "new:home",
				Rev:       1,
				GlobalRev: 9,
				Text:      "@contextScopeItemMention",
				TextHash:  hashDraftText("@contextScopeItemMention"),
				Title:     "@contextScopeItemMention",
				RichText: &DraftRichText{
					Format:       "lexical-v1",
					BaseTextHash: hashDraftText("@contextScopeItemMention"),
					PayloadJSON:  autoContextOnlyLexical,
				},
				UpdatedAtMs: time.Now().UnixMilli(),
			},
			"conv:cid-disk": {
				ScopeKey:  "conv:cid-disk",
				Rev:       3,
				GlobalRev: 10,
				Text:      "@contextScopeItemMention explain this",
				TextHash:  hashDraftText("@contextScopeItemMention explain this"),
				Title:     "@contextScopeItemMention",
				RichText: &DraftRichText{
					Format:       "lexical-v1",
					BaseTextHash: hashDraftText("@contextScopeItemMention explain this"),
					PayloadJSON:  fileMentionLexical,
				},
				UpdatedAtMs: time.Now().UnixMilli(),
			},
		},
	}
	rawDisk, err := json.MarshalIndent(diskSnap, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(draftsFilePath(), rawDisk, 0o600); err != nil {
		t.Fatal(err)
	}

	draftsMu.Lock()
	draftsLoaded = false
	draftsStore = make(map[string]*RoamingDraft)
	draftsGlobalRev = 0
	draftsMu.Unlock()

	incRec := httptest.NewRecorder()
	p.HandleDrafts(incRec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?sinceRev=10", nil))
	if incRec.Code != http.StatusOK {
		t.Fatalf("incremental GET status=%d", incRec.Code)
	}
	var incResp struct {
		GlobalRev uint64                   `json:"globalRev"`
		Drafts    map[string]*RoamingDraft `json:"drafts"`
	}
	if err := json.Unmarshal(incRec.Body.Bytes(), &incResp); err != nil {
		t.Fatal(err)
	}
	if incResp.GlobalRev <= 10 {
		t.Fatalf("expected globalRev > 10 after self-heal, got %d", incResp.GlobalRev)
	}
	healedHome := incResp.Drafts["new:home"]
	if healedHome == nil || !healedHome.Deleted || healedHome.DeletedReason != "cleared" || healedHome.Rev != 2 {
		t.Fatalf("expected autoContext-only new:home tombstoned on load, got %+v", healedHome)
	}
	healedConv := incResp.Drafts["conv:cid-disk"]
	if healedConv == nil || healedConv.Deleted || healedConv.Text != "@main.go explain this" || healedConv.Rev != 4 {
		t.Fatalf("expected conv:cid-disk healed on load, got %+v", healedConv)
	}
	if healedConv.Title != "@main.go explain this" {
		t.Fatalf("expected healed title '@main.go explain this', got %q", healedConv.Title)
	}
}

func TestMarkDraftSent_SlashCommandAndContextMentionClearsNewDraftWithoutCrossClearing(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// 1. Seed three new-chat drafts that share the same "/release" command prefix:
	//    - new:home -> "/release 6.3.1" (should be cleared when /release 6.3.1 is sent)
	//    - new:project:other -> "/release 6.3.2" (must NOT be cleared)
	//    - new:project:bare -> "/release" (must NOT be cleared by /release 6.3.1)
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "new:home", "baseRev": 0, "deviceId": "desk-1", "text": "/release 6.3.1",
	})
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "new:project:other", "baseRev": 0, "deviceId": "desk-1", "text": "/release 6.3.2",
	})
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "new:project:bare", "baseRev": 0, "deviceId": "desk-1", "text": "/release",
	})

	// Simulate Antigravity Desktop /connect-websocket JSON envelope with structured slashCommand item + trailing text item.
	const cid1 = "11111111-2222-3333-4444-555555555555"
	slashPayload := []byte(`{"streamId":"s-1","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","payload":{"cascadeId":"` + cid1 + `","items":[{"item":{"slashCommand":{"info":{"name":"release","modelFacingText":"Run release checklist..."}}}},{"text":" 6.3.1"}]}}`)
	p.MarkDraftSentFromPayload(cid1, slashPayload)

	draftsMu.Lock()
	home := cloneDraft(draftsStore["new:home"])
	other := cloneDraft(draftsStore["new:project:other"])
	bare := cloneDraft(draftsStore["new:project:bare"])
	conv := cloneDraft(draftsStore["conv:"+cid1])
	draftsMu.Unlock()

	if home == nil || !home.Deleted || home.DeletedReason != "sent" {
		t.Fatalf("expected new:home '/release 6.3.1' draft tombstoned as sent, got %+v", home)
	}
	if conv == nil || conv.SentTextHash != hashDraftText("/release 6.3.1") {
		t.Fatalf("expected sent fingerprint hash for '/release 6.3.1', got %+v", conv)
	}
	if other == nil || other.Deleted {
		t.Fatalf("unrelated '/release 6.3.2' draft must NOT be cleared, got %+v", other)
	}
	if bare == nil || bare.Deleted {
		t.Fatalf("bare '/release' draft must NOT be cleared by '/release 6.3.1', got %+v", bare)
	}

	// 2. Sending bare "/release" clears ONLY new:project:bare, NOT new:project:other.
	const cid2 = "22222222-2222-3333-4444-555555555555"
	barePayload := []byte(`{"cascadeId":"` + cid2 + `","items":[{"item":{"slashCommand":{"info":{"name":"release"}}}}]}`)
	p.MarkDraftSentFromPayload(cid2, barePayload)

	draftsMu.Lock()
	bareAfter := cloneDraft(draftsStore["new:project:bare"])
	otherAfter := cloneDraft(draftsStore["new:project:other"])
	draftsMu.Unlock()
	if bareAfter == nil || !bareAfter.Deleted || bareAfter.DeletedReason != "sent" {
		t.Fatalf("expected bare '/release' draft tombstoned, got %+v", bareAfter)
	}
	if otherAfter == nil || otherAfter.Deleted {
		t.Fatalf("'/release 6.3.2' must still survive bare '/release' send, got %+v", otherAfter)
	}

	// 3. Context mention draft ("@main.swift check nil guard") cleared by structured file item + text.
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "new:project:proj-mention", "baseRev": 0, "deviceId": "desk-1", "text": "@main.swift check nil guard",
	})
	const cid3 = "33333333-2222-3333-4444-555555555555"
	mentionPayload := []byte(`{"cascadeId":"` + cid3 + `","items":[{"item":{"file":{"absoluteUri":"file:///Users/dev/LinePulse/main.swift"}}},{"text":" check nil guard"}]}`)
	p.MarkDraftSentFromPayload(cid3, mentionPayload)

	draftsMu.Lock()
	mentionDraft := cloneDraft(draftsStore["new:project:proj-mention"])
	draftsMu.Unlock()
	if mentionDraft == nil || !mentionDraft.Deleted || mentionDraft.DeletedReason != "sent" {
		t.Fatalf("expected @mention project draft tombstoned as sent, got %+v", mentionDraft)
	}

	// 4. Oversized/truncated JSON frame (e.g. truncated after trailing text) still clears matching slash draft
	//    without clearing unrelated version!
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "new:project:proj-trunc", "baseRev": 0, "deviceId": "desk-1", "text": "/release 6.3.9",
	})
	const cid4 = "44444444-2222-3333-4444-555555555555"
	truncated := []byte(`{"streamId":"s-4","type":"start","payload":{"cascadeId":"` + cid4 + `","items":[{"item":{"slashCommand":{"info":{"name":"release"}}}},{"text":" 6.3.9"}],"cascadeConfig":{"huge":"` + strings.Repeat("Z", 1000)) // intentionally missing closing quotes/braces
	p.MarkDraftSentFromPayload(cid4, truncated)

	draftsMu.Lock()
	truncDraft := cloneDraft(draftsStore["new:project:proj-trunc"])
	otherStill := cloneDraft(draftsStore["new:project:other"])
	draftsMu.Unlock()
	if truncDraft == nil || !truncDraft.Deleted || truncDraft.DeletedReason != "sent" {
		t.Fatalf("expected truncated slash payload to still clear matching draft, got %+v", truncDraft)
	}
	if otherStill == nil || otherStill.Deleted {
		t.Fatalf("unrelated '/release 6.3.2' must survive truncated '/release 6.3.9' send, got %+v", otherStill)
	}

	// 5. Existing conv:* draft with "/release 6.3.1" must NOT be mistaken as a diverged draft on slow send completion!
	const cid5 = "55555555-2222-3333-4444-555555555555"
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:" + cid5, "baseRev": 0, "deviceId": "desk-1", "text": "/release 6.3.1",
	})
	convSlashPayload := []byte(`{"cascadeId":"` + cid5 + `","items":[{"item":{"slashCommand":{"info":{"name":"release"}}}},{"text":" 6.3.1"}]}`)
	p.MarkDraftSentFromPayload(cid5, convSlashPayload)

	draftsMu.Lock()
	conv5 := cloneDraft(draftsStore["conv:"+cid5])
	draftsMu.Unlock()
	if conv5 == nil || !conv5.Deleted || conv5.DeletedReason != "sent" {
		t.Fatalf("expected conv slash draft tombstoned on send completion, got %+v", conv5)
	}
}

func TestDraftsPutAndGet_EnrichesNewProjectMetadataFromProjectsCache(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	p.projectsCacheMu.Lock()
	p.cachedProjectsList = []ProjectItem{
		{
			ID:          "proj-linepulse",
			Name:        "LinePulse",
			URI:         "file:///Users/dev/LinePulse",
			Path:        "/Users/dev/LinePulse",
			IsWorkspace: true,
		},
	}
	p.projectsCacheMu.Unlock()

	rec := doDraftPut(t, p, map[string]any{
		"scopeKey":    "new:project:proj-linepulse",
		"baseRev":     0,
		"deviceId":    "desk-1",
		"deviceLabel": "Desktop Web",
		"text":        "/release 6.3.1",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status=%d body=%s", rec.Code, rec.Body.String())
	}
	var putResp struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &putResp); err != nil {
		t.Fatal(err)
	}
	if putResp.Draft == nil || putResp.Draft.WorkspaceName != "LinePulse" || putResp.Draft.WorkspaceURI != "file:///Users/dev/LinePulse" {
		t.Fatalf("expected PUT to auto-enrich new:project metadata, got %+v", putResp.Draft)
	}

	// Also verify GET self-enriches legacy stored drafts that missed workspace metadata.
	draftsMu.Lock()
	draftsStore["new:project:proj-linepulse"].WorkspaceName = ""
	draftsStore["new:project:proj-linepulse"].WorkspaceURI = ""
	draftsMu.Unlock()

	getRec := httptest.NewRecorder()
	p.HandleDrafts(getRec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey=new:project:proj-linepulse", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status=%d", getRec.Code)
	}
	var getResp struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
		t.Fatal(err)
	}
	if getResp.Draft == nil || getResp.Draft.WorkspaceName != "LinePulse" || getResp.Draft.WorkspaceURI != "file:///Users/dev/LinePulse" {
		t.Fatalf("expected GET to enrich legacy new:project metadata, got %+v", getResp.Draft)
	}
}

func TestDraftsPutAndGet_AliasConvEnrichmentAndMetadataPreservation(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	p.projectsCacheMu.Lock()
	p.cachedProjectsList = []ProjectItem{
		{
			ID:          "proj-alias-1",
			Name:        "raw-repo",
			Alias:       "Custom Alias",
			URI:         "file:///Users/dev/raw-repo",
			Path:        "/Users/dev/raw-repo",
			IsWorkspace: true,
		},
	}
	p.projectsCacheMu.Unlock()

	// 1. new:project:* prefers Alias over Name.
	recAlias := doDraftPut(t, p, map[string]any{
		"scopeKey": "new:project:proj-alias-1",
		"baseRev":  0,
		"deviceId": "desk-1",
		"text":     "fix issue #258",
	})
	if recAlias.Code != http.StatusOK {
		t.Fatalf("PUT alias project status=%d body=%s", recAlias.Code, recAlias.Body.String())
	}
	var aliasResp struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(recAlias.Body.Bytes(), &aliasResp); err != nil {
		t.Fatal(err)
	}
	if aliasResp.Draft == nil || aliasResp.Draft.WorkspaceName != "Custom Alias" {
		t.Fatalf("expected Alias 'Custom Alias', got %+v", aliasResp.Draft)
	}

	// 2. Seed enrichedList per-ID cache for a project conversation and an outside-of-project conversation.
	const projCID = "11111111-aaaa-4bbb-8ccc-111111111111"
	const soloCID = "22222222-aaaa-4bbb-8ccc-222222222222"
	p.enrichedList.putPerIDBatch([]*perIDEnrichedSummaryEntry{
		{
			key: perIDEnrichedSummaryKey{id: projCID, variant: "desktop"},
			marshaled: json.RawMessage(`{
				"summary": "Auth timeout fix",
				"workspaceName": "antigravity-mobile",
				"trajectoryMetadata": {"projectId": "proj-mgy", "workspaceUris": ["file:///Users/dev/antigravity-mobile"]}
			}`),
		},
		{
			key: perIDEnrichedSummaryKey{id: soloCID, variant: "desktop"},
			marshaled: json.RawMessage(`{
				"summary": "Weekend travel ideas",
				"workspaceName": "Chat",
				"annotations": {"projectId": "outside-of-project", "title": "Weekend travel"},
				"trajectoryMetadata": {"projectId": "outside-of-project"}
			}`),
		},
	})

	// PUT conv draft without workspace metadata -> enriched from per-ID cache.
	recConv := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:" + projCID,
		"baseRev":     0,
		"deviceId":    "desk-1",
		"deviceLabel": "Desktop Web",
		"text":        "check backoff logic",
	})
	if recConv.Code != http.StatusOK {
		t.Fatalf("PUT conv status=%d body=%s", recConv.Code, recConv.Body.String())
	}
	var convResp struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(recConv.Body.Bytes(), &convResp); err != nil {
		t.Fatal(err)
	}
	if convResp.Draft == nil || convResp.Draft.WorkspaceName != "antigravity-mobile" || convResp.Draft.WorkspaceURI != "file:///Users/dev/antigravity-mobile" || convResp.Draft.Title != "Auth timeout fix" {
		t.Fatalf("expected conv draft enriched from cache, got %+v", convResp.Draft)
	}

	// PUT standalone conv draft -> keeps empty workspaceName (individual chat) while capturing title.
	recSolo := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:" + soloCID,
		"baseRev":     0,
		"deviceId":    "desk-1",
		"deviceLabel": "Desktop Web",
		"text":        "compare trains vs flights",
	})
	if recSolo.Code != http.StatusOK {
		t.Fatalf("PUT solo conv status=%d", recSolo.Code)
	}
	var soloResp struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(recSolo.Body.Bytes(), &soloResp); err != nil {
		t.Fatal(err)
	}
	if soloResp.Draft == nil || soloResp.Draft.WorkspaceName != "" || soloResp.Draft.Title != "Weekend travel" {
		t.Fatalf("expected solo conv empty workspaceName + title 'Weekend travel', got %+v", soloResp.Draft)
	}

	// 3. Fast-path PUT on conv:* without workspace metadata must preserve existing workspace attribution.
	const preserveCID = "33333333-aaaa-4bbb-8ccc-333333333333"
	r1 := doDraftPut(t, p, map[string]any{
		"scopeKey":      "conv:" + preserveCID,
		"baseRev":       0,
		"deviceId":      "ios-1",
		"text":          "initial draft",
		"workspaceName": "LinePulse",
		"workspaceUri":  "file:///Users/dev/LinePulse",
		"title":         "Release prep",
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("r1 status=%d", r1.Code)
	}
	r2 := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:" + preserveCID,
		"baseRev":  1,
		"deviceId": "desk-1",
		"text":     "initial draft updated",
	})
	if r2.Code != http.StatusOK {
		t.Fatalf("r2 status=%d", r2.Code)
	}
	var r2Resp struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(r2.Body.Bytes(), &r2Resp); err != nil {
		t.Fatal(err)
	}
	if r2Resp.Draft == nil || r2Resp.Draft.WorkspaceName != "LinePulse" || r2Resp.Draft.WorkspaceURI != "file:///Users/dev/LinePulse" || r2Resp.Draft.Title != "Release prep" {
		t.Fatalf("expected fast-path conv PUT to preserve existing project metadata, got %+v", r2Resp.Draft)
	}

	// 4. session:* fast-path PUT must STILL allow switching from a project to Pure Chat (empty workspaceName/URI).
	s1 := doDraftPut(t, p, map[string]any{
		"scopeKey":      "session:switch-pure",
		"baseRev":       0,
		"deviceId":      "ios-1",
		"text":          "switch me",
		"workspaceName": "LinePulse",
		"workspaceUri":  "file:///Users/dev/LinePulse",
	})
	if s1.Code != http.StatusOK {
		t.Fatalf("s1 status=%d", s1.Code)
	}
	s2 := doDraftPut(t, p, map[string]any{
		"scopeKey":      "session:switch-pure",
		"baseRev":       1,
		"deviceId":      "ios-1",
		"text":          "switch me",
		"workspaceName": "",
		"workspaceUri":  "",
	})
	if s2.Code != http.StatusOK {
		t.Fatalf("s2 status=%d", s2.Code)
	}
	var s2Resp struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(s2.Body.Bytes(), &s2Resp); err != nil {
		t.Fatal(err)
	}
	if s2Resp.Draft == nil || s2Resp.Draft.WorkspaceName != "" || s2Resp.Draft.WorkspaceURI != "" || s2Resp.Draft.Rev != 2 {
		t.Fatalf("expected session:* Pure Chat switch to clear workspace metadata and bump rev, got %+v", s2Resp.Draft)
	}

	// 5. Updating only workspaceName on identical text must NOT be dropped as a no-op.
	m1 := doDraftPut(t, p, map[string]any{
		"scopeKey":      "session:rename-ws",
		"baseRev":       0,
		"deviceId":      "ios-1",
		"text":          "same text",
		"workspaceName": "OldName",
	})
	if m1.Code != http.StatusOK {
		t.Fatalf("m1 status=%d", m1.Code)
	}
	m2 := doDraftPut(t, p, map[string]any{
		"scopeKey":      "session:rename-ws",
		"baseRev":       1,
		"deviceId":      "ios-1",
		"text":          "same text",
		"workspaceName": "NewName",
	})
	if m2.Code != http.StatusOK {
		t.Fatalf("m2 status=%d", m2.Code)
	}
	var m2Resp struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(m2.Body.Bytes(), &m2Resp); err != nil {
		t.Fatal(err)
	}
	if m2Resp.Draft == nil || m2Resp.Draft.WorkspaceName != "NewName" || m2Resp.Draft.Rev != 2 {
		t.Fatalf("expected workspaceName-only update to persist and bump rev, got %+v", m2Resp.Draft)
	}
}

func TestMarkDraftSent_InlineMediaScreenshotMatchesSHA256AndClearsDraft(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// 1. Pure-screenshot draft stored on conv:<cid>, then sent as inline media[].inlineData
	//    (e.g. when eager upload timed out or client fell back to inline media).
	const cid1 = "inline-shot-clear-1"
	const scope1 = "conv:" + cid1
	imgBytes := []byte("fake-jpeg-screenshot-bytes-for-sha256-matching-001")
	sum := sha256.Sum256(imgBytes)
	shaHex := hex.EncodeToString(sum[:])
	attID := shaHex[:attachmentIDLen]
	imgB64 := base64.StdEncoding.EncodeToString(imgBytes)

	putRec := doDraftPut(t, p, map[string]any{
		"scopeKey": scope1,
		"baseRev":  0,
		"deviceId": "ios-alex",
		"text":     "",
		"attachments": []map[string]any{
			{
				"attachmentId": attID,
				"kind":         "image",
				"filename":     "draft_" + attID[:8] + ".jpg",
				"mimeType":     "image/jpeg",
				"sizeBytes":    len(imgBytes),
				"sha256":       shaHex,
			},
		},
	})
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT screenshot draft status=%d body=%s", putRec.Code, putRec.Body.String())
	}

	inlinePayload := []byte(`{"cascadeId":"` + cid1 + `","items":[],"media":[{"inlineData":"` + imgB64 + `","mimeType":"image/jpeg"}]}`)
	p.MarkDraftSentFromPayloadWithMediaIDs(cid1, inlinePayload, nil, scope1)

	getRec := doDraftGet(t, p, "?scopeKey="+scope1)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET scope1 status=%d", getRec.Code)
	}
	var got1 struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &got1); err != nil {
		t.Fatal(err)
	}
	if got1.Draft == nil || !got1.Draft.Deleted || got1.Draft.DeletedReason != "sent" {
		t.Fatalf("expected inline screenshot draft to be tombstoned as sent, got %+v", got1.Draft)
	}
	if len(got1.Draft.SentAttachmentIDs) != 1 || got1.Draft.SentAttachmentIDs[0] != attID {
		t.Fatalf("expected SentAttachmentIDs=[%s], got %+v", attID, got1.Draft.SentAttachmentIDs)
	}

	// 2. Pure inline screenshot sent BEFORE any PUT landed on conv:<cid> must STILL create a sent
	//    tombstone (not skipped as a non-draft command) so a late-arriving PUT with baseRev=0 is rejected.
	const cid2 = "inline-shot-race-2"
	const scope2 = "conv:" + cid2
	p.MarkDraftSentFromPayloadWithMediaIDs(cid2, []byte(`{"cascadeId":"`+cid2+`","items":[],"media":[{"inlineData":"`+imgB64+`","mimeType":"image/jpeg"}]}`), nil)

	latePut := doDraftPut(t, p, map[string]any{
		"scopeKey": scope2,
		"baseRev":  0,
		"deviceId": "ios-alex",
		"text":     "",
		"attachments": []map[string]any{
			{
				"attachmentId": attID,
				"kind":         "image",
				"filename":     "draft_" + attID[:8] + ".jpg",
				"mimeType":     "image/jpeg",
				"sha256":       shaHex,
			},
		},
	})
	if latePut.Code != http.StatusOK {
		t.Fatalf("latePut status=%d body=%s", latePut.Code, latePut.Body.String())
	}
	var lateResp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(latePut.Body.Bytes(), &lateResp); err != nil {
		t.Fatal(err)
	}
	if lateResp.Status != "superseded_by_sent" {
		t.Fatalf("expected late PUT of already-sent inline screenshot to be superseded_by_sent, got %q (%s)", lateResp.Status, latePut.Body.String())
	}

	// 3. Diverged newer draft (different text and different screenshot) MUST still be preserved.
	const cid3 = "inline-shot-preserve-3"
	const scope3 = "conv:" + cid3
	otherBytes := []byte("completely-different-newer-screenshot-bytes")
	otherSum := sha256.Sum256(otherBytes)
	otherSHA := hex.EncodeToString(otherSum[:])
	otherAttID := otherSHA[:attachmentIDLen]
	putRec3 := doDraftPut(t, p, map[string]any{
		"scopeKey": scope3,
		"baseRev":  0,
		"deviceId": "ios-alex",
		"text":     "next follow-up message",
		"attachments": []map[string]any{
			{
				"attachmentId": otherAttID,
				"kind":         "image",
				"filename":     "next.jpg",
				"mimeType":     "image/jpeg",
				"sha256":       otherSHA,
			},
		},
	})
	if putRec3.Code != http.StatusOK {
		t.Fatalf("PUT scope3 status=%d", putRec3.Code)
	}

	p.MarkDraftSentFromPayloadWithMediaIDs(cid3, []byte(`{"cascadeId":"`+cid3+`","items":[],"media":[{"inlineData":"`+imgB64+`","mimeType":"image/jpeg"}]}`), nil)

	getRec3 := doDraftGet(t, p, "?scopeKey="+scope3)
	var got3 struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getRec3.Body.Bytes(), &got3); err != nil {
		t.Fatal(err)
	}
	if got3.Draft == nil || got3.Draft.Deleted || got3.Draft.Text != "next follow-up message" {
		t.Fatalf("expected diverged newer draft to be preserved, got %+v", got3.Draft)
	}
}

func TestCloudDraftSendMissingInboxAttachmentReturns409DraftStale(t *testing.T) {
	_, _ = setupIsolatedDraftEnv(t)

	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("upstream should not be called when cloud draft attachment is missing from inbox: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})

	const cid = "cid-cloud-missing-inbox"
	const scope = "conv:" + cid
	const deadID = "a3a8aa77a9cf88ae"

	putRec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scope,
		"baseRev":     0,
		"deviceId":    "ios-alex",
		"deviceLabel": "iPhone",
		"text":        "check screenshots",
		"attachments": []map[string]any{
			{"attachmentId": deadID, "kind": "image", "filename": "draft_a3a8aa77.jpg", "mimeType": "image/jpeg"},
		},
	})
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT draft failed: %d %s", putRec.Code, putRec.Body.String())
	}

	// Send with useCloudDraft=true when attachment deadID was already pruned from Inbox -> MUST return 409 draft_stale
	// (not 400 invalid_attachments) so mobile/web clients fall back cleanly to full payload.
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"`+cid+`","draftScopeKey":"`+scope+`","useCloudDraft":true,"draftRev":1}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || rec.Header().Get(HeaderMgyError) != ErrCodeDraftStale {
		t.Fatalf("expected 409 draft_stale for pruned cloud draft attachment, got %d hdr=%q body=%s",
			rec.Code, rec.Header().Get(HeaderMgyError), rec.Body.String())
	}
}
