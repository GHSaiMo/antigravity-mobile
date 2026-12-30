package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
)

const (
	// GuestTokenPrefix marks scoped guest bearer tokens so middleware never falls back to implicit local/LAN admin trust.
	GuestTokenPrefix = "mgyg_"
	// GuestDevicePrefix marks ephemeral guest device IDs used for E2EE session keys and WS tickets.
	GuestDevicePrefix = "guest_"

	GuestShareModeCollaborate = "collaborate"
	GuestShareModeReadOnly    = "readonly"

	GuestShareStatusActive  = "active"
	GuestShareStatusExpired = "expired"
	GuestShareStatusRevoked = "revoked"

	GuestShareDefaultTTL    = 2 * time.Hour
	GuestShareMinTTL        = 5 * time.Minute
	GuestShareMaxTTL        = 6 * time.Hour
	GuestShareHardMaxTTL    = 24 * time.Hour
	GuestShareGracePeriod   = 12 * time.Hour
	GuestShareMaxTurns      = 30
	GuestShareMinTurns      = 5
	GuestShareHardMaxTurns  = 200
	GuestShareMaxConns      = 5
	GuestShareMaxQueueItems = 5
	GuestShareMaxMsgChars   = 4000
	GuestShareRatePerMin    = 10

	// GuestShareContextKey attaches the authenticated *GuestShare snapshot onto request contexts.
	GuestShareContextKey contextKey = "auth_guest_share"
)

var (
	ErrGuestShareNotFound      = errors.New("guest share not found")
	ErrGuestShareExpired       = errors.New("guest share expired")
	ErrGuestShareReadOnly      = errors.New("guest share is read-only")
	ErrGuestShareMsgTooLong    = errors.New("guest message exceeds max length")
	ErrGuestShareRateLimited   = errors.New("guest message rate limit exceeded")
	ErrGuestShareTurnLimit     = errors.New("guest share turn limit reached")
	ErrGuestShareTooManyConns  = errors.New("guest share concurrent connection limit reached")
	ErrGuestShareInvalidMode   = errors.New("invalid guest share mode")
	ErrGuestShareInvalidParams = errors.New("invalid guest share parameters")
)

// GuestShare represents an ephemeral, single-conversation scoped public share session.
// Stored strictly in memory (fail-closed on gateway restart).
type GuestShare struct {
	ShareID                  string    `json:"share_id"`
	CascadeID                string    `json:"cascade_id"`
	FromStepIndex            int       `json:"from_step_index"`
	FromTurnNumber           int       `json:"from_turn_number,omitempty"`
	Title                    string    `json:"title,omitempty"`
	Mode                     string    `json:"mode"`                      // "collaborate" | "readonly"
	Status                   string    `json:"status"`                    // "active" | "expired" | "revoked"
	PermissionMode           string    `json:"permission_mode,omitempty"` // "strict" | "auto" | "turbo"
	OriginalPermissionPreset string    `json:"-"`                         // "inherit" | "strict" | "auto" | "turbo"
	OwnerUpstream            string    `json:"-"`                         // "desktop" | "cli" | "" (single-upstream legacy)
	GuestDeviceID            string    `json:"guest_device_id"`
	ShareFragment            string    `json:"share_fragment,omitempty"` // host-only #g=<fragment> payload; stripped in guest responses
	ShareURL                 string    `json:"share_url,omitempty"`
	CreatedAt                time.Time `json:"created_at"`
	ExpiresAt                time.Time `json:"expires_at"`
	GraceExpiresAt           time.Time `json:"grace_expires_at"`
	TTLSeconds               int       `json:"ttl_seconds"`
	RemainingSeconds         int       `json:"remaining_seconds"`
	GuestTurnCount           int       `json:"guest_turn_count"`
	MaxGuestTurns            int       `json:"max_guest_turns"`
	ActiveConns              int       `json:"active_conns"`

	tokenHash  string
	e2eeKey    []byte
	e2eeAEAD   cipher.AEAD
	rateWindow []time.Time
}

// GuestView returns a sanitized copy suitable for returning to the guest browser
// (never leaks share_fragment, original permission preset, or internal fields).
func (s *GuestShare) GuestView() map[string]any {
	if s == nil {
		return map[string]any{}
	}
	return map[string]any{
		"share_id":          s.ShareID,
		"cascade_id":        s.CascadeID,
		"from_step_index":   s.FromStepIndex,
		"from_turn_number":  s.FromTurnNumber,
		"title":             s.Title,
		"mode":              s.Mode,
		"status":            s.Status,
		"permission_mode":   s.PermissionMode,
		"expires_at":        s.ExpiresAt.UTC().Format(time.RFC3339),
		"remaining_seconds": s.RemainingSeconds,
		"guest_turn_count":  s.GuestTurnCount,
		"max_guest_turns":   s.MaxGuestTurns,
	}
}

