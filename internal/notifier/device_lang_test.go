package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/proxy"
)

func hasHanRune(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func TestPushDeviceStore_LanguagePersistence(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "push_devices.json")
	store, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	tok := sampleHexToken("aa11")
	if err := store.UpsertAlertToken("dev-ja", "ios", tok, "production", nil, nil); err != nil {
		t.Fatalf("UpsertAlertToken: %v", err)
	}
	if err := store.UpdateLanguage("dev-ja", "ja-JP"); err != nil {
		t.Fatalf("UpdateLanguage: %v", err)
	}

	reloaded, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("reload NewPushDeviceStore: %v", err)
	}
	targets := reloaded.ListAlertTargets()
	if len(targets) != 1 || targets[0].Lang != i18n.LangJa {
		t.Fatalf("expected reloaded Lang=ja, got %+v", targets)
	}

	// Traditional Chinese locale tags (zh-TW / zh-HK / zh-Hant) must persist as canonical "zh-Hant".
	if err := reloaded.UpdateLanguage("dev-ja", "zh-TW"); err != nil {
		t.Fatalf("UpdateLanguage(zh-TW): %v", err)
	}
	targets = reloaded.ListAlertTargets()
	if len(targets) != 1 || targets[0].Lang != i18n.LangZhHant {
		t.Fatalf("expected zh-TW to persist as Lang=zh-Hant, got %+v", targets)
	}

	// Turkish locale tags (tr / tr-TR / tr-CY) must persist as canonical "tr".
	if err := reloaded.UpdateLanguage("dev-ja", "tr-TR"); err != nil {
		t.Fatalf("UpdateLanguage(tr-TR): %v", err)
	}
	targets = reloaded.ListAlertTargets()
	if len(targets) != 1 || targets[0].Lang != i18n.LangTr {
		t.Fatalf("expected tr-TR to persist as Lang=tr, got %+v", targets)
	}

	// Vietnamese, Korean, Brazilian Portuguese, Russian, Spanish, and German locale tags must persist as canonical codes.
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"vi-VN", i18n.LangVi},
		{"ko-KR", i18n.LangKo},
		{"pt-BR", i18n.LangPtBR},
		{"pt-PT", i18n.LangPtBR},
		{"ru-RU", i18n.LangRu},
		{"es-ES", i18n.LangEs},
		{"es-MX", i18n.LangEs},
		{"de-DE", i18n.LangDe},
		{"de-CH", i18n.LangDe},
		{"fr-FR", i18n.LangFr},
		{"fr-CA", i18n.LangFr},
		{"id-ID", i18n.LangId},
		{"in-ID", i18n.LangId},
		{"th-TH", i18n.LangTh},
		{"it-IT", i18n.LangIt},
		{"pl-PL", i18n.LangPl},
		{"ar-SA", i18n.LangAr},
		{"ar-EG", i18n.LangAr},
		{"uk-UA", i18n.LangUk},
		{"he-IL", i18n.LangHe},
		{"iw-IL", i18n.LangHe},
		{"ms-MY", i18n.LangMs},
	} {
		if err := reloaded.UpdateLanguage("dev-ja", tc.raw); err != nil {
			t.Fatalf("UpdateLanguage(%s): %v", tc.raw, err)
		}
		targets = reloaded.ListAlertTargets()
		if len(targets) != 1 || targets[0].Lang != tc.want {
			t.Fatalf("expected %s to persist as Lang=%s, got %+v", tc.raw, tc.want, targets)
		}
	}

	// Unsupported explicit locale (e.g. nl-NL) must persist as "en" (never remain empty / leak zh).
	if err := reloaded.UpdateLanguage("dev-ja", "nl-NL"); err != nil {
		t.Fatalf("UpdateLanguage(nl-NL): %v", err)
	}
	targets = reloaded.ListAlertTargets()
	if len(targets) != 1 || targets[0].Lang != i18n.LangEn {
		t.Fatalf("expected nl-NL to persist as Lang=en, got %+v", targets)
	}
}

