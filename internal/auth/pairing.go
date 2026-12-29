package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

// DefaultPairingTTL is the default validity duration for a pairing session (5 minutes).
const DefaultPairingTTL = 5 * time.Minute

// DelegatedPairingTTL is the tighter validity duration for mobile-delegated pairing sessions (3 minutes).
const DelegatedPairingTTL = 3 * time.Minute

// DelegatedRevokeWindow bounds how long after a delegated pairing succeeds the issuing phone
// may directly revoke that single newly paired device without desktop admin access.
const DelegatedRevokeWindow = 10 * time.Minute

const (
	// pairingRetentionTTL bounds how long finished (paired/expired) pairing session outcomes
	// remain queryable by session_id for two-step `mgy pair --wait-session <id>` callers.
	pairingRetentionTTL = 10 * time.Minute
	maxTrackedSessions  = 256
)

// PairingSessionStatus represents the lifecycle state of a pairing session.
type PairingSessionStatus string

const (
	PairingStatusPending  PairingSessionStatus = "pending"
	PairingStatusPaired   PairingSessionStatus = "paired"
	PairingStatusExpired  PairingSessionStatus = "expired"
	PairingStatusFailed   PairingSessionStatus = "failed"
	PairingStatusCanceled PairingSessionStatus = "canceled"
	PairingStatusRevoked  PairingSessionStatus = "revoked"
)

// PairedDeviceSummary carries strictly non-secret metadata for a device that completed pairing.
type PairedDeviceSummary struct {
	DeviceID   string    `json:"device_id"`
	DeviceName string    `json:"device_name"`
	Platform   string    `json:"platform"`
	PairedAt   time.Time `json:"paired_at"`
	E2EEReady  bool      `json:"e2ee_ready"`
}

// PairingSessionOutcome describes the observed state of a tracked pairing session.
type PairingSessionOutcome struct {
	SessionID string               `json:"session_id"`
	Status    PairingSessionStatus `json:"status"`
	ExpiresAt time.Time            `json:"expires_at"`
	Device    *PairedDeviceSummary `json:"device,omitempty"`
	Revoked   bool                 `json:"revoked,omitempty"`
}

// PairingSession represents an active in-memory pairing code session.
type PairingSession struct {
	SessionID        string    `json:"session_id"`
	Code             string    `json:"code"`
	CreatedAt        time.Time `json:"created_at"`
	ExpiresAt        time.Time `json:"expires_at"`
	IssuerDeviceID   string    `json:"issuer_device_id,omitempty"`
	IssuerDeviceName string    `json:"issuer_device_name,omitempty"`
}

// IsExpired reports whether the session has passed its expiration time.
func (s *PairingSession) IsExpired() bool {
	return time.Now().After(s.ExpiresAt)
}

type pairingSessionRecord struct {
	session    *PairingSession
	status     PairingSessionStatus
	consuming  bool // true while executePair has consumed the code and is persisting the paired device
	device     *PairedDeviceSummary
	finishedAt time.Time
	done       chan struct{}
}

func (r *pairingSessionRecord) closeDoneLocked() {
	select {
	case <-r.done:
	default:
		close(r.done)
	}
}

func (r *pairingSessionRecord) outcomeLocked() PairingSessionOutcome {
	out := PairingSessionOutcome{
		SessionID: r.session.SessionID,
		Status:    r.status,
		ExpiresAt: r.session.ExpiresAt,
		Revoked:   r.status == PairingStatusRevoked,
	}
	if r.device != nil {
		cp := *r.device
		out.Device = &cp
	}
	return out
}

// PairingManager coordinates one-time pairing sessions and credential issuance.
type PairingManager struct {
	mu            sync.Mutex
	sessions      map[string]*PairingSession
	byID          map[string]*pairingSessionRecord
	latestSession *PairingSession
}

