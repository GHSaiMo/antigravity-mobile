package auth

import (
	"testing"
	"time"
)

func TestRateLimiterAllow(t *testing.T) {
	l := NewRateLimiter()
	key := "pair:127.0.0.1"
	for i := 0; i < 3; i++ {
		if !l.Allow(key, 3, time.Minute) {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}
	if l.Allow(key, 3, time.Minute) {
		t.Fatal("4th request in window should be denied")
	}
}

func TestRateLimiterWindowExpiry(t *testing.T) {
	l := NewRateLimiter()
	key := "session:10.0.0.1"
	if !l.Allow(key, 1, 20*time.Millisecond) {
		t.Fatal("first should be allowed")
	}
	time.Sleep(30 * time.Millisecond)
	if !l.Allow(key, 1, 20*time.Millisecond) {
		t.Fatal("after window should be allowed again")
	}
}

func TestRateLimiterMaxEntriesCapacity(t *testing.T) {
	l := NewRateLimiter()
	defer l.Close()
	l.maxEntries = 10 // low limit for testing (10% eviction = 1 entry)

	// Add 10 distinct keys with staggered expiresAt so ordering is deterministic.
	for i := 0; i < 10; i++ {
		key := "ip:" + string(rune('a'+i))
		if !l.Allow(key, 10, time.Duration(10+i)*time.Second) {
			t.Fatalf("key %s should be allowed under capacity", key)
		}
	}

	// 11th key at capacity must evict oldest 10% (ip:a) instead of globally locking out new keys.
	if !l.Allow("ip:z_new", 10, time.Minute) {
		t.Fatal("new key at maxEntries should be allowed via oldest-10% eviction")
	}

	l.mu.Lock()
	count := len(l.buckets)
	_, oldestStillPresent := l.buckets["ip:a"]
	_, newestPresent := l.buckets["ip:z_new"]
	l.mu.Unlock()

	if count > l.maxEntries {
		t.Fatalf("bucket map exceeded maxEntries: got %d > %d", count, l.maxEntries)
	}
	if oldestStillPresent {
		t.Fatal("expected oldest key ip:a to be evicted")
	}
	if !newestPresent {
		t.Fatal("expected new key ip:z_new to be tracked")
	}

	// Existing newer keys within capacity should still be allowed if quota permits.
	if !l.Allow("ip:j", 10, time.Minute) {
		t.Fatal("existing key should still proceed")
	}

	// Rotating-key flood must keep memory bounded at <= maxEntries without global lockout.
	l2 := NewRateLimiter()
	defer l2.Close()
	l2.maxEntries = 20 // 10% eviction = 2 entries per sweep
	for i := 0; i < 100; i++ {
		key := "flood:" + string(rune('A'+(i%26))) + ":" + time.Duration(i).String()
		if !l2.Allow(key, 5, time.Minute) {
			t.Fatalf("flood key %d was unexpectedly locked out", i)
		}
		l2.mu.Lock()
		n := len(l2.buckets)
		l2.mu.Unlock()
		if n > l2.maxEntries {
			t.Fatalf("flood exceeded maxEntries: %d > %d", n, l2.maxEntries)
		}
	}
}

