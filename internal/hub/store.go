package hub

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/securefile"
)

const (
	hubNodesFilename          = "hub_nodes.json"
	hubNodeFilename           = "hub_node.json"
	DefaultJoinCodeTTL        = 15 * time.Minute
	maxJoinCodeFailedAttempts = 5
)

var safeNodeIDRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// persistedHubState is saved to ~/.multigravity/hub_nodes.json (0600).
type persistedHubState struct {
	HubSecret    string       `json:"hub_secret,omitempty"`
	ActiveFilter string       `json:"active_filter,omitempty"`
	Nodes        []NodeConfig `json:"nodes"`
}

// NodeCredentials is saved on a LAN node at ~/.multigravity/hub_node.json (0600).
type NodeCredentials struct {
	NodeID    string `json:"node_id"`
	NodeName  string `json:"node_name"`
	HubID     string `json:"hub_id,omitempty"`
	HubURL    string `json:"hub_url,omitempty"`
	NodeToken string `json:"node_token,omitempty"`
	HubSecret string `json:"hub_secret,omitempty"`
}

// Store manages persisted Hub cluster nodes, shared secret, join code, and active node filter.
type Store struct {
	mu                     sync.RWMutex
	path                   string
	hubSecret              string
	joinCode               string
	joinCodeExpiresAt      time.Time
	joinCodeTTL            time.Duration
	joinCodeFailedAttempts int
	nowFn                  func() time.Time
	activeFilter           string
	nodes                  map[string]NodeConfig
}

// NewStore loads or initializes the Hub cluster store under dataDir.
func NewStore(dataDir, secretOverride string) (*Store, error) {
	if strings.TrimSpace(dataDir) == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("resolve home dir: %w", err)
		}
		dataDir = filepath.Join(home, ".multigravity")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create hub data dir: %w", err)
	}

	now := time.Now()
	s := &Store{
		path:              filepath.Join(dataDir, hubNodesFilename),
		joinCode:          generateJoinCode(6),
		joinCodeExpiresAt: now.Add(DefaultJoinCodeTTL),
		joinCodeTTL:       DefaultJoinCodeTTL,
		nowFn:             time.Now,
		nodes:             make(map[string]NodeConfig),
	}

	if raw, err := os.ReadFile(s.path); err == nil && len(raw) > 0 {
		_ = securefile.Restrict(s.path)
		var state persistedHubState
		if err := json.Unmarshal(raw, &state); err == nil {
			s.hubSecret = strings.TrimSpace(state.HubSecret)
			s.activeFilter = normalizeFilter(state.ActiveFilter)
			for _, n := range state.Nodes {
				if id := SanitizeNodeID(n.ID); id != "" && strings.TrimSpace(n.BaseURL) != "" {
					n.ID = id
					n.BaseURL = NormalizeBaseURL(n.BaseURL)
					if strings.TrimSpace(n.Name) == "" {
						n.Name = n.ID
					}
					s.nodes[id] = n
				}
			}
		}
	}

	changed := false
	if sec := strings.TrimSpace(secretOverride); sec != "" {
		if s.hubSecret != sec {
			s.hubSecret = sec
			changed = true
		}
	} else if s.hubSecret == "" {
		s.hubSecret = randomHex(24)
		changed = true
	}

	if changed {
		_ = s.saveLocked()
	}
	return s, nil
}

// NewEphemeralStore creates an in-memory-only Hub store that never reads or writes hub_nodes.json.
// Used by standalone single-machine dual-upstream mode (`mgy -dual`).
func NewEphemeralStore() *Store {
	return &Store{
		path:        "",
		joinCodeTTL: DefaultJoinCodeTTL,
		nowFn:       time.Now,
		nodes:       make(map[string]NodeConfig),
	}
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	list := make([]NodeConfig, 0, len(s.nodes))
	for _, n := range s.nodes {
		list = append(list, n)
	}
	state := persistedHubState{
		HubSecret:    s.hubSecret,
		ActiveFilter: s.activeFilter,
		Nodes:        list,
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return securefile.WriteFileAtomic(s.path, data)
}

// Secret returns the Hub's shared cluster secret.
func (s *Store) Secret() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hubSecret
}

