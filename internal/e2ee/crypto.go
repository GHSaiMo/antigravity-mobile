package e2ee

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"antigravity-mobile/internal/securefile"
)

const (
	// NonceSize is the standard 96-bit AES-GCM nonce length.
	NonceSize = 12
	// KeySize is the 256-bit AES-256-GCM key length.
	KeySize = 32
	// PairSalt is the domain-separation salt for pairing handshake key derivation.
	PairSalt = "mgy-e2ee-pair-v1"

	e2eePoolSmallCap  = 4 << 10   // 4 KiB
	e2eePoolMediumCap = 32 << 10  // 32 KiB
	e2eePoolLargeCap  = 256 << 10 // 256 KiB
)

var (
	e2eeSmallBufPool = sync.Pool{
		New: func() any { b := make([]byte, 0, e2eePoolSmallCap); return &b },
	}
	e2eeMediumBufPool = sync.Pool{
		New: func() any { b := make([]byte, 0, e2eePoolMediumCap); return &b },
	}
	e2eeLargeBufPool = sync.Pool{
		New: func() any { b := make([]byte, 0, e2eePoolLargeCap); return &b },
	}
)

// getE2EEBuf rents a zero-length byte slice with at least minCap capacity from a tiered sync.Pool.
// Callers must invoke the returned release function once finished using the slice.
func getE2EEBuf(minCap int) ([]byte, func()) {
	switch {
	case minCap <= e2eePoolSmallCap:
		bp := e2eeSmallBufPool.Get().(*[]byte)
		return (*bp)[:0], func() {
			if cap(*bp) == e2eePoolSmallCap {
				*bp = (*bp)[:0]
				e2eeSmallBufPool.Put(bp)
			}
		}
	case minCap <= e2eePoolMediumCap:
		bp := e2eeMediumBufPool.Get().(*[]byte)
		return (*bp)[:0], func() {
			if cap(*bp) == e2eePoolMediumCap {
				*bp = (*bp)[:0]
				e2eeMediumBufPool.Put(bp)
			}
		}
	case minCap <= e2eePoolLargeCap:
		bp := e2eeLargeBufPool.Get().(*[]byte)
		return (*bp)[:0], func() {
			if cap(*bp) == e2eePoolLargeCap {
				*bp = (*bp)[:0]
				e2eeLargeBufPool.Put(bp)
			}
		}
	default:
		return make([]byte, 0, minCap), func() {}
	}
}

type relayContextKey struct{}
type forcedE2EEExternalContextKey struct{}
type e2eeDecryptedContextKey struct{}

// WithRelayTransport marks a request/connection context as having arrived through the untrusted relay transport.
func WithRelayTransport(ctx context.Context) context.Context {
	return context.WithValue(ctx, relayContextKey{}, true)
}

// IsRelayTransport reports whether the request arrived through the untrusted relay transport.
func IsRelayTransport(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(relayContextKey{}).(bool)
	return v
}

// WithForcedE2EEExternalTransport marks a request that was tagged as RelayTransport solely by
// MGY_FORCE_E2EE=1 (wrapForceE2EEHandler) on the main HTTP server rather than by an in-process
// relay_v1 yamux stream. Security guards still treat it as untrusted external transport, while
// ExtractClientIP requires loopback or explicit MGY_TRUSTED_PROXY_CIDRS before trusting proxy headers.
func WithForcedE2EEExternalTransport(ctx context.Context) context.Context {
	return context.WithValue(ctx, forcedE2EEExternalContextKey{}, true)
}

// IsForcedE2EEExternalTransport reports whether the request was tagged via MGY_FORCE_E2EE=1
// rather than arriving over an authenticated in-process relay_v1 connection.
func IsForcedE2EEExternalTransport(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(forcedE2EEExternalContextKey{}).(bool)
	return v
}

// WithE2EEDecrypted marks an inner request context as having been cryptographically authenticated
// and decrypted inside /api/v1/e2ee/rpc (while still preserving IsRelayTransport for LAN-only guards).
func WithE2EEDecrypted(ctx context.Context, deviceID string) context.Context {
	return context.WithValue(ctx, e2eeDecryptedContextKey{}, strings.TrimSpace(deviceID))
}

// IsE2EEDecrypted reports whether the request was decrypted inside the E2EE RPC handler.
func IsE2EEDecrypted(ctx context.Context) bool {
	return DecryptedDeviceID(ctx) != ""
}