// NewPairingManager creates a new PairingManager.
func NewPairingManager() *PairingManager {
	pm := &PairingManager{
		sessions: make(map[string]*PairingSession),
		byID:     make(map[string]*pairingSessionRecord),
	}
	return pm
}

// randomHex generates n random bytes and returns them as a lowercase hex string.
func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// GenerateSession generates a new 32-byte (64 hex characters) pairing code valid for ttl duration,
// along with an opaque non-secret SessionID for status waiting.
func (pm *PairingManager) GenerateSession(ttl time.Duration) (*PairingSession, error) {
	if ttl == 0 {
		ttl = DefaultPairingTTL
	}

	code, err := randomHex(32)
	if err != nil {
		return nil, fmt.Errorf("failed to generate random pairing code: %w", err)
	}
	idHex, err := randomHex(12)
	if err != nil {
		return nil, fmt.Errorf("failed to generate random pairing session id: %w", err)
	}

	now := time.Now()
	session := &PairingSession{
		SessionID: "ps_" + idHex,
		Code:      code,
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
	}

	pm.mu.Lock()
	defer pm.mu.Unlock()

	if pm.byID == nil {
		pm.byID = make(map[string]*pairingSessionRecord)
	}
	pm.pruneLocked(now)
	pm.evictIfAtCapacityLocked(now)

	pm.sessions[code] = session
	pm.byID[session.SessionID] = &pairingSessionRecord{
		session: session,
		status:  PairingStatusPending,
		done:    make(chan struct{}),
	}
	pm.latestSession = session

	return session, nil
}

// GenerateDelegatedSession generates a short-lived one-time pairing session issued by an
// already-paired root mobile device. Any previous unconsumed pending delegated sessions created
// by the same issuerDeviceID are atomically canceled so a phone holds at most one active code.
func (pm *PairingManager) GenerateDelegatedSession(ttl time.Duration, issuerDeviceID, issuerDeviceName string) (*PairingSession, error) {
	issuerDeviceID = strings.TrimSpace(issuerDeviceID)
	if issuerDeviceID == "" {
		return nil, fmt.Errorf("issuer device id is required")
	}
	if ttl <= 0 {
		ttl = DelegatedPairingTTL
	}

	code, err := randomHex(32)
	if err != nil {
		return nil, fmt.Errorf("failed to generate random pairing code: %w", err)
	}
	idHex, err := randomHex(12)
	if err != nil {
		return nil, fmt.Errorf("failed to generate random pairing session id: %w", err)
	}

	now := time.Now()
	session := &PairingSession{
		SessionID:        "ps_" + idHex,
		Code:             code,
		CreatedAt:        now,
		ExpiresAt:        now.Add(ttl),
		IssuerDeviceID:   issuerDeviceID,
		IssuerDeviceName: strings.TrimSpace(issuerDeviceName),
	}

	pm.mu.Lock()
	defer pm.mu.Unlock()

	if pm.byID == nil {
		pm.byID = make(map[string]*pairingSessionRecord)
	}
	pm.pruneLocked(now)

	// Cancel any existing unconsumed delegated sessions issued by this same device.
	for _, rec := range pm.byID {
		if rec.session.IssuerDeviceID == issuerDeviceID && rec.status == PairingStatusPending && !rec.consuming {
			delete(pm.sessions, rec.session.Code)
			rec.status = PairingStatusCanceled
			rec.finishedAt = now
			rec.closeDoneLocked()
		}
	}

	pm.evictIfAtCapacityLocked(now)

	pm.sessions[code] = session
	pm.byID[session.SessionID] = &pairingSessionRecord{
		session: session,
		status:  PairingStatusPending,
		done:    make(chan struct{}),
	}
	return session, nil
}

