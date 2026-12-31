package proxy

import (
	"encoding/json"
	"testing"
)

func TestIsRecoverableRetryError_Classification(t *testing.T) {
	recoverable := []string{
		"streamGenerateContent attempt 1 failed (TLS handshake timeout), retrying in 4s",
		"streamGenerateContent attempt 1 failed (connection reset by peer), retrying in 4s",
		"attempt 2 failed (EOF), retrying in 8s",
		`API error (attempt 1): request failed: Post "https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent?alt=sse": Post "https://oauth2.googleapis.com/token": EOF`,
		"API error (attempt 4/9 · 已重试 4 次): request failed: net/http: TLS handshake timeout",
		`Post "https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent": net/http: TLS handshake timeout`,
		"read tcp 10.0.0.1:51234->142.250.1.1:443: read: connection reset by peer",
		"API error: 503 service unavailable (overloaded)",
		"API error: 429 Resource has been exhausted",
		"stream idle timeout (5m0s): context deadline exceeded",
		"dial tcp 1.2.3.4:443: i/o timeout",
		"write tcp 10.0.0.1:51234: broken pipe",
		"http2: client connection lost",
	}
	for _, msg := range recoverable {
		if !IsRecoverableRetryError(msg) {
			t.Errorf("IsRecoverableRetryError(%q) = false, want true", msg)
		}
		if IsNonRecoverableTerminalError(msg) {
			t.Errorf("IsNonRecoverableTerminalError(%q) = true, want false", msg)
		}
	}

	nonRecoverable := []string{
		"",
		"died",
		"checkpoint config validation failed",
		"API error (attempt 9/9): request failed: Post \"https://example.com\": EOF",
		"API error (attempt 9 of 9): request failed: TLS handshake timeout",
		"streamGenerateContent attempt 9 failed (TLS handshake timeout)",
		"API error (attempt 3/3): 503 service unavailable",
		"API error (attempt 1): HTTP 401 unauthenticated invalid_grant",
		"API error (attempt 1): Gemini API key authentication failed: API_KEY_INVALID",
		"API error (attempt 1): HTTP 400 invalid_argument: unsupported model",
		"API error (attempt 1): prompt is too long (maximum context length exceeded)",
		"API error (attempt 1): 5-hour rolling usage limit exceeded",
		"Encountered error: conversation is not open in any Hub window",
	}
	for _, msg := range nonRecoverable {
		if IsRecoverableRetryError(msg) {
			t.Errorf("IsRecoverableRetryError(%q) = true, want false", msg)
		}
	}

	fatalKinds := []string{
		"API error (attempt 1): HTTP 401 unauthenticated invalid_grant",
		"Gemini API key authentication failed: API_KEY_INVALID",
		"HTTP 400 invalid_argument: unsupported model",
		"prompt is too long: maximum context length exceeded",
		"5-hour rolling usage limit exceeded",
		"conversation is not open in any Hub window",
	}
	for _, msg := range fatalKinds {
		if !IsNonRecoverableTerminalError(msg) {
			t.Errorf("IsNonRecoverableTerminalError(%q) = false, want true", msg)
		}
	}
}