func (s *Store) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func (s *Store) effectiveJoinCodeTTL() time.Duration {
	if s.joinCodeTTL > 0 {
		return s.joinCodeTTL
	}
	return DefaultJoinCodeTTL
}

// JoinCode returns the current interactive LAN join code, or "" if it has expired.
func (s *Store) JoinCode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.joinCode == "" || (!s.joinCodeExpiresAt.IsZero() && s.now().After(s.joinCodeExpiresAt)) {
		return ""
	}
	return s.joinCode
}

// RotateJoinCode replaces the interactive join code with a fresh TTL and returns the new code.
func (s *Store) RotateJoinCode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.joinCode = generateJoinCode(6)
	s.joinCodeExpiresAt = s.now().Add(s.effectiveJoinCodeTTL())
	s.joinCodeFailedAttempts = 0
	return s.joinCode
}

// ActiveFilter returns "" (all) or the selected node ID.
func (s *Store) ActiveFilter() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.activeFilter
}

// SetActiveFilter sets the active node filter ("" or "all" resets to all nodes).
func (s *Store) SetActiveFilter(filter string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activeFilter = normalizeFilter(filter)
	_ = s.saveLocked()
	return s.activeFilter
}

func isReservedBuiltInNodeID(id string) bool {
	id = strings.TrimSpace(id)
	return id == "" || strings.EqualFold(id, LocalNodeID) || strings.EqualFold(id, LocalCLINodeID)
}