// GetDelegatedSessionOutcome returns the current state of sessionID if and only if it belongs
// to issuerDeviceID. Returns (_, false) when unknown, evicted, or owned by another device.
func (pm *PairingManager) GetDelegatedSessionOutcome(sessionID, issuerDeviceID string) (PairingSessionOutcome, bool) {
	sessionID = strings.TrimSpace(sessionID)
	issuerDeviceID = strings.TrimSpace(issuerDeviceID)
	if sessionID == "" || issuerDeviceID == "" {
		return PairingSessionOutcome{}, false
	}

	pm.mu.Lock()
	defer pm.mu.Unlock()

	now := time.Now()
	pm.pruneLocked(now)

	rec, ok := pm.byID[sessionID]
	if !ok || rec.session.IssuerDeviceID != issuerDeviceID {
		return PairingSessionOutcome{}, false
	}
	if rec.status == PairingStatusPending && !rec.consuming && now.After(rec.session.ExpiresAt) {
		delete(pm.sessions, rec.session.Code)
		rec.status = PairingStatusExpired
		rec.finishedAt = now
		rec.closeDoneLocked()
	}
	return rec.outcomeLocked(), true
}

// WaitDelegatedSession waits until sessionID (owned by issuerDeviceID) transitions out of pending,
// expires, or ctx ends.
func (pm *PairingManager) WaitDelegatedSession(ctx context.Context, sessionID, issuerDeviceID string) (PairingSessionOutcome, bool) {
	if _, ok := pm.GetDelegatedSessionOutcome(sessionID, issuerDeviceID); !ok {
		return PairingSessionOutcome{}, false
	}
	return pm.WaitSession(ctx, sessionID)
}

// CancelDelegatedSession invalidates an unconsumed delegated pairing session owned by issuerDeviceID.
// Returns (found, canceled). Already-finished sessions return (true, false) without mutating them.
func (pm *PairingManager) CancelDelegatedSession(sessionID, issuerDeviceID string) (bool, bool) {
	sessionID = strings.TrimSpace(sessionID)
	issuerDeviceID = strings.TrimSpace(issuerDeviceID)
	if sessionID == "" || issuerDeviceID == "" {
		return false, false
	}

	pm.mu.Lock()
	defer pm.mu.Unlock()

	now := time.Now()
	pm.pruneLocked(now)

	rec, ok := pm.byID[sessionID]
	if !ok || rec.session.IssuerDeviceID != issuerDeviceID {
		return false, false
	}
	if rec.status != PairingStatusPending || rec.consuming {
		return true, false
	}
	delete(pm.sessions, rec.session.Code)
	rec.status = PairingStatusCanceled
	rec.finishedAt = now
	rec.closeDoneLocked()
	return true, true
}

// LookupDelegatedPairedDeviceForRevoke checks whether sessionID belongs to issuerDeviceID,
// completed pairing within maxWindow, and returns the newly paired device_id for targeted revocation.
// errCode is empty on success, "already_revoked" if already revoked, "not_found" if unknown/foreign,
// "not_paired" if not paired, or "window_expired" if past maxWindow.
func (pm *PairingManager) LookupDelegatedPairedDeviceForRevoke(sessionID, issuerDeviceID string, maxWindow time.Duration) (deviceID string, errCode string) {
	sessionID = strings.TrimSpace(sessionID)
	issuerDeviceID = strings.TrimSpace(issuerDeviceID)
	if sessionID == "" || issuerDeviceID == "" {
		return "", "not_found"
	}
	if maxWindow <= 0 {
		maxWindow = DelegatedRevokeWindow
	}

	pm.mu.Lock()
	defer pm.mu.Unlock()

	now := time.Now()
	pm.pruneLocked(now)

	rec, ok := pm.byID[sessionID]
	if !ok || rec.session.IssuerDeviceID != issuerDeviceID {
		return "", "not_found"
	}
	if rec.status == PairingStatusRevoked {
		if rec.device != nil {
			return rec.device.DeviceID, "already_revoked"
		}
		return "", "already_revoked"
	}
	if rec.status != PairingStatusPaired || rec.device == nil || strings.TrimSpace(rec.device.DeviceID) == "" {
		return "", "not_paired"
	}
	if !rec.finishedAt.IsZero() && now.Sub(rec.finishedAt) > maxWindow {
		return "", "window_expired"
	}
	return rec.device.DeviceID, ""
}

