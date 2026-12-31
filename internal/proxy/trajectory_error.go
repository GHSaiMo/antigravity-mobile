package proxy

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	// Matches:
	// "API error (attempt 1): request failed: ..."
	// "API error (attempt 1 of 9): request failed: ..."
	// "(attempt 2/9): ..."
	// "Error (attempt 3): ..."
	attemptRegex = regexp.MustCompile(`(?i)^(.*?)\s*\(attempt\s+(\d+)(?:\s*(?:of|/)\s*(\d+))?\)\s*[:：\-]?\s*(.*)$`)

	// Matches formatted attempt string e.g. "API error (attempt 2/9 · 已重试 2 次): ..."
	attemptMergedRegex = regexp.MustCompile(`(?i)^(.*?)\s*\(attempt\s+(\d+)(?:\s*(?:of|/)\s*(\d+))?(?:\s*[·,]\s*[^)]*)?\)\s*[:：\-]?\s*(.*)$`)

	// Matches inline unparenthesized attempt indicators from Antigravity language_server logs/steps, e.g.:
	// "streamGenerateContent attempt 1 failed (TLS handshake timeout), retrying in 4s"
	// "attempt 2/9 failed: connection reset by peer"
	inlineAttemptRegex = regexp.MustCompile(`(?i)\battempt\s+(\d+)(?:\s*(?:of|/)\s*(\d+))?\b`)

	// Matches explicit backoff/retry phrasing from upstream language_server, e.g.:
	// "retrying in 4s", "retrying in 500ms", "retry in 2s", "will retry", "retrying..."
	explicitRetryingRegex = regexp.MustCompile(`(?i)(?:\bretrying\s+in\s+\d+(?:\.\d+)?\s*(?:ms|s|m|sec|secs|second|seconds)\b|\bretry\s+in\s+\d+(?:\.\d+)?\s*(?:ms|s|m|sec|secs|second|seconds)\b|\bwill\s+retry\b|\bretrying\.\.\.)`)
)

type parsedAttemptError struct {
	isAttempt   bool
	prefix      string // e.g., "API error"
	attempt     int    // e.g., 1
	maxAttempts int    // e.g., 9
	baseError   string // e.g., "request failed: Post ..."
}

func parseAttemptError(text string) parsedAttemptError {
	trimmed := strings.TrimSpace(text)
	m := attemptMergedRegex.FindStringSubmatch(trimmed)
	if len(m) == 0 {
		m = attemptRegex.FindStringSubmatch(trimmed)
	}
	if len(m) > 0 {
		prefix := strings.TrimSpace(m[1])
		if prefix == "" {
			prefix = "API error"
		}
		attempt, _ := strconv.Atoi(m[2])
		maxAttempts := 0
		if m[3] != "" {
			maxAttempts, _ = strconv.Atoi(m[3])
		}
		if maxAttempts == 0 {
			// Client retries 9 times by default for API errors
			if attempt <= 9 {
				maxAttempts = 9
			} else {
				maxAttempts = attempt
			}
		}
		baseError := strings.TrimSpace(m[4])
		return parsedAttemptError{
			isAttempt:   true,
			prefix:      prefix,
			attempt:     attempt,
			maxAttempts: maxAttempts,
			baseError:   baseError,
		}
	}

	return parsedAttemptError{
		isAttempt: false,
		baseError: trimmed,
	}
}

func formatAttemptError(prefix string, attempt, maxAttempts int, baseError string) string {
	if prefix == "" {
		prefix = "API error"
	}
	if maxAttempts > 0 {
		if attempt > 1 {
			return fmt.Sprintf("%s (attempt %d/%d · 已重试 %d 次): %s", prefix, attempt, maxAttempts, attempt, baseError)
		}
		return fmt.Sprintf("%s (attempt %d/%d): %s", prefix, attempt, maxAttempts, baseError)
	}
	if attempt > 1 {
		return fmt.Sprintf("%s (attempt %d · 已重试 %d 次): %s", prefix, attempt, attempt, baseError)
	}
	return fmt.Sprintf("%s (attempt %d): %s", prefix, attempt, baseError)
}