func TestAPNsPerDeviceLanguageRouting(t *testing.T) {
	prevLang := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	defer i18n.SetLang(prevLang)

	var (
		mu      sync.Mutex
		byToken = make(map[string]APNsRelayAlertRequest)
	)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsRelayAlertRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		byToken[req.DeviceToken] = req
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relay.Close()

	store, _ := NewPushDeviceStore("")
	tokJa := sampleHexToken("11aa")
	tokZhHant := sampleHexToken("11bb")
	tokTr := sampleHexToken("11cc")
	tokEn := sampleHexToken("22bb")
	tokLegacy := sampleHexToken("33cc")

	_ = store.UpsertAlertToken("dev-ja", "ios", tokJa, "production", nil, nil)
	_ = store.UpdateLanguage("dev-ja", "ja")
	_ = store.UpsertAlertToken("dev-zh-hant", "ios", tokZhHant, "production", nil, nil)
	_ = store.UpdateLanguage("dev-zh-hant", "zh-Hant-TW")
	_ = store.UpsertAlertToken("dev-tr", "ios", tokTr, "production", nil, nil)
	_ = store.UpdateLanguage("dev-tr", "tr-TR")
	_ = store.UpsertAlertToken("dev-en", "ios", tokEn, "production", nil, nil)
	_ = store.UpdateLanguage("dev-en", "en-US")
	_ = store.UpsertAlertToken("dev-legacy", "ios", tokLegacy, "production", nil, nil)

	apns := NewAPNsRelayClient(relay.URL, store)
	notif := NewNotifier(config.NotificationConfig{Enabled: false})
	notif.AttachAPNsClient(apns, true)

	if err := notif.NotifyAction("cid-lang-1", "Deploy", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 1,
		Target:    "npm run build",
	}); err != nil {
		t.Fatalf("NotifyAction failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(byToken) != 5 {
		t.Fatalf("expected 5 device alerts, got %d", len(byToken))
	}
	if !strings.Contains(byToken[tokJa].Title, "コマンド実行の確認") || !strings.Contains(byToken[tokJa].Body, "Agent がコマンド実行を要求") {
		t.Errorf("expected Japanese APNs alert for ja device, got title=%q body=%q", byToken[tokJa].Title, byToken[tokJa].Body)
	}
	if !strings.Contains(byToken[tokZhHant].Title, "確認執行終端機指令") || !strings.Contains(byToken[tokZhHant].Body, "Agent 申請執行指令") {
		t.Errorf("expected Traditional Chinese APNs alert for zh-Hant device, got title=%q body=%q", byToken[tokZhHant].Title, byToken[tokZhHant].Body)
	}
	if hasHanRune(byToken[tokTr].Title) || hasHanRune(byToken[tokTr].Body) || !strings.Contains(byToken[tokTr].Title, "Terminal Komutunu Onayla") || !strings.Contains(byToken[tokTr].Body, "Agent komut çalıştırmak istiyor") {
		t.Errorf("expected Turkish APNs alert for tr device, got title=%q body=%q", byToken[tokTr].Title, byToken[tokTr].Body)
	}
	if hasHanRune(byToken[tokEn].Title) || hasHanRune(byToken[tokEn].Body) || !strings.Contains(byToken[tokEn].Title, "Confirm Terminal Command") {
		t.Errorf("expected English APNs alert with zero Han chars for en device, got title=%q body=%q", byToken[tokEn].Title, byToken[tokEn].Body)
	}
	if !strings.Contains(byToken[tokLegacy].Title, "确认执行终端命令") {
		t.Errorf("expected legacy unset-lang device to fall back to host zh, got title=%q", byToken[tokLegacy].Title)
	}
}

func TestFCMDeviceLanguageRouting(t *testing.T) {
	prevLang := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	defer i18n.SetLang(prevLang)

	var (
		mu       sync.Mutex
		received []FCMPayload
	)
	fcmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p FCMPayload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		received = append(received, p)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":1}`))
	}))
	defer fcmSrv.Close()

	notif := NewNotifier(config.NotificationConfig{
		Enabled:     true,
		FCMEnabled:  true,
		FCMEndpoint: fcmSrv.URL,
	})
	notif.UpdateFCMDeviceTokenWithLang("fcm-token-ja", "ja_JP")

	if err := notif.NotifyCompleted("cid-fcm-1", "Build App", 4); err != nil {
		t.Fatalf("NotifyCompleted failed: %v", err)
	}

	// Switch language to Turkish ("tr_TR") — must localize to Turkish
	notif.UpdateFCMDeviceLang("tr_TR")
	if err := notif.NotifyCompleted("cid-fcm-tr", "Build App", 4); err != nil {
		t.Fatalf("NotifyCompleted(tr) failed: %v", err)
	}

	// Switch language to unsupported locale ("nl-NL") — must normalize to English, never Chinese
	notif.UpdateFCMDeviceLang("nl-NL")
	if err := notif.NotifyQuotaAlertLocalized("warn", "k-en", "中文标题", "中文内容", func(lang string) (string, string) {
		return i18n.T3For(lang, "中文标题", "Quota Low", "クォータ低下"), i18n.T3For(lang, "中文内容", "20% left", "残り20%")
	}); err != nil {
		t.Fatalf("NotifyQuotaAlertLocalized failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 3 {
		t.Fatalf("expected 3 FCM requests, got %d", len(received))
	}
	if received[0].Notification == nil || !strings.Contains(received[0].Notification.Title, "タスク完了") || !strings.Contains(received[0].Data["body"], "完了しました") {
		t.Errorf("expected Japanese FCM completion push, got notif=%+v data=%+v", received[0].Notification, received[0].Data)
	}
	if received[1].Notification == nil || !strings.Contains(received[1].Notification.Title, "Görevi Tamamlandı") || !strings.Contains(received[1].Data["body"], "tamamlandı") {
		t.Errorf("expected Turkish FCM completion push, got notif=%+v data=%+v", received[1].Notification, received[1].Data)
	}
	if received[2].Notification == nil || received[2].Notification.Title != "Quota Low" || received[2].Data["body"] != "20% left" {
		t.Errorf("expected English FCM quota push, got notif=%+v data=%+v", received[2].Notification, received[2].Data)
	}
}

