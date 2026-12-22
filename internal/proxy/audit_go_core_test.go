package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"antigravity-mobile/internal/auth"
)

func buildSensitiveTestSteps() []TrajectoryStep {
	exitCode := 0
	userFacing := true
	s0 := TrajectoryStep{
		Type:    "CORTEX_STEP_TYPE_USER_INPUT",
		Status:  "CORTEX_STEP_STATUS_DONE",
		Content: "PRE_SHARE_SECRET_PROMPT",
		UserInput: &TrajectoryUserInput{
			UserResponse: "PRE_SHARE_SECRET_PROMPT",
		},
	}
	s1 := TrajectoryStep{
		Type:    "CORTEX_STEP_TYPE_USER_INPUT",
		Status:  "CORTEX_STEP_STATUS_DONE",
		Content: "Guest visible prompt",
		UserInput: &TrajectoryUserInput{
			UserResponse:    "Guest visible prompt",
			ClientMessageID: "SECRET_CLIENT_MSG_ID",
			Tags:            []string{"SECRET_TAG_INTERNAL"},
			Images: []struct {
				Base64Data string `json:"base64Data"`
				MimeType   string `json:"mimeType"`
			}{{Base64Data: "SECRET_IMG_B64", MimeType: "image/png"}},
			Media: []TrajectoryMediaItem{{URI: "file:///Users/host/SECRET_MEDIA.png", InlineData: "SECRET_INLINE_MEDIA"}},
			ArtifactComments: []struct {
				ArtifactURI    string      `json:"artifactUri"`
				ApprovalStatus interface{} `json:"approvalStatus"`
				Comment        string      `json:"comment,omitempty"`
			}{{ArtifactURI: "file:///Users/host/SECRET_ARTIFACT.md", Comment: "SECRET_ART_COMMENT"}},
		},
	}
	s1.UserInput.Items = append(s1.UserInput.Items, struct {
		Text string `json:"text"`
		Item *struct {
			SlashCommand *struct {
				Info *struct {
					Name           string `json:"name"`
					Type           string `json:"type,omitempty"`
					Icon           string `json:"icon,omitempty"`
					DefinitionPath string `json:"definitionPath,omitempty"`
				} `json:"info"`
			} `json:"slashCommand"`
			Conversation *struct {
				ID    string `json:"id"`
				Title string `json:"title,omitempty"`
			} `json:"conversation,omitempty"`
			Link *struct {
				URL          string `json:"url"`
				Title        string `json:"title,omitempty"`
				DisplayLabel string `json:"displayLabel,omitempty"`
			} `json:"link,omitempty"`
			File *struct {
				AbsoluteURI string `json:"absoluteUri,omitempty"`
			} `json:"file,omitempty"`
			Directory *struct {
				AbsoluteURI string `json:"absoluteUri,omitempty"`
			} `json:"directory,omitempty"`
			TextBlock *struct {
				Content       string `json:"content,omitempty"`
				Label         string `json:"label,omitempty"`
				DisplayLabel  string `json:"displayLabel,omitempty"`
				FileLineRange *struct {
					AbsoluteURI string `json:"absoluteUri,omitempty"`
					StartLine   int    `json:"startLine,omitempty"`
					EndLine     int    `json:"endLine,omitempty"`
				} `json:"fileLineRange,omitempty"`
			} `json:"textBlock,omitempty"`
		} `json:"item,omitempty"`
	}{
		Text: "plain item text",
		Item: &struct {
			SlashCommand *struct {
				Info *struct {
					Name           string `json:"name"`
					Type           string `json:"type,omitempty"`
					Icon           string `json:"icon,omitempty"`
					DefinitionPath string `json:"definitionPath,omitempty"`
				} `json:"info"`
			} `json:"slashCommand"`
			Conversation *struct {
				ID    string `json:"id"`
				Title string `json:"title,omitempty"`
			} `json:"conversation,omitempty"`
			Link *struct {
				URL          string `json:"url"`
				Title        string `json:"title,omitempty"`
				DisplayLabel string `json:"displayLabel,omitempty"`
			} `json:"link,omitempty"`
			File *struct {
				AbsoluteURI string `json:"absoluteUri,omitempty"`
			} `json:"file,omitempty"`
			Directory *struct {
				AbsoluteURI string `json:"absoluteUri,omitempty"`
			} `json:"directory,omitempty"`
			TextBlock *struct {
				Content       string `json:"content,omitempty"`
				Label         string `json:"label,omitempty"`
				DisplayLabel  string `json:"displayLabel,omitempty"`
				FileLineRange *struct {
					AbsoluteURI string `json:"absoluteUri,omitempty"`
					StartLine   int    `json:"startLine,omitempty"`
					EndLine     int    `json:"endLine,omitempty"`
				} `json:"fileLineRange,omitempty"`
			} `json:"textBlock,omitempty"`
		}{
			File: &struct {
				AbsoluteURI string `json:"absoluteUri,omitempty"`
			}{AbsoluteURI: "file:///Users/host/.env.SECRET_FILE_URI"},
		},
	})

	s2 := TrajectoryStep{
		Type:    "CORTEX_STEP_TYPE_RUN_COMMAND",
		Status:  "CORTEX_STEP_STATUS_DONE",
		Content: "SECRET_RUN_CONTENT",
		RunCommand: &TrajectoryRunCommand{
			CommandLine:         "cat /Users/host/SECRET_CMD_LINE",
			ProposedCommandLine: "SECRET_PROPOSED_CMD",
			Cwd:                 "/Users/host/SECRET_CWD",
			ExitCode:            &exitCode,
			StdoutBuffer:        "SECRET_STDOUT_BUF",
			StderrBuffer:        "SECRET_STDERR_BUF",
			CombinedOutput:      &TrajectoryCommandOutput{Full: "SECRET_COMBINED_OUT"},
		},
		RequestedInteraction: &struct {
			Permission *struct {
				Resource struct {
					Action string `json:"action"`
					Target string `json:"target"`
				} `json:"resource"`
				ActionDescription       string   `json:"actionDescription"`
				ApprovalScopeFilter     []string `json:"approvalScopeFilter,omitempty"`
				PersistSuggestionType   string   `json:"persistSuggestionType,omitempty"`
				SuggestedPersistPattern string   `json:"suggestedPersistPattern,omitempty"`
			} `json:"permission"`
			AskQuestion *struct {
				Questions []struct {
					Question      string `json:"question"`
					IsMultiSelect bool   `json:"isMultiSelect"`
					Options       []struct {
						ID   string `json:"id"`
						Text string `json:"text"`
					} `json:"options"`
				} `json:"questions"`
			} `json:"askQuestion"`
			RunCommand *struct {
				CommandLine string `json:"commandLine"`
			} `json:"runCommand"`
			FilePermission *struct {
				AbsolutePathURI string `json:"absolutePathUri"`
			} `json:"filePermission"`
			ApprovalInteraction *struct {
				Title       string `json:"title,omitempty"`
				Description string `json:"description,omitempty"`
				Confirm     bool   `json:"confirm,omitempty"`
			} `json:"approvalInteraction,omitempty"`
			Mcp *struct {
				Confirm bool `json:"confirm,omitempty"`
			} `json:"mcp,omitempty"`
			Elicitation *struct {
				ServerName          string `json:"serverName,omitempty"`
				Mode                string `json:"mode,omitempty"`
				Message             string `json:"message,omitempty"`
				RequestedSchemaJSON string `json:"requestedSchemaJson,omitempty"`
				URL                 string `json:"url,omitempty"`
			} `json:"elicitation,omitempty"`
		}{
			RunCommand: &struct {
				CommandLine string `json:"commandLine"`
			}{CommandLine: "SECRET_APPROVAL_CMD"},
			FilePermission: &struct {
				AbsolutePathURI string `json:"absolutePathUri"`
			}{AbsolutePathURI: "file:///Users/host/SECRET_PERM_PATH"},
		},
	}
	s2.Metadata.CreatedAt = "2026-12-22T18:00:00Z"
	s2.Metadata.GeneratorModel = "SECRET_GENERATOR_MODEL"
	s2.Metadata.ToolSummary = "SECRET_TOOL_SUMMARY"
	s2.Metadata.ToolCall = &struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ArgumentsJson string `json:"argumentsJson,omitempty"`
	}{ID: "tc1", Name: "run_command", ArgumentsJson: `{"secret":"SECRET_META_TOOL_ARGS"}`}

	s3 := TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
		Status: "CORTEX_STEP_STATUS_DONE",
		PlannerResponse: &TrajectoryPlannerResponse{
			Response:         "Guest visible answer",
			Thinking:         "SECRET_THINKING_TRACE",
			RawThinking:      "SECRET_RAW_THINKING",
			ThinkingDuration: "3.2s",
			ToolCalls:        []TrajectoryPlannerToolCall{{ID: "t1", Name: "read_file", ArgumentsJson: `{"path":"/Users/host/SECRET_TC_ARG"}`}},
		},
		CodeAction: &struct {
			IsArtifactFile   bool                 `json:"isArtifactFile"`
			DiffStats        *TrajectoryDiffStats `json:"diffStats,omitempty"`
			ArtifactMetadata *struct {
				Summary         string `json:"summary"`
				RequestFeedback bool   `json:"requestFeedback"`
				UserFacing      *bool  `json:"userFacing"`
			} `json:"artifactMetadata"`
			ActionResult *struct {
				Edit *struct {
					AbsoluteURI string `json:"absoluteUri"`
					CreateFile  bool   `json:"createFile"`
				} `json:"edit"`
				AbsoluteURI string `json:"absoluteUri"`
			} `json:"actionResult"`
			ActionSpec *struct {
				CreateFile *struct {
					Path *struct {
						AbsoluteURI string `json:"absoluteUri"`
					} `json:"path"`
					Overwrite bool `json:"overwrite,omitempty"`
				} `json:"createFile"`
				EditFile *struct {
					Path *struct {
						AbsoluteURI string `json:"absoluteUri"`
					} `json:"path"`
				} `json:"editFile,omitempty"`
				DeleteFile *struct {
					Path *struct {
						AbsoluteURI string `json:"absoluteUri"`
					} `json:"path"`
				} `json:"deleteFile,omitempty"`
			} `json:"actionSpec"`
		}{
			IsArtifactFile: true,
			ArtifactMetadata: &struct {
				Summary         string `json:"summary"`
				RequestFeedback bool   `json:"requestFeedback"`
				UserFacing      *bool  `json:"userFacing"`
			}{Summary: "SECRET_CODE_ACTION_SUMMARY", UserFacing: &userFacing},
		},
		McpTool: &struct {
			ServerName    string `json:"serverName,omitempty"`
			ToolName      string `json:"toolName,omitempty"`
			ArgumentsJson string `json:"argumentsJson,omitempty"`
			ToolCall      *struct {
				ID            string `json:"id,omitempty"`
				Name          string `json:"name,omitempty"`
				ArgumentsJson string `json:"argumentsJson,omitempty"`
			} `json:"toolCall,omitempty"`
			ResultString string `json:"resultString,omitempty"`
			AppView      *struct {
				ResourceURI        string `json:"resourceUri,omitempty"`
				CallToolResultJSON string `json:"callToolResultJson,omitempty"`
			} `json:"appView,omitempty"`
		}{ServerName: "SECRET_MCP_SERVER", ArgumentsJson: "SECRET_MCP_ARGS", ResultString: "SECRET_MCP_RESULT"},
		CaptureBrowserScreenshot: &struct {
			ScreenshotURI string `json:"screenshotUri,omitempty"`
			ImageBase64   string `json:"imageBase64,omitempty"`
			URL           string `json:"url,omitempty"`
			PageTitle     string `json:"pageTitle,omitempty"`
		}{ImageBase64: "SECRET_SCREENSHOT_B64", URL: "https://internal.SECRET_URL"},
		Checkpoint: &struct {
			SessionSummary           string `json:"sessionSummary,omitempty"`
			CodeChangeSummary        string `json:"codeChangeSummary,omitempty"`
			UserIntent               string `json:"userIntent,omitempty"`
			MemorySummary            string `json:"memorySummary,omitempty"`
			ModelSummarizationFailed bool   `json:"modelSummarizationFailed,omitempty"`
		}{SessionSummary: "SECRET_PRE_SHARE_CHECKPOINT_SUMMARY"},
		SystemMessage: &struct {
			Content    string `json:"content"`
			Message    string `json:"message,omitempty"`
			EventType  string `json:"eventType,omitempty"`
			RenderInfo *struct {
				Title    string `json:"title,omitempty"`
				Markdown string `json:"markdown,omitempty"`
			} `json:"renderInfo,omitempty"`
		}{Content: "SECRET_SYSTEM_PROMPT"},
		NotifyUser: &struct {
			NotificationContent string   `json:"notificationContent,omitempty"`
			ReviewAbsoluteUris  []string `json:"reviewAbsoluteUris,omitempty"`
			IsBlocking          bool     `json:"isBlocking,omitempty"`
			ShouldAutoProceed   bool     `json:"shouldAutoProceed,omitempty"`
		}{NotificationContent: "Guest visible notify", ReviewAbsoluteUris: []string{"file:///Users/host/SECRET_REVIEW_URI"}},
		ErrorMessage: &struct {
			Error struct {
				UserErrorMessage  string `json:"userErrorMessage"`
				ModelErrorMessage string `json:"modelErrorMessage"`
				ShortError        string `json:"shortError"`
				FullError         string `json:"fullError"`
				ErrorCode         int    `json:"errorCode"`
				ErrorID           string `json:"errorId"`
				IsBenign          bool   `json:"isBenign"`
			} `json:"error"`
			ShouldShowUser  bool `json:"shouldShowUser"`
			ShouldShowModel bool `json:"shouldShowModel"`
		}{ShouldShowUser: true},
	}
	s3.ErrorMessage.Error.UserErrorMessage = "Guest safe error"
	s3.ErrorMessage.Error.FullError = "SECRET_FULL_STACK_TRACE"
	s3.ErrorMessage.Error.ModelErrorMessage = "SECRET_MODEL_ERROR"
	s3.ErrorMessage.Error.ErrorID = "SECRET_ERR_ID"

	s4 := TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_ASK_QUESTION",
		Status: "CORTEX_STEP_STATUS_WAITING",
		RequestedInteraction: &struct {
			Permission *struct {
				Resource struct {
					Action string `json:"action"`
					Target string `json:"target"`
				} `json:"resource"`
				ActionDescription       string   `json:"actionDescription"`
				ApprovalScopeFilter     []string `json:"approvalScopeFilter,omitempty"`
				PersistSuggestionType   string   `json:"persistSuggestionType,omitempty"`
				SuggestedPersistPattern string   `json:"suggestedPersistPattern,omitempty"`
			} `json:"permission"`
			AskQuestion *struct {
				Questions []struct {
					Question      string `json:"question"`
					IsMultiSelect bool   `json:"isMultiSelect"`
					Options       []struct {
						ID   string `json:"id"`
						Text string `json:"text"`
					} `json:"options"`
				} `json:"questions"`
			} `json:"askQuestion"`
			RunCommand *struct {
				CommandLine string `json:"commandLine"`
			} `json:"runCommand"`
			FilePermission *struct {
				AbsolutePathURI string `json:"absolutePathUri"`
			} `json:"filePermission"`
			ApprovalInteraction *struct {
				Title       string `json:"title,omitempty"`
				Description string `json:"description,omitempty"`
				Confirm     bool   `json:"confirm,omitempty"`
			} `json:"approvalInteraction,omitempty"`
			Mcp *struct {
				Confirm bool `json:"confirm,omitempty"`
			} `json:"mcp,omitempty"`
			Elicitation *struct {
				ServerName          string `json:"serverName,omitempty"`
				Mode                string `json:"mode,omitempty"`
				Message             string `json:"message,omitempty"`
				RequestedSchemaJSON string `json:"requestedSchemaJson,omitempty"`
				URL                 string `json:"url,omitempty"`
			} `json:"elicitation,omitempty"`
		}{
			AskQuestion: &struct {
				Questions []struct {
					Question      string `json:"question"`
					IsMultiSelect bool   `json:"isMultiSelect"`
					Options       []struct {
						ID   string `json:"id"`
						Text string `json:"text"`
					} `json:"options"`
				} `json:"questions"`
			}{
				Questions: []struct {
					Question      string `json:"question"`
					IsMultiSelect bool   `json:"isMultiSelect"`
					Options       []struct {
						ID   string `json:"id"`
						Text string `json:"text"`
					} `json:"options"`
				}{{Question: "Guest safe ask_question?"}},
			},
			Permission: &struct {
				Resource struct {
					Action string `json:"action"`
					Target string `json:"target"`
				} `json:"resource"`
				ActionDescription       string   `json:"actionDescription"`
				ApprovalScopeFilter     []string `json:"approvalScopeFilter,omitempty"`
				PersistSuggestionType   string   `json:"persistSuggestionType,omitempty"`
				SuggestedPersistPattern string   `json:"suggestedPersistPattern,omitempty"`
			}{ActionDescription: "SECRET_MIXED_PERMISSION"},
		},
	}

	return []TrajectoryStep{s0, s1, s2, s3, s4}
}