// DecryptedDeviceID returns the paired deviceID that cryptographically authenticated and decrypted
// the inner E2EE request context, or "" if the request did not come through E2EE decryption.
func DecryptedDeviceID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(e2eeDecryptedContextKey{}).(string)
	return strings.TrimSpace(v)
}

// Identity holds the gateway's persistent P-256 ECDH keypair.
type Identity struct {
	priv *ecdh.PrivateKey
	pub  *ecdh.PublicKey
}

type persistedIdentity struct {
	Curve      string `json:"curve"`
	PrivateB64 string `json:"private_b64"`
	PublicB64  string `json:"public_b64"`
}

// GenerateIdentity generates a fresh ephemeral P-256 ECDH keypair (useful for tests & clients).
func GenerateIdentity() (*Identity, error) {
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate P-256 key: %w", err)
	}
	return &Identity{priv: priv, pub: priv.PublicKey()}, nil
}

// LoadOrCreateIdentity loads ~/.multigravity/e2ee_identity.json or generates and persists a new P-256 keypair.
// Fails closed if an existing identity file is unreadable or corrupt instead of silently regenerating and overwriting it.
func LoadOrCreateIdentity(dataDir string) (*Identity, error) {
	path := filepath.Join(dataDir, "e2ee_identity.json")
	data, readErr := os.ReadFile(path)
	if readErr == nil {
		var saved persistedIdentity
		if err := json.Unmarshal(data, &saved); err != nil {
			return nil, fmt.Errorf("corrupt e2ee identity file %s: %w", path, err)
		}
		if strings.TrimSpace(saved.PrivateB64) == "" {
			return nil, fmt.Errorf("corrupt e2ee identity file %s: missing private_b64", path)
		}
		rawPriv, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(saved.PrivateB64))
		if err != nil {
			return nil, fmt.Errorf("corrupt e2ee identity file %s: invalid private_b64: %w", path, err)
		}
		priv, err := ecdh.P256().NewPrivateKey(rawPriv)
		if err != nil {
			return nil, fmt.Errorf("corrupt e2ee identity file %s: invalid P-256 key: %w", path, err)
		}
		_ = securefile.Restrict(path)
		return &Identity{priv: priv, pub: priv.PublicKey()}, nil
	}
	if !os.IsNotExist(readErr) {
		return nil, fmt.Errorf("read e2ee identity %s: %w", path, readErr)
	}

	id, err := GenerateIdentity()
	if err != nil {
		return nil, err
	}

	payload, err := json.MarshalIndent(persistedIdentity{
		Curve:      "P-256",
		PrivateB64: base64.RawURLEncoding.EncodeToString(id.priv.Bytes()),
		PublicB64:  id.PublicKeyB64(),
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := securefile.WriteFileAtomic(path, payload); err != nil {
		return nil, fmt.Errorf("persist e2ee identity %s: %w", path, err)
	}
	return id, nil
}

// PublicKeyB64 returns the 65-byte uncompressed SEC1 P-256 public key encoded as Base64URL (no padding).
func (id *Identity) PublicKeyB64() string {
	return base64.RawURLEncoding.EncodeToString(id.pub.Bytes())
}

// GatewayID returns a stable, non-secret gateway identifier derived from the persistent P-256 public key
// ("gw_" + first 16 hex chars of SHA-256(pubBytes)).
func (id *Identity) GatewayID() string {
	if id == nil || id.pub == nil {
		return ""
	}
	sum := sha256.Sum256(id.pub.Bytes())
	return "gw_" + hex.EncodeToString(sum[:8])
}

// GatewayIDFromPubKeyB64 derives the same stable gateway ID from a Base64-encoded 65-byte SEC1 P-256 public key.
func GatewayIDFromPubKeyB64(pubB64 string) string {
	raw, err := DecodeBase64Flexible(pubB64)
	if err != nil || len(raw) != 65 {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "gw_" + hex.EncodeToString(sum[:8])
}

// LoadOrCreateFallbackGatewayID returns a persisted random gateway ID under dataDir when E2EE identity is unavailable.
func LoadOrCreateFallbackGatewayID(dataDir string) string {
	path := filepath.Join(dataDir, "gateway_id")
	if b, err := os.ReadFile(path); err == nil {
		if s := strings.TrimSpace(string(b)); strings.HasPrefix(s, "gw_") && len(s) >= 8 {
			return s
		}
	}
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return ""
	}
	id := "gw_" + hex.EncodeToString(raw)
	_ = securefile.WriteFileAtomic(path, []byte(id+"\n"))
	return id
}

// ECDH computes the 32-byte raw P-256 ECDH shared secret with a peer's Base64URL-encoded 65-byte uncompressed public key.
func (id *Identity) ECDH(peerPubB64 string) ([]byte, error) {
	rawPeer, err := DecodeBase64Flexible(peerPubB64)
	if err != nil {
		return nil, fmt.Errorf("decode peer pubkey: %w", err)
	}
	peerPub, err := ecdh.P256().NewPublicKey(rawPeer)
	if err != nil {
		return nil, fmt.Errorf("invalid peer P-256 pubkey: %w", err)
	}
	secret, err := id.priv.ECDH(peerPub)
	if err != nil {
		return nil, fmt.Errorf("ecdh failed: %w", err)
	}
	return secret, nil
}

// DecodeBase64Flexible decodes Base64URL (raw or padded) or standard Base64.
func DecodeBase64Flexible(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("empty base64 string")
	}
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}