func TestLiveActivityBuildContentStateAndEndLocalization(t *testing.T) {
	now := time.Date(2026, 11, 25, 1, 0, 0, 0, time.UTC)

	cases := []struct {
		name       string
		details    *proxy.TrajectoryDetails
		wantEn     string
		wantJa     string
		wantZh     string
		wantZhHant string
		wantTr     string
	}{
		{
			name: "pending_approval_no_target",
			details: &proxy.TrajectoryDetails{
				CascadeID:          "c1",
				Title:              "Session",
				Status:             "CASCADE_RUN_STATUS_RUNNING",
				PendingInteraction: &proxy.PendingInteraction{Type: "permission", StepIndex: 1},
			},
			wantEn:     "Waiting for approval",
			wantJa:     "承認待ちです",
			wantZh:     "等待用户审批操作",
			wantZhHant: "等待使用者審批操作",
			wantTr:     "Onay bekleniyor",
		},
		{
			name: "pending_approval_with_target",
			details: &proxy.TrajectoryDetails{
				CascadeID:          "c2",
				Title:              "Session",
				Status:             "CASCADE_RUN_STATUS_RUNNING",
				PendingInteraction: &proxy.PendingInteraction{Type: "run_command", Target: "go test", StepIndex: 2},
			},
			wantEn:     "Approval: go test",
			wantJa:     "承認待ち: go test",
			wantZh:     "待审批: go test",
			wantZhHant: "待審批: go test",
			wantTr:     "Onay: go test",
		},
		{
			name: "can_proceed",
			details: &proxy.TrajectoryDetails{
				CascadeID:  "c3",
				Title:      "Session",
				Status:     "CASCADE_RUN_STATUS_RUNNING",
				CanProceed: true,
				TotalSteps: 3,
			},
			wantEn:     "Plan ready — tap Proceed",
			wantJa:     "計画を確認して Proceed",
			wantZh:     "方案待确认，可点击 Proceed",
			wantZhHant: "方案待確認，可點擊 Proceed",
			wantTr:     "Plan hazır — Proceed'e dokunun",
		},
		{
			name: "running_step_n",
			details: &proxy.TrajectoryDetails{
				CascadeID:  "c4",
				Title:      "Session",
				Status:     "CASCADE_RUN_STATUS_RUNNING",
				TotalSteps: 7,
			},
			wantEn:     "Running step 7...",
			wantJa:     "ステップ 7 を実行中...",
			wantZh:     "正在执行第 7 步...",
			wantZhHant: "正在執行第 7 步...",
			wantTr:     "Adım 7 çalışıyor...",
		},
		{
			name: "working_fallback",
			details: &proxy.TrajectoryDetails{
				CascadeID: "c5",
				Title:     "Session",
				Status:    "CASCADE_RUN_STATUS_RUNNING",
			},
			wantEn:     "Agent is working...",
			wantJa:     "Agent が実行中...",
			wantZh:     "Agent 正在执行...",
			wantZhHant: "Agent 正在執行...",
			wantTr:     "Agent çalışıyor...",
		},
		{
			name: "unnamed_background_task",
			details: &proxy.TrajectoryDetails{
				CascadeID:    "c6",
				Title:        "Session",
				Status:       "CASCADE_RUN_STATUS_RUNNING",
				RunningTasks: []proxy.RunningTaskItem{{ID: "t1"}},
			},
			wantEn:     "Background Task",
			wantJa:     "バックグラウンドタスク",
			wantZh:     "后台任务",
			wantZhHant: "背景任務",
			wantTr:     "Arka Plan Görevi",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			enState := BuildContentStateForLang(tc.details, now, i18n.LangEn)
			if enState.LatestAction != tc.wantEn || hasHanRune(enState.LatestAction) {
				t.Errorf("EN LatestAction = %q, want %q", enState.LatestAction, tc.wantEn)
			}
			jaState := BuildContentStateForLang(tc.details, now, i18n.LangJa)
			if jaState.LatestAction != tc.wantJa {
				t.Errorf("JA LatestAction = %q, want %q", jaState.LatestAction, tc.wantJa)
			}
			zhState := BuildContentStateForLang(tc.details, now, i18n.LangZh)
			if zhState.LatestAction != tc.wantZh {
				t.Errorf("ZH LatestAction = %q, want %q", zhState.LatestAction, tc.wantZh)
			}
			zhHantState := BuildContentStateForLang(tc.details, now, i18n.LangZhHant)
			if zhHantState.LatestAction != tc.wantZhHant {
				t.Errorf("ZH-HANT LatestAction = %q, want %q", zhHantState.LatestAction, tc.wantZhHant)
			}
			trState := BuildContentStateForLang(tc.details, now, i18n.LangTr)
			if trState.LatestAction != tc.wantTr || hasHanRune(trState.LatestAction) {
				t.Errorf("TR LatestAction = %q, want %q", trState.LatestAction, tc.wantTr)
			}
		})
	}

	// Verify LiveActivityDispatcher sends per-device localized start and end payloads
	prevLang := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	defer i18n.SetLang(prevLang)

	var (
		mu   sync.Mutex
		reqs []APNsLiveActivityRequest
	)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		reqs = append(reqs, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relay.Close()

	store, _ := NewPushDeviceStore("")
	tokJa := sampleHexToken("7711")
	tokZhHant := sampleHexToken("7722")
	tokTr := sampleHexToken("7733")
	tokEn := sampleHexToken("8822")
	_ = store.UpsertLiveActivityToken("dev-ja", "ios", "cid-la", tokJa, "production")
	_ = store.UpdateLanguage("dev-ja", "ja")
	_ = store.UpsertLiveActivityToken("dev-zh-hant", "ios", "cid-la", tokZhHant, "production")
	_ = store.UpdateLanguage("dev-zh-hant", "zh-TW")
	_ = store.UpsertLiveActivityToken("dev-tr", "ios", "cid-la", tokTr, "production")
	_ = store.UpdateLanguage("dev-tr", "tr-TR")
	_ = store.UpsertLiveActivityToken("dev-en", "ios", "cid-la", tokEn, "production")
	_ = store.UpdateLanguage("dev-en", "en")

	apns := NewAPNsRelayClient(relay.URL, store)
	disp := NewLiveActivityDispatcher(apns, true)
	disp.nowFunc = func() time.Time { return now }

	disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
		CascadeID:  "cid-la",
		Title:      "Refactor",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 4,
	})
	disp.EndSession(context.Background(), "cid-la", "Refactor", "COMPLETED", 4)
	disp.DismissRetainedSession(context.Background(), "cid-la", now)

	mu.Lock()
	defer mu.Unlock()
	var sawJaRun, sawZhHantRun, sawTrRun, sawEnRun bool
	var sawJaRetained, sawZhHantRetained, sawTrRetained, sawEnRetained bool
	var sawJaEnd, sawZhHantEnd, sawTrEnd, sawEnEnd bool
	for _, r := range reqs {
		switch {
		case r.Event == "update" && r.ContentState.Status == "RUNNING" && r.PushToken == tokJa:
			sawJaRun = r.ContentState.LatestAction == "ステップ 4 を実行中..."
		case r.Event == "update" && r.ContentState.Status == "RUNNING" && r.PushToken == tokZhHant:
			sawZhHantRun = r.ContentState.LatestAction == "正在執行第 4 步..."
		case r.Event == "update" && r.ContentState.Status == "RUNNING" && r.PushToken == tokTr:
			sawTrRun = r.ContentState.LatestAction == "Adım 4 çalışıyor..." && !hasHanRune(r.ContentState.LatestAction)
		case r.Event == "update" && r.ContentState.Status == "RUNNING" && r.PushToken == tokEn:
			sawEnRun = r.ContentState.LatestAction == "Running step 4..." && !hasHanRune(r.ContentState.LatestAction)
		case r.Event == "update" && r.ContentState.Status == "COMPLETED" && r.PushToken == tokJa:
			sawJaRetained = r.ContentState.LatestAction == "タスク完了"
		case r.Event == "update" && r.ContentState.Status == "COMPLETED" && r.PushToken == tokZhHant:
			sawZhHantRetained = r.ContentState.LatestAction == "任務已完成"
		case r.Event == "update" && r.ContentState.Status == "COMPLETED" && r.PushToken == tokTr:
			sawTrRetained = r.ContentState.LatestAction == "Görev tamamlandı" && !hasHanRune(r.ContentState.LatestAction)
		case r.Event == "update" && r.ContentState.Status == "COMPLETED" && r.PushToken == tokEn:
			sawEnRetained = r.ContentState.LatestAction == "Task completed" && !hasHanRune(r.ContentState.LatestAction)
		case r.Event == "end" && r.PushToken == tokJa:
			sawJaEnd = r.ContentState.LatestAction == "タスク完了"
		case r.Event == "end" && r.PushToken == tokZhHant:
			sawZhHantEnd = r.ContentState.LatestAction == "任務已完成"
		case r.Event == "end" && r.PushToken == tokTr:
			sawTrEnd = r.ContentState.LatestAction == "Görev tamamlandı" && !hasHanRune(r.ContentState.LatestAction)
		case r.Event == "end" && r.PushToken == tokEn:
			sawEnEnd = r.ContentState.LatestAction == "Task completed" && !hasHanRune(r.ContentState.LatestAction)
		}
	}
	if !sawJaRun || !sawZhHantRun || !sawTrRun || !sawEnRun ||
		!sawJaRetained || !sawZhHantRetained || !sawTrRetained || !sawEnRetained ||
		!sawJaEnd || !sawZhHantEnd || !sawTrEnd || !sawEnEnd {
		t.Fatalf("expected localized Live Activity running/retained/end pushes, got run=(%v,%v,%v,%v) retained=(%v,%v,%v,%v) end=(%v,%v,%v,%v) reqs=%+v",
			sawJaRun, sawZhHantRun, sawTrRun, sawEnRun,
			sawJaRetained, sawZhHantRetained, sawTrRetained, sawEnRetained,
			sawJaEnd, sawZhHantEnd, sawTrEnd, sawEnEnd, reqs)
	}
}

