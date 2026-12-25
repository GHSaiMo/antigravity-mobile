package logx

import (
	"bytes"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	// DefaultRingCapacity is the default number of recent log lines retained in memory.
	DefaultRingCapacity = 600
	// MaxRingLineBytes caps individual stored lines to keep memory bounded (~512 KiB worst case).
	MaxRingLineBytes = 1024
)

// RingBuffer is a thread-safe in-memory circular line buffer implementing io.Writer.
// It captures recent gateway log lines even when running in foreground mode without -log-file.
type RingBuffer struct {
	mu               sync.Mutex
	lines            []string
	cap              int
	next             int
	count            int
	partial          strings.Builder
	partialTruncated bool
}

// NewRingBuffer creates an in-memory log ring buffer holding up to capacity lines.
func NewRingBuffer(capacity int) *RingBuffer {
	if capacity <= 0 {
		capacity = DefaultRingCapacity
	}
	return &RingBuffer{
		lines: make([]string, capacity),
		cap:   capacity,
	}
}

var defaultRing = NewRingBuffer(DefaultRingCapacity)

// DefaultRingBuffer returns the process-wide in-memory log buffer automatically fed by Init.
func DefaultRingBuffer() *RingBuffer {
	return defaultRing
}

// Write implements io.Writer, splitting incoming bytes into newline-delimited entries
// without converting the entire input slice to a temporary string.
func (rb *RingBuffer) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	rb.mu.Lock()
	defer rb.mu.Unlock()

	const partialCap = MaxRingLineBytes + utf8.UTFMax
	remBytes := p
	for len(remBytes) > 0 {
		idx := bytes.IndexByte(remBytes, '\n')
		if idx < 0 {
			if rb.partial.Len() < partialCap {
				rem := partialCap - rb.partial.Len()
				if len(remBytes) > rem {
					rb.partial.Write(remBytes[:rem])
					rb.partialTruncated = true
				} else {
					rb.partial.Write(remBytes)
				}
			} else {
				rb.partialTruncated = true
			}
			break
		}
		chunk := remBytes[:idx]
		remBytes = remBytes[idx+1:]
		if rb.partial.Len() > 0 || rb.partialTruncated {
			rem := partialCap - rb.partial.Len()
			if rem > 0 {
				if len(chunk) > rem {
					rb.partial.Write(chunk[:rem])
					rb.partialTruncated = true
				} else {
					rb.partial.Write(chunk)
				}
			} else if len(chunk) > 0 {
				rb.partialTruncated = true
			}
			rb.appendLocked(rb.partial.String(), rb.partialTruncated)
			rb.partial.Reset()
			rb.partialTruncated = false
		} else {
			rb.appendLocked(string(chunk), false)
		}
	}
	return len(p), nil
}

// WriteString implements io.StringWriter, writing strings directly into the ring buffer
// without an intermediate []byte allocation.
func (rb *RingBuffer) WriteString(s string) (int, error) {
	if len(s) == 0 {
		return 0, nil
	}
	rb.mu.Lock()
	defer rb.mu.Unlock()

	const partialCap = MaxRingLineBytes + utf8.UTFMax
	origLen := len(s)
	for len(s) > 0 {
		idx := strings.IndexByte(s, '\n')
		if idx < 0 {
			if rb.partial.Len() < partialCap {
				rem := partialCap - rb.partial.Len()
				if len(s) > rem {
					rb.partial.WriteString(s[:rem])
					rb.partialTruncated = true
				} else {
					rb.partial.WriteString(s)
				}
			} else {
				rb.partialTruncated = true
			}
			break
		}
		chunk := s[:idx]
		s = s[idx+1:]
		if rb.partial.Len() > 0 || rb.partialTruncated {
			rem := partialCap - rb.partial.Len()
			if rem > 0 {
				if len(chunk) > rem {
					rb.partial.WriteString(chunk[:rem])
					rb.partialTruncated = true
				} else {
					rb.partial.WriteString(chunk)
				}
			} else if len(chunk) > 0 {
				rb.partialTruncated = true
			}
			rb.appendLocked(rb.partial.String(), rb.partialTruncated)
			rb.partial.Reset()
			rb.partialTruncated = false
		} else {
			rb.appendLocked(chunk, false)
		}
	}
	return origLen, nil
}

// trimUTF8PrefixLen returns the largest byte index <= maxBytes that does not split a valid UTF-8 rune.
func trimUTF8PrefixLen(s string, maxBytes int) int {
	if maxBytes <= 0 {
		return 0
	}
	if len(s) <= maxBytes {
		return len(s)
	}
	cut := maxBytes
	minCut := maxBytes - (utf8.UTFMax - 1)
	if minCut < 0 {
		minCut = 0
	}
	for cut > minCut && !utf8.RuneStart(s[cut]) {
		cut--
	}
	if !utf8.RuneStart(s[cut]) {
		return maxBytes
	}
	return cut
}

