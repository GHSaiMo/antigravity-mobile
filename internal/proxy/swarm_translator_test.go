package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestSwarmToolActivityFastTranslation(t *testing.T) {
	cases := []struct {
		raw      string
		lang     string
		working  bool
		wantText string
		wantOK   bool
	}{
		{"Read fcm.go", "zh-Hans", true, "读取 fcm.go", true},
		{"Edit NotificationActionReceiver.kt", "zh-Hans", true, "编辑 NotificationActionReceiver.kt", true},
		{"Write SwarmSheet.swift", "zh-Hant", true, "寫入 SwarmSheet.swift", true},
		{"Search swarmTranslateEnabled", "ja", true, "検索: swarmTranslateEnabled", true},
		{"Reading the board", "zh-Hans", true, "查看协作板", true},
		{"Posting to the board", "tr", true, "Panoya yazılıyor", true},
		{"Replying…", "zh-Hans", true, "正在回复…", true},
		{"Waiting for posts", "zh-Hans", true, "等待新消息", true},
		{"Waiting for posts", "ja", true, "Waiting for posts", true},
		{"Waiting for posts", "ja", false, "投稿を待機中", true},
		{"Read fcm.go", "vi", true, "Đọc fcm.go", true},
		{"Edit fcm.go", "ko", true, "편집 중: fcm.go", true},
		{"Read fcm.go", "pt-BR", true, "Lendo fcm.go", true},
		{"Posting to the board", "vi", true, "Đang đăng lên bảng cộng tác", true},
		{"Reading the board", "ko", true, "협업 보드 읽는 중", true},
		{"Replying…", "pt-BR", true, "Respondendo…", true},
		{"Read fcm.go", "ru", true, "Чтение fcm.go", true},
		{"Edit fcm.go", "es", true, "Editando fcm.go", true},
		{"Search swarmTranslateEnabled", "de", true, "Suchen: swarmTranslateEnabled", true},
		{"Posting to the board", "ru", true, "Публикация на доске", true},
		{"Reading the board", "es", true, "Leyendo el tablero", true},
		{"Replying…", "de", true, "Antwortet…", true},
		{"Waiting for posts", "ru", false, "Ожидание новых сообщений", true},
		{"Waiting for posts", "es", false, "Esperando nuevos mensajes", true},
		{"Waiting for posts", "de", false, "Warten auf neue Beiträge", true},
		{"Read fcm.go", "fr", true, "Lecture : fcm.go", true},
		{"Edit fcm.go", "id", true, "Mengedit fcm.go", true},
		{"Edit fcm.go", "in-ID", true, "Mengedit fcm.go", true},
		{"Search swarmTranslateEnabled", "th", true, "กำลังค้นหา swarmTranslateEnabled", true},
		{"Posting to the board", "fr", true, "Publication sur le tableau", true},
		{"Reading the board", "id", true, "Membaca papan", true},
		{"Replying…", "th", true, "กำลังตอบกลับ…", true},
		{"Waiting for posts", "fr", false, "En attente de nouveaux messages", true},
		{"Waiting for posts", "id", false, "Menunggu pesan baru", true},
		{"Waiting for posts", "th", false, "รอข้อความใหม่", true},
		{"Read fcm.go", "it-IT", true, "Lettura: fcm.go", true},
		{"Edit fcm.go", "pl-PL", true, "Edycja: fcm.go", true},
		{"Posting to the board", "it", true, "Pubblicazione in bacheca", true},
		{"Reading the board", "pl", true, "Czytanie tablicy", true},
		{"Waiting for posts", "it", false, "In attesa di nuovi messaggi", true},
		{"Waiting for posts", "pl", false, "Oczekiwanie na nowe wpisy", true},
		{"Edit fcm.go", "ar-SA", true, "تعديل fcm.go", true},
		{"Reading the board", "ar", true, "جارٍ قراءة اللوحة", true},
		{"Waiting for posts", "ar", false, "بانتظار رسائل جديدة", true},
		{"Edit fcm.go", "uk-UA", true, "Редагування fcm.go", true},
		{"Reading the board", "uk", true, "Читання дошки", true},
		{"Waiting for posts", "uk", false, "Очікування нових повідомлень", true},
		{"Edit fcm.go", "he-IL", true, "עריכת fcm.go", true},
		{"Edit fcm.go", "iw-IL", true, "עריכת fcm.go", true},
		{"Reading the board", "he", true, "קורא את הלוח", true},
		{"Waiting for posts", "he", false, "ממתין להודעות חדשות", true},
		{"Edit fcm.go", "ms-MY", true, "Menyunting fcm.go", true},
		{"Reading the board", "ms", true, "Membaca papan", true},
		{"Waiting for posts", "ms", false, "Menunggu hantaran baharu", true},
		{"Read fcm.go", "nl-NL", true, "", false},
		{"Running unit tests", "zh-Hans", true, "", false},
	}
	for _, tc := range cases {
		got, ok := translateSwarmToolActivityFast(tc.raw, tc.lang, tc.working)
		if ok != tc.wantOK || got != tc.wantText {
			t.Errorf("translateSwarmToolActivityFast(%q, %q, %v) = (%q, %v), want (%q, %v)",
				tc.raw, tc.lang, tc.working, got, ok, tc.wantText, tc.wantOK)
		}
	}
}

