package hub

import (
	"testing"

	"github.com/gorilla/websocket"
)

func TestHub_HasActiveDeviceConnection(t *testing.T) {
	h := &Hub{}
	if h.HasActiveDeviceConnection("dev-ios-1") {
		t.Fatalf("expected no active Hub device connection initially")
	}

	conn1 := &websocket.Conn{}
	conn2 := &websocket.Conn{}
	release1 := h.trackWSForDevice(conn1, "dev-ios-1")
	release2 := h.trackWSForDevice(conn2, "dev-ios-1")

	if !h.HasActiveDeviceConnection("dev-ios-1") {
		t.Fatalf("expected active Hub device connection after tracking WS")
	}
	if h.HasActiveDeviceConnection("dev-ios-2") || h.HasActiveDeviceConnection("") {
		t.Fatalf("unexpected active Hub device connection for unrelated or empty device")
	}

	release1()
	if !h.HasActiveDeviceConnection("dev-ios-1") {
		t.Fatalf("expected active Hub device connection to remain true while second WS is open")
	}

	release2()
	if h.HasActiveDeviceConnection("dev-ios-1") {
		t.Fatalf("expected active Hub device connection to clear after all WS close")
	}
}