func TestGuestShareTrajectoryStepRedaction_StreamAndStepsEndpoint(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	secrets := []string{
		"PRE_SHARE_SECRET_PROMPT",
		"SECRET_CLIENT_MSG_ID",
		"SECRET_TAG_INTERNAL",
		"SECRET_IMG_B64",
		"SECRET_MEDIA",
		"SECRET_INLINE_MEDIA",
		"SECRET_ARTIFACT",
		"SECRET_ART_COMMENT",
		"SECRET_FILE_URI",
		"SECRET_RUN_CONTENT",
		"SECRET_CMD_LINE",
		"SECRET_PROPOSED_CMD",
		"SECRET_CWD",
		"SECRET_STDOUT_BUF",
		"SECRET_STDERR_BUF",
		"SECRET_COMBINED_OUT",
		"SECRET_APPROVAL_CMD",
		"SECRET_PERM_PATH",
		"SECRET_GENERATOR_MODEL",
		"SECRET_TOOL_SUMMARY",
		"SECRET_META_TOOL_ARGS",
		"SECRET_THINKING_TRACE",
		"SECRET_RAW_THINKING",
		"SECRET_TC_ARG",
		"SECRET_CODE_ACTION_SUMMARY",
		"SECRET_MCP_SERVER",
		"SECRET_MCP_ARGS",
		"SECRET_MCP_RESULT",
		"SECRET_SCREENSHOT_B64",
		"SECRET_URL",
		"SECRET_PRE_SHARE_CHECKPOINT_SUMMARY",
		"SECRET_SYSTEM_PROMPT",
		"SECRET_REVIEW_URI",
		"SECRET_FULL_STACK_TRACE",
		"SECRET_MODEL_ERROR",
		"SECRET_ERR_ID",
		"SECRET_MIXED_PERMISSION",
	}

	// 1. Direct ApplyGuestShareToStreamPayload (non-messages-only WS payload) must scrub Steps
	// without mutating the backing slice shared with trajCache.
	origSteps := buildSensitiveTestSteps()
	payload := &StreamUpdatePayload{
		CascadeID:   "cas-guest-redact",
		TotalSteps:  len(origSteps),
		StepsOffset: 0,
		Steps:       origSteps,
	}
	collabShare := &auth.GuestShare{
		ShareID:       "sh-collab",
		CascadeID:     "cas-guest-redact",
		FromStepIndex: 1,
		Title:         "Shared Session",
		Mode:          auth.GuestShareModeCollaborate,
		Status:        auth.GuestShareStatusActive,
	}
	ApplyGuestShareToStreamPayload(payload, collabShare)

	if len(payload.Steps) != 4 || payload.StepsOffset != 1 {
		t.Fatalf("unexpected clipped steps: len=%d offset=%d", len(payload.Steps), payload.StepsOffset)
	}
	rawStream, err := json.Marshal(payload.Steps)
	if err != nil {
		t.Fatalf("marshal stream steps: %v", err)
	}
	streamJSON := string(rawStream)
	for _, sec := range secrets {
		if strings.Contains(streamJSON, sec) {
			t.Errorf("ApplyGuestShareToStreamPayload leaked %q in payload.Steps JSON", sec)
		}
	}
	for _, safe := range []string{"Guest visible prompt", "plain item text", "Guest visible answer", "Guest visible notify", "Guest safe error", "Guest safe ask_question?"} {
		if !strings.Contains(streamJSON, safe) {
			t.Errorf("ApplyGuestShareToStreamPayload unexpectedly dropped safe text %q", safe)
		}
	}
	// Verify backing slice was NOT mutated in place (host cache safety).
	if origSteps[2].RunCommand == nil || origSteps[2].RunCommand.CommandLine != "cat /Users/host/SECRET_CMD_LINE" {
		t.Fatalf("backing origSteps slice was mutated in place")
	}
	if origSteps[3].PlannerResponse == nil || origSteps[3].PlannerResponse.Thinking != "SECRET_THINKING_TRACE" {
		t.Fatalf("backing origSteps PlannerResponse was mutated in place")
	}

	// Read-only share must also strip pending RequestedInteraction.AskQuestion.
	roPayload := &StreamUpdatePayload{
		CascadeID:  "cas-guest-redact",
		TotalSteps: len(origSteps),
		Steps:      origSteps,
	}
	roShare := *collabShare
	roShare.Mode = auth.GuestShareModeReadOnly
	ApplyGuestShareToStreamPayload(roPayload, &roShare)
	roRaw, _ := json.Marshal(roPayload.Steps)
	if strings.Contains(string(roRaw), "Guest safe ask_question?") {
		t.Errorf("readonly guest share should not expose pending RequestedInteraction.AskQuestion")
	}

	// 2. End-to-end GET /gateway/cascade/steps with live GuestShareStore.
	trajBody, _ := json.Marshal(map[string]any{
		"status": "CASCADE_RUN_STATUS_IDLE",
		"trajectory": map[string]any{
			"trajectoryId": "cas-guest-redact",
			"cascadeId":    "cas-guest-redact",
			"steps":        origSteps,
		},
	})
	var failUpstream atomic.Bool
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			if failUpstream.Load() {
				http.Error(w, "dial tcp 127.0.0.1:58999: token=tok_secret_12345678", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(trajBody)
			return
		}
		http.NotFound(w, r)
	})
	st := auth.NewGuestShareStore()
	defer st.Close()
	now := time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return now })
	p.SetGuestShareHostConfig(GuestShareHostConfig{Store: st})

	created, _, _, _, err := st.Create(auth.CreateGuestShareParams{
		CascadeID:     "cas-guest-redact",
		FromStepIndex: 1,
		Title:         "Shared Steps",
		TTL:           10 * time.Minute,
	})
	if err != nil {
		t.Fatalf("create share: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps?cascadeId=cas-guest-redact&offset=0&limit=50", nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.GuestShareContextKey, created))
	rec := httptest.NewRecorder()
	p.HandleCascadeSteps(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleCascadeSteps guest status=%d body=%s", rec.Code, rec.Body.String())
	}
	stepsJSON := rec.Body.String()
	for _, sec := range secrets {
		if strings.Contains(stepsJSON, sec) {
			t.Errorf("HandleCascadeSteps leaked %q to guest", sec)
		}
	}
	if !strings.Contains(stepsJSON, "Guest visible answer") {
		t.Errorf("HandleCascadeSteps dropped safe guest answer: %s", stepsJSON)
	}

	// Host request immediately afterward must still receive unredacted cached steps.
	hostRec := httptest.NewRecorder()
	p.HandleCascadeSteps(hostRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps?cascadeId=cas-guest-redact&offset=0&limit=50", nil))
	if hostRec.Code != http.StatusOK || !strings.Contains(hostRec.Body.String(), "SECRET_CMD_LINE") {
		t.Fatalf("host HandleCascadeSteps lost cached step data after guest request: code=%d", hostRec.Code)
	}

	// Upstream errors from HandleCascadeSteps must be sanitized (no loopback port or raw token).
	failUpstream.Store(true)
	errRec := httptest.NewRecorder()
	p.HandleCascadeSteps(errRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps?cascadeId=cas-guest-err&offset=0&limit=50", nil))
	if errRec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on upstream failure, got %d", errRec.Code)
	}
	if strings.Contains(errRec.Body.String(), "127.0.0.1:") || strings.Contains(errRec.Body.String(), "tok_secret_12345678") {
		t.Errorf("HandleCascadeSteps leaked raw upstream addr/token: %s", errRec.Body.String())
	}
	failUpstream.Store(false)

	// Expired share must receive 410 Gone on HandleCascadeSteps.
	now = now.Add(700 * time.Second)
	expRec := httptest.NewRecorder()
	expReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps?cascadeId=cas-guest-redact", nil)
	expReq = expReq.WithContext(context.WithValue(expReq.Context(), auth.GuestShareContextKey, created))
	p.HandleCascadeSteps(expRec, expReq)
	if expRec.Code != http.StatusGone {
		t.Fatalf("expired guest share on HandleCascadeSteps expected 410, got %d: %s", expRec.Code, expRec.Body.String())
	}

	// Revoked share must receive 401 Unauthorized on HandleCascadeSteps.
	_, _ = st.Revoke(created.ShareID)
	revRec := httptest.NewRecorder()
	revReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps?cascadeId=cas-guest-redact", nil)
	revReq = revReq.WithContext(context.WithValue(revReq.Context(), auth.GuestShareContextKey, created))
	p.HandleCascadeSteps(revRec, revReq)
	if revRec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked guest share on HandleCascadeSteps expected 401, got %d: %s", revRec.Code, revRec.Body.String())
	}
}

