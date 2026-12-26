package auth

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWave8_GuestShareAcquireConnTriggersLazyExpiryAndPurgeCallbacks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	st := NewGuestShareStore()
	defer st.Close()

	var clockMu sync.Mutex
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	})
	advance := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	var expiredCalls atomic.Int32
	var revokedCalls atomic.Int32
	st.SetCallbacks(
		func(sh *GuestShare) { expiredCalls.Add(1) },
		func(sh *GuestShare) { revokedCalls.Add(1) },
		nil,
	)

	sh, _, _, _, err := st.Create(CreateGuestShareParams{
		CascadeID: "cas-wave8-exp",
		TTL:       5 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Advance past ExpiresAt (still within grace window): AcquireConn must lazily transition
	// to Expired and fire onExpired once.
	advance(6 * time.Minute)
	if _, err := st.AcquireConn(sh.ShareID); err != ErrGuestShareExpired {
		t.Fatalf("AcquireConn past ExpiresAt err = %v, want ErrGuestShareExpired", err)
	}
	if expiredCalls.Load() != 1 {
		t.Fatalf("onExpired count = %d, want 1", expiredCalls.Load())
	}
	if cur, ok := st.GetByID(sh.ShareID); !ok || cur.Status != GuestShareStatusExpired {
		t.Fatalf("share after lazy expire = (%+v, %v), want status=expired", cur, ok)
	}

	// Advance past GraceExpiresAt: AcquireConn must lazily purge the share and fire onRevoked.
	advance(GuestShareGracePeriod + time.Minute)
	if _, err := st.AcquireConn(sh.ShareID); err != ErrGuestShareNotFound {
		t.Fatalf("AcquireConn past GraceExpiresAt err = %v, want ErrGuestShareNotFound", err)
	}
	if revokedCalls.Load() != 1 {
		t.Fatalf("onRevoked count = %d, want 1", revokedCalls.Load())
	}
	if _, ok := st.GetByID(sh.ShareID); ok {
		t.Fatal("share still present after lazy purge in AcquireConn")
	}
}
