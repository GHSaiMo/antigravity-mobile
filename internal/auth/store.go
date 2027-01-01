package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/securefile"
)

// ErrDeviceNotFound indicates a requested device_id does not exist in AuthStore.
var ErrDeviceNotFound = errors.New("device not found")

var (
	saltMu     sync.RWMutex
	cachedSalt string
)

func resetAuthSaltCacheForTest() {
	saltMu.Lock()
	cachedSalt = ""
	saltMu.Unlock()
}

// PairedDevice represents an authorized device paired with the gateway.
type PairedDevice struct {
	DeviceID   string    `json:"device_id"`
	DeviceName string    `json:"device_name"`
	Platform   string    `json:"platform"` // ios / pwa / macos / other
	TokenHash  string    `json:"token_hash,omitempty"` // SEC-AUDIT L-4: omitempty hides empty hash from API listings
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	LastSeenIP string    `json:"last_seen_ip"`
	// DeviceKey is a client-generated stable identifier (browser localStorage / app keychain).
	// Re-pairing with the same key replaces the existing device instead of adding a duplicate.
	DeviceKey string `json:"device_key,omitempty"`
	// E2EEKeyB64 holds the base64url-encoded 32-byte per-device AES-256-GCM key for zero-knowledge relay transport.
	// Redacted by ListDevices() before any external API response.
	E2EEKeyB64 string `json:"e2ee_key_b64,omitempty"`
	// E2EEReady indicates this device has negotiated an E2EE session key and can safely use relay_v1.
	E2EEReady bool `json:"e2ee_ready,omitempty"`
	// IssuedByDeviceID records the root mobile device that authorized this device via delegated pairing.
	// Empty means paired directly on the desktop host (`mgy pair`).
	IssuedByDeviceID   string `json:"issued_by_device_id,omitempty"`
	IssuedByDeviceName string `json:"issued_by_device_name,omitempty"`
}

// lastSeenUpdate is a lightweight event sent to the AuthStore's background worker.
type lastSeenUpdate struct {
	deviceID   string
	remoteAddr string
}

// AuthStore manages paired devices and persists them to disk.
type AuthStore struct {
	mu        sync.RWMutex
	devices   map[string]PairedDevice // device_id -> PairedDevice
	tokenMap  map[string]string       // token_hash -> device_id
	e2eeAEADs     map[string]cipher.AEAD // device_id -> cached goroutine-safe AES-256-GCM AEAD
	lastPersisted map[string]time.Time   // device_id -> last time LastSeenAt was persisted to disk
	saveSeq       uint64                 // monotonic snapshot counter assigned under mu
	filePath      string

	// saveMu serializes disk writes outside mu so slow filesystem I/O never blocks ValidateToken RLock.
	saveMu       sync.Mutex
	lastSavedSeq uint64

	// P5: channel-based worker for UpdateLastSeen, avoiding per-request goroutine spawns.
	lastSeenCh chan lastSeenUpdate
	stopCh     chan struct{}
	workerDone chan struct{}
	bgMu       sync.Mutex
	bgClosed   bool
	bgWG       sync.WaitGroup
	closeOnce  sync.Once

	// S9: ticket store for short-lived one-time WebSocket / media authorization.
	wsTickets *WSTicketStore

	// Scoped short-lived session store for /gateway/sidecar-ui/ sub-resources.
	sidecarSessions *SidecarSessionStore

	// Ephemeral in-memory single-conversation scoped guest share store (fail-closed on restart).
	guestShares *GuestShareStore

	// Optional lifecycle hooks (e.g. purging APNs push tokens and closing active WebSockets
	// when a device is unpaired, cleared, or re-paired/rotated; waking dormant tunnels on device activity).
	onDeviceRemoved  func(deviceID string)
	onDeviceRotated  func(deviceID string)
	onDeviceActivity func(deviceID, remoteAddr string)
	onClearAll       func()
}

