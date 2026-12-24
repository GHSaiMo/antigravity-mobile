package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

const (
	// Structured X-Mgy-Error header values for client-side friendly error diagnostics.
	ErrCodeUpstreamInvalidArg        = "upstream_invalid_argument"
	ErrCodeUpstreamFailedPrecond     = "upstream_failed_precondition"
	ErrCodeUpstreamHubWindowRequired = "upstream_hub_window_required"
	ErrCodeUpstreamContextOverflow = "upstream_context_overflow"
	ErrCodeUpstreamFiveHourLimit   = "upstream_five_hour_limit"
	ErrCodeUpstreamRateLimited     = "upstream_rate_limited"
	ErrCodeGeminiAPIKeyError       = "gemini_api_key_error"
	ErrCodeUpstreamAuthExpired     = "upstream_auth_expired"
	ErrCodeUpstreamNotFound        = "upstream_not_found"
	ErrCodeUpstreamProxyError      = "upstream_proxy_error"
	ErrCodeInvalidAttachments      = "invalid_attachments"
	ErrCodeInvalidImage            = "invalid_image"
	ErrCodeInvalidSlashCommand     = "invalid_slash_command"
	ErrCodeInvalidCascadeID        = "invalid_cascade_id"
	ErrCodePayloadTooLarge           = "payload_too_large"
	ErrCodeFileAccessRestricted      = "file_access_restricted"
	ErrCodeFileBinaryNotPreviewable  = "binary_file_not_previewable"
	ErrCodeFilePreviewLimitExceeded  = "preview_limit_exceeded"
	ErrCodeFileNotFound              = "file_not_found"
	ErrCodeDraftStale                = "draft_stale"
	ErrCodeDraftInFlight             = "draft_in_flight"
)

type compositeReadCloser struct {
	io.Reader
	io.Closer
}

