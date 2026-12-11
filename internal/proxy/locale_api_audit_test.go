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
	"antigravity-mobile/internal/testutil"
)

func TestFourLocaleAPIResponses_ZeroChineseLeakForEnAndFr(t *testing.T) {
	home := testutil.TempHome(t)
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
		{"nl-NL,nl;q=0.9", true, "manually on your computer", ""},
		{"tr-TR,tr;q=0.9", true, "", "onaylayın"},
		{"ru-RU,ru;q=0.9", true, "", "Подтвердите перед обновлением"},
		{"es-ES,es;q=0.9", true, "", "Confirma antes de actualizar"},
		{"de-DE,de;q=0.9", true, "", "Bitte bestätige"},
		{"fr-FR,fr;q=0.9", true, "", "Veuillez confirmer avant de mettre à jour"},
		{"id-ID,id;q=0.9", true, "", "Harap konfirmasi sebelum memperbarui"},
		{"in-ID,in;q=0.9", true, "", "Harap konfirmasi sebelum memperbarui"},
		{"th-TH,th;q=0.9", true, "", "กรุณายืนยันก่อนอัปเดต"},
		{"it-IT,it;q=0.9", true, "", "Conferma prima di aggiornare"},
		{"pl-PL,pl;q=0.9", true, "", "Potwierdź przed aktualizacją"},
		{"ar-SA,ar;q=0.9", true, "", "يرجى التأكيد قبل تحديث بوابة mgy"},
		{"uk-UA,uk;q=0.9", true, "", "Підтвердьте перед оновленням шлюзу mgy"},
		{"he-IL,he;q=0.9", true, "", "יש לאשר לפני עדכון שער mgy"},
		{"iw-IL,iw;q=0.9", true, "", "יש לאשר לפני עדכון שער mgy"},
		{"ms-MY,ms;q=0.9", true, "", "Sila sahkan sebelum mengemas kini get laluan mgy"},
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

	// 2. Context Breakdown Top-3 labels across locales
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
		{"fr", true, "Réflexion", "Terminal"},
		{"id", true, "Berpikir", "Terminal"},
		{"in-ID", true, "Berpikir", "Terminal"},
		{"th", true, "การคิดวิเคราะห์", "เทอร์มินัล"},
		{"it", true, "Riflessione", "Terminale"},
		{"pl", true, "Myślenie", "Terminal"},
		{"ar", true, "التفكير", "الطرفية"},
		{"uk", true, "Міркування", "Термінал"},
		{"he", true, "חשיבה", "מסוף"},
		{"iw-IL", true, "חשיבה", "מסוף"},
		{"ms", true, "Pemikiran", "Terminal"},
		{"en", true, "Thinking", "Terminal"},
		{"nl-NL", true, "Thinking", "Terminal"},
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
		{"fr-FR", true, "Question annexe"},
		{"id-ID", true, "Pertanyaan sampingan"},
		{"in-ID", true, "Pertanyaan sampingan"},
		{"th-TH", true, "คำถามแยก"},
		{"it-IT", true, "Domanda a latere"},
		{"pl-PL", true, "Pytanie poboczne"},
		{"ar-SA", true, "سؤال جانبي"},
		{"uk-UA", true, "Побічне запитання"},
		{"he-IL", true, "שאלת צד"},
		{"iw-IL", true, "שאלת צד"},
		{"ms-MY", true, "Soalan Sampingan"},
		{"en-US", true, "Side Question"},
		{"nl-NL", true, "Side Question"},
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

	// 4. BTW prompt formatting across locales
	if got := formatBtwPromptForLang("", "some code", "en-US"); containsHan([]byte(got)) || !strings.Contains(got, "Please explain") {
		t.Errorf("formatBtwPromptForLang(en-US) = %q", got)
	}
	if got := formatBtwPromptForLang("why?", "some code", "nl-NL"); containsHan([]byte(got)) || !strings.Contains(got, "Regarding the following") {
		t.Errorf("formatBtwPromptForLang(nl-NL) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "it-IT"); containsHan([]byte(got)) || !strings.Contains(got, "Spiega quanto segue") {
		t.Errorf("formatBtwPromptForLang(it-IT) = %q", got)
	}
	if got := formatBtwPromptForLang("perché?", "code", "it"); containsHan([]byte(got)) || !strings.Contains(got, "Riguardo a quanto segue") {
		t.Errorf("formatBtwPromptForLang(it) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "pl-PL"); containsHan([]byte(got)) || !strings.Contains(got, "Wyjaśnij poniższą treść") {
		t.Errorf("formatBtwPromptForLang(pl-PL) = %q", got)
	}
	if got := formatBtwPromptForLang("dlaczego?", "code", "pl"); containsHan([]byte(got)) || !strings.Contains(got, "W odniesieniu do poniższej treści") {
		t.Errorf("formatBtwPromptForLang(pl) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "ar-SA"); containsHan([]byte(got)) || !strings.Contains(got, "يرجى شرح ما يلي") {
		t.Errorf("formatBtwPromptForLang(ar-SA) = %q", got)
	}
	if got := formatBtwPromptForLang("لماذا؟", "code", "ar"); containsHan([]byte(got)) || !strings.Contains(got, "بخصوص ما يلي") {
		t.Errorf("formatBtwPromptForLang(ar) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "uk-UA"); containsHan([]byte(got)) || !strings.Contains(got, "Будь ласка, поясніть наступне") {
		t.Errorf("formatBtwPromptForLang(uk-UA) = %q", got)
	}
	if got := formatBtwPromptForLang("чому?", "code", "uk"); containsHan([]byte(got)) || !strings.Contains(got, "Щодо наступного") {
		t.Errorf("formatBtwPromptForLang(uk) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "he-IL"); containsHan([]byte(got)) || !strings.Contains(got, "אנא הסבר את הדברים הבאים") {
		t.Errorf("formatBtwPromptForLang(he-IL) = %q", got)
	}
	if got := formatBtwPromptForLang("למה?", "code", "iw-IL"); containsHan([]byte(got)) || !strings.Contains(got, "לגבי הדברים הבאים") {
		t.Errorf("formatBtwPromptForLang(iw-IL) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "ms-MY"); containsHan([]byte(got)) || !strings.Contains(got, "Sila terangkan perkara berikut") {
		t.Errorf("formatBtwPromptForLang(ms-MY) = %q", got)
	}
	if got := formatBtwPromptForLang("mengapa?", "code", "ms"); containsHan([]byte(got)) || !strings.Contains(got, "Berkenaan perkara berikut") {
		t.Errorf("formatBtwPromptForLang(ms) = %q", got)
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
	if got := formatBtwPromptForLang("", "code", "fr-FR"); containsHan([]byte(got)) || !strings.Contains(got, "Veuillez expliquer ce qui suit") {
		t.Errorf("formatBtwPromptForLang(fr-FR) = %q", got)
	}
	if got := formatBtwPromptForLang("pourquoi ?", "code", "fr"); containsHan([]byte(got)) || !strings.Contains(got, "À propos de ce qui suit") {
		t.Errorf("formatBtwPromptForLang(fr) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "id-ID"); containsHan([]byte(got)) || !strings.Contains(got, "Tolong jelaskan hal berikut") {
		t.Errorf("formatBtwPromptForLang(id-ID) = %q", got)
	}
	if got := formatBtwPromptForLang("kenapa?", "code", "in-ID"); containsHan([]byte(got)) || !strings.Contains(got, "Mengenai hal berikut") {
		t.Errorf("formatBtwPromptForLang(in-ID) = %q", got)
	}
	if got := formatBtwPromptForLang("", "code", "th-TH"); containsHan([]byte(got)) || !strings.Contains(got, "โปรดอธิบายเนื้อหาต่อไปนี้") {
		t.Errorf("formatBtwPromptForLang(th-TH) = %q", got)
	}
	if got := formatBtwPromptForLang("ทำไม?", "code", "th"); containsHan([]byte(got)) || !strings.Contains(got, "เกี่ยวกับเนื้อหาต่อไปนี้") {
		t.Errorf("formatBtwPromptForLang(th) = %q", got)
	}

	// 5. Phase 4 + Automations validation errors never leak Chinese across non-CJK locales
	for _, ep := range []struct {
		handler http.HandlerFunc
		path    string
		body    string
		wantTr  string
		wantRu  string
		wantEs  string
		wantDe  string
		wantFr  string
		wantId  string
		wantTh  string
		wantIt  string
		wantPl  string
		wantAr  string
		wantUk  string
		wantHe  string
		wantMs  string
	}{
		{p.HandleBrowserViewer, "/gateway/browser/renew", `{}`, "sessionId eksik", "Отсутствует sessionId", "Falta sessionId", "sessionId fehlt", "sessionId manquant", "sessionId tidak ada", "ขาด sessionId", "sessionId mancante", "Brak parametru sessionId", "معرّف sessionId مفقود", "Відсутній параметр sessionId", "חסר פרמטר sessionId", "sessionId tiada"},
		{p.HandleRemotes, "/gateway/remotes/connect", `{}`, "Uzak ana bilgisayar", "Отсутствует конфигурация удалённого хоста", "Falta la configuración del host remoto", "Konfiguration des Remote-Hosts fehlt", "Configuration de l'hôte distant manquante", "Konfigurasi host jarak jauh tidak ada", "ขาดการตั้งค่าโฮสต์ระยะไกล", "Configurazione host remoto mancante", "Brak konfiguracji zdalnego hosta", "إعداد المضيف البعيد مفقود", "Відсутня конфігурація віддаленого хоста", "חסרה תצורת מארח מרוחק", "Konfigurasi hos jauh tiada"},
		{p.HandlePluginManageExtra, "/gateway/plugins/delete", `{}`, "pluginId eksik", "Отсутствует pluginId", "Falta pluginId", "pluginId fehlt", "pluginId manquant", "pluginId tidak ada", "ขาด pluginId", "pluginId mancante", "Brak pluginId", "معرّف pluginId مفقود", "Відсутній параметр pluginId", "חסר פרמטר pluginId", "pluginId tiada"},
		{p.HandleMcpOAuth, "/gateway/oauth/callback-forward", `{"callbackUrl":"https://evil.example/cb"}`, "yerel geri çağırımlarına", "локальные callback-ссылки", "devoluciones de llamada locales", "Loopback-Callbacks", "rappels locaux", "callback lokal", "ลิงก์เรียกกลับภายในเครื่อง", "callback locali", "lokalne wywołania zwrotne", "بردود الاتصال المحلية", "локальні зворотні виклики", "קישורי callback מקומיים", "panggil balik gelung balik"},
		{p.HandleDesktopUpdate, "/gateway/desktop/update/apply", `{"confirm":false}`, "onaylayın", "Подтвердите перед обновлением", "Confirma antes de actualizar", "Bitte bestätige", "Veuillez confirmer avant de mettre à jour", "Harap konfirmasi sebelum memperbarui", "กรุณายืนยันก่อนอัปเดต", "Conferma prima di aggiornare", "Potwierdź przed aktualizacją", "يرجى التأكيد قبل تحديث سطح المكتب", "Підтвердьте перед оновленням", "יש לאשר לפני עדכון", "Sila sahkan sebelum mengemas kini"},
		{p.HandleArtifactSnapshots, "/gateway/artifacts/snapshots", `{}`, "cascadeId eksik", "Отсутствует корректный cascadeId", "Falta un cascadeId válido", "Gültige cascadeId fehlt", "cascadeId valide manquant", "cascadeId yang valid tidak ada", "ขาด cascadeId ที่ถูกต้อง", "cascadeId valido mancante", "Brak prawidłowego cascadeId", "معرّف cascadeId الصالح مفقود", "Відсутній дійсний cascadeId", "חסר cascadeId תקין", "cascadeId yang sah tiada"},
		{p.HandleAutomationCreateDelete, "/gateway/automations/create", `{}`, "Cron ifadesi", "Cron-выражение", "expresión Cron", "Cron-Ausdruck", "expression Cron", "Ekspresi Cron", "นิพจน์ Cron", "espressione Cron", "Wyrażenie Cron", "تعبير Cron", "вираз Cron", "ביטוי Cron", "Ungkapan Cron"},
	} {
		for _, al := range []string{"en-US", "nl-NL", "ko-KR", "tr-TR", "ru-RU", "es-ES", "de-DE", "fr-FR", "id-ID", "in-ID", "th-TH", "it-IT", "pl-PL", "ar-SA", "uk-UA", "he-IL", "iw-IL", "ms-MY"} {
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
			case "fr-FR":
				if !strings.Contains(rec.Body.String(), ep.wantFr) {
					t.Errorf("%s (fr-FR) missing French %q: %s", ep.path, ep.wantFr, rec.Body.String())
				}
			case "id-ID", "in-ID":
				if !strings.Contains(rec.Body.String(), ep.wantId) {
					t.Errorf("%s (%s) missing Indonesian %q: %s", ep.path, al, ep.wantId, rec.Body.String())
				}
			case "th-TH":
				if !strings.Contains(rec.Body.String(), ep.wantTh) {
					t.Errorf("%s (th-TH) missing Thai %q: %s", ep.path, ep.wantTh, rec.Body.String())
				}
			case "it-IT":
				if !strings.Contains(rec.Body.String(), ep.wantIt) {
					t.Errorf("%s (it-IT) missing Italian %q: %s", ep.path, ep.wantIt, rec.Body.String())
				}
			case "pl-PL":
				if !strings.Contains(rec.Body.String(), ep.wantPl) {
					t.Errorf("%s (pl-PL) missing Polish %q: %s", ep.path, ep.wantPl, rec.Body.String())
				}
			case "ar-SA":
				if !strings.Contains(rec.Body.String(), ep.wantAr) {
					t.Errorf("%s (ar-SA) missing Arabic %q: %s", ep.path, ep.wantAr, rec.Body.String())
				}
			case "uk-UA":
				if !strings.Contains(rec.Body.String(), ep.wantUk) {
					t.Errorf("%s (uk-UA) missing Ukrainian %q: %s", ep.path, ep.wantUk, rec.Body.String())
				}
			case "he-IL", "iw-IL":
				if !strings.Contains(rec.Body.String(), ep.wantHe) {
					t.Errorf("%s (%s) missing Hebrew %q: %s", ep.path, al, ep.wantHe, rec.Body.String())
				}
			case "ms-MY":
				if !strings.Contains(rec.Body.String(), ep.wantMs) {
					t.Errorf("%s (ms-MY) missing Malay %q: %s", ep.path, ep.wantMs, rec.Body.String())
				}
			}
		}
	}

	// 6. Local sidecar automation event default message across locales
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
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "nl-NL"); len(evs) != 1 || evs[0].Message != "Automation completed" {
		t.Errorf("sidecar event (nl-NL) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "it-IT"); len(evs) != 1 || evs[0].Message != "Automazione completata" {
		t.Errorf("sidecar event (it-IT) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "pl-PL"); len(evs) != 1 || evs[0].Message != "Automatyzacja zakończona" {
		t.Errorf("sidecar event (pl-PL) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "ar-SA"); len(evs) != 1 || evs[0].Message != "اكتملت الأتمتة" {
		t.Errorf("sidecar event (ar-SA) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "uk-UA"); len(evs) != 1 || evs[0].Message != "Автоматизацію завершено" {
		t.Errorf("sidecar event (uk-UA) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "he-IL"); len(evs) != 1 || evs[0].Message != "האוטומציה הושלמה" {
		t.Errorf("sidecar event (he-IL) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "iw-IL"); len(evs) != 1 || evs[0].Message != "האוטומציה הושלמה" {
		t.Errorf("sidecar event (iw-IL) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "ms-MY"); len(evs) != 1 || evs[0].Message != "Automasi selesai" {
		t.Errorf("sidecar event (ms-MY) = %+v", evs)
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
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "fr-FR"); len(evs) != 1 || evs[0].Message != "Automatisation terminée" {
		t.Errorf("sidecar event (fr-FR) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "id-ID"); len(evs) != 1 || evs[0].Message != "Otomatisasi selesai" {
		t.Errorf("sidecar event (id-ID) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "in-ID"); len(evs) != 1 || evs[0].Message != "Otomatisasi selesai" {
		t.Errorf("sidecar event (in-ID) = %+v", evs)
	}
	if evs := readLocalSidecarEventsForLang("sched-test", "Test", 5, "th-TH"); len(evs) != 1 || evs[0].Message != "การทำงานอัตโนมัติเสร็จสมบูรณ์" {
		t.Errorf("sidecar event (th-TH) = %+v", evs)
	}

	// 7. MGY_DISABLE_REMOTE_UPDATE policy reason on GET /gateway/self/update is localized across locales
	t.Setenv("MGY_DISABLE_REMOTE_UPDATE", "1")
	for _, tc := range []struct {
		al        string
		wantNoHan bool
		wantSub   string
	}{
		{"zh-CN", false, "宿主机策略已禁用远程更新"},
		{"en-US", true, "Remote update disabled by host policy"},
		{"fr-FR", true, "Mise à jour à distance désactivée"},
		{"id-ID", true, "Pembaruan jarak jauh dinonaktifkan"},
		{"in-ID", true, "Pembaruan jarak jauh dinonaktifkan"},
		{"th-TH", true, "การอัปเดตระยะไกลถูกปิดใช้งาน"},
		{"it-IT", true, "Aggiornamento remoto disattivato"},
		{"pl-PL", true, "Zdalna aktualizacja jest wyłączona"},
		{"ar-SA", true, "تم تعطيل التحديث عن بُعد"},
		{"uk-UA", true, "Віддалене оновлення вимкнено"},
		{"he-IL", true, "עדכון מרחוק מושבת"},
		{"iw-IL", true, "עדכון מרחוק מושבת"},
		{"ms-MY", true, "Kemas kini jauh dinyahdayakan"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil)
		req.Header.Set("Accept-Language", tc.al)
		rec := httptest.NewRecorder()
		p.HandleGatewaySelfUpdate(rec, req)
		var st GatewaySelfUpdateStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("unmarshal self-update policy (%s): %v", tc.al, err)
		}
		if tc.wantNoHan && containsHan([]byte(st.CannotUpdateReason)) {
			t.Errorf("self-update policy reason leaked Han for %s: %q", tc.al, st.CannotUpdateReason)
		}
		if !strings.Contains(st.CannotUpdateReason, tc.wantSub) {
			t.Errorf("self-update policy reason (%s) = %q, want %q", tc.al, st.CannotUpdateReason, tc.wantSub)
		}
	}
}
