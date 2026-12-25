package netutil

import (
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pires/go-proxyproto"
)

func TestAdaptiveListener_NoProxyHeader_HTTP(t *testing.T) {
	baseListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer baseListener.Close()

	adaptive := NewAdaptiveListener(baseListener)
	defer adaptive.Close()

	payload := "GET /healthz HTTP/1.1\r\nHost: localhost\r\n\r\n"

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := adaptive.Accept()
		if err != nil {
			t.Errorf("adaptive.Accept failed: %v", err)
			return
		}
		defer conn.Close()

		buf := make([]byte, 1024)
		n, err := conn.Read(buf)
		if err != nil && err != io.EOF {
			t.Errorf("read error: %v", err)
			return
		}

		received := string(buf[:n])
		if received != payload {
			t.Errorf("payload mismatch: expected %q, got %q", payload, received)
		}

		// RemoteAddr should be 127.0.0.1 (local client)
		if !strings.HasPrefix(conn.RemoteAddr().String(), "127.0.0.1:") {
			t.Errorf("expected 127.0.0.1 remote addr, got %s", conn.RemoteAddr().String())
		}
	}()

	clientConn, err := net.Dial("tcp", baseListener.Addr().String())
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer clientConn.Close()

	if _, err := clientConn.Write([]byte(payload)); err != nil {
		t.Fatalf("failed to write: %v", err)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("test timed out")
	}
}

func TestAdaptiveListener_NoProxyHeader_TLS(t *testing.T) {
	baseListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer baseListener.Close()

	adaptive := NewAdaptiveListener(baseListener)
	defer adaptive.Close()

	// Simulated TLS ClientHello header (0x16, 0x03, 0x03 ...)
	tlsPayload := []byte{0x16, 0x03, 0x03, 0x00, 0x05, 0x01, 0x02, 0x03, 0x04, 0x05}

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := adaptive.Accept()
		if err != nil {
			t.Errorf("adaptive.Accept failed: %v", err)
			return
		}
		defer conn.Close()

		buf := make([]byte, 64)
		n, err := conn.Read(buf)
		if err != nil && err != io.EOF {
			t.Errorf("read error: %v", err)
			return
		}

		if !bytes.Equal(buf[:n], tlsPayload) {
			t.Errorf("TLS payload mismatch: expected %x, got %x", tlsPayload, buf[:n])
		}
	}()

	clientConn, err := net.Dial("tcp", baseListener.Addr().String())
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer clientConn.Close()

	if _, err := clientConn.Write(tlsPayload); err != nil {
		t.Fatalf("failed to write: %v", err)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("test timed out")
	}
}

func TestAdaptiveListener_ProxyV1(t *testing.T) {
	baseListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer baseListener.Close()

	adaptive := NewAdaptiveListener(baseListener)
	defer adaptive.Close()

	proxyHeader := "PROXY TCP4 117.136.12.34 124.222.226.143 45123 58900\r\n"
	appPayload := "GET /api/v1/auth/session HTTP/1.1\r\nHost: agy.jiuge.space\r\n\r\n"

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := adaptive.Accept()
		if err != nil {
			t.Errorf("adaptive.Accept failed: %v", err)
			return
		}
		defer conn.Close()

		// Verify that RemoteAddr is rewritten to 117.136.12.34:45123
		if conn.RemoteAddr().String() != "117.136.12.34:45123" {
			t.Errorf("expected remote addr 117.136.12.34:45123, got %s", conn.RemoteAddr().String())
		}

		// Verify that the proxy header was consumed and only appPayload is read
		buf := make([]byte, 1024)
		n, err := conn.Read(buf)
		if err != nil && err != io.EOF {
			t.Errorf("read error: %v", err)
			return
		}

		if string(buf[:n]) != appPayload {
			t.Errorf("expected app payload %q, got %q", appPayload, string(buf[:n]))
		}
	}()

	clientConn, err := net.Dial("tcp", baseListener.Addr().String())
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer clientConn.Close()

	if _, err := clientConn.Write([]byte(proxyHeader + appPayload)); err != nil {
		t.Fatalf("failed to write: %v", err)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("test timed out")
	}
}