// UpsertNode adds or updates a remote node in the cluster store.
func (s *Store) UpsertNode(cfg NodeConfig) (NodeConfig, error) {
	cfg.BaseURL = NormalizeBaseURL(cfg.BaseURL)
	if cfg.BaseURL == "" {
		return NodeConfig{}, fmt.Errorf("base_url is required")
	}
	if strings.TrimSpace(cfg.Name) == "" {
		if u, err := url.Parse(cfg.BaseURL); err == nil && u.Hostname() != "" {
			cfg.Name = u.Hostname()
		} else {
			cfg.Name = "node"
		}
	}
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.ID = SanitizeNodeID(cfg.ID)
	if isReservedBuiltInNodeID(cfg.ID) {
		cfg.ID = SanitizeNodeID(cfg.Name)
		if isReservedBuiltInNodeID(cfg.ID) {
			cfg.ID = "node-" + randomHex(4)
		}
	}
	if cfg.AddedAt.IsZero() {
		cfg.AddedAt = time.Now()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if prev, ok := s.nodes[cfg.ID]; ok {
		if cfg.Token == "" {
			cfg.Token = prev.Token
		}
		if cfg.OS == "" {
			cfg.OS = prev.OS
		}
		if cfg.Version == "" {
			cfg.Version = prev.Version
		}
		if !prev.AddedAt.IsZero() {
			cfg.AddedAt = prev.AddedAt
		}
	}
	if cfg.Token == "" {
		cfg.Token = GenerateNodeToken()
	}
	s.nodes[cfg.ID] = cfg
	if err := s.saveLocked(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// UpdateVerifiedNodeBaseURL atomically migrates a node's BaseURL only if the node
// still exists, remains enabled, and still matches expectedToken and expectedBaseURL.
// Preserves all latest stored fields (such as a concurrent rename) instead of
// overwriting the store with a pre-verification snapshot.
func (s *Store) UpdateVerifiedNodeBaseURL(nodeID, expectedToken, expectedBaseURL, newBaseURL, fallbackName string) (NodeConfig, bool, error) {
	id := SanitizeNodeID(nodeID)
	expURL := NormalizeBaseURL(expectedBaseURL)
	nextURL := NormalizeBaseURL(newBaseURL)
	if id == "" || expectedToken == "" || expURL == "" || nextURL == "" {
		return NodeConfig{}, false, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	cur, ok := s.nodes[id]
	if !ok || !cur.Enabled {
		return NodeConfig{}, false, nil
	}
	if !ConstantTimeEquals(cur.Token, expectedToken) || NormalizeBaseURL(cur.BaseURL) != expURL {
		return NodeConfig{}, false, nil
	}
	prev := cur
	cur.BaseURL = nextURL
	if strings.TrimSpace(cur.Name) == "" && strings.TrimSpace(fallbackName) != "" {
		cur.Name = strings.TrimSpace(fallbackName)
	}
	s.nodes[id] = cur
	if err := s.saveLocked(); err != nil {
		s.nodes[id] = prev
		return NodeConfig{}, false, err
	}
	return cur, true, nil
}

// RemoveNode deletes a node by ID or name. Returns true if removed.
func (s *Store) RemoveNode(idOrName string) bool {
	key := strings.TrimSpace(idOrName)
	if key == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.nodes[key]; ok {
		delete(s.nodes, key)
		if s.activeFilter == key {
			s.activeFilter = ""
		}
		_ = s.saveLocked()
		return true
	}
	for id, n := range s.nodes {
		if strings.EqualFold(id, key) || strings.EqualFold(n.Name, key) {
			delete(s.nodes, id)
			if s.activeFilter == id {
				s.activeFilter = ""
			}
			_ = s.saveLocked()
			return true
		}
	}
	return false
}

// GetNode returns a node by exact ID or case-insensitive ID/Name match.
func (s *Store) GetNode(idOrName string) (NodeConfig, bool) {
	key := strings.TrimSpace(idOrName)
	if key == "" {
		return NodeConfig{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if n, ok := s.nodes[key]; ok {
		return n, true
	}
	for _, n := range s.nodes {
		if strings.EqualFold(n.ID, key) || strings.EqualFold(n.Name, key) {
			return n, true
		}
	}
	return NodeConfig{}, false
}

// ListNodes returns a snapshot slice of all registered remote nodes.
func (s *Store) ListNodes() []NodeConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]NodeConfig, 0, len(s.nodes))
	for _, n := range s.nodes {
		out = append(out, n)
	}
	return out
}

// ValidateNodeToken returns the matching NodeConfig if token matches any enabled node's token.
func (s *Store) ValidateNodeToken(token string) (NodeConfig, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return NodeConfig{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, n := range s.nodes {
		if !n.Enabled || n.Token == "" {
			continue
		}
		if ConstantTimeEquals(token, n.Token) {
			return n, true
		}
	}
	return NodeConfig{}, false
}

// AuthorizeJoin verifies either the Hub's shared cluster secret or the non-expired interactive join code.
func (s *Store) AuthorizeJoin(secret, joinCode string) bool {
	s.mu.RLock()
	wantSecret := s.hubSecret
	wantCode := s.joinCode
	codeExp := s.joinCodeExpiresAt
	now := s.now()
	s.mu.RUnlock()

	if sec := strings.TrimSpace(secret); sec != "" && wantSecret != "" && ConstantTimeEquals(sec, wantSecret) {
		return true
	}
	if code := strings.ToUpper(strings.TrimSpace(joinCode)); code != "" && wantCode != "" {
		if !codeExp.IsZero() && now.After(codeExp) {
			return false
		}
		if ConstantTimeEquals(code, strings.ToUpper(wantCode)) {
			return true
		}
	}
	return false
}

// ComputeHubAuthProof computes an HMAC-SHA256 proof showing that a LAN Hub possesses
// the shared cluster secret or active join code before a discovered node transmits credentials.
func ComputeHubAuthProof(credential, nonce string) string {
	cred := strings.TrimSpace(credential)
	n := strings.TrimSpace(nonce)
	if cred == "" || n == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(cred))
	_, _ = mac.Write([]byte("mgy-hub-auth-v1:"))
	_, _ = mac.Write([]byte(n))
	return hex.EncodeToString(mac.Sum(nil))
}

// ChallengeProofs computes Hub identity proofs over nonce using the high-entropy cluster secret.
// Short 6-char interactive join codes (30 bits) are intentionally NEVER used in unauthenticated
// HMAC challenge responses, because a single fast-HMAC response would permit offline brute force.
func (s *Store) ChallengeProofs(nonce string) (secretProof, codeProof string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.hubSecret != "" {
		secretProof = ComputeHubAuthProof(s.hubSecret, nonce)
	}
	return secretProof, ""
}

// RegisterNode atomically verifies join authorization (shared secret or non-expired single-use join code),
// enforces matching existing node_token when re-registering an already-registered node_id, issues an
// independent high-entropy random token for new nodes, persists the store, and immediately rotates a
// consumed join code. Returns the persisted NodeConfig, an HTTP status code, and any error.
func (s *Store) RegisterNode(secret, joinCode, reqNodeToken string, cfg NodeConfig) (NodeConfig, int, error) {
	cfg.BaseURL = NormalizeBaseURL(cfg.BaseURL)
	if cfg.BaseURL == "" {
		return NodeConfig{}, 400, fmt.Errorf("base_url is required")
	}
	if strings.TrimSpace(cfg.Name) == "" {
		if u, err := url.Parse(cfg.BaseURL); err == nil && u.Hostname() != "" {
			cfg.Name = u.Hostname()
		} else {
			cfg.Name = "node"
		}
	}
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.ID = SanitizeNodeID(cfg.ID)
	if isReservedBuiltInNodeID(cfg.ID) {
		cfg.ID = SanitizeNodeID(cfg.Name)
		if isReservedBuiltInNodeID(cfg.ID) {
			cfg.ID = "node-" + randomHex(4)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	sec := strings.TrimSpace(secret)
	code := strings.ToUpper(strings.TrimSpace(joinCode))
	secretOK := sec != "" && s.hubSecret != "" && ConstantTimeEquals(sec, s.hubSecret)
	codeOK := !secretOK && code != "" && s.joinCode != "" &&
		(s.joinCodeExpiresAt.IsZero() || !now.After(s.joinCodeExpiresAt)) &&
		ConstantTimeEquals(code, strings.ToUpper(s.joinCode))
	if !secretOK && !codeOK {
		if code != "" && s.joinCode != "" && (s.joinCodeExpiresAt.IsZero() || !now.After(s.joinCodeExpiresAt)) {
			s.joinCodeFailedAttempts++
			if s.joinCodeFailedAttempts >= maxJoinCodeFailedAttempts {
				s.joinCode = ""
				s.joinCodeExpiresAt = time.Time{}
				s.joinCodeFailedAttempts = 0
			}
		}
		return NodeConfig{}, 401, fmt.Errorf("unauthorized: invalid hub secret or join code")
	}

	// Check for an existing registered node with the same ID (exact or case-insensitive).
	existingKey := ""
	var existing NodeConfig
	if prev, ok := s.nodes[cfg.ID]; ok {
		existingKey = cfg.ID
		existing = prev
	} else {
		for id, prev := range s.nodes {
			if strings.EqualFold(id, cfg.ID) {
				existingKey = id
				existing = prev
				break
			}
		}
	}

	if existingKey != "" {
		if !existing.Enabled {
			return NodeConfig{}, 403, fmt.Errorf("forbidden: node is disabled on hub")
		}
		reqTok := strings.TrimSpace(reqNodeToken)
		if reqTok == "" || existing.Token == "" || !ConstantTimeEquals(reqTok, existing.Token) {
			return NodeConfig{}, 403, fmt.Errorf("forbidden: existing node_id requires matching node_token to re-register")
		}
		cfg.ID = existingKey
		cfg.Token = existing.Token
		cfg.Static = existing.Static
		cfg.Enabled = existing.Enabled
		if cfg.OS == "" {
			cfg.OS = existing.OS
		}
		if cfg.Version == "" {
			cfg.Version = existing.Version
		}
		if !existing.AddedAt.IsZero() {
			cfg.AddedAt = existing.AddedAt
		} else {
			cfg.AddedAt = now
		}
	} else {
		cfg.Token = GenerateNodeToken()
		cfg.AddedAt = now
	}

	s.nodes[cfg.ID] = cfg
	if err := s.saveLocked(); err != nil {
		return cfg, 500, err
	}
	if codeOK {
		// Single-use join code: rotate immediately after a successful join.
		s.joinCode = generateJoinCode(6)
		s.joinCodeExpiresAt = now.Add(s.effectiveJoinCodeTTL())
		s.joinCodeFailedAttempts = 0
	}
	return cfg, 200, nil
}

// LoadOrCreateNodeCredentials loads or creates node-side credentials at <dataDir>/hub_node.json.
func LoadOrCreateNodeCredentials(dataDir, defaultName string) (NodeCredentials, error) {
	if strings.TrimSpace(dataDir) == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return NodeCredentials{}, err
		}
		dataDir = filepath.Join(home, ".multigravity")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return NodeCredentials{}, err
	}
	path := filepath.Join(dataDir, hubNodeFilename)
	var creds NodeCredentials
	if raw, err := os.ReadFile(path); err == nil && len(raw) > 0 {
		_ = securefile.Restrict(path)
		_ = json.Unmarshal(raw, &creds)
	}
	changed := false
	if strings.TrimSpace(creds.NodeName) == "" {
		creds.NodeName = strings.TrimSpace(defaultName)
		if creds.NodeName == "" {
			if hn, err := os.Hostname(); err == nil && hn != "" {
				creds.NodeName = strings.TrimSuffix(hn, ".local")
			} else {
				creds.NodeName = "node"
			}
		}
		changed = true
	}
	if strings.TrimSpace(creds.NodeID) == "" {
		base := SanitizeNodeID(creds.NodeName)
		if base == "" || strings.EqualFold(base, LocalNodeID) {
			base = "node"
		}
		creds.NodeID = base + "-" + randomHex(3)
		changed = true
	}
	if changed {
		_ = SaveNodeCredentials(dataDir, creds)
	}
	return creds, nil
}

// SaveNodeCredentials persists node-side Hub credentials with 0600 permissions.
func SaveNodeCredentials(dataDir string, creds NodeCredentials) error {
	if strings.TrimSpace(dataDir) == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dataDir = filepath.Join(home, ".multigravity")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dataDir, hubNodeFilename)
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}
	return securefile.WriteFileAtomic(path, data)
}

// ClusterFingerprint computes a non-reversible 16-hex-char fingerprint of a cluster secret
// for safe UDP LAN advertisement without ever putting plaintext secrets on the wire.
func ClusterFingerprint(secret string) string {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("mgy-hub-cluster-v1:" + secret))
	return hex.EncodeToString(sum[:8])
}