// SetOnDeviceRemoved registers a callback invoked after RemoveDevice succeeds.
func (s *AuthStore) SetOnDeviceRemoved(fn func(deviceID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onDeviceRemoved = fn
}

// SetOnDeviceRotated registers a callback invoked after AddDevice replaces/rotates an existing
// device's credentials (e.g. re-pairing with the same DeviceKey or DeviceID).
func (s *AuthStore) SetOnDeviceRotated(fn func(deviceID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onDeviceRotated = fn
}

// SetOnClearAll registers a callback invoked after ClearAll succeeds.
func (s *AuthStore) SetOnClearAll(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onClearAll = fn
}

// SetOnDeviceActivity registers a callback invoked asynchronously whenever an authenticated
// paired device makes a request (including LAN direct requests).
func (s *AuthStore) SetOnDeviceActivity(fn func(deviceID, remoteAddr string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onDeviceActivity = fn
}

func ensureTokenSalt(storePath string) (string, error) {
	saltMu.RLock()
	if cachedSalt != "" {
		s := cachedSalt
		saltMu.RUnlock()
		return s, nil
	}
	saltMu.RUnlock()

	saltMu.Lock()
	defer saltMu.Unlock()
	if cachedSalt != "" {
		return cachedSalt, nil
	}
	if s := strings.TrimSpace(os.Getenv("AUTH_SALT")); s != "" {
		cachedSalt = s
		return s, nil
	}
	s, err := loadOrCreateAuthSalt(storePath)
	if err != nil {
		return "", err
	}
	cachedSalt = s
	return s, nil
}

func getTokenSalt() string {
	s, err := ensureTokenSalt("")
	if err != nil {
		slog.Error("❌ [AuthStore] failed to initialize auth salt", "err", err)
		return ""
	}
	return s
}

// DefaultDataDir returns the active configuration and data directory (~/.multigravity or MULTIGRAVITY_DATA_DIR).
func DefaultDataDir() string {
	if custom := strings.TrimSpace(os.Getenv("MULTIGRAVITY_DATA_DIR")); custom != "" {
		return ResolvePath(custom)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".multigravity"
	}
	return filepath.Join(home, ".multigravity")
}

// DefaultAuthStorePath returns the path to the auth store file.
func DefaultAuthStorePath() string {
	if custom := strings.TrimSpace(os.Getenv("MULTIGRAVITY_AUTH_STORE_PATH")); custom != "" {
		return ResolvePath(custom)
	}
	if custom := strings.TrimSpace(os.Getenv("AUTH_STORE_PATH")); custom != "" {
		return ResolvePath(custom)
	}
	dir := DefaultDataDir()
	return filepath.Join(dir, "auth_store.json")
}

func loadOrCreateAuthSalt(storePath string) (string, error) {
	dir := ""
	if storePath != "" {
		dir = filepath.Dir(storePath)
	} else {
		dir = DefaultDataDir()
	}
	saltPath := filepath.Join(dir, "auth_salt")
	b, readErr := os.ReadFile(saltPath)
	if readErr == nil {
		s := strings.TrimSpace(string(b))
		if s == "" {
			return "", fmt.Errorf("auth_salt file %s is empty or corrupt", saltPath)
		}
		_ = securefile.Restrict(saltPath)
		return s, nil
	}
	if !os.IsNotExist(readErr) {
		return "", fmt.Errorf("read auth_salt %s: %w", saltPath, readErr)
	}
	raw := make([]byte, 32)
	// S7: if rand.Read fails we must not fall back to a predictable value — surface the failure.
	if _, err := rand.Read(raw); err != nil {
		slog.Error("❌ [AuthStore] crypto/rand.Read failed to generate salt", "err", err)
		return "", fmt.Errorf("generate auth salt: %w", err)
	}
	s := hex.EncodeToString(raw)
	if err := securefile.WriteFileAtomic(saltPath, []byte(s+"\n")); err != nil {
		return "", fmt.Errorf("persist auth_salt %s: %w", saltPath, err)
	}
	return s, nil
}

// HashToken computes a salted SHA-256 hash of the raw token.
// Format: "s256:" + hex(sha256(salt + ":" + rawToken))
func HashToken(rawToken string) string {
	salt := getTokenSalt()
	h := sha256.New()
	h.Write([]byte(salt))
	h.Write([]byte(":"))
	h.Write([]byte(rawToken))
	return "s256:" + hex.EncodeToString(h.Sum(nil))
}

// LegacyHashToken computes unsalted SHA-256 for backward compatibility with existing devices.
func LegacyHashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// ResolvePath resolves leading ~ to the current user's home directory.
func ResolvePath(path string) string {
	if strings.HasPrefix(path, "~/") || path == "~" {
		home, err := os.UserHomeDir()
		if err == nil {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// NewAuthStore creates a new AuthStore loading from filePath.
// If filePath is empty, defaults to DefaultAuthStorePath().
func NewAuthStore(filePath string) (*AuthStore, error) {
	if filePath == "" {
		filePath = DefaultAuthStorePath()
	}
	resolved := ResolvePath(filePath)

	salt, err := ensureTokenSalt(resolved)
	if err != nil || salt == "" {
		if err != nil {
			return nil, fmt.Errorf("cryptographic failure: failed to initialize secure auth salt: %w", err)
		}
		return nil, fmt.Errorf("cryptographic failure: failed to initialize secure auth salt")
	}

	store := &AuthStore{
		devices:    make(map[string]PairedDevice),
		tokenMap:   make(map[string]string),
		e2eeAEADs:     make(map[string]cipher.AEAD),
		lastPersisted: make(map[string]time.Time),
		filePath:      resolved,
		lastSeenCh: make(chan lastSeenUpdate, 64), // P5: buffered channel; drops when full (debounce handles correctness)
		stopCh:     make(chan struct{}),
		workerDone: make(chan struct{}),
	}

	if err := store.load(); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to load auth store from %s: %w", resolved, err)
	}

	store.wsTickets = NewWSTicketStore() // S9: one-time WS ticket store
	store.sidecarSessions = NewSidecarSessionStore()
	store.guestShares = NewGuestShareStore()

	if err := securefile.Restrict(resolved); err != nil && !os.IsNotExist(err) {
		slog.Warn(fmt.Sprintf("⚠️  [AuthStore] failed to enforce private permissions on %s", resolved), "err", err)
	}

	// P5: single background worker drains lastSeenCh so the hot auth middleware path
	// never needs to spawn a goroutine per request.
	go store.lastSeenWorker()

	return store, nil
}

// lastSeenWorker drains the lastSeenCh channel and calls UpdateLastSeen sequentially.
func (s *AuthStore) lastSeenWorker() {
	defer close(s.workerDone)
	for {
		select {
		case <-s.stopCh:
			return
		case upd := <-s.lastSeenCh:
			select {
			case <-s.stopCh:
				return
			default:
				s.UpdateLastSeen(upd.deviceID, upd.remoteAddr)
			}
		}
	}
}

// Close stops background workers/GC tickers and waits for any in-flight atomic disk write
// to finish (preventing t.TempDir() RemoveAll races in unit tests).
func (s *AuthStore) Close() {
	if s == nil || s.stopCh == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.bgMu.Lock()
		s.bgClosed = true
		s.bgMu.Unlock()
		close(s.stopCh)
		<-s.workerDone
		s.bgWG.Wait()
		if s.wsTickets != nil {
			s.wsTickets.Close()
		}
		if s.sidecarSessions != nil {
			s.sidecarSessions.Close()
		}
		if s.guestShares != nil {
			s.guestShares.Close()
		}
		s.saveMu.Lock()
		s.saveMu.Unlock()
	})
}

// EnqueueLastSeen sends a non-blocking update to the background worker.
// If the channel is full the update is silently dropped — the debounce logic
// in UpdateLastSeen ensures eventual consistency without data loss.
func (s *AuthStore) EnqueueLastSeen(deviceID, remoteAddr string) {
	if s.lastSeenCh == nil {
		return
	}
	if s.stopCh != nil {
		select {
		case <-s.stopCh:
			return
		default:
		}
		select {
		case <-s.stopCh:
		case s.lastSeenCh <- lastSeenUpdate{deviceID: deviceID, remoteAddr: remoteAddr}:
		default: // channel full — drop; the 30s debounce means we'll catch it next time
		}
		return
	}
	select {
	case s.lastSeenCh <- lastSeenUpdate{deviceID: deviceID, remoteAddr: remoteAddr}:
	default:
	}
}

// IssueWSTicket creates a short-lived one-time ticket for a device.
func (s *AuthStore) IssueWSTicket(deviceID string) (string, error) {
	if s.wsTickets == nil {
		s.wsTickets = NewWSTicketStore()
	}
	return s.wsTickets.Issue(deviceID)
}

// PeekWSTicketDevice returns the owning device ID of a valid, unexpired one-time ticket
// without consuming it (also verifying the device is still registered or admin-local).
func (s *AuthStore) PeekWSTicketDevice(ticket string) (string, bool) {
	if s == nil || s.wsTickets == nil || ticket == "" {
		return "", false
	}
	deviceID, ok := s.wsTickets.PeekDevice(ticket)
	if !ok || deviceID == "" {
		return "", false
	}
	dev, valid := s.resolveSessionDevice(deviceID)
	if !valid || dev == nil {
		return "", false
	}
	return dev.DeviceID, true
}

// ValidateWSTicket validates and consumes a one-time ticket, returning the paired device.
func (s *AuthStore) ValidateWSTicket(ticket string) (*PairedDevice, bool) {
	if s.wsTickets == nil || ticket == "" {
		return nil, false
	}
	deviceID, ok := s.wsTickets.Validate(ticket)
	if !ok || deviceID == "" {
		return nil, false
	}
	return s.resolveSessionDevice(deviceID)
}

// IssueSidecarSession creates a short-lived session token scoped to /gateway/sidecar-ui/.
func (s *AuthStore) IssueSidecarSession(deviceID string) (string, error) {
	return s.IssueSidecarSessionScoped(deviceID, sidecarSessionScopeSidecar)
}

// IssueSidecarSessionScoped creates a short-lived session token bound to deviceID and an explicit preview scope.
func (s *AuthStore) IssueSidecarSessionScoped(deviceID, scope string) (string, error) {
	if s.sidecarSessions == nil {
		s.sidecarSessions = NewSidecarSessionStore()
	}
	return s.sidecarSessions.IssueScoped(deviceID, scope)
}

// ValidateSidecarSession validates a scoped sidecar session token without consuming it,
// ensuring the underlying paired device has not been revoked.
func (s *AuthStore) ValidateSidecarSession(sessionToken string) (*PairedDevice, bool) {
	return s.ValidateSidecarSessionScoped(sessionToken, sidecarSessionScopeSidecar)
}

// ValidateSidecarSessionScoped validates a scoped preview session token for an exact scope without consuming it,
// ensuring the underlying paired device has not been revoked.
func (s *AuthStore) ValidateSidecarSessionScoped(sessionToken, scope string) (*PairedDevice, bool) {
	if s.sidecarSessions == nil || sessionToken == "" {
		return nil, false
	}
	deviceID, ok := s.sidecarSessions.ValidateScoped(sessionToken, scope)
	if !ok || deviceID == "" {
		return nil, false
	}
	return s.resolveSessionDevice(deviceID)
}

// RevokeDeviceSessions immediately invalidates all pending WS tickets and active sidecar
// UI session tokens associated with deviceID.
func (s *AuthStore) RevokeDeviceSessions(deviceID string) {
	if s == nil || strings.TrimSpace(deviceID) == "" {
		return
	}
	if s.wsTickets != nil {
		s.wsTickets.RevokeDevice(deviceID)
	}
	if s.sidecarSessions != nil {
		s.sidecarSessions.RevokeDevice(deviceID)
	}
}

// GuestShares returns the in-memory single-conversation guest share store, lazily initializing it if needed.
func (s *AuthStore) GuestShares() *GuestShareStore {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	gs := s.guestShares
	s.mu.RUnlock()
	if gs != nil {
		return gs
	}
	s.mu.Lock()
	if s.guestShares == nil {
		s.guestShares = NewGuestShareStore()
	}
	gs = s.guestShares
	s.mu.Unlock()
	return gs
}

func (s *AuthStore) resolveSessionDevice(deviceID string) (*PairedDevice, bool) {
	if strings.HasPrefix(deviceID, GuestDevicePrefix) {
		gs := s.GuestShares()
		if gs == nil {
			return nil, false
		}
		sh, ok := gs.GetByDeviceID(deviceID)
		if !ok || sh == nil || sh.Status != GuestShareStatusActive {
			return nil, false
		}
		return &PairedDevice{
			DeviceID:   sh.GuestDeviceID,
			DeviceName: "Guest Share",
			Platform:   "guest",
			CreatedAt:  sh.CreatedAt,
			LastSeenAt: time.Now(),
		}, true
	}
	if deviceID == "admin-local" {
		now := time.Now()
		return &PairedDevice{
			DeviceID:   "admin-local",
			DeviceName: "Local Administrator",
			Platform:   "local",
			CreatedAt:  now,
			LastSeenAt: now,
			LastSeenIP: "127.0.0.1",
		}, true
	}
	if strings.HasPrefix(deviceID, "lan-") {
		ip := strings.TrimPrefix(deviceID, "lan-")
		now := time.Now()
		return &PairedDevice{
			DeviceID:   deviceID,
			DeviceName: "LAN (" + ip + ")",
			Platform:   "lan",
			CreatedAt:  now,
			LastSeenAt: now,
			LastSeenIP: ip,
		}, true
	}
	s.mu.RLock()
	dev, exists := s.devices[deviceID]
	s.mu.RUnlock()
	if !exists {
		return nil, false
	}
	devCopy := dev
	return &devCopy, true
}

// load reads the store JSON from disk.
func (s *AuthStore) load() error {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}

	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}

	var list []PairedDevice
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.devices = make(map[string]PairedDevice, len(list))
	s.tokenMap = make(map[string]string, len(list))
	s.e2eeAEADs = make(map[string]cipher.AEAD, len(list))
	s.lastPersisted = make(map[string]time.Time, len(list))
	for _, dev := range list {
		s.devices[dev.DeviceID] = dev
		if !dev.LastSeenAt.IsZero() {
			s.lastPersisted[dev.DeviceID] = dev.LastSeenAt
		}
		if dev.TokenHash != "" {
			s.tokenMap[dev.TokenHash] = dev.DeviceID
		}
	}
	return nil
}

// snapshotLocked captures a point-in-time slice of devices and assigns a monotonically
// increasing sequence number. Caller MUST hold s.mu.Lock().
func (s *AuthStore) snapshotLocked() ([]PairedDevice, uint64) {
	s.saveSeq++
	seq := s.saveSeq
	list := make([]PairedDevice, 0, len(s.devices))
	for _, dev := range s.devices {
		list = append(list, dev)
	}
	return list, seq
}

// persistSnapshot writes a snapshot to disk atomically under saveMu (never holding s.mu).
// If a newer snapshot (higher seq) has already been persisted, the stale write is skipped
// so a concurrent UpdateLastSeen never overwrites a newly paired or revoked device (P1-5).
func (s *AuthStore) persistSnapshot(list []PairedDevice, seq uint64) error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	if seq < s.lastSavedSeq {
		return nil
	}

	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}

	if err := securefile.WriteFileAtomic(s.filePath, data); err != nil {
		return err
	}
	s.lastSavedSeq = seq
	return nil
}

