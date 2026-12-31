package cockpit

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/securefile"
)

const (
	storageKeyFile = "secure-account-storage.key"
	storageVersion = 1
	storageAlgo    = "AES-256-GCM"
	storageKeyID   = "local-secure-account-storage-v1"
)

// EncryptedAccountEnvelope represents the AES-256-GCM encrypted envelope used by Cockpit Tools.
type EncryptedAccountEnvelope struct {
	Version     int    `json:"version"`
	Kind        string `json:"kind"`
	Algorithm   string `json:"algorithm"`
	KeyID       string `json:"key_id"`
	Nonce       string `json:"nonce"`
	Ciphertext  string `json:"ciphertext"`
	EncryptedAt int64  `json:"encrypted_at"`
}

// CockpitScopeList represents OAuth granted_scopes in Cockpit Tools account files.
// Modern Cockpit Tools (Rust serde) stores granted_scopes as a space-delimited JSON string
// (Option<String>), while some integrations and tests emit a JSON string array.
// UnmarshalJSON accepts both formats (and null), and MarshalJSON emits the canonical
// space-delimited JSON string so SaveAccountDetail remains compatible with Cockpit Tools.
type CockpitScopeList []string

// UnmarshalJSON accepts either a space-delimited JSON string, a JSON array of strings, or null.
func (s *CockpitScopeList) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*s = nil
		return nil
	}
	if trimmed[0] == '"' {
		var raw string
		if err := json.Unmarshal(trimmed, &raw); err != nil {
			return err
		}
		fields := strings.Fields(raw)
		if len(fields) == 0 {
			*s = nil
		} else {
			*s = CockpitScopeList(fields)
		}
		return nil
	}
	var list []string
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return err
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, strings.Fields(item)...)
	}
	if len(out) == 0 {
		*s = nil
	} else {
		*s = CockpitScopeList(out)
	}
	return nil
}

// MarshalJSON encodes scopes as a space-delimited JSON string matching Cockpit Tools' Option<String>.
func (s CockpitScopeList) MarshalJSON() ([]byte, error) {
	if len(s) == 0 {
		return []byte("null"), nil
	}
	out := make([]string, 0, len(s))
	for _, item := range s {
		out = append(out, strings.Fields(item)...)
	}
	if len(out) == 0 {
		return []byte("null"), nil
	}
	return json.Marshal(strings.Join(out, " "))
}

// CockpitTokenData holds OAuth token information for an account.
type CockpitTokenData struct {
	AccessToken     string           `json:"access_token"`
	RefreshToken    string           `json:"refresh_token"`
	IDToken         string           `json:"id_token,omitempty"`
	ExpiryTimestamp int64            `json:"expiry_timestamp"`
	ExpiresIn       int64            `json:"expires_in,omitempty"`
	TokenType       string           `json:"token_type,omitempty"`
	Email           string           `json:"email,omitempty"`
	OAuthClientKey  string           `json:"oauth_client_key,omitempty"`
	IsGCPToS        *bool            `json:"is_gcp_tos,omitempty"`
	ProjectID       string           `json:"project_id,omitempty"`
	GrantedScopes   CockpitScopeList `json:"granted_scopes,omitempty"`
	SessionID       string           `json:"session_id,omitempty"`
}

// CockpitAccountDetail represents the full decrypted account document stored in ~/.antigravity_cockpit/accounts/<id>.json.
type CockpitAccountDetail struct {
	ID           string           `json:"id"`
	Email        string           `json:"email"`
	Name         *string          `json:"name"`
	PendingOAuth bool             `json:"pending_oauth,omitempty"`
	Disabled     bool             `json:"disabled"`
	CreatedAt    int64            `json:"created_at"`
	LastUsed     int64            `json:"last_used"`
	Token        CockpitTokenData `json:"token"`
	Quota        any              `json:"quota,omitempty"`
	// hasTokenField records whether the decrypted JSON explicitly included a non-null
	// "token" object (always present in real Cockpit Tools account files), allowing us
	// to distinguish unauthenticated cards ("token":{"refresh_token":""}) from minimal
	// legacy/test fixtures that omit the "token" key altogether.
	hasTokenField bool
}

// NeedsReauth reports whether this Cockpit Tools account has not completed OAuth
// (pending_oauth) or explicitly stores an empty refresh_token in its token object.
func (d *CockpitAccountDetail) NeedsReauth() bool {
	if d == nil {
		return false
	}
	if d.PendingOAuth {
		return true
	}
	return d.hasTokenField && strings.TrimSpace(d.Token.RefreshToken) == ""
}

