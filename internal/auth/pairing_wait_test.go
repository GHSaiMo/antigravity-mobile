package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPairingManager_WaitSessionLifecycle(t *testing.T) {
	t.Run("wakes immediately on MarkSessionPaired and preserves outcome for late waiters", func(t *testing.T) {
		pm := NewPairingManager()
		sess, err := pm.GenerateSession(5 * time.Second)
		if err != nil {
			t.Fatalf("GenerateSession: %v", err)
		}
		if !strings.HasPrefix(sess.SessionID, "ps_") || len(sess.SessionID) < 16 {
			t.Fatalf("unexpected SessionID format: %q", sess.SessionID)
		}
		if sess.SessionID == sess.Code {
			t.Fatalf("SessionID must not equal secret pairing code")
		}

		done := make(chan PairingSessionOutcome, 1)
		go func() {
			out, ok := pm.WaitSession(context.Background(), sess.SessionID)
			if !ok {
				t.Errorf("expected session to be found")
				return
			}
			done <- out
		}()

		time.Sleep(25 * time.Millisecond)
		consumed, ok := pm.ValidateAndConsumeSession(sess.Code)
		if !ok || consumed == nil || consumed.SessionID != sess.SessionID {
			t.Fatalf("ValidateAndConsumeSession failed: ok=%v consumed=%+v", ok, consumed)
		}
		// Replay must fail immediately.
		if _, replayOK := pm.ValidateAndConsumeSession(sess.Code); replayOK {
			t.Fatalf("expected second consume of same code to fail")
		}

		now := time.Now().UTC().Truncate(time.Second)
		pm.MarkSessionPaired(consumed.SessionID, PairedDeviceSummary{
			DeviceID:   "dev_112233445566",
			DeviceName: "Test Phone",
			Platform:   "ios",
			PairedAt:   now,
			E2EEReady:  true,
		})

		select {
		case out := <-done:
			if out.Status != PairingStatusPaired || out.Device == nil || out.Device.DeviceID != "dev_112233445566" || !out.Device.E2EEReady {
				t.Fatalf("unexpected outcome: %+v", out)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("WaitSession did not wake after MarkSessionPaired")
		}

		// Late waiter calling after pairing completed gets immediate result.
		late, found := pm.WaitSession(context.Background(), sess.SessionID)
		if !found || late.Status != PairingStatusPaired || late.Device == nil || late.Device.DeviceID != "dev_112233445566" {
			t.Fatalf("unexpected late WaitSession outcome: found=%v out=%+v", found, late)
		}
	})

	t.Run("returns expired when session TTL elapses or MarkSessionExpired is called", func(t *testing.T) {
		pm := NewPairingManager()
		sess, err := pm.GenerateSession(40 * time.Millisecond)
		if err != nil {
			t.Fatalf("GenerateSession: %v", err)
		}
		out, found := pm.WaitSession(context.Background(), sess.SessionID)
		if !found || out.Status != PairingStatusExpired {
			t.Fatalf("expected expired outcome, got found=%v out=%+v", found, out)
		}

		sess2, err := pm.GenerateSession(10 * time.Second)
		if err != nil {
			t.Fatalf("GenerateSession 2: %v", err)
		}
		go func() {
			time.Sleep(20 * time.Millisecond)
			pm.MarkSessionExpired(sess2.SessionID)
		}()
		out2, found2 := pm.WaitSession(context.Background(), sess2.SessionID)
		if !found2 || out2.Status != PairingStatusExpired {
			t.Fatalf("expected MarkSessionExpired to wake with expired, got found=%v out=%+v", found2, out2)
		}

		sess3, err := pm.GenerateSession(10 * time.Second)
		if err != nil {
			t.Fatalf("GenerateSession 3: %v", err)
		}
		go func() {
			time.Sleep(20 * time.Millisecond)
			pm.MarkSessionFailed(sess3.SessionID)
		}()
		out3, found3 := pm.WaitSession(context.Background(), sess3.SessionID)
		if !found3 || out3.Status != PairingStatusFailed {
			t.Fatalf("expected MarkSessionFailed to wake with failed, got found=%v out=%+v", found3, out3)
		}
	})

	t.Run("returns pending when context times out before expiry and false for unknown id", func(t *testing.T) {
		pm := NewPairingManager()
		if _, found := pm.WaitSession(context.Background(), "ps_does_not_exist"); found {
			t.Fatalf("expected unknown session to return found=false")
		}

		sess, err := pm.GenerateSession(10 * time.Second)
		if err != nil {
			t.Fatalf("GenerateSession: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Millisecond)
		defer cancel()
		out, found := pm.WaitSession(ctx, sess.SessionID)
		if !found || out.Status != PairingStatusPending {
			t.Fatalf("expected pending on context timeout, got found=%v out=%+v", found, out)
		}
	})

	t.Run("does not expire an in-flight consumed session while persistence finishes past TTL", func(t *testing.T) {
		pm := NewPairingManager()
		sess, err := pm.GenerateSession(50 * time.Millisecond)
		if err != nil {
			t.Fatalf("GenerateSession: %v", err)
		}

		waitCh := make(chan PairingSessionOutcome, 1)
		go func() {
			out, found := pm.WaitSession(context.Background(), sess.SessionID)
			if !found {
				t.Errorf("WaitSession returned found=false")
				return
			}
			waitCh <- out
		}()

		time.Sleep(15 * time.Millisecond)
		consumed, ok := pm.ValidateAndConsumeSession(sess.Code)
		if !ok || consumed == nil {
			t.Fatalf("expected valid consume before TTL")
		}

		// Wait past original 50ms expiry while simulating slow credential persistence.
		time.Sleep(80 * time.Millisecond)
		pm.CleanupExpired()

		pm.MarkSessionPaired(consumed.SessionID, PairedDeviceSummary{
			DeviceID:   "dev_slow_save",
			DeviceName: "Slow Save Phone",
			Platform:   "ios",
			PairedAt:   time.Now().UTC(),
		})

		select {
		case out := <-waitCh:
			if out.Status != PairingStatusPaired || out.Device == nil || out.Device.DeviceID != "dev_slow_save" {
				t.Fatalf("expected paired outcome despite TTL passing mid-save, got %+v", out)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("WaitSession did not complete after MarkSessionPaired")
		}
	})

	t.Run("WaitSession at maxTrackedSessions does not evict a valid pending session", func(t *testing.T) {
		pm := NewPairingManager()
		var first *PairingSession
		for i := 0; i < maxTrackedSessions; i++ {
			s, err := pm.GenerateSession(5 * time.Minute)
			if err != nil {
				t.Fatalf("GenerateSession #%d: %v", i, err)
			}
			if i == 0 {
				first = s
			}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		out, found := pm.WaitSession(ctx, first.SessionID)
		if !found || out.Status != PairingStatusPending {
			t.Fatalf("WaitSession at capacity must not evict live session: found=%v out=%+v", found, out)
		}
		if _, ok := pm.ValidateAndConsumeSession(first.Code); !ok {
			t.Fatalf("oldest live pairing code should remain valid after WaitSession at capacity")
		}
	})

	t.Run("legacy ValidateAndConsume clears consuming state and does not pin capacity", func(t *testing.T) {
		pm := NewPairingManager()
		for i := 0; i < maxTrackedSessions+16; i++ {
			s, err := pm.GenerateSession(5 * time.Minute)
			if err != nil {
				t.Fatalf("GenerateSession #%d: %v", i, err)
			}
			if !pm.ValidateAndConsume(s.Code) {
				t.Fatalf("ValidateAndConsume #%d returned false", i)
			}
		}
		pm.mu.Lock()
		tracked := len(pm.byID)
		pm.mu.Unlock()
		if tracked != 0 {
			t.Fatalf("legacy ValidateAndConsume left %d tracked records pinned in byID", tracked)
		}
	})
}

func TestAuthHandler_DeleteDeviceDistinguishesNotFoundFromWriteError(t *testing.T) {
	resetAuthSaltCacheForTest()
	t.Cleanup(resetAuthSaltCacheForTest)

	tmpDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "adm_del_test")

	storePath := filepath.Join(tmpDir, "auth_store.json")
	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	if err := store.AddDevice(PairedDevice{DeviceID: "dev_present", DeviceName: "Phone", Platform: "ios"}); err != nil {
		t.Fatal(err)
	}

	handler := NewAuthHandler(store, NewPairingManager(), "127.0.0.1", 58900, false)
	defer handler.Close()

	// Missing device -> 404
	req404 := httptest.NewRequest(http.MethodDelete, "/api/v1/devices/dev_missing", nil)
	req404.RemoteAddr = "127.0.0.1:42000"
	req404.Header.Set("Authorization", "Bearer adm_del_test")
	rec404 := httptest.NewRecorder()
	handler.HandleDevices(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("missing device status = %d, want 404 (%s)", rec404.Code, rec404.Body.String())
	}

	// Point store.filePath to a directory so persistSnapshot fails deterministically -> must return 500, NOT 404.
	store.mu.Lock()
	store.filePath = tmpDir
	store.mu.Unlock()

	req500 := httptest.NewRequest(http.MethodDelete, "/api/v1/devices/dev_present", nil)
	req500.RemoteAddr = "127.0.0.1:42001"
	req500.Header.Set("Authorization", "Bearer adm_del_test")
	rec500 := httptest.NewRecorder()
	handler.HandleDevices(rec500, req500)
	if rec500.Code != http.StatusInternalServerError {
		t.Fatalf("failed persistence delete status = %d, want 500 (%s)", rec500.Code, rec500.Body.String())
	}
}

func TestAuthHandler_QuietSessionAndWaitCompletion(t *testing.T) {
	resetAuthSaltCacheForTest()
	t.Cleanup(resetAuthSaltCacheForTest)

	tmpDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "adm_test_pair_wait_tok")

	store, err := NewAuthStore(filepath.Join(tmpDir, "auth_store.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	pm := NewPairingManager()
	handler := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	defer handler.Close()

	// 1. POST /api/v1/auth/session?quiet=1 returns session_id + endpoints and skips gateway QR print.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session?quiet=1", nil)
	req.RemoteAddr = "127.0.0.1:41234"
	req.Header.Set("Authorization", "Bearer adm_test_pair_wait_tok")
	rec := httptest.NewRecorder()
	handler.HandleNewPairingSession(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleNewPairingSession HTTP %d: %s", rec.Code, rec.Body.String())
	}
	var sessResp struct {
		SessionID string         `json:"session_id"`
		Code      string         `json:"code"`
		URI       string         `json:"uri"`
		ExpiresAt time.Time      `json:"expires_at"`
		Endpoints []EndpointInfo `json:"endpoints"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sessResp); err != nil {
		t.Fatalf("decode session resp: %v", err)
	}
	if !strings.HasPrefix(sessResp.SessionID, "ps_") || sessResp.Code == "" || sessResp.URI == "" {
		t.Fatalf("missing session fields: %+v", sessResp)
	}

	// 2. Start WaitPairingSession concurrently and complete pairing via HandlePair.
	waitCh := make(chan PairingSessionOutcome, 1)
	go func() {
		out, found := handler.WaitPairingSession(context.Background(), sessResp.SessionID)
		if !found {
			t.Errorf("WaitPairingSession returned found=false")
			return
		}
		waitCh <- out
	}()

	time.Sleep(20 * time.Millisecond)
	pairBody, _ := json.Marshal(PairRequest{
		PairingCode: sessResp.Code,
		DeviceName:  "Pixel 9",
		Platform:    "android",
	})
	pairReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(pairBody))
	pairReq.RemoteAddr = "192.168.1.55:51000"
	pairRec := httptest.NewRecorder()
	handler.HandlePair(pairRec, pairReq)
	if pairRec.Code != http.StatusOK {
		t.Fatalf("HandlePair HTTP %d: %s", pairRec.Code, pairRec.Body.String())
	}

	select {
	case out := <-waitCh:
		if out.Status != PairingStatusPaired || out.Device == nil {
			t.Fatalf("expected paired outcome, got %+v", out)
		}
		if out.Device.DeviceName != "Pixel 9" || out.Device.Platform != "android" || out.Device.DeviceID == "" {
			t.Fatalf("unexpected paired device summary: %+v", out.Device)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("WaitPairingSession did not complete after HandlePair")
	}

	// 3. Verify PairFromEncryptedPayload (E2EE pairing path) also wakes WaitPairingSession.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", strings.NewReader(`{"quiet":true}`))
	req2.RemoteAddr = "127.0.0.1:41235"
	req2.Header.Set("Authorization", "Bearer adm_test_pair_wait_tok")
	rec2 := httptest.NewRecorder()
	handler.HandleNewPairingSession(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("HandleNewPairingSession #2 HTTP %d: %s", rec2.Code, rec2.Body.String())
	}
	var sessResp2 struct {
		SessionID string `json:"session_id"`
		Code      string `json:"code"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &sessResp2)

	e2eeReqBody, _ := json.Marshal(PairRequest{
		PairingCode: sessResp2.Code,
		DeviceName:  "iPhone Relay",
		Platform:    "ios",
	})
	e2eeHTTPReq := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	e2eeHTTPReq.RemoteAddr = "127.0.0.1:52000"
	_, devID, status, pErr := handler.PairFromEncryptedPayload(e2eeReqBody, "", e2eeHTTPReq)
	if pErr != nil || status != http.StatusOK || devID == "" {
		t.Fatalf("PairFromEncryptedPayload failed: status=%d devID=%q err=%v", status, devID, pErr)
	}
	out2, found2 := handler.WaitPairingSession(context.Background(), sessResp2.SessionID)
	if !found2 || out2.Status != PairingStatusPaired || out2.Device == nil || out2.Device.DeviceID != devID {
		t.Fatalf("expected E2EE pair to complete WaitPairingSession, got found=%v out=%+v", found2, out2)
	}
}