// AddDevice adds or updates a paired device.
// When an existing device's token or E2EE key is replaced/rotated (e.g. re-pairing with the
// same DeviceKey), stale WS tickets and sidecar sessions are purged and onDeviceRotated fires.
func (s *AuthStore) AddDevice(dev PairedDevice) error {
	s.mu.Lock()
	oldDev, exists := s.devices[dev.DeviceID]
	rotated := exists && (oldDev.TokenHash != dev.TokenHash || oldDev.E2EEKeyB64 != dev.E2EEKeyB64)
	// If updating an existing device, remove its previous token to prevent orphaned active credentials
	if exists && oldDev.TokenHash != "" {
		delete(s.tokenMap, oldDev.TokenHash)
	}

	s.devices[dev.DeviceID] = dev
	if s.lastPersisted == nil {
		s.lastPersisted = make(map[string]time.Time)
	}
	if !dev.LastSeenAt.IsZero() {
		s.lastPersisted[dev.DeviceID] = dev.LastSeenAt
	}
	if s.e2eeAEADs != nil {
		delete(s.e2eeAEADs, dev.DeviceID)
	}
	if dev.TokenHash != "" {
		s.tokenMap[dev.TokenHash] = dev.DeviceID
	}
	snap, seq := s.snapshotLocked()
	rotateCb := s.onDeviceRotated
	s.mu.Unlock()

	err := s.persistSnapshot(snap, seq)
	if rotated {
		// In-memory credentials were already rotated; always invalidate old sessions/WS even if disk persistence failed.
		s.RevokeDeviceSessions(dev.DeviceID)
		if rotateCb != nil {
			rotateCb(dev.DeviceID)
		}
	}
	return err
}