// GuestShareFromContext returns the authenticated GuestShare snapshot for a guest request.
func GuestShareFromContext(ctx context.Context) (*GuestShare, bool) {
	if ctx == nil {
		return nil, false
	}
	gs, ok := ctx.Value(GuestShareContextKey).(*GuestShare)
	return gs, ok && gs != nil
}

// IsGuestRequest reports whether ctx belongs to a scoped guest share session.
func IsGuestRequest(ctx context.Context) bool {
	_, ok := GuestShareFromContext(ctx)
	return ok
}

// CreateGuestShareParams configures creation of a new single-conversation share.
type CreateGuestShareParams struct {
	CascadeID                string
	FromStepIndex            int
	FromTurnNumber           int
	Title                    string
	TTL                      time.Duration
	OriginalPermissionPreset string
	PermissionMode           string
	OwnerUpstream            string
}

type guestShareCallbackEntry struct {
	ownerKey  string
	onExpired func(share *GuestShare)
	onRevoked func(share *GuestShare)
	onUpdated func(share *GuestShare)
}

// GuestShareStore manages ephemeral in-memory single-conversation share links.
type GuestShareStore struct {
	mu                 sync.RWMutex
	sharesByID         map[string]*GuestShare
	shareIDByCascade   map[string]string
	shareIDByDevice    map[string]string
	shareIDByTokenHash map[string]string
	nowFn              func() time.Time
	maxTTL             time.Duration
	maxTurns           int

	callbacks []guestShareCallbackEntry

	stopCh    chan struct{}
	closeOnce sync.Once
}

// NewGuestShareStore constructs an in-memory GuestShareStore with a 5-second expiry janitor.
func NewGuestShareStore() *GuestShareStore {
	s := &GuestShareStore{
		sharesByID:         make(map[string]*GuestShare),
		shareIDByCascade:   make(map[string]string),
		shareIDByDevice:    make(map[string]string),
		shareIDByTokenHash: make(map[string]string),
		nowFn:              time.Now,
		maxTTL:             GuestShareMaxTTL,
		maxTurns:           GuestShareMaxTurns,
		stopCh:             make(chan struct{}),
	}
	go s.janitor()
	return s
}

// Close stops the background expiry janitor.
func (s *GuestShareStore) Close() {
	if s == nil || s.stopCh == nil {
		return
	}
	s.closeOnce.Do(func() {
		close(s.stopCh)
	})
}

// SetClock overrides the clock used for TTL/grace checks (for deterministic tests).
func (s *GuestShareStore) SetClock(fn func() time.Time) {
	if s == nil {
		return
	}
	s.mu.Lock()
	if fn == nil {
		s.nowFn = time.Now
	} else {
		s.nowFn = fn
	}
	s.mu.Unlock()
}

// SetCallbacks replaces all registered lifecycle callbacks with a single callback set
// invoked outside store locks. Prefer RegisterCallbacks when multiple listeners (such as
// Desktop and CLI proxies in dual-upstream mode) share one GuestShareStore.
func (s *GuestShareStore) SetCallbacks(onExpired, onRevoked, onUpdated func(share *GuestShare)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	if onExpired == nil && onRevoked == nil && onUpdated == nil {
		s.callbacks = nil
	} else {
		s.callbacks = []guestShareCallbackEntry{{
			ownerKey:  "__default__",
			onExpired: onExpired,
			onRevoked: onRevoked,
			onUpdated: onUpdated,
		}}
	}
	s.mu.Unlock()
}

// RegisterCallbacks adds or replaces lifecycle callbacks keyed by ownerKey without
// clobbering other registered listeners (e.g. Desktop + CLI proxies in dual-upstream mode).
func (s *GuestShareStore) RegisterCallbacks(ownerKey string, onExpired, onRevoked, onUpdated func(share *GuestShare)) {
	if s == nil {
		return
	}
	key := strings.TrimSpace(ownerKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	if key != "" {
		for i := range s.callbacks {
			if s.callbacks[i].ownerKey == key {
				if onExpired == nil && onRevoked == nil && onUpdated == nil {
					s.callbacks = append(s.callbacks[:i], s.callbacks[i+1:]...)
				} else {
					s.callbacks[i] = guestShareCallbackEntry{
						ownerKey:  key,
						onExpired: onExpired,
						onRevoked: onRevoked,
						onUpdated: onUpdated,
					}
				}
				return
			}
		}
	}
	if onExpired == nil && onRevoked == nil && onUpdated == nil {
		return
	}
	s.callbacks = append(s.callbacks, guestShareCallbackEntry{
		ownerKey:  key,
		onExpired: onExpired,
		onRevoked: onRevoked,
		onUpdated: onUpdated,
	})
}

func (s *GuestShareStore) snapshotCallbacksLocked() []guestShareCallbackEntry {
	if len(s.callbacks) == 0 {
		return nil
	}
	cp := make([]guestShareCallbackEntry, len(s.callbacks))
	copy(cp, s.callbacks)
	return cp
}

func fireGuestShareExpired(cbs []guestShareCallbackEntry, sh *GuestShare) {
	if sh == nil {
		return
	}
	for _, cb := range cbs {
		if cb.onExpired != nil {
			cb.onExpired(sh)
		}
	}
}

func fireGuestShareRevoked(cbs []guestShareCallbackEntry, sh *GuestShare) {
	if sh == nil {
		return
	}
	for _, cb := range cbs {
		if cb.onRevoked != nil {
			cb.onRevoked(sh)
		}
	}
}

func fireGuestShareUpdated(cbs []guestShareCallbackEntry, sh *GuestShare) {
	if sh == nil {
		return
	}
	for _, cb := range cbs {
		if cb.onUpdated != nil {
			cb.onUpdated(sh)
		}
	}
}

func (s *GuestShareStore) now() time.Time {
	if s != nil {
		s.mu.RLock()
		fn := s.nowFn
		s.mu.RUnlock()
		if fn != nil {
			return fn()
		}
	}
	return time.Now()
}

func (s *GuestShareStore) janitor() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.Sweep(s.now())
		}
	}
}