func TestParseTrajectoryDetails_RunningBackoffRetryStaysRunning(t *testing.T) {
	t.Run("running with visible attempt 1 TLS handshake timeout stays RUNNING and avoids next_prompt has_error", func(t *testing.T) {
		rawJSON := `{
			"status": "CASCADE_RUN_STATUS_RUNNING",
			"trajectory": {
				"cascadeId": "retry-tls-running-1",
				"steps": [
					{
						"type": "CORTEX_STEP_TYPE_USER_INPUT",
						"status": "CORTEX_STEP_STATUS_DONE",
						"userInput": {"userResponse": "排查这个接口超时问题"}
					},
					{
						"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE",
						"status": "CORTEX_STEP_STATUS_DONE",
						"errorMessage": {
							"error": {
								"shortError": "API error (attempt 1): request failed: net/http: TLS handshake timeout"
							},
							"shouldShowUser": true
						}
					}
				]
			}
		}`
		var raw upstreamTrajectoryResp
		if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		p := &Proxy{}
		details := p.ParseTrajectoryDetails(&raw)

		if details.Status != "CASCADE_RUN_STATUS_RUNNING" {
			t.Fatalf("Status = %q, want CASCADE_RUN_STATUS_RUNNING", details.Status)
		}
		if details.HasError {
			t.Fatalf("HasError = true, want false during active backoff retry")
		}
		if details.ErrorMessage != "" {
			t.Fatalf("ErrorMessage = %q, want empty while still RUNNING", details.ErrorMessage)
		}
		if errText, ok := TrailingRecoverableError(&details); !ok || errText == "" {
			t.Fatalf("expected TrailingRecoverableError=true, got (%q, %v)", errText, ok)
		}
		if skip, reason := shouldSkipNextPromptState(&details); !skip || reason != "running" {
			t.Fatalf("shouldSkipNextPromptState = (%v, %q), want (true, \"running\")", skip, reason)
		}
	})

	t.Run("running with unflagged explicit retrying in 4s hides transient error and stays RUNNING", func(t *testing.T) {
		rawJSON := `{
			"status": "CASCADE_RUN_STATUS_RUNNING",
			"trajectory": {
				"cascadeId": "retry-unflagged-backoff-2",
				"steps": [
					{
						"type": "CORTEX_STEP_TYPE_USER_INPUT",
						"status": "CORTEX_STEP_STATUS_DONE",
						"userInput": {"userResponse": "检查日志"}
					},
					{
						"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE",
						"status": "CORTEX_STEP_STATUS_DONE",
						"errorMessage": {
							"error": {
								"shortError": "streamGenerateContent attempt 1 failed (connection reset by peer), retrying in 4s"
							}
						}
					}
				]
			}
		}`
		var raw upstreamTrajectoryResp
		if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		p := &Proxy{}
		details := p.ParseTrajectoryDetails(&raw)

		if details.Status != "CASCADE_RUN_STATUS_RUNNING" || details.HasError {
			t.Fatalf("got Status=%q HasError=%v, want RUNNING/false", details.Status, details.HasError)
		}
		for _, m := range details.AllMessages {
			if m.Type == "error" {
				t.Fatalf("expected unflagged explicit retrying error to be hidden from AllMessages, got %+v", m)
			}
		}
		if _, ok := TrailingRecoverableError(&details); !ok {
			t.Fatalf("expected TrailingRecoverableError=true so stuck retries still time out in watcher")
		}
	})

	t.Run("running with active GENERATING step before trailing error stays RUNNING", func(t *testing.T) {
		rawJSON := `{
			"status": "CASCADE_RUN_STATUS_RUNNING",
			"trajectory": {
				"cascadeId": "retry-generating-step-3",
				"steps": [
					{
						"type": "CORTEX_STEP_TYPE_USER_INPUT",
						"status": "CORTEX_STEP_STATUS_DONE",
						"userInput": {"userResponse": "继续分析"}
					},
					{
						"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
						"status": "CORTEX_STEP_STATUS_GENERATING",
						"plannerResponse": {"response": ""}
					},
					{
						"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE",
						"status": "CORTEX_STEP_STATUS_DONE",
						"errorMessage": {
							"error": {"shortError": "temporary upstream glitch"},
							"shouldShowUser": true
						}
					}
				]
			}
		}`
		var raw upstreamTrajectoryResp
		if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		p := &Proxy{}
		details := p.ParseTrajectoryDetails(&raw)

		if details.Status != "CASCADE_RUN_STATUS_RUNNING" || details.HasError {
			t.Fatalf("expected active GENERATING step to preserve RUNNING status, got Status=%q HasError=%v", details.Status, details.HasError)
		}
	})

	t.Run("running with generic shortError but TLS timeout in fullError stays RUNNING", func(t *testing.T) {
		rawJSON := `{
			"status": "CASCADE_RUN_STATUS_RUNNING",
			"trajectory": {
				"cascadeId": "retry-fullerror-4",
				"steps": [
					{
						"type": "CORTEX_STEP_TYPE_USER_INPUT",
						"status": "CORTEX_STEP_STATUS_DONE",
						"userInput": {"userResponse": "测试一下"}
					},
					{
						"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE",
						"status": "CORTEX_STEP_STATUS_DONE",
						"errorMessage": {
							"error": {
								"userErrorMessage": "An error occurred while contacting the server.",
								"shortError": "request failed",
								"fullError": "Post \"https://daily-cloudcode-pa.googleapis.com\": net/http: TLS handshake timeout"
							},
							"shouldShowUser": true
						}
					}
				]
			}
		}`
		var raw upstreamTrajectoryResp
		if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		p := &Proxy{}
		details := p.ParseTrajectoryDetails(&raw)

		if details.Status != "CASCADE_RUN_STATUS_RUNNING" || details.HasError {
			t.Fatalf("expected fullError TLS timeout to keep RUNNING, got Status=%q HasError=%v", details.Status, details.HasError)
		}
	})

	t.Run("running with exhausted attempt 9/9 immediately resolves to ERROR", func(t *testing.T) {
		rawJSON := `{
			"status": "CASCADE_RUN_STATUS_RUNNING",
			"trajectory": {
				"cascadeId": "retry-exhausted-5",
				"steps": [
					{
						"type": "CORTEX_STEP_TYPE_USER_INPUT",
						"status": "CORTEX_STEP_STATUS_DONE",
						"userInput": {"userResponse": "测试重试耗尽"}
					},
					{
						"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE",
						"status": "CORTEX_STEP_STATUS_DONE",
						"errorMessage": {
							"error": {
								"shortError": "API error (attempt 9/9): request failed: net/http: TLS handshake timeout"
							},
							"shouldShowUser": true
						}
					}
				]
			}
		}`
		var raw upstreamTrajectoryResp
		if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		p := &Proxy{}
		details := p.ParseTrajectoryDetails(&raw)

		if details.Status != "CASCADE_RUN_STATUS_ERROR" || !details.HasError {
			t.Fatalf("expected exhausted attempt 9/9 to resolve to ERROR, got Status=%q HasError=%v", details.Status, details.HasError)
		}
		if IsRecoverableFailureDetails(&details) {
			t.Fatalf("expected IsRecoverableFailureDetails=false for exhausted attempt 9/9")
		}
	})

	t.Run("running with non-recoverable fatal error immediately resolves to ERROR", func(t *testing.T) {
		fatalMsgs := []string{
			"API error (attempt 1): HTTP 401 unauthenticated invalid_grant",
			"API error (attempt 1): Gemini API key invalid: API_KEY_INVALID",
			"API error (attempt 1): HTTP 400 invalid_argument: unsupported model",
			"API error: prompt is too long (maximum context length exceeded)",
			"API error: 5-hour rolling usage limit exceeded",
		}
		p := &Proxy{}
		for _, errMsg := range fatalMsgs {
			rawJSON := `{
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectory": {
					"cascadeId": "fatal-running-err",
					"steps": [
						{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "go"}},
						{"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE", "status": "CORTEX_STEP_STATUS_DONE", "errorMessage": {"error": {"shortError": ` + mustJSONQuote(errMsg) + `}, "shouldShowUser": true}}
					]
				}
			}`
			var raw upstreamTrajectoryResp
			if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			details := p.ParseTrajectoryDetails(&raw)
			if details.Status != "CASCADE_RUN_STATUS_ERROR" || !details.HasError {
				t.Errorf("fatal %q: got Status=%q HasError=%v, want ERROR/true", errMsg, details.Status, details.HasError)
			}
			if IsRecoverableFailureDetails(&details) {
				t.Errorf("fatal %q: IsRecoverableFailureDetails=true, want false", errMsg)
			}
		}
	})

	t.Run("idle with recoverable network error marks ERROR but IsRecoverableFailureDetails is true", func(t *testing.T) {
		rawJSON := `{
			"status": "CASCADE_RUN_STATUS_IDLE",
			"trajectory": {
				"cascadeId": "idle-network-err-6",
				"steps": [
					{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "go"}},
					{"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE", "status": "CORTEX_STEP_STATUS_DONE", "errorMessage": {"error": {"shortError": "read tcp: connection reset by peer"}, "shouldShowUser": true}}
				]
			}
		}`
		var raw upstreamTrajectoryResp
		if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		p := &Proxy{}
		details := p.ParseTrajectoryDetails(&raw)
		if details.Status != "CASCADE_RUN_STATUS_ERROR" || !details.HasError {
			t.Fatalf("expected IDLE + trailing error -> ERROR/true, got Status=%q HasError=%v", details.Status, details.HasError)
		}
		if !IsRecoverableFailureDetails(&details) {
			t.Fatalf("expected IsRecoverableFailureDetails=true for connection reset by peer")
		}
	})
}