func unmarshalCockpitAccountDetail(data []byte) (*CockpitAccountDetail, error) {
	var detail CockpitAccountDetail
	if err := json.Unmarshal(data, &detail); err != nil {
		return nil, err
	}
	var probe struct {
		Token json.RawMessage `json:"token"`
	}
	if json.Unmarshal(data, &probe) == nil {
		trimmed := bytes.TrimSpace(probe.Token)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			detail.hasTokenField = true
		}
	}
	return &detail, nil
}

var (
	cachedStorageKey        []byte
	cachedStorageKeyPath    string
	cachedStorageKeyModTime int64
	cachedStorageKeySize    int64
	cachedStorageKeyMu      sync.RWMutex
)

func invalidateStorageKeyCache() {
	cachedStorageKeyMu.Lock()
	clearBytes(cachedStorageKey)
	cachedStorageKey = nil
	cachedStorageKeyPath = ""
	cachedStorageKeyModTime = 0
	cachedStorageKeySize = 0
	cachedStorageKeyMu.Unlock()
}

// GetStorageKey reads the 32-byte AES-256 key from secure-account-storage.key, caching it in memory
// keyed by file path, mtime, and size so on-disk key rotation is picked up immediately.
func GetStorageKey() ([]byte, error) {
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return nil, err
	}
	keyPath := filepath.Join(dataDir, storageKeyFile)
	info, err := os.Stat(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read storage key file (%s): %w", keyPath, err)
	}
	modTime := info.ModTime().UnixNano()
	size := info.Size()

	cachedStorageKeyMu.RLock()
	if len(cachedStorageKey) == 32 &&
		cachedStorageKeyPath == keyPath &&
		cachedStorageKeyModTime == modTime &&
		cachedStorageKeySize == size {
		k := make([]byte, 32)
		copy(k, cachedStorageKey)
		cachedStorageKeyMu.RUnlock()
		return k, nil
	}
	cachedStorageKeyMu.RUnlock()

	cachedStorageKeyMu.Lock()
	defer cachedStorageKeyMu.Unlock()
	if len(cachedStorageKey) == 32 &&
		cachedStorageKeyPath == keyPath &&
		cachedStorageKeyModTime == modTime &&
		cachedStorageKeySize == size {
		k := make([]byte, 32)
		copy(k, cachedStorageKey)
		return k, nil
	}

	raw, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read storage key file (%s): %w", keyPath, err)
	}
	keyBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, fmt.Errorf("decode storage key: %w", err)
	}
	if len(keyBytes) != 32 {
		return nil, fmt.Errorf("invalid storage key length: %d (expected 32)", len(keyBytes))
	}
	if int64(len(raw)) == size {
		clearBytes(cachedStorageKey)
		cachedStorageKey = keyBytes
		cachedStorageKeyPath = keyPath
		cachedStorageKeyModTime = modTime
		cachedStorageKeySize = size
	}
	k := make([]byte, 32)
	copy(k, keyBytes)
	return k, nil
}

// IsSafeAccountIdentifier checks whether an account identifier or email input is free of
// path traversal characters or control bytes (SEC-10).
func IsSafeAccountIdentifier(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 256 || s == "." || s == ".." {
		return false
	}
	if strings.ContainsAny(s, "/\\\x00\r\n") || strings.Contains(s, "..") {
		return false
	}
	return filepath.Base(s) == s
}

func isSafeAccountFileID(id string) bool {
	return IsSafeAccountIdentifier(id)
}

// writeFileAtomic0600 writes data to path atomically via securefile.WriteFileAtomic,
// enforcing owner-only permissions (0600 on Unix; protected current-user DACL on Windows)
// and refusing symlink/directory targets fail-closed.
func writeFileAtomic0600(path string, data []byte) error {
	return securefile.WriteFileAtomic(path, data)
}

// safeSQLitePathArg normalizes a SQLite database path and prevents leading-dash option injection
// across all sqlite3 CLI versions (including SQLite < 3.43 where "--" is unsupported).
func safeSQLitePathArg(dbPath string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(dbPath))
	if clean == "" || clean == "." || strings.ContainsAny(clean, "\x00\r\n") {
		return "", fmt.Errorf("invalid sqlite database path")
	}
	if strings.HasPrefix(clean, "-") {
		clean = "." + string(filepath.Separator) + clean
	}
	return clean, nil
}