// FindByDeviceKey returns the paired device registered with the given client device key.
func (s *AuthStore) FindByDeviceKey(key string) (PairedDevice, bool) {
	if key == "" {
		return PairedDevice{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.devices {
		if d.DeviceKey == key {
			return d, true
		}
	}
	return PairedDevice{}, false
}

// ValidateToken checks whether rawToken is valid and returns the paired device.
// Supports both modern salted hashes and legacy unsalted hashes for seamless migration.
func (s *AuthStore) ValidateToken(rawToken string) (*PairedDevice, bool) {
	if rawToken == "" {
		return nil, false
	}
	hash := HashToken(rawToken)

	s.mu.RLock()
	deviceID, ok := s.tokenMap[hash]
	isLegacy := false
	if !ok {
		// Fallback to legacy unsalted SHA-256 for backward compatibility
		legacyHash := LegacyHashToken(rawToken)
		deviceID, ok = s.tokenMap[legacyHash]
		if ok {
			isLegacy = true
		}
	}
	if !ok {
		s.mu.RUnlock()
		return nil, false
	}

	dev, exists := s.devices[deviceID]
	s.mu.RUnlock()

	if !exists {
		return nil, false
	}

	// S8: Transparent in-place migration — upgrade legacy unsalted hash to modern salted hash.
	// Re-verify d.TokenHash == expectedLegacy under write lock so a concurrent token rotation
	// for the same DeviceKey is never overwritten by a stale migration (LOW-01).
	if isLegacy && hash != "" {
		expectedLegacy := LegacyHashToken(rawToken)
		auditInfo("TOKEN_MIGRATION", "device_id", deviceID, "detail", "legacy unsalted hash upgraded to salted hash")
		s.bgMu.Lock()
		if s.bgClosed {
			s.bgMu.Unlock()
			devCopy := dev
			return &devCopy, true
		}
		if s.stopCh != nil {
			select {
			case <-s.stopCh:
				s.bgMu.Unlock()
				devCopy := dev
				return &devCopy, true
			default:
			}
		}
		s.bgWG.Add(1)
		s.bgMu.Unlock()
		go func() {
			defer s.bgWG.Done()
			s.mu.Lock()
			d, ok := s.devices[deviceID]
			if !ok || d.TokenHash != expectedLegacy {
				s.mu.Unlock()
				return
			}
			delete(s.tokenMap, expectedLegacy)
			d.TokenHash = hash
			s.devices[deviceID] = d
			s.tokenMap[hash] = deviceID
			snap, seq := s.snapshotLocked()
			s.mu.Unlock()
			_ = s.persistSnapshot(snap, seq)
		}()
	}

	devCopy := dev
	return &devCopy, true
}

// CleanIP extracts the IP address from a remote address (which may contain a port or IPv6 brackets).
func CleanIP(remoteAddr string) string {
	s := strings.TrimSpace(remoteAddr)
	host, _, err := net.SplitHostPort(s)
	if err == nil {
		return strings.Trim(strings.TrimSpace(host), "[]")
	}
	return strings.Trim(s, "[]")
}

// UpdateLastSeen asynchronously updates the last seen timestamp and IP for a device.
// Uses a fast read-lock debounce path to prevent write-lock contention on high-frequency requests.
func (s *AuthStore) UpdateLastSeen(deviceID, remoteAddr string) {
	cleanIP := CleanIP(remoteAddr)
	now := time.Now()

	// Fast read check: if last seen was updated within the last 30s with unchanged IP, skip disk work
	// while still firing the lightweight device-activity hook so dormant tunnels can wake immediately.
	s.mu.RLock()
	dev, ok := s.devices[deviceID]
	actCb := s.onDeviceActivity
	if !ok {
		s.mu.RUnlock()
		return
	}
	if now.Sub(dev.LastSeenAt) < 30*time.Second && dev.LastSeenIP == cleanIP {
		s.mu.RUnlock()
		if actCb != nil {
			actCb(deviceID, cleanIP)
		}
		return
	}
	s.mu.RUnlock()

	if actCb != nil {
		actCb(deviceID, cleanIP)
	}

	s.mu.Lock()
	dev, ok = s.devices[deviceID]
	if !ok {
		s.mu.Unlock()
		return
	}

	// Throttle disk writes: persist if last disk write for this device was >1m ago or IP changed.
	// Tracking lastPersisted separately from in-memory dev.LastSeenAt (debounced at 30s) ensures
	// continuously active clients still persist LastSeenAt every ~1m instead of being skipped forever.
	if s.lastPersisted == nil {
		s.lastPersisted = make(map[string]time.Time)
	}
	lastSaved, hasSaved := s.lastPersisted[deviceID]
	if !hasSaved {
		lastSaved = dev.LastSeenAt
	}
	shouldSave := now.Sub(lastSaved) > 1*time.Minute || dev.LastSeenIP != cleanIP

	dev.LastSeenAt = now
	dev.LastSeenIP = cleanIP
	s.devices[deviceID] = dev

	var snap []PairedDevice
	var seq uint64
	if shouldSave {
		s.lastPersisted[deviceID] = now
		snap, seq = s.snapshotLocked()
	}
	s.mu.Unlock()

	if shouldSave {
		_ = s.persistSnapshot(snap, seq)
	}
}

// ListDevices returns all paired devices without leaking secret fields.
func (s *AuthStore) ListDevices() []PairedDevice {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]PairedDevice, 0, len(s.devices))
	for _, dev := range s.devices {
		d := dev
		d.TokenHash = ""  // hide hash from external listing
		d.E2EEKeyB64 = "" // never leak E2EE session key in API listings
		result = append(result, d)
	}
	return result
}