func (rb *RingBuffer) appendLocked(raw string, truncated bool) {
	line := strings.TrimRight(raw, "\r")
	if strings.TrimSpace(line) == "" {
		return
	}
	if len(line) > MaxRingLineBytes {
		line = line[:trimUTF8PrefixLen(line, MaxRingLineBytes)] + "…"
	} else if truncated {
		line += "…"
	}
	rb.lines[rb.next] = line
	rb.next = (rb.next + 1) % rb.cap
	if rb.count < rb.cap {
		rb.count++
	}
}

// Reset clears all buffered entries (primarily for tests).
func (rb *RingBuffer) Reset() {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	for i := range rb.lines {
		rb.lines[i] = ""
	}
	rb.next = 0
	rb.count = 0
	rb.partial.Reset()
	rb.partialTruncated = false
}

// RecentLines returns up to limit most recent raw lines in chronological order,
// along with the total number of lines currently buffered.
func (rb *RingBuffer) RecentLines(limit int) ([]string, int) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	total := rb.count
	if total == 0 {
		return []string{}, 0
	}
	if limit <= 0 || limit > total {
		limit = total
	}
	out := make([]string, limit)
	start := (rb.next - limit + rb.cap) % rb.cap
	for i := 0; i < limit; i++ {
		out[i] = rb.lines[(start+i)%rb.cap]
	}
	return out, total
}

// RecentSanitizedLines returns up to limit most recent log lines redacted for safe sharing.
func (rb *RingBuffer) RecentSanitizedLines(limit int) ([]string, int) {
	raw, total := rb.RecentLines(limit)
	if len(raw) == 0 {
		return raw, total
	}
	sanitized := make([]string, len(raw))
	for i, line := range raw {
		sanitized[i] = SanitizeDiagnosticLine(line)
	}
	return sanitized, total
}

var (
	rePairURI            = regexp.MustCompile(`(?i)\b(?:agy|antigravity|multigravity)://pair\?[^\s"'\\]+`)
	reURLUserinfo        = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/\s"'<>\\]+@)`)
	reAuthHeader         = regexp.MustCompile(`(?i)(authorization(?:\\?["'])?\s*[:=]\s*(?:\\?["'])?(?:bearer|basic)\s+)([^\s"'\r\n,;{}\\]+)`)
	reBearerToken        = regexp.MustCompile(`(?i)(\bbearer\s+)([A-Za-z0-9._\-+/=]{8,})`)
	reCookieQuoted       = regexp.MustCompile(`(?i)(\b(?:set-)?cookie(?:\\?["'])?\s*[:=]\s*\\?")([^"\\\r\n]+)`)
	reCookieHeader       = regexp.MustCompile(`(?i)(\b(?:set-)?cookie\s*:\s*)([^\r\n"'\\]+)`)
	reQuerySecret        = regexp.MustCompile(`(?i)([?&#](?:token|auth_token|access_token|refresh_token|id_token|device_token|relay_token|session_token|cf_tunnel_token|ticket|ws_ticket|code|invite_code|pk|secret|client_secret|hub_secret|key|api_key|apikey|auth|csrf|csrf_token|jwt|sig|signature|x-amz-signature|x-amz-credential|x-amz-security-token|g)=)([^&\s"'<>\\]+)`)
	reSensitiveKV        = regexp.MustCompile(`(?i)(\b(?:token|access_token|refresh_token|auth_token|admin_token|csrf_token|device_token|relay_token|session_token|cf_tunnel_token|id_token|csrf|ticket|ws_ticket|pair_code|pairing_code|invite_code|secret|hub_secret|client_secret|password|passwd|api_key|apikey|device_key|private_key|private_b64|e2ee_key_b64|e2ee_key|e2ee_salt|share_fragment|x-auth-token|x-admin-token|x-codeium-csrf-token|x-mgy-hub-token|agy_dt|agy_sidecar_st|agy_devpreview_st|cookie|set-cookie|jwt|sig|signature|x-amz-signature|pk)(?:\\?["'])?\s*[:=]\s*(?:\\?["'])?)([^\s"&,;'\]{}\\]+)`)
	reCLISecretFlag      = regexp.MustCompile(`(?i)((?:^|[\s"'(\[])--?(?:csrf[-_]?token|api[-_]?key|access[-_]?token|refresh[-_]?token|auth[-_]?token|relay[-_]?token|token|secret)(?:\s*=\s*|\s+)(?:\\?["'])?)([^\s"'\r\n,;{}\\]+)`)
	reMgyRelayToken      = regexp.MustCompile(`\bmgyr1\.[A-Za-z0-9._\-]+`)
	reMgyGuestToken      = regexp.MustCompile(`\bmgyg_[A-Za-z0-9_-]{12,}`)
	reMgyGuestTicket     = regexp.MustCompile(`\bmgygt_[A-Za-z0-9_-]{12,}`)
	reMgyNodeToken       = regexp.MustCompile(`\bmgy_node_[A-Za-z0-9_-]{16,}`)
	reMgyHubSecret       = regexp.MustCompile(`\bmgy_hub_[A-Za-z0-9_-]{16,}`)
	reTokToken           = regexp.MustCompile(`\btok_[A-Za-z0-9_-]{8,}`)
	reYa29Token          = regexp.MustCompile(`\bya29\.[A-Za-z0-9._\-]+`)
	reGoogleRefreshToken = regexp.MustCompile(`\b1//[A-Za-z0-9._\-]{16,}`)
	reJWTToken           = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)
	reSKToken            = regexp.MustCompile(`\b(?:sk|rk|pk)-[A-Za-z0-9_-]{16,}`)
	reGoogleAPIKey       = regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{20,}`)
	reGHToken            = regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9_]{20,}`)
	reEmailInLine        = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)
)