func tryMergeAttemptErrors(prev CascadeMessageItem, currRawText string) (CascadeMessageItem, bool) {
	if prev.Type != "error" {
		return prev, false
	}

	prevParsed := parseAttemptError(prev.Text)
	currParsed := parseAttemptError(currRawText)

	// Case 1: Both are attempt-based errors with matching base error
	if prevParsed.isAttempt && currParsed.isAttempt {
		if normalizeErrKey(prevParsed.baseError) == normalizeErrKey(currParsed.baseError) {
			newAttempt := currParsed.attempt
			if newAttempt <= prevParsed.attempt {
				newAttempt = prevParsed.attempt + 1
			}
			maxAttempts := currParsed.maxAttempts
			if maxAttempts == 0 {
				maxAttempts = prevParsed.maxAttempts
			}
			if maxAttempts == 0 {
				maxAttempts = 9
			}

			formatted := formatAttemptError(currParsed.prefix, newAttempt, maxAttempts, currParsed.baseError)
			prev.Text = formatted
			prev.Content = formatted
			prev.AttemptCount = newAttempt
			prev.MaxAttempts = maxAttempts
			return prev, true
		}
	}

	// Case 2: Curr is attempt error, but prev was exact same base error without attempt marker yet
	if currParsed.isAttempt && normalizeErrKey(prev.Text) == normalizeErrKey(currParsed.baseError) {
		newAttempt := currParsed.attempt
		if newAttempt < 2 {
			newAttempt = 2
		}
		maxAttempts := currParsed.maxAttempts
		if maxAttempts == 0 {
			maxAttempts = 9
		}
		formatted := formatAttemptError(currParsed.prefix, newAttempt, maxAttempts, currParsed.baseError)
		prev.Text = formatted
		prev.Content = formatted
		prev.AttemptCount = newAttempt
		prev.MaxAttempts = maxAttempts
		return prev, true
	}

	// Case 3: Both are non-attempt errors, but have identical normalized text (consecutive duplicate errors)
	if !prevParsed.isAttempt && !currParsed.isAttempt {
		if normalizeErrKey(prev.Text) == normalizeErrKey(currRawText) {
			curCount := prev.AttemptCount
			if curCount < 1 {
				curCount = 1
			}
			curCount++
			prev.AttemptCount = curCount
			prev.Text = fmt.Sprintf("%s (已重试 %d 次)", strings.TrimSpace(currRawText), curCount)
			prev.Content = prev.Text
			return prev, true
		}
	}

	return prev, false
}

func normalizeErrKey(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	// Strip trailing punctuation
	s = strings.TrimRight(s, ".:;, \t\r\n")
	return s
}

// ErrKindHubWindowRequired is returned by ClassifyErrorKind when Antigravity's built-in
// webview_browser tool fails because the conversation is not open in any desktop Hub window.
const ErrKindHubWindowRequired = "hub_window_required"

// ErrKindUpstreamStreamTimeout is returned by ClassifyErrorKind when desktop Antigravity's
// upstream model streaming call hits an idle timeout or context deadline exceeded.
const ErrKindUpstreamStreamTimeout = "upstream_stream_timeout"

func isHubWindowRequiredError(errText string) bool {
	if errText == "" {
		return false
	}
	s := strings.ToLower(errText)
	return strings.Contains(s, "conversation is not open in any hub window") ||
		strings.Contains(s, "conversation is not open in this hub window")
}