// SetDeviceE2EEKey stores a device's 32-byte AES-256-GCM E2EE key and marks the device E2EE-ready.
func (s *AuthStore) SetDeviceE2EEKey(deviceID string, key []byte) error {
	if len(key) != 32 {
		return fmt.Errorf("invalid E2EE key length: %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return fmt.Errorf("init E2EE AES cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return fmt.Errorf("init E2EE GCM cipher: %w", err)
	}
	s.mu.Lock()
	dev, ok := s.devices[deviceID]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("device not found: %s", deviceID)
	}
	newKeyB64 := base64.RawURLEncoding.EncodeToString(key)
	rotated := dev.E2EEKeyB64 != "" && dev.E2EEKeyB64 != newKeyB64
	dev.E2EEKeyB64 = newKeyB64
	dev.E2EEReady = true
	s.devices[deviceID] = dev
	if s.e2eeAEADs == nil {
		s.e2eeAEADs = make(map[string]cipher.AEAD)
	}
	s.e2eeAEADs[deviceID] = aead
	snap, seq := s.snapshotLocked()
	rotateCb := s.onDeviceRotated
	s.mu.Unlock()
	err = s.persistSnapshot(snap, seq)
	if rotated {
		// Mirror AddDevice: rotating an existing E2EE key must immediately revoke stale sessions
		// and tear down any active E2EE WebSockets still bound to the superseded key.
		s.RevokeDeviceSessions(deviceID)
		if rotateCb != nil {
			rotateCb(deviceID)
		}
	}
	return err
}

