package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestAuthHandler_SetOnDevicePairedCallback(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	defer h.Close()

	type pairEvent struct {
		device PairedDevice
		total  int
	}
	ch := make(chan pairEvent, 2)
	h.SetOnDevicePaired(func(device PairedDevice, total int) {
		ch <- pairEvent{device: device, total: total}
	})

	sess, err := pm.GenerateSession(5 * time.Minute)
	if err != nil {
		t.Fatalf("GenerateSession: %v", err)
	}
	body, _ := json.Marshal(PairRequest{
		PairingCode: sess.Code,
		DeviceName:  "Pixel 8",
		Platform:    "android",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:41234"
	rec := httptest.NewRecorder()
	h.HandlePair(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}

	select {
	case ev := <-ch:
		if ev.device.DeviceName != "Pixel 8" || ev.device.Platform != "android" {
			t.Fatalf("unexpected device event: %+v", ev.device)
		}
		if ev.total != 1 {
			t.Fatalf("expected totalDevices=1, got %d", ev.total)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for onDevicePaired callback")
	}
}