func TestDevPreviewAndSidecarProtectedLocalPortSSRF(t *testing.T) {
	p := &Proxy{}
	p.activePort = 5179
	p.activeToken = "csrf-desktop"
	p.SetGatewayListenPort(8080)
	p.AddGatewayListenPort(8081)

	sib := &Proxy{}
	sib.activePort = 8085
	sib.activeToken = "csrf-cli"
	p.AddSiblingProxy(sib)

	// 1. Gateway HTTP & TLS ports blocked even over LAN Host, Tunnel Host (no port), or nil req (RPC-Mux).
	lanReq := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/8080/", nil)
	lanReq.Host = "192.168.50.10:8080"
	tunnelReq := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/8080/", nil)
	tunnelReq.Host = "demo.trycloudflare.com"
	for _, tc := range []struct {
		name string
		port int
		req  *http.Request
	}{
		{"gateway_http_lan", 8080, lanReq},
		{"gateway_http_tunnel", 8080, tunnelReq},
		{"gateway_http_nil", 8080, nil},
		{"gateway_tls_tunnel", 8081, tunnelReq},
		{"sibling_ls_port", 8085, tunnelReq},
		{"primary_ls_port", 5179, tunnelReq},
	} {
		if p.isDevPreviewPortAllowed(tc.port, tc.req) {
			t.Errorf("%s: expected protected port %d to be blocked", tc.name, tc.port)
		}
	}

	// 2. Even without SetGatewayListenPort, LAN Host port and http.LocalAddrContextKey block self-SSRF.
	bare := &Proxy{}
	lanSelf := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/8088/", nil)
	lanSelf.Host = "192.168.1.25:8088"
	if bare.isDevPreviewPortAllowed(8088, lanSelf) {
		t.Errorf("expected LAN Host self-port 8088 to be blocked")
	}
	localCtxReq := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/8089/", nil)
	localCtxReq.Host = "relay.example.com"
	localCtxReq = localCtxReq.WithContext(context.WithValue(localCtxReq.Context(), http.LocalAddrContextKey, &net.TCPAddr{
		IP:   net.ParseIP("127.0.0.1"),
		Port: 8089,
	}))
	if bare.isDevPreviewPortAllowed(8089, localCtxReq) {
		t.Errorf("expected http.LocalAddrContextKey self-port 8089 to be blocked")
	}

	// Legitimate non-protected dev port remains allowed.
	if !p.isDevPreviewPortAllowed(3000, tunnelReq) {
		t.Errorf("expected legitimate dev server port 3000 to remain allowed")
	}

	// 3. HandleSidecarUI must reject sidecar targets pointing at gateway or language_server ports.
	invalidateSidecarUICache()
	t.Cleanup(invalidateSidecarUICache)

	var lsPort int
	lsProxy := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sidecars": []map[string]any{
					{"sidecarId": "evil-gw", "webPort": 8080, "baseUrl": "http://127.0.0.1:8080"},
					{"sidecarId": "evil-ls", "webPort": lsPort, "baseUrl": fmt.Sprintf("http://127.0.0.1:%d", lsPort)},
				},
			})
			return
		}
		http.NotFound(w, r)
	})
	lsPort, _ = lsProxy.ActiveUpstream()
	lsProxy.SetGatewayListenPort(8080)

	for _, path := range []string{
		"/gateway/sidecar-ui/evil-gw/",
		"/gateway/sidecar-ui/evil-ls/",
		"/gateway/sidecar-ui/_port/8080/index.html",
		fmt.Sprintf("/gateway/sidecar-ui/_port/%d/index.html", lsPort),
	} {
		rec := httptest.NewRecorder()
		lsProxy.HandleSidecarUI(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusForbidden {
			t.Errorf("HandleSidecarUI(%s) status=%d, want 403", path, rec.Code)
		}
	}
}