// MarkSessionRevoked records that the newly paired device minted by sessionID was revoked by its issuer.
func (pm *PairingManager) MarkSessionRevoked(sessionID string) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()

	rec, ok := pm.byID[sessionID]
	if !ok {
		return
	}
	rec.status = PairingStatusRevoked
	rec.finishedAt = time.Now()
	rec.closeDoneLocked()
}

// LatestSession returns the most recently generated unexpired session, if any.
func (pm *PairingManager) LatestSession() *PairingSession {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if pm.latestSession != nil && !pm.latestSession.IsExpired() {
		return pm.latestSession
	}
	return nil
}

// ValidateAndConsume validates the pairing code and immediately consumes/deletes it if valid.
// Legacy callers that do not invoke MarkSessionPaired/MarkSessionFailed must not leave the
// tracked session pinned in the consuming state.
func (pm *PairingManager) ValidateAndConsume(code string) bool {
	sess, ok := pm.ValidateAndConsumeSession(code)
	if !ok {
		return false
	}
	if sess != nil {
		pm.mu.Lock()
		if rec, exists := pm.byID[sess.SessionID]; exists && rec.status == PairingStatusPending {
			rec.consuming = false
			rec.status = PairingStatusPaired
			rec.finishedAt = time.Now()
			rec.closeDoneLocked()
			delete(pm.byID, sess.SessionID)
		}
		pm.mu.Unlock()
	}
	return true
}

// ValidateAndConsumeSession validates the pairing code, consumes it atomically to prevent replay,
// and returns the consumed PairingSession so callers can record the paired device outcome.
func (pm *PairingManager) ValidateAndConsumeSession(code string) (*PairingSession, bool) {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return nil, false
	}

	pm.mu.Lock()
	defer pm.mu.Unlock()

	session, ok := pm.sessions[code]
	if !ok {
		return nil, false
	}

	delete(pm.sessions, code)
	if pm.latestSession != nil && pm.latestSession.Code == code {
		pm.latestSession = nil
	}

	now := time.Now()
	if now.After(session.ExpiresAt) {
		if rec, exists := pm.byID[session.SessionID]; exists && rec.status == PairingStatusPending {
			rec.status = PairingStatusExpired
			rec.finishedAt = now
			rec.closeDoneLocked()
		}
		return nil, false
	}

	if rec, exists := pm.byID[session.SessionID]; exists && rec.status == PairingStatusPending {
		rec.consuming = true
	}

	return session, true
}