func TestSwarmTextNeedsTranslation(t *testing.T) {
	cases := []struct {
		text string
		lang string
		want bool
	}{
		{"Android iOS Parity & Settings UX", "zh-Hans", true},
		{"Fix Settings gestures, add sounds & Workbench Mode, verify on emulator.", "zh-Hans", true},
		{"Implementation", "zh-Hans", true},
		{"已对齐 Android 与 iOS 设置页 @android-settings-sounds", "zh-Hans", false},
		{"读取 fcm.go", "zh-Hans", false},
		{"@coordinator", "zh-Hans", false},
		{"NotificationActionReceiver.kt", "zh-Hans", false},
		{"git status --short", "zh-Hans", false},
		{"swarm add monitor", "zh-Hans", false},
		{"swarm add audit-tunnel", "zh-Hans", false},
		{"swarm add bugs-cockpit", "zh-Hans", false},
		{"swarm add perf-scan", "zh-Hans", false},
		{"swarm models", "zh-Hans", false},
		{"swarm status", "zh-Hans", false},
		{"swarm kill worker-1", "zh-Hans", false},
		{"verifier-core", "zh-Hans", false},
		{"http-sec-fixer", "zh-Hans", false},
		{"worker", "zh-Hans", false},
		{"integrator", "zh-Hans", false},
		{"web", "zh-Hans", false},
		{"Swarm status overview", "zh-Hans", true},
		{"Working", "zh-Hans", true},
		{"Android iOS Parity & Settings UX", "en-US", false},
		{"QA", "zh-Hans", false},
		{"ตรวจสอบสิทธิ์ของเกตเวย์และสถานะการเชื่อมต่อ", "th", false},
		{"Fix gateway permissions and relay status", "th", true},
		{"ตรวจสอบสิทธิ์ของเกตเวย์", "fr", true},
		{"ตรวจสอบสิทธิ์ของเกตเวย์", "id", true},
		{"ตรวจสอบสิทธิ์ของเกตเวย์", "it", true},
		{"ตรวจสอบสิทธิ์ของเกตเวย์", "pl", true},
		{"ตรวจสอบสิทธิ์ของเกตเวย์", "ar", true},
		{"تحقق من أذونات البوابة", "ar", false},
		{"ตรวจสอบสิทธิ์ของเกตเวย์", "uk", true},
		{"Перевірка дозволів шлюзу", "uk", false},
		{"ตรวจสอบสิทธิ์ของเกตเวย์", "he", true},
		{"בדיקת הרשאות השער", "he", false},
		{"בדיקת הרשאות השער", "iw-IL", false},
		{"ตรวจสอบสิทธิ์ของเกตเวย์", "ms", true},
		{"تحقق من أذونات البوابة", "ms", true},
		{"ตรวจสอบสิทธิ์ของเกตเวย์", "en-US", false},
	}
	for _, tc := range cases {
		if got := swarmTextNeedsTranslation(tc.text, tc.lang); got != tc.want {
			t.Errorf("swarmTextNeedsTranslation(%q, %q) = %v, want %v", tc.text, tc.lang, got, tc.want)
		}
	}
}