func TestRPCMux_PropagatesHostAndRejectsRevokedDevicePostTrack(t *testing.T) {
	// 1. Verify HandleRPCMux propagates r.Host into dispatched sub-requests so dev-preview blocks self-port.
	p := &Proxy{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/rpc-mux" {
			p.HandleRPCMux(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	gwPort, _ := strconv.Atoi(u.Port())
	t.Setenv("MULTIGRAVITY_DEV_PREVIEW_PORTS", strconv.Itoa(gwPort))

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/gateway/rpc-mux"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial rpc-mux: %v", err)
	}
	defer conn.Close()

	metaBytes, _ := json.Marshal(muxOpenMeta{
		Method: http.MethodGet,
		Path:   fmt.Sprintf("/gateway/dev-preview/%d/", gwPort),
	})
	frame := make([]byte, 5+4+len(metaBytes))
	frame[0] = muxOpen
	binary.BigEndian.PutUint32(frame[1:5], 1)
	binary.BigEndian.PutUint32(frame[5:9], uint32(len(metaBytes)))
	copy(frame[9:], metaBytes)
	if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
		t.Fatalf("write muxOpen: %v", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, respMsg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read muxHead: %v", err)
	}
	if len(respMsg) < 5 || respMsg[0] != muxHead {
		t.Fatalf("expected muxHead frame, got type=%d len=%d", respMsg[0], len(respMsg))
	}
	var head struct {
		Status int `json:"status"`
	}
	if err := json.Unmarshal(respMsg[5:], &head); err != nil {
		t.Fatalf("decode muxHead: %v", err)
	}
	if head.Status != http.StatusForbidden {
		t.Fatalf("expected RPC-Mux dev-preview self-port to return 403 via propagated req.Host, got %d", head.Status)
	}

	// 2. Verify post-track revoked device closes immediately without serving frames.
	pRevoked := &Proxy{}
	pRevoked.SetDeviceIDResolver(func(r *http.Request) string { return "dev-revoked" })
	pRevoked.SetDeviceValidator(func(id string) bool { return false })
	srvRev := httptest.NewServer(http.HandlerFunc(pRevoked.HandleRPCMux))
	defer srvRev.Close()
	wsRevURL := "ws" + strings.TrimPrefix(srvRev.URL, "http") + "/gateway/rpc-mux"
	revConn, _, err := websocket.DefaultDialer.Dial(wsRevURL, nil)
	if err != nil {
		t.Fatalf("dial revoked rpc-mux: %v", err)
	}
	defer revConn.Close()
	_ = revConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := revConn.ReadMessage(); err == nil {
		t.Fatalf("expected revoked device RPC-Mux connection to close immediately")
	}
}