// GetDeviceE2EEKey returns a copy of the 32-byte AES-256-GCM key for deviceID, if configured.
func (s *AuthStore) GetDeviceE2EEKey(deviceID string) ([]byte, bool) {
	if strings.HasPrefix(deviceID, GuestDevicePrefix) {
		return s.GuestShares().GetGuestE2EEKey(deviceID)
	}
	s.mu.RLock()
	dev, ok := s.devices[deviceID]
	s.mu.RUnlock()
	if !ok || !dev.E2EEReady || dev.E2EEKeyB64 == "" {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(dev.E2EEKeyB64)
	if err != nil || len(raw) != 32 {
		return nil, false
	}
	return raw, true
}

// GetDeviceE2EEAEAD returns a cached, goroutine-safe AES-256-GCM cipher.AEAD for deviceID.
// The cache is automatically invalidated whenever a device is added/rotated, updated, removed, cleared, or reloaded.
func (s *AuthStore) GetDeviceE2EEAEAD(deviceID string) (cipher.AEAD, bool) {
	if strings.HasPrefix(deviceID, GuestDevicePrefix) {
		return s.GuestShares().GetGuestE2EEAEAD(deviceID)
	}
	s.mu.RLock()
	dev, ok := s.devices[deviceID]
	if !ok || !dev.E2EEReady || dev.E2EEKeyB64 == "" {
		s.mu.RUnlock()
		return nil, false
	}
	if aead := s.e2eeAEADs[deviceID]; aead != nil {
		s.mu.RUnlock()
		return aead, true
	}
	keyB64 := dev.E2EEKeyB64
	s.mu.RUnlock()

	raw, err := base64.RawURLEncoding.DecodeString(keyB64)
	if err != nil || len(raw) != 32 {
		return nil, false
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, false
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, false
	}

	s.mu.Lock()
	cur, ok := s.devices[deviceID]
	if ok && cur.E2EEReady && cur.E2EEKeyB64 == keyB64 {
		if s.e2eeAEADs == nil {
			s.e2eeAEADs = make(map[string]cipher.AEAD)
		}
		s.e2eeAEADs[deviceID] = aead
		s.mu.Unlock()
		return aead, true
	}
	s.mu.Unlock()

	// Concurrent rotation/removal occurred while building AEAD: re-check cleanly.
	if !ok || !cur.E2EEReady || cur.E2EEKeyB64 == "" {
		return nil, false
	}
	return s.GetDeviceE2EEAEAD(deviceID)
}

// isWebOrLocalPlatform reports whether a paired device platform is a browser/local session
// that can bootstrap E2EE dynamically (or operates on LAN) and must not force a gateway
// back into legacy Cloudflare Tunnel dual-track mode.
func isWebOrLocalPlatform(platform string) bool {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "web", "pwa", "local", "lan":
		return true
	}
	return false
}