// MarkSessionPaired transitions a consumed pairing session to paired and wakes all waiters.
func (pm *PairingManager) MarkSessionPaired(sessionID string, device PairedDeviceSummary) {
	if strings.TrimSpace(sessionID) == "" {
		return
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()

	rec, ok := pm.byID[sessionID]
	if !ok || rec.status != PairingStatusPending {
		return
	}
	cp := device
	rec.consuming = false
	rec.status = PairingStatusPaired
	rec.device = &cp
	rec.finishedAt = time.Now()
	rec.closeDoneLocked()
}

// MarkSessionFailed transitions a consumed pairing session to failed (for example when credential
// generation or persistence fails after consuming the code) and wakes all waiters immediately.
func (pm *PairingManager) MarkSessionFailed(sessionID string) {
	if strings.TrimSpace(sessionID) == "" {
		return
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()

	rec, ok := pm.byID[sessionID]
	if !ok || rec.status != PairingStatusPending {
		return
	}
	rec.consuming = false
	rec.status = PairingStatusFailed
	rec.finishedAt = time.Now()
	rec.closeDoneLocked()
}

// MarkSessionExpired transitions a pairing session to expired and wakes all waiters immediately.
func (pm *PairingManager) MarkSessionExpired(sessionID string) {
	if strings.TrimSpace(sessionID) == "" {
		return
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()

	rec, ok := pm.byID[sessionID]
	if !ok || rec.status != PairingStatusPending {
		return
	}
	rec.consuming = false
	rec.status = PairingStatusExpired
	rec.finishedAt = time.Now()
	rec.closeDoneLocked()
}

// WaitSession blocks until the given pairing session completes (paired), expires, or ctx ends.
// Returns (_, false) when sessionID is unknown or has been evicted after retention expiry.
func (pm *PairingManager) WaitSession(ctx context.Context, sessionID string) (PairingSessionOutcome, bool) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return PairingSessionOutcome{}, false
	}

	pm.mu.Lock()
	now := time.Now()
	pm.pruneLocked(now)

	rec, ok := pm.byID[sessionID]
	if !ok {
		pm.mu.Unlock()
		return PairingSessionOutcome{}, false
	}

	if rec.status == PairingStatusPending && !rec.consuming && now.After(rec.session.ExpiresAt) {
		delete(pm.sessions, rec.session.Code)
		if pm.latestSession != nil && pm.latestSession.Code == rec.session.Code {
			pm.latestSession = nil
		}
		rec.status = PairingStatusExpired
		rec.finishedAt = now
		rec.closeDoneLocked()
	}

	if rec.status != PairingStatusPending {
		out := rec.outcomeLocked()
		pm.mu.Unlock()
		return out, true
	}

	doneCh := rec.done
	expiresAt := rec.session.ExpiresAt
	consuming := rec.consuming
	pm.mu.Unlock()

	if consuming {
		// Code was already consumed before expiry; wait for persistence to finish (or ctx cancellation)
		// instead of racing to expire an in-flight pairing.
		select {
		case <-doneCh:
		case <-ctx.Done():
		}
		pm.mu.Lock()
		out := rec.outcomeLocked()
		pm.mu.Unlock()
		return out, true
	}

	remaining := time.Until(expiresAt)
	if remaining <= 0 {
		pm.mu.Lock()
		if rec.status == PairingStatusPending && !rec.consuming {
			delete(pm.sessions, rec.session.Code)
			if pm.latestSession != nil && pm.latestSession.Code == rec.session.Code {
				pm.latestSession = nil
			}
			rec.status = PairingStatusExpired
			rec.finishedAt = time.Now()
			rec.closeDoneLocked()
		}
		stillConsuming := rec.status == PairingStatusPending && rec.consuming
		out := rec.outcomeLocked()
		pm.mu.Unlock()
		if stillConsuming {
			select {
			case <-doneCh:
			case <-ctx.Done():
			}
			pm.mu.Lock()
			out = rec.outcomeLocked()
			pm.mu.Unlock()
		}
		return out, true
	}

	timer := time.NewTimer(remaining)
	defer timer.Stop()

	select {
	case <-doneCh:
		pm.mu.Lock()
		out := rec.outcomeLocked()
		pm.mu.Unlock()
		return out, true
	case <-timer.C:
		pm.mu.Lock()
		if rec.status == PairingStatusPending && !rec.consuming {
			delete(pm.sessions, rec.session.Code)
			if pm.latestSession != nil && pm.latestSession.Code == rec.session.Code {
				pm.latestSession = nil
			}
			rec.status = PairingStatusExpired
			rec.finishedAt = time.Now()
			rec.closeDoneLocked()
		}
		stillConsuming := rec.status == PairingStatusPending && rec.consuming
		out := rec.outcomeLocked()
		pm.mu.Unlock()
		if stillConsuming {
			select {
			case <-doneCh:
			case <-ctx.Done():
			}
			pm.mu.Lock()
			out = rec.outcomeLocked()
			pm.mu.Unlock()
		}
		return out, true
	case <-ctx.Done():
		pm.mu.Lock()
		if rec.status == PairingStatusPending && !rec.consuming && time.Now().After(rec.session.ExpiresAt) {
			delete(pm.sessions, rec.session.Code)
			if pm.latestSession != nil && pm.latestSession.Code == rec.session.Code {
				pm.latestSession = nil
			}
			rec.status = PairingStatusExpired
			rec.finishedAt = time.Now()
			rec.closeDoneLocked()
		}
		out := rec.outcomeLocked()
		pm.mu.Unlock()
		return out, true
	}
}

// CleanupExpired purges all expired sessions from memory.
func (pm *PairingManager) CleanupExpired() {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	pm.pruneLocked(time.Now())
}

// pruneLocked marks expired pending sessions and removes stale finished records past retention TTL.
// It never evicts valid unexpired sessions; capacity eviction happens only when admitting a new session.
// Caller MUST hold pm.mu.
func (pm *PairingManager) pruneLocked(now time.Time) {
	for k, s := range pm.sessions {
		if now.After(s.ExpiresAt) {
			delete(pm.sessions, k)
			if rec, ok := pm.byID[s.SessionID]; ok && rec.status == PairingStatusPending && !rec.consuming {
				rec.status = PairingStatusExpired
				rec.finishedAt = now
				rec.closeDoneLocked()
			}
		}
	}
	if pm.latestSession != nil && now.After(pm.latestSession.ExpiresAt) {
		pm.latestSession = nil
	}

	for id, rec := range pm.byID {
		if rec.status == PairingStatusPending {
			if !rec.consuming && now.After(rec.session.ExpiresAt) {
				delete(pm.sessions, rec.session.Code)
				rec.status = PairingStatusExpired
				rec.finishedAt = now
				rec.closeDoneLocked()
			}
			continue
		}
		if !rec.finishedAt.IsZero() && now.Sub(rec.finishedAt) > pairingRetentionTTL {
			delete(pm.byID, id)
		}
	}
}

// evictIfAtCapacityLocked makes room for one newly generated session when pm.byID has reached
// maxTrackedSessions. Prefers evicting finished records first and never evicts consuming sessions.
// Caller MUST hold pm.mu.
func (pm *PairingManager) evictIfAtCapacityLocked(now time.Time) {
	for len(pm.byID) >= maxTrackedSessions {
		var oldestID string
		var oldestTime time.Time
		// Prefer evicting finished records first; never evict a consuming in-flight session.
		for id, rec := range pm.byID {
			if rec.status == PairingStatusPending {
				continue
			}
			ts := rec.finishedAt
			if ts.IsZero() {
				ts = rec.session.CreatedAt
			}
			if oldestID == "" || ts.Before(oldestTime) {
				oldestID = id
				oldestTime = ts
			}
		}
		if oldestID == "" {
			for id, rec := range pm.byID {
				if rec.consuming {
					continue
				}
				ts := rec.session.CreatedAt
				if oldestID == "" || ts.Before(oldestTime) {
					oldestID = id
					oldestTime = ts
				}
			}
		}
		if oldestID == "" {
			break
		}
		if rec := pm.byID[oldestID]; rec != nil {
			delete(pm.sessions, rec.session.Code)
			if pm.latestSession != nil && pm.latestSession.SessionID == oldestID {
				pm.latestSession = nil
			}
			if rec.status == PairingStatusPending {
				rec.status = PairingStatusExpired
				rec.finishedAt = now
				rec.closeDoneLocked()
			}
		}
		delete(pm.byID, oldestID)
	}
}

// GenerateDeviceCredentials produces a new device_id and device_token.
// device_id: "dev_" + 12 hex chars
// device_token: "tok_" + 64 hex chars (32 random bytes)
func GenerateDeviceCredentials() (deviceID, deviceToken string, err error) {
	idHex, err := randomHex(6)
	if err != nil {
		return "", "", fmt.Errorf("failed to generate device id: %w", err)
	}
	tokenHex, err := randomHex(32)
	if err != nil {
		return "", "", fmt.Errorf("failed to generate device token: %w", err)
	}

	return "dev_" + idHex, "tok_" + tokenHex, nil
}