// classifyUpstreamErrorHeader derives a stable X-Mgy-Error code from an upstream HTTP status
// and response body snippet (ConnectRPC JSON or plain text). Returns "" if statusCode < 400.
func classifyUpstreamErrorHeader(statusCode int, body []byte) string {
	if statusCode < 400 {
		return ""
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 4096 {
		trimmed = trimmed[:4096]
	}

	var codeField, errField, msgField string
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var obj map[string]interface{}
		if err := json.Unmarshal(trimmed, &obj); err == nil {
			if s, ok := obj["code"].(string); ok {
				codeField = strings.TrimSpace(strings.ToLower(s))
			}
			if s, ok := obj["error"].(string); ok {
				errField = strings.TrimSpace(strings.ToLower(s))
			}
			if s, ok := obj["message"].(string); ok {
				msgField = strings.TrimSpace(strings.ToLower(s))
			}
		}
	}

	lower := strings.ToLower(strings.TrimSpace(codeField + " " + errField + " " + msgField))
	if lower == "" {
		lower = strings.ToLower(string(trimmed))
	}

	// Preserve already-known gateway / relay error codes if echoed verbatim.
	switch codeField {
	case ErrCodeUpstreamUnavailable,
		ErrCodeUpstreamHubWindowRequired,
		ErrCodeInvalidAttachments,
		ErrCodeInvalidImage,
		ErrCodeInvalidSlashCommand,
		ErrCodeInvalidCascadeID,
		ErrCodePayloadTooLarge,
		ErrCodeFileAccessRestricted,
		ErrCodeFileBinaryNotPreviewable,
		ErrCodeFilePreviewLimitExceeded,
		ErrCodeFileNotFound,
		ErrCodeDraftStale,
		ErrCodeDraftInFlight:
		return codeField
	}

	if isHubWindowRequiredError(lower) {
		return ErrCodeUpstreamHubWindowRequired
	}

	// Antigravity 2.39.0: surface personal Gemini API key errors directly rather than
	// misclassifying them as account sign-in/auth-expired or subscription upgrade errors.
	if strings.Contains(lower, "api_key_invalid") ||
		strings.Contains(lower, "api key not valid") ||
		strings.Contains(lower, "invalid api key") ||
		strings.Contains(lower, "gemini api key") ||
		strings.Contains(lower, "generativelanguage.googleapis.com") ||
		strings.Contains(lower, "api_key_service_blocked") ||
		strings.Contains(lower, "billing not enabled") {
		return ErrCodeGeminiAPIKeyError
	}

	if strings.Contains(lower, "context length") ||
		strings.Contains(lower, "maximum context") ||
		strings.Contains(lower, "context window") ||
		strings.Contains(lower, "prompt is too long") ||
		strings.Contains(lower, "exceeded the context") ||
		strings.Contains(lower, "token limit exceeded") ||
		strings.Contains(lower, "payload size exceeds") ||
		strings.Contains(lower, "context_overflow") {
		return ErrCodeUpstreamContextOverflow
	}

	// Antigravity 2.39.0: distinguish rolling 5-hour usage limits from generic subscription upgrade prompts.
	if strings.Contains(lower, "5-hour") ||
		strings.Contains(lower, "5 hour") ||
		strings.Contains(lower, "five-hour") ||
		strings.Contains(lower, "five hour") ||
		strings.Contains(lower, "rolling_limit") ||
		strings.Contains(lower, "rolling usage limit") {
		return ErrCodeUpstreamFiveHourLimit
	}

	if statusCode == http.StatusTooManyRequests ||
		codeField == "resource_exhausted" ||
		strings.Contains(lower, "resource has been exhausted") ||
		strings.Contains(lower, "resource_exhausted") ||
		strings.Contains(lower, "rate limit") ||
		strings.Contains(lower, "quota exceeded") ||
		strings.Contains(lower, "too many requests") {
		return ErrCodeUpstreamRateLimited
	}

	if statusCode == http.StatusRequestEntityTooLarge ||
		strings.Contains(lower, "request body too large") ||
		strings.Contains(lower, "payload_too_large") {
		return ErrCodePayloadTooLarge
	}

	if statusCode == http.StatusUnauthorized ||
		statusCode == http.StatusForbidden ||
		codeField == "unauthenticated" ||
		codeField == "permission_denied" ||
		strings.Contains(lower, "unauthenticated") ||
		strings.Contains(lower, "invalid_grant") ||
		strings.Contains(lower, "login required") {
		return ErrCodeUpstreamAuthExpired
	}

	if statusCode == http.StatusNotFound ||
		codeField == "not_found" ||
		strings.Contains(lower, "trajectory has been deleted") ||
		strings.Contains(lower, "cascade not found") {
		return ErrCodeUpstreamNotFound
	}

	if codeField == "failed_precondition" || strings.Contains(lower, "failed_precondition") {
		return ErrCodeUpstreamFailedPrecond
	}

	if statusCode == http.StatusBadRequest || codeField == "invalid_argument" || strings.Contains(lower, "invalid_argument") {
		return ErrCodeUpstreamInvalidArg
	}

	if statusCode == http.StatusBadGateway || statusCode == http.StatusServiceUnavailable || statusCode == http.StatusGatewayTimeout {
		return ErrCodeUpstreamProxyError
	}

	return ""
}

// annotateUpstreamErrorHeader sets X-Mgy-Error on h if absent and statusCode >= 400.
func annotateUpstreamErrorHeader(h http.Header, statusCode int, body []byte) {
	if h == nil || statusCode < 400 || strings.TrimSpace(h.Get(HeaderMgyError)) != "" {
		return
	}
	if code := classifyUpstreamErrorHeader(statusCode, body); code != "" {
		h.Set(HeaderMgyError, code)
	}
}

// peekAndAnnotateUpstreamError inspects up to 4 KiB of an upstream error response body without
// consuming it, and sets X-Mgy-Error when not already present.
func peekAndAnnotateUpstreamError(resp *http.Response) {
	if resp == nil || resp.StatusCode < 400 || strings.TrimSpace(resp.Header.Get(HeaderMgyError)) != "" {
		return
	}
	var snippet []byte
	if resp.Body != nil && !strings.EqualFold(strings.TrimSpace(resp.Header.Get("Content-Encoding")), "gzip") {
		origBody := resp.Body
		buf := make([]byte, 4096)
		n, _ := io.ReadFull(origBody, buf)
		snippet = buf[:n]
		resp.Body = compositeReadCloser{
			Reader: io.MultiReader(bytes.NewReader(snippet), origBody),
			Closer: origBody,
		}
	}
	annotateUpstreamErrorHeader(resp.Header, resp.StatusCode, snippet)
}
