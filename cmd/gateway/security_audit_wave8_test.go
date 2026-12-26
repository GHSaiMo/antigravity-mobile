package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
)

func TestWave8_ResolvePairedStreamDeviceIDDoesNotConsumeWSTicket(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)

	const devID = "dev_ios_ticket_repeatable"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   devID,
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken("tok_wave8_ticket_secret"),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	ticket, err := authStore.IssueWSTicket(devID)
	if err != nil {
		t.Fatalf("IssueWSTicket: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/gateway/events?ticket="+ticket, nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.DeviceContextKey, &auth.PairedDevice{
		DeviceID: "lan-192.168.50.88",
	}))

	// Simulates Hub.WrapHandler (rejectUnpairedLANRestrictedRoute) calling DeviceIDResolver first,
	// followed by Hub.HandleEvents / bridgeWSToNode calling DeviceIDResolver again for WS tracking.
	if got1 := resolvePairedStreamDeviceID(req, authStore); got1 != devID {
		t.Fatalf("first resolvePairedStreamDeviceID = %q, want %q", got1, devID)
	}
	if got2 := resolvePairedStreamDeviceID(req, authStore); got2 != devID {
		t.Fatalf("second resolvePairedStreamDeviceID = %q, want %q (ticket was prematurely consumed)", got2, devID)
	}
	if peeked, ok := authStore.PeekWSTicketDevice(ticket); !ok || peeked != devID {
		t.Fatalf("PeekWSTicketDevice after resolves = (%q, %v), want (%q, true)", peeked, ok, devID)
	}

	// After device revocation, PeekWSTicketDevice must refuse the ticket and fall back cleanly.
	if err := authStore.RemoveDevice(devID); err != nil {
		t.Fatalf("RemoveDevice(%q): %v", devID, err)
	}
	if gotRevoked := resolvePairedStreamDeviceID(req, authStore); gotRevoked != "lan-192.168.50.88" {
		t.Fatalf("resolvePairedStreamDeviceID after revocation = %q, want synthetic lan fallback", gotRevoked)
	}
}