// ClassifyErrorKind classifies an error message into standard diagnostic categories:
// "hub_window_required", "api_key_error", "context_overflow", "rolling_limit_5h",
// "rate_limited", "auth_expired", "invalid_request", "upstream_overloaded",
// "upstream_stream_timeout", "network_error", "none", or ""
func ClassifyErrorKind(errText string) string {
	if errText == "" {
		return "none"
	}
	if isHubWindowRequiredError(errText) {
		return ErrKindHubWindowRequired
	}
	s := strings.ToLower(errText)
	if strings.Contains(s, "api_key_invalid") ||
		strings.Contains(s, "api key not valid") ||
		strings.Contains(s, "invalid api key") ||
		strings.Contains(s, "gemini api key") ||
		strings.Contains(s, "generativelanguage.googleapis.com") ||
		strings.Contains(s, "api_key_service_blocked") ||
		strings.Contains(s, "billing not enabled") {
		return "api_key_error"
	}
	if strings.Contains(s, "context length") ||
		strings.Contains(s, "maximum context") ||
		strings.Contains(s, "context window") ||
		strings.Contains(s, "prompt is too long") ||
		strings.Contains(s, "exceeded the context") ||
		strings.Contains(s, "token limit exceeded") ||
		strings.Contains(s, "payload size exceeds") ||
		strings.Contains(s, "context_overflow") {
		return "context_overflow"
	}
	if strings.Contains(s, "5-hour") ||
		strings.Contains(s, "5 hour") ||
		strings.Contains(s, "five-hour") ||
		strings.Contains(s, "five hour") ||
		strings.Contains(s, "rolling_limit") ||
		strings.Contains(s, "rolling usage limit") {
		return "rolling_limit_5h"
	}
	if strings.Contains(s, "429") ||
		strings.Contains(s, "resource has been exhausted") ||
		strings.Contains(s, "resource_exhausted") ||
		strings.Contains(s, "rate limit") ||
		strings.Contains(s, "quota exceeded") ||
		strings.Contains(s, "too many requests") {
		return "rate_limited"
	}
	if strings.Contains(s, "unauthenticated") ||
		strings.Contains(s, "invalid_grant") ||
		strings.Contains(s, "token expired") ||
		strings.Contains(s, "authentication failed") ||
		strings.Contains(s, "sign in again") ||
		strings.Contains(s, "login required") ||
		strings.Contains(s, "http 401") ||
		strings.Contains(s, "status 401") ||
		strings.Contains(s, "401 unauthorized") {
		return "auth_expired"
	}
	if strings.Contains(s, "invalid_argument") ||
		strings.Contains(s, "failed_precondition") ||
		strings.Contains(s, "http 400") ||
		strings.Contains(s, "status 400") ||
		strings.Contains(s, "400 bad request") ||
		strings.Contains(s, "bad request") ||
		strings.Contains(s, "unsupported model") ||
		strings.Contains(s, "model not found") ||
		strings.Contains(s, "thought_signature") ||
		strings.Contains(s, "invalid image") {
		return "invalid_request"
	}
	if strings.Contains(s, "503") ||
		strings.Contains(s, "529") ||
		strings.Contains(s, "overloaded") ||
		strings.Contains(s, "service unavailable") ||
		strings.Contains(s, "temporarily unavailable") ||
		strings.Contains(s, "internal server error") ||
		strings.Contains(s, "bad gateway") ||
		strings.Contains(s, "gateway timeout") ||
		strings.Contains(s, "http 500") ||
		strings.Contains(s, "http 502") ||
		strings.Contains(s, "http 504") {
		return "upstream_overloaded"
	}
	if strings.Contains(s, "stream idle timeout") ||
		strings.Contains(s, "context deadline exceeded") {
		return ErrKindUpstreamStreamTimeout
	}
	if strings.Contains(s, "connection refused") ||
		strings.Contains(s, "timeout") ||
		strings.Contains(s, "network error") ||
		strings.Contains(s, "dial tcp") ||
		strings.Contains(s, "eof") ||
		strings.Contains(s, "connection reset") ||
		strings.Contains(s, "broken pipe") ||
		strings.Contains(s, "tls handshake") ||
		strings.Contains(s, "no such host") ||
		strings.Contains(s, "temporary failure in name resolution") ||
		strings.Contains(s, "client connection lost") ||
		strings.Contains(s, "use of closed network connection") ||
		strings.Contains(s, "network is unreachable") ||
		strings.Contains(s, "http2: response body closed") ||
		strings.Contains(s, "stream error:") ||
		strings.Contains(s, "stream was interrupted") {
		return "network_error"
	}
	return ""
}

