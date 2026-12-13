package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestStreamSummariesOnce_NoStagingMapRaceAfterCommit(t *testing.T) {
	const entryCount = 500
	updates := make(map[string]interface{}, entryCount)
	ids := make([]string, entryCount)
	for i := 0; i < entryCount; i++ {
		id := fmt.Sprintf("33333333-3333-4444-8555-%012d", i)
		ids[i] = id
		updates[id] = map[string]interface{}{
			"summary":          fmt.Sprintf("Task %d", i),
			"stepCount":        1,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": "2026-12-12T01:00:00Z",
		}
	}
	framePayload, err := json.Marshal(map[string]interface{}{
		"updates": updates,
	})
	if err != nil {
		t.Fatalf("marshal frame: %v", err)
	}
	frame := encodeConnectEnvelope(framePayload)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries") {
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(frame)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	_, portStr, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	p := &Proxy{
		mediumClient: srv.Client(),
		streamClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			i := offset
			for {
				select {
				case <-stop:
					return
				default:
					p.summariesHub.deleteEntryReported(ids[i%entryCount])
					i++
				}
			}
		}(w * 17)
	}

	for gen := uint64(1); gen <= 15; gen++ {
		p.summariesHub.mu.Lock()
		p.summariesHub.port = port
		p.summariesHub.runGen = gen
		p.summariesHub.mu.Unlock()

		frames, supported := p.summariesHub.streamSummariesOnce(context.Background(), p, port, "tok", gen)
		if !supported || frames == 0 {
			t.Fatalf("gen %d: expected frames > 0 and supported=true, got frames=%d supported=%v", gen, frames, supported)
		}
	}

	close(stop)
	wg.Wait()
}