// ResolveAccountID takes an account ID or email and returns the canonical account UUID.
func ResolveAccountID(accountIDOrEmail string) (string, error) {
	target := strings.TrimSpace(accountIDOrEmail)
	if target == "" {
		return "", errors.New("empty account ID or email")
	}
	if !IsSafeAccountIdentifier(target) {
		return "", errors.New("invalid account identifier")
	}

	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return target, nil
	}
	idx, err := LoadAccountIndex(dataDir)
	if err != nil {
		return target, nil
	}

	targetLower := strings.ToLower(target)
	for _, acc := range idx.Accounts {
		if strings.EqualFold(acc.ID, target) || strings.ToLower(strings.TrimSpace(acc.Email)) == targetLower {
			if !isSafeAccountFileID(acc.ID) {
				return "", errors.New("corrupted account ID in index")
			}
			return acc.ID, nil
		}
	}
	return target, nil
}

// DecryptAccountDetail decrypts and loads account details from ~/.antigravity_cockpit/accounts/<id>.json.
func DecryptAccountDetail(accountIDOrEmail string) (*CockpitAccountDetail, error) {
	accountID, err := ResolveAccountID(accountIDOrEmail)
	if err != nil {
		return nil, err
	}
	return DecryptAccountByExactID(accountID)
}

// DecryptAccountByExactID decrypts an account file directly by canonical ID without re-reading accounts.json.
func DecryptAccountByExactID(accountID string) (*CockpitAccountDetail, error) {
	accountID = strings.TrimSpace(accountID)
	if !isSafeAccountFileID(accountID) {
		return nil, errors.New("invalid account ID")
	}

	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return nil, err
	}

	accountFilePath := filepath.Join(dataDir, "accounts", accountID+".json")
	docBytes, err := os.ReadFile(accountFilePath)
	if err != nil {
		return nil, fmt.Errorf("read account file (%s): %w", accountFilePath, err)
	}

	// Support both encrypted envelope and legacy plaintext JSON
	var envelope EncryptedAccountEnvelope
	if err := json.Unmarshal(docBytes, &envelope); err == nil && envelope.Algorithm == storageAlgo && envelope.Ciphertext != "" {
		key, kErr := GetStorageKey()
		if kErr != nil {
			return nil, fmt.Errorf("get storage key for decryption: %w", kErr)
		}
		nonce, nErr := base64.StdEncoding.DecodeString(strings.TrimSpace(envelope.Nonce))
		if nErr != nil || len(nonce) != 12 {
			return nil, fmt.Errorf("invalid nonce in account envelope: %v", nErr)
		}
		ciphertext, cErr := base64.StdEncoding.DecodeString(strings.TrimSpace(envelope.Ciphertext))
		if cErr != nil {
			return nil, fmt.Errorf("invalid ciphertext in account envelope: %v", cErr)
		}

		block, bErr := aes.NewCipher(key)
		if bErr != nil {
			return nil, fmt.Errorf("create aes cipher: %w", bErr)
		}
		aesgcm, gErr := cipher.NewGCM(block)
		if gErr != nil {
			return nil, fmt.Errorf("create gcm: %w", gErr)
		}

		plaintext, dErr := aesgcm.Open(nil, nonce, ciphertext, nil)
		if dErr != nil {
			return nil, fmt.Errorf("decrypt account envelope: %w", dErr)
		}

		detail, uErr := unmarshalCockpitAccountDetail(plaintext)
		if uErr != nil {
			return nil, fmt.Errorf("unmarshal decrypted account detail: %w", uErr)
		}
		return detail, nil
	}

	// Fallback to plain JSON
	detail, uErr := unmarshalCockpitAccountDetail(docBytes)
	if uErr != nil {
		return nil, fmt.Errorf("unmarshal plaintext account detail: %w", uErr)
	}
	return detail, nil
}

func decryptRawAccountMap(targetPath string, key []byte) (map[string]any, bool) {
	docBytes, err := os.ReadFile(targetPath)
	if err != nil {
		return nil, false
	}
	var plain []byte
	var envelope EncryptedAccountEnvelope
	if json.Unmarshal(docBytes, &envelope) == nil && envelope.Algorithm == storageAlgo && envelope.Ciphertext != "" {
		nonce, nErr := base64.StdEncoding.DecodeString(strings.TrimSpace(envelope.Nonce))
		ciphertext, cErr := base64.StdEncoding.DecodeString(strings.TrimSpace(envelope.Ciphertext))
		if nErr != nil || len(nonce) != 12 || cErr != nil {
			return nil, false
		}
		block, bErr := aes.NewCipher(key)
		if bErr != nil {
			return nil, false
		}
		aesgcm, gErr := cipher.NewGCM(block)
		if gErr != nil {
			return nil, false
		}
		decrypted, dErr := aesgcm.Open(nil, nonce, ciphertext, nil)
		if dErr != nil {
			return nil, false
		}
		plain = decrypted
	} else {
		plain = docBytes
	}
	dec := json.NewDecoder(strings.NewReader(string(plain)))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil || doc == nil {
		return nil, false
	}
	return doc, true
}