// GenerateNodeToken creates an independent high-entropy random auth token for a Hub node.
func GenerateNodeToken() string {
	return "mgy_node_" + randomHex(24)
}

// DeriveNodeToken derives a deterministic per-node auth token from a shared cluster secret and node ID.
// Deprecated: new Hub node registrations always use independent high-entropy random tokens via GenerateNodeToken.
func DeriveNodeToken(secret, nodeID string) string {
	mac := hmac.New(sha256.New, []byte(strings.TrimSpace(secret)))
	_, _ = mac.Write([]byte("mgy-node-v1:" + strings.TrimSpace(nodeID)))
	return "mgy_node_" + hex.EncodeToString(mac.Sum(nil)[:24])
}

// ConstantTimeEquals compares two non-empty secrets in constant time without leaking length.
func ConstantTimeEquals(got, want string) bool {
	if got == "" || want == "" {
		return false
	}
	g := sha256.Sum256([]byte(got))
	w := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(g[:], w[:]) == 1
}

// SanitizeNodeID normalizes a node ID into a safe URL/identifier-friendly token.
func SanitizeNodeID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = safeNodeIDRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-._")
	if len(s) > 48 {
		s = s[:48]
	}
	return s
}

// NormalizeBaseURL ensures an http(s) node base URL is scheme://host[:port] with no userinfo, path, query, or fragment.
func NormalizeBaseURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	if u.User != nil {
		return ""
	}
	if p := strings.TrimRight(u.Path, "/"); p != "" {
		return ""
	}
	u.User = nil
	u.Path = ""
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