// SetMaxTTL configures the per-store maximum share TTL (bounded to [5m, 24h]; <=0 resets to GuestShareMaxTTL).
func (s *GuestShareStore) SetMaxTTL(d time.Duration) {
	if s == nil {
		return
	}
	if d <= 0 {
		d = GuestShareMaxTTL
	} else {
		if d < GuestShareMinTTL {
			d = GuestShareMinTTL
		}
		if d > GuestShareHardMaxTTL {
			d = GuestShareHardMaxTTL
		}
	}
	s.mu.Lock()
	s.maxTTL = d
	s.mu.Unlock()
}

// MaxTTL returns the active upper bound for share TTLs in this store.
func (s *GuestShareStore) MaxTTL() time.Duration {
	if s == nil {
		return GuestShareMaxTTL
	}
	s.mu.RLock()
	d := s.maxTTL
	s.mu.RUnlock()
	if d <= 0 {
		return GuestShareMaxTTL
	}
	return d
}

// ClampTTL bounds ttl against this store's configured [GuestShareMinTTL, MaxTTL], defaulting to min(GuestShareDefaultTTL, MaxTTL).
func (s *GuestShareStore) ClampTTL(ttl time.Duration) time.Duration {
	return ClampGuestShareTTLWithMax(ttl, s.MaxTTL())
}

// SetMaxTurns configures the per-store guest message turn cap per share cycle (bounded to [5, 200]; <=0 resets to GuestShareMaxTurns).
func (s *GuestShareStore) SetMaxTurns(n int) {
	if s == nil {
		return
	}
	if n <= 0 {
		n = GuestShareMaxTurns
	} else {
		if n < GuestShareMinTurns {
			n = GuestShareMinTurns
		}
		if n > GuestShareHardMaxTurns {
			n = GuestShareHardMaxTurns
		}
	}
	s.mu.Lock()
	s.maxTurns = n
	s.mu.Unlock()
}

// MaxTurns returns the configured guest message turn cap per share cycle.
func (s *GuestShareStore) MaxTurns() int {
	if s == nil {
		return GuestShareMaxTurns
	}
	s.mu.RLock()
	n := s.maxTurns
	s.mu.RUnlock()
	if n <= 0 {
		return GuestShareMaxTurns
	}
	return n
}

// ClampGuestShareTTLWithMax bounds share durations to [5m, maxTTL], defaulting to min(2h, maxTTL).
func ClampGuestShareTTLWithMax(ttl, maxTTL time.Duration) time.Duration {
	if maxTTL <= 0 {
		maxTTL = GuestShareMaxTTL
	}
	if maxTTL < GuestShareMinTTL {
		maxTTL = GuestShareMinTTL
	}
	if maxTTL > GuestShareHardMaxTTL {
		maxTTL = GuestShareHardMaxTTL
	}
	if ttl <= 0 {
		ttl = GuestShareDefaultTTL
	}
	if ttl < GuestShareMinTTL {
		return GuestShareMinTTL
	}
	if ttl > maxTTL {
		return maxTTL
	}
	return ttl
}

// ClampGuestShareTTL bounds share durations to [5m, GuestShareMaxTTL (6h)], defaulting to 2h.
func ClampGuestShareTTL(ttl time.Duration) time.Duration {
	return ClampGuestShareTTLWithMax(ttl, GuestShareMaxTTL)
}