func TestAdaptiveListener_ProxyV2(t *testing.T) {
	baseListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer baseListener.Close()

	adaptive := NewAdaptiveListener(baseListener)
	defer adaptive.Close()

	// Build a valid PROXY protocol v2 binary header
	srcAddr, err := net.ResolveTCPAddr("tcp4", "117.136.88.99:54321")
	if err != nil {
		t.Fatal(err)
	}
	dstAddr, err := net.ResolveTCPAddr("tcp4", "124.222.226.143:58900")
	if err != nil {
		t.Fatal(err)
	}

	header := proxyproto.HeaderProxyFromAddrs(2, srcAddr, dstAddr)
	headerBytes, err := header.Format()
	if err != nil {
		t.Fatalf("failed to format v2 header: %v", err)
	}

	appPayload := []byte("Antigravity Mobile TLS payload")

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := adaptive.Accept()
		if err != nil {
			t.Errorf("adaptive.Accept failed: %v", err)
			return
		}
		defer conn.Close()

		if conn.RemoteAddr().String() != "117.136.88.99:54321" {
			t.Errorf("expected remote addr 117.136.88.99:54321, got %s", conn.RemoteAddr().String())
		}

		buf := make([]byte, 1024)
		n, err := conn.Read(buf)
		if err != nil && err != io.EOF {
			t.Errorf("read error: %v", err)
			return
		}

		if !bytes.Equal(buf[:n], appPayload) {
			t.Errorf("expected payload %s, got %s", appPayload, buf[:n])
		}
	}()

	clientConn, err := net.Dial("tcp", baseListener.Addr().String())
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer clientConn.Close()

	packet := append(headerBytes, appPayload...)
	if _, err := clientConn.Write(packet); err != nil {
		t.Fatalf("failed to write: %v", err)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("test timed out")
	}
}

// A non-loopback peer must not be able to forge its source address with a PROXY header.
func TestIsLoopbackPeer(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:5000": true, "[::1]:5000": true,
		"192.168.1.9:5000": false, "8.8.8.8:1": false,
	} {
		a, _ := net.ResolveTCPAddr("tcp", addr)
		if got := isLoopbackPeer(a); got != want {
			t.Errorf("isLoopbackPeer(%s)=%v want %v", addr, got, want)
		}
	}
	if isLoopbackPeer(nil) {
		t.Error("nil must not be loopback")
	}
}