// redactStaticNodeSpec strips any trailing `|<token>` and URL userinfo before logging or
// embedding a static node spec in error messages.
func redactStaticNodeSpec(spec string) string {
	raw := strings.TrimSpace(spec)
	if raw == "" {
		return ""
	}
	redactedToken := false
	if idx := strings.LastIndex(raw, "|"); idx >= 0 {
		raw = strings.TrimSpace(raw[:idx])
		redactedToken = true
	}
	prefix := ""
	target := raw
	if idx := strings.Index(raw, "="); idx > 0 && !strings.Contains(raw[:idx], "://") {
		prefix = raw[:idx+1]
		target = strings.TrimSpace(raw[idx+1:])
	}
	if u, err := url.Parse(target); err == nil && u.User != nil {
		target = u.Redacted()
	} else if at := strings.Index(target, "@"); at >= 0 {
		if schemeIdx := strings.Index(target, "://"); schemeIdx >= 0 && schemeIdx+3 < at {
			target = target[:schemeIdx+3] + "[REDACTED]@" + target[at+1:]
		}
	}
	out := prefix + target
	if redactedToken {
		out += "|[REDACTED]"
	}
	return out
}

// ParseStaticNodeSpec parses specs like:
//   - "http://192.168.50.12:58900"
//   - "M1=http://192.168.50.12:58900"
//   - "M1=http://192.168.50.12:58900|tok_abc123"
//   - "192.168.50.12:58900"
func ParseStaticNodeSpec(spec string) (NodeConfig, error) {
	raw := strings.TrimSpace(spec)
	if raw == "" {
		return NodeConfig{}, fmt.Errorf("empty node spec")
	}
	var name, token string
	if idx := strings.LastIndex(raw, "|"); idx > 0 {
		token = strings.TrimSpace(raw[idx+1:])
		raw = strings.TrimSpace(raw[:idx])
	}
	if idx := strings.Index(raw, "="); idx > 0 && !strings.Contains(raw[:idx], "://") {
		name = strings.TrimSpace(raw[:idx])
		raw = strings.TrimSpace(raw[idx+1:])
	}
	baseURL := NormalizeBaseURL(raw)
	if baseURL == "" {
		return NodeConfig{}, fmt.Errorf("invalid node url: %q", redactStaticNodeSpec(spec))
	}
	if name == "" {
		if u, err := url.Parse(baseURL); err == nil {
			name = u.Hostname()
		}
	}
	id := SanitizeNodeID(name)
	if id == "" || strings.EqualFold(id, LocalNodeID) {
		id = "node-" + randomHex(4)
	}
	return NodeConfig{
		ID:      id,
		Name:    name,
		BaseURL: baseURL,
		Token:   token,
		Static:  true,
		Enabled: true,
		AddedAt: time.Now(),
	}, nil
}

func normalizeFilter(f string) string {
	f = strings.TrimSpace(f)
	if f == "" || strings.EqualFold(f, "all") || f == "*" {
		return ""
	}
	return f
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Errorf("hub: crypto/rand failed: %w", err))
	}
	return hex.EncodeToString(b)
}

func generateJoinCode(length int) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]byte, length)
	max := big.NewInt(int64(len(alphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic(fmt.Errorf("hub: crypto/rand failed: %w", err))
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out)
}