// LegacyNonE2EEActiveWindow bounds how long an inactive legacy (non-E2EE) mobile device
// can keep a gateway in Dual-Track Cloudflare Tunnel migration mode. Abandoned or reinstalled
// devices inactive beyond this window (aligned with the Worker's 14-day stale tunnel GC)
// no longer block retirement of legacy cloudflared tunnels.
const LegacyNonE2EEActiveWindow = 14 * 24 * time.Hour

// HasLegacyNonE2EEDevices reports whether there is at least one recently active paired native
// mobile device that has not yet upgraded to E2EE. Brand-new gateways (0 paired devices),
// browser-only non-E2EE entries (LAN/desktop web), and stale zombie devices inactive longer
// than LegacyNonE2EEActiveWindow return false so they migrate cleanly to E2EE relay_v1.
func (s *AuthStore) HasLegacyNonE2EEDevices() bool {
	return s.hasLegacyNonE2EEDevicesAt(time.Now())
}

func (s *AuthStore) hasLegacyNonE2EEDevicesAt(now time.Time) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, dev := range s.devices {
		if dev.E2EEReady || isWebOrLocalPlatform(dev.Platform) {
			continue
		}
		lastActive := dev.LastSeenAt
		if lastActive.IsZero() {
			lastActive = dev.CreatedAt
		}
		if !lastActive.IsZero() && now.Sub(lastActive) > LegacyNonE2EEActiveWindow {
			continue
		}
		return true
	}
	return false
}

