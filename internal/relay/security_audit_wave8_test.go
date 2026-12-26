package relay

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

func TestWave8_PoolProviderStopDuringStartDoesNotLeakOrRace(t *testing.T) {
	probeStarted := make(chan struct{}, 2)
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case probeStarted <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer slowSrv.Close()

	var endpointChangedAfterStop atomic.Bool
	var stopped atomic.Bool

	wsEndpoint := "ws" + slowSrv.URL[len("http"):] + "/_relay/connect"
	healthURL := slowSrv.URL + "/healthz"
	p, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{ID: "slow-1", Endpoint: wsEndpoint, HealthURL: healthURL, URL: "https://r-1111aaaa.example", Subdomain: "r-1111aaaa.example", Token: "tok-1"},
			{ID: "slow-2", Endpoint: wsEndpoint, HealthURL: healthURL, URL: "https://r-2222bbbb.example", Subdomain: "r-2222bbbb.example", Token: "tok-2"},
		},
		LocalAddr: "127.0.0.1:1",
		OnEndpointChanged: func(node NodeConfig) {
			if stopped.Load() {
				endpointChangedAfterStop.Store(true)
			}
		},
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}

	startErrCh := make(chan error, 1)
	go func() {
		startErrCh <- p.Start(context.Background())
	}()

	select {
	case <-probeStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for selectFastestNode probe to start")
	}

	stopped.Store(true)
	p.Stop()

	select {
	case err := <-startErrCh:
		if err == nil {
			t.Fatal("expected Start to return cancellation error when Stop raced during initial probe")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Start did not return after concurrent Stop")
	}

	if endpointChangedAfterStop.Load() {
		t.Fatal("OnEndpointChanged fired after Stop() completed")
	}
}

func TestWave8_ClientStartStopRestartNoDoneRace(t *testing.T) {
	deadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer deadSrv.Close()

	wsEndpoint := "ws" + deadSrv.URL[len("http"):] + "/_relay/connect"
	c, err := NewClient(ClientConfig{
		RelayEndpoint: wsEndpoint,
		Token:         "tok-restart",
		LocalAddr:     "127.0.0.1:1",
		PublicURL:     "https://r-deadbeef.example",
		Subdomain:     "r-deadbeef.example",
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	for i := 0; i < 5; i++ {
		if err := c.Start(context.Background()); err != nil {
			t.Fatalf("cycle %d Start: %v", i, err)
		}
		time.Sleep(15 * time.Millisecond)
		c.Stop()
	}
}

func TestWave8_PipeStreamToTCPPooledCopyRoundTrip(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = io.Copy(conn, conn)
	}()

	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	srvSess, err := yamux.Server(c1, defaultYamuxConfig())
	if err != nil {
		t.Fatalf("yamux.Server: %v", err)
	}
	defer srvSess.Close()

	cliSess, err := yamux.Client(c2, defaultYamuxConfig())
	if err != nil {
		t.Fatalf("yamux.Client: %v", err)
	}
	defer cliSess.Close()

	pipeDone := make(chan struct{})
	go func() {
		defer close(pipeDone)
		st, err := cliSess.AcceptStream()
		if err != nil {
			return
		}
		pipeStreamToTCP(context.Background(), st, ln.Addr().String())
	}()

	stream, err := srvSess.OpenStream()
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}

	payload := bytes.Repeat([]byte("multigravity-pooled-stream-payload-0123456789"), 2048) // ~90 KiB (> 32 KiB pool buf)
	errCh := make(chan error, 1)
	go func() {
		_, wErr := stream.Write(payload)
		errCh <- wErr
	}()
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(stream, got); err != nil {
		t.Fatalf("ReadFull: %v", err)
	}
	if wErr := <-errCh; wErr != nil {
		t.Fatalf("Write: %v", wErr)
	}
	_ = stream.Close()
	<-pipeDone

	if !bytes.Equal(got, payload) {
		t.Fatalf("round-trip payload mismatch (len=%d vs %d)", len(got), len(payload))
	}
}