// SaveAccountDetail encrypts and writes account details back to ~/.antigravity_cockpit/accounts/<id>.json,
// preserving any unknown Cockpit Tools fields (tags, notes, protected_models, egress_proxy_url, token.email, etc.)
// already stored in the existing account document.
func SaveAccountDetail(acc *CockpitAccountDetail) error {
	if acc == nil || !isSafeAccountFileID(acc.ID) {
		return errors.New("cannot save nil account or invalid account ID")
	}

	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return err
	}
	accountsDir := filepath.Join(dataDir, "accounts")
	if err := os.MkdirAll(accountsDir, 0700); err != nil {
		return fmt.Errorf("create accounts dir: %w", err)
	}

	key, err := GetStorageKey()
	if err != nil {
		return fmt.Errorf("get storage key for encryption: %w", err)
	}

	targetPath := filepath.Join(accountsDir, acc.ID+".json")

	var plainBytes []byte
	if existingDoc, ok := decryptRawAccountMap(targetPath, key); ok {
		existingDoc["id"] = acc.ID
		if strings.TrimSpace(acc.Email) != "" {
			existingDoc["email"] = acc.Email
		}
		if acc.Name != nil {
			existingDoc["name"] = *acc.Name
		}
		existingDoc["disabled"] = acc.Disabled
		if _, had := existingDoc["pending_oauth"]; had || acc.PendingOAuth {
			existingDoc["pending_oauth"] = acc.PendingOAuth
		}
		if acc.CreatedAt > 0 {
			existingDoc["created_at"] = acc.CreatedAt
		}
		if acc.LastUsed > 0 {
			existingDoc["last_used"] = acc.LastUsed
		}
		if acc.Quota != nil {
			existingDoc["quota"] = acc.Quota
		}
		tokMap, _ := existingDoc["token"].(map[string]any)
		if tokMap == nil {
			tokMap = make(map[string]any)
		}
		if rawTok, mErr := json.Marshal(acc.Token); mErr == nil {
			dec := json.NewDecoder(strings.NewReader(string(rawTok)))
			dec.UseNumber()
			var updatedTok map[string]any
			if dec.Decode(&updatedTok) == nil {
				for k, v := range updatedTok {
					if v == nil {
						continue
					}
					tokMap[k] = v
				}
			}
		}
		existingDoc["token"] = tokMap
		plainBytes, err = json.Marshal(existingDoc)
	} else {
		plainBytes, err = json.Marshal(acc)
	}
	if err != nil {
		return fmt.Errorf("marshal account detail: %w", err)
	}

	nonce := make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return fmt.Errorf("generate nonce: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return fmt.Errorf("create aes cipher: %w", err)
	}
	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return fmt.Errorf("create gcm: %w", err)
	}

	ciphertext := aesgcm.Seal(nil, nonce, plainBytes, nil)

	envelope := EncryptedAccountEnvelope{
		Version:     storageVersion,
		Kind:        "antigravity",
		Algorithm:   storageAlgo,
		KeyID:       storageKeyID,
		Nonce:       base64.StdEncoding.EncodeToString(nonce),
		Ciphertext:  base64.StdEncoding.EncodeToString(ciphertext),
		EncryptedAt: time.Now().Unix(),
	}

	envelopeBytes, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal encrypted envelope: %w", err)
	}

	if err := securefile.WriteFileAtomic(targetPath, append(envelopeBytes, '\n')); err != nil {
		return fmt.Errorf("write account file: %w", err)
	}

	return nil
}

// ListAccountsFromStorage returns all decrypted accounts found in the Cockpit storage directory.
func ListAccountsFromStorage() ([]*CockpitAccountDetail, error) {
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return nil, err
	}
	idx, err := LoadAccountIndex(dataDir)
	if err != nil {
		return nil, err
	}
	if len(idx.Accounts) == 0 {
		return nil, os.ErrNotExist
	}

	results := make([]*CockpitAccountDetail, 0, len(idx.Accounts))
	for _, a := range idx.Accounts {
		detail, err := DecryptAccountByExactID(a.ID)
		if err != nil {
			continue
		}
		results = append(results, detail)
	}
	return results, nil
}