// RemoveDevice removes a device by device_id.
func (s *AuthStore) RemoveDevice(deviceID string) error {
	s.mu.Lock()
	dev, ok := s.devices[deviceID]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrDeviceNotFound, deviceID)
	}

	delete(s.devices, deviceID)
	delete(s.tokenMap, dev.TokenHash)
	if s.lastPersisted != nil {
		delete(s.lastPersisted, deviceID)
	}
	if s.e2eeAEADs != nil {
		delete(s.e2eeAEADs, deviceID)
	}
	snap, seq := s.snapshotLocked()
	cb := s.onDeviceRemoved
	s.mu.Unlock()

	err := s.persistSnapshot(snap, seq)
	// In-memory device entry was already deleted; always revoke active sessions/WS even if disk persistence failed.
	s.RevokeDeviceSessions(deviceID)
	if cb != nil {
		cb(deviceID)
	}
	return err
}

// ClearAll removes all paired devices. Returns the number of removed devices.
func (s *AuthStore) ClearAll() (int, error) {
	s.mu.Lock()
	count := len(s.devices)
	s.devices = make(map[string]PairedDevice)
	s.tokenMap = make(map[string]string)
	s.e2eeAEADs = make(map[string]cipher.AEAD)
	s.lastPersisted = make(map[string]time.Time)
	snap, seq := s.snapshotLocked()
	cb := s.onClearAll
	s.mu.Unlock()

	err := s.persistSnapshot(snap, seq)
	// In-memory device table was already cleared; always revoke pending tickets, sidecar sessions,
	// and active WS/push handles even if disk persistence failed (matches RemoveDevice / AddDevice).
	if s.wsTickets != nil {
		s.wsTickets.ClearAll()
	}
	if s.sidecarSessions != nil {
		s.sidecarSessions.ClearAll()
	}
	if cb != nil {
		cb()
	}
	if err != nil {
		return 0, err
	}
	return count, nil
}

// HasDevice reports whether deviceID is currently registered as a paired device.
func (s *AuthStore) HasDevice(deviceID string) bool {
	if s == nil {
		return false
	}
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return false
	}
	s.mu.RLock()
	_, ok := s.devices[deviceID]
	s.mu.RUnlock()
	return ok
}

// HasDevices returns whether any devices are currently paired.
func (s *AuthStore) HasDevices() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.devices) > 0
}