// MaskEmail masks the local-part of an email address (e.g. "alice@gmail.com" -> "a***@gmail.com"),
// preserving the domain for troubleshooting without exposing personal usernames in logs.
func MaskEmail(email string) string {
	trimmed := strings.TrimSpace(email)
	at := strings.IndexByte(trimmed, '@')
	if at <= 0 || at == len(trimmed)-1 {
		return trimmed
	}
	local := trimmed[:at]
	domain := trimmed[at+1:]
	if strings.HasSuffix(local, "***") {
		return trimmed
	}
	runes := []rune(local)
	return string(runes[:1]) + "***@" + domain
}

// SanitizeDiagnosticLine redacts tokens, pairing links, cookies, keys, CLI secret flags, emails, and credentials from a log line.
func SanitizeDiagnosticLine(line string) string {
	s := rePairURI.ReplaceAllString(line, "<redacted-pair-uri>")
	s = reURLUserinfo.ReplaceAllString(s, "${1}<redacted>@")
	s = reAuthHeader.ReplaceAllString(s, "${1}<redacted>")
	s = reBearerToken.ReplaceAllString(s, "${1}<redacted>")
	s = reCookieQuoted.ReplaceAllString(s, "${1}<redacted>")
	s = reCookieHeader.ReplaceAllString(s, "${1}<redacted>")
	s = reQuerySecret.ReplaceAllString(s, "${1}<redacted>")
	s = reSensitiveKV.ReplaceAllString(s, "${1}<redacted>")
	s = reCLISecretFlag.ReplaceAllString(s, "${1}<redacted>")
	s = reMgyRelayToken.ReplaceAllString(s, "mgyr1.<redacted>")
	s = reMgyGuestToken.ReplaceAllString(s, "mgyg_<redacted>")
	s = reMgyGuestTicket.ReplaceAllString(s, "mgygt_<redacted>")
	s = reMgyNodeToken.ReplaceAllString(s, "mgy_node_<redacted>")
	s = reMgyHubSecret.ReplaceAllString(s, "mgy_hub_<redacted>")
	s = reTokToken.ReplaceAllString(s, "tok_<redacted>")
	s = reYa29Token.ReplaceAllString(s, "ya29.<redacted>")
	s = reGoogleRefreshToken.ReplaceAllString(s, "1//<redacted>")
	s = reJWTToken.ReplaceAllString(s, "eyJ<redacted>")
	s = reSKToken.ReplaceAllString(s, "<redacted-key>")
	s = reGoogleAPIKey.ReplaceAllString(s, "AIza<redacted>")
	s = reGHToken.ReplaceAllString(s, "<redacted-gh-token>")
	if strings.IndexByte(s, '@') >= 0 {
		s = reEmailInLine.ReplaceAllStringFunc(s, func(match string) string {
			lower := strings.ToLower(match)
			at := strings.IndexByte(lower, '@')
			if at <= 0 {
				return match
			}
			local, domain := lower[:at], lower[at+1:]
			// Do not mangle Retina asset names (icon@2x.png / avatar@3x.webp) or git SSH remotes (git@github.com).
			if strings.HasPrefix(domain, "2x.") || strings.HasPrefix(domain, "3x.") {
				return match
			}
			if local == "git" && (domain == "github.com" || domain == "gitlab.com" || domain == "bitbucket.org") {
				return match
			}
			return MaskEmail(match)
		})
	}
	return s
}