// HKDFSHA256 implements single-block (32-byte) RFC 5869 HKDF-SHA256.
// Identical implementation across Go, Swift CryptoKit, Android JCA, and Web Crypto API.
func HKDFSHA256(ikm, salt, info []byte) []byte {
	if len(salt) == 0 {
		salt = make([]byte, sha256.Size)
	}
	extract := hmac.New(sha256.New, salt)
	extract.Write(ikm)
	prk := extract.Sum(nil)

	expand := hmac.New(sha256.New, prk)
	expand.Write(info)
	expand.Write([]byte{0x01})
	return expand.Sum(nil) // 32 bytes
}

// DerivePairKey derives the one-time 32-byte AES-256-GCM key used for encrypted pairing handshakes.
func DerivePairKey(sharedSecret []byte, clientPubB64, gatewayPubB64 string) []byte {
	info := []byte("pair:" + strings.TrimSpace(clientPubB64) + ":" + strings.TrimSpace(gatewayPubB64))
	return HKDFSHA256(sharedSecret, []byte(PairSalt), info)
}

// DeriveDeviceKey derives the persistent 32-byte per-device AES-256-GCM key.
func DeriveDeviceKey(sharedSecret, salt []byte, deviceID string) []byte {
	info := []byte("mgy-e2ee-device-v1:" + strings.TrimSpace(deviceID))
	return HKDFSHA256(sharedSecret, salt, info)
}

// RandomBytes returns n cryptographically random bytes.
func RandomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

