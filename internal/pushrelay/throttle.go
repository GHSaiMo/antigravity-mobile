package pushrelay

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	tokenThrottleMaxEntries   = 2000
	tokenRoutineUpdateMin     = 45 * time.Second
	tokenIdenticalStateTTL    = 180 * time.Second
	bgDedupWindow             = 2 * time.Second
	tokenBurstWindow          = 10 * time.Second
	tokenHourWindow           = time.Hour
	tokenEntryIdleEvict       = 5 * time.Minute
	tokenMaxBurstPerWindow    = 12
	alertMaxBurstPerWindow    = 8
	tokenRoutineMaxPerHour    = 60
	tokenCriticalMaxPerHour   = 120
	tokenEndMaxPerHour        = 120
	alertMaxPerHour           = 120
	bgMaxPerHour              = 120

	ipThrottleMaxEntries     = 4096
	ipWindow                 = 10 * time.Second
	ipEntryIdleEvict         = 60 * time.Second
	ipGlobalAbuseMaxPerWin   = 160
	ipCriticalMaxPerWin      = 60
	ipRoutineMaxPerWin       = 40

	relayBurstRetryAfterSec  = 15
	relayHourlyRetryAfterSec = 60
)

type throttleAction string

const (
	actionAllow     throttleAction = "allow"
	actionCoalesce  throttleAction = "coalesce"
	actionRateLimit throttleAction = "ratelimit"
)

type throttleDecision struct {
	Action     throttleAction
	Reason     string
	RetryAfter int
}

type ipBucketEntry struct {
	key           string
	windowStartAt time.Time
	lastSeenAt    time.Time
	count         int
	elem          *list.Element
}

type tokenThrottleEntry struct {
	key               string
	lastSeenAt        time.Time
	windowStartAt     time.Time
	alertCount        int
	bgCount           int
	criticalCount     int
	endCount          int
	routineBurstCount int

	hourWindowStartAt time.Time
	alertHourCount    int
	bgHourCount       int
	criticalHourCount int
	endHourCount      int
	routineHourCount  int

	lastRoutineAt    time.Time
	lastRoutineSig   string
	lastRoutineSigAt time.Time
	lastBgSig        string
	lastBgAt         time.Time

	elem *list.Element
}

type throttleStore struct {
	mu      sync.Mutex
	nowFunc func() time.Time

	ipEntries map[string]*ipBucketEntry
	ipOrder   *list.List

	tokenEntries map[string]*tokenThrottleEntry
	tokenOrder   *list.List
}

func newThrottleStore(nowFunc func() time.Time) *throttleStore {
	if nowFunc == nil {
		nowFunc = time.Now
	}
	return &throttleStore{
		nowFunc:      nowFunc,
		ipEntries:    make(map[string]*ipBucketEntry),
		ipOrder:      list.New(),
		tokenEntries: make(map[string]*tokenThrottleEntry),
		tokenOrder:   list.New(),
	}
}

func (s *throttleStore) now() time.Time {
	if s.nowFunc != nil {
		return s.nowFunc()
	}
	return time.Now()
}

// normalizeThrottleIP canonicalizes IPv4/IPv6 client addresses and groups IPv6 clients
// by /64 prefix so a single IPv6 /64 allocation cannot multiply per-IP rate-limit buckets.
func normalizeThrottleIP(raw string) string {
	s := strings.TrimSpace(strings.Trim(raw, "[]"))
	if s == "" {
		return "unknown"
	}
	if addr, err := netip.ParseAddr(s); err == nil {
		addr = addr.Unmap()
		if addr.Is6() {
			return netip.PrefixFrom(addr, 64).Masked().String()
		}
		return addr.String()
	}
	if len(s) > 64 {
		return s[:64]
	}
	return s
}

func (s *throttleStore) checkIPBucket(clientIP, bucket string, maxPerWindow int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	ipPart := normalizeThrottleIP(clientIP)
	key := bucket + ":" + ipPart

	entry, ok := s.ipEntries[key]
	if !ok {
		s.evictIPLocked(now)
		entry = &ipBucketEntry{
			key:           key,
			windowStartAt: now,
			lastSeenAt:    now,
		}
		entry.elem = s.ipOrder.PushBack(entry)
		s.ipEntries[key] = entry
	} else {
		if now.Sub(entry.windowStartAt) >= ipWindow {
			entry.windowStartAt = now
			entry.count = 0
		}
		entry.lastSeenAt = now
		s.ipOrder.MoveToBack(entry.elem)
	}
	entry.count++
	return entry.count <= maxPerWindow
}