func TestSwarmSnapshotTranslation_EndToEndAndETag(t *testing.T) {
	tmpHome := t.TempDir()
	tmpData := t.TempDir()
	testutil.SetHome(t, tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpData)
	t.Setenv("MGY_AI_SWARM_TRANSLATE", "")

	coordID := "11111111-1111-1111-1111-111111111111"
	workerID := "22222222-2222-2222-2222-222222222222"
	brainBase := filepath.Join(tmpHome, ".gemini", "antigravity", "brain")
	swarmDir := filepath.Join(brainBase, coordID, ".system_generated", "swarm")
	workerLogDir := filepath.Join(brainBase, workerID, ".system_generated", "logs")
	if err := os.MkdirAll(swarmDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workerLogDir, 0755); err != nil {
		t.Fatal(err)
	}

	membersJSON := `{
		"title": "Android iOS Parity & Settings UX",
		"members": {
			"coordinator": {"conversation_id": "` + coordID + `", "role": "coordinator", "model": "gemini-4"},
			"android-settings": {"conversation_id": "` + workerID + `", "role": "worker", "model": "gemini-4"}
		}
	}`
	planJSON := `{
		"goal": {"title": "Align Android with iOS", "line": "Fix settings gestures and verify on emulator."},
		"tasks": {"android-settings": "Fix Settings UX and back stack"},
		"threads": [{"id": "t1", "title": "Settings UX & Sounds", "goal": "Fix accidental swipe-close", "tasks": ["android-settings"]}]
	}`
	viewJSON := `{
		"headline": "Align Android with iOS",
		"goal": {"title": "Align Android with iOS", "line": "Fix settings gestures and verify on emulator."},
		"running_summary": "Workers are updating settings and sounds.",
		"phase": {"label": "Implementation", "index": 1, "total": 2},
		"workstreams": [
			{"id": "w1", "title": "Fix Settings UX and back stack", "owners": ["android-settings"], "state": "active", "note": "Updating swipe dismissal"}
		],
		"threads": [
			{"id": "t1", "title": "Settings UX & Sounds", "goal": "Fix accidental swipe-close", "now": "Edit NotificationActionReceiver.kt", "state": "active", "workstreams": ["w1"]}
		],
		"attention": [
			{"id": "a1", "kind": "review", "severity": "med", "title": "Confirm audio asset", "why": "Need to verify sound volume"}
		],
		"now": {"android-settings": "Edit NotificationActionReceiver.kt"}
	}`
	boardLine := `{"seq":1,"agent":"coordinator","text":"@android-settings [done] Please verify settings.","time":"2026-12-04T01:00:00Z"}` + "\n"
	workerTranscript := `{"step_index":0,"type":"PLANNER_RESPONSE","status":"RUNNING","tool_calls":[{"name":"edit_file","args":{"Path":"/repo/NotificationActionReceiver.kt"}}]}` + "\n"

	for path, content := range map[string]string{
		filepath.Join(swarmDir, "members.json"):         membersJSON,
		filepath.Join(swarmDir, "plan.json"):            planJSON,
		filepath.Join(swarmDir, "view.json"):            viewJSON,
		filepath.Join(swarmDir, "board.jsonl"):          boardLine,
		filepath.Join(workerLogDir, "transcript.jsonl"): workerTranscript,
	} {
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)
	var modelCalls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		modelCalls.Add(1)
		// Parse input JSON array from prompt and return deterministic Chinese translations.
		idx := strings.Index(prompt, "[{")
		if idx < 0 {
			return `{}`, nil
		}
		var items []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(prompt[idx:]), &items); err != nil {
			return `{}`, err
		}
		out := make(map[string]string, len(items))
		for _, it := range items {
			out[it.ID] = "译文·" + it.Text
		}
		b, _ := json.Marshal(out)
		return string(b), nil
	}

	// 1. Default OFF: zero model calls, English preserved
	reqOff := httptest.NewRequest(http.MethodGet, "/gateway/swarm?cascadeId="+coordID+"&lang=zh-Hans", nil)
	recOff := httptest.NewRecorder()
	p.HandleGetSwarm(recOff, reqOff)
	if recOff.Code != http.StatusOK {
		t.Fatalf("GET swarm OFF status = %d: %s", recOff.Code, recOff.Body.String())
	}
	if modelCalls.Load() != 0 {
		t.Fatalf("expected 0 model calls when swarmTranslateEnabled=false, got %d", modelCalls.Load())
	}
	etagOff := recOff.Header().Get("ETag")
	if etagOff == "" {
		t.Fatalf("expected ETag header")
	}

	// 2. Enable SwarmTranslateEnabled + builtin engine via HandleAIAssistPrefs
	patchReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"swarmTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese","engineMode":"builtin"}`))
	patchRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("POST prefs status = %d: %s", patchRec.Code, patchRec.Body.String())
	}

	// 3. Passing the old OFF ETag must NOT 304 — it must return 200 with translated snapshot!
	reqOn := httptest.NewRequest(http.MethodGet, "/gateway/swarm?cascadeId="+coordID+"&lang=zh-Hans", nil)
	reqOn.Header.Set("If-None-Match", etagOff)
	recOn := httptest.NewRecorder()
	p.HandleGetSwarm(recOn, reqOn)
	if recOn.Code != http.StatusOK {
		t.Fatalf("expected 200 after enabling swarm translation, got %d", recOn.Code)
	}
	if modelCalls.Load() == 0 {
		t.Fatalf("expected LLM calls when swarmTranslateEnabled=true")
	}

	var snap SwarmSnapshot
	if err := json.Unmarshal(recOn.Body.Bytes(), &snap); err != nil {
		t.Fatalf("unmarshal translated snapshot: %v", err)
	}
	if !strings.HasPrefix(snap.Title, "译文·") {
		t.Fatalf("expected translated snap.Title, got %q", snap.Title)
	}
	if snap.View == nil || snap.View.Goal == nil || !strings.HasPrefix(snap.View.Goal.Title, "译文·") {
		t.Fatalf("expected translated View.Goal.Title, got %+v", snap.View)
	}
	if !strings.HasPrefix(snap.View.Workstreams[0].Title, "译文·") {
		t.Fatalf("expected translated workstream title, got %q", snap.View.Workstreams[0].Title)
	}
	if !strings.HasPrefix(snap.View.Threads[0].Title, "译文·") {
		t.Fatalf("expected translated thread title, got %q", snap.View.Threads[0].Title)
	}
	if snap.View.Threads[0].Now != "编辑 NotificationActionReceiver.kt" {
		t.Fatalf("expected fast-translated thread Now, got %q", snap.View.Threads[0].Now)
	}
	if snap.View.Now["android-settings"] != "编辑 NotificationActionReceiver.kt" {
		t.Fatalf("expected fast-translated view.now value with intact key, got %+v", snap.View.Now)
	}
	if !strings.HasPrefix(snap.Plan.Tasks["android-settings"], "译文·") {
		t.Fatalf("expected translated plan.tasks value with intact key, got %+v", snap.Plan.Tasks)
	}
	// Member names and board message text must remain untouched for SwarmHiveEngine compatibility.
	foundWorker := false
	for _, m := range snap.Members {
		if m.Name == "android-settings" {
			foundWorker = true
			if m.LastActivity != "编辑 NotificationActionReceiver.kt" {
				t.Fatalf("expected fast-translated member LastActivity, got %q", m.LastActivity)
			}
		}
	}
	if !foundWorker {
		t.Fatalf("expected member name android-settings preserved")
	}
	if len(snap.Messages) != 1 || snap.Messages[0].Text != "@android-settings [done] Please verify settings." {
		t.Fatalf("expected board message text untouched on gateway, got %+v", snap.Messages)
	}

	// 4. Subsequent poll with new ETag returns 304 Not Modified and 0 extra LLM calls!
	callsAfterFirst := modelCalls.Load()
	etagOn := recOn.Header().Get("ETag")
	req304 := httptest.NewRequest(http.MethodGet, "/gateway/swarm?cascadeId="+coordID+"&lang=zh-Hans", nil)
	req304.Header.Set("If-None-Match", etagOn)
	rec304 := httptest.NewRecorder()
	p.HandleGetSwarm(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on cached poll, got %d", rec304.Code)
	}
	if modelCalls.Load() != callsAfterFirst {
		t.Fatalf("expected 0 extra LLM calls on 304 poll")
	}

	// 5. Explicit English client suppresses translation even when SwarmTranslateEnabled=true.
	reqEn := httptest.NewRequest(http.MethodGet, "/gateway/swarm?cascadeId="+coordID+"&lang=en-US", nil)
	recEn := httptest.NewRecorder()
	p.HandleGetSwarm(recEn, reqEn)
	if recEn.Code != http.StatusOK {
		t.Fatalf("GET swarm EN status = %d", recEn.Code)
	}
	var snapEn SwarmSnapshot
	if err := json.Unmarshal(recEn.Body.Bytes(), &snapEn); err != nil {
		t.Fatal(err)
	}
	if snapEn.Title != "Android iOS Parity & Settings UX" {
		t.Fatalf("expected English client untranslated title, got %q", snapEn.Title)
	}

	// 6. ApplySwarmBriefTranslation uses the already-warmed cache with 0 extra LLM calls.
	brief := &SwarmBrief{
		Active:        true,
		CoordinatorID: coordID,
		Title:         "Android iOS Parity & Settings UX",
		Headline:      "Align Android with iOS",
		Phase:         "Implementation",
	}
	trBrief := p.ApplySwarmBriefTranslation(coordID, brief, "zh-Hans", false)
	if !strings.HasPrefix(trBrief.Title, "译文·") || !strings.HasPrefix(trBrief.Headline, "译文·") || !strings.HasPrefix(trBrief.Phase, "译文·") {
		t.Fatalf("expected translated SwarmBrief from cache, got %+v", trBrief)
	}
	if brief.Title != "Android iOS Parity & Settings UX" {
		t.Fatalf("expected original brief not mutated")
	}
}

func TestAIAssistTranslate_SwarmBoardGate(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	p := &Proxy{}
	t.Cleanup(p.Shutdown)
	calls := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls++
		return `[{"i":0,"t":"已完成设置手势修复并通过验证。"}]`, nil
	}

	payload := `{"targetLang":"zh-Hans","client":"ios","sourceModule":"ios.swarm_board","items":[{"id":"ln_0","kind":"swarm_board","text":"Completed Settings gesture fix and verified on emulator."}]}`

	// 1. Disabled even when stepDetailTranslateEnabled=true -> 0 calls!
	on := true
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{StepDetailTranslateEnabled: &on, EngineMode: &builtin})
	recOff := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recOff, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload)))
	if calls != 0 {
		t.Fatalf("expected 0 calls for swarm_board when swarmTranslateEnabled=false, got %d", calls)
	}

	// 2. Enable swarmTranslateEnabled -> translates and logs category="swarm"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{SwarmTranslateEnabled: &on})
	recOn := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recOn, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload)))
	if recOn.Code != http.StatusOK || calls != 1 {
		t.Fatalf("expected HTTP 200 and 1 call, got code=%d calls=%d body=%s", recOn.Code, calls, recOn.Body.String())
	}
	var resp AIAssistTranslateResponse
	if err := json.Unmarshal(recOn.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Translations["ln_0"] != "已完成设置手势修复并通过验证。" {
		t.Fatalf("unexpected swarm_board translation: %+v", resp.Translations)
	}
}