func isExplicitRetryBackoffText(text string) bool {
	return explicitRetryingRegex.MatchString(text)
}

func extractAttemptInfo(text string) (attempt int, maxAttempts int, hasAttempt bool, explicitRetry bool) {
	explicitRetry = isExplicitRetryBackoffText(text)
	if parsed := parseAttemptError(text); parsed.isAttempt {
		return parsed.attempt, parsed.maxAttempts, true, explicitRetry
	}
	if m := inlineAttemptRegex.FindStringSubmatch(text); len(m) > 0 {
		attempt, _ = strconv.Atoi(m[1])
		if m[2] != "" {
			maxAttempts, _ = strconv.Atoi(m[2])
		}
		if maxAttempts == 0 {
			if attempt <= 9 {
				maxAttempts = 9
			} else {
				maxAttempts = attempt
			}
		}
		return attempt, maxAttempts, true, explicitRetry
	}
	return 0, 0, false, explicitRetry
}

// IsNonRecoverableTerminalError reports whether errText belongs to an error category
// that cannot self-heal via automatic backoff retry and must surface immediately.
func IsNonRecoverableTerminalError(errText string) bool {
	switch ClassifyErrorKind(errText) {
	case ErrKindHubWindowRequired,
		"api_key_error",
		"context_overflow",
		"rolling_limit_5h",
		"auth_expired",
		"invalid_request":
		return true
	default:
		return false
	}
}

// IsRecoverableRetryError reports whether errText represents a transient network,
// stream-timeout, upstream-overload, rate-limit, or in-progress backoff retry error
// that Antigravity's language_server may automatically recover from.
func IsRecoverableRetryError(errText string) bool {
	trimmed := strings.TrimSpace(errText)
	if trimmed == "" {
		return false
	}
	if IsNonRecoverableTerminalError(trimmed) {
		return false
	}
	attempt, maxAttempts, hasAttempt, explicitRetry := extractAttemptInfo(trimmed)
	if explicitRetry {
		return true
	}
	if hasAttempt && maxAttempts > 0 && attempt >= maxAttempts {
		return false
	}
	if hasAttempt && attempt > 0 {
		return true
	}
	switch ClassifyErrorKind(trimmed) {
	case "network_error", ErrKindUpstreamStreamTimeout, "upstream_overloaded", "rate_limited":
		return true
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "stream was interrupted") ||
		strings.Contains(lower, "model produced invalid output") {
		return true
	}
	return false
}

func stepAllErrorText(s *TrajectoryStep) string {
	if s == nil {
		return ""
	}
	var parts []string
	add := func(v string) {
		if t := strings.TrimSpace(v); t != "" {
			parts = append(parts, t)
		}
	}
	if s.ErrorMessage != nil {
		add(s.ErrorMessage.Error.UserErrorMessage)
		add(s.ErrorMessage.Error.ShortError)
		add(s.ErrorMessage.Error.ModelErrorMessage)
		add(s.ErrorMessage.Error.FullError)
	}
	if s.Error != nil {
		add(s.Error.UserErrorMessage)
		add(s.Error.ShortError)
		add(s.Error.FullError)
	}
	return strings.Join(parts, "\n")
}

func isRecoverableRunningRetryErrorStep(step *TrajectoryStep, errText string) bool {
	combined := stepAllErrorText(step)
	if trimmed := strings.TrimSpace(errText); trimmed != "" {
		if combined == "" {
			combined = trimmed
		} else if !strings.Contains(combined, trimmed) {
			combined = combined + "\n" + trimmed
		}
	}
	if IsNonRecoverableTerminalError(combined) {
		return false
	}
	if step != nil && step.ErrorMessage != nil && step.ErrorMessage.Error.IsBenign {
		return true
	}
	return IsRecoverableRetryError(combined)
}