// BuildGuestShareFragment encodes the zero-knowledge URL fragment payload placed after #g=.
func BuildGuestShareFragment(deviceID, rawToken, e2eeKeyB64 string) string {
	raw, err := json.Marshal(map[string]any{
		"v": 1,
		"d": deviceID,
		"t": rawToken,
		"k": e2eeKeyB64,
	})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func cloneShareLocked(sh *GuestShare, now time.Time) *GuestShare {
	if sh == nil {
		return nil
	}
	cp := *sh
	cp.e2eeKey = nil
	cp.e2eeAEAD = nil
	cp.rateWindow = nil
	cp.tokenHash = ""
	if cp.Status == GuestShareStatusActive {
		rem := int(cp.ExpiresAt.Sub(now).Seconds())
		if rem < 0 {
			rem = 0
		}
		cp.RemainingSeconds = rem
	} else {
		cp.RemainingSeconds = 0
	}
	return &cp
}

func (s *GuestShareStore) removeLocked(sh *GuestShare) {
	if sh == nil {
		return
	}
	delete(s.sharesByID, sh.ShareID)
	if cur, ok := s.shareIDByCascade[sh.CascadeID]; ok && cur == sh.ShareID {
		delete(s.shareIDByCascade, sh.CascadeID)
	}
	delete(s.shareIDByDevice, sh.GuestDeviceID)
	delete(s.shareIDByTokenHash, sh.tokenHash)
}

// Create creates a single-conversation guest share, enforcing single-active-share per cascadeId.
// If a previous share existed for the same cascadeId, it is replaced and returned so the caller
// can disconnect old guest sockets and preserve the true OriginalPermissionPreset.
func (s *GuestShareStore) Create(p CreateGuestShareParams) (share *GuestShare, rawToken string, e2eeKeyB64 string, replaced *GuestShare, err error) {
	cid := strings.TrimSpace(p.CascadeID)
	if cid == "" || p.FromStepIndex < 0 {
		return nil, "", "", nil, ErrGuestShareInvalidParams
	}
	ttl := s.ClampTTL(p.TTL)
	maxTurns := s.MaxTurns()

	var idBytes [8]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return nil, "", "", nil, fmt.Errorf("generate share id: %w", err)
	}
	shareID := hex.EncodeToString(idBytes[:])
	deviceID := GuestDevicePrefix + shareID

	tokBytes := make([]byte, 32)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, "", "", nil, fmt.Errorf("generate guest token: %w", err)
	}
	rawToken = GuestTokenPrefix + base64.RawURLEncoding.EncodeToString(tokBytes)
	tokHash := HashToken(rawToken)

	keyBytes := make([]byte, 32)
	if _, err := rand.Read(keyBytes); err != nil {
		return nil, "", "", nil, fmt.Errorf("generate guest e2ee key: %w", err)
	}
	blk, err := aes.NewCipher(keyBytes)
	if err != nil {
		return nil, "", "", nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, "", "", nil, err
	}
	e2eeKeyB64 = base64.RawURLEncoding.EncodeToString(keyBytes)
	fragment := BuildGuestShareFragment(deviceID, rawToken, e2eeKeyB64)

	permMode := strings.TrimSpace(p.PermissionMode)
	if permMode == "" {
		permMode = "strict"
	}
	origPreset := strings.TrimSpace(p.OriginalPermissionPreset)
	if origPreset == "" {
		origPreset = "inherit"
	}
	// Leave Title empty when the host did not supply a real conversation title
	// so each guest client renders its own localized fallback in the viewer's language.
	title := strings.TrimSpace(p.Title)

	now := s.now()
	exp := now.Add(ttl)

	s.mu.Lock()
	if oldID, exists := s.shareIDByCascade[cid]; exists {
		if oldSh, ok := s.sharesByID[oldID]; ok {
			// Carry forward the original pre-share permission preset when replacing an active share.
			if oldSh.Status == GuestShareStatusActive && strings.TrimSpace(oldSh.OriginalPermissionPreset) != "" {
				origPreset = oldSh.OriginalPermissionPreset
			}
			replaced = cloneShareLocked(oldSh, now)
			replaced.Status = GuestShareStatusRevoked
			s.removeLocked(oldSh)
		}
	}

	sh := &GuestShare{
		ShareID:                  shareID,
		CascadeID:                cid,
		FromStepIndex:            p.FromStepIndex,
		FromTurnNumber:           p.FromTurnNumber,
		Title:                    title,
		Mode:                     GuestShareModeCollaborate,
		Status:                   GuestShareStatusActive,
		PermissionMode:           permMode,
		OriginalPermissionPreset: origPreset,
		OwnerUpstream:            strings.TrimSpace(p.OwnerUpstream),
		GuestDeviceID:            deviceID,
		ShareFragment:            fragment,
		CreatedAt:                now,
		ExpiresAt:                exp,
		GraceExpiresAt:           exp.Add(GuestShareGracePeriod),
		TTLSeconds:               int(ttl.Seconds()),
		MaxGuestTurns:            maxTurns,
		tokenHash:                tokHash,
		e2eeKey:                  keyBytes,
		e2eeAEAD:                 gcm,
	}
	s.sharesByID[shareID] = sh
	s.shareIDByCascade[cid] = shareID
	s.shareIDByDevice[deviceID] = shareID
	s.shareIDByTokenHash[tokHash] = shareID
	snap := cloneShareLocked(sh, now)
	cbs := s.snapshotCallbacksLocked()
	s.mu.Unlock()

	fireGuestShareUpdated(cbs, snap)
	return snap, rawToken, e2eeKeyB64, replaced, nil
}