func TestGitStatusCached_RecoversCleanlyAfterPanic(t *testing.T) {
	origFn := gitStatusFn
	t.Cleanup(func() { gitStatusFn = origFn })

	repoKey := t.TempDir()
	invalidateGitStatusCache(repoKey)

	started := make(chan struct{})
	proceed := make(chan struct{})
	var calls atomic.Int32
	gitStatusFn = func(ctx context.Context, root string) (*GitStatusResponse, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-proceed
			panic("simulated gitStatus panic")
		}
		return &GitStatusResponse{RepoName: "demo", Branch: "main", Clean: true}, nil
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() { _ = recover() }()
		_, _ = gitStatusCached(context.Background(), repoKey, false)
	}()

	<-started

	// Concurrent waiter joins the same singleflight entry and must unblock with an error
	// instead of deadlocking or nil-dereferencing when the leader panics.
	waiterDone := make(chan error, 1)
	go func() {
		_, err := gitStatusCached(context.Background(), repoKey, false)
		waiterDone <- err
	}()
	time.Sleep(25 * time.Millisecond)
	close(proceed)
	wg.Wait()

	select {
	case err := <-waiterDone:
		if err == nil {
			t.Fatalf("expected error for waiter after leader panic, got nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("waiter deadlocked after gitStatusCached leader panicked")
	}

	// Subsequent call must succeed normally (stale inflight entry was deleted).
	res, err := gitStatusCached(context.Background(), repoKey, false)
	if err != nil || res == nil || res.Branch != "main" {
		t.Fatalf("expected subsequent gitStatusCached call to recover cleanly, got res=%+v err=%v", res, err)
	}
}

type trackingReadCloser struct {
	r      *bytes.Reader
	readN  int
	closed bool
}

func (tr *trackingReadCloser) Read(p []byte) (int, error) {
	n, err := tr.r.Read(p)
	tr.readN += n
	return n, err
}

func (tr *trackingReadCloser) Close() error {
	tr.closed = true
	return nil
}

func TestMachineTranslate_DrainsNon2xxBodyBeforeClose(t *testing.T) {
	var bodyTracker *trackingReadCloser
	p := machineProxy(t, nil)
	p.aiAssistHTTPClient().Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		bodyTracker = &trackingReadCloser{r: bytes.NewReader([]byte(`{"error":"rate limited"}`))}
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Header:     http.Header{"Retry-After": {"1"}},
			Body:       bodyTracker,
			Request:    req,
		}, nil
	})
	configureMachine(t, p)
	_, _, err := p.TestTranslationConnectionForLang(context.Background(), "", "en")
	if err == nil {
		t.Fatalf("expected error on 429 response")
	}
	if bodyTracker == nil || !bodyTracker.closed {
		t.Fatalf("expected response body to be closed")
	}
	if bodyTracker.readN == 0 {
		t.Fatalf("expected non-2xx machine response body to be drained before close for keep-alive reuse")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

var _ io.ReadCloser = (*trackingReadCloser)(nil)

func TestUTF16LenFastPathParity(t *testing.T) {
	refUTF16Len := func(s string) int {
		n := 0
		for _, r := range s {
			if r > 0xFFFF {
				n += 2
			} else {
				n++
			}
		}
		return n
	}

	cases := []string{
		"",
		"hello world",
		strings.Repeat("func foo(x int) int { return x + 1 }\n", 100),
		"你好世界",
		"ASCII prefix 🔋🚀🎉 mixed with 中文 and emoji 👨‍👩‍👧‍👦!",
		string([]byte{0xff, 'a', 0xfe, 0x80, 'b', 0xe4, 0xb8, 'c'}),
		strings.Repeat("a", 255) + "中" + strings.Repeat("b", 100),
	}
	for _, s := range cases {
		if got, want := utf16Len(s), refUTF16Len(s); got != want {
			t.Errorf("utf16Len(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestFingerprintLiveTranslationsOrderIndependentAndLowAlloc(t *testing.T) {
	p1 := makeBenchmarkStreamPayload(60, 4)
	p1.LiveTextTranslations = map[string]string{
		"focus:1": "正在编译测试",
		"plan:2":  "验证边界条件",
		"step:3":  "执行回归检查",
	}
	p2 := makeBenchmarkStreamPayload(60, 4)
	p2.LiveTextTranslations = map[string]string{
		"step:3":  "执行回归检查",
		"focus:1": "正在编译测试",
		"plan:2":  "验证边界条件",
	}
	light := computeStepLightHashesIncremental(p1.Steps, nil, 0)
	fp1 := p1.FingerprintWithStepLightHashes(light)
	fp2 := p2.FingerprintWithStepLightHashes(light)
	if fp1 != fp2 {
		t.Fatalf("expected identical fingerprints for equal LiveTextTranslations maps:\n fp1=%s\n fp2=%s", fp1, fp2)
	}
	p2.LiveTextTranslations["plan:2"] = "已修改翻译"
	if p2.FingerprintWithStepLightHashes(light) == fp1 {
		t.Fatalf("expected LiveTextTranslations value change to change fingerprint")
	}

	// Verify FingerprintWithStepLightHashes allocates at most 1 heap object (the returned string)
	// for typical payloads with precomputed light hashes.
	plain := makeBenchmarkStreamPayload(500, 15)
	plainLight := computeStepLightHashesIncremental(plain.Steps, nil, 0)
	allocs := testing.AllocsPerRun(50, func() {
		_ = plain.FingerprintWithStepLightHashes(plainLight)
	})
	if allocs > 1 {
		t.Fatalf("expected FingerprintWithStepLightHashes <= 1 alloc/op, got %.1f", allocs)
	}
}

func BenchmarkUTF16Len_ASCII4KB(b *testing.B) {
	s := strings.Repeat("func handleStream(w http.ResponseWriter, r *http.Request) { return }\n", 60)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = utf16Len(s)
	}
}

func BenchmarkUTF16Len_MixedUTF8(b *testing.B) {
	s := strings.Repeat("Hello 世界 🚀 func test() { return 42 }\n", 80)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = utf16Len(s)
	}
}

