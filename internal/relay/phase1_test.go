package relay

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

func TestStreamListener_EnqueueBoundedWaitAndCancel(t *testing.T) {
	ln := NewStreamListener()
	defer ln.Close()

	// Fill the 64-slot accept queue completely using net.Pipe pairs.
	var queued []net.Conn
	defer func() {
		for _, c := range queued {
			_ = c.Close()
		}
	}()
	for i := 0; i < cap(ln.ch); i++ {
		c1, c2 := net.Pipe()
		queued = append(queued, c1, c2)
		if !ln.Enqueue(c1) {
			t.Fatalf("Enqueue %d/%d failed while buffer had space", i+1, cap(ln.ch))
		}
	}

	// 1. Canceled context must reject immediately without wedging and close the rejected conn.
	cCancel1, cCancel2 := net.Pipe()
	defer cCancel2.Close()
	ctxCanceled, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if ln.EnqueueContext(ctxCanceled, cCancel1) {
		t.Fatal("expected EnqueueContext on full queue with canceled ctx to return false")
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("canceled EnqueueContext took %v, expected immediate return", elapsed)
	}
	// Peer read should see EOF/closed because rejected conn was closed cleanly.
	_ = cCancel2.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	var buf [1]byte
	if _, err := cCancel2.Read(buf[:]); err == nil {
		t.Fatal("expected rejected conn peer to observe closure")
	}

	// 2. Bounded timeout context must return false once deadline elapses (never blocks forever).
	cTimed1, cTimed2 := net.Pipe()
	defer cTimed2.Close()
	ctxShort, cancelShort := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancelShort()
	start = time.Now()
	if ln.EnqueueContext(ctxShort, cTimed1) {
		t.Fatal("expected EnqueueContext on full queue with short timeout to return false")
	}
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Fatalf("timed EnqueueContext duration = %v, expected ~40ms bounded wait", elapsed)
	}
}

func TestServer_BackgroundSIDStatsSweeper(t *testing.T) {
	srv, err := NewServer(ServerConfig{
		SigningSecret:         "test-secret-key-for-sweeper-unit-test",
		ControlHosts:          []string{"relay.example.test"},
		AllowedSuffixes:       []string{".example.test"},
		SIDStatsSweepInterval: 25 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	// Seed an aged idle sidStats entry without ever calling /healthz.
	st := srv.getOrCreateSIDQuota("stale-sid-1", "stale-sid-1")
	st.lastActiveUnix.Store(time.Now().Add(-(sidQuotaIdleEvictWindow + time.Hour)).Unix())

	// Also seed an active recent sidStats entry that must NOT be evicted.
	active := srv.getOrCreateSIDQuota("active-sid-1", "active-sid-1")
	active.lastActiveUnix.Store(time.Now().Unix())

	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		srv.sidStatsMu.Lock()
		_, staleExists := srv.sidStats["stale-sid-1"]
		_, activeExists := srv.sidStats["active-sid-1"]
		srv.sidStatsMu.Unlock()
		if !staleExists && activeExists {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("expected background sweeper to evict stale sidStats entry without /healthz")
}

func TestRelay_ConcurrentAtomicDeadlinesAndRollingCounter(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	srv, err := NewServer(ServerConfig{
		SigningSecret:         "test-secret-key-for-race-unit-test",
		ControlHosts:          []string{"relay.example.test"},
		AllowedSuffixes:       []string{".example.test"},
		SIDStatsSweepInterval: -1, // disable background ticker for deterministic test
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	quota := srv.getOrCreateSIDQuota("race-sid", "race-sid")
	tc := &tunnelConn{slotID: "slot-1"}
	tc.active.Store(1)
	tracked := &trackedStreamConn{
		Conn:   c1,
		tc:     tc,
		quota:  quota,
		closed: make(chan struct{}),
	}
	defer tracked.Close()

	var wg sync.WaitGroup
	// Concurrent deadline setters & readers.
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if (id+j)%3 == 0 {
					_ = tracked.SetDeadline(time.Now().Add(time.Second))
				} else if (id+j)%3 == 1 {
					_ = tracked.SetReadDeadline(time.Now().Add(2 * time.Second))
				} else {
					_ = tracked.SetWriteDeadline(time.Time{})
				}
				_ = tracked.getReadDeadline()
				_ = tracked.getWriteDeadline()
			}
		}(i)
	}

	// Concurrent rolling 24h counter adds + syncThrottleState across hour rollover.
	base := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				now := base.Add(time.Duration(j/50) * time.Hour)
				sum := quota.daily.add(1024, now)
				quota.syncThrottleState(sum, now)
			}
		}(i)
	}
	wg.Wait()

	if got := quota.daily.sum(base.Add(3 * time.Hour)); got != 8*200*1024 {
		t.Fatalf("rolling24hCounter sum = %d, want %d", got, 8*200*1024)
	}
}