// SetMode toggles an active share between "collaborate" and "readonly" on the same link.
func (s *GuestShareStore) SetMode(shareID, mode string) (*GuestShare, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != GuestShareModeCollaborate && mode != GuestShareModeReadOnly {
		return nil, ErrGuestShareInvalidMode
	}
	now := s.now()

	s.mu.Lock()
	sh, ok := s.sharesByID[strings.TrimSpace(shareID)]
	if !ok {
		s.mu.Unlock()
		return nil, ErrGuestShareNotFound
	}
	if sh.Status != GuestShareStatusActive || !now.Before(sh.ExpiresAt) {
		s.mu.Unlock()
		return nil, ErrGuestShareExpired
	}
	sh.Mode = mode
	snap := cloneShareLocked(sh, now)
	cbs := s.snapshotCallbacksLocked()
	s.mu.Unlock()

	fireGuestShareUpdated(cbs, snap)
	return snap, nil
}

// SetPermissionModeForCascade updates the live permission badge displayed on any active/paused share for cascadeID.
func (s *GuestShareStore) SetPermissionModeForCascade(cascadeID, permMode string) (*GuestShare, bool) {
	cid := strings.TrimSpace(cascadeID)
	pm := strings.ToLower(strings.TrimSpace(permMode))
	if s == nil || cid == "" || pm == "" {
		return nil, false
	}
	if pm == "default" || pm == "request_review" {
		pm = "strict"
	} else if pm == "smart_auto" {
		pm = "auto"
	}
	now := s.now()
	s.mu.Lock()
	id, exists := s.shareIDByCascade[cid]
	if !exists {
		s.mu.Unlock()
		return nil, false
	}
	sh, ok := s.sharesByID[id]
	if !ok {
		s.mu.Unlock()
		return nil, false
	}
	if sh.PermissionMode == pm {
		snap := cloneShareLocked(sh, now)
		s.mu.Unlock()
		return snap, false
	}
	sh.PermissionMode = pm
	snap := cloneShareLocked(sh, now)
	cbs := s.snapshotCallbacksLocked()
	s.mu.Unlock()

	fireGuestShareUpdated(cbs, snap)
	return snap, true
}

// Renew re-activates an expired (within 12h grace) or active share clamped to the store's
// configured max TTL, reusing the original link and E2EE key, resetting GuestTurnCount,
// and safely falling PermissionMode back to "strict" (B1).
func (s *GuestShareStore) Renew(shareID string, ttl time.Duration) (*GuestShare, error) {
	ttl = s.ClampTTL(ttl)
	maxTurns := s.MaxTurns()
	now := s.now()

	s.mu.Lock()
	sh, ok := s.sharesByID[strings.TrimSpace(shareID)]
	if !ok {
		s.mu.Unlock()
		return nil, ErrGuestShareNotFound
	}
	if !now.Before(sh.GraceExpiresAt) {
		purged := cloneShareLocked(sh, now)
		purged.Status = GuestShareStatusRevoked
		cbs := s.snapshotCallbacksLocked()
		s.removeLocked(sh)
		s.mu.Unlock()
		fireGuestShareRevoked(cbs, purged)
		return nil, ErrGuestShareNotFound
	}
	sh.Status = GuestShareStatusActive
	sh.PermissionMode = "strict" // B1: safe fallback to REQUEST_REVIEW upon renew
	sh.ExpiresAt = now.Add(ttl)
	sh.GraceExpiresAt = sh.ExpiresAt.Add(GuestShareGracePeriod)
	sh.TTLSeconds = int(ttl.Seconds())
	sh.MaxGuestTurns = maxTurns
	sh.GuestTurnCount = 0
	sh.rateWindow = nil
	snap := cloneShareLocked(sh, now)
	cbs := s.snapshotCallbacksLocked()
	s.mu.Unlock()

	fireGuestShareUpdated(cbs, snap)
	return snap, nil
}

// Revoke permanently destroys a share and returns its final snapshot (including OriginalPermissionPreset).
func (s *GuestShareStore) Revoke(shareID string) (*GuestShare, bool) {
	if s == nil {
		return nil, false
	}
	now := s.now()
	s.mu.Lock()
	sh, ok := s.sharesByID[strings.TrimSpace(shareID)]
	if !ok {
		s.mu.Unlock()
		return nil, false
	}
	snap := cloneShareLocked(sh, now)
	snap.Status = GuestShareStatusRevoked
	s.removeLocked(sh)
	cbs := s.snapshotCallbacksLocked()
	s.mu.Unlock()

	fireGuestShareRevoked(cbs, snap)
	return snap, true
}

