package notifier

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
	"sync"
)

const maxSkipTargetHashes = 256

type deliveredTargetRecorderKey struct{}

// DeliveredTargetRecorder collects privacy-safe hashed target identifiers for
// notifications that were successfully delivered by local senders on a node,
// allowing an upstream Hub to skip duplicate deliveries to those exact targets.
type DeliveredTargetRecorder struct {
	mu     sync.Mutex
	hashes map[string]struct{}
}

// WithDeliveredTargetRecorder attaches a new recorder to ctx.
func WithDeliveredTargetRecorder(ctx context.Context) (context.Context, *DeliveredTargetRecorder) {
	rec := &DeliveredTargetRecorder{
		hashes: make(map[string]struct{}),
	}
	return context.WithValue(ctx, deliveredTargetRecorderKey{}, rec), rec
}

func recordDeliveredTarget(ctx context.Context, hash string) {
	if ctx == nil || hash == "" {
		return
	}
	rec, ok := ctx.Value(deliveredTargetRecorderKey{}).(*DeliveredTargetRecorder)
	if !ok || rec == nil {
		return
	}
	rec.Record(hash)
}

// Record stores a validated target hash.
func (r *DeliveredTargetRecorder) Record(hash string) {
	if r == nil {
		return
	}
	hash = strings.TrimSpace(hash)
	if !isValidTargetHash(hash) {
		return
	}
	r.mu.Lock()
	if len(r.hashes) < maxSkipTargetHashes {
		r.hashes[hash] = struct{}{}
	}
	r.mu.Unlock()
}

// Hashes returns a deterministic sorted snapshot of recorded target hashes.
func (r *DeliveredTargetRecorder) Hashes() []string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.hashes) == 0 {
		return nil
	}
	out := make([]string, 0, len(r.hashes))
	for h := range r.hashes {
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

// HashPushTarget computes a zero-PII fingerprint ("<kind>:<32-hex>") for a push target
// such as an APNs device token, FCM registration token, or normalized webhook destination.
func HashPushTarget(kind, raw string) string {
	kind = strings.ToLower(strings.TrimSpace(kind))
	raw = strings.TrimSpace(raw)
	if kind == "" || raw == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(kind + "\x00" + raw))
	return kind + ":" + hex.EncodeToString(sum[:16])
}

// HashWebhookChannelTarget computes a stable fingerprint for an external webhook channel
// so identical Bark/Feishu/DingTalk/Telegram/Webhook destinations configured on both a node
// and a Hub are deduplicated without exposing URLs or secrets across the LAN wire.
func HashWebhookChannelTarget(ch PushChannel) string {
	chType := strings.ToLower(strings.TrimSpace(ch.Type))
	if chType == "" {
		return ""
	}
	if chType == PushChannelTypeTelegram {
		tok := strings.TrimSpace(ch.BotToken)
		chatID := strings.TrimSpace(ch.ChatID)
		if tok == "" || chatID == "" {
			return ""
		}
		return HashPushTarget("webhook", "telegram:"+tok+"|"+chatID)
	}
	rawURL := strings.TrimSpace(ch.URL)
	if rawURL == "" {
		return ""
	}
	norm := normalizeWebhookTargetURL(rawURL)
	return HashPushTarget("webhook", chType+":"+norm)
}

func normalizeWebhookTargetURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return strings.TrimRight(strings.TrimSpace(rawURL), "/")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	u.Fragment = ""
	return u.String()
}

func isValidTargetHash(h string) bool {
	idx := strings.IndexByte(h, ':')
	if idx <= 0 {
		return false
	}
	prefix := h[:idx]
	switch prefix {
	case "apns", "fcm", "webhook":
	default:
		return false
	}
	digest := h[idx+1:]
	if len(digest) != 32 {
		return false
	}
	for i := 0; i < len(digest); i++ {
		c := digest[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// SanitizeTargetHashes validates, deduplicates, sorts, and bounds a list of hashed push targets.
func SanitizeTargetHashes(hashes []string) []string {
	if len(hashes) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(hashes))
	out := make([]string, 0, min(len(hashes), maxSkipTargetHashes))
	for _, raw := range hashes {
		h := strings.ToLower(strings.TrimSpace(raw))
		if !isValidTargetHash(h) {
			continue
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
		if len(out) >= maxSkipTargetHashes {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

func targetHashSet(hashes []string) map[string]struct{} {
	if len(hashes) == 0 {
		return nil
	}
	m := make(map[string]struct{}, len(hashes))
	for _, raw := range hashes {
		h := strings.ToLower(strings.TrimSpace(raw))
		if isValidTargetHash(h) {
			m[h] = struct{}{}
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

func mergeTargetHashes(a, b []string) []string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	combined := make([]string, 0, len(a)+len(b))
	combined = append(combined, a...)
	combined = append(combined, b...)
	return SanitizeTargetHashes(combined)
}