func TestNotifyCockpitStatus_FourLanguages(t *testing.T) {
	prevLang := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	defer i18n.SetLang(prevLang)

	var (
		mu      sync.Mutex
		byToken = make(map[string]APNsRelayAlertRequest)
	)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsRelayAlertRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		byToken[req.DeviceToken] = req
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relay.Close()

	store, _ := NewPushDeviceStore("")
	tokZh := sampleHexToken("aa01")
	tokZhHant := sampleHexToken("aa02")
	tokEn := sampleHexToken("aa03")
	tokJa := sampleHexToken("aa04")
	tokTr := sampleHexToken("aa05")
	_ = store.UpsertAlertToken("d-zh", "ios", tokZh, "production", nil, nil)
	_ = store.UpdateLanguage("d-zh", "zh-CN")
	_ = store.UpsertAlertToken("d-zh-hant", "ios", tokZhHant, "production", nil, nil)
	_ = store.UpdateLanguage("d-zh-hant", "zh-HK")
	_ = store.UpsertAlertToken("d-en", "ios", tokEn, "production", nil, nil)
	_ = store.UpdateLanguage("d-en", "nl-NL")
	_ = store.UpsertAlertToken("d-ja", "ios", tokJa, "production", nil, nil)
	_ = store.UpdateLanguage("d-ja", "ja-JP")
	_ = store.UpsertAlertToken("d-tr", "ios", tokTr, "production", nil, nil)
	_ = store.UpdateLanguage("d-tr", "tr-TR")

	apns := NewAPNsRelayClient(relay.URL, store)
	notif := NewNotifier(config.NotificationConfig{Enabled: false})
	notif.AttachAPNsClient(apns, true)

	if err := notif.NotifyCockpitStatus(18082, true); err != nil {
		t.Fatalf("NotifyCockpitStatus failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(byToken[tokZh].Title, "座舱助手响应超时") || !strings.Contains(byToken[tokZh].Body, "18082") {
		t.Errorf("zh cockpit timeout mismatch: %+v", byToken[tokZh])
	}
	if !strings.Contains(byToken[tokZhHant].Title, "座艙助手回應逾時") || !strings.Contains(byToken[tokZhHant].Body, "帳號額度自動重新整理已暫停") {
		t.Errorf("zh-Hant cockpit timeout mismatch: %+v", byToken[tokZhHant])
	}
	if hasHanRune(byToken[tokEn].Title) || hasHanRune(byToken[tokEn].Body) || !strings.Contains(byToken[tokEn].Title, "Timed Out") {
		t.Errorf("en cockpit timeout leaked Han or wrong title: %+v", byToken[tokEn])
	}
	if !strings.Contains(byToken[tokJa].Title, "タイムアウト") || !strings.Contains(byToken[tokJa].Body, "18082") {
		t.Errorf("ja cockpit timeout mismatch: %+v", byToken[tokJa])
	}
	if hasHanRune(byToken[tokTr].Title) || hasHanRune(byToken[tokTr].Body) || !strings.Contains(byToken[tokTr].Title, "Zaman Aşımı") || !strings.Contains(byToken[tokTr].Body, "18082") {
		t.Errorf("tr cockpit timeout mismatch: %+v", byToken[tokTr])
	}
}

func TestRuEsDeNotificationsAndLiveActivity(t *testing.T) {
	now := time.Date(2026, 11, 25, 1, 0, 0, 0, time.UTC)
	details := &proxy.TrajectoryDetails{
		CascadeID:          "c-ru-es-de",
		Title:              "Session",
		Status:             "CASCADE_RUN_STATUS_RUNNING",
		PendingInteraction: &proxy.PendingInteraction{Type: "run_command", Target: "go test", StepIndex: 2},
	}
	for _, tc := range []struct {
		lang       string
		wantAction string
		wantEnd    string
		wantTitle  string
	}{
		{i18n.LangRu, "Подтверждение: go test", "Задача выполнена", "Подтвердите команду в терминале"},
		{i18n.LangEs, "Aprobación: go test", "Tarea completada", "Confirmar comando de terminal"},
		{i18n.LangDe, "Freigabe: go test", "Aufgabe abgeschlossen", "Terminalbefehl bestätigen"},
		{i18n.LangFr, "Approbation : go test", "Tâche terminée", "Confirmer la commande terminal"},
		{i18n.LangId, "Persetujuan: go test", "Tugas selesai", "Konfirmasi Perintah Terminal"},
		{"in-ID", "Persetujuan: go test", "Tugas selesai", "Konfirmasi Perintah Terminal"},
		{i18n.LangTh, "รอการอนุมัติ: go test", "งานเสร็จสิ้น", "ยืนยันคำสั่งเทอร์มินัล"},
		{i18n.LangIt, "Approvazione: go test", "Attività completata", "Conferma comando terminale"},
		{i18n.LangPl, "Zatwierdzenie: go test", "Zadanie ukończone", "Potwierdź polecenie terminala"},
		{i18n.LangAr, "الموافقة: go test", "اكتملت المهمة", "تأكيد أمر الطرفية"},
		{i18n.LangUk, "Підтвердження: go test", "Завдання виконано", "Підтвердьте команду термінала"},
		{i18n.LangHe, "אישור: go test", "המשימה הושלמה", "אישור פקודת מסוף"},
		{"iw-IL", "אישור: go test", "המשימה הושלמה", "אישור פקודת מסוף"},
		{i18n.LangMs, "Kelulusan: go test", "Tugas selesai", "Sahkan Perintah Terminal"},
	} {
		st := BuildContentStateForLang(details, now, tc.lang)
		if st.LatestAction != tc.wantAction || hasHanRune(st.LatestAction) {
			t.Errorf("%s LiveActivity LatestAction = %q, want %q", tc.lang, st.LatestAction, tc.wantAction)
		}
		if gotEnd := liveActivityEndSummary(tc.lang, "COMPLETED", false); gotEnd != tc.wantEnd {
			t.Errorf("%s liveActivityEndSummary = %q, want %q", tc.lang, gotEnd, tc.wantEnd)
		}
		if gotTitle := msgTitleRunCommandFor(tc.lang); !strings.Contains(gotTitle, tc.wantTitle) {
			t.Errorf("%s msgTitleRunCommandFor = %q, want substring %q", tc.lang, gotTitle, tc.wantTitle)
		}
	}

	// Verify Polish 3-form plurals (1 / 2-4 / 0,5+) across step and cache-miss counters.
	for _, pc := range []struct {
		n        int
		wantStep string
		wantMiss string
	}{
		{1, "(1 krok)", "1 kolejny brak trafienia w cache"},
		{2, "(2 kroki)", "2 kolejne braki trafienia w cache"},
		{4, "(4 kroki)", "4 kolejne braki trafienia w cache"},
		{5, "(5 kroków)", "5 kolejnych braków trafienia w cache"},
		{12, "(12 kroków)", "12 kolejnych braków trafienia w cache"},
		{22, "(22 kroki)", "22 kolejne braki trafienia w cache"},
	} {
		if got := msgBodyCompletedFor("pl-PL", "Build", pc.n); !strings.Contains(got, pc.wantStep) {
			t.Errorf("pl msgBodyCompletedFor(%d) = %q, want %q", pc.n, got, pc.wantStep)
		}
		if got := msgRedactedCompletedBodyFor("pl-PL", pc.n); !strings.Contains(got, pc.wantStep) {
			t.Errorf("pl msgRedactedCompletedBodyFor(%d) = %q, want %q", pc.n, got, pc.wantStep)
		}
		if got := msgBodyCacheMissAlertFor("pl-PL", pc.n, "12K"); !strings.Contains(got, pc.wantMiss) {
			t.Errorf("pl msgBodyCacheMissAlertFor(%d) = %q, want %q", pc.n, got, pc.wantMiss)
		}
	}

	// Verify Arabic 6-form plurals (0 / 1 / 2 / 3-10 / 11-99 / 100+) with Western digits.
	for _, ac := range []struct {
		n        int
		wantStep string
		wantMiss string
	}{
		{1, "(خطوة واحدة)", "إخفاق واحد متتالٍ لذاكرة التخزين المؤقت"},
		{2, "(خطوتان)", "إخفاقان متتاليان لذاكرة التخزين المؤقت"},
		{3, "(3 خطوات)", "3 إخفاقات متتالية لذاكرة التخزين المؤقت"},
		{10, "(10 خطوات)", "10 إخفاقات متتالية لذاكرة التخزين المؤقت"},
		{11, "(11 خطوة)", "11 إخفاقاً متتالياً لذاكرة التخزين المؤقت"},
		{100, "(100 خطوة)", "100 إخفاق متتالٍ لذاكرة التخزين المؤقت"},
	} {
		if got := msgBodyCompletedFor("ar-SA", "Build", ac.n); !strings.Contains(got, ac.wantStep) {
			t.Errorf("ar msgBodyCompletedFor(%d) = %q, want %q", ac.n, got, ac.wantStep)
		}
		if got := msgRedactedCompletedBodyFor("ar-SA", ac.n); !strings.Contains(got, ac.wantStep) {
			t.Errorf("ar msgRedactedCompletedBodyFor(%d) = %q, want %q", ac.n, got, ac.wantStep)
		}
		if got := msgBodyCacheMissAlertFor("ar-SA", ac.n, "12K"); !strings.Contains(got, ac.wantMiss) {
			t.Errorf("ar msgBodyCacheMissAlertFor(%d) = %q, want %q", ac.n, got, ac.wantMiss)
		}
	}

	// Verify Ukrainian 3-form plurals (1,21 / 2-4,22-24 / 0,5-20) across step and cache-miss counters.
	for _, uc := range []struct {
		n        int
		wantStep string
		wantMiss string
	}{
		{1, "(1 крок)", "1 промах кешу поспіль"},
		{2, "(2 кроки)", "2 промахи кешу поспіль"},
		{4, "(4 кроки)", "4 промахи кешу поспіль"},
		{5, "(5 кроків)", "5 промахів кешу поспіль"},
		{11, "(11 кроків)", "11 промахів кешу поспіль"},
		{21, "(21 крок)", "21 промах кешу поспіль"},
		{22, "(22 кроки)", "22 промахи кешу поспіль"},
	} {
		if got := msgBodyCompletedFor("uk-UA", "Build", uc.n); !strings.Contains(got, uc.wantStep) {
			t.Errorf("uk msgBodyCompletedFor(%d) = %q, want %q", uc.n, got, uc.wantStep)
		}
		if got := msgRedactedCompletedBodyFor("uk-UA", uc.n); !strings.Contains(got, uc.wantStep) {
			t.Errorf("uk msgRedactedCompletedBodyFor(%d) = %q, want %q", uc.n, got, uc.wantStep)
		}
		if got := msgBodyCacheMissAlertFor("uk-UA", uc.n, "12K"); !strings.Contains(got, uc.wantMiss) {
			t.Errorf("uk msgBodyCacheMissAlertFor(%d) = %q, want %q", uc.n, got, uc.wantMiss)
		}
	}

	// Verify Hebrew plurals (1 / 2 / 3+) and iw-IL alias with Western digits.
	for _, hc := range []struct {
		n        int
		wantStep string
		wantMiss string
	}{
		{1, "(שלב אחד)", "החטאת מטמון אחת ברצף"},
		{2, "(שני שלבים)", "שתי החטאות מטמון ברצף"},
		{3, "(3 שלבים)", "3 החטאות מטמון ברצף"},
		{12, "(12 שלבים)", "12 החטאות מטמון ברצף"},
	} {
		if got := msgBodyCompletedFor("he-IL", "Build", hc.n); !strings.Contains(got, hc.wantStep) {
			t.Errorf("he msgBodyCompletedFor(%d) = %q, want %q", hc.n, got, hc.wantStep)
		}
		if got := msgRedactedCompletedBodyFor("iw-IL", hc.n); !strings.Contains(got, hc.wantStep) {
			t.Errorf("iw msgRedactedCompletedBodyFor(%d) = %q, want %q", hc.n, got, hc.wantStep)
		}
		if got := msgBodyCacheMissAlertFor("he-IL", hc.n, "12K"); !strings.Contains(got, hc.wantMiss) {
			t.Errorf("he msgBodyCacheMissAlertFor(%d) = %q, want %q", hc.n, got, hc.wantMiss)
		}
	}

	// Verify Malay notifications.
	if got := msgBodyCompletedFor("ms-MY", "Build", 3); !strings.Contains(got, "(3 langkah)") {
		t.Errorf("ms msgBodyCompletedFor(3) = %q, want (3 langkah)", got)
	}
	if got := msgBodyCacheMissAlertFor("ms-MY", 3, "12K"); !strings.Contains(got, "3 kegagalan cache berturut-turut") {
		t.Errorf("ms msgBodyCacheMissAlertFor(3) = %q", got)
	}

	// Verify BuildContentStateForLang localizes synthetic Chinese PendingInteraction titles when Target is empty.
	approvalDetails := &proxy.TrajectoryDetails{
		CascadeID:          "c-approval-title",
		Title:              "Session",
		Status:             "CASCADE_RUN_STATUS_RUNNING",
		PendingInteraction: &proxy.PendingInteraction{Type: "mcp", Title: "MCP 工具调用确认：github/create_issue", StepIndex: 3},
	}
	if stEn := BuildContentStateForLang(approvalDetails, now, i18n.LangEn); hasHanRune(stEn.LatestAction) || !strings.Contains(stEn.LatestAction, "MCP tool call approval: github/create_issue") {
		t.Errorf("en LiveActivity MCP approval LatestAction = %q", stEn.LatestAction)
	}
}

func TestOnScheduledPromptError_PerDevice20LocaleRouting(t *testing.T) {
	prevLang := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	defer i18n.SetLang(prevLang)

	// 1. All 20 locales must have distinct non-English headings with zero CJK/guillemet leaks.
	cjkAllowed := map[string]bool{i18n.LangZh: true, i18n.LangZhHant: true, i18n.LangJa: true}
	enMissed := msgTitleScheduledMissedFor(i18n.LangEn)
	enFailed := msgTitleScheduledFailedFor(i18n.LangEn)
	for _, loc := range i18n.AllLocales() {
		mt := msgTitleScheduledMissedFor(loc)
		ft := msgTitleScheduledFailedFor(loc)
		if mt == "" || strings.HasPrefix(mt, "notifier.messages.") {
			t.Fatalf("loc=%s missed title unresolved: %q", loc, mt)
		}
		if ft == "" || strings.HasPrefix(ft, "notifier.messages.") {
			t.Fatalf("loc=%s failed title unresolved: %q", loc, ft)
		}
		if loc != i18n.LangEn && (mt == enMissed || ft == enFailed) {
			t.Fatalf("loc=%s fell back to English heading: missed=%q failed=%q", loc, mt, ft)
		}
		if !cjkAllowed[loc] && (hasHanRune(mt) || hasHanRune(ft)) {
			t.Fatalf("loc=%s leaked Han rune: missed=%q failed=%q", loc, mt, ft)
		}
		if loc == i18n.LangHe && (strings.Contains(mt, "«") || strings.Contains(ft, "«")) {
			t.Fatalf("he leaked French guillemet: missed=%q failed=%q", mt, ft)
		}
	}

	// 2. Multi-device APNs delivery must localize BOTH title and body per recipient device language.
	var (
		mu      sync.Mutex
		byToken = make(map[string]APNsRelayAlertRequest)
	)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsRelayAlertRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		byToken[req.DeviceToken] = req
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relay.Close()

	store, _ := NewPushDeviceStore("")
	devices := []struct {
		id   string
		tok  string
		lang string
	}{
		{"dev-de", sampleHexToken("aa01"), "de-DE"},
		{"dev-fr", sampleHexToken("aa02"), "fr-FR"},
		{"dev-ar", sampleHexToken("aa03"), "ar-SA"},
		{"dev-he", sampleHexToken("aa04"), "he-IL"},
		{"dev-ja", sampleHexToken("aa05"), "ja-JP"},
		{"dev-en", sampleHexToken("aa06"), "en-US"},
		{"dev-legacy", sampleHexToken("aa07"), ""},
	}
	for _, d := range devices {
		_ = store.UpsertAlertToken(d.id, "ios", d.tok, "production", nil, nil)
		if d.lang != "" {
			_ = store.UpdateLanguage(d.id, d.lang)
		}
	}

	apns := NewAPNsRelayClient(relay.URL, store)
	notif := NewNotifier(config.NotificationConfig{Enabled: false})
	notif.AttachAPNsClient(apns, true)

	deliverAtMs := time.Date(2026, 12, 27, 14, 1, 0, 0, time.Local).UnixMilli()

	// Case A: Missed scheduled prompt.
	notif.OnScheduledPromptError("cid-sched-missed", "Nightly Build", "sched-1", proxy.ScheduledStatusMissed, proxy.ScheduledErrCodeMissed, "", deliverAtMs)
	mu.Lock()
	missedReqs := make(map[string]APNsRelayAlertRequest, len(byToken))
	for k, v := range byToken {
		missedReqs[k] = v
	}
	byToken = make(map[string]APNsRelayAlertRequest)
	mu.Unlock()

	if len(missedReqs) != len(devices) {
		t.Fatalf("expected %d APNs missed deliveries, got %d", len(devices), len(missedReqs))
	}
	for _, tc := range []struct {
		tok       string
		wantTitle string
		wantBody  string
		forbidHan bool
	}{
		{devices[0].tok, "Geplanter Versand verpasst", "Nightly Build · Geplanter Versand verpasst (14:01)", true},
		{devices[1].tok, "Envoi programmé manqué", "Nightly Build · Envoi programmé manqué (14:01)", true},
		{devices[2].tok, "فات موعد الإرسال المجدول", "Nightly Build · فات موعد الإرسال المجدول (14:01)", true},
		{devices[3].tok, "שליחה מתוזמנת הוחמצה", "Nightly Build · שליחה מתוזמנת הוחמצה (14:01)", true},
		{devices[4].tok, "予約送信が未実行です", "Nightly Build · 予約送信が未実行（14:01 予定）", false},
		{devices[5].tok, "Scheduled Prompt Missed", "Nightly Build · Missed scheduled prompt (14:01)", true},
		{devices[6].tok, "定时发送已错过", "Nightly Build · 定时发送已错过（原定 14:01）", false},
	} {
		req := missedReqs[tc.tok]
		if req.Title != tc.wantTitle || req.Body != tc.wantBody {
			t.Errorf("missed tok=%s got (%q, %q), want (%q, %q)", tc.tok[:6], req.Title, req.Body, tc.wantTitle, tc.wantBody)
		}
		if tc.forbidHan && (hasHanRune(req.Title) || hasHanRune(req.Body)) {
			t.Errorf("missed tok=%s leaked Han rune: (%q, %q)", tc.tok[:6], req.Title, req.Body)
		}
	}

	// Case B: Failed scheduled prompt (5h quota limit).
	notif.OnScheduledPromptError("cid-sched-failed", "Nightly Build", "sched-2", proxy.ScheduledStatusFailed, proxy.ErrCodeUpstreamFiveHourLimit, "quota exceeded", deliverAtMs)
	mu.Lock()
	failedReqs := make(map[string]APNsRelayAlertRequest, len(byToken))
	for k, v := range byToken {
		failedReqs[k] = v
	}
	byToken = make(map[string]APNsRelayAlertRequest)
	mu.Unlock()

	if req := failedReqs[devices[0].tok]; req.Title != "Geplanter Versand fehlgeschlagen" ||
		req.Body != "Nightly Build · Geplanter Versand fehlgeschlagen: 5h-Kontingent weiterhin begrenzt" {
		t.Errorf("de failed got (%q, %q)", req.Title, req.Body)
	}
	if req := failedReqs[devices[6].tok]; req.Title != "定时发送失败" ||
		req.Body != "Nightly Build · 定时发送失败：5h 额度仍未恢复" {
		t.Errorf("legacy zh failed got (%q, %q)", req.Title, req.Body)
	}

	// Case C: Custom non-structured error detail preserves detail cleanly without double-prefixing.
	notif.OnScheduledPromptError("cid-sched-custom", "Nightly Build", "sched-3", proxy.ScheduledStatusFailed, proxy.ErrCodeInvalidAttachments, "missing file.png", deliverAtMs)
	mu.Lock()
	customReqs := make(map[string]APNsRelayAlertRequest, len(byToken))
	for k, v := range byToken {
		customReqs[k] = v
	}
	byToken = make(map[string]APNsRelayAlertRequest)
	mu.Unlock()

	if req := customReqs[devices[0].tok]; req.Body != "Nightly Build · Geplanter Versand fehlgeschlagen: missing file.png" {
		t.Errorf("de custom failed body = %q", req.Body)
	}

	// Case D: Redacted mode must hide session title and error details while still localizing per device.
	redactNotif := NewNotifier(config.NotificationConfig{Enabled: false, PushRedact: true})
	redactNotif.AttachAPNsClient(apns, true)
	redactNotif.OnScheduledPromptError("cid-sched-redact", "Top Secret Repo", "sched-4", proxy.ScheduledStatusFailed, proxy.ErrCodeInvalidAttachments, "secret.env missing", deliverAtMs)
	mu.Lock()
	redactReqs := make(map[string]APNsRelayAlertRequest, len(byToken))
	for k, v := range byToken {
		redactReqs[k] = v
	}
	mu.Unlock()

	if req := redactReqs[devices[0].tok]; strings.Contains(req.Body, "Top Secret Repo") || strings.Contains(req.Body, "secret.env") || req.Title != msgTitleFailedFor(i18n.LangDe) {
		t.Errorf("de redacted scheduled error leaked or wrong title: (%q, %q)", req.Title, req.Body)
	}
}