func isNonProgressTrailingStepType(stepType string) bool {
	switch stepType {
	case "CORTEX_STEP_TYPE_SYSTEM_MESSAGE",
		"CORTEX_STEP_TYPE_CONFIG",
		"CORTEX_STEP_TYPE_CHECKPOINT",
		"CORTEX_STEP_TYPE_EPHEMERAL_MESSAGE":
		return true
	default:
		return false
	}
}

// TrailingRecoverableError checks whether the latest turn currently ends on a recoverable
// transient/backoff ERROR_MESSAGE step (ignoring hidden model-only internal retry steps).
// Used by the background Watcher when upstream still reports RUNNING so stuck retries
// eventually escalate to a failure notification once the grace window elapses.
func TrailingRecoverableError(details *TrajectoryDetails) (string, bool) {
	if details == nil || len(details.Steps) == 0 {
		return "", false
	}
	lastUserIdx := LastUserInputIndex(details.Steps)
	for i := len(details.Steps) - 1; i > lastUserIdx; i-- {
		s := details.Steps[i]
		if s.Type == "CORTEX_STEP_TYPE_ERROR_MESSAGE" {
			if s.ErrorMessage != nil {
				if s.ErrorMessage.ShouldShowModel && !s.ErrorMessage.ShouldShowUser {
					return "", false
				}
				if s.ErrorMessage.Error.IsBenign && !s.ErrorMessage.ShouldShowUser {
					return "", false
				}
			}
			raw := extractErrorText(s)
			formatted := raw
			if parsed := parseAttemptError(raw); parsed.isAttempt {
				formatted = formatAttemptError(parsed.prefix, parsed.attempt, parsed.maxAttempts, parsed.baseError)
			}
			if isRecoverableRunningRetryErrorStep(&s, formatted) {
				return formatted, true
			}
			return "", false
		}
		if isNonProgressTrailingStepType(s.Type) {
			continue
		}
		break
	}
	return "", false
}

// IsRecoverableFailureDetails reports whether a TrajectoryDetails currently in an errored state
// represents a recoverable transient network/backoff retry error (or has an active non-daemon step
// still generating/running in the current turn alongside a non-fatal error) that should be observed
// through a grace window before sending terminal failure alerts.
func IsRecoverableFailureDetails(details *TrajectoryDetails) bool {
	if details == nil {
		return false
	}
	if len(details.Steps) > 0 {
		lastUserIdx := LastUserInputIndex(details.Steps)
		for i := len(details.Steps) - 1; i > lastUserIdx; i-- {
			s := details.Steps[i]
			if s.Type == "CORTEX_STEP_TYPE_ERROR_MESSAGE" {
				combined := stepAllErrorText(&s)
				if em := strings.TrimSpace(details.ErrorMessage); em != "" && !strings.Contains(combined, em) {
					if combined == "" {
						combined = em
					} else {
						combined = combined + "\n" + em
					}
				}
				if IsNonRecoverableTerminalError(combined) {
					return false
				}
				if s.ErrorMessage != nil && s.ErrorMessage.Error.IsBenign {
					return true
				}
				if IsRecoverableRetryError(combined) {
					return true
				}
				return hasActiveStepInCurrentTurn(details.Steps, lastUserIdx)
			}
			if isNonProgressTrailingStepType(s.Type) {
				continue
			}
			break
		}
	}
	if em := strings.TrimSpace(details.ErrorMessage); em != "" {
		return IsRecoverableRetryError(em)
	}
	if n := len(details.AllMessages); n > 0 {
		last := details.AllMessages[n-1]
		if last.Type == "error" && strings.TrimSpace(last.Text) != "" {
			return IsRecoverableRetryError(last.Text)
		}
	}
	return false
}
