package proxy

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestClassifyUpstreamErrorHeader(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"ok returns empty", http.StatusOK, `{"ok":true}`, ""},
		{"context overflow beats 400", http.StatusBadRequest, `{"code":"invalid_argument","message":"prompt is too long: maximum context length exceeded"}`, ErrCodeUpstreamContextOverflow},
		{"rate limit 429", http.StatusTooManyRequests, `{"code":"resource_exhausted","message":"quota exceeded"}`, ErrCodeUpstreamRateLimited},
		{"payload too large", http.StatusRequestEntityTooLarge, `request body too large`, ErrCodePayloadTooLarge},
		{"auth expired 401", http.StatusUnauthorized, `{"code":"unauthenticated","message":"invalid_grant"}`, ErrCodeUpstreamAuthExpired},
		{"not found 404", http.StatusNotFound, `{"error":"cascade trajectory has been deleted"}`, ErrCodeUpstreamNotFound},
		{"hub window required beats failed_precondition", http.StatusBadRequest, `{"code":"failed_precondition","message":"conversation is not open in any Hub window; please open this conversation in a Hub window and try again"}`, ErrCodeUpstreamHubWindowRequired},
		{"hub window wrong window variant", http.StatusBadRequest, `{"code":"invalid_argument","message":"Conversation is not open in this Hub window"}`, ErrCodeUpstreamHubWindowRequired},
		{"preserve hub window error code", http.StatusBadRequest, `{"code":"upstream_hub_window_required","message":"hub required"}`, ErrCodeUpstreamHubWindowRequired},
		{"failed precondition 400", http.StatusBadRequest, `{"code":"failed_precondition","message":"model mismatch"}`, ErrCodeUpstreamFailedPrecond},
		{"generic upstream 400", http.StatusBadRequest, `{"code":"invalid_argument","message":"bad field"}`, ErrCodeUpstreamInvalidArg},
		{"plain text 400", http.StatusBadRequest, `bad request`, ErrCodeUpstreamInvalidArg},
		{"preserve gateway code", http.StatusBadRequest, `{"code":"invalid_attachments","message":"missing file"}`, ErrCodeInvalidAttachments},
		{"upstream 502", http.StatusBadGateway, `dial tcp 127.0.0.1:1234: connection refused`, ErrCodeUpstreamProxyError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := classifyUpstreamErrorHeader(tc.status, []byte(tc.body))
			if got != tc.want {
				t.Fatalf("classifyUpstreamErrorHeader(%d, %q) = %q, want %q", tc.status, tc.body, got, tc.want)
			}
		})
	}
}

func TestPeekAndAnnotateUpstreamErrorPreservesBody(t *testing.T) {
	origBody := `{"code":"invalid_argument","message":"unsupported model enum"}`
	resp := &http.Response{
		StatusCode: http.StatusBadRequest,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(origBody)),
	}
	peekAndAnnotateUpstreamError(resp)

	if got := resp.Header.Get(HeaderMgyError); got != ErrCodeUpstreamInvalidArg {
		t.Fatalf("X-Mgy-Error = %q, want %q", got, ErrCodeUpstreamInvalidArg)
	}
	readBack, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if string(readBack) != origBody {
		t.Fatalf("body mutated: got %q, want %q", string(readBack), origBody)
	}
}

func TestClassifyErrorKindExpanded(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"", "none"},
		{"Encountered error in step execution: conversation is not open in any Hub window; please open this conversation in a Hub window and try again", ErrKindHubWindowRequired},
		{"HTTP 400 failed_precondition: conversation is not open in any Hub window", ErrKindHubWindowRequired},
		{"WRONG_WINDOW: Conversation is not open in this Hub window", ErrKindHubWindowRequired},
		{"API error: HTTP 400 prompt is too long (maximum context length)", "context_overflow"},
		{"API error: 429 Resource has been exhausted", "rate_limited"},
		{"API error: HTTP 401 unauthenticated invalid_grant", "auth_expired"},
		{"API error: HTTP 400 invalid_argument: unsupported model", "invalid_request"},
		{"API error: 503 service unavailable (overloaded)", "upstream_overloaded"},
		{"API error: 503 service unavailable: context deadline exceeded", "upstream_overloaded"},
		{"API error (attempt 1/9): request failed: stream idle timeout (5m0s): context deadline exceeded", ErrKindUpstreamStreamTimeout},
		{"API error (attempt 2/9): request failed: stream idle timeout (3m0s)", ErrKindUpstreamStreamTimeout},
		{"API error (attempt 1/9): request failed: context deadline exceeded", ErrKindUpstreamStreamTimeout},
		{"API error (attempt 1): request failed: Post \"https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent?alt=sse\": Post \"https://oauth2.googleapis.com/token\": EOF", "network_error"},
		{"dial tcp 127.0.0.1:443: connection refused", "network_error"},
		{"something totally custom", ""},
	}
	for _, tc := range cases {
		if got := ClassifyErrorKind(tc.text); got != tc.want {
			t.Errorf("ClassifyErrorKind(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}