func TestAdaptiveListener_StalledClientDoesNotBlockAccept(t *testing.T) {
	baseListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer baseListener.Close()

	adaptive := NewAdaptiveListener(baseListener)
	defer adaptive.Close()

	payload := []byte("GET /healthz HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n")
	normalDone := make(chan error, 1)

	go func() {
		for i := 0; i < 2; i++ {
			conn, err := adaptive.Accept()
			if err != nil {
				normalDone <- err
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
				buf := make([]byte, 128)
				n, err := c.Read(buf)
				if err == nil && bytes.Equal(buf[:n], payload) {
					normalDone <- nil
				}
			}(conn)
		}
	}()

	// 1. Connect a stalled client that never sends a byte.
	stalled, err := net.Dial("tcp", baseListener.Addr().String())
	if err != nil {
		t.Fatalf("failed to dial stalled client: %v", err)
	}
	defer stalled.Close()

	// 2. Immediately connect a normal HTTP client; it must not wait behind the 3s sniff timeout.
	start := time.Now()
	normal, err := net.Dial("tcp", baseListener.Addr().String())
	if err != nil {
		t.Fatalf("failed to dial normal client: %v", err)
	}
	defer normal.Close()
	if _, err := normal.Write(payload); err != nil {
		t.Fatalf("failed to write payload: %v", err)
	}

	select {
	case err := <-normalDone:
		if err != nil {
			t.Fatalf("unexpected accept/read error: %v", err)
		}
		if elapsed := time.Since(start); elapsed > 600*time.Millisecond {
			t.Errorf("normal connection was head-of-line blocked for %v", elapsed)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("normal client timed out waiting behind stalled client")
	}
}

func TestAdaptiveListener_MalformedProxyHeaderFailsClosed(t *testing.T) {
	baseListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer baseListener.Close()

	adaptive := NewAdaptiveListener(baseListener)
	defer adaptive.Close()

	readErrCh := make(chan error, 1)
	go func() {
		conn, err := adaptive.Accept()
		if err != nil {
			readErrCh <- err
			return
		}
		defer conn.Close()
		buf := make([]byte, 128)
		_, err = conn.Read(buf)
		readErrCh <- err
	}()

	client, err := net.Dial("tcp", baseListener.Addr().String())
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer client.Close()
	_, _ = client.Write([]byte("PROXY INVALID HEADER\r\nGET / HTTP/1.1\r\n\r\n"))

	select {
	case err := <-readErrCh:
		if err == nil {
			t.Fatal("expected malformed PROXY header from loopback to fail closed on Read, got nil error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for malformed PROXY header failure")
	}
}

func TestAdaptiveConn_ConcurrentSetReadDeadlineWithSniffPreservesDeadline(t *testing.T) {
	baseListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer baseListener.Close()

	adaptive := NewAdaptiveListener(baseListener)
	defer adaptive.Close()

	for i := 0; i < 8; i++ {
		client, err := net.Dial("tcp", baseListener.Addr().String())
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		srvConn, err := adaptive.Accept()
		if err != nil {
			_ = client.Close()
			t.Fatalf("accept %d: %v", i, err)
		}
		// Write a plain HTTP first line so sniff() finishes cleanly via ErrNoProxyProtocol,
		// then leave the socket open to verify a short read deadline is preserved.
		_, _ = client.Write([]byte("GET / HTTP/1.1\r\n"))

		deadline := time.Now().Add(80 * time.Millisecond)
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = srvConn.SetReadDeadline(deadline)
		}()
		buf := make([]byte, 64)
		_, _ = srvConn.Read(buf)
		<-done

		// Subsequent read with no more data MUST hit the deadline, not block forever.
		start := time.Now()
		_, readErr := srvConn.Read(buf)
		elapsed := time.Since(start)
		_ = srvConn.Close()
		_ = client.Close()
		if readErr == nil {
			t.Fatalf("iter %d: expected timeout error, got nil", i)
		}
		if elapsed > 1*time.Second {
			t.Fatalf("iter %d: read deadline appears cleared (took %v)", i, elapsed)
		}
	}
}

func TestAdaptiveConn_SetReadDeadlineUnblocksInFlightSniff(t *testing.T) {
	baseListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer baseListener.Close()

	adaptive := NewAdaptiveListener(baseListener)
	adaptive.HeaderTimeout = 5 * time.Second
	defer adaptive.Close()

	client, err := net.Dial("tcp", baseListener.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer client.Close()

	srvConn, err := adaptive.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer srvConn.Close()

	readErrCh := make(chan error, 1)
	start := time.Now()
	go func() {
		buf := make([]byte, 32)
		_, rerr := srvConn.Read(buf)
		readErrCh <- rerr
	}()

	// Let sniff() enter proxyproto.Read, then apply an immediate past deadline (like http.Server shutdown).
	time.Sleep(50 * time.Millisecond)
	_ = srvConn.SetReadDeadline(time.Now())

	select {
	case rerr := <-readErrCh:
		if rerr == nil {
			t.Fatal("expected timeout error from interrupted sniff, got nil")
		}
		if elapsed := time.Since(start); elapsed > 1*time.Second {
			t.Fatalf("SetReadDeadline did not unblock in-flight sniff promptly (took %v)", elapsed)
		}
	case <-time.After(1500 * time.Millisecond):
		t.Fatal("in-flight sniff ignored earlier SetReadDeadline and blocked toward 5s HeaderTimeout")
	}
}
