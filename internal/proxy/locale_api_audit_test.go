package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
)

func TestFourLocaleAPIResponses_ZeroChineseLeakForEnAndFr(t *testing.T) {
	prev := i18n.GetNativeLocale()
	t.Cleanup(func() { i18n.SetNativeLocale(prev) })
	// Simulate a Chinese host Mac to prove English and French clients never inherit Chinese chrome.
	i18n.SetNativeLocale("zh-CN")

	p := NewProxy(inspector.NewInspector(time.Second))
	p.SetGatewayVersion("dev")

	// 1. Self-update capability & apply confirm error across locales
	for _, tc := range []struct {
		al        string
		wantNoHan bool
		wantSub   string
		wantApply string
	}{
		{"zh-CN", false, "手动更新", ""},
		{"ja-JP", false, "手動更新", ""},
		{"en-US", true, "manually on your computer", ""},
		{"fr-FR,fr;q=0.9", true, "manually on your computer", ""},
		{"tr-TR,tr;q=0.9", true, "", "onaylayın"},
		{"ru-RU,ru;q=0.9", true, "", "Подтвердите перед обновлением"},
		{"es-ES,es;q=0.9", true, "", "Confirma antes de actualizar"},
		{"de-DE,de;q=0.9", true, "", "Bitte bestätigen Sie"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil)
		req.Header.Set("Accept-Language", tc.al)
		rec := httptest.NewRecorder()
		p.selfUpdateCheckFn = func(_ context.Context, _ string, _ bool) (string, error) { return "v1.2.8", nil }
		p.HandleGatewaySelfUpdate(rec, req)
		var st GatewaySelfUpdateStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("unmarshal self-update (%s): %v", tc.al, err)
		}
		if tc.wantNoHan && containsHan([]byte(st.CannotUpdateReason)) {
			t.Errorf("self-update reason leaked Han for %s: %q", tc.al, st.CannotUpdateReason)
		}
		if tc.wantSub != "" && !strings.Contains(st.CannotUpdateReason, tc.wantSub) {
			t.Errorf("self-update reason (%s) = %q, want substring %q", tc.al, st.CannotUpdateReason, tc.wantSub)
		}

		reqApply := httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":false}`))
		reqApply.Header.Set("Accept-Language", tc.al)
		recApply := httptest.NewRecorder()
		p.HandleGatewaySelfUpdate(recApply, reqApply)
		if tc.wantNoHan && containsHan(recApply.Body.Bytes()) {
			t.Errorf("self-update apply error leaked Han for %s: %s", tc.al, recApply.Body.String())
		}
		if tc.wantApply != "" && !strings.Contains(recApply.Body.String(), tc.wantApply) {
			t.Errorf("self-update apply error (%s) expected %q, got: %s", tc.al, tc.wantApply, recApply.Body.String())
		}
	}

	// 2. Context Breakdown Top-3 labels across 4 locales
	longThinking := strings.Repeat("reasoning step detail ", 120)
	longCmd := strings.Repeat("go test ./... ", 120)
	steps := []TrajectoryStep{
		{PlannerResponse: &TrajectoryPlannerResponse{Thinking: longThinking, Response: "ok"}},
		{RunCommand: &TrajectoryRunCommand{CommandLine: longCmd}},
	}
	for _, tc := range []struct {
		lang      string
		wantNoHan bool
		wantThink string
		wantTerm  string
	}{
		{"zh", false, "深度思考", "终端命令"},
		{"ja", false, "思考プロセス", "ターミナル"},
		{"tr", true, "Düşünme", "Terminal"},
		{"ru", true, "Размышление", "Терминал"},
		{"es", true, "Razonamiento", "Terminal"},
		{"de", true, "Denkprozess", "Terminal"},
		{"en", true, "Thinking", "Terminal"},
		{"fr-FR", true, "Thinking", "Terminal"},
	} {
		cm := applyTrajectoryContextEnrichmentForLang(&ContextMeterItem{UsedTokens: 5000, MaxTokens: 200000}, steps, nil, tc.lang)
		if cm == nil || cm.Breakdown == nil || len(cm.Breakdown.TopConsumers) < 2 {
			t.Fatalf("expected top consumers for %s, got %+v", tc.lang, cm)
		}
		joined := cm.Breakdown.TopConsumers[0].Label + " | " + cm.Breakdown.TopConsumers[1].Label
		if tc.wantNoHan && containsHan([]byte(joined)) {
			t.Errorf("ContextBreakdown leaked Han for %s: %q", tc.lang, joined)
		}
		if !strings.Contains(joined, tc.wantThink) || !strings.Contains(joined, tc.wantTerm) {
			t.Errorf("ContextBreakdown (%s) = %q, want %q and %q", tc.lang, joined, tc.wantThink, tc.wantTerm)
		}
	}

	// 3. Slash Commands (/workflow & /btw) per-request localization
	p.slashCache.mu.Lock()
	p.slashCache.options, p.slashCache.infoByName = buildSlashCommandTables(nil)
	p.slashCache.fetchedAt = time.Now()
	p.slashCache.mu.Unlock()
	for _, tc := range []struct {
		al        string
		wantNoHan bool
		wantBtw   string
	}{
		{"zh-CN", false, "旁路提问"},
		{"ja-JP", false, "サイド質問"},
		{"tr-TR", true, "Yan Soru"},
		{"ru-RU", true, "Боковой вопрос"},
		{"es-ES", true, "Pregunta paralela"},
		{"de-DE", true, "Nebenfrage"},
		{"en-US", true, "Side Question"},
		{"fr-FR", true, "Side Question"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/gateway/slash-commands", nil)
		req.Header.Set("Accept-Language", tc.al)
		rec := httptest.NewRecorder()
		p.HandleSlashCommands(rec, req)
		if tc.wantNoHan && containsHan(rec.Body.Bytes()) {
			t.Errorf("/gateway/slash-commands leaked Han for %s: %s", tc.al, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), tc.wantBtw) {
			t.Errorf("/gateway/slash-commands (%s) missing %q: %s", tc.al, tc.wantBtw, rec.Body.String())
		}
	}

	// 4. BTW prompt formatting across 4 locales
	if got := formatBtwPromptForLang("", "some code", "en-US"); containsHan([]byte(got)) || !strings.Contains(got, "Please explain") {
		t.Errorf("formatBtwPromptForLang(en-US) = %q", got)
	}
	if got := formatBtwPromptForLang("why?", "some code", "fr-FR"); containsHan([]byte(got)) || !strings.Contains(got, "Regarding the following") {
		t.Errorf("formatBtwPromptForLang(fr-FR) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "ja"); !strings.Contains(got, "説明してください") {
		t.Errorf("formatBtwPromptForLang(ja) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "tr-TR"); containsHan([]byte(got)) || !strings.Contains(got, "Lütfen aşağıdakini açıklayın") {
		t.Errorf("formatBtwPromptForLang(tr-TR) = %q", got)
	}
	if got := formatBtwPromptForLang("neden?", "code", "tr"); containsHan([]byte(got)) || !strings.Contains(got, "Aşağıdaki hakkında") {
		t.Errorf("formatBtwPromptForLang(tr) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "ru-RU"); containsHan([]byte(got)) || !strings.Contains(got, "Пожалуйста, объясните следующее") {
		t.Errorf("formatBtwPromptForLang(ru-RU) = %q", got)
	}
	if got := formatBtwPromptForLang("почему?", "code", "ru"); containsHan([]byte(got)) || !strings.Contains(got, "По поводу следующего") {
		t.Errorf("formatBtwPromptForLang(ru) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "es-ES"); containsHan([]byte(got)) || !strings.Contains(got, "Por favor, explica lo siguiente") {
		t.Errorf("formatBtwPromptForLang(es-ES) = %q", got)
	}
	if got := formatBtwPromptForLang("¿por qué?", "code", "es"); containsHan([]byte(got)) || !strings.Contains(got, "Con respecto a lo siguiente") {
		t.Errorf("formatBtwPromptForLang(es) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "de-DE"); containsHan([]byte(got)) || !strings.Contains(got, "Bitte erkläre Folgendes") {
		t.Errorf("formatBtwPromptForLang(de-DE) = %q", got)
	}
	if got := formatBtwPromptForLang("warum?", "code", "de"); containsHan([]byte(got)) || !strings.Contains(got, "Zu Folgendem") {
		t.Errorf("formatBtwPromptForLang(de) = %q", got)
	}

	// 5. Phase 4 + Automations validation errors never leak Chinese to en-US, fr-FR, ko-KR, tr-TR, ru-RU, es-ES, or de-DE
	for _, ep := range []struct {
		handler http.HandlerFunc
		path    string
		body    string
		wantTr  string
		wantRu  string
		wantEs  string
		wantDe  string
	}{
		{p.HandleBrowserViewer, "/gateway/browser/renew", `{}`, "sessionId eksik", "Отсутствует sessionId", "Falta sessionId", "sessionId fehlt"},
		{p.HandleRemotes, "/gateway/remotes/connect", `{}`, "Uzak ana bilgisayar", "Отсутствует конфигурация удалённого хоста", "Falta la configuración del host remoto", "Konfiguration des Remote-Hosts fehlt"},
		{p.HandlePluginManageExtra, "/gateway/plugins/delete", `{}`, "pluginId eksik", "Отсутствует pluginId", "Falta pluginId", "pluginId fehlt"},
		{p.HandleMcpOAuth, "/gateway/oauth/callback-forward", `{"callbackUrl":"https://evil.example/cb"}`, "yerel geri çağırımlarına", "локальные callback-ссылки", "devoluciones de llamada locales", "Loopback-Callbacks"},
		{p.HandleDesktopUpdate, "/gateway/desktop/update/apply", `{"confirm":false}`, "onaylayın", "Подтвердите перед обновлением", "Confirma antes de actualizar", "Bitte bestätigen Sie"},
		{p.HandleArtifactSnapshots, "/gateway/artifacts/snapshots", `{}`, "cascadeId eksik", "Отсутствует корректный cascadeId", "Falta un cascadeId válido", "Gültige cascadeId fehlt"},
		{p.HandleAutomationCreateDelete, "/gateway/automations/create", `{}`, "Cron ifadesi", "Cron-выражение", "expresión Cron", "Cron-Ausdruck"},
	} {
		for _, al := range []string{"en-US", "fr-FR", "ko-KR", "tr-TR", "ru-RU", "es-ES", "de-DE"} {
			req := httptest.NewRequest(http.MethodPost, ep.path, strings.NewReader(ep.body))
			req.Header.Set("Accept-Language", al)
			rec := httptest.NewRecorder()
			ep.handler(rec, req)
			if containsHan(rec.Body.Bytes()) {
				t.Errorf("%s (%s) leaked Chinese: %s", ep.path, al, rec.Body.String())
			}
			switch al {
			case "tr-TR":
				if !strings.Contains(rec.Body.String(), ep.wantTr) {
					t.Errorf("%s (tr-TR) missing Turkish %q: %s", ep.path, ep.wantTr, rec.Body.String())
				}
			case "ru-RU":
				if !strings.Contains(rec.Body.String(), ep.wantRu) {
					t.Errorf("%s (ru-RU) missing Russian %q: %s", ep.path, ep.wantRu, rec.Body.String())
				}
			case "es-ES":
				if !strings.Contains(rec.Body.String(), ep.wantEs) {
					t.Errorf("%s (es-ES) missing Spanish %q: %s", ep.path, ep.wantEs, rec.Body.String())
				}
			case "de-DE":
				if !strings.Contains(rec.Body.String(), ep.wantDe) {
					t.Errorf("%s (de-DE) missing German %q: %s", ep.path, ep.wantDe, rec.Body.String())
				}
			}
		}
	}

	// 6. Local sidecar automation event default message across locales
	home := t.TempDir()
	t.Setenv("HOME", home)
	evDir := filepath.Join(home, ".gemini", "antigravity", "sidecar_data", "sched-test", "events")
	if err := os.MkdirAll(evDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(evDir, "20261127_120000.json"), []byte(`{"timestampMs":"1795665600000"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "en"); len(evs) != 1 || evs[0].Message != "Automation completed" {
		t.Errorf("sidecar event (en) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "fr-FR"); len(evs) != 1 || evs[0].Message != "Automation completed" {
		t.Errorf("sidecar event (fr-FR) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "ja"); len(evs) != 1 || !strings.Contains(evs[0].Message, "オートメーション") {
		t.Errorf("sidecar event (ja) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "tr-TR"); len(evs) != 1 || evs[0].Message != "Otomasyon tamamlandı" {
		t.Errorf("sidecar event (tr-TR) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "ru-RU"); len(evs) != 1 || evs[0].Message != "Автоматизация завершена" {
		t.Errorf("sidecar event (ru-RU) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "es-ES"); len(evs) != 1 || evs[0].Message != "Automatización completada" {
		t.Errorf("sidecar event (es-ES) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "de-DE"); len(evs) != 1 || evs[0].Message != "Automatisierung abgeschlossen" {
		t.Errorf("sidecar event (de-DE) = %+v", evs)
	}
}
