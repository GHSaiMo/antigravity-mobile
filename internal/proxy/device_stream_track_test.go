package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProxy_DeviceStreamTrackingAndRefCount(t *testing.T) {
	p := &Proxy{}
	p.SetDeviceIDResolver(func(r *http.Request) string {
		return r.Header.Get("X-Test-Device")
	})

	req := httptest.NewRequest(http.MethodGet, "/gateway/stream?cascadeId=casc-1", nil)
	req.Header.Set("X-Test-Device", "dev-ios-1")
	if got := p.resolveDeviceID(req); got != "dev-ios-1" {
		t.Fatalf("resolveDeviceID = %q, want dev-ios-1", got)
	}

	if p.HasActiveDeviceStream("dev-ios-1", "casc-1") {
		t.Fatalf("expected no active stream initially")
	}

	// Two concurrent connections for the same (device, cascade)
	release1 := p.trackDeviceStream("dev-ios-1", "casc-1")
	release2 := p.trackDeviceStream("dev-ios-1", "casc-1")
	if !p.HasActiveDeviceStream("dev-ios-1", "casc-1") {
		t.Fatalf("expected active stream after tracking")
	}
	if p.HasActiveDeviceStream("dev-ios-1", "casc-2") || p.HasActiveDeviceStream("dev-ios-2", "casc-1") {
		t.Fatalf("unexpected active stream for unrelated device or cascade")
	}

	// Releasing first connection keeps refcount > 0
	release1()
	if !p.HasActiveDeviceStream("dev-ios-1", "casc-1") {
		t.Fatalf("expected active stream to remain true while second connection is open")
	}

	// Releasing second connection clears entry cleanly
	release2()
	if p.HasActiveDeviceStream("dev-ios-1", "casc-1") {
		t.Fatalf("expected active stream to clear after all connections close")
	}
}