// RevokeByCascade revokes any share bound to cascadeID.
func (s *GuestShareStore) RevokeByCascade(cascadeID string) (*GuestShare, bool) {
	if s == nil {
		return nil, false
	}
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return nil, false
	}
	s.mu.RLock()
	id, ok := s.shareIDByCascade[cid]
	s.mu.RUnlock()
	if !ok || id == "" {
		return nil, false
	}
	return s.Revoke(id)
}

// Sweep transitions overdue active shares to expired (grace pause) and removes shares past GraceExpiresAt.
func (s *GuestShareStore) Sweep(now time.Time) {
	if s == nil {
		return
	}
	var newlyExpired []*GuestShare
	var newlyPurged []*GuestShare

	s.mu.Lock()
	cbs := s.snapshotCallbacksLocked()
	for _, sh := range s.sharesByID {
		if !now.Before(sh.GraceExpiresAt) {
			snap := cloneShareLocked(sh, now)
			snap.Status = GuestShareStatusRevoked
			s.removeLocked(sh)
			newlyPurged = append(newlyPurged, snap)
			continue
		}
		if sh.Status == GuestShareStatusActive && !now.Before(sh.ExpiresAt) {
			sh.Status = GuestShareStatusExpired
			newlyExpired = append(newlyExpired, cloneShareLocked(sh, now))
		}
	}
	s.mu.Unlock()

	for _, snap := range newlyExpired {
		fireGuestShareExpired(cbs, snap)
	}
	for _, snap := range newlyPurged {
		fireGuestShareRevoked(cbs, snap)
	}
}

func (s *GuestShareStore) lazyTransitionLocked(sh *GuestShare, now time.Time) (expiredNow *GuestShare, purgedNow *GuestShare) {
	if sh == nil {
		return nil, nil
	}
	if !now.Before(sh.GraceExpiresAt) {
		snap := cloneShareLocked(sh, now)
		snap.Status = GuestShareStatusRevoked
		s.removeLocked(sh)
		return nil, snap
	}
	if sh.Status == GuestShareStatusActive && !now.Before(sh.ExpiresAt) {
		sh.Status = GuestShareStatusExpired
		return cloneShareLocked(sh, now), nil
	}
	return nil, nil
}

// GetByID returns a snapshot of an active or grace-paused share by shareID.
func (s *GuestShareStore) GetByID(shareID string) (*GuestShare, bool) {
	if s == nil {
		return nil, false
	}
	id := strings.TrimSpace(shareID)
	now := s.now()

	// Fast path under RLock: serve misses and shares that need no expiry/purge transition
	// without contending the exclusive write lock.
	s.mu.RLock()
	sh, ok := s.sharesByID[id]
	if !ok {
		s.mu.RUnlock()
		return nil, false
	}
	if now.Before(sh.GraceExpiresAt) && (sh.Status != GuestShareStatusActive || now.Before(sh.ExpiresAt)) {
		snap := cloneShareLocked(sh, now)
		s.mu.RUnlock()
		return snap, true
	}
	s.mu.RUnlock()

	s.mu.Lock()
	sh, ok = s.sharesByID[id]
	if !ok {
		s.mu.Unlock()
		return nil, false
	}
	expNow, purgedNow := s.lazyTransitionLocked(sh, now)
	cbs := s.snapshotCallbacksLocked()
	var snap *GuestShare
	if purgedNow == nil {
		snap = cloneShareLocked(sh, now)
	}
	s.mu.Unlock()

	fireGuestShareExpired(cbs, expNow)
	if purgedNow != nil {
		fireGuestShareRevoked(cbs, purgedNow)
		return nil, false
	}
	return snap, true
}

// GetByCascade returns the active or grace-paused share for cascadeID.
func (s *GuestShareStore) GetByCascade(cascadeID string) (*GuestShare, bool) {
	if s == nil {
		return nil, false
	}
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return nil, false
	}
	s.mu.RLock()
	id, ok := s.shareIDByCascade[cid]
	s.mu.RUnlock()
	if !ok {
		return nil, false
	}
	return s.GetByID(id)
}

// GetByDeviceID returns the active or grace-paused share for a guest device ID ("guest_<shareID>").
func (s *GuestShareStore) GetByDeviceID(deviceID string) (*GuestShare, bool) {
	if s == nil {
		return nil, false
	}
	did := strings.TrimSpace(deviceID)
	if !strings.HasPrefix(did, GuestDevicePrefix) {
		return nil, false
	}
	s.mu.RLock()
	id, ok := s.shareIDByDevice[did]
	s.mu.RUnlock()
	if !ok {
		return nil, false
	}
	return s.GetByID(id)
}