// NewAEAD constructs a goroutine-safe AES-256-GCM AEAD cipher from a 32-byte key.
func NewAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("invalid AES-256 key size %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// EncryptWithAEAD encrypts plaintext with a pre-built AES-256-GCM AEAD, returning
// `nonce(12B) || ciphertext || tag(16B)` in a single allocation.
func EncryptWithAEAD(gcm cipher.AEAD, plaintext, aad []byte) ([]byte, error) {
	if gcm == nil {
		return nil, errors.New("nil e2ee aead")
	}
	out := make([]byte, NonceSize, NonceSize+len(plaintext)+gcm.Overhead())
	if _, err := rand.Read(out[:NonceSize]); err != nil {
		return nil, err
	}
	return gcm.Seal(out, out[:NonceSize], plaintext, aad), nil
}

// EncryptWithAEADPooled encrypts plaintext into a pooled buffer returning `nonce(12B) || ciphertext || tag(16B)`.
// The caller MUST invoke release once the returned slice is no longer used.
func EncryptWithAEADPooled(gcm cipher.AEAD, plaintext, aad []byte) ([]byte, func(), error) {
	if gcm == nil {
		return nil, func() {}, errors.New("nil e2ee aead")
	}
	need := NonceSize + len(plaintext) + gcm.Overhead()
	buf, release := getE2EEBuf(need)
	out := buf[:NonceSize]
	if _, err := rand.Read(out[:NonceSize]); err != nil {
		release()
		return nil, func() {}, err
	}
	sealed := gcm.Seal(out, out[:NonceSize], plaintext, aad)
	return sealed, release, nil
}

// sealInPlaceWithNoncePrefix encrypts buf[NonceSize:] in-place using a freshly generated random
// 12-byte nonce stored in buf[:NonceSize]. Caller MUST ensure len(buf) >= NonceSize and
// cap(buf) >= len(buf)+gcm.Overhead() to avoid reallocation.
func sealInPlaceWithNoncePrefix(gcm cipher.AEAD, buf, aad []byte) ([]byte, error) {
	if gcm == nil {
		return nil, errors.New("nil e2ee aead")
	}
	if len(buf) < NonceSize {
		return nil, errors.New("e2ee buffer missing nonce prefix")
	}
	if _, err := rand.Read(buf[:NonceSize]); err != nil {
		return nil, err
	}
	return gcm.Seal(buf[:NonceSize], buf[:NonceSize], buf[NonceSize:], aad), nil
}

// DecryptWithAEADInPlace decrypts `nonce(12B) || ciphertext || tag(16B)` in-place,
// reusing frame[NonceSize:] storage for plaintext with zero heap allocation.
// Caller must NOT retain or read frame after calling this function.
func DecryptWithAEADInPlace(gcm cipher.AEAD, frame, aad []byte) ([]byte, error) {
	if gcm == nil {
		return nil, errors.New("nil e2ee aead")
	}
	if len(frame) < NonceSize+gcm.Overhead() {
		return nil, errors.New("e2ee frame too short")
	}
	nonce := frame[:NonceSize]
	ciphertext := frame[NonceSize:]
	return gcm.Open(ciphertext[:0], nonce, ciphertext, aad)
}

// DecryptWithAEAD decrypts `nonce(12B) || ciphertext || tag(16B)` using a pre-built AES-256-GCM AEAD.
func DecryptWithAEAD(gcm cipher.AEAD, frame, aad []byte) ([]byte, error) {
	if gcm == nil {
		return nil, errors.New("nil e2ee aead")
	}
	if len(frame) < NonceSize+gcm.Overhead() {
		return nil, errors.New("e2ee frame too short")
	}
	nonce := frame[:NonceSize]
	ciphertext := frame[NonceSize:]
	return gcm.Open(nil, nonce, ciphertext, aad)
}

// Encrypt encrypts plaintext with AES-256-GCM, returning `nonce(12B) || ciphertext || tag(16B)`.
func Encrypt(key, plaintext, aad []byte) ([]byte, error) {
	gcm, err := NewAEAD(key)
	if err != nil {
		return nil, err
	}
	return EncryptWithAEAD(gcm, plaintext, aad)
}

// Decrypt decrypts `nonce(12B) || ciphertext || tag(16B)` using AES-256-GCM.
func Decrypt(key, frame, aad []byte) ([]byte, error) {
	gcm, err := NewAEAD(key)
	if err != nil {
		return nil, err
	}
	return DecryptWithAEAD(gcm, frame, aad)
}

// FrameAAD builds canonical AAD binding device ID and direction ("c2s", "s2c", "ws-open", "ws-c2s", "ws-s2c").
func FrameAAD(deviceID, direction string) []byte {
	return []byte("mgy-e2ee-v1:" + strings.TrimSpace(deviceID) + ":" + direction)
}

// FrameSeqAAD builds canonical AAD binding device ID, direction ("ws-c2s", "ws-s2c"),
// and a monotonic per-connection frame sequence number to block replay, drop, and reordering.
func FrameSeqAAD(deviceID, direction string, seq uint64) []byte {
	return appendFrameSeqAAD(nil, strings.TrimSpace(deviceID), direction, seq)
}

// appendFrameSeqAAD appends canonical sequenced AAD into dst (e.g. a stack-allocated scratch array)
// so hot WebSocket frame loops allocate 0 bytes per frame.
func appendFrameSeqAAD(dst []byte, trimmedDeviceID, direction string, seq uint64) []byte {
	dst = append(dst, "mgy-e2ee-v1:"...)
	dst = append(dst, trimmedDeviceID...)
	dst = append(dst, ':')
	dst = append(dst, direction...)
	dst = append(dst, ':')
	return strconv.AppendUint(dst, seq, 10)
}

// PairFrameAAD builds canonical AAD for pairing handshake frames.
func PairFrameAAD(clientPubB64, direction string) []byte {
	return []byte("mgy-e2ee-pair-v1:" + strings.TrimSpace(clientPubB64) + ":" + direction)
}