func (s *throttleStore) evictIPLocked(now time.Time) {
	if len(s.ipEntries) < ipThrottleMaxEntries {
		return
	}
	for elem := s.ipOrder.Front(); elem != nil && len(s.ipEntries) >= ipThrottleMaxEntries; {
		next := elem.Next()
		ent := elem.Value.(*ipBucketEntry)
		if now.Sub(ent.lastSeenAt) > ipEntryIdleEvict {
			s.ipOrder.Remove(elem)
			delete(s.ipEntries, ent.key)
		} else {
			break
		}
		elem = next
	}
	for len(s.ipEntries) >= ipThrottleMaxEntries {
		front := s.ipOrder.Front()
		if front == nil {
			break
		}
		ent := front.Value.(*ipBucketEntry)
		s.ipOrder.Remove(front)
		delete(s.ipEntries, ent.key)
	}
}

func tokenThrottleKey(kind, rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return kind + ":" + hex.EncodeToString(sum[:])
}

func (s *throttleStore) checkToken(kind, rawToken, event, priority, dedupSig string) throttleDecision {
	if dedupSig != "" {
		sum := sha256.Sum256([]byte(dedupSig))
		dedupSig = hex.EncodeToString(sum[:])
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	key := tokenThrottleKey(kind, rawToken)

	entry, ok := s.tokenEntries[key]
	if !ok {
		s.evictTokenLocked(now)
		entry = &tokenThrottleEntry{
			key:               key,
			lastSeenAt:        now,
			windowStartAt:     now,
			hourWindowStartAt: now,
		}
		entry.elem = s.tokenOrder.PushBack(entry)
		s.tokenEntries[key] = entry
	} else {
		if now.Sub(entry.windowStartAt) >= tokenBurstWindow {
			entry.windowStartAt = now
			entry.alertCount = 0
			entry.bgCount = 0
			entry.criticalCount = 0
			entry.endCount = 0
			entry.routineBurstCount = 0
		}
		if now.Sub(entry.hourWindowStartAt) >= tokenHourWindow {
			entry.hourWindowStartAt = now
			entry.alertHourCount = 0
			entry.bgHourCount = 0
			entry.criticalHourCount = 0
			entry.endHourCount = 0
			entry.routineHourCount = 0
		}
		entry.lastSeenAt = now
		s.tokenOrder.MoveToBack(entry.elem)
	}

	// 1. Routine Live Activity updates (event="update", priority="5")
	if event == "update" && priority == "5" {
		if dedupSig != "" && entry.lastRoutineSig == dedupSig && !entry.lastRoutineSigAt.IsZero() && now.Sub(entry.lastRoutineSigAt) < tokenIdenticalStateTTL {
			return throttleDecision{Action: actionCoalesce, Reason: "coalesced_unchanged"}
		}
		if !entry.lastRoutineAt.IsZero() && now.Sub(entry.lastRoutineAt) < tokenRoutineUpdateMin {
			return throttleDecision{Action: actionCoalesce, Reason: "coalesced_interval"}
		}
		if entry.routineHourCount >= tokenRoutineMaxPerHour {
			return throttleDecision{Action: actionCoalesce, Reason: "coalesced_hourly_cap"}
		}
		if entry.routineBurstCount >= tokenMaxBurstPerWindow {
			return throttleDecision{Action: actionCoalesce, Reason: "coalesced_interval"}
		}
		entry.routineBurstCount++
		entry.routineHourCount++
		entry.lastRoutineAt = now
		if dedupSig != "" {
			entry.lastRoutineSig = dedupSig
			entry.lastRoutineSigAt = now
		}
		return throttleDecision{Action: actionAllow}
	}

	// 2. Terminal Live Activity "end" events get a dedicated budget so cards dismiss cleanly.
	if event == "end" {
		if entry.endCount >= tokenMaxBurstPerWindow {
			return throttleDecision{Action: actionRateLimit, Reason: "RelayRateLimited", RetryAfter: relayBurstRetryAfterSec}
		}
		if entry.endHourCount >= tokenEndMaxPerHour {
			return throttleDecision{Action: actionRateLimit, Reason: "RelayHourlyRateLimited", RetryAfter: relayHourlyRetryAfterSec}
		}
		entry.endCount++
		entry.endHourCount++
		entry.lastRoutineAt = time.Time{}
		entry.lastRoutineSig = ""
		entry.lastRoutineSigAt = time.Time{}
		return throttleDecision{Action: actionAllow}
	}

	// 3. Critical Live Activity events ("start" or priority="10" transitions)
	if event == "start" || event == "update" {
		if entry.criticalCount >= tokenMaxBurstPerWindow {
			return throttleDecision{Action: actionRateLimit, Reason: "RelayRateLimited", RetryAfter: relayBurstRetryAfterSec}
		}
		if entry.criticalHourCount >= tokenCriticalMaxPerHour {
			return throttleDecision{Action: actionRateLimit, Reason: "RelayHourlyRateLimited", RetryAfter: relayHourlyRetryAfterSec}
		}
		entry.criticalCount++
		entry.criticalHourCount++
		if dedupSig != "" {
			entry.lastRoutineSig = dedupSig
			entry.lastRoutineSigAt = now
		} else {
			entry.lastRoutineSig = ""
			entry.lastRoutineSigAt = time.Time{}
		}
		return throttleDecision{Action: actionAllow}
	}

	// 4. Silent background pushes (e.g. dismiss_approval)
	if event == "background" {
		if dedupSig != "" && entry.lastBgSig == dedupSig && !entry.lastBgAt.IsZero() && now.Sub(entry.lastBgAt) < bgDedupWindow {
			return throttleDecision{Action: actionCoalesce, Reason: "coalesced_background"}
		}
		if entry.bgHourCount >= bgMaxPerHour {
			return throttleDecision{Action: actionCoalesce, Reason: "coalesced_hourly_cap"}
		}
		if entry.bgCount >= alertMaxBurstPerWindow {
			return throttleDecision{Action: actionRateLimit, Reason: "RelayRateLimited", RetryAfter: relayBurstRetryAfterSec}
		}
		entry.bgCount++
		entry.bgHourCount++
		if dedupSig != "" {
			entry.lastBgSig = dedupSig
			entry.lastBgAt = now
		}
		return throttleDecision{Action: actionAllow}
	}

	// 5. High-priority user alerts (/v1/push/alert & non-silent /v1/push/fcm)
	if entry.alertCount >= alertMaxBurstPerWindow {
		return throttleDecision{Action: actionRateLimit, Reason: "RelayRateLimited", RetryAfter: relayBurstRetryAfterSec}
	}
	if entry.alertHourCount >= alertMaxPerHour {
		return throttleDecision{Action: actionRateLimit, Reason: "RelayHourlyRateLimited", RetryAfter: relayHourlyRetryAfterSec}
	}
	entry.alertCount++
	entry.alertHourCount++
	return throttleDecision{Action: actionAllow}
}

func (s *throttleStore) evictTokenLocked(now time.Time) {
	if len(s.tokenEntries) < tokenThrottleMaxEntries {
		return
	}
	for elem := s.tokenOrder.Front(); elem != nil && len(s.tokenEntries) >= tokenThrottleMaxEntries; {
		next := elem.Next()
		ent := elem.Value.(*tokenThrottleEntry)
		if now.Sub(ent.lastSeenAt) > tokenEntryIdleEvict {
			s.tokenOrder.Remove(elem)
			delete(s.tokenEntries, ent.key)
		} else {
			break
		}
		elem = next
	}
	for len(s.tokenEntries) >= tokenThrottleMaxEntries {
		front := s.tokenOrder.Front()
		if front == nil {
			break
		}
		ent := front.Value.(*tokenThrottleEntry)
		s.tokenOrder.Remove(front)
		delete(s.tokenEntries, ent.key)
	}
}

func contentStateSignature(state map[string]any) string {
	if len(state) == 0 {
		return ""
	}
	clean := canonicalizeMap(state)
	b, err := json.Marshal(clean)
	if err != nil {
		return ""
	}
	return string(b)
}

func canonicalizeValue(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		return canonicalizeMap(tv)
	case []any:
		out := make([]any, len(tv))
		for i, item := range tv {
			out[i] = canonicalizeValue(item)
		}
		return out
	default:
		return v
	}
}

func canonicalizeMap(m map[string]any) map[string]any {
	keys := make([]string, 0, len(m))
	for k := range m {
		if k == "lastUpdated" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]any, len(keys))
	for _, k := range keys {
		out[k] = canonicalizeValue(m[k])
	}
	return out
}