// ListAll returns snapshots of all active and grace-paused shares.
func (s *GuestShareStore) ListAll() []*GuestShare {
	if s == nil {
		return nil
	}
	now := s.now()
	s.Sweep(now)
	s.mu.RLock()
	out := make([]*GuestShare, 0, len(s.sharesByID))
	for _, sh := range s.sharesByID {
		out = append(out, cloneShareLocked(sh, now))
	}
	s.mu.RUnlock()
	return out
}

// HasActiveShareForCascade reports whether cascadeID currently has a live active guest share.
func (s *GuestShareStore) HasActiveShareForCascade(cascadeID string) bool {
	sh, ok := s.GetByCascade(cascadeID)
	return ok && sh != nil && sh.Status == GuestShareStatusActive
}

// ValidateGuestToken verifies a raw guest bearer token ("mgyg_...").
// Returns:
//   - (share, "")              when valid & active
//   - (share, "share_expired") when expired but inside the 12h renew grace window
//   - (nil, "invalid")         when unknown, revoked, or past grace
func (s *GuestShareStore) ValidateGuestToken(rawToken string) (*GuestShare, string) {
	if s == nil || !strings.HasPrefix(rawToken, GuestTokenPrefix) {
		return nil, "invalid"
	}
	tokHash := HashToken(rawToken)
	now := s.now()

	// Fast path under RLock: reject unknown tokens and serve still-active shares without
	// contending the exclusive write lock (prevents unauthenticated mgyg_ flood lock contention).
	s.mu.RLock()
	id, ok := s.shareIDByTokenHash[tokHash]
	if !ok {
		s.mu.RUnlock()
		return nil, "invalid"
	}
	sh, exists := s.sharesByID[id]
	if !exists {
		s.mu.RUnlock()
		return nil, "invalid"
	}
	if sh.Status == GuestShareStatusActive && now.Before(sh.ExpiresAt) {
		snap := cloneShareLocked(sh, now)
		s.mu.RUnlock()
		return snap, ""
	}
	s.mu.RUnlock()

	s.mu.Lock()
	id, ok = s.shareIDByTokenHash[tokHash]
	if !ok {
		s.mu.Unlock()
		return nil, "invalid"
	}
	sh, exists = s.sharesByID[id]
	if !exists {
		s.mu.Unlock()
		return nil, "invalid"
	}
	expNow, purgedNow := s.lazyTransitionLocked(sh, now)
	cbs := s.snapshotCallbacksLocked()
	var snap *GuestShare
	if purgedNow == nil {
		snap = cloneShareLocked(sh, now)
	}
	s.mu.Unlock()

	fireGuestShareExpired(cbs, expNow)
	if purgedNow != nil {
		fireGuestShareRevoked(cbs, purgedNow)
		return nil, "invalid"
	}
	if snap.Status == GuestShareStatusExpired {
		return snap, "share_expired"
	}
	return snap, ""
}

// GetGuestE2EEKey returns the 32-byte E2EE key for an active OR grace-paused guest device
// (keeping E2EE decrypt alive during grace pause so /gateway/guest/state can report "expired").
func (s *GuestShareStore) GetGuestE2EEKey(deviceID string) ([]byte, bool) {
	if s == nil || !strings.HasPrefix(deviceID, GuestDevicePrefix) {
		return nil, false
	}
	now := s.now()
	s.mu.RLock()
	id, ok := s.shareIDByDevice[deviceID]
	if !ok {
		s.mu.RUnlock()
		return nil, false
	}
	sh, exists := s.sharesByID[id]
	if !exists || !now.Before(sh.GraceExpiresAt) || len(sh.e2eeKey) != 32 {
		s.mu.RUnlock()
		return nil, false
	}
	cp := make([]byte, 32)
	copy(cp, sh.e2eeKey)
	s.mu.RUnlock()
	return cp, true
}

// GetGuestE2EEAEAD returns the cached AES-256-GCM AEAD for an active OR grace-paused guest device.
func (s *GuestShareStore) GetGuestE2EEAEAD(deviceID string) (cipher.AEAD, bool) {
	if s == nil || !strings.HasPrefix(deviceID, GuestDevicePrefix) {
		return nil, false
	}
	now := s.now()
	s.mu.RLock()
	id, ok := s.shareIDByDevice[deviceID]
	if !ok {
		s.mu.RUnlock()
		return nil, false
	}
	sh, exists := s.sharesByID[id]
	if !exists || !now.Before(sh.GraceExpiresAt) || sh.e2eeAEAD == nil {
		s.mu.RUnlock()
		return nil, false
	}
	aead := sh.e2eeAEAD
	s.mu.RUnlock()
	return aead, true
}

