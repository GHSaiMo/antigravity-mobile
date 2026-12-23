package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestPhase1_MTAndYoudaoErrorsLocalizedWithoutEnglishTail(t *testing.T) {
	// Youdao error 108 in Japanese must be pure Japanese with zero English error tail
	gotJa := formatAIAssistTestError(youdaoAPIError("108"), "", i18n.LangJa)
	if !strings.Contains(gotJa, "108") || strings.Contains(gotJa, "invalid AppKey") {
		t.Fatalf("youdao 108 (ja) = %q, expected localized Japanese without raw EN tail", gotJa)
	}
	// Youdao missing credentials in Arabic
	gotAr := formatAIAssistTestError(errYoudaoCredsRequired, "", i18n.LangAr)
	if strings.Contains(gotAr, "requires") {
		t.Fatalf("youdao creds (ar) = %q, expected localized Arabic", gotAr)
	}
	// DeepLX unsupported target language in Thai
	gotTh := formatAIAssistTestError(mtUnsupportedLangError{provider: "DeepLX", lang: "th"}, "", i18n.LangTh)
	if !strings.Contains(gotTh, "DeepLX") || !strings.Contains(gotTh, "th") || strings.Contains(gotTh, "does not support") {
		t.Fatalf("DeepLX th (th) = %q, expected localized Thai", gotTh)
	}
	// Generic provider HTTP 502 in German
	gotDe := formatAIAssistTestError(machineStatus(502), "", i18n.LangDe)
	if !strings.Contains(gotDe, "502") || strings.Contains(gotDe, "returned HTTP") {
		t.Fatalf("machineStatus 502 (de) = %q, expected localized German", gotDe)
	}
}

func TestPhase1_CodedAPIErrorContractAndHeaderPrecedence(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/gateway/automations/action?lang=en", strings.NewReader(`{}`))
	req.Header.Set("X-Mgy-Lang", "ja")
	req.Header.Set("Accept-Language", "de-DE")
	if got := resolveRequestUILang(req); got != i18n.LangJa {
		t.Fatalf("resolveRequestUILang X-Mgy-Lang precedence = %q, want ja", got)
	}

	rr := httptest.NewRecorder()
	writeAPIError(rr, req, http.StatusBadRequest, "sidecar_id_required", "api.err.sidecar_id_required")
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rr.Code)
	}
	var payload map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal coded error: %v (%s)", err, rr.Body.String())
	}
	if payload["code"] != "sidecar_id_required" {
		t.Fatalf("code = %q, want sidecar_id_required", payload["code"])
	}
	if payload["error"] == "" || payload["error"] == "sidecarId cannot be empty" {
		t.Fatalf("expected Japanese localized error, got %q", payload["error"])
	}
}

func TestPhase1_WorkflowTemplatesLocalized(t *testing.T) {
	enTpls := DefaultWorkflowTemplatesForLang(i18n.LangEn)
	jaTpls := DefaultWorkflowTemplatesForLang(i18n.LangJa)
	zhTpls := DefaultWorkflowTemplatesForLang(i18n.LangZh)
	if len(enTpls) != 4 || len(jaTpls) != 4 || len(zhTpls) != 4 {
		t.Fatalf("unexpected template lengths: en=%d ja=%d zh=%d", len(enTpls), len(jaTpls), len(zhTpls))
	}
	if enTpls[0].Title == zhTpls[0].Title || jaTpls[0].Title == enTpls[0].Title {
		t.Fatalf("expected localized workflow template titles: en=%q ja=%q zh=%q", enTpls[0].Title, jaTpls[0].Title, zhTpls[0].Title)
	}
}