// CheckAndRecordGuestMessage enforces collaborate mode, active status, message length,
// per-minute rate limit, and per-cycle turn cap atomically.
func (s *GuestShareStore) CheckAndRecordGuestMessage(shareID string, textRuneLen int) error {
	if s == nil {
		return ErrGuestShareNotFound
	}
	if textRuneLen <= 0 {
		return ErrGuestShareInvalidParams
	}
	if textRuneLen > GuestShareMaxMsgChars {
		return ErrGuestShareMsgTooLong
	}
	now := s.now()

	s.mu.Lock()
	sh, ok := s.sharesByID[strings.TrimSpace(shareID)]
	if !ok {
		s.mu.Unlock()
		return ErrGuestShareNotFound
	}
	expNow, purgedNow := s.lazyTransitionLocked(sh, now)
	cbs := s.snapshotCallbacksLocked()
	if purgedNow != nil {
		s.mu.Unlock()
		fireGuestShareRevoked(cbs, purgedNow)
		return ErrGuestShareNotFound
	}
	if expNow != nil || sh.Status != GuestShareStatusActive {
		s.mu.Unlock()
		fireGuestShareExpired(cbs, expNow)
		return ErrGuestShareExpired
	}
	if sh.Mode != GuestShareModeCollaborate {
		s.mu.Unlock()
		return ErrGuestShareReadOnly
	}
	if sh.GuestTurnCount >= sh.MaxGuestTurns {
		s.mu.Unlock()
		return ErrGuestShareTurnLimit
	}
	cutoff := now.Add(-1 * time.Minute)
	kept := sh.rateWindow[:0]
	for _, ts := range sh.rateWindow {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= GuestShareRatePerMin {
		sh.rateWindow = kept
		s.mu.Unlock()
		return ErrGuestShareRateLimited
	}
	sh.rateWindow = append(kept, now)
	sh.GuestTurnCount++
	s.mu.Unlock()
	return nil
}

// AcquireConn reserves one concurrent WebSocket viewer slot (capped at GuestShareMaxConns).
func (s *GuestShareStore) AcquireConn(shareID string) (release func(), err error) {
	if s == nil {
		return nil, ErrGuestShareNotFound
	}
	id := strings.TrimSpace(shareID)
	now := s.now()

	s.mu.Lock()
	sh, ok := s.sharesByID[id]
	if !ok {
		s.mu.Unlock()
		return nil, ErrGuestShareNotFound
	}
	expNow, purgedNow := s.lazyTransitionLocked(sh, now)
	cbs := s.snapshotCallbacksLocked()
	if purgedNow != nil {
		s.mu.Unlock()
		fireGuestShareRevoked(cbs, purgedNow)
		return nil, ErrGuestShareNotFound
	}
	if sh.Status != GuestShareStatusActive {
		s.mu.Unlock()
		fireGuestShareExpired(cbs, expNow)
		return nil, ErrGuestShareExpired
	}
	if sh.ActiveConns >= GuestShareMaxConns {
		s.mu.Unlock()
		return nil, ErrGuestShareTooManyConns
	}
	sh.ActiveConns++
	s.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			if cur, exists := s.sharesByID[id]; exists && cur.ActiveConns > 0 {
				cur.ActiveConns--
			}
			s.mu.Unlock()
		})
	}, nil
}

// DrainForShutdown clears all shares and returns snapshots of shares that were still active
// so graceful shutdown can restore each conversation's OriginalPermissionPreset.
func (s *GuestShareStore) DrainForShutdown() []*GuestShare {
	if s == nil {
		return nil
	}
	now := s.now()
	s.mu.Lock()
	var active []*GuestShare
	for _, sh := range s.sharesByID {
		if sh.Status == GuestShareStatusActive {
			active = append(active, cloneShareLocked(sh, now))
		}
	}
	s.sharesByID = make(map[string]*GuestShare)
	s.shareIDByCascade = make(map[string]string)
	s.shareIDByDevice = make(map[string]string)
	s.shareIDByTokenHash = make(map[string]string)
	s.mu.Unlock()
	return active
}

func resolveAuthRequestLang(r *http.Request) string {
	if r == nil {
		return i18n.GetLang()
	}
	cookieVal := ""
	if c, err := r.Cookie("mgy_lang"); err == nil && c != nil {
		cookieVal = c.Value
	}
	queryLang := ""
	if r.URL != nil {
		queryLang = r.URL.Query().Get("lang")
	}
	return i18n.ResolveHTTPLang(
		r.Header.Get("X-Mgy-Lang"),
		queryLang,
		cookieVal,
		r.Header.Get("Accept-Language"),
	)
}

// GuestShareExpiredMessage returns the 20-language user-facing message for share_expired responses.
func GuestShareExpiredMessage(lang string) string {
	return i18n.CatFor(lang, "auth.guest_share.share_paused_after_timeout_ask_the_h")
}
