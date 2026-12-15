(() => {
  if (window.__MGY_DESKTOP_AI_ASSIST_INIT__) return;
  window.__MGY_DESKTOP_AI_ASSIST_INIT__ = true;

  const RAW_UI_LANG = String(window.__MGY_DESKTOP_LANG__ || "zh").trim();
  const UI_LANG_NORM = RAW_UI_LANG.toLowerCase().replace(/_/g, "-");
  const UI_LANG = (UI_LANG_NORM === "in" || UI_LANG_NORM.startsWith("in-")) ? "id" : ((UI_LANG_NORM === "iw" || UI_LANG_NORM.startsWith("iw-")) ? "he" : RAW_UI_LANG);
  const IS_ZH = UI_LANG_NORM === "zh" || UI_LANG_NORM === "zh-hans" || UI_LANG_NORM === "zh-cn";
  const IS_ZH_HANT = UI_LANG_NORM === "zh-hant" || UI_LANG_NORM.startsWith("zh-tw") || UI_LANG_NORM.startsWith("zh-hk") || UI_LANG_NORM.startsWith("zh-mo");
  const IS_JA = UI_LANG_NORM === "ja" || UI_LANG_NORM.startsWith("ja-");
  const IS_TR = UI_LANG_NORM === "tr" || UI_LANG_NORM.startsWith("tr-");
  const IS_VI = UI_LANG_NORM === "vi" || UI_LANG_NORM.startsWith("vi-");
  const IS_KO = UI_LANG_NORM === "ko" || UI_LANG_NORM.startsWith("ko-");
  const IS_PT_BR = UI_LANG_NORM === "pt-br" || UI_LANG_NORM === "pt" || UI_LANG_NORM.startsWith("pt-");
  const IS_RU = UI_LANG_NORM === "ru" || UI_LANG_NORM.startsWith("ru-");
  const IS_ES = UI_LANG_NORM === "es" || UI_LANG_NORM.startsWith("es-");
  const IS_DE = UI_LANG_NORM === "de" || UI_LANG_NORM.startsWith("de-");
  const IS_FR = UI_LANG_NORM === "fr" || UI_LANG_NORM.startsWith("fr-");
  const IS_ID = UI_LANG_NORM === "id" || UI_LANG_NORM.startsWith("id-") || UI_LANG_NORM === "in" || UI_LANG_NORM.startsWith("in-");
  const IS_TH = UI_LANG_NORM === "th" || UI_LANG_NORM.startsWith("th-");
  const IS_IT = UI_LANG_NORM === "it" || UI_LANG_NORM.startsWith("it-");
  const IS_PL = UI_LANG_NORM === "pl" || UI_LANG_NORM.startsWith("pl-");
  const IS_AR = UI_LANG_NORM === "ar" || UI_LANG_NORM.startsWith("ar-");
  const IS_UK = UI_LANG_NORM === "uk" || UI_LANG_NORM.startsWith("uk-");
  const IS_HE = UI_LANG_NORM === "he" || UI_LANG_NORM.startsWith("he-") || UI_LANG_NORM === "iw" || UI_LANG_NORM.startsWith("iw-");
  const IS_MS = UI_LANG_NORM === "ms" || UI_LANG_NORM.startsWith("ms-");
  const IS_RTL = IS_AR || IS_HE;
  const IS_EN = !IS_ZH && !IS_ZH_HANT && !IS_JA && !IS_TR && !IS_VI && !IS_KO && !IS_PT_BR && !IS_RU && !IS_ES && !IS_DE && !IS_FR && !IS_ID && !IS_TH && !IS_IT && !IS_PL && !IS_AR && !IS_UK && !IS_HE && !IS_MS;
  const plPlural = (n, one, few, many) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    if (a === 1) return one;
    const m10 = a % 10, m100 = a % 100;
    return (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) ? few : many;
  };
  const arPlural = (n, zero, one, two, few, many, other) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    if (a === 0) return zero;
    if (a === 1) return one;
    if (a === 2) return two;
    const m100 = a % 100;
    if (m100 >= 3 && m100 <= 10) return few;
    if (m100 >= 11 && m100 <= 99) return many;
    return other;
  };
  const ukPlural = (n, one, few, many) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    const m10 = a % 10, m100 = a % 100;
    if (m10 === 1 && m100 !== 11) return one;
    if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few;
    return many;
  };
  const hePlural = (n, one, two, other) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    if (a === 1) return one;
    if (a === 2 && two) return two;
    return other;
  };

  const L = IS_EN ? {
    btnLabel: "AI Translate",
    modalTitle: "AI Assist & Translation Logs",
    tabSettings: "Settings & Engine",
    tabLogs: "Translation Logs",
    secToggles: "Translation & Assist Toggles",
    tTitle: "Auto-translate new conversation titles",
    tTitleSub: "Translates newly created English conversation titles in the background (existing history stays untouched).",
    tStepPlan: "Live Step Plan translation",
    tStepPlanSub: "Automatically translates English checklist steps in the conversation view.",
    tFocus: "Live Focus / status translation",
    tFocusSub: "Translates real-time agent activity status text.",
    tDetail: "Lazy Thinking & Tool Summary translation",
    tDetailSub: "Translates thinking blocks only when expanded and tool group headers. Tool output results are NEVER auto-translated.",
    tChapter: "Outline chapter title translation",
    tChapterSub: "Generates and translates section chapter titles in the Conversation Outline drawer.",
    tSwarm: "Swarm board translation",
    tSwarmSub: "Translates English Swarm titles, goals, threads, statuses, and board posts across mobile & web dashboards.",
    tVoiceSummary: "Call summary translation",
    tVoiceSummarySub: "Translates the English voice call summary on demand when you expand a voice call bubble.",
    tNextPrompt: "Next-prompt suggestion chips",
    tNextPromptSub: "Shows AI-predicted follow-up prompt chips above the input box after a turn completes.",
    tRehydrate: "Post-compact context rehydration",
    tRehydrateSub: "Installs a lightweight local PreInvocation hook that restores recent goals, edited files, and open items once after /compact.",
    tLang: "Target translation language",
    secEngine: "Inference Channels (Translation & Next-Prompt)",
    engineTabTranslate: "Translation Engine",
    engineTabNextPrompt: "Next-Prompt Engine",
    optInheritTranslate: "Follow Translation Engine",
    provider: "Provider",
    builtinNotice: "Note: Antigravity Built-in calls a lightweight model via the local language_server GetModelResponse RPC and consumes a small amount of your Antigravity subscription quota. If you are concerned about quota usage or account risk, choose a custom inference/translation engine (OpenAI-compatible, Gemini, or Anthropic).",
    presets: "Quick Presets",
    baseUrl: "Base URL",
    apiKey: "API Key",
    apiKeySaved: "Saved: ",
    apiKeyClear: "Clear Key",
    modelId: "Model ID",
    fetchModels: "Fetch Remote Models",
    fetching: "Fetching...",
    saveBtn: "Save Settings",
    testBtn: "Test Translation Now",
    testPromptBtn: "Test Prompt Engine",
    testing: "Testing...",
    savedOk: "Saved successfully",
    logsFilterAll: "All Modules",
    logsStatusAll: "All Status",
    logsStatusErr: "Errors Only",
    logsStatusCache: "Cache Hits",
    logsRefresh: "Refresh",
    logsClear: "Clear Logs",
    logsEmpty: "No translation logs recorded yet.",
    logsNote: "Records client, trigger module, provider/model, latency, cache hits, errors, and source -> translated samples (never logs API keys).",
    pillTranslate: "Translate",
    pillTranslating: "Translating...",
    pillOriginal: "Original",
    pillTranslated: "Translated",
    close: "Close",
    langAuto: "Follow System / Auto",
    curEnginePrefix: "Active engine: ",
    targetLangPrefix: "Target: ",
    noTranslationReturned: "No translation returned — switch to Logs tab for details.",
    loadingLogs: "Loading logs...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} translated` + (cacheHits ? ` (${cacheHits} cached)` : ""),
    hookReady: "Hook Ready",
    hookPending: "Hook Inactive",
    peekTip: "Double-click to toggle original / translated"
  } : IS_TR ? {
    btnLabel: "AI Çeviri",
    modalTitle: "AI Yardım ve Çeviri Günlükleri",
    tabSettings: "Ayarlar ve Motor",
    tabLogs: "Çeviri Günlükleri",
    secToggles: "Çeviri ve Yardım Anahtarları",
    tTitle: "Yeni sohbet başlıklarını otomatik çevir",
    tTitleSub: "Yeni oluşturulan İngilizce sohbet başlıklarını arka planda çevirir (mevcut geçmişe dokunulmaz).",
    tStepPlan: "Canlı Adım Planı çevirisi",
    tStepPlanSub: "Sohbet görünümündeki İngilizce kontrol listesi adımlarını otomatik çevirir.",
    tFocus: "Canlı Odak / durum çevirisi",
    tFocusSub: "Gerçek zamanlı ajan etkinlik durumu metnini çevirir.",
    tDetail: "Düşünce ve Araç Özeti isteğe bağlı çeviri",
    tDetailSub: "Düşünce bloklarını yalnızca açıldığında ve araç grubu başlıklarını çevirir. Araç çıktıları ASLA otomatik çevrilmez.",
    tChapter: "Anahat bölüm başlığı çevirisi",
    tChapterSub: "Sohbet Anahattı çekmecesinde bölüm başlıklarını otomatik oluşturur ve çevirir.",
    tSwarm: "Swarm arayüzü çevirisi",
    tSwarmSub: "Swarm panosundaki İngilizce başlıkları, hedefleri, akışları, durumları ve pano mesajlarını çevirir.",
    tVoiceSummary: "Arama özeti çevirisi",
    tVoiceSummarySub: "Sesli arama balonunu genişlettiğinizde İngilizce arama özetini isteğe bağlı olarak Türkçeye çevirir.",
    tNextPrompt: "Sonraki istem öneri çipleri",
    tNextPromptSub: "Bir tur tamamlandıktan sonra giriş kutusunun üstünde AI destekli takip önerileri gösterir.",
    tRehydrate: "Sıkıştırma sonrası bağlam yenileme",
    tRehydrateSub: "/compact sonrasında son hedefleri, düzenlenen dosyaları ve açık maddeleri bir kez geri yükleyen yerel kanca kurar.",
    tLang: "Hedef çeviri dili",
    secEngine: "Çıkarım Kanalları (Çeviri ve İstem Önerisi)",
    engineTabTranslate: "Çeviri Motoru",
    engineTabNextPrompt: "İstem Öneri Motoru",
    optInheritTranslate: "Çeviri Motorunu İzle",
    provider: "Sağlayıcı",
    builtinNotice: "Not: Antigravity Dahili motoru, yerel language_server üzerindeki GetModelResponse RPC çağrısıyla hafif bir model kullanır ve Antigravity abonelik kotanızdan az miktarda tüketir. Kota tüketimi veya hesap riski konusunda endişeliyseniz OpenAI uyumlu, Gemini veya Anthropic gibi özel bir çıkarım/çeviri motoru seçebilirsiniz.",
    presets: "Hızlı Ön Ayarlar",
    baseUrl: "Base URL",
    apiKey: "API Anahtarı",
    apiKeySaved: "Kayıtlı: ",
    apiKeyClear: "Anahtarı Temizle",
    modelId: "Model ID",
    fetchModels: "Uzak Modelleri Getir",
    fetching: "Alınıyor...",
    saveBtn: "Ayarları Kaydet",
    testBtn: "Çeviriyi Şimdi Test Et",
    testPromptBtn: "Öneri Motorunu Test Et",
    testing: "Test ediliyor...",
    savedOk: "Başarıyla kaydedildi",
    logsFilterAll: "Tüm Modüller",
    logsStatusAll: "Tüm Durumlar",
    logsStatusErr: "Yalnızca Hatalar",
    logsStatusCache: "Önbellek İsabetleri",
    logsRefresh: "Yenile",
    logsClear: "Günlükleri Temizle",
    logsEmpty: "Henüz kayıtlı çeviri günlüğü yok.",
    logsNote: "İstemci, tetikleyici modül, sağlayıcı/model, gecikme, önbellek isabeti, hata ve örnekleri kaydeder (API anahtarı asla kaydedilmez).",
    pillTranslate: "Çevir",
    pillTranslating: "Çevriliyor...",
    pillOriginal: "Özgün",
    pillTranslated: "Çeviri",
    close: "Kapat",
    langAuto: "Sistemi İzle / Otomatik",
    curEnginePrefix: "Etkin motor: ",
    targetLangPrefix: "Hedef: ",
    noTranslationReturned: "Çeviri dönmedi — ayrıntılar için Günlükler sekmesine bakın.",
    loadingLogs: "Günlükler yükleniyor...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} çevrildi` + (cacheHits ? ` (${cacheHits} önbellek)` : ""),
    hookReady: "Kanca Hazır",
    hookPending: "Kanca Etkin Değil",
    peekTip: "Özgün / çeviri arasında geçiş yapmak için çift tıklayın"
  } : IS_VI ? {
    btnLabel: "Dịch AI",
    modalTitle: "Trợ lý AI & Nhật ký dịch",
    tabSettings: "Cài đặt & Động cơ",
    tabLogs: "Nhật ký dịch",
    secToggles: "Công tắc dịch & hỗ trợ",
    tTitle: "Tự động dịch tiêu đề hội thoại mới",
    tTitleSub: "Dịch tiêu đề hội thoại tiếng Anh mới tạo ở nền (không sửa lịch sử hiện có).",
    tStepPlan: "Dịch kế hoạch bước trực tiếp",
    tStepPlanSub: "Tự động dịch các bước kiểm tra tiếng Anh trong khung hội thoại.",
    tFocus: "Dịch trạng thái / tiêu điểm trực tiếp",
    tFocusSub: "Dịch văn bản trạng thái hoạt động thời gian thực của Agent.",
    tDetail: "Dịch theo nhu cầu suy nghĩ & tóm tắt công cụ",
    tDetailSub: "Chỉ dịch khối suy nghĩ khi mở rộng và tiêu đề nhóm công cụ. Không bao giờ tự dịch đầu ra công cụ.",
    tChapter: "Dịch tiêu đề chương dàn ý",
    tChapterSub: "Tự động tạo và dịch tiêu đề chương trong ngăn Dàn ý hội thoại.",
    tSwarm: "Dịch bảng Swarm",
    tSwarmSub: "Dịch tiêu đề, mục tiêu, luồng, trạng thái và bài đăng bảng Swarm tiếng Anh trên di động & web.",
    tVoiceSummary: "Dịch tóm tắt cuộc gọi",
    tVoiceSummarySub: "Dịch tóm tắt cuộc gọi thoại tiếng Anh sang tiếng Việt theo yêu cầu khi bạn mở rộng bong bóng cuộc gọi.",
    tNextPrompt: "Thẻ gợi ý câu lệnh tiếp theo",
    tNextPromptSub: "Hiển thị thẻ gợi ý câu hỏi tiếp theo do AI dự đoán phía trên ô nhập sau mỗi lượt.",
    tRehydrate: "Bổ sung ngữ cảnh sau khi nén",
    tRehydrateSub: "Cài đặt hook PreInvocation cục bộ gọn nhẹ để khôi phục mục tiêu gần đây, tệp đã sửa và việc còn mở một lần sau /compact.",
    tLang: "Ngôn ngữ dịch đích",
    secEngine: "Kênh suy luận (Dịch & Gợi ý tiếp theo)",
    engineTabTranslate: "Động cơ dịch",
    engineTabNextPrompt: "Động cơ gợi ý câu lệnh",
    optInheritTranslate: "Theo động cơ dịch",
    provider: "Nhà cung cấp",
    builtinNotice: "Lưu ý: Antigravity tích hợp gọi mô hình gọn nhẹ qua RPC GetModelResponse của language_server cục bộ và tiêu thụ một phần nhỏ hạn mức gói Antigravity. Nếu bạn lo ngại mức tiêu thụ hạn mức hoặc rủi ro tài khoản, hãy chọn động cơ suy luận/dịch tùy chỉnh (tương thích OpenAI, Gemini hoặc Anthropic).",
    presets: "Mẫu cấu hình nhanh",
    baseUrl: "Base URL",
    apiKey: "API Key",
    apiKeySaved: "Đã lưu: ",
    apiKeyClear: "Xóa khóa",
    modelId: "ID mô hình",
    fetchModels: "Lấy danh sách mô hình",
    fetching: "Đang tải...",
    saveBtn: "Lưu cài đặt",
    testBtn: "Thử dịch ngay",
    testPromptBtn: "Thử động cơ gợi ý",
    testing: "Đang kiểm tra...",
    savedOk: "Đã lưu thành công",
    logsFilterAll: "Tất cả mô-đun",
    logsStatusAll: "Tất cả trạng thái",
    logsStatusErr: "Chỉ lỗi",
    logsStatusCache: "Trúng bộ nhớ đệm",
    logsRefresh: "Làm mới",
    logsClear: "Xóa nhật ký",
    logsEmpty: "Chưa có nhật ký dịch nào.",
    logsNote: "Ghi lại máy khách, mô-đun kích hoạt, nhà cung cấp/mô hình, độ trễ, trúng bộ đệm, lỗi và mẫu gốc -> bản dịch (không bao giờ ghi API Key).",
    pillTranslate: "Dịch",
    pillTranslating: "Đang dịch...",
    pillOriginal: "Bản gốc",
    pillTranslated: "Bản dịch",
    close: "Đóng",
    langAuto: "Theo hệ thống / Tự động",
    curEnginePrefix: "Động cơ hiện tại: ",
    targetLangPrefix: "Đích: ",
    noTranslationReturned: "Không có bản dịch trả về — chuyển sang tab Nhật ký để xem chi tiết.",
    loadingLogs: "Đang tải nhật ký...",
    logMetaTr: (tr, req, cacheHits) => `Đã dịch ${tr}/${req}` + (cacheHits ? ` (${cacheHits} bộ đệm)` : ""),
    hookReady: "Hook sẵn sàng",
    hookPending: "Hook chưa bật",
    peekTip: "Nhấp đúp để chuyển giữa bản gốc / bản dịch"
  } : IS_KO ? {
    btnLabel: "AI 번역",
    modalTitle: "AI 어시스트 및 번역 로그",
    tabSettings: "설정 및 엔진",
    tabLogs: "번역 로그",
    secToggles: "번역 및 어시스트 토글",
    tTitle: "새 대화 제목 자동 번역",
    tTitleSub: "새로 생성된 영어 대화 제목을 백그라운드에서 번역합니다(기존 기록은 유지).",
    tStepPlan: "실시간 단계 계획 번역",
    tStepPlanSub: "대화 화면에 표시되는 영어 체크리스트 단계를 자동 번역합니다.",
    tFocus: "실시간 포커스 / 상태 번역",
    tFocusSub: "에이전트의 실시간 활동 상태 텍스트를 번역합니다.",
    tDetail: "사고 과정 및 도구 요약 지연 번역",
    tDetailSub: "사고 블록은 펼칠 때만 번역하고 도구 그룹 제목을 번역합니다. 도구 실행 출력은 절대 자동 번역하지 않습니다.",
    tChapter: "개요 챕터 제목 번역",
    tChapterSub: "대화 개요 서랍의 섹션 챕터 제목을 자동 생성하고 번역합니다.",
    tSwarm: "Swarm 보드 번역",
    tSwarmSub: "모바일 및 웹 대시보드에서 Swarm 보드의 영어 제목, 목표, 스레드, 상태 및 게시물을 번역합니다.",
    tVoiceSummary: "통화 요약 번역",
    tVoiceSummarySub: "음성 통화 말풍선을 펼칠 때 영어 통화 요약을 한국어로 번역합니다.",
    tNextPrompt: "다음 프롬프트 제안 칩",
    tNextPromptSub: "턴 완료 후 입력창 위에 AI가 예측한 후속 프롬프트 제안을 표시합니다.",
    tRehydrate: "압축 후 컨텍스트 복원",
    tRehydrateSub: "/compact 이후 최근 목표, 수정된 파일 및 미완료 항목을 한 번 복원하는 경량 로컬 PreInvocation 훅을 설치합니다.",
    tLang: "대상 번역 언어",
    secEngine: "추론 채널 (번역 및 다음 프롬프트)",
    engineTabTranslate: "번역 엔진",
    engineTabNextPrompt: "프롬프트 제안 엔진",
    optInheritTranslate: "번역 엔진 따르기",
    provider: "제공자",
    builtinNotice: "안내: Antigravity 기본 내장 엔진은 로컬 language_server의 GetModelResponse RPC를 통해 경량 모델을 호출하며 Antigravity 구독 할당량을 소량 사용합니다. 할당량 소모나 계정 리스크가 우려되면 OpenAI 호환, Gemini 또는 Anthropic 등 사용자 지정 추론/번역 엔진을 선택하세요.",
    presets: "빠른 프리셋",
    baseUrl: "Base URL",
    apiKey: "API 키",
    apiKeySaved: "저장됨: ",
    apiKeyClear: "키 지우기",
    modelId: "모델 ID",
    fetchModels: "원격 모델 가져오기",
    fetching: "가져오는 중...",
    saveBtn: "설정 저장",
    testBtn: "지금 번역 테스트",
    testPromptBtn: "제안 엔진 테스트",
    testing: "테스트 중...",
    savedOk: "저장되었습니다",
    logsFilterAll: "모든 모듈",
    logsStatusAll: "모든 상태",
    logsStatusErr: "오류만",
    logsStatusCache: "캐시 적중",
    logsRefresh: "새로고침",
    logsClear: "로그 지우기",
    logsEmpty: "아직 기록된 번역 로그가 없습니다.",
    logsNote: "클라이언트, 트리거 모듈, 제공자/모델, 지연 시간, 캐시 적중, 오류 및 원문 -> 번역 샘플을 기록합니다(API 키는 절대 기록하지 않음).",
    pillTranslate: "번역",
    pillTranslating: "번역 중...",
    pillOriginal: "원문",
    pillTranslated: "번역본",
    close: "닫기",
    langAuto: "시스템 따르기 / 자동",
    curEnginePrefix: "활성 엔진: ",
    targetLangPrefix: "대상: ",
    noTranslationReturned: "반환된 번역이 없습니다 — 로그 탭에서 자세한 내용을 확인하세요.",
    loadingLogs: "로그 불러오는 중...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} 번역됨` + (cacheHits ? ` (캐시 ${cacheHits})` : ""),
    hookReady: "훅 준비됨",
    hookPending: "훅 비활성",
    peekTip: "더블 클릭하여 원문 / 번역 전환"
  } : IS_PT_BR ? {
    btnLabel: "Tradução IA",
    modalTitle: "Assistente de IA e Logs de Tradução",
    tabSettings: "Configurações e Motor",
    tabLogs: "Logs de Tradução",
    secToggles: "Opções de Tradução e Assistência",
    tTitle: "Traduzir novos títulos de conversa automaticamente",
    tTitleSub: "Traduz em segundo plano novos títulos de conversa em inglês (o histórico existente permanece intacto).",
    tStepPlan: "Tradução ao vivo do plano de etapas",
    tStepPlanSub: "Traduz automaticamente as etapas de checklist em inglês na visualização da conversa.",
    tFocus: "Tradução ao vivo de foco / status",
    tFocusSub: "Traduz o texto de status da atividade do agente em tempo real.",
    tDetail: "Tradução sob demanda de raciocínio e resumo de ferramentas",
    tDetailSub: "Traduz blocos de raciocínio apenas ao expandir e cabeçalhos de grupos de ferramentas. Saídas de ferramentas NUNCA são traduzidas automaticamente.",
    tChapter: "Tradução de títulos de capítulo do sumário",
    tChapterSub: "Gera e traduz títulos de capítulos na gaveta de Sumário da Conversa.",
    tSwarm: "Tradução do painel Swarm",
    tSwarmSub: "Traduz títulos, objetivos, threads, status e postagens em inglês do painel Swarm no mobile e na web.",
    tVoiceSummary: "Tradução do resumo da chamada",
    tVoiceSummarySub: "Traduz sob demanda o resumo em inglês da chamada de voz para português ao expandir o balão.",
    tNextPrompt: "Sugestões de próximo prompt",
    tNextPromptSub: "Mostra chips de prompts de acompanhamento previstos por IA acima do campo de entrada após cada turno.",
    tRehydrate: "Re-hidratação de contexto pós-compact",
    tRehydrateSub: "Instala um hook PreInvocation local leve que restaura objetivos recentes, arquivos editados e pendências uma vez após /compact.",
    tLang: "Idioma de destino da tradução",
    secEngine: "Canais de Inferência (Tradução e Próximo Prompt)",
    engineTabTranslate: "Motor de Tradução",
    engineTabNextPrompt: "Motor de Próximo Prompt",
    optInheritTranslate: "Seguir Motor de Tradução",
    provider: "Provedor",
    builtinNotice: "Nota: O motor integrado do Antigravity chama um modelo leve via RPC GetModelResponse do language_server local e consome uma pequena parte da sua cota Antigravity. Se preferir evitar uso de cota ou risco à conta, escolha um motor personalizado (compatível com OpenAI, Gemini ou Anthropic).",
    presets: "Predefinições rápidas",
    baseUrl: "Base URL",
    apiKey: "Chave de API",
    apiKeySaved: "Salva: ",
    apiKeyClear: "Limpar chave",
    modelId: "ID do modelo",
    fetchModels: "Buscar modelos remotos",
    fetching: "Buscando...",
    saveBtn: "Salvar configurações",
    testBtn: "Testar tradução agora",
    testPromptBtn: "Testar motor de sugestões",
    testing: "Testando...",
    savedOk: "Salvo com sucesso",
    logsFilterAll: "Todos os módulos",
    logsStatusAll: "Todos os status",
    logsStatusErr: "Apenas erros",
    logsStatusCache: "Acertos de cache",
    logsRefresh: "Atualizar",
    logsClear: "Limpar logs",
    logsEmpty: "Nenhum log de tradução registrado ainda.",
    logsNote: "Registra cliente, módulo acionador, provedor/modelo, latência, acertos de cache, erros e amostras original -> traduzido (nunca registra chaves de API).",
    pillTranslate: "Traduzir",
    pillTranslating: "Traduzindo...",
    pillOriginal: "Original",
    pillTranslated: "Traduzido",
    close: "Fechar",
    langAuto: "Seguir sistema / Automático",
    curEnginePrefix: "Motor ativo: ",
    targetLangPrefix: "Destino: ",
    noTranslationReturned: "Nenhuma tradução retornada — veja detalhes na aba Logs.",
    loadingLogs: "Carregando logs...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} traduzidos` + (cacheHits ? ` (${cacheHits} em cache)` : ""),
    hookReady: "Hook pronto",
    hookPending: "Hook inativo",
    peekTip: "Clique duas vezes para alternar original / traduzido"
  } : IS_RU ? {
    btnLabel: "ИИ-перевод",
    modalTitle: "ИИ-ассистент и журнал переводов",
    tabSettings: "Настройки и движок",
    tabLogs: "Журнал переводов",
    secToggles: "Переключатели перевода и помощи",
    tTitle: "Автоперевод заголовков новых диалогов",
    tTitleSub: "В фоне переводит новые английские заголовки диалогов (существующая история не меняется).",
    tStepPlan: "Живой перевод плана шагов",
    tStepPlanSub: "Автоматически переводит английские пункты чек-листа в окне диалога.",
    tFocus: "Живой перевод статуса / фокуса",
    tFocusSub: "Переводит текст текущего статуса активности агента в реальном времени.",
    tDetail: "Перевод размышлений и сводок инструментов по требованию",
    tDetailSub: "Переводит блоки размышлений только при раскрытии и заголовки групп инструментов. Вывод инструментов никогда не переводится автоматически.",
    tChapter: "Перевод глав структуры диалога",
    tChapterSub: "Создаёт и переводит названия разделов в панели структуры диалога.",
    tSwarm: "Перевод доски Swarm",
    tSwarmSub: "Переводит английские заголовки, цели, ветки, статусы и сообщения Swarm в мобильном и веб-интерфейсе.",
    tVoiceSummary: "Перевод сводки звонка",
    tVoiceSummarySub: "Переводит английскую сводку голосового звонка на русский при раскрытии карточки звонка.",
    tNextPrompt: "Подсказки следующего промпта",
    tNextPromptSub: "Показывает над полем ввода чипы с предсказанием следующего вопроса после завершения хода.",
    tRehydrate: "Восстановление контекста после сжатия",
    tRehydrateSub: "Устанавливает лёгкий локальный хук PreInvocation, который один раз после /compact восстанавливает недавние цели, изменённые файлы и открытые задачи.",
    tLang: "Целевой язык перевода",
    secEngine: "Каналы инференса (перевод и подсказки)",
    engineTabTranslate: "Движок перевода",
    engineTabNextPrompt: "Движок подсказок",
    optInheritTranslate: "Как у движка перевода",
    provider: "Провайдер",
    builtinNotice: "Примечание: встроенный режим Antigravity вызывает лёгкую модель через локальный RPC GetModelResponse в language_server и расходует небольшую часть квоты подписки Antigravity. Если вы предпочитаете не расходовать основную квоту, выберите свой движок инференса/перевода (OpenAI-совместимый, Gemini или Anthropic).",
    presets: "Быстрые пресеты",
    baseUrl: "Base URL",
    apiKey: "API-ключ",
    apiKeySaved: "Сохранён: ",
    apiKeyClear: "Очистить ключ",
    modelId: "ID модели",
    fetchModels: "Загрузить список моделей",
    fetching: "Загрузка...",
    saveBtn: "Сохранить настройки",
    testBtn: "Проверить перевод",
    testPromptBtn: "Проверить движок подсказок",
    testing: "Проверка...",
    savedOk: "Сохранено",
    logsFilterAll: "Все модули",
    logsStatusAll: "Все статусы",
    logsStatusErr: "Только ошибки",
    logsStatusCache: "Из кэша",
    logsRefresh: "Обновить",
    logsClear: "Очистить журнал",
    logsEmpty: "Записей о переводах пока нет.",
    logsNote: "Записывает клиент, модуль, провайдер/модель, задержку, попадания в кэш, ошибки и примеры оригинал -> перевод (API-ключи никогда не сохраняются).",
    pillTranslate: "Перевести",
    pillTranslating: "Перевод...",
    pillOriginal: "Оригинал",
    pillTranslated: "Перевод",
    close: "Закрыть",
    langAuto: "Системный / Авто",
    curEnginePrefix: "Активный движок: ",
    targetLangPrefix: "Язык: ",
    noTranslationReturned: "Перевод не получен — подробности во вкладке журнала.",
    loadingLogs: "Загрузка журнала...",
    logMetaTr: (tr, req, cacheHits) => `Переведено ${tr}/${req}` + (cacheHits ? ` (кэш: ${cacheHits})` : ""),
    hookReady: "Хук активен",
    hookPending: "Хук не активен",
    peekTip: "Двойной клик — переключить оригинал / перевод"
  } : IS_ES ? {
    btnLabel: "Traducir IA",
    modalTitle: "Asistente IA y registros de traducción",
    tabSettings: "Ajustes y motor",
    tabLogs: "Registros de traducción",
    secToggles: "Opciones de traducción y asistencia",
    tTitle: "Traducir automáticamente títulos nuevos",
    tTitleSub: "Traduce en segundo plano los títulos nuevos en inglés (el historial existente no se modifica).",
    tStepPlan: "Traducción en vivo del plan de pasos",
    tStepPlanSub: "Traduce automáticamente los pasos de lista en inglés en la vista de conversación.",
    tFocus: "Traducción en vivo de enfoque / estado",
    tFocusSub: "Traduce en tiempo real el texto de estado de actividad del agente.",
    tDetail: "Traducción bajo demanda de pensamiento y resumen de herramientas",
    tDetailSub: "Traduce bloques de pensamiento solo al expandirlos y encabezados de grupos de herramientas. La salida de herramientas nunca se traduce automáticamente.",
    tChapter: "Traducción de capítulos del esquema",
    tChapterSub: "Genera y traduce títulos de capítulos en el panel de esquema de conversación.",
    tSwarm: "Traducción del tablero Swarm",
    tSwarmSub: "Traduce títulos, objetivos, hilos, estados y publicaciones en inglés del tablero Swarm en móvil y web.",
    tVoiceSummary: "Traducción del resumen de llamada",
    tVoiceSummarySub: "Traduce bajo demanda el resumen en inglés de la llamada de voz al español al expandir la burbuja.",
    tNextPrompt: "Sugerencias del siguiente prompt",
    tNextPromptSub: "Muestra chips de seguimiento sugeridos por IA sobre el campo de entrada al finalizar cada turno.",
    tRehydrate: "Rehidratación de contexto tras /compact",
    tRehydrateSub: "Instala un hook local PreInvocation ligero que restaura objetivos recientes, archivos editados y pendientes una vez después de /compact.",
    tLang: "Idioma de destino",
    secEngine: "Canales de inferencia (traducción y sugerencias)",
    engineTabTranslate: "Motor de traducción",
    engineTabNextPrompt: "Motor de sugerencias",
    optInheritTranslate: "Usar motor de traducción",
    provider: "Proveedor",
    builtinNotice: "Nota: Antigravity integrado llama a un modelo ligero mediante el RPC GetModelResponse del language_server local y consume una pequeña parte de tu cuota de Antigravity. Si prefieres evitar consumo de cuota, elige un motor personalizado (compatible con OpenAI, Gemini o Anthropic).",
    presets: "Preajustes rápidos",
    baseUrl: "Base URL",
    apiKey: "Clave API",
    apiKeySaved: "Guardada: ",
    apiKeyClear: "Borrar clave",
    modelId: "ID del modelo",
    fetchModels: "Obtener modelos remotos",
    fetching: "Obteniendo...",
    saveBtn: "Guardar ajustes",
    testBtn: "Probar traducción ahora",
    testPromptBtn: "Probar motor de sugerencias",
    testing: "Probando...",
    savedOk: "Guardado correctamente",
    logsFilterAll: "Todos los módulos",
    logsStatusAll: "Todos los estados",
    logsStatusErr: "Solo errores",
    logsStatusCache: "Aciertos de caché",
    logsRefresh: "Actualizar",
    logsClear: "Borrar registros",
    logsEmpty: "Aún no hay registros de traducción.",
    logsNote: "Registra cliente, módulo origen, proveedor/modelo, latencia, aciertos de caché, errores y muestras original -> traducción (nunca guarda claves API).",
    pillTranslate: "Traducir",
    pillTranslating: "Traduciendo...",
    pillOriginal: "Original",
    pillTranslated: "Traducido",
    close: "Cerrar",
    langAuto: "Sistema / Automático",
    curEnginePrefix: "Motor activo: ",
    targetLangPrefix: "Destino: ",
    noTranslationReturned: "No se recibió traducción; revisa la pestaña de registros.",
    loadingLogs: "Cargando registros...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} traducidos` + (cacheHits ? ` (${cacheHits} en caché)` : ""),
    hookReady: "Hook listo",
    hookPending: "Hook inactivo",
    peekTip: "Doble clic para alternar original / traducido"
  } : IS_DE ? {
    btnLabel: "KI-Übersetzung",
    modalTitle: "KI-Assistent & Übersetzungsprotokolle",
    tabSettings: "Einstellungen & Engine",
    tabLogs: "Übersetzungsprotokolle",
    secToggles: "Übersetzungs- & Assistenz-Schalter",
    tTitle: "Neue Unterhaltungstitel automatisch übersetzen",
    tTitleSub: "Übersetzt neu erstellte englische Unterhaltungstitel im Hintergrund (bestehender Verlauf bleibt unverändert).",
    tStepPlan: "Live-Übersetzung des Schrittplans",
    tStepPlanSub: "Übersetzt englische Checklisten-Schritte automatisch in der Unterhaltungsansicht.",
    tFocus: "Live-Übersetzung von Fokus / Status",
    tFocusSub: "Übersetzt den Echtzeit-Aktivitätsstatus des Agenten.",
    tDetail: "Bedarfsübersetzung für Denkvorgang & Tool-Übersicht",
    tDetailSub: "Übersetzt Denkblöcke erst beim Aufklappen sowie Tool-Gruppenkopfzeilen. Tool-Ausgaben werden niemals automatisch übersetzt.",
    tChapter: "Kapiteltitel der Gliederung übersetzen",
    tChapterSub: "Erzeugt und übersetzt Kapiteltitel in der Unterhaltungsgliederung.",
    tSwarm: "Swarm-Board-Übersetzung",
    tSwarmSub: "Übersetzt englische Swarm-Titel, Ziele, Threads, Statuszeilen und Board-Beiträge mobil und im Web.",
    tVoiceSummary: "Anrufzusammenfassung übersetzen",
    tVoiceSummarySub: "Übersetzt die englische Zusammenfassung eines Sprachanrufs beim Aufklappen der Anrufblase ins Deutsche.",
    tNextPrompt: "Vorschläge für nächsten Prompt",
    tNextPromptSub: "Zeigt nach jedem Zug KI-Vorschläge für Folge-Prompts über dem Eingabefeld an.",
    tRehydrate: "Kontext-Wiederherstellung nach /compact",
    tRehydrateSub: "Installiert einen schlanken lokalen PreInvocation-Hook, der nach /compact einmalig aktuelle Ziele, geänderte Dateien und offene Punkte wiederherstellt.",
    tLang: "Zielsprache der Übersetzung",
    secEngine: "Inferenzkanäle (Übersetzung & Folge-Prompt)",
    engineTabTranslate: "Übersetzungs-Engine",
    engineTabNextPrompt: "Prompt-Vorschlags-Engine",
    optInheritTranslate: "Übersetzungs-Engine übernehmen",
    provider: "Anbieter",
    builtinNotice: "Hinweis: Antigravity Integriert nutzt ein schlankes Modell über den lokalen language_server-RPC GetModelResponse und verbraucht einen kleinen Teil deines Antigravity-Kontingents. Wenn du dein Kontingent schonen möchtest, wähle eine eigene Engine (OpenAI-kompatibel, Gemini oder Anthropic).",
    presets: "Schnellvorlagen",
    baseUrl: "Base URL",
    apiKey: "API-Schlüssel",
    apiKeySaved: "Gespeichert: ",
    apiKeyClear: "Schlüssel löschen",
    modelId: "Modell-ID",
    fetchModels: "Remote-Modelle abrufen",
    fetching: "Wird abgerufen...",
    saveBtn: "Einstellungen speichern",
    testBtn: "Übersetzung jetzt testen",
    testPromptBtn: "Prompt-Engine testen",
    testing: "Wird getestet...",
    savedOk: "Erfolgreich gespeichert",
    logsFilterAll: "Alle Module",
    logsStatusAll: "Alle Status",
    logsStatusErr: "Nur Fehler",
    logsStatusCache: "Cache-Treffer",
    logsRefresh: "Aktualisieren",
    logsClear: "Protokolle löschen",
    logsEmpty: "Noch keine Übersetzungsprotokolle vorhanden.",
    logsNote: "Erfasst Client, auslösendes Modul, Anbieter/Modell, Latenz, Cache-Treffer, Fehler und Beispiele Original -> Übersetzung (speichert niemals API-Schlüssel).",
    pillTranslate: "Übersetzen",
    pillTranslating: "Übersetzt...",
    pillOriginal: "Original",
    pillTranslated: "Übersetzt",
    close: "Schließen",
    langAuto: "System / Automatisch",
    curEnginePrefix: "Aktive Engine: ",
    targetLangPrefix: "Ziel: ",
    noTranslationReturned: "Keine Übersetzung erhalten — Details im Protokoll-Tab.",
    loadingLogs: "Protokolle werden geladen...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} übersetzt` + (cacheHits ? ` (${cacheHits} im Cache)` : ""),
    hookReady: "Hook aktiv",
    hookPending: "Hook inaktiv",
    peekTip: "Doppelklick zum Wechseln zwischen Original und Übersetzung"
  } : IS_FR ? {
    btnLabel: "Traduction IA",
    modalTitle: "Assistant IA et journaux de traduction",
    tabSettings: "Paramètres et moteur",
    tabLogs: "Journaux de traduction",
    secToggles: "Options de traduction et d'assistance",
    tTitle: "Traduire automatiquement les nouveaux titres",
    tTitleSub: "Traduit en arrière-plan les nouveaux titres de conversation en anglais (l'historique existant reste inchangé).",
    tStepPlan: "Traduction en direct du plan d'étapes",
    tStepPlanSub: "Traduit automatiquement les étapes de la liste de contrôle en anglais dans la conversation.",
    tFocus: "Traduction en direct du statut / focus",
    tFocusSub: "Traduit en temps réel le texte d'état d'activité de l'agent.",
    tDetail: "Traduction à la demande de la réflexion et des résumés d'outils",
    tDetailSub: "Traduit les blocs de réflexion uniquement lorsqu'ils sont dépliés ainsi que les titres de groupes d'outils. Les sorties d'outils ne sont jamais traduites automatiquement.",
    tChapter: "Traduction des titres de chapitres du plan",
    tChapterSub: "Génère et traduit les titres de chapitres dans le panneau Plan de la conversation.",
    tSwarm: "Traduction du tableau Swarm",
    tSwarmSub: "Traduit les titres, objectifs, fils, statuts et messages en anglais du tableau Swarm sur mobile et web.",
    tVoiceSummary: "Traduction du résumé d'appel",
    tVoiceSummarySub: "Traduit à la demande le résumé anglais de l'appel vocal en français lorsque vous dépliez la bulle.",
    tNextPrompt: "Suggestions de prompt suivant",
    tNextPromptSub: "Affiche des suggestions de suivi générées par l'IA au-dessus du champ de saisie après chaque tour.",
    tRehydrate: "Restauration du contexte après /compact",
    tRehydrateSub: "Installe un hook local PreInvocation léger qui restaure une fois les objectifs récents, les fichiers modifiés et les tâches en cours après /compact.",
    tLang: "Langue cible de traduction",
    secEngine: "Canaux d'inférence (traduction et suggestions)",
    engineTabTranslate: "Moteur de traduction",
    engineTabNextPrompt: "Moteur de suggestions",
    optInheritTranslate: "Suivre le moteur de traduction",
    provider: "Fournisseur",
    builtinNotice: "Remarque : Antigravity intégré appelle un modèle léger via le RPC local GetModelResponse de language_server et consomme une petite part de votre quota d'abonnement Antigravity. Si vous préférez préserver votre quota, choisissez un moteur personnalisé (compatible OpenAI, Gemini ou Anthropic).",
    presets: "Préréglages rapides",
    baseUrl: "Base URL",
    apiKey: "Clé API",
    apiKeySaved: "Enregistrée : ",
    apiKeyClear: "Effacer la clé",
    modelId: "ID du modèle",
    fetchModels: "Récupérer les modèles distants",
    fetching: "Récupération...",
    saveBtn: "Enregistrer",
    testBtn: "Tester la traduction",
    testPromptBtn: "Tester le moteur de suggestions",
    testing: "Test en cours...",
    savedOk: "Enregistré avec succès",
    logsFilterAll: "Tous les modules",
    logsStatusAll: "Tous les statuts",
    logsStatusErr: "Erreurs uniquement",
    logsStatusCache: "Succès du cache",
    logsRefresh: "Actualiser",
    logsClear: "Effacer les journaux",
    logsEmpty: "Aucun journal de traduction enregistré pour le moment.",
    logsNote: "Enregistre le client, le module déclencheur, le fournisseur/modèle, la latence, les succès du cache, les erreurs et des extraits source -> traduction (les clés API ne sont jamais enregistrées).",
    pillTranslate: "Traduire",
    pillTranslating: "Traduction...",
    pillOriginal: "Original",
    pillTranslated: "Traduit",
    close: "Fermer",
    langAuto: "Système / Auto",
    curEnginePrefix: "Moteur actif : ",
    targetLangPrefix: "Cible : ",
    noTranslationReturned: "Aucune traduction renvoyée — consultez l'onglet Journaux pour plus de détails.",
    loadingLogs: "Chargement des journaux...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} traduit${tr > 1 ? "s" : ""}` + (cacheHits ? ` (${cacheHits} en cache)` : ""),
    hookReady: "Hook actif",
    hookPending: "Hook inactif",
    peekTip: "Double-cliquez pour basculer entre l'original et la traduction"
  } : IS_ID ? {
    btnLabel: "Terjemahan AI",
    modalTitle: "Asisten AI & Log Terjemahan",
    tabSettings: "Pengaturan & Mesin",
    tabLogs: "Log Terjemahan",
    secToggles: "Sakelar Terjemahan & Bantuan",
    tTitle: "Terjemahkan otomatis judul percakapan baru",
    tTitleSub: "Menerjemahkan judul percakapan berbahasa Inggris yang baru dibuat di latar belakang (riwayat lama tetap utuh).",
    tStepPlan: "Terjemahan langsung Rencana Langkah",
    tStepPlanSub: "Menerjemahkan otomatis daftar langkah berbahasa Inggris di tampilan percakapan.",
    tFocus: "Terjemahan langsung Fokus / status",
    tFocusSub: "Menerjemahkan teks status aktivitas agen secara real-time.",
    tDetail: "Terjemahan saat dibuka untuk Pikiran & Ringkasan Alat",
    tDetailSub: "Hanya menerjemahkan blok pikiran saat dibuka serta judul grup alat. Output alat TIDAK PERNAH diterjemahkan otomatis.",
    tChapter: "Terjemahan judul bab kerangka",
    tChapterSub: "Membuat dan menerjemahkan judul bab bagian di panel Kerangka Percakapan.",
    tSwarm: "Terjemahan papan Swarm",
    tSwarmSub: "Menerjemahkan judul, tujuan, utas, status, dan kiriman papan Swarm berbahasa Inggris di dasbor seluler & web.",
    tVoiceSummary: "Terjemahan ringkasan panggilan",
    tVoiceSummarySub: "Menerjemahkan ringkasan panggilan suara berbahasa Inggris ke bahasa Indonesia saat gelembung panggilan dibuka.",
    tNextPrompt: "Saran prompt berikutnya",
    tNextPromptSub: "Menampilkan saran tindak lanjut berbasis AI di atas kotak input setelah giliran selesai.",
    tRehydrate: "Pemulihan konteks pasca-/compact",
    tRehydrateSub: "Memasang hook PreInvocation lokal yang ringan untuk memulihkan tujuan terbaru, file yang diedit, dan item terbuka sekali setelah /compact.",
    tLang: "Bahasa target terjemahan",
    secEngine: "Saluran Inferensi (Terjemahan & Saran Prompt)",
    engineTabTranslate: "Mesin Terjemahan",
    engineTabNextPrompt: "Mesin Saran Prompt",
    optInheritTranslate: "Ikuti Mesin Terjemahan",
    provider: "Penyedia",
    builtinNotice: "Catatan: Antigravity Bawaan memanggil model ringan melalui RPC GetModelResponse di language_server lokal dan menggunakan sebagian kecil kuota langganan Antigravity Anda. Jika ingin menghemat kuota, pilih mesin inferensi/terjemahan kustom (kompatibel OpenAI, Gemini, atau Anthropic).",
    presets: "Preset Cepat",
    baseUrl: "Base URL",
    apiKey: "Kunci API",
    apiKeySaved: "Tersimpan: ",
    apiKeyClear: "Hapus Kunci",
    modelId: "ID Model",
    fetchModels: "Ambil Model Jarak Jauh",
    fetching: "Mengambil...",
    saveBtn: "Simpan Pengaturan",
    testBtn: "Uji Terjemahan Sekarang",
    testPromptBtn: "Uji Mesin Saran",
    testing: "Menguji...",
    savedOk: "Berhasil disimpan",
    logsFilterAll: "Semua Modul",
    logsStatusAll: "Semua Status",
    logsStatusErr: "Hanya Error",
    logsStatusCache: "Cache Hit",
    logsRefresh: "Muat ulang",
    logsClear: "Hapus Log",
    logsEmpty: "Belum ada log terjemahan yang tercatat.",
    logsNote: "Mencatat klien, modul pemicu, penyedia/model, latensi, cache hit, error, serta contoh teks asli -> terjemahan (tidak pernah menyimpan kunci API).",
    pillTranslate: "Terjemahkan",
    pillTranslating: "Menerjemahkan...",
    pillOriginal: "Asli",
    pillTranslated: "Terjemahan",
    close: "Tutup",
    langAuto: "Ikuti Sistem / Otomatis",
    curEnginePrefix: "Mesin aktif: ",
    targetLangPrefix: "Target: ",
    noTranslationReturned: "Tidak ada terjemahan dikembalikan — lihat tab Log untuk detailnya.",
    loadingLogs: "Memuat log...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} diterjemahkan` + (cacheHits ? ` (${cacheHits} cache)` : ""),
    hookReady: "Hook Aktif",
    hookPending: "Hook Nonaktif",
    peekTip: "Klik dua kali untuk beralih antara asli / terjemahan"
  } : IS_TH ? {
    btnLabel: "แปลด้วย AI",
    modalTitle: "ผู้ช่วย AI และบันทึกการแปล",
    tabSettings: "การตั้งค่าและเอนจิน",
    tabLogs: "บันทึกการแปล",
    secToggles: "สวิตช์การแปลและผู้ช่วย",
    tTitle: "แปลชื่อแชทใหม่อัตโนมัติ",
    tTitleSub: "แปลชื่อแชทภาษาอังกฤษที่สร้างใหม่เบื้องหลัง (ไม่แก้ไขประวัติเดิม)",
    tStepPlan: "แปลแผนขั้นตอนแบบเรียลไทม์",
    tStepPlanSub: "แปลรายการขั้นตอนภาษาอังกฤษในหน้าแชทโดยอัตโนมัติ",
    tFocus: "แปลสถานะการทำงานแบบเรียลไทม์",
    tFocusSub: "แปลข้อความสถานะกิจกรรมของ Agent แบบเรียลไทม์",
    tDetail: "แปลกระบวนการคิดและสรุปเครื่องมือเมื่อเปิดดู",
    tDetailSub: "แปลบล็อกความคิดเฉพาะเมื่อกดขยาย และแปลหัวข้อกลุ่มเครื่องมือ โดยจะไม่แปลผลลัพธ์จากเครื่องมือโดยอัตโนมัติ",
    tChapter: "แปลหัวข้อบทในสารบัญแชท",
    tChapterSub: "สร้างและแปลหัวข้อบทในแถบสารบัญแชทโดยอัตโนมัติ",
    tSwarm: "แปลบอร์ด Swarm",
    tSwarmSub: "แปลหัวข้อ เป้าหมาย เธรด สถานะ และข้อความบนบอร์ด Swarm ที่เป็นภาษาอังกฤษทั้งบนมือถือและเว็บ",
    tVoiceSummary: "แปลสรุปการโทร",
    tVoiceSummarySub: "แปลสรุปการโทรด้วยเสียงภาษาอังกฤษเป็นภาษาไทยเมื่อคุณกดขยายการ์ดการโทร",
    tNextPrompt: "แนะนำคำสั่งถัดไป",
    tNextPromptSub: "แสดงคำแนะนำคำสั่งถัดไปจาก AI เหนือช่องพิมพ์หลังจบรอบสนทนา",
    tRehydrate: "กู้คืนบริบทหลัง /compact",
    tRehydrateSub: "ติดตั้ง hook PreInvocation ขนาดเล็กในเครื่องเพื่อกู้คืนเป้าหมายล่าสุด ไฟล์ที่แก้ไข และรายการค้างหนึ่งครั้งหลัง /compact",
    tLang: "ภาษาปลายทางของการแปล",
    secEngine: "ช่องทางอนุมาน (การแปลและคำแนะนำถัดไป)",
    engineTabTranslate: "เอนจินแปลภาษา",
    engineTabNextPrompt: "เอนจินแนะนำคำสั่ง",
    optInheritTranslate: "ใช้ตามเอนจินแปลภาษา",
    provider: "ผู้ให้บริการ",
    builtinNotice: "หมายเหตุ: Antigravity ในตัวจะเรียกใช้โมเดลขนาดเล็กผ่าน RPC GetModelResponse บน language_server ในเครื่อง ซึ่งใช้โควตาสมาชิก Antigravity เล็กน้อย หากต้องการประหยัดโควตา สามารถเลือกใช้เอนจินแปล/อนุมานแบบกำหนดเอง (รองรับ OpenAI, Gemini หรือ Anthropic)",
    presets: "ค่าตั้งต้นด่วน",
    baseUrl: "Base URL",
    apiKey: "API Key",
    apiKeySaved: "บันทึกแล้ว: ",
    apiKeyClear: "ล้างคีย์",
    modelId: "Model ID",
    fetchModels: "ดึงรายชื่อโมเดล",
    fetching: "กำลังดึงข้อมูล...",
    saveBtn: "บันทึกการตั้งค่า",
    testBtn: "ทดสอบการแปลตอนนี้",
    testPromptBtn: "ทดสอบเอนจินแนะนำ",
    testing: "กำลังทดสอบ...",
    savedOk: "บันทึกเรียบร้อยแล้ว",
    logsFilterAll: "ทุกโมดูล",
    logsStatusAll: "ทุกสถานะ",
    logsStatusErr: "เฉพาะข้อผิดพลาด",
    logsStatusCache: "ใช้แคช",
    logsRefresh: "รีเฟรช",
    logsClear: "ล้างบันทึก",
    logsEmpty: "ยังไม่มีบันทึกการแปล",
    logsNote: "บันทึกไคลเอนต์ โมดูลที่เรียก ผู้ให้บริการ/โมเดล เวลาตอบสนอง การใช้แคช ข้อผิดพลาด และตัวอย่างต้นฉบับ -> คำแปล (ไม่บันทึก API Key)",
    pillTranslate: "แปล",
    pillTranslating: "กำลังแปล...",
    pillOriginal: "ต้นฉบับ",
    pillTranslated: "คำแปล",
    close: "ปิด",
    langAuto: "ตามระบบ / อัตโนมัติ",
    curEnginePrefix: "เอนจินที่ใช้งาน: ",
    targetLangPrefix: "ภาษาปลายทาง: ",
    noTranslationReturned: "ไม่ได้รับคำแปล — ดูรายละเอียดได้ในแท็บบันทึก",
    loadingLogs: "กำลังโหลดบันทึก...",
    logMetaTr: (tr, req, cacheHits) => `แปลแล้ว ${tr}/${req}` + (cacheHits ? ` (แคช ${cacheHits})` : ""),
    hookReady: "Hook พร้อมใช้",
    hookPending: "Hook ยังไม่ทำงาน",
    peekTip: "ดับเบิลคลิกเพื่อสลับระหว่างต้นฉบับ / คำแปล"
  } : IS_IT ? {
    btnLabel: "Traduzione AI",
    modalTitle: "Assistente AI e log di traduzione",
    tabSettings: "Impostazioni e motore",
    tabLogs: "Log di traduzione",
    secToggles: "Opzioni di traduzione e assistenza",
    tTitle: "Traduci automaticamente i nuovi titoli",
    tTitleSub: "Traduce in background i nuovi titoli di conversazione in inglese (la cronologia esistente resta invariata).",
    tStepPlan: "Traduzione live del piano a passaggi",
    tStepPlanSub: "Traduce automaticamente i passaggi della checklist in inglese nella conversazione.",
    tFocus: "Traduzione live di stato / focus",
    tFocusSub: "Traduce in tempo reale il testo di stato dell'attività dell'agente.",
    tDetail: "Traduzione su richiesta di riflessione e riepiloghi strumenti",
    tDetailSub: "Traduce i blocchi di riflessione solo quando espansi e le intestazioni dei gruppi di strumenti. Gli output degli strumenti non vengono MAI tradotti automaticamente.",
    tChapter: "Traduzione dei titoli dei capitoli della struttura",
    tChapterSub: "Genera e traduce i titoli dei capitoli nel pannello Struttura della conversazione.",
    tSwarm: "Traduzione bacheca Swarm",
    tSwarmSub: "Traduce titoli, obiettivi, thread, stati e post in inglese della bacheca Swarm su mobile e web.",
    tVoiceSummary: "Traduzione riepilogo chiamata",
    tVoiceSummarySub: "Traduce su richiesta il riepilogo in inglese della chiamata vocale in italiano quando espandi la bolla.",
    tNextPrompt: "Suggerimenti per il prompt successivo",
    tNextPromptSub: "Mostra suggerimenti di follow-up generati dall'AI sopra la casella di input al termine di un turno.",
    tRehydrate: "Ripristino contesto dopo /compact",
    tRehydrateSub: "Installa un hook locale PreInvocation leggero che ripristina una volta obiettivi recenti, file modificati e attività aperte dopo /compact.",
    tLang: "Lingua di destinazione della traduzione",
    secEngine: "Canali di inferenza (Traduzione e Prompt successivo)",
    engineTabTranslate: "Motore di traduzione",
    engineTabNextPrompt: "Motore prompt successivo",
    optInheritTranslate: "Segui il motore di traduzione",
    provider: "Provider",
    builtinNotice: "Nota: Antigravity integrato richiama un modello leggero tramite la RPC locale GetModelResponse di language_server e consuma una piccola parte della tua quota di abbonamento Antigravity. Se preferisci preservare la tua quota, scegli un motore di inferenza/traduzione personalizzato (compatibile OpenAI, Gemini o Anthropic).",
    presets: "Preset rapidi",
    baseUrl: "Base URL",
    apiKey: "Chiave API",
    apiKeySaved: "Salvata: ",
    apiKeyClear: "Cancella chiave",
    modelId: "ID modello",
    fetchModels: "Recupera modelli remoti",
    fetching: "Recupero in corso...",
    saveBtn: "Salva impostazioni",
    testBtn: "Testa traduzione ora",
    testPromptBtn: "Testa motore prompt",
    testing: "Test in corso...",
    savedOk: "Salvato correttamente",
    logsFilterAll: "Tutti i moduli",
    logsStatusAll: "Tutti gli stati",
    logsStatusErr: "Solo errori",
    logsStatusCache: "Cache Hit",
    logsRefresh: "Aggiorna",
    logsClear: "Cancella log",
    logsEmpty: "Nessun log di traduzione registrato finora.",
    logsNote: "Registra client, modulo di attivazione, provider/modello, latenza, Cache Hit, errori ed estratti originale -> traduzione (le chiavi API non vengono mai registrate).",
    pillTranslate: "Traduci",
    pillTranslating: "Traduzione...",
    pillOriginal: "Originale",
    pillTranslated: "Tradotto",
    close: "Chiudi",
    langAuto: "Sistema / Auto",
    curEnginePrefix: "Motore attivo: ",
    targetLangPrefix: "Destinazione: ",
    noTranslationReturned: "Nessuna traduzione restituita — passa alla scheda Log per i dettagli.",
    loadingLogs: "Caricamento log...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} tradott${tr === 1 ? "o" : "i"}` + (cacheHits ? ` (${cacheHits} in cache)` : ""),
    hookReady: "Hook pronto",
    hookPending: "Hook inattivo",
    peekTip: "Doppio clic per alternare originale / traduzione"
  } : IS_PL ? {
    btnLabel: "Tłumaczenie AI",
    modalTitle: "Asystent AI i dziennik tłumaczeń",
    tabSettings: "Ustawienia i silnik",
    tabLogs: "Dziennik tłumaczeń",
    secToggles: "Przełączniki tłumaczenia i asystenta",
    tTitle: "Automatycznie tłumacz nowe tytuły",
    tTitleSub: "Tłumaczy w tle nowo utworzone angielskie tytuły rozmów (istniejąca historia pozostaje bez zmian).",
    tStepPlan: "Tłumaczenie planu kroków na żywo",
    tStepPlanSub: "Automatycznie tłumaczy angielskie kroki listy kontrolnej w widoku rozmowy.",
    tFocus: "Tłumaczenie statusu / fokusu na żywo",
    tFocusSub: "Tłumaczy na bieżąco tekst statusu aktywności agenta.",
    tDetail: "Tłumaczenie myślenia i podsumowań narzędzi na żądanie",
    tDetailSub: "Tłumaczy bloki myślenia dopiero po rozwinięciu oraz nagłówki grup narzędzi. Wyniki narzędzi NIGDY nie są tłumaczone automatycznie.",
    tChapter: "Tłumaczenie tytułów rozdziałów konspektu",
    tChapterSub: "Generuje i tłumaczy tytuły sekcji w panelu konspektu rozmowy.",
    tSwarm: "Tłumaczenie tablicy Swarm",
    tSwarmSub: "Tłumaczy angielskie tytuły, cele, wątki, statusy i wpisy tablicy Swarm na urządzeniach mobilnych i w przeglądarce.",
    tVoiceSummary: "Tłumaczenie podsumowania rozmowy",
    tVoiceSummarySub: "Tłumaczy angielskie podsumowanie rozmowy głosowej na polski dopiero po rozwinięciu dymka połączenia.",
    tNextPrompt: "Propozycje kolejnego promptu",
    tNextPromptSub: "Wyświetla podpowiedzi kolejnych kroków generowane przez AI nad polem wprowadzania po zakończeniu tury.",
    tRehydrate: "Odtwarzanie kontekstu po /compact",
    tRehydrateSub: "Instaluje lekki lokalny hook PreInvocation, który jednorazowo przywraca ostatnie cele, edytowane pliki i otwarte zadania po /compact.",
    tLang: "Docelowy język tłumaczenia",
    secEngine: "Kanały wnioskowania (Tłumaczenie i Kolejny prompt)",
    engineTabTranslate: "Silnik tłumaczenia",
    engineTabNextPrompt: "Silnik kolejnego promptu",
    optInheritTranslate: "Zgodnie z silnikiem tłumaczenia",
    provider: "Dostawca",
    builtinNotice: "Uwaga: Wbudowany Antigravity wywołuje lekki model przez lokalne RPC GetModelResponse w language_server i zużywa niewielką część limitu subskrypcji Antigravity. Jeśli wolisz oszczędzać limit, wybierz własny silnik wnioskowania/tłumaczenia (zgodny z OpenAI, Gemini lub Anthropic).",
    presets: "Szybkie szablony",
    baseUrl: "Base URL",
    apiKey: "Klucz API",
    apiKeySaved: "Zapisano: ",
    apiKeyClear: "Wyczyść klucz",
    modelId: "ID modelu",
    fetchModels: "Pobierz zdalne modele",
    fetching: "Pobieranie...",
    saveBtn: "Zapisz ustawienia",
    testBtn: "Przetestuj tłumaczenie",
    testPromptBtn: "Przetestuj silnik podpowiedzi",
    testing: "Testowanie...",
    savedOk: "Zapisano pomyślnie",
    logsFilterAll: "Wszystkie moduły",
    logsStatusAll: "Wszystkie statusy",
    logsStatusErr: "Tylko błędy",
    logsStatusCache: "Cache Hit",
    logsRefresh: "Odśwież",
    logsClear: "Wyczyść dziennik",
    logsEmpty: "Nie zarejestrowano jeszcze żadnych wpisów tłumaczeń.",
    logsNote: "Rejestruje klienta, moduł wywołujący, dostawcę/model, opóźnienie, Cache Hit, błędy oraz próbki oryginał -> tłumaczenie (nigdy nie zapisuje kluczy API).",
    pillTranslate: "Przetłumacz",
    pillTranslating: "Tłumaczenie...",
    pillOriginal: "Oryginał",
    pillTranslated: "Przetłumaczone",
    close: "Zamknij",
    langAuto: "Systemowy / Auto",
    curEnginePrefix: "Aktywny silnik: ",
    targetLangPrefix: "Cel: ",
    noTranslationReturned: "Nie zwrócono tłumaczenia — przełącz na kartę Dziennik, aby zobaczyć szczegóły.",
    loadingLogs: "Ładowanie dziennika...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} ${plPlural(tr, "przetłumaczony", "przetłumaczone", "przetłumaczonych")}` + (cacheHits ? ` (${cacheHits} z cache)` : ""),
    hookReady: "Hook aktywny",
    hookPending: "Hook nieaktywny",
    peekTip: "Kliknij dwukrotnie, aby przełączyć oryginał / tłumaczenie"
  } : IS_AR ? {
    btnLabel: "ترجمة الذكاء الاصطناعي",
    modalTitle: "مساعد الذكاء الاصطناعي وسجل الترجمة",
    tabSettings: "الإعدادات والمحرك",
    tabLogs: "سجل الترجمة",
    secToggles: "خيارات الترجمة والمساعدة",
    tTitle: "ترجمة العناوين الجديدة تلقائياً",
    tTitleSub: "يترجم عناوين المحادثات الإنجليزية الجديدة في الخلفية (تبقى المحادثات السابقة دون تغيير).",
    tStepPlan: "ترجمة خطة الخطوات مباشرة",
    tStepPlanSub: "يترجم تلقائياً خطوات قائمة التحقق الإنجليزية داخل عرض المحادثة.",
    tFocus: "ترجمة الحالة / التركيز مباشرة",
    tFocusSub: "يترجم نص حالة نشاط الوكيل لحظياً.",
    tDetail: "ترجمة التفكير وملخصات الأدوات عند الطلب",
    tDetailSub: "يترجم كتل التفكير عند توسيعها فقط وعناوين مجموعات الأدوات. لا تتم ترجمة مخرجات الأدوات تلقائياً أبداً.",
    tChapter: "ترجمة عناوين فصول المخطط",
    tChapterSub: "ينشئ ويترجم عناوين الأقسام في لوحة مخطط المحادثة.",
    tSwarm: "ترجمة لوحة Swarm",
    tSwarmSub: "يترجم العناوين والأهداف والخيوط والحالات والمنشورات الإنجليزية في لوحة Swarm على الجوال والويب.",
    tVoiceSummary: "ترجمة ملخص المكالمة",
    tVoiceSummarySub: "يترجم ملخص المكالمة الصوتية بالإنجليزية إلى العربية عند توسيع فقاعة المكالمة فقط.",
    tNextPrompt: "اقتراحات الموجّه التالي",
    tNextPromptSub: "يعرض اقتراحات متابعة مولّدة بالذكاء الاصطناعي فوق مربع الإدخال بعد انتهاء الدورة.",
    tRehydrate: "استعادة السياق بعد /compact",
    tRehydrateSub: "يثبّت Hook محلياً خفيفاً (PreInvocation) يستعيد مرة واحدة الأهداف الأخيرة والملفات المعدّلة والمهام المفتوحة بعد /compact.",
    tLang: "لغة الترجمة المستهدفة",
    secEngine: "قنوات الاستدلال (الترجمة والموجّه التالي)",
    engineTabTranslate: "محرك الترجمة",
    engineTabNextPrompt: "محرك الموجّه التالي",
    optInheritTranslate: "اتّباع محرك الترجمة",
    provider: "المزود",
    builtinNotice: "ملاحظة: يستدعي Antigravity المدمج نموذجاً خفيفاً عبر GetModelResponse RPC المحلي في language_server ويستهلك قدراً يسيراً من حصة اشتراك Antigravity. إذا أردت الحفاظ على الحصة، اختر محرك استدلال/ترجمة مخصصاً (متوافق مع OpenAI أو Gemini أو Anthropic).",
    presets: "إعدادات سريعة",
    baseUrl: "Base URL",
    apiKey: "مفتاح API",
    apiKeySaved: "محفوظ: ",
    apiKeyClear: "مسح المفتاح",
    modelId: "معرّف النموذج",
    fetchModels: "جلب النماذج البعيدة",
    fetching: "جارٍ الجلب...",
    saveBtn: "حفظ الإعدادات",
    testBtn: "اختبار الترجمة الآن",
    testPromptBtn: "اختبار محرك الاقتراحات",
    testing: "جارٍ الاختبار...",
    savedOk: "تم الحفظ بنجاح",
    logsFilterAll: "جميع الوحدات",
    logsStatusAll: "جميع الحالات",
    logsStatusErr: "الأخطاء فقط",
    logsStatusCache: "Cache Hit",
    logsRefresh: "تحديث",
    logsClear: "مسح السجل",
    logsEmpty: "لم يتم تسجيل أي سجلات ترجمة حتى الآن.",
    logsNote: "يسجل العميل والوحدة المُشغِّلة والمزود/النموذج وزمن الاستجابة وCache Hit والأخطاء ومقتطفات الأصل -> الترجمة (لا يتم تسجيل مفاتيح API أبداً).",
    pillTranslate: "ترجمة",
    pillTranslating: "جارٍ الترجمة...",
    pillOriginal: "الأصل",
    pillTranslated: "مترجم",
    close: "إغلاق",
    langAuto: "النظام / تلقائي",
    curEnginePrefix: "المحرك النشط: ",
    targetLangPrefix: "الهدف: ",
    noTranslationReturned: "لم تُرجع أي ترجمة — انتقل إلى تبويب السجل لعرض التفاصيل.",
    loadingLogs: "جارٍ تحميل السجل...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} ${arPlural(tr, "مترجم", "مترجم", "مترجمان", "مترجمة", "مترجماً", "مترجم")}` + (cacheHits ? ` (${cacheHits} Cache Hit)` : ""),
    hookReady: "Hook جاهز",
    hookPending: "Hook غير نشط",
    peekTip: "انقر نقراً مزدوجاً للتبديل بين الأصل / الترجمة"
  } : IS_UK ? {
    btnLabel: "ШІ-переклад",
    modalTitle: "ШІ-помічник і журнал перекладів",
    tabSettings: "Налаштування й рушій",
    tabLogs: "Журнал перекладів",
    secToggles: "Перемикачі перекладу та допомоги",
    tTitle: "Автопереклад нових заголовків розмов",
    tTitleSub: "Перекладає нові англомовні заголовки розмов у фоновому режимі (наявна історія не змінюється).",
    tStepPlan: "Живий переклад плану кроків",
    tStepPlanSub: "Автоматично перекладає англомовні пункти списку кроків у вікні розмови.",
    tFocus: "Живий переклад статусу / фокусу",
    tFocusSub: "Перекладає текст статусу активності агента в реальному часі.",
    tDetail: "Переклад міркувань і підсумків інструментів за запитом",
    tDetailSub: "Перекладає блоки міркувань лише під час розгортання та заголовки груп інструментів. Вивід інструментів НІКОЛИ не перекладається автоматично.",
    tChapter: "Переклад заголовків розділів плану",
    tChapterSub: "Створює та перекладає заголовки розділів на панелі структури розмови.",
    tSwarm: "Переклад панелі Swarm",
    tSwarmSub: "Перекладає англомовні заголовки, цілі, гілки, статуси й дописи Swarm на мобільних і вебпанелях.",
    tVoiceSummary: "Переклад підсумку дзвінка",
    tVoiceSummarySub: "Перекладає англомовний підсумок голосового дзвінка українською лише після розгортання картки дзвінка.",
    tNextPrompt: "Підказки наступного промпта",
    tNextPromptSub: "Показує згенеровані ШІ чіпи наступного промпта над полем вводу після завершення ходу.",
    tRehydrate: "Відновлення контексту після /compact",
    tRehydrateSub: "Встановлює легкий локальний PreInvocation-хук, який одноразово відновлює недавні цілі, змінені файли та відкриті завдання після /compact.",
    tLang: "Цільова мова перекладу",
    secEngine: "Канали інференсу (переклад і наступний промпт)",
    engineTabTranslate: "Рушій перекладу",
    engineTabNextPrompt: "Рушій наступного промпта",
    optInheritTranslate: "Як у рушія перекладу",
    provider: "Провайдер",
    builtinNotice: "Примітка: вбудований Antigravity викликає легку модель через локальний GetModelResponse RPC у language_server і споживає невелику частку квоти підписки Antigravity. Якщо хочете заощадити квоту, оберіть власний рушій інференсу/перекладу (OpenAI-сумісний, Gemini або Anthropic).",
    presets: "Швидкі пресети",
    baseUrl: "Base URL",
    apiKey: "API-ключ",
    apiKeySaved: "Збережено: ",
    apiKeyClear: "Очистити ключ",
    modelId: "ID моделі",
    fetchModels: "Отримати віддалені моделі",
    fetching: "Отримання...",
    saveBtn: "Зберегти налаштування",
    testBtn: "Перевірити переклад зараз",
    testPromptBtn: "Перевірити рушій промптів",
    testing: "Перевірка...",
    savedOk: "Успішно збережено",
    logsFilterAll: "Усі модулі",
    logsStatusAll: "Усі статуси",
    logsStatusErr: "Лише помилки",
    logsStatusCache: "З кешу",
    logsRefresh: "Оновити",
    logsClear: "Очистити журнал",
    logsEmpty: "Записів перекладу ще немає.",
    logsNote: "Фіксує клієнт, модуль, провайдера/модель, затримку, влучання в кеш, помилки та приклади оригінал -> переклад (API-ключі ніколи не записуються).",
    pillTranslate: "Перекласти",
    pillTranslating: "Переклад...",
    pillOriginal: "Оригінал",
    pillTranslated: "Переклад",
    close: "Закрити",
    langAuto: "Як у системі / Авто",
    curEnginePrefix: "Активний рушій: ",
    targetLangPrefix: "Мова: ",
    noTranslationReturned: "Переклад не повернуто — відкрийте вкладку журналу для деталей.",
    loadingLogs: "Завантаження журналу...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} ${ukPlural(tr, "перекладений", "перекладені", "перекладених")}` + (cacheHits ? ` (${cacheHits} з кешу)` : ""),
    hookReady: "Хук активний",
    hookPending: "Хук неактивний",
    peekTip: "Подвійний клік, щоб перемкнути оригінал / переклад"
  } : IS_HE ? {
    btnLabel: "תרגום AI",
    modalTitle: "עוזר AI ויומן תרגומים",
    tabSettings: "הגדרות ומנוע",
    tabLogs: "יומן תרגומים",
    secToggles: "מתגי תרגום ועזרה",
    tTitle: "תרגום אוטומטי של כותרות שיחה חדשות",
    tTitleSub: "מתרגם ברקע כותרות שיחה חדשות באנגלית (ההיסטוריה הקיימת אינה משתנה).",
    tStepPlan: "תרגום חי של תוכנית שלבים",
    tStepPlanSub: "מתרגם אוטומטית שלבי רשימת משימות באנגלית בתצוגת השיחה.",
    tFocus: "תרגום חי של סטטוס / מיקוד",
    tFocusSub: "מתרגם בזמן אמת את טקסט מצב הפעילות של הסוכן.",
    tDetail: "תרגום חשיבה וסיכומי כלים לפי דרישה",
    tDetailSub: "מתרגם בלוקי חשיבה רק בעת הרחבה וכותרות קבוצות כלים. פלט כלים לעולם אינו מתורגם אוטומטית.",
    tChapter: "תרגום כותרות פרקי המתאר",
    tChapterSub: "יוצר ומתרגם כותרות פרקים בחלונית מתאר השיחה.",
    tSwarm: "תרגום לוח Swarm",
    tSwarmSub: "מתרגם כותרות, מטרות, שרשורים, סטטוסים ופרסומים באנגלית בלוח Swarm בנייד ובווב.",
    tVoiceSummary: "תרגום סיכום שיחה",
    tVoiceSummarySub: "מתרגם את סיכום השיחה הקולית באנגלית לעברית לפי דרישה בעת הרחבת בועת השיחה.",
    tNextPrompt: "הצעות לפרומפט הבא",
    tNextPromptSub: "מציג הצעות המשך שנוצרו ב-AI מעל שדה הקלט לאחר סיום תור.",
    tRehydrate: "שחזור הקשר לאחר /compact",
    tRehydrateSub: "מתקין Hook מקומי קל (PreInvocation) המשחזר פעם אחת מטרות אחרונות, קבצים שנערכו ופריטים פתוחים לאחר /compact.",
    tLang: "שפת יעד לתרגום",
    secEngine: "ערוצי הסקה (תרגום ופרומפט הבא)",
    engineTabTranslate: "מנוע תרגום",
    engineTabNextPrompt: "מנוע הפרומפט הבא",
    optInheritTranslate: "לפי מנוע התרגום",
    provider: "ספק",
    builtinNotice: "הערה: Antigravity מובנה מפעיל מודל קל דרך ה-GetModelResponse RPC המקומי ב-language_server וצורך כמות קטנה ממכסת המנוי של Antigravity. אם ברצונך לשמור על המכסה, בחר מנוע הסקה/תרגום מותאם אישית (תואם OpenAI, Gemini או Anthropic).",
    presets: "הגדרות מהירות",
    baseUrl: "Base URL",
    apiKey: "מפתח API",
    apiKeySaved: "שמור: ",
    apiKeyClear: "נקה מפתח",
    modelId: "מזהה מודל",
    fetchModels: "טען מודלים מרוחקים",
    fetching: "טוען...",
    saveBtn: "שמור הגדרות",
    testBtn: "בדוק תרגום כעת",
    testPromptBtn: "בדוק מנוע פרומפטים",
    testing: "בודק...",
    savedOk: "נשמר בהצלחה",
    logsFilterAll: "כל המודולים",
    logsStatusAll: "כל הסטטוסים",
    logsStatusErr: "שגיאות בלבד",
    logsStatusCache: "מטמון",
    logsRefresh: "רענן",
    logsClear: "נקה יומן",
    logsEmpty: "טרם נרשמו יומני תרגום.",
    logsNote: "מתעד לקוח, מודול מפעיל, ספק/מודל, השהיה, פגיעות מטמון, שגיאות ודוגמאות מקור -> תרגום (לעולם אינו שומר מפתחות API).",
    pillTranslate: "תרגם",
    pillTranslating: "מתרגם...",
    pillOriginal: "מקור",
    pillTranslated: "מתורגם",
    close: "סגור",
    langAuto: "לפי המערכת / אוטומטי",
    curEnginePrefix: "מנוע פעיל: ",
    targetLangPrefix: "יעד: ",
    noTranslationReturned: "לא הוחזר תרגום — עבור ללשונית היומן לפרטים.",
    loadingLogs: "טוען יומן...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} ${hePlural(tr, "מתורגם", "מתורגמים", "מתורגמים")}` + (cacheHits ? ` (${cacheHits} במטמון)` : ""),
    hookReady: "Hook פעיל",
    hookPending: "Hook לא פעיל",
    peekTip: "לחץ לחיצה כפולה להחלפה בין מקור / תרגום"
  } : IS_MS ? {
    btnLabel: "Terjemahan AI",
    modalTitle: "Pembantu AI & Log Terjemahan",
    tabSettings: "Tetapan & Enjin",
    tabLogs: "Log Terjemahan",
    secToggles: "Togol Terjemahan & Pembantu",
    tTitle: "Auto-terjemah tajuk perbualan baharu",
    tTitleSub: "Menterjemah tajuk perbualan bahasa Inggeris yang baharu dicipta di latar belakang (sejarah sedia ada tidak berubah).",
    tStepPlan: "Terjemahan langsung pelan langkah",
    tStepPlanSub: "Menterjemah langkah senarai semak bahasa Inggeris secara automatik dalam paparan perbualan.",
    tFocus: "Terjemahan langsung status / fokus",
    tFocusSub: "Menterjemah teks status aktiviti ejen secara masa nyata.",
    tDetail: "Terjemahan pemikiran & ringkasan alat atas permintaan",
    tDetailSub: "Menterjemah blok pemikiran hanya apabila dikembangkan dan pengepala kumpulan alat. Output alat TIDAK PERNAH diterjemahkan secara automatik.",
    tChapter: "Terjemahan tajuk bab rangka",
    tChapterSub: "Menjana dan menterjemah tajuk bab bahagian dalam laci Rangka Perbualan.",
    tSwarm: "Terjemahan papan Swarm",
    tSwarmSub: "Menterjemah tajuk, matlamat, bebenang, status dan siaran bahasa Inggeris pada papan Swarm merentas papan pemuka mudah alih & web.",
    tVoiceSummary: "Terjemahan ringkasan panggilan",
    tVoiceSummarySub: "Menterjemah ringkasan panggilan suara bahasa Inggeris ke Bahasa Melayu apabila anda mengembangkan gelembung panggilan.",
    tNextPrompt: "Cip cadangan prom seterusnya",
    tNextPromptSub: "Memaparkan cip prom susulan janaan AI di atas kotak input selepas satu giliran selesai.",
    tRehydrate: "Pemulihan konteks selepas /compact",
    tRehydrateSub: "Memasang cangkuk PreInvocation setempat yang ringan untuk memulihkan matlamat terkini, fail yang disunting dan item terbuka sekali selepas /compact.",
    tLang: "Bahasa sasaran terjemahan",
    secEngine: "Saluran Inferens (Terjemahan & Prom Seterusnya)",
    engineTabTranslate: "Enjin Terjemahan",
    engineTabNextPrompt: "Enjin Prom Seterusnya",
    optInheritTranslate: "Ikut Enjin Terjemahan",
    provider: "Penyedia",
    builtinNotice: "Nota: Antigravity Terbina Dalam memanggil model ringan melalui GetModelResponse RPC setempat dalam language_server dan menggunakan sedikit kuota langganan Antigravity anda. Jika anda ingin menjimatkan kuota, pilih enjin inferens/terjemahan tersuai (serasi OpenAI, Gemini atau Anthropic).",
    presets: "Pratetap Pantas",
    baseUrl: "Base URL",
    apiKey: "Kunci API",
    apiKeySaved: "Disimpan: ",
    apiKeyClear: "Kosongkan Kunci",
    modelId: "ID Model",
    fetchModels: "Ambil Model Jauh",
    fetching: "Mengambil...",
    saveBtn: "Simpan Tetapan",
    testBtn: "Uji Terjemahan Sekarang",
    testPromptBtn: "Uji Enjin Prom",
    testing: "Menguji...",
    savedOk: "Berjaya disimpan",
    logsFilterAll: "Semua Modul",
    logsStatusAll: "Semua Status",
    logsStatusErr: "Ralat Sahaja",
    logsStatusCache: "Capaian Cache",
    logsRefresh: "Muat semula",
    logsClear: "Kosongkan Log",
    logsEmpty: "Belum ada log terjemahan direkodkan.",
    logsNote: "Merekodkan klien, modul pencetus, penyedia/model, kependaman, capaian cache, ralat dan sampel asal -> terjemahan (tidak pernah merekodkan kunci API).",
    pillTranslate: "Terjemah",
    pillTranslating: "Menterjemah...",
    pillOriginal: "Asal",
    pillTranslated: "Diterjemah",
    close: "Tutup",
    langAuto: "Ikut Sistem / Auto",
    curEnginePrefix: "Enjin aktif: ",
    targetLangPrefix: "Sasaran: ",
    noTranslationReturned: "Tiada terjemahan dikembalikan — tukar ke tab Log untuk butiran.",
    loadingLogs: "Memuatkan log...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} diterjemah` + (cacheHits ? ` (${cacheHits} daripada cache)` : ""),
    hookReady: "Hook Aktif",
    hookPending: "Hook Tidak Aktif",
    peekTip: "Dwiklik untuk togol asal / terjemahan"
  } : IS_JA ? {
    btnLabel: "AI 翻訳",
    modalTitle: "AI アシスト・翻訳ログ",
    tabSettings: "翻訳設定とエンジン",
    tabLogs: "翻訳ログ・モジュール診断",
    secToggles: "翻訳スイッチ",
    tTitle: "新規会話タイトル自動翻訳",
    tTitleSub: "新規作成された英語の会話タイトルを自動翻訳します（既存の履歴は変更しません）。",
    tStepPlan: "ステップ計画のリアルタイム翻訳",
    tStepPlanSub: "会話内の英語チェックリストステップを自動翻訳します。",
    tFocus: "実行中ステータスの翻訳",
    tFocusSub: "エージェントの現在の作業ステータスを自動翻訳します。",
    tDetail: "思考・ツール見出しの展開時翻訳",
    tDetailSub: "思考ブロックは展開時のみ翻訳。ツール実行結果は自動翻訳しません。",
    tChapter: "アウトライン章タイトル自動翻訳",
    tChapterSub: "会話アウトラインドロワーのセクション見出しを自動生成・翻訳します。",
    tSwarm: "スウォーム画面の翻訳",
    tSwarmSub: "スウォームボードの英語タイトル・目標・スレッド・状況・ボード投稿を翻訳します。",
    tVoiceSummary: "通話要約の翻訳",
    tVoiceSummarySub: "音声通話バブルを展開した時に、英語の通話要約を日本語にオンデマンド翻訳します。",
    tNextPrompt: "次のプロンプト提案チップ",
    tNextPromptSub: "応答完了後に入力欄の上に次の質問・指示候補を表示します。",
    tRehydrate: "圧縮後のコンテキスト再注入",
    tRehydrateSub: "/compact 後に直近の要件・変更ファイル・未完了項目を1回だけ自動補完するローカルフックを有効にします。",
    tLang: "翻訳先言語",
    secEngine: "推論チャンネル (翻訳 / プロンプト提案)",
    engineTabTranslate: "翻訳エンジン",
    engineTabNextPrompt: "プロンプト提案エンジン",
    optInheritTranslate: "翻訳エンジンに追従",
    provider: "プロバイダー",
    builtinNotice: "注意：Antigravity 内蔵エンジンはローカル language_server の GetModelResponse RPC を通じて軽量モデルを呼び出し、Antigravity サブスクリプション枠を少量消費します。枠消費やアカウントリスクが気になる場合は、OpenAI 互換・Gemini・Anthropic などのカスタム推論／翻訳エンジンをご利用ください。",
    presets: "プリセット",
    baseUrl: "Base URL",
    apiKey: "API キー",
    apiKeySaved: "保存済み: ",
    apiKeyClear: "キーを削除",
    modelId: "モデル ID",
    fetchModels: "モデル一覧を取得",
    fetching: "取得中...",
    saveBtn: "設定を保存",
    testBtn: "翻訳テスト",
    testPromptBtn: "提案エンジンをテスト",
    testing: "テスト中...",
    savedOk: "保存しました",
    logsFilterAll: "すべて",
    logsStatusAll: "すべての状態",
    logsStatusErr: "エラーのみ",
    logsStatusCache: "キャッシュのみ",
    logsRefresh: "更新",
    logsClear: "ログ消去",
    logsEmpty: "翻訳ログはまだありません。",
    logsNote: "クライアント・発火モジュール・モデル・所要時間・キャッシュ・サンプルを記録します（APIキーは記録しません）。",
    pillTranslate: "翻訳",
    pillTranslating: "翻訳中...",
    pillOriginal: "原文",
    pillTranslated: "訳文",
    close: "閉じる",
    langAuto: "システムに従う / 自動",
    curEnginePrefix: "現在のエンジン：",
    targetLangPrefix: "翻訳先：",
    noTranslationReturned: "訳文が返されませんでした。「ログ」タブで詳細を確認してください。",
    loadingLogs: "ログを読み込み中...",
    logMetaTr: (tr, req, cacheHits) => `訳 ${tr}/${req}` + (cacheHits ? ` (キャッシュ ${cacheHits})` : ""),
    hookReady: "フック有効",
    hookPending: "フック未登録",
    peekTip: "ダブルクリックで原文・訳文を切替"
  } : IS_ZH_HANT ? {
    btnLabel: "AI 翻譯",
    modalTitle: "AI 輔助與翻譯日誌",
    tabSettings: "翻譯設定與引擎",
    tabLogs: "翻譯日誌與觸發模組",
    secToggles: "翻譯開關",
    tTitle: "自動翻譯新對話標題",
    tTitleSub: "僅翻譯開啟後新建的英文對話標題，不改寫既有歷史標題。",
    tStepPlan: "步驟計畫即時翻譯",
    tStepPlanSub: "自動翻譯對話中顯示的英文步驟計畫清單。",
    tFocus: "即時焦點與狀態翻譯",
    tFocusSub: "即時翻譯智慧體目前正在執行的英文狀態文案。",
    tDetail: "展開思考過程時自動翻譯",
    tDetailSub: "僅在手動展開思考過程時按需翻譯，並翻譯工具步驟標題；命令輸出與檔案內容永不翻譯。",
    tChapter: "大綱章節標題自動翻譯",
    tChapterSub: "在右側對話大綱抽屜中自動產生並翻譯階段章節標題。",
    tSwarm: "蜂群介面翻譯",
    tSwarmSub: "開啟蜂群看板時將英文標題、目標、工作流主題、狀態與協作板訊息翻譯為繁體中文。",
    tVoiceSummary: "通話摘要翻譯",
    tVoiceSummarySub: "展開語音通話氣泡時，將英文通話摘要按需翻譯為繁體中文。",
    tNextPrompt: "下一步提示詞建議氣泡",
    tNextPromptSub: "每輪對話完成後在輸入框上方顯示快捷後續指令建議。",
    tRehydrate: "壓縮後自動補回關鍵記憶",
    tRehydrateSub: "執行 /compact 後自動補回近期目標、改動檔案與未完成項（由本機 Hook 自動完成）。",
    tLang: "目標翻譯語言",
    secEngine: "模型推理通道",
    engineTabTranslate: "翻譯推理通道",
    engineTabNextPrompt: "提示詞建議通道",
    optInheritTranslate: "跟隨翻譯通道",
    provider: "服務商",
    builtinNotice: "說明：Antigravity 內建引擎透過本機 language_server 的 GetModelResponse RPC 呼叫輕量模型執行翻譯／推理，會消耗少量 Antigravity 訂閱額度。如果您擔心額度或帳號風控風險，建議選擇 OpenAI 相容、Gemini 或 Anthropic 等自訂推理／翻譯引擎。",
    presets: "常用預設",
    baseUrl: "Base URL",
    apiKey: "API Key",
    apiKeySaved: "已儲存：",
    apiKeyClear: "清除密鑰",
    modelId: "模型 ID",
    fetchModels: "取得可用模型",
    fetching: "取得中...",
    saveBtn: "儲存設定",
    testBtn: "立即測試翻譯",
    testPromptBtn: "測試建議通道",
    testing: "測試中...",
    savedOk: "設定已儲存並立即生效",
    logsFilterAll: "全部模組",
    logsStatusAll: "全部狀態",
    logsStatusErr: "僅錯誤",
    logsStatusCache: "僅快取命中",
    logsRefresh: "重新整理",
    logsClear: "清空日誌",
    logsEmpty: "暫無翻譯日誌記錄。",
    logsNote: "記錄每次翻譯的來源端、觸發模組、模型通道、耗時、快取命中與原文譯文樣本（絕不記錄 API Key）。",
    pillTranslate: "翻譯",
    pillTranslating: "翻譯中…",
    pillOriginal: "原文",
    pillTranslated: "看譯文",
    close: "關閉",
    langAuto: "跟隨系統 / 自動",
    curEnginePrefix: "目前引擎：",
    targetLangPrefix: "目標語言：",
    noTranslationReturned: "未傳回譯文，請切到「翻譯日誌」查看詳細原因。",
    loadingLogs: "正在載入日誌...",
    logMetaTr: (tr, req, cacheHits) => `譯 ${tr}/${req}` + (cacheHits ? ` (快取 ${cacheHits})` : ""),
    hookReady: "Hook 已就緒",
    hookPending: "Hook 未註冊",
    peekTip: "雙擊切換原文 / 譯文"
  } : {
    btnLabel: "AI 翻译",
    modalTitle: "AI 辅助与翻译日志",
    tabSettings: "翻译设置与引擎",
    tabLogs: "翻译日志与触发模块",
    secToggles: "翻译与智能辅助",
    tTitle: "自动翻译新对话标题",
    tTitleSub: "仅翻译开启后新建的英文对话标题，不改写已有历史标题。",
    tStepPlan: "步骤计划实时翻译",
    tStepPlanSub: "自动翻译对话视图中的英文步骤计划列表。",
    tFocus: "实时焦点 / 执行状态翻译",
    tFocusSub: "实时翻译智能体当前正在运行的英文状态文案。",
    tDetail: "展开思考过程时自动翻译",
    tDetailSub: "仅在手动展开思考过程时按需翻译，并翻译工具步骤标题；命令输出与文件内容永不翻译。",
    tChapter: "对话大纲章节标题翻译",
    tChapterSub: "在右侧「第 X/Y 轮」大纲抽屉中自动生成并翻译阶段章节标题。",
    tSwarm: "蜂群界面翻译",
    tSwarmSub: "打开蜂群看板时将英文标题、目标、工作流主题、状态与协作板消息翻译为简体中文。",
    tVoiceSummary: "通话摘要翻译",
    tVoiceSummarySub: "展开语音通话气泡时，将英文通话摘要按需翻译为简体中文。",
    tNextPrompt: "下一步提示词建议气泡",
    tNextPromptSub: "每轮对话完成后在输入框上方挂载快捷追问与后续指令建议。",
    tRehydrate: "压缩后自动补回关键记忆",
    tRehydrateSub: "执行 /compact 后自动补回近期目标、改动文件与未完成项（由本机 Hook 自动完成）。",
    tLang: "目标翻译语言",
    secEngine: "模型推理通道",
    engineTabTranslate: "翻译推理通道",
    engineTabNextPrompt: "提示词建议通道",
    optInheritTranslate: "跟随翻译通道",
    provider: "服务商",
    builtinNotice: "说明：Antigravity 内置引擎通过本地 language_server 的 GetModelResponse RPC 调用轻量模型执行翻译/推理，会消耗少量 Antigravity 订阅额度。如果您担心额度或账号风控风险，建议选择 OpenAI 兼容、Gemini 或 Anthropic 等自定义推理/翻译引擎。",
    presets: "常用预设",
    baseUrl: "Base URL",
    apiKey: "API Key",
    apiKeySaved: "已保存：",
    apiKeyClear: "清除密钥",
    modelId: "模型 ID",
    fetchModels: "获取可用模型",
    fetching: "获取中...",
    saveBtn: "保存配置",
    testBtn: "立即测试翻译",
    testPromptBtn: "测试建议通道",
    testing: "测试中...",
    savedOk: "配置已保存并立即生效",
    logsFilterAll: "全部模块",
    logsStatusAll: "全部状态",
    logsStatusErr: "仅错误",
    logsStatusCache: "仅缓存命中",
    logsRefresh: "刷新",
    logsClear: "清空日志",
    logsEmpty: "暂无翻译日志记录。",
    logsNote: "记录每次翻译的来源端、触发模块、模型通道、耗时、缓存命中与原文译文样本（绝不记录 API Key）。",
    pillTranslate: "翻译",
    pillTranslating: "翻译中…",
    pillOriginal: "原文",
    pillTranslated: "看译文",
    close: "关闭",
    langAuto: "跟随系统 / 自动",
    curEnginePrefix: "当前引擎：",
    targetLangPrefix: "目标语言：",
    noTranslationReturned: "未返回译文，请切到「翻译日志」查看详细原因。",
    loadingLogs: "正在加载日志...",
    logMetaTr: (tr, req, cacheHits) => `译 ${tr}/${req}` + (cacheHits ? ` (缓存 ${cacheHits})` : ""),
    hookReady: "Hook 已就绪",
    hookPending: "Hook 未注册",
    peekTip: "双击切换原文 / 译文"
  };

  const state = {
    loaded: false,
    status: null,
    engineSchemaVersion: 2,
    prefs: {
      titleTranslateEnabled: false,
      titleTranslateLang: "",
      stepPlanTranslateEnabled: false,
      focusTranslateEnabled: false,
      stepDetailTranslateEnabled: false,
      chapterTitleTranslateEnabled: false,
      swarmTranslateEnabled: false,
      voiceSummaryTranslateEnabled: false,
      nextPromptEnabled: false,
      postCompactRehydrateEnabled: false,
      engineMode: "",
      customBaseUrl: "",
      customModel: "",
      translateEngineMode: "",
      translateCustomBaseUrl: "",
      translateCustomModel: ""
    },
    resolvedLang: UI_LANG === "zh" ? "zh-Hans" : UI_LANG,
    providers: [],
    available: false,
    usingCustomEngine: false,
    hasCustomApiKey: false,
    maskedApiKey: "",
    savedKeySlots: {},
    providerProfiles: {},
    translateProviderProfiles: {},
    slotProfiles: {},
    modelName: "",
    translateAvailable: false,
    translateUsingCustomEngine: false,
    translateHasCustomApiKey: false,
    translateMaskedApiKey: "",
    translateModelName: "",
    engineTarget: "assist",
    translateSubtab: "settings",
    cache: new Map(), // key = normKind + "|" + lang + "|" + orig -> translated
    inFlight: new Set(),
    failedUntil: new Map(),
    inlineQueues: new Map(), // bucketKey = module|kind -> Map(orig -> Set(entry))
    blockQueues: new Map(),  // bucketKey = module|kind -> Map(origSerialized -> Set(blockEntry))
    inlineTimer: null,
    thoughtStates: new WeakMap(), // containerEl -> { origSig, showingTr, ... }
    thoughtPanels: new Set(),     // iterable Set of active thought panels for instant restore on toggle OFF
    textOrigMap: new WeakMap(),   // TextNode -> { orig, origRaw, tr, kind, hadTitle, prevTitle }
    translatedTextNodes: new Set(), // iterable Set of translated text nodes for instant restore on toggle OFF
    blockOrigMap: new WeakMap(),  // Element -> { origNodes, origSerialized, tr, kind, hadTitle, prevTitle, origPlainText, appliedTextContent }
    translatedBlocks: new Set(),  // iterable Set of placeholder-translated prose blocks
    userExpandedTriggers: new WeakSet(), // thinking triggers explicitly clicked by the user
    lastUserActivityAt: Date.now(),
    modalOpen: false,
    activeTab: "settings",
    logModuleFilter: "",
    logStatusFilter: "",
    remoteModels: []
  };

  function getActiveCascadeId() {
    const m = location.pathname.match(/\/c\/([0-9a-fA-F-]{8,64})/);
    return m ? m[1] : "";
  }

  function effectiveTargetLang() {
    const explicit = (state.prefs.titleTranslateLang || "").trim();
    if (explicit) return explicit;
    if (state.resolvedLang) return state.resolvedLang;
    if (UI_LANG === "zh") return "zh-Hans";
    return UI_LANG;
  }

  function isEnglishTarget(lang) {
    const l = String(lang || "").toLowerCase();
    return l === "en" || l.startsWith("en-");
  }

  const RE_GLUE_WORDS = /\b(?:the|and|for|with|from|into|that|this|when|while|after|before|should|would|could|have|has|had|been|being|are|was|were|will|check|verify|update|fix|build|test|read|write|create|delete|remove|add|run|running|waiting|completed|failed|analyzing|inspecting|searching|loading|fetching|generating|configuring|deploying|refactoring|implementing|comprehensive|summary|guide|report|plan)\b/i;
  const RE_SHELL_QUOTED = /"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'/g;
  const RE_SHELL_ENV = /^[A-Za-z_][A-Za-z0-9_]*=\S*$/;
  const RE_SHELL_FLAG = /(?:^|\s)--?[A-Za-z0-9][A-Za-z0-9_-]*(?:=\S*)?/;
  const RE_SHELL_CHAIN = /(?:\s\|\s|\s&&\s|\s\|\|\s|;\s|\s2>&1|\s>>?\s|\$\(|\$\{)/;
  const RE_SHELL_PATH_URL = /(?:^|\s)(?:\.\.?\/|~\/|\/[A-Za-z0-9_.\-/]+|https?:\/\/\S+|:[0-9]{2,5}\b)/;
  const RE_PROSE_GLUE_TOKEN = /^(?:the|and|is|are|was|were|that|this|should|would|could|will|into|from|with|for|before|after|when|while|your|our|their|about|because|please|ensure|make|sure)$/;
  const UNAMBIGUOUS_SHELL_CMDS = new Set([
    "git", "gh", "curl", "wget", "npm", "npx", "pnpm", "yarn", "bun", "node", "deno",
    "gofmt", "golangci-lint", "cargo", "rustc", "rustup", "python", "python3", "pip", "pip3", "uv", "pytest", "poetry",
    "docker", "docker-compose", "podman", "kubectl", "helm", "terraform", "aws", "gcloud", "az",
    "brew", "apt", "apt-get", "yum", "dnf", "pacman", "systemctl", "launchctl", "journalctl",
    "ssh", "scp", "rsync", "sftp", "lsof", "netstat", "ss", "ps", "pgrep", "pkill", "killall",
    "rg", "grep", "egrep", "fgrep", "ag", "fd", "ls", "ll", "cd", "pwd", "cp", "mv", "rm",
    "mkdir", "rmdir", "chmod", "chown", "ln", "wc", "uniq", "tr", "sed", "awk", "xargs", "tee", "jq", "yq",
    "tar", "gzip", "gunzip", "unzip", "zip", "sh", "bash", "zsh", "fish", "sudo", "nohup",
    "cmake", "ninja", "bazel", "gradle", "mvn", "xcodebuild", "swift", "swiftc", "xcrun", "simctl", "adb", "fastlane",
    "sqlite3", "psql", "mysql", "redis-cli", "mongosh", "openssl", "ssh-keygen", "base64", "shasum", "sha256sum", "md5",
    "printf", "uname", "whoami", "whereis", "hostname", "ifconfig", "dig", "nslookup", "nc", "ncat", "socat", "httpie",
    "tsc", "eslint", "prettier", "vite", "webpack", "esbuild", "playwright", "vitest", "jest", "mocha", "cypress", "mgy"
  ]);
  const AMBIGUOUS_SHELL_CMDS = new Set([
    "go", "make", "find", "open", "cat", "head", "tail", "sort", "cut", "diff", "kill", "time", "watch", "test",
    "set", "echo", "export", "source", "patch", "date", "touch", "less", "more", "read", "wait", "sleep", "which", "ping", "env"
  ]);
  const GO_SUBCMDS = new Set([
    "build", "test", "run", "mod", "get", "vet", "fmt", "install", "tool", "env", "version", "generate", "work", "clean", "doc", "list"
  ]);

  function looksLikeShellCommand(raw) {
    let s = String(raw || "").trim();
    if (!s || !/[ \t]/.test(s) || s.includes("\n\n") || /\[\[MGY_\d+\]\]/.test(s)) return false;
    if (s.startsWith("$ ") || s.startsWith("% ")) s = s.slice(2).trim();
    const unquoted = s.replace(RE_SHELL_QUOTED, " ");
    const fields = unquoted.trim().split(/\s+/).filter(Boolean);
    if (fields.length < 2) return false;
    let glueCount = 0;
    for (let i = 0; i < fields.length; i++) {
      const tok = fields[i].toLowerCase().replace(/^[.,;:!?()[\]{}]+|[.,;:!?()[\]{}]+$/g, "");
      if (RE_PROSE_GLUE_TOKEN.test(tok)) glueCount++;
    }
    const hasFlag = RE_SHELL_FLAG.test(unquoted);
    const hasChain = RE_SHELL_CHAIN.test(unquoted);
    const hasPath = RE_SHELL_PATH_URL.test(unquoted);
    if ((unquoted.includes(". ") || (unquoted.trim().endsWith(".") && !hasChain && !hasFlag)) && glueCount >= 2) {
      return false;
    }
    let idx = 0;
    let hadEnv = false;
    while (idx < fields.length && RE_SHELL_ENV.test(fields[idx])) {
      hadEnv = true;
      idx++;
    }
    if (idx >= fields.length) return hadEnv;
    const cmd = fields[idx];
    if (cmd.startsWith("./") || cmd.startsWith("../") || cmd.startsWith("/") || cmd.startsWith("~/")) {
      return glueCount <= 1;
    }
    if (UNAMBIGUOUS_SHELL_CMDS.has(cmd)) {
      if (glueCount >= 3 && !hasFlag && !hasChain && !hasPath) return false;
      return true;
    }
    if (AMBIGUOUS_SHELL_CMDS.has(cmd)) {
      if (cmd === "go" && idx + 1 < fields.length && GO_SUBCMDS.has(fields[idx + 1]) && glueCount <= 1) return true;
      if ((hasFlag || hasChain || hasPath || hadEnv || (cmd === "export" && idx + 1 < fields.length && fields[idx + 1].includes("="))) && glueCount <= 1) {
        return true;
      }
      return false;
    }
    if (hasChain && (hasFlag || hasPath || hadEnv) && glueCount <= 1) return true;
    return false;
  }

  function stripNonProseTokens(raw) {
    return String(raw || "")
      .replace(/\[\[MGY_\d+\]\]/g, " ")
      .replace(/`[^`]*`/g, " ")
      .replace(/\]\((?:https?:|file:|\/)[^)\s]*\)/gi, "]")
      .replace(/\b(?:https?|file):\/\/[^\s<>)"']+/gi, " ")
      .replace(/(?:^|[\s(])(?:\/[\w.+\-]+){2,}/g, " ")
      .replace(/\b[\w.+\-]+\.(?:tsx?|jsx?|go|swift|py|rs|md|json|ya?ml|css|scss|html|sh|sql|proto|pb|xcstrings|toml|lock|mjs|cjs|vue|svelte|kt|java|c|cpp|h|hpp)\b/gi, " ")
      .replace(/\b(?:[a-z]+[A-Z]\w*|\w+_\w+)\b/g, " ")
      .trim();
  }

  function needsTranslation(raw, targetLang) {
    const t = String(raw || "").trim();
    if (!t || t.length < 4 || t.length > 2400) return false;
    if (isEnglishTarget(targetLang)) return false;
    if ((t.startsWith("{") && t.endsWith("}")) || (t.startsWith("[") && t.endsWith("]"))) return false;
    if (!t.includes(" ") && (t.startsWith("/") || t.includes("/Users/") || t.includes("C:\\") || /[._/:\\]/.test(t))) return false;
    if (looksLikeShellCommand(t)) return false;

    const prose = stripNonProseTokens(t);
    if (!prose) return false;

    let han = 0, kana = 0, hangul = 0, cyrillic = 0, thai = 0, arabic = 0, hebrew = 0, latin = 0;
    for (let i = 0; i < prose.length; i++) {
      const c = prose.charCodeAt(i);
      if ((c >= 0x4e00 && c <= 0x9fff) || (c >= 0x3400 && c <= 0x4dbf)) han++;
      else if (c >= 0x3040 && c <= 0x30ff) kana++;
      else if ((c >= 0xac00 && c <= 0xd7a3) || (c >= 0x1100 && c <= 0x11ff) || (c >= 0x3130 && c <= 0x318f)) hangul++;
      else if (c >= 0x0400 && c <= 0x04ff) cyrillic++;
      else if (c >= 0x0e00 && c <= 0x0e7f) thai++;
      else if (c >= 0x0600 && c <= 0x06ff) arabic++;
      else if (c >= 0x0590 && c <= 0x05ff) hebrew++;
      else if ((c >= 65 && c <= 90) || (c >= 97 && c <= 122)) latin++;
    }
    const base = String(targetLang || "").toLowerCase().replace(/_/g, "-").split("-")[0];
    if (base === "zh") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 2 || thai >= 2 || arabic >= 2 || hebrew >= 2) return true;
      if (han > 0 && han * 3 >= (han + latin)) return false;
      if (han >= 2 && !RE_GLUE_WORDS.test(prose)) return false;
      return latin >= 4;
    }
    if (base === "ja") {
      if (hangul >= 2 || cyrillic >= 2 || thai >= 2 || arabic >= 2 || hebrew >= 2) return true;
      if (kana >= 2 && (kana + han) * 3 >= (kana + han + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "ko") {
      if (kana >= 2 || cyrillic >= 2 || thai >= 2 || arabic >= 2 || hebrew >= 2) return true;
      if (hangul >= 2 && hangul * 3 >= (hangul + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "ru" || base === "uk") {
      if (kana >= 2 || hangul >= 2 || thai >= 2 || arabic >= 2 || hebrew >= 2) return true;
      if (cyrillic >= 2 && cyrillic * 3 >= (cyrillic + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "th") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 2 || arabic >= 2 || hebrew >= 2) return true;
      if (thai >= 2 && thai * 3 >= (thai + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "ar") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 2 || thai >= 2 || hebrew >= 2) return true;
      if (arabic >= 2 && arabic * 3 >= (arabic + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "he" || base === "iw") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 2 || thai >= 2 || arabic >= 2) return true;
      if (hebrew >= 2 && hebrew * 3 >= (hebrew + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    return latin >= 4 || han >= 2 || kana >= 2 || hangul >= 2 || cyrillic >= 2 || thai >= 2 || arabic >= 2 || hebrew >= 2;
  }

  function isInsideProtectedTag(node) {
    let el = node && node.nodeType === 1 ? node : (node ? node.parentElement : null);
    while (el) {
      const tag = el.tagName;
      if (tag === "PRE" || tag === "CODE" || tag === "TEXTAREA" || tag === "INPUT" || tag === "SCRIPT" || tag === "STYLE") {
        return true;
      }
      if (el.isContentEditable || el.getAttribute("data-mgy-ai-ui") === "1") return true;
      el = el.parentElement;
    }
    return false;
  }

  const MAX_CACHE_ENTRIES = 3000;
  const FAIL_BACKOFF_MS = 10 * 60 * 1000;
  const NETWORK_FAIL_BACKOFF_MS = 5 * 60 * 1000;

  function pruneFailedUntil(now) {
    const tsNow = typeof now === "number" ? now : Date.now();
    for (const [fk, ts] of state.failedUntil.entries()) {
      if (ts <= tsNow) state.failedUntil.delete(fk);
    }
    while (state.failedUntil.size > 500) {
      const oldest = state.failedUntil.keys().next().value;
      if (oldest === undefined) break;
      state.failedUntil.delete(oldest);
    }
  }

  function recordFailedUntil(ck, ttlMs) {
    if (!ck) return;
    const now = Date.now();
    if (state.failedUntil.has(ck)) state.failedUntil.delete(ck);
    state.failedUntil.set(ck, now + ttlMs);
    if (state.failedUntil.size > 500) {
      pruneFailedUntil(now);
    }
  }

  function pruneDetachedDomTracking() {
    for (const node of Array.from(state.translatedTextNodes)) {
      if (!node || !node.isConnected) {
        state.translatedTextNodes.delete(node);
      }
    }
    for (const blk of Array.from(state.translatedBlocks)) {
      if (!blk || !blk.isConnected) {
        state.translatedBlocks.delete(blk);
      }
    }
    for (const panelEl of Array.from(state.thoughtPanels)) {
      if (!panelEl || !panelEl.isConnected) {
        const st = state.thoughtStates.get(panelEl);
        if (st) {
          if (st.sealedTimer) { clearTimeout(st.sealedTimer); st.sealedTimer = null; }
          if (st.tailTimer) { clearTimeout(st.tailTimer); st.tailTimer = null; }
        }
        state.thoughtPanels.delete(panelEl);
      }
    }
    if (state.failedUntil.size > 0) {
      pruneFailedUntil(Date.now());
    }
  }

  function setCache(key, val) {
    if (state.cache.has(key)) state.cache.delete(key);
    state.cache.set(key, val);
    while (state.cache.size > MAX_CACHE_ENTRIES) {
      const oldest = state.cache.keys().next().value;
      state.cache.delete(oldest);
    }
    if (state.failedUntil.size > 500) {
      pruneFailedUntil(Date.now());
    }
  }

  function normalizeCacheKind(kind) {
    const k = String(kind || "").toLowerCase().trim();
    if (!k || k === "detail" || k === "prose" || k === "manual_reply" || k === "tool_title" || k === "thought" || k === "artifact" || k === "focus" || k === "subagent" || k === "task" || k === "title") {
      return "text";
    }
    return k;
  }

  function getCacheKey(kind, lang, text) {
    return normalizeCacheKind(kind) + "|" + String(lang || "").toLowerCase() + "|" + text;
  }

  function isDomTranslationActive() {
    if (!state.loaded || IS_EN || !state.translateAvailable) return false;
    if (isEnglishTarget(effectiveTargetLang())) return false;
    return !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled);
  }

  function isKindEnabled(kind) {
    if (!state.loaded || IS_EN || !state.translateAvailable || isEnglishTarget(effectiveTargetLang())) return false;
    const k = String(kind || "").toLowerCase().trim();
    if (k === "step_plan") return !!state.prefs.stepPlanTranslateEnabled;
    if (k === "focus") return !!(state.prefs.focusTranslateEnabled || state.prefs.stepDetailTranslateEnabled);
    if (k === "tool_title") return !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled);
    if (k === "thought" || k === "artifact") return !!state.prefs.stepDetailTranslateEnabled;
    if (k === "voice_summary") return !!state.prefs.voiceSummaryTranslateEnabled;
    if (k === "title" || k === "task") return !!(state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled);
    if (k === "subagent") {
      return !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled);
    }
    // Agent reply final prose is never auto-translated.
    return false;
  }

  function restoreDisabledTranslations(forceAll) {
    // 1. Restore plain inline text nodes whose translation category is now disabled
    for (const node of Array.from(state.translatedTextNodes)) {
      if (!node || !node.isConnected) {
        state.translatedTextNodes.delete(node);
        continue;
      }
      const rec = state.textOrigMap.get(node);
      if (!rec) {
        state.translatedTextNodes.delete(node);
        continue;
      }
      if (forceAll || !isKindEnabled(rec.kind)) {
        if (node.nodeValue === rec.tr) {
          node.nodeValue = rec.origRaw;
        }
        const parent = node.parentElement;
        if (parent && !rec.hadTitle && parent.title === rec.orig) {
          parent.removeAttribute("title");
        }
        state.textOrigMap.delete(node);
        state.translatedTextNodes.delete(node);
      }
    }

    // 2. Restore placeholder-serialized prose blocks losslessly to their exact original DOM childNodes
    for (const blk of Array.from(state.translatedBlocks)) {
      if (!blk || !blk.isConnected) {
        state.translatedBlocks.delete(blk);
        continue;
      }
      const rec = state.blockOrigMap.get(blk);
      if (!rec) {
        state.translatedBlocks.delete(blk);
        continue;
      }
      if (forceAll || !isKindEnabled(rec.kind)) {
        if (blk.textContent === rec.appliedTextContent && Array.isArray(rec.origNodes) && rec.origNodes.length) {
          const frag = document.createDocumentFragment();
          for (let i = 0; i < rec.origNodes.length; i++) {
            frag.appendChild(rec.origNodes[i]);
          }
          while (blk.firstChild) blk.removeChild(blk.firstChild);
          blk.appendChild(frag);
        }
        if (!rec.hadTitle && blk.title === rec.origPlainText) {
          blk.removeAttribute("title");
        } else if (rec.hadTitle) {
          blk.title = rec.prevTitle || "";
        }
        state.blockOrigMap.delete(blk);
        state.translatedBlocks.delete(blk);
      }
    }

    // 3. Restore expanded thought panels immediately when stepDetailTranslateEnabled turns off
    for (const panelEl of Array.from(state.thoughtPanels)) {
      if (!panelEl || !panelEl.isConnected) {
        state.thoughtPanels.delete(panelEl);
        continue;
      }
      const st = state.thoughtStates.get(panelEl);
      if (!st) {
        state.thoughtPanels.delete(panelEl);
        continue;
      }
      if (forceAll || !isKindEnabled("thought")) {
        if (st.sealedTimer) { clearTimeout(st.sealedTimer); st.sealedTimer = null; }
        if (st.tailTimer) { clearTimeout(st.tailTimer); st.tailTimer = null; }
        st.showingTr = false;
        const sourceRoot = panelEl.firstElementChild;
        const trBody = panelEl.querySelector(':scope > [data-mgy-thought-body="1"]');
        if (sourceRoot && sourceRoot.getAttribute("data-mgy-ai-ui") !== "1") {
          sourceRoot.style.display = "";
        }
        if (trBody) {
          trBody.style.display = "none";
        }
      }
    }

    // 4. Prune pending queued batches for disabled kinds
    if (forceAll) {
      state.inlineQueues.clear();
      state.blockQueues.clear();
      if (state.inlineTimer) { clearTimeout(state.inlineTimer); state.inlineTimer = null; }
    } else {
      for (const bucketKey of Array.from(state.inlineQueues.keys())) {
        const k = bucketKey.split("|")[1];
        if (!isKindEnabled(k)) state.inlineQueues.delete(bucketKey);
      }
      for (const bucketKey of Array.from(state.blockQueues.keys())) {
        const k = bucketKey.split("|")[1];
        if (!isKindEnabled(k)) state.blockQueues.delete(bucketKey);
      }
    }
  }

  let syncTranslationObserver = () => {};

  async function loadPrefs() {
    try {
      const t0 = Date.now();
      const res = await fetch("/gateway/ai-assist/prefs", { credentials: "same-origin", headers: aiAssistHeaders });
      if (!res.ok) return;
      const dateHdr = res.headers.get("Date");
      if (dateHdr) {
        const srvMs = Date.parse(dateHdr);
        const now = Date.now();
        if (Number.isFinite(srvMs)) {
          const halfRtt = Math.min(2000, Math.max(0, (now - t0) / 2));
          const diff = (srvMs + halfRtt) - now;
          window.__MGY_CLOCK_OFFSET_MS__ = Math.abs(diff) > 1500 ? Math.round(diff) : 0;
        }
      }
      const data = await res.json();
      const prevLang = effectiveTargetLang();
      applyStatusPayload(data);
      state.loaded = true;
      updateFooterButtonDot();
      restoreDisabledTranslations(prevLang !== effectiveTargetLang());
      syncTranslationObserver();
      if (isDomTranslationActive()) {
        scheduleDomScan();
      }
      maybeKickTitleSync();
    } catch (_) {}
  }

  const aiAssistHeaders = { "X-MGY-AI-Assist-Capabilities": "translation-providers-v1" };

  function applyStatusPayload(data) {
    if (!data || typeof data !== "object") return;
    state.status = data;
    state.engineSchemaVersion = Number(data.engineSchemaVersion || 1);
    if (data.prefs && typeof data.prefs === "object") {
      state.prefs = Object.assign({}, state.prefs, {
        translateEngineMode: "", translateCustomBaseUrl: "", translateCustomModel: ""
      }, data.prefs);
    }
    state.resolvedLang = data.resolvedLang || state.resolvedLang;
    state.providers = Array.isArray(data.providers) ? data.providers : state.providers;
    state.available = Boolean(data.available);
    state.usingCustomEngine = !!data.usingCustomEngine;
    state.hasCustomApiKey = !!data.hasCustomApiKey;
    state.maskedApiKey = data.maskedApiKey || "";
    state.savedKeySlots = (data.savedKeySlots && typeof data.savedKeySlots === "object") ? data.savedKeySlots : {};
    state.providerProfiles = (data.providerProfiles && typeof data.providerProfiles === "object") ? data.providerProfiles : {};
    state.translateProviderProfiles = (data.translateProviderProfiles && typeof data.translateProviderProfiles === "object") ? data.translateProviderProfiles : {};
    state.slotProfiles = (data.slotProfiles && typeof data.slotProfiles === "object") ? data.slotProfiles : {};
    state.modelName = data.modelName || data.modelId || "";
    const hasV2Tr = typeof data.translateAvailable === "boolean";
    state.translateAvailable = hasV2Tr ? !!data.translateAvailable : state.available;
    state.translateUsingCustomEngine = hasV2Tr ? !!data.translateUsingCustomEngine : state.usingCustomEngine;
    state.translateHasCustomApiKey = hasV2Tr ? !!data.translateHasCustomApiKey : state.hasCustomApiKey;
    state.translateMaskedApiKey = hasV2Tr ? (data.translateMaskedApiKey || "") : state.maskedApiKey;
    state.translateModelName = hasV2Tr ? (data.translateModelName || data.translateModelId || state.modelName) : state.modelName;
  }

  let lastTitleKickAt = 0;
  let lastSeenCascadeId = "";
  let newConvoKickTimers = [];

  function maybeKickTitleSync(force) {
    if (IS_EN || !state.translateAvailable || !state.prefs.titleTranslateEnabled) return;
    const now = Date.now();
    if (!force && now - lastTitleKickAt < 45000) return;
    lastTitleKickAt = now;
    // Desktop Web receives updates via gRPC-Web / StreamAgentStateUpdates instead of polling
    // GetAllCascadeTrajectories JSON; trigger the gateway RPC directly so gateway.title_auto
    // picks up newly created Desktop conversations promptly.
    fetch("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", {
      method: "POST",
      credentials: "same-origin",
      headers: {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1"
      },
      body: "{}"
    }).catch(() => {});
  }

  function checkCascadeNavigationForTitleSync() {
    const cid = getActiveCascadeId();
    if (!cid || cid === lastSeenCascadeId) return;
    lastSeenCascadeId = cid;
    pruneDetachedDomTracking();
    newConvoKickTimers.forEach((t) => clearTimeout(t));
    newConvoKickTimers = [];
    if (IS_EN || !state.translateAvailable || !state.prefs.titleTranslateEnabled) return;
    // Antigravity generates the initial English title a few seconds after the first message;
    // kick title sync shortly after entering a conversation so new titles translate promptly.
    newConvoKickTimers.push(setTimeout(() => maybeKickTitleSync(true), 4500));
    newConvoKickTimers.push(setTimeout(() => maybeKickTitleSync(true), 14000));
  }

  async function callTranslateAPI(sourceModule, kind, items, force) {
    const lang = effectiveTargetLang();
    if (!items || !items.length) return {};
    const payload = {
      client: "desktop",
      sourceModule: sourceModule,
      cascadeId: getActiveCascadeId(),
      targetLang: lang,
      force: !!force,
      items: items.map((it) => ({ id: it.id, kind: kind, text: it.text }))
    };
    const res = await fetch("/gateway/ai-assist/translate", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    });
    if (!res.ok) throw new Error("HTTP " + res.status);
    const data = await res.json();
    return (data && data.translations) ? data.translations : {};
  }

  function applyTranslatedTextNode(node, orig, tr, kind) {
    if (!node || !node.isConnected) return;
    if (kind && !isKindEnabled(kind)) return;
    const raw = node.nodeValue || "";
    const leading = raw.match(/^\s*/)[0] || "";
    const trailing = raw.match(/\s*$/)[0] || "";
    const finalVal = leading + tr + trailing;
    const prevRec = state.textOrigMap.get(node);
    const parent = node.parentElement;
    const hadTitle = prevRec ? prevRec.hadTitle : !!(parent && parent.hasAttribute("title"));
    const prevTitle = prevRec ? prevRec.prevTitle : (parent ? parent.title : "");
    const origRaw = prevRec ? prevRec.origRaw : raw;
    state.textOrigMap.set(node, {
      orig: orig,
      origRaw: origRaw,
      tr: finalVal,
      kind: kind || (prevRec && prevRec.kind) || "prose",
      hadTitle: hadTitle,
      prevTitle: prevTitle
    });
    state.translatedTextNodes.add(node);
    if (node.nodeValue !== finalVal) {
      node.nodeValue = finalVal;
    }
    if (parent && !hadTitle && !parent.title) {
      parent.title = orig;
    }
  }

  const BLOCK_CHILD_SELECTOR = "p, div, ul, ol, li, pre, blockquote, table, thead, tbody, tr, h1, h2, h3, h4, h5, h6, hr, section, article, form, button";
  const RE_PLACEHOLDER_TOKEN = /\[\[MGY_(\d+)\]\]/g;
  const RE_PLACEHOLDER_SPLIT = /(\[\[MGY_\d+\]\])/g;

  function applyTranslatedProseBlock(entry, tr) {
    const blk = entry && entry.blk;
    if (!blk || !blk.isConnected || !isKindEnabled(entry.kind)) return false;
    if (!entry.origNodes || !entry.origNodes.length) return false;
    // Ensure React has not already replaced children while request was in flight
    for (let i = 0; i < entry.origNodes.length; i++) {
      if (entry.origNodes[i].parentNode !== blk) return false;
    }
    const expectedCount = entry.inlineNodes.length;
    const seen = new Set();
    let totalMatches = 0;
    let m;
    RE_PLACEHOLDER_TOKEN.lastIndex = 0;
    while ((m = RE_PLACEHOLDER_TOKEN.exec(tr)) !== null) {
      const idx = Number(m[1]);
      if (!Number.isInteger(idx) || idx < 0 || idx >= expectedCount || seen.has(idx)) {
        return false;
      }
      seen.add(idx);
      totalMatches++;
    }
    if (totalMatches !== expectedCount) return false;

    const hadTitle = blk.hasAttribute("title");
    const prevTitle = blk.title || "";
    const origPlainText = (blk.textContent || "").trim();

    const frag = document.createDocumentFragment();
    if (entry.leading) frag.appendChild(document.createTextNode(entry.leading));
    const parts = tr.split(RE_PLACEHOLDER_SPLIT);
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      if (!part) continue;
      const pm = /^\[\[MGY_(\d+)\]\]$/.exec(part);
      if (pm) {
        const inlineNode = entry.inlineNodes[Number(pm[1])];
        if (inlineNode) frag.appendChild(inlineNode);
      } else {
        frag.appendChild(document.createTextNode(part));
      }
    }
    if (entry.trailing) frag.appendChild(document.createTextNode(entry.trailing));

    while (blk.firstChild) blk.removeChild(blk.firstChild);
    blk.appendChild(frag);
    if (!hadTitle && origPlainText) {
      blk.title = origPlainText;
    }
    state.blockOrigMap.set(blk, {
      origNodes: entry.origNodes,
      origSerialized: entry.origSerialized,
      tr: tr,
      kind: entry.kind,
      sourceModule: entry.sourceModule,
      hadTitle: hadTitle,
      prevTitle: prevTitle,
      origPlainText: origPlainText,
      appliedTextContent: blk.textContent
    });
    state.translatedBlocks.add(blk);
    return true;
  }

  function queueProseBlock(blk, sourceModule, kind) {
    if (!blk || !blk.isConnected || isInsideProtectedTag(blk)) return;
    if (!isKindEnabled(kind)) return;
    if (blk.classList && (blk.classList.contains("sr-only") || blk.getAttribute("aria-hidden") === "true")) return;

    const prevRec = state.blockOrigMap.get(blk);
    if (prevRec && blk.textContent === prevRec.appliedTextContent) {
      return; // Already showing our placeholder-rehydrated translation
    }

    // If block wraps nested block children (e.g. <li><p>...</p><ul>...</ul></li>):
    // skip <li> wrapping <p> (child <p> is scanned directly); otherwise only scan direct non-block text nodes.
    if (blk.querySelector && blk.querySelector(BLOCK_CHILD_SELECTOR)) {
      if (blk.tagName === "LI" && blk.querySelector("p")) return;
      for (let i = 0; i < blk.childNodes.length; i++) {
        const ch = blk.childNodes[i];
        if (ch.nodeType === 3 && ch.nodeValue && ch.nodeValue.trim()) {
          queueInlineTextNode(ch, sourceModule, kind);
        }
      }
      return;
    }

    const origNodes = Array.from(blk.childNodes);
    const inlineNodes = [];
    let serialized = "";
    let directText = "";
    for (let i = 0; i < origNodes.length; i++) {
      const ch = origNodes[i];
      if (ch.nodeType === 3) {
        const v = ch.nodeValue || "";
        serialized += v;
        directText += v;
      } else if (ch.nodeType === 1) {
        if (ch.getAttribute && ch.getAttribute("data-mgy-ai-ui") === "1") return;
        serialized += "[[MGY_" + inlineNodes.length + "]]";
        inlineNodes.push(ch);
      }
    }

    // Pure text block with no inline elements -> simple fast path
    if (inlineNodes.length === 0) {
      collectLeafTextNodes(blk).forEach((tn) => queueInlineTextNode(tn, sourceModule, kind));
      return;
    }

    const leading = serialized.match(/^\s*/)[0] || "";
    const trailing = serialized.match(/\s*$/)[0] || "";
    const serializedTrimmed = serialized.trim();
    const lang = effectiveTargetLang();

    // If there is no translatable prose outside inline nodes (e.g. <p><strong>Heading</strong></p>),
    // fall back to leaf text nodes (which still skips <code>/<kbd> via isInsideProtectedTag).
    if (!directText.trim() || !needsTranslation(serializedTrimmed, lang)) {
      collectLeafTextNodes(blk).forEach((tn) => queueInlineTextNode(tn, sourceModule, kind));
      return;
    }

    const entry = {
      blk: blk,
      origNodes: origNodes,
      inlineNodes: inlineNodes,
      origSerialized: serializedTrimmed,
      leading: leading,
      trailing: trailing,
      sourceModule: sourceModule,
      kind: kind
    };

    const ck = getCacheKey(kind, lang, serializedTrimmed);
    if (state.cache.has(ck)) {
      applyTranslatedProseBlock(entry, state.cache.get(ck));
      return;
    }
    const failUntil = state.failedUntil.get(ck) || 0;
    if (Date.now() < failUntil) return;

    const bucketKey = sourceModule + "|" + kind;
    let bucket = state.blockQueues.get(bucketKey);
    if (!bucket) {
      bucket = new Map();
      state.blockQueues.set(bucketKey, bucket);
    }
    let set = bucket.get(serializedTrimmed);
    if (!set) {
      set = new Set();
      bucket.set(serializedTrimmed, set);
    }
    set.add(entry);

    if (!state.inlineTimer) {
      state.inlineTimer = setTimeout(flushInlineQueues, 140);
    }
  }

  const LOCAL_FILE_VERB_RE = /^(Reading|Read|Editing|Edited|Writing|Wrote|Creating|Created|Deleting|Deleted|Viewing|Viewed|Listing|Listed|Searching|Searched|Analyzing|Analyzed|Checking|Checked)\s+([^\s]+(?:\.[a-zA-Z0-9_-]{1,12}|\/[^\s]*))$/;
  const LOCAL_VERB_MAPS = {
    "zh": {
      Reading: "正在读取", Read: "已读取", Editing: "正在编辑", Edited: "已编辑",
      Writing: "正在写入", Wrote: "已写入", Creating: "正在创建", Created: "已创建",
      Deleting: "正在删除", Deleted: "已删除", Viewing: "正在查看", Viewed: "已查看",
      Listing: "正在列出", Listed: "已列出", Searching: "正在搜索", Searched: "已搜索",
      Analyzing: "正在分析", Analyzed: "已分析", Checking: "正在检查", Checked: "已检查",
      "Running command": "正在运行命令", "Exploring": "正在探索", "Explored": "已探索",
      "Working": "工作中", "Thinking": "思考中", "Compacting": "压缩中",
      "Generating": "生成中", "Loading": "加载中", "Waiting": "等待中",
      "Preparing": "准备中", "Executing": "执行中", "Validating": "验证中",
      "Building": "构建中", "Testing": "测试中", "Planning": "规划中",
      "Reviewing": "审查中", "Completed": "已完成", "Failed": "已失败", "Done": "已完成"
    },
    "zh-hant": {
      Reading: "正在讀取", Read: "已讀取", Editing: "正在編輯", Edited: "已編輯",
      Writing: "正在寫入", Wrote: "已寫入", Creating: "正在建立", Created: "已建立",
      Deleting: "正在刪除", Deleted: "已刪除", Viewing: "正在檢視", Viewed: "已檢視",
      Listing: "正在列出", Listed: "已列出", Searching: "正在搜尋", Searched: "已搜尋",
      Analyzing: "正在分析", Analyzed: "已分析", Checking: "正在檢查", Checked: "已檢查",
      "Running command": "正在執行指令", "Exploring": "正在探索", "Explored": "已探索",
      "Working": "工作中", "Thinking": "思考中", "Compacting": "壓縮中",
      "Generating": "產生中", "Loading": "載入中", "Waiting": "等待中",
      "Preparing": "準備中", "Executing": "執行中", "Validating": "驗證中",
      "Building": "建置中", "Testing": "測試中", "Planning": "規劃中",
      "Reviewing": "審查中", "Completed": "已完成", "Failed": "已失敗", "Done": "已完成"
    },
    "ja": {
      Reading: "読み込み中", Read: "読み込み済み", Editing: "編集中", Edited: "編集済み",
      Writing: "書き込み中", Wrote: "書き込み済み", Creating: "作成中", Created: "作成済み",
      Deleting: "削除中", Deleted: "削除済み", Viewing: "表示中", Viewed: "表示済み",
      Listing: "一覧表示中", Listed: "一覧表示済み", Searching: "検索中", Searched: "検索済み",
      Analyzing: "分析中", Analyzed: "分析済み", Checking: "確認中", Checked: "確認済み",
      "Running command": "コマンドを実行中", "Exploring": "探索中", "Explored": "探索済み",
      "Working": "作業中", "Thinking": "思考中", "Compacting": "圧縮中",
      "Generating": "生成中", "Loading": "読み込み中", "Waiting": "待機中",
      "Preparing": "準備中", "Executing": "実行中", "Validating": "検証中",
      "Building": "ビルド中", "Testing": "テスト中", "Planning": "計画中",
      "Reviewing": "レビュー中", "Completed": "完了", "Failed": "失敗", "Done": "完了"
    },
    "tr": {
      Reading: "Okunuyor", Read: "Okundu", Editing: "Düzenleniyor", Edited: "Düzenlendi",
      Writing: "Yazılıyor", Wrote: "Yazıldı", Creating: "Oluşturuluyor", Created: "Oluşturuldu",
      Deleting: "Siliniyor", Deleted: "Silindi", Viewing: "Görüntüleniyor", Viewed: "Görüntülendi",
      Listing: "Listeleniyor", Listed: "Listelendi", Searching: "Aranıyor", Searched: "Arandı",
      Analyzing: "İnceleniyor", Analyzed: "İncelendi", Checking: "Kontrol ediliyor", Checked: "Kontrol edildi",
      "Running command": "Komut çalıştırılıyor", "Exploring": "Keşfediliyor", "Explored": "Keşfedildi",
      "Working": "Çalışıyor", "Thinking": "Düşünüyor", "Compacting": "Sıkıştırılıyor",
      "Generating": "Oluşturuluyor", "Loading": "Yükleniyor", "Waiting": "Bekliyor",
      "Preparing": "Hazırlanıyor", "Executing": "Çalıştırılıyor", "Validating": "Doğrulanıyor",
      "Building": "Derleniyor", "Testing": "Test ediliyor", "Planning": "Planlanıyor",
      "Reviewing": "İnceleniyor", "Completed": "Tamamlandı", "Failed": "Başarısız", "Done": "Tamamlandı"
    },
    "vi": {
      Reading: "Đang đọc", Read: "Đã đọc", Editing: "Đang sửa", Edited: "Đã sửa",
      Writing: "Đang ghi", Wrote: "Đã ghi", Creating: "Đang tạo", Created: "Đã tạo",
      Deleting: "Đang xóa", Deleted: "Đã xóa", Viewing: "Đang xem", Viewed: "Đã xem",
      Listing: "Đang liệt kê", Listed: "Đã liệt kê", Searching: "Đang tìm", Searched: "Đã tìm",
      Analyzing: "Đang phân tích", Analyzed: "Đã phân tích", Checking: "Đang kiểm tra", Checked: "Đã kiểm tra",
      "Running command": "Đang chạy lệnh", "Exploring": "Đang khám phá", "Explored": "Đã khám phá",
      "Working": "Đang xử lý", "Thinking": "Đang suy nghĩ", "Compacting": "Đang nén",
      "Generating": "Đang tạo", "Loading": "Đang tải", "Waiting": "Đang chờ",
      "Preparing": "Đang chuẩn bị", "Executing": "Đang thực thi", "Validating": "Đang xác thực",
      "Building": "Đang dựng", "Testing": "Đang kiểm thử", "Planning": "Đang lập kế hoạch",
      "Reviewing": "Đang xem xét", "Completed": "Hoàn tất", "Failed": "Thất bại", "Done": "Xong"
    },
    "ko": {
      Reading: "읽는 중", Read: "읽음", Editing: "편집 중", Edited: "편집됨",
      Writing: "작성 중", Wrote: "작성됨", Creating: "생성 중", Created: "생성됨",
      Deleting: "삭제 중", Deleted: "삭제됨", Viewing: "보는 중", Viewed: "조회함",
      Listing: "목록 조회 중", Listed: "목록 조회됨", Searching: "검색 중", Searched: "검색됨",
      Analyzing: "분석 중", Analyzed: "분석 완료", Checking: "확인 중", Checked: "확인됨",
      "Running command": "명령 실행 중", "Exploring": "탐색 중", "Explored": "탐색 완료",
      "Working": "작업 중", "Thinking": "생각 중", "Compacting": "압축 중",
      "Generating": "생성 중", "Loading": "불러오는 중", "Waiting": "대기 중",
      "Preparing": "준비 중", "Executing": "실행 중", "Validating": "검증 중",
      "Building": "빌드 중", "Testing": "테스트 중", "Planning": "계획 중",
      "Reviewing": "검토 중", "Completed": "완료됨", "Failed": "실패함", "Done": "완료"
    },
    "pt-br": {
      Reading: "Lendo", Read: "Leu", Editing: "Editando", Edited: "Editou",
      Writing: "Escrevendo", Wrote: "Escreveu", Creating: "Criando", Created: "Criou",
      Deleting: "Excluindo", Deleted: "Excluiu", Viewing: "Visualizando", Viewed: "Visualizou",
      Listing: "Listando", Listed: "Listou", Searching: "Buscando", Searched: "Buscou",
      Analyzing: "Analisando", Analyzed: "Analisou", Checking: "Verificando", Checked: "Verificou",
      "Running command": "Executando comando", "Exploring": "Explorando", "Explored": "Explorou",
      "Working": "Trabalhando", "Thinking": "Pensando", "Compacting": "Compactando",
      "Generating": "Gerando", "Loading": "Carregando", "Waiting": "Aguardando",
      "Preparing": "Preparando", "Executing": "Executando", "Validating": "Validando",
      "Building": "Compilando", "Testing": "Testando", "Planning": "Planejando",
      "Reviewing": "Revisando", "Completed": "Concluído", "Failed": "Falhou", "Done": "Concluído"
    },
    "ru": {
      Reading: "Чтение", Read: "Прочитано", Editing: "Редактирование", Edited: "Изменено",
      Writing: "Запись", Wrote: "Записано", Creating: "Создание", Created: "Создано",
      Deleting: "Удаление", Deleted: "Удалено", Viewing: "Просмотр", Viewed: "Просмотрено",
      Listing: "Список", Listed: "Получен список", Searching: "Поиск", Searched: "Найдено",
      Analyzing: "Анализ", Analyzed: "Проанализировано", Checking: "Проверка", Checked: "Проверено",
      "Running command": "Выполнение команды", "Exploring": "Изучение", "Explored": "Изучено",
      "Working": "Работает", "Thinking": "Думает", "Compacting": "Сжатие",
      "Generating": "Генерация", "Loading": "Загрузка", "Waiting": "Ожидание",
      "Preparing": "Подготовка", "Executing": "Выполнение", "Validating": "Проверка",
      "Building": "Сборка", "Testing": "Тестирование", "Planning": "Планирование",
      "Reviewing": "Обзор", "Completed": "Завершено", "Failed": "Ошибка", "Done": "Готово"
    },
    "es": {
      Reading: "Leyendo", Read: "Leído", Editing: "Editando", Edited: "Editado",
      Writing: "Escribiendo", Wrote: "Escrito", Creating: "Creando", Created: "Creado",
      Deleting: "Eliminando", Deleted: "Eliminado", Viewing: "Viendo", Viewed: "Visto",
      Listing: "Listando", Listed: "Listado", Searching: "Buscando", Searched: "Buscado",
      Analyzing: "Analizando", Analyzed: "Analizado", Checking: "Comprobando", Checked: "Comprobado",
      "Running command": "Ejecutando comando", "Exploring": "Explorando", "Explored": "Explorado",
      "Working": "Trabajando", "Thinking": "Pensando", "Compacting": "Compactando",
      "Generating": "Generando", "Loading": "Cargando", "Waiting": "Esperando",
      "Preparing": "Preparando", "Executing": "Ejecutando", "Validating": "Validando",
      "Building": "Compilando", "Testing": "Probando", "Planning": "Planificando",
      "Reviewing": "Revisando", "Completed": "Completado", "Failed": "Error", "Done": "Listo"
    },
    "de": {
      Reading: "Liest", Read: "Gelesen", Editing: "Bearbeitet", Edited: "Bearbeitet",
      Writing: "Schreibt", Wrote: "Geschrieben", Creating: "Erstellt", Created: "Erstellt",
      Deleting: "Löscht", Deleted: "Gelöscht", Viewing: "Zeigt an", Viewed: "Angesehen",
      Listing: "Listet auf", Listed: "Aufgelistet", Searching: "Sucht", Searched: "Gesucht",
      Analyzing: "Analysiert", Analyzed: "Analysiert", Checking: "Prüft", Checked: "Geprüft",
      "Running command": "Befehl wird ausgeführt", "Exploring": "Erkundet", "Explored": "Erkundet",
      "Working": "Arbeitet", "Thinking": "Denkt nach", "Compacting": "Komprimiert",
      "Generating": "Generiert", "Loading": "Lädt", "Waiting": "Wartet",
      "Preparing": "Bereitet vor", "Executing": "Führt aus", "Validating": "Validiert",
      "Building": "Erstellt", "Testing": "Testet", "Planning": "Plant",
      "Reviewing": "Prüft", "Completed": "Abgeschlossen", "Failed": "Fehlgeschlagen", "Done": "Fertig"
    },
    "fr": {
      Reading: "Lecture", Read: "Lu", Editing: "Modification", Edited: "Modifié",
      Writing: "Écriture", Wrote: "Écrit", Creating: "Création", Created: "Créé",
      Deleting: "Suppression", Deleted: "Supprimé", Viewing: "Consultation", Viewed: "Consulté",
      Listing: "Listage", Listed: "Listé", Searching: "Recherche", Searched: "Recherché",
      Analyzing: "Analyse", Analyzed: "Analysé", Checking: "Vérification", Checked: "Vérifié",
      "Running command": "Exécution de la commande", "Exploring": "Exploration", "Explored": "Exploré",
      "Working": "En cours", "Thinking": "Réflexion", "Compacting": "Compression",
      "Generating": "Génération", "Loading": "Chargement", "Waiting": "En attente",
      "Preparing": "Préparation", "Executing": "Exécution", "Validating": "Validation",
      "Building": "Compilation", "Testing": "Test", "Planning": "Planification",
      "Reviewing": "Revue", "Completed": "Terminé", "Failed": "Échec", "Done": "Terminé"
    },
    "id": {
      Reading: "Membaca", Read: "Dibaca", Editing: "Mengedit", Edited: "Diedit",
      Writing: "Menulis", Wrote: "Ditulis", Creating: "Membuat", Created: "Dibuat",
      Deleting: "Menghapus", Deleted: "Dihapus", Viewing: "Melihat", Viewed: "Dilihat",
      Listing: "Memuat daftar", Listed: "Daftar dimuat", Searching: "Mencari", Searched: "Dicari",
      Analyzing: "Menganalisis", Analyzed: "Dianalisis", Checking: "Memeriksa", Checked: "Diperiksa",
      "Running command": "Menjalankan perintah", "Exploring": "Menjelajahi", "Explored": "Dijelajahi",
      "Working": "Bekerja", "Thinking": "Berpikir", "Compacting": "Memadatkan",
      "Generating": "Menghasilkan", "Loading": "Memuat", "Waiting": "Menunggu",
      "Preparing": "Menyiapkan", "Executing": "Menjalankan", "Validating": "Memvalidasi",
      "Building": "Membangun", "Testing": "Menguji", "Planning": "Merencanakan",
      "Reviewing": "Meninjau", "Completed": "Selesai", "Failed": "Gagal", "Done": "Selesai"
    },
    "th": {
      Reading: "กำลังอ่าน", Read: "อ่านแล้ว", Editing: "กำลังแก้ไข", Edited: "แก้ไขแล้ว",
      Writing: "กำลังเขียน", Wrote: "เขียนแล้ว", Creating: "กำลังสร้าง", Created: "สร้างแล้ว",
      Deleting: "กำลังลบ", Deleted: "ลบแล้ว", Viewing: "กำลังดู", Viewed: "ดูแล้ว",
      Listing: "กำลังแสดงรายการ", Listed: "แสดงรายการแล้ว", Searching: "กำลังค้นหา", Searched: "ค้นหาแล้ว",
      Analyzing: "กำลังวิเคราะห์", Analyzed: "วิเคราะห์แล้ว", Checking: "กำลังตรวจสอบ", Checked: "ตรวจสอบแล้ว",
      "Running command": "กำลังรันคำสั่ง", "Exploring": "กำลังสำรวจ", "Explored": "สำรวจแล้ว",
      "Working": "กำลังทำงาน", "Thinking": "กำลังคิด", "Compacting": "กำลังบีบอัด",
      "Generating": "กำลังสร้าง", "Loading": "กำลังโหลด", "Waiting": "กำลังรอ",
      "Preparing": "กำลังเตรียม", "Executing": "กำลังดำเนินการ", "Validating": "กำลังตรวจสอบ",
      "Building": "กำลังบิลด์", "Testing": "กำลังทดสอบ", "Planning": "กำลังวางแผน",
      "Reviewing": "กำลังตรวจทาน", "Completed": "เสร็จสิ้น", "Failed": "ล้มเหลว", "Done": "เสร็จแล้ว"
    },
    "it": {
      Reading: "Lettura", Read: "Letto", Editing: "Modifica", Edited: "Modificato",
      Writing: "Scrittura", Wrote: "Scritto", Creating: "Creazione", Created: "Creato",
      Deleting: "Eliminazione", Deleted: "Eliminato", Viewing: "Visualizzazione", Viewed: "Visualizzato",
      Listing: "Elenco", Listed: "Elencato", Searching: "Ricerca", Searched: "Cercato",
      Analyzing: "Analisi", Analyzed: "Analizzato", Checking: "Verifica", Checked: "Verificato",
      "Running command": "Esecuzione comando", "Exploring": "Esplorazione", "Explored": "Esplorato",
      "Working": "In esecuzione", "Thinking": "Riflessione", "Compacting": "Compattazione",
      "Generating": "Generazione", "Loading": "Caricamento", "Waiting": "In attesa",
      "Preparing": "Preparazione", "Executing": "Esecuzione", "Validating": "Convalida",
      "Building": "Compilazione", "Testing": "Test", "Planning": "Pianificazione",
      "Reviewing": "Revisione", "Completed": "Completato", "Failed": "Non riuscito", "Done": "Completato"
    },
    "pl": {
      Reading: "Odczytywanie", Read: "Odczytano", Editing: "Edytowanie", Edited: "Edytowano",
      Writing: "Zapisywanie", Wrote: "Zapisano", Creating: "Tworzenie", Created: "Utworzono",
      Deleting: "Usuwanie", Deleted: "Usunięto", Viewing: "Przeglądanie", Viewed: "Przejrzano",
      Listing: "Listowanie", Listed: "Wylistowano", Searching: "Wyszukiwanie", Searched: "Wyszukano",
      Analyzing: "Analizowanie", Analyzed: "Przeanalizowano", Checking: "Sprawdzanie", Checked: "Sprawdzono",
      "Running command": "Wykonywanie polecenia", "Exploring": "Eksplorowanie", "Explored": "Przejrzano",
      "Working": "Pracuje", "Thinking": "Myśli", "Compacting": "Kompaktowanie",
      "Generating": "Generowanie", "Loading": "Ładowanie", "Waiting": "Oczekiwanie",
      "Preparing": "Przygotowywanie", "Executing": "Wykonywanie", "Validating": "Walidacja",
      "Building": "Budowanie", "Testing": "Testowanie", "Planning": "Planowanie",
      "Reviewing": "Przeglądanie", "Completed": "Ukończono", "Failed": "Niepowodzenie", "Done": "Gotowe"
    },
    "ar": {
      Reading: "جارٍ قراءة", Read: "تمت قراءة", Editing: "جارٍ تعديل", Edited: "تم تعديل",
      Writing: "جارٍ كتابة", Wrote: "تمت كتابة", Creating: "جارٍ إنشاء", Created: "تم إنشاء",
      Deleting: "جارٍ حذف", Deleted: "تم حذف", Viewing: "جارٍ عرض", Viewed: "تم عرض",
      Listing: "جارٍ سرد", Listed: "تم سرد", Searching: "جارٍ البحث", Searched: "تم البحث",
      Analyzing: "جارٍ تحليل", Analyzed: "تم تحليل", Checking: "جارٍ فحص", Checked: "تم فحص",
      "Running command": "جارٍ تشغيل الأمر", "Exploring": "جارٍ الاستكشاف", "Explored": "تم الاستكشاف",
      "Working": "يعمل", "Thinking": "يفكر", "Compacting": "جارٍ الضغط",
      "Generating": "جارٍ الإنشاء", "Loading": "جارٍ التحميل", "Waiting": "بانتظار",
      "Preparing": "جارٍ التحضير", "Executing": "جارٍ التنفيذ", "Validating": "جارٍ التحقق",
      "Building": "جارٍ البناء", "Testing": "جارٍ الاختبار", "Planning": "جارٍ التخطيط",
      "Reviewing": "جارٍ المراجعة", "Completed": "مكتمل", "Failed": "فشل", "Done": "تم"
    },
    "uk": {
      Reading: "Читання", Read: "Прочитано", Editing: "Редагування", Edited: "Відредаговано",
      Writing: "Запис", Wrote: "Записано", Creating: "Створення", Created: "Створено",
      Deleting: "Видалення", Deleted: "Видалено", Viewing: "Перегляд", Viewed: "Переглянуто",
      Listing: "Перелік", Listed: "Отримано перелік", Searching: "Пошук", Searched: "Знайдено",
      Analyzing: "Аналіз", Analyzed: "Проаналізовано", Checking: "Перевірка", Checked: "Перевірено",
      "Running command": "Виконання команди", "Exploring": "Дослідження", "Explored": "Досліджено",
      "Working": "Працює", "Thinking": "Міркує", "Compacting": "Стиснення",
      "Generating": "Генерація", "Loading": "Завантаження", "Waiting": "Очікування",
      "Preparing": "Підготовка", "Executing": "Виконання", "Validating": "Перевірка",
      "Building": "Збирання", "Testing": "Тестування", "Planning": "Планування",
      "Reviewing": "Перевірка", "Completed": "Завершено", "Failed": "Помилка", "Done": "Готово"
    },
    "he": {
      Reading: "קורא", Read: "נקרא", Editing: "עורך", Edited: "נערך",
      Writing: "כותב", Wrote: "נכתב", Creating: "יוצר", Created: "נוצר",
      Deleting: "מוחק", Deleted: "נמחק", Viewing: "מציג", Viewed: "נצפה",
      Listing: "מפרט", Listed: "פורט", Searching: "מחפש", Searched: "נמצא",
      Analyzing: "מנתח", Analyzed: "נותח", Checking: "בודק", Checked: "נבדק",
      "Running command": "מריץ פקודה", "Exploring": "חוקר", "Explored": "נחקר",
      "Working": "עובד", "Thinking": "חושב", "Compacting": "דוחס",
      "Generating": "מייצר", "Loading": "טוען", "Waiting": "ממתין",
      "Preparing": "מכין", "Executing": "מבצע", "Validating": "מאמת",
      "Building": "בונה", "Testing": "בודק", "Planning": "מתכנן",
      "Reviewing": "סוקר", "Completed": "הושלם", "Failed": "נכשל", "Done": "בוצע"
    },
    "ms": {
      Reading: "Membaca", Read: "Dibaca", Editing: "Menyunting", Edited: "Disunting",
      Writing: "Menulis", Wrote: "Ditulis", Creating: "Mencipta", Created: "Dicipta",
      Deleting: "Memadam", Deleted: "Dipadam", Viewing: "Melihat", Viewed: "Dilihat",
      Listing: "Menyenaraikan", Listed: "Disenaraikan", Searching: "Mencari", Searched: "Dicari",
      Analyzing: "Menganalisis", Analyzed: "Dianalisis", Checking: "Menyemak", Checked: "Disemak",
      "Running command": "Menjalankan arahan", "Exploring": "Meneroka", "Explored": "Diteroka",
      "Working": "Sedang bekerja", "Thinking": "Sedang berfikir", "Compacting": "Memadatkan",
      "Generating": "Menjana", "Loading": "Memuatkan", "Waiting": "Menunggu",
      "Preparing": "Menyediakan", "Executing": "Melaksanakan", "Validating": "Mengesahkan",
      "Building": "Membina", "Testing": "Menguji", "Planning": "Merancang",
      "Reviewing": "Menyemak", "Completed": "Selesai", "Failed": "Gagal", "Done": "Selesai"
    }
  };

  const RE_LOCAL_DURATION_LABEL = /^(Worked|Thought|Thinking|Running|Searched|Analyzed|Explored)\s+for\s+(\d+(?:\.\d+)?\s*(?:ms|s|m(?:\s*\d+s)?|h(?:\s*\d+m)?|seconds?|mins?|minutes?))$/i;
  const RE_LOCAL_COUNT_LABEL = /^(Analyzed|Read|Edited|Searched|Checked|Listed|Viewed|Created|Deleted|Modified|Updated|Inspected|Explored|Ran|Executed)\s+(\d+)\s+(files?|directories|directory|folders?|items?|matches?|match|results?|commands?|tools?|steps?|lines?|changes?)$/i;

  const LOCAL_DURATION_VERB = {
    "zh": { worked: "已工作", thought: "已思考", thinking: "思考中", running: "已运行", searched: "已搜索", analyzed: "已分析", explored: "已探索" },
    "zh-hant": { worked: "已工作", thought: "已思考", thinking: "思考中", running: "已執行", searched: "已搜尋", analyzed: "已分析", explored: "已探索" },
    "ja": { worked: "作業完了", thought: "思考完了", thinking: "思考中", running: "実行中", searched: "検索完了", analyzed: "分析完了", explored: "探索完了" },
    "ko": { worked: "작업 완료", thought: "생각함", thinking: "생각 중", running: "실행 중", searched: "검색함", analyzed: "분석함", explored: "탐색함" },
    "tr": { worked: "Çalışıldı", thought: "Düşünüldü", thinking: "Düşünüyor", running: "Çalışıyor", searched: "Arandı", analyzed: "İncelendi", explored: "Keşfedildi" },
    "vi": { worked: "Đã xử lý", thought: "Đã suy nghĩ", thinking: "Đang suy nghĩ", running: "Đang chạy", searched: "Đã tìm", analyzed: "Đã phân tích", explored: "Đã khám phá" },
    "pt-br": { worked: "Trabalhou por", thought: "Pensou por", thinking: "Pensando há", running: "Executando há", searched: "Buscou por", analyzed: "Analisou por", explored: "Explorou por" },
    "ru": { worked: "Работа:", thought: "Размышление:", thinking: "Думает:", running: "Выполнение:", searched: "Поиск:", analyzed: "Анализ:", explored: "Изучение:" },
    "es": { worked: "Trabajó", thought: "Pensó", thinking: "Pensando", running: "Ejecutando", searched: "Buscó", analyzed: "Analizó", explored: "Exploró" },
    "de": { worked: "Bearbeitet:", thought: "Nachgedacht:", thinking: "Denkt nach:", running: "Läuft:", searched: "Gesucht:", analyzed: "Analysiert:", explored: "Erkundet:" },
    "fr": { worked: "Travail :", thought: "Réflexion :", thinking: "Réflexion :", running: "Exécution :", searched: "Recherche :", analyzed: "Analyse :", explored: "Exploration :" },
    "id": { worked: "Bekerja selama", thought: "Berpikir selama", thinking: "Berpikir", running: "Berjalan", searched: "Mencari", analyzed: "Menganalisis", explored: "Menjelajahi" },
    "th": { worked: "ทำงานแล้ว", thought: "คิดแล้ว", thinking: "กำลังคิด", running: "กำลังรัน", searched: "ค้นหาแล้ว", analyzed: "วิเคราะห์แล้ว", explored: "สำรวจแล้ว" },
    "it": { worked: "Lavoro:", thought: "Riflessione:", thinking: "Riflessione:", running: "Esecuzione:", searched: "Ricerca:", analyzed: "Analisi:", explored: "Esplorazione:" },
    "pl": { worked: "Praca:", thought: "Myślenie:", thinking: "Myśli:", running: "Wykonywanie:", searched: "Wyszukiwanie:", analyzed: "Analiza:", explored: "Eksploracja:" },
    "ar": { worked: "عمل لمدة", thought: "فكّر لمدة", thinking: "يفكر منذ", running: "قيد التشغيل لمدة", searched: "بحث لمدة", analyzed: "حلّل لمدة", explored: "استكشف لمدة" },
    "uk": { worked: "Робота:", thought: "Міркування:", thinking: "Міркує:", running: "Виконання:", searched: "Пошук:", analyzed: "Аналіз:", explored: "Дослідження:" },
    "he": { worked: "עבד במשך", thought: "חשב במשך", thinking: "חושב כבר", running: "פועל במשך", searched: "חיפש במשך", analyzed: "ניתח במשך", explored: "חקר במשך" },
    "ms": { worked: "Bekerja selama", thought: "Berfikir selama", thinking: "Berfikir", running: "Berjalan selama", searched: "Mencari selama", analyzed: "Menganalisis selama", explored: "Meneroka selama" }
  };

  const LOCAL_COUNT_NOUN = {
    "zh": { file: "个文件", directory: "个目录", folder: "个文件夹", item: "项", match: "处匹配", result: "条结果", command: "条命令", tool: "个工具", step: "个步骤", line: "行", change: "处更改" },
    "zh-hant": { file: "個檔案", directory: "個目錄", folder: "個資料夾", item: "項", match: "處符合", result: "筆結果", command: "條指令", tool: "個工具", step: "個步驟", line: "行", change: "處變更" },
    "ja": { file: "件のファイル", directory: "件のディレクトリ", folder: "件のフォルダ", item: "件", match: "件の一致", result: "件の結果", command: "件のコマンド", tool: "件のツール", step: "ステップ", line: "行", change: "件の変更" },
    "ko": { file: "개 파일", directory: "개 디렉터리", folder: "개 폴더", item: "개 항목", match: "개 일치", result: "개 결과", command: "개 명령", tool: "개 도구", step: "단계", line: "줄", change: "개 변경" }
  };
  const LOCAL_EXTRA_PAST_VERB = {
    "zh": { modified: "已修改", updated: "已更新", inspected: "已检查", ran: "已运行", executed: "已执行" },
    "zh-hant": { modified: "已修改", updated: "已更新", inspected: "已檢查", ran: "已執行", executed: "已執行" },
    "ja": { modified: "変更済み", updated: "更新済み", inspected: "確認済み", ran: "実行済み", executed: "実行済み" },
    "ko": { modified: "수정됨", updated: "업데이트됨", inspected: "확인됨", ran: "실행됨", executed: "실행됨" }
  };

  function normalizeCountNounKey(rawNoun) {
    const n = String(rawNoun || "").toLowerCase();
    if (n.startsWith("file")) return "file";
    if (n.startsWith("director")) return "directory";
    if (n.startsWith("folder")) return "folder";
    if (n.startsWith("item")) return "item";
    if (n.startsWith("match")) return "match";
    if (n.startsWith("result")) return "result";
    if (n.startsWith("command")) return "command";
    if (n.startsWith("tool")) return "tool";
    if (n.startsWith("step")) return "step";
    if (n.startsWith("line")) return "line";
    if (n.startsWith("change")) return "change";
    return "";
  }

  function tryLocalToolLabelTranslate(raw, targetLang) {
    const t = String(raw || "").trim();
    if (!t) return null;
    const lowerLang = String(targetLang || "").toLowerCase().replace(/_/g, "-");
    const mapKey = lowerLang.startsWith("zh-hant") || lowerLang.startsWith("zh-tw") || lowerLang.startsWith("zh-hk") || lowerLang.startsWith("zh-mo")
      ? "zh-hant"
      : (lowerLang.startsWith("zh")
        ? "zh"
        : (lowerLang.startsWith("ja")
          ? "ja"
          : (lowerLang.startsWith("tr")
            ? "tr"
            : (lowerLang.startsWith("vi")
              ? "vi"
              : (lowerLang.startsWith("ko")
                ? "ko"
                : (lowerLang.startsWith("pt")
                  ? "pt-br"
                  : (lowerLang.startsWith("ru")
                    ? "ru"
                    : (lowerLang.startsWith("es")
                      ? "es"
                      : (lowerLang.startsWith("de")
                        ? "de"
                        : (lowerLang === "fr" || lowerLang.startsWith("fr-")
                          ? "fr"
                          : (lowerLang === "id" || lowerLang.startsWith("id-") || lowerLang === "in" || lowerLang.startsWith("in-")
                            ? "id"
                            : (lowerLang === "th" || lowerLang.startsWith("th-")
                              ? "th"
                              : (lowerLang === "it" || lowerLang.startsWith("it-")
                                ? "it"
                                : (lowerLang === "pl" || lowerLang.startsWith("pl-")
                                  ? "pl"
                                  : (lowerLang === "ar" || lowerLang.startsWith("ar-")
                                    ? "ar"
                                    : (lowerLang === "uk" || lowerLang.startsWith("uk-")
                                      ? "uk"
                                      : (lowerLang === "he" || lowerLang.startsWith("he-") || lowerLang === "iw" || lowerLang.startsWith("iw-")
                                        ? "he"
                                        : (lowerLang === "ms" || lowerLang.startsWith("ms-") ? "ms" : ""))))))))))))))))));
    if (!mapKey) return null;
    const hasOwn = Object.prototype.hasOwnProperty;
    const dict = LOCAL_VERB_MAPS[mapKey];
    if (hasOwn.call(dict, t)) return dict[t];
    // Handle trailing ellipsis on exact status words (e.g. "Working...", "Thinking…", "Generating...")
    const strippedEllipsis = t.replace(/(?:\.\.\.|…)+$/, "").trim();
    if (strippedEllipsis && strippedEllipsis !== t && hasOwn.call(dict, strippedEllipsis)) {
      return dict[strippedEllipsis] + "…";
    }
    const m = LOCAL_FILE_VERB_RE.exec(t);
    if (m && hasOwn.call(dict, m[1])) {
      if (mapKey === "ja") return m[2] + " を" + dict[m[1]];
      if (mapKey === "ko") return m[2] + " " + dict[m[1]];
      return dict[m[1]] + " " + m[2];
    }
    // 0-token dynamic duration labels (e.g. "Worked for 12s", "Thought for 5s", "Running for 1m 20s")
    const md = RE_LOCAL_DURATION_LABEL.exec(t);
    if (md) {
      const vKey = md[1].toLowerCase();
      const dur = md[2].trim();
      const vMap = LOCAL_DURATION_VERB[mapKey];
      if (vMap && hasOwn.call(vMap, vKey)) {
        return vMap[vKey] + " " + dur;
      }
    }
    // 0-token dynamic count labels (e.g. "Analyzed 4 files", "Ran 3 commands", "Searched 12 results")
    const mc = RE_LOCAL_COUNT_LABEL.exec(t);
    if (mc) {
      const nounKey = normalizeCountNounKey(mc[3]);
      const nounMap = LOCAL_COUNT_NOUN[mapKey];
      if (nounKey && nounMap && hasOwn.call(nounMap, nounKey)) {
        const rawVerb = mc[1];
        const verbCap = rawVerb.charAt(0).toUpperCase() + rawVerb.slice(1).toLowerCase();
        const extraMap = LOCAL_EXTRA_PAST_VERB[mapKey];
        const extraVerb = extraMap && hasOwn.call(extraMap, rawVerb.toLowerCase()) ? extraMap[rawVerb.toLowerCase()] : "";
        const trVerb = (hasOwn.call(dict, verbCap) ? dict[verbCap] : "") || extraVerb;
        if (trVerb) {
          if (mapKey === "ja") return mc[2] + nounMap[nounKey] + "を" + trVerb;
          if (mapKey === "ko") return mc[2] + nounMap[nounKey] + " " + trVerb;
          return trVerb + " " + mc[2] + " " + nounMap[nounKey];
        }
      }
    }
    return null;
  }

  function isElementNearViewport(el) {
    if (!el || !el.isConnected || document.visibilityState !== "visible") return false;
    const rect = el.getBoundingClientRect();
    if (rect.width === 0 && rect.height === 0) return false;
    const vh = window.innerHeight || document.documentElement.clientHeight || 900;
    return rect.bottom >= -140 && rect.top <= vh + 140;
  }

  const RE_TRAILING_ELAPSED = /(\s*·\s*\d+(?:h\s*\d+m|m\s*\d+s|[hms])|\s*\(\d+(?:h\s*\d+m|m\s*\d+s|[hms])\))$/i;

  function queueInlineTextNode(textNode, sourceModule, kind) {
    if (!textNode || textNode.nodeType !== 3 || !textNode.isConnected) return;
    if (isInsideProtectedTag(textNode)) return;
    const parent = textNode.parentElement;
    if (parent && (parent.classList.contains("sr-only") || parent.getAttribute("aria-hidden") === "true")) return;
    // Wait for Antigravity's ~250ms slot-transition animation ([data-slot]) to settle into the full text node
    if (parent && parent.closest && parent.closest("[data-slot]")) {
      if (!state.slotRetryTimer) {
        state.slotRetryTimer = setTimeout(() => {
          state.slotRetryTimer = null;
          scheduleDomScan();
        }, 280);
      }
      return;
    }

    const raw = textNode.nodeValue || "";
    const rawTrimmed = raw.trim();
    if (!rawTrimmed) return;

    const prev = state.textOrigMap.get(textNode);
    if (prev && raw === prev.tr) {
      return; // Already showing our translation
    }

    let trimmed = rawTrimmed;
    let timerSuffix = "";
    if (kind === "focus" || kind === "tool_title") {
      const mElapsed = RE_TRAILING_ELAPSED.exec(rawTrimmed);
      if (mElapsed && mElapsed.index > 0) {
        trimmed = rawTrimmed.slice(0, mElapsed.index).trim();
        timerSuffix = mElapsed[1];
      }
    }

    const lang = effectiveTargetLang();
    if (!needsTranslation(trimmed, lang)) return;

    // 0ms / 0-token local translation for standard file-verb labels (e.g. "Reading foo.png", "Editing triad.css")
    if (kind === "tool_title" || kind === "focus") {
      const localTr = tryLocalToolLabelTranslate(trimmed, lang);
      if (localTr) {
        applyTranslatedTextNode(textNode, rawTrimmed, localTr + timerSuffix, kind);
        return;
      }
    }

    const ck = getCacheKey(kind, lang, trimmed);
    if (state.cache.has(ck)) {
      applyTranslatedTextNode(textNode, rawTrimmed, state.cache.get(ck) + timerSuffix, kind);
      return;
    }
    const failUntil = state.failedUntil.get(ck) || 0;
    if (Date.now() < failUntil) return;

    const bucketKey = sourceModule + "|" + kind;
    let bucket = state.inlineQueues.get(bucketKey);
    if (!bucket) {
      bucket = new Map();
      state.inlineQueues.set(bucketKey, bucket);
    }
    let set = bucket.get(trimmed);
    if (!set) {
      set = new Set();
      bucket.set(trimmed, set);
    }
    set.add({ node: textNode, rawTrimmed: rawTrimmed, timerSuffix: timerSuffix, kind: kind });

    if (!state.inlineTimer) {
      state.inlineTimer = setTimeout(flushInlineQueues, 140);
    }
  }

  function flushInlineQueues() {
    state.inlineTimer = null;
    if (!state.loaded) return;
    const lang = effectiveTargetLang();
    if (isEnglishTarget(lang)) {
      state.inlineQueues.clear();
      state.blockQueues.clear();
      return;
    }

    const textBuckets = Array.from(state.inlineQueues.entries());
    const blockBuckets = Array.from(state.blockQueues.entries());
    state.inlineQueues.clear();
    state.blockQueues.clear();

    const allBucketKeys = new Set();
    textBuckets.forEach(([k]) => allBucketKeys.add(k));
    blockBuckets.forEach(([k]) => allBucketKeys.add(k));
    const textBucketMap = new Map(textBuckets);
    const blockBucketMap = new Map(blockBuckets);

    for (const bucketKey of allBucketKeys) {
      const parts = bucketKey.split("|");
      const sourceModule = parts[0];
      const kind = parts[1];
      if (!isKindEnabled(kind)) continue;

      const batchItems = [];
      const nodesById = new Map();
      const blocksById = new Map();
      let idx = 0;

      const textMap = textBucketMap.get(bucketKey);
      if (textMap) {
        for (const [orig, entrySet] of textMap.entries()) {
          const liveEntries = Array.from(entrySet).filter((e) => e && e.node && e.node.isConnected);
          if (!liveEntries.length) continue;
          const ck = getCacheKey(kind, lang, orig);
          if (state.cache.has(ck)) {
            const cached = state.cache.get(ck);
            liveEntries.forEach((e) => applyTranslatedTextNode(e.node, e.rawTrimmed, cached + (e.timerSuffix || ""), kind));
            continue;
          }
          if (state.inFlight.has(ck)) continue;
          state.inFlight.add(ck);
          const id = "i" + (idx++);
          batchItems.push({ id: id, text: orig, ck: ck });
          nodesById.set(id, { orig: orig, ck: ck, entries: liveEntries });
          if (batchItems.length >= 16) break;
        }
      }

      const blockMap = blockBucketMap.get(bucketKey);
      if (blockMap && batchItems.length < 16) {
        for (const [origSer, entrySet] of blockMap.entries()) {
          const liveBlocks = Array.from(entrySet).filter((e) => e && e.blk && e.blk.isConnected);
          if (!liveBlocks.length) continue;
          const ck = getCacheKey(kind, lang, origSer);
          if (state.cache.has(ck)) {
            const cached = state.cache.get(ck);
            liveBlocks.forEach((e) => applyTranslatedProseBlock(e, cached));
            continue;
          }
          if (state.inFlight.has(ck)) continue;
          state.inFlight.add(ck);
          const id = "b" + (idx++);
          batchItems.push({ id: id, text: origSer, ck: ck });
          blocksById.set(id, { orig: origSer, ck: ck, entries: liveBlocks });
          if (batchItems.length >= 16) break;
        }
      }

      if (!batchItems.length) continue;

      callTranslateAPI(sourceModule, kind, batchItems, false)
        .then((translations) => {
          const stillActive = isKindEnabled(kind) && effectiveTargetLang() === lang;
          for (const it of batchItems) {
            state.inFlight.delete(it.ck);
            const tr = translations && translations[it.id];
            if (tr && tr.trim()) {
              const cleanTr = tr.trim();
              setCache(it.ck, cleanTr);
              if (!stillActive) continue;
              const info = nodesById.get(it.id);
              if (info) {
                info.entries.forEach((e) => {
                  const cur = (e.node.nodeValue || "").trim();
                  if (cur === e.rawTrimmed || cur.startsWith(info.orig)) {
                    const mCur = RE_TRAILING_ELAPSED.exec(cur);
                    const curSuffix = (mCur && mCur.index > 0) ? mCur[1] : (e.timerSuffix || "");
                    applyTranslatedTextNode(e.node, cur || e.rawTrimmed, cleanTr + curSuffix, kind);
                  }
                });
              }
              const bInfo = blocksById.get(it.id);
              if (bInfo) {
                bInfo.entries.forEach((e) => {
                  applyTranslatedProseBlock(e, cleanTr);
                });
              }
            } else {
              recordFailedUntil(it.ck, FAIL_BACKOFF_MS);
            }
          }
        })
        .catch(() => {
          for (const it of batchItems) {
            state.inFlight.delete(it.ck);
            recordFailedUntil(it.ck, NETWORK_FAIL_BACKOFF_MS);
          }
        });
    }
  }

  function collectLeafTextNodes(rootEl) {
    const out = [];
    if (!rootEl) return out;
    const walker = document.createTreeWalker(rootEl, NodeFilter.SHOW_TEXT);
    let n;
    while ((n = walker.nextNode())) {
      if (n.nodeValue && n.nodeValue.trim()) {
        out.push(n);
      }
    }
    return out;
  }

  function findThinkingPanel(triggerBtn) {
    if (!triggerBtn || triggerBtn.getAttribute("aria-expanded") !== "true") return null;
    // j4 renders trigger button and content region inside the same wrapper div
    let wrapper = triggerBtn.parentElement;
    for (let depth = 0; depth < 3 && wrapper; depth++) {
      const panel = wrapper.querySelector(".cursor-edit, .border-l.border-border");
      if (panel && !triggerBtn.contains(panel)) return panel;
      wrapper = wrapper.parentElement;
    }
    return null;
  }

  function extractThoughtParagraphs(sourceRoot) {
    if (!sourceRoot) return [];
    const blocks = sourceRoot.querySelectorAll("p, li, h1, h2, h3, h4, blockquote");
    const out = [];
    if (blocks.length > 0) {
      blocks.forEach((el) => {
        if (el.closest("pre")) return;
        // Skip parent block if it wraps child blocks we already collect
        if (el.tagName === "LI" && el.querySelector("p")) return;
        const txt = (el.textContent || "").trim();
        if (txt) out.push(txt);
      });
    }
    if (out.length === 0) {
      const raw = (sourceRoot.textContent || "").trim();
      if (raw) {
        raw.split(/\n{2,}/).forEach((p) => {
          const t = p.trim();
          if (t) out.push(t);
        });
      }
    }
    return out;
  }

  function ensureThoughtUI(panelEl, autoAllowed, isStreaming) {
    if (!panelEl || !panelEl.isConnected) return;
    const sourceRoot = panelEl.firstElementChild;
    if (!sourceRoot || sourceRoot.getAttribute("data-mgy-ai-ui") === "1") return;

    // Remove any legacy pill bar if present
    const oldBar = panelEl.querySelector(':scope > [data-mgy-thought-bar="1"]');
    if (oldBar) oldBar.remove();

    const lang = effectiveTargetLang();
    const paragraphs = extractThoughtParagraphs(sourceRoot);
    if (!paragraphs.length) return;
    const hasForeign = paragraphs.some((p) => needsTranslation(p, lang));
    if (!hasForeign) return;

    let st = state.thoughtStates.get(panelEl);
    if (!st) {
      st = {
        origSig: "",
        showingTr: false,
        inFlightSet: new Set(),
        sealedTimer: null,
        tailTimer: null,
        userToggledOriginal: false
      };
      state.thoughtStates.set(panelEl, st);
    }
    state.thoughtPanels.add(panelEl);

    let trBody = panelEl.querySelector(':scope > [data-mgy-thought-body="1"]');
    if (!trBody) {
      trBody = document.createElement("div");
      trBody.setAttribute("data-mgy-thought-body", "1");
      trBody.setAttribute("data-mgy-ai-ui", "1");
      trBody.title = L.peekTip;
      trBody.style.cssText = "display:none;font-size:13px;line-height:1.65;white-space:pre-wrap;word-break:break-word;cursor:text;";
      if (!sourceRoot.title) sourceRoot.title = L.peekTip;
      // Silent double-click peek to toggle original/translated without cluttering UI with buttons
      const togglePeek = (ev) => {
        const curLang = effectiveTargetLang();
        const curParas = extractThoughtParagraphs(sourceRoot);
        if (!st.showingTr && !curParas.some((p) => state.cache.has(getCacheKey("thought", curLang, p)))) return;
        ev.stopPropagation();
        st.userToggledOriginal = !st.userToggledOriginal;
        st.showingTr = !st.userToggledOriginal;
        renderThoughtView(panelEl, sourceRoot, st, trBody);
      };
      trBody.addEventListener("dblclick", togglePeek);
      sourceRoot.addEventListener("dblclick", togglePeek);
      panelEl.appendChild(trBody);
    }

    const sig = lang + "::" + paragraphs.join("\n\n");
    const changed = sig !== st.origSig;
    if (changed) {
      st.origSig = sig;
    }

    // Progressive in-place render: as soon as any paragraph is cached, display seamlessly without buttons
    const hasAnyCached = paragraphs.some((p) => needsTranslation(p, lang) && state.cache.has(getCacheKey("thought", lang, p)));
    if (hasAnyCached && autoAllowed && !st.userToggledOriginal) {
      st.showingTr = true;
      renderThoughtView(panelEl, sourceRoot, st, trBody);
    }

    if (!autoAllowed || st.userToggledOriginal) {
      renderThoughtView(panelEl, sourceRoot, st, trBody);
      return;
    }

    // Split into sealed (completed) paragraphs vs actively-streaming tail paragraph
    const sealedEnd = (isStreaming && paragraphs.length > 1) ? paragraphs.length - 1 : (isStreaming ? 0 : paragraphs.length);
    const uncachedSealed = [];
    for (let i = 0; i < sealedEnd; i++) {
      const p = paragraphs[i];
      if (!needsTranslation(p, lang)) continue;
      const ck = getCacheKey("thought", lang, p);
      if (!state.cache.has(ck) && !st.inFlightSet.has(ck) && Date.now() >= (state.failedUntil.get(ck) || 0)) {
        uncachedSealed.push({ idx: i, text: p, ck: ck });
      }
    }

    // 1. Sealed / finished paragraphs translate IMMEDIATELY (~80ms)
    if (uncachedSealed.length > 0 && !st.sealedTimer) {
      st.sealedTimer = setTimeout(() => {
        st.sealedTimer = null;
        if (panelEl.isConnected && document.visibilityState === "visible" && !st.userToggledOriginal) {
          triggerThoughtParagraphBatch(panelEl, sourceRoot, st, trBody, uncachedSealed, "desktop.thought_expand");
        }
      }, 80);
    }

    // 2. Actively-streaming tail paragraph uses true debounce (~2800ms) so continuous token
    //    streaming doesn't fire uncacheable intermediate LLM calls every second; once the paragraph
    //    seals (newline break) or streaming finishes, it translates immediately via the sealed path.
    if (isStreaming && paragraphs.length > 0) {
      const tailIdx = paragraphs.length - 1;
      const tailText = paragraphs[tailIdx];
      if (tailText.length >= 24 && needsTranslation(tailText, lang)) {
        const tailCk = getCacheKey("thought", lang, tailText);
        if (!state.cache.has(tailCk) && !st.inFlightSet.has(tailCk) && Date.now() >= (state.failedUntil.get(tailCk) || 0)) {
          if (st.lastTailText !== tailText || !st.tailTimer) {
            st.lastTailText = tailText;
            if (st.tailTimer) clearTimeout(st.tailTimer);
            st.tailTimer = setTimeout(() => {
              st.tailTimer = null;
              if (!panelEl.isConnected || document.visibilityState !== "visible" || st.userToggledOriginal) return;
              const latestParas = extractThoughtParagraphs(sourceRoot);
              if (!latestParas.length) return;
              const latestIdx = latestParas.length - 1;
              const latestText = latestParas[latestIdx];
              if (!needsTranslation(latestText, lang)) return;
              const latestCk = getCacheKey("thought", lang, latestText);
              if (state.cache.has(latestCk) || st.inFlightSet.has(latestCk) || Date.now() < (state.failedUntil.get(latestCk) || 0)) return;
              triggerThoughtParagraphBatch(panelEl, sourceRoot, st, trBody, [{ idx: latestIdx, text: latestText, ck: latestCk }], "desktop.thought_expand");
            }, 2800);
          }
        }
      }
    } else if (!isStreaming && st.tailTimer) {
      clearTimeout(st.tailTimer);
      st.tailTimer = null;
      st.lastTailText = "";
    }
  }

  function renderThoughtView(panelEl, sourceRoot, st, trBody) {
    if (!panelEl || !sourceRoot || !trBody) return;
    const lang = effectiveTargetLang();
    const paragraphs = extractThoughtParagraphs(sourceRoot);
    const hasAnyCached = paragraphs.some((p) => needsTranslation(p, lang) && state.cache.has(getCacheKey("thought", lang, p)));

    if (st.showingTr && hasAnyCached && !st.userToggledOriginal) {
      trBody.textContent = "";
      paragraphs.forEach((p, i) => {
        const ck = getCacheKey("thought", lang, p);
        const tr = state.cache.get(ck) || p;
        const pEl = document.createElement("p");
        pEl.style.cssText = i === paragraphs.length - 1 ? "margin:0;" : "margin:0 0 8px 0;";
        pEl.textContent = tr;
        trBody.appendChild(pEl);
      });
      sourceRoot.style.display = "none";
      trBody.style.display = "block";
    } else {
      sourceRoot.style.display = "";
      trBody.style.display = "none";
    }
  }

  async function triggerThoughtParagraphBatch(panelEl, sourceRoot, st, trBody, entries, sourceModule) {
    if (!entries || !entries.length) return;
    const items = [];
    const ckById = new Map();
    entries.forEach((e, i) => {
      if (state.cache.has(e.ck) || st.inFlightSet.has(e.ck)) return;
      st.inFlightSet.add(e.ck);
      const id = "p" + i;
      items.push({ id: id, text: e.text });
      ckById.set(id, e.ck);
    });
    if (!items.length) return;

    try {
      for (let off = 0; off < items.length; off += 16) {
        const chunk = items.slice(off, off + 16);
        const translations = await callTranslateAPI(sourceModule, "thought", chunk, false);
        for (const it of chunk) {
          const ck = ckById.get(it.id);
          const tr = translations && translations[it.id];
          if (tr && tr.trim()) {
            setCache(ck, tr.trim());
          } else {
            recordFailedUntil(ck, FAIL_BACKOFF_MS);
          }
        }
      }
      if (!st.userToggledOriginal && isKindEnabled("thought")) {
        st.showingTr = true;
      }
    } catch (_) {
      for (const it of items) {
        recordFailedUntil(ckById.get(it.id), NETWORK_FAIL_BACKOFF_MS);
      }
    } finally {
      for (const it of items) {
        st.inFlightSet.delete(ckById.get(it.id));
      }
      if (panelEl.isConnected) {
        renderThoughtView(panelEl, sourceRoot, st, trBody);
      }
    }
  }

  let scanScheduled = false;
  let scanTimer = null;
  let lastScanAt = 0;

  function scheduleDomScan() {
    if (!isDomTranslationActive()) return;
    if (scanScheduled || scanTimer) return;
    const elapsed = Date.now() - lastScanAt;
    if (elapsed < 220) {
      scanTimer = setTimeout(() => {
        scanTimer = null;
        scheduleDomScan();
      }, 220 - elapsed);
      return;
    }
    scanScheduled = true;
    requestAnimationFrame(() => {
      scanScheduled = false;
      lastScanAt = Date.now();
      runDomScan();
    });
  }

  function runDomScan() {
    if (!isDomTranslationActive()) return;
    if (document.visibilityState !== "visible") return;
    const lang = effectiveTargetLang();
    if (isEnglishTarget(lang)) return;

    const userRecentlyActive = (Date.now() - state.lastUserActivityAt) < 120000;
    const vh = window.innerHeight || document.documentElement.clientHeight || 900;
    const nearView = (el) => {
      if (!el || !el.isConnected) return false;
      const rect = el.getBoundingClientRect();
      if (rect.width === 0 && rect.height === 0) return false;
      return rect.bottom >= -140 && rect.top <= vh + 140;
    };

    // Phase 1 (READ-ONLY): collect all near-viewport candidates before any DOM writes to avoid layout thrashing
    const inlineTasks = [];
    const proseBlockTasks = [];
    const thoughtTasks = [];
    const seenInlineNodes = new Set();
    const seenProseBlocks = new Set();
    const seenThoughtPanels = new Set();
    const seenCollapsibles = new Set();

    const addInlineTask = (tn, mod, kind) => {
      if (!tn || seenInlineNodes.has(tn)) return;
      seenInlineNodes.add(tn);
      inlineTasks.push([tn, mod, kind]);
    };
    const addProseBlockTask = (blk, mod, kind) => {
      if (!blk || seenProseBlocks.has(blk)) return;
      seenProseBlocks.add(blk);
      proseBlockTasks.push([blk, mod, kind]);
    };

    if (state.prefs.focusTranslateEnabled || state.prefs.stepDetailTranslateEnabled) {
      document.querySelectorAll('[data-testid="agent-loading"], [data-testid="ephemeral-tool-status"], [data-testid="side-question-tool-status"], [data-testid="side-question-waiting-status"]').forEach((bar) => {
        if (!nearView(bar)) return;
        collectLeafTextNodes(bar).forEach((tn) => {
          addInlineTask(tn, "desktop.focus_live", "focus");
        });
      });
    }

    const containers = document.querySelectorAll("[data-step-rows]");
    const agentResponses = document.querySelectorAll('[data-testid="agent-response"]');
    // Strict per-toggle scopes: titleTranslateEnabled never triggers DOM scanning, and agent final reply
    // bubbles are NEVER auto-translated (only process metadata: step plan, live status, thoughts, tools,
    // subagents, and artifact cards under their respective switches).
    const stepDetailOn = !!state.prefs.stepDetailTranslateEnabled;
    const liveStatusOn = !!(state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled);
    const toolOrFocusOn = !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled);
    const subagentOn = !!(stepDetailOn || liveStatusOn);

    const scanCollapsibleHeaders = (root) => {
      if (!toolOrFocusOn) return;
      root.querySelectorAll('[data-testid="tool-group-collapsible"], [data-testid="worked-for-collapsible"], [data-testid="progress-updates-collapsible"], [data-testid="subagent-group-collapsible"]').forEach((btn) => {
        if (seenCollapsibles.has(btn) || !nearView(btn)) return;
        seenCollapsibles.add(btn);
        collectLeafTextNodes(btn).forEach((tn) => {
          if (tn.parentElement && tn.parentElement.closest('[data-testid="tool-group-elapsed"]')) return;
          addInlineTask(tn, "desktop.tool_group", "tool_title");
        });
      });
    };

    const scanThinkingTriggers = (root) => {
      root.querySelectorAll('[data-testid="thinking-collapsible-trigger"]').forEach((btn) => {
        if (btn.getAttribute("aria-expanded") === "true") {
          const panel = findThinkingPanel(btn);
          if (panel && !seenThoughtPanels.has(panel)) {
            seenThoughtPanels.add(panel);
            const userClicked = state.userExpandedTriggers.has(btn);
            const inView = nearView(panel);
            const trigTxt = (btn.textContent || "").trim();
            const isStreaming = /思考中|思考\s*\d|Thinking|Riflessione…|Myśli…/i.test(trigTxt);
            const autoAllowed = stepDetailOn && (userClicked || (inView && userRecentlyActive));
            thoughtTasks.push([panel, autoAllowed, isStreaming]);
          }
        }
      });
    };

    containers.forEach((root) => {
      if (state.prefs.stepPlanTranslateEnabled) {
        root.querySelectorAll('[data-testid="step-plan-item"]').forEach((li) => {
          if (!nearView(li)) return;
          collectLeafTextNodes(li).forEach((tn) => {
            addInlineTask(tn, "desktop.step_plan", "step_plan");
          });
        });
      }

      scanCollapsibleHeaders(root);
      if (toolOrFocusOn) {
        root.querySelectorAll(":scope > div > .group.flex.w-full.min-w-0.items-center.min-h-8").forEach((row) => {
          if (!nearView(row)) return;
          collectLeafTextNodes(row).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('[data-testid="tool-group-elapsed"], [data-screenshot-volatile]')) return;
            addInlineTask(tn, "desktop.step_header", "tool_title");
          });
        });
      }

      scanThinkingTriggers(root);

      if (subagentOn) {
        root.querySelectorAll('[data-testid="browser-subagent-step"], [data-testid="browser-subagent-thinking"], [data-testid="subagent-node"]').forEach((node) => {
          if (!nearView(node)) return;
          collectLeafTextNodes(node).forEach((tn) => {
            addInlineTask(tn, "desktop.subagent_step", "subagent");
          });
        });
      }
    });

    // Live Antigravity completed turns collapse step rows under [data-testid="worked-for-collapsible"]
    // and render [data-testid="system-message-row"] directly inside [data-testid="agent-response"].
    // Final assistant reply prose is intentionally NOT auto-translated so foreign-language drafts/quotes stay intact.
    agentResponses.forEach((resp) => {
      if (!nearView(resp)) return;
      scanCollapsibleHeaders(resp);
      scanThinkingTriggers(resp);

      if (toolOrFocusOn) {
        resp.querySelectorAll('[data-testid="system-message-row"]').forEach((sysRow) => {
          if (!nearView(sysRow)) return;
          collectLeafTextNodes(sysRow).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('button, kbd, [data-testid="tool-group-elapsed"], [data-testid="cascade-system-message-toolbar"]')) return;
            addInlineTask(tn, "desktop.system_message", "tool_title");
          });
        });
      }
    });

    // Artifact cards ([data-testid="artifact-card"]) live inside [data-testid="turn-cards-container"],
    // which is mounted as a sibling OUTSIDE [data-step-rows]. Gated strictly by stepDetailTranslateEnabled.
    if (stepDetailOn) {
      document.querySelectorAll('[data-testid="bubble-artifact-card"], [data-testid="artifact-card"]').forEach((card) => {
        if (!nearView(card)) return;
        collectLeafTextNodes(card).forEach((tn) => {
          if (tn.parentElement && tn.parentElement.closest('button, kbd, [data-testid="artifact-card-split-button"], [data-testid="artifact-card-url-split-button"]')) return;
          addInlineTask(tn, "desktop.artifact_card", "artifact");
        });
      });
    }

    if (liveStatusOn) {
      const ov = document.querySelector('[data-testid="overview-panel"], [data-testid="overview-panel-host"]');
      if (ov && nearView(ov)) {
        ov.querySelectorAll('[data-testid="subagent-node"], [data-testid="doc-row-title"], [data-testid="overview-goals-body"], [data-testid="artifact-row"], [data-testid="side-question-row"]').forEach((el) => {
          collectLeafTextNodes(el).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('[data-testid="side-question-row-delete"], button, kbd')) return;
            addInlineTask(tn, "desktop.overview", "title");
          });
        });
        ov.querySelectorAll('[data-testid="running-items-tasks"]').forEach((el) => {
          collectLeafTextNodes(el).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('[data-testid="background-task-command"]')) return;
            addInlineTask(tn, "desktop.overview_tasks", "task");
          });
        });
      }
    }

    // Phase 2 (WRITE): apply cached translations & queue uncached strings without forcing intermediate layouts
    for (let i = 0; i < proseBlockTasks.length; i++) {
      const task = proseBlockTasks[i];
      queueProseBlock(task[0], task[1], task[2]);
    }
    for (let i = 0; i < inlineTasks.length; i++) {
      const task = inlineTasks[i];
      queueInlineTextNode(task[0], task[1], task[2]);
    }
    for (let i = 0; i < thoughtTasks.length; i++) {
      const t = thoughtTasks[i];
      ensureThoughtUI(t[0], t[1], t[2]);
    }
  }

  // ---- Desktop Sidebar Footer Widgets (Quota Card + Dedicated AI Translate Row) & Modal UI ----

  const QUOTA_COLLAPSE_KEY = "mgy_desktop_quota_collapsed";
  const quotaState = {
    groups: [],
    loading: false,
    error: "",
    lastFetchedAt: 0,
    collapsed: (() => {
      try { return localStorage.getItem(QUOTA_COLLAPSE_KEY) === "1"; } catch (_) { return false; }
    })()
  };

  const QL = IS_EN ? {
    title: "Model Quota",
    titleShort: "Quota",
    refresh: "Refresh quota",
    loading: "Loading quota...",
    unavailable: "Quota unavailable",
    w5h: "5h",
    wWeek: "Week",
    engineOff: "Off",
    engineUnset: "Unset",
    engineBuiltin: "Built-in"
  } : IS_TR ? {
    title: "Model Kotası",
    titleShort: "Kota",
    refresh: "Kotayı yenile",
    loading: "Kota yükleniyor...",
    unavailable: "Kota alınamıyor",
    w5h: "5sa",
    wWeek: "Hafta",
    engineOff: "Kapalı",
    engineUnset: "Ayarlı değil",
    engineBuiltin: "Dahili"
  } : IS_VI ? {
    title: "Hạn mức mô hình",
    titleShort: "Hạn mức",
    refresh: "Làm mới hạn mức",
    loading: "Đang tải hạn mức...",
    unavailable: "Không có dữ liệu hạn mức",
    w5h: "5g",
    wWeek: "Tuần",
    engineOff: "Tắt",
    engineUnset: "Chưa cấu hình",
    engineBuiltin: "Tích hợp"
  } : IS_KO ? {
    title: "모델 할당량",
    titleShort: "할당량",
    refresh: "할당량 새로고침",
    loading: "할당량 불러오는 중...",
    unavailable: "할당량 정보 없음",
    w5h: "5시간",
    wWeek: "주간",
    engineOff: "꺼짐",
    engineUnset: "미설정",
    engineBuiltin: "내장"
  } : IS_PT_BR ? {
    title: "Cota de modelos",
    titleShort: "Cota",
    refresh: "Atualizar cota",
    loading: "Carregando cota...",
    unavailable: "Cota indisponível",
    w5h: "5h",
    wWeek: "Sem.",
    engineOff: "Desativado",
    engineUnset: "Não definido",
    engineBuiltin: "Integrado"
  } : IS_RU ? {
    title: "Квота моделей",
    titleShort: "Квота",
    refresh: "Обновить квоту",
    loading: "Загрузка квоты...",
    unavailable: "Квота недоступна",
    w5h: "5ч",
    wWeek: "Нед.",
    engineOff: "Выкл.",
    engineUnset: "Не задан",
    engineBuiltin: "Встроен."
  } : IS_ES ? {
    title: "Cuota de modelos",
    titleShort: "Cuota",
    refresh: "Actualizar cuota",
    loading: "Cargando cuota...",
    unavailable: "Cuota no disponible",
    w5h: "5h",
    wWeek: "Sem.",
    engineOff: "Desact.",
    engineUnset: "Sin config.",
    engineBuiltin: "Integrado"
  } : IS_DE ? {
    title: "Modellkontingent",
    titleShort: "Kontingent",
    refresh: "Kontingent aktualisieren",
    loading: "Kontingent wird geladen...",
    unavailable: "Kontingent nicht verfügbar",
    w5h: "5 Std.",
    wWeek: "Woche",
    engineOff: "Aus",
    engineUnset: "Nicht konfig.",
    engineBuiltin: "Integriert"
  } : IS_FR ? {
    title: "Quota des modèles",
    titleShort: "Quota",
    refresh: "Actualiser le quota",
    loading: "Chargement du quota...",
    unavailable: "Quota indisponible",
    w5h: "5 h",
    wWeek: "Sem.",
    engineOff: "Désact.",
    engineUnset: "Non défini",
    engineBuiltin: "Intégré"
  } : IS_ID ? {
    title: "Kuota Model",
    titleShort: "Kuota",
    refresh: "Muat ulang kuota",
    loading: "Memuat kuota...",
    unavailable: "Kuota tidak tersedia",
    w5h: "5j",
    wWeek: "Minggu",
    engineOff: "Nonaktif",
    engineUnset: "Belum diatur",
    engineBuiltin: "Bawaan"
  } : IS_TH ? {
    title: "โควตาโมเดล",
    titleShort: "โควตา",
    refresh: "รีเฟรชโควตา",
    loading: "กำลังโหลดโควตา...",
    unavailable: "ไม่มีข้อมูลโควตา",
    w5h: "5 ชม.",
    wWeek: "สัปดาห์",
    engineOff: "ปิด",
    engineUnset: "ยังไม่ตั้งค่า",
    engineBuiltin: "ในตัว"
  } : IS_IT ? {
    title: "Quota modelli",
    titleShort: "Quota",
    refresh: "Aggiorna quota",
    loading: "Caricamento quota...",
    unavailable: "Quota non disponibile",
    w5h: "5h",
    wWeek: "Sett.",
    engineOff: "Off",
    engineUnset: "Non imp.",
    engineBuiltin: "Integrato"
  } : IS_PL ? {
    title: "Limit modeli",
    titleShort: "Limit",
    refresh: "Odśwież limit",
    loading: "Ładowanie limitu...",
    unavailable: "Limit niedostępny",
    w5h: "5h",
    wWeek: "Tydz.",
    engineOff: "Wył.",
    engineUnset: "Nieust.",
    engineBuiltin: "Wbud."
  } : IS_AR ? {
    title: "حصة النماذج",
    titleShort: "الحصة",
    refresh: "تحديث الحصة",
    loading: "جارٍ تحميل الحصة...",
    unavailable: "الحصة غير متاحة",
    w5h: "5h",
    wWeek: "أسبوعي",
    engineOff: "متوقف",
    engineUnset: "غير مضبوط",
    engineBuiltin: "مدمج"
  } : IS_UK ? {
    title: "Квота моделей",
    titleShort: "Квота",
    refresh: "Оновити квоту",
    loading: "Завантаження квоти...",
    unavailable: "Квота недоступна",
    w5h: "5год",
    wWeek: "Тижд.",
    engineOff: "Вимк.",
    engineUnset: "Не задано",
    engineBuiltin: "Вбуд."
  } : IS_HE ? {
    title: "מכסת מודלים",
    titleShort: "מכסה",
    refresh: "רענן מכסה",
    loading: "טוען מכסה...",
    unavailable: "מכסה לא זמינה",
    w5h: "5ש׳",
    wWeek: "שבועי",
    engineOff: "כבוי",
    engineUnset: "לא הוגדר",
    engineBuiltin: "מובנה"
  } : IS_MS ? {
    title: "Kuota Model",
    titleShort: "Kuota",
    refresh: "Muat semula kuota",
    loading: "Memuatkan kuota...",
    unavailable: "Kuota tidak tersedia",
    w5h: "5j",
    wWeek: "Minggu",
    engineOff: "Mati",
    engineUnset: "Belum ditetapkan",
    engineBuiltin: "Terbina dalam"
  } : IS_JA ? {
    title: "残りクォータ",
    titleShort: "残枠",
    refresh: "クォータを更新",
    loading: "読み込み中...",
    unavailable: "取得できません",
    w5h: "5h",
    wWeek: "週",
    engineOff: "オフ",
    engineUnset: "未設定",
    engineBuiltin: "内蔵"
  } : IS_ZH_HANT ? {
    title: "模型剩餘額度",
    titleShort: "額度",
    refresh: "重新整理額度",
    loading: "載入額度中...",
    unavailable: "暫無額度資料",
    w5h: "5時",
    wWeek: "每週",
    engineOff: "已關閉",
    engineUnset: "未設定",
    engineBuiltin: "內建"
  } : {
    title: "模型剩余额度",
    titleShort: "额度",
    refresh: "刷新配额",
    loading: "加载额度中...",
    unavailable: "暂无额度数据",
    w5h: "5小时",
    wWeek: "每周",
    engineOff: "已关闭",
    engineUnset: "未配置",
    engineBuiltin: "内置"
  };

  function activeMachineName() {
    if (!state.translateAvailable) return "";
    const spec = state.providers.find((provider) => provider.id === state.prefs.translateEngineMode);
    return spec?.translationOnly ? spec.name || state.translateModelName || spec.id : "";
  }

  function footerEngines() {
    const translate = !IS_EN && !!(state.prefs.titleTranslateEnabled || state.prefs.stepPlanTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepDetailTranslateEnabled || state.prefs.chapterTitleTranslateEnabled || state.prefs.swarmTranslateEnabled || state.prefs.voiceSummaryTranslateEnabled);
    const primary = !!state.prefs.nextPromptEnabled || (translate && !state.prefs.translateEngineMode);
    return { primary, translate };
  }

  function shortEngineTag({ primary, translate } = footerEngines()) {
    if (!translate && !primary) return QL.engineOff;
    const useTr = translate && !primary;
    if (useTr && activeMachineName()) return activeMachineName();
    const isCustom = useTr ? state.translateUsingCustomEngine : state.usingCustomEngine;
    const modeStr = String(useTr ? (state.prefs.translateEngineMode || "") : (state.prefs.engineMode || "")).toLowerCase();
    if (!isCustom) {
      return modeStr === "builtin" ? QL.engineBuiltin : QL.engineUnset;
    }
    const base = String(useTr ? (state.prefs.translateCustomBaseUrl || "") : (state.prefs.customBaseUrl || "")).toLowerCase();
    const mdl = String(useTr ? (state.prefs.translateCustomModel || state.translateModelName || "") : (state.prefs.customModel || state.modelName || ""));
    if (base.includes("deepseek") || mdl.toLowerCase().includes("deepseek")) return "DeepSeek";
    if (base.includes("openrouter")) return "OpenRouter";
    if (base.includes("dashscope") || mdl.toLowerCase().includes("qwen")) return "Qwen";
    if (base.includes("siliconflow")) return "SiliconFlow";
    if (base.includes("127.0.0.1") || base.includes("localhost")) return "Ollama";
    if (modeStr === "anthropic") return "Claude";
    if (modeStr === "gemini") return "Gemini";
    return mdl ? mdl.slice(0, 12) : "Custom";
  }

  function updateFooterButtonDot() {
    const dot = document.getElementById("mgy-desktop-ai-dot");
    const btn = document.getElementById("mgy-desktop-ai-btn");
    const tag = document.getElementById("mgy-desktop-ai-tag");
    const rightWrap = document.getElementById("mgy-desktop-ai-status");
    if (!dot || !btn) return;
    // T5-014: Never flash "AI · 未配置" before /gateway/ai-assist/prefs resolves
    if (!state.loaded) {
      if (rightWrap) rightWrap.style.display = "none";
      if (tag) tag.textContent = "";
      return;
    }
    const engines = footerEngines();
    const anyOn = engines.translate || engines.primary;
    const isBuiltin = (engines.primary ? state.prefs.engineMode : state.prefs.translateEngineMode) === "builtin";
    const anyCustom = engines.primary ? state.usingCustomEngine : engines.translate && (state.translateUsingCustomEngine || activeMachineName());
    if (rightWrap) {
      rightWrap.style.display = anyOn ? "inline-flex" : "none";
    }
    dot.style.background = !anyOn ? "#64748b" : (anyCustom ? "#22c55e" : (isBuiltin ? "#38bdf8" : "#f59e0b"));
    if (tag) tag.textContent = anyOn ? ("AI · " + shortEngineTag(engines)) : "";
    const labels = [L.modalTitle];
    if (engines.primary) labels.push(`${L2.secAssistEngine}: ${effectiveEngineDisplayLabel(false)}`);
    if (engines.translate) labels.push(`${L2.secTranslateEngine}: ${effectiveEngineDisplayLabel(true)}`);
    btn.title = labels.join("\n");
  }

  function shortGroupName(rawName) {
    const s = String(rawName || "").trim();
    if (/gemini/i.test(s)) return "Gemini";
    if (/claude/i.test(s) && /gpt/i.test(s)) return "Claude / GPT";
    if (/claude/i.test(s)) return "Claude";
    if (/gpt/i.test(s)) return "GPT";
    return s.replace(/模型群$/, "").trim() || s;
  }

  function formatShortCountdown(resetTimeIso) {
    if (!resetTimeIso) return "";
    const ts = Date.parse(resetTimeIso);
    if (!Number.isFinite(ts)) return "";
    const nowMs = window.__mgyServerNow ? window.__mgyServerNow() : Date.now();
    const diffSec = Math.max(0, Math.floor((ts - nowMs) / 1000));
    if (diffSec < 60) return "";
    const days = Math.floor(diffSec / 86400);
    const hours = Math.floor((diffSec % 86400) / 3600);
    const mins = Math.floor((diffSec % 3600) / 60);
    const uDay = (IS_EN || IS_PT_BR || IS_ES || IS_PL) ? "d" : (IS_AR ? "ي" : (IS_HE ? "י׳" : (IS_FR ? "j" : ((IS_ID || IS_MS) ? "hr" : (IS_TH ? "วัน" : ((IS_RU || IS_UK) ? "д" : (IS_DE ? "T" : ((IS_TR || IS_IT) ? "g" : (IS_VI ? "ng" : (IS_KO ? "일" : (IS_JA ? "日" : "天")))))))))));
    const uHour = (IS_EN || IS_PT_BR || IS_ES || IS_DE || IS_FR || IS_IT) ? "h" : (IS_AR ? "س" : (IS_HE ? "ש׳" : ((IS_ID || IS_MS) ? "j" : (IS_TH ? "ชม." : (IS_RU ? "ч" : (IS_UK ? "год" : (IS_TR ? "sa" : ((IS_VI || IS_PL) ? "g" : (IS_KO ? "시간" : (IS_JA ? "時間" : (IS_ZH_HANT ? "時" : "时")))))))))));
    const uMin = (IS_EN || IS_DE || IS_PL) ? "m" : (IS_AR ? "د" : (IS_HE ? "ד׳" : ((IS_PT_BR || IS_ES || IS_FR || IS_IT || IS_MS) ? "min" : (IS_ID ? "mnt" : (IS_TH ? "น." : (IS_RU ? "м" : (IS_UK ? "хв" : (IS_TR ? "dk" : (IS_VI ? "p" : (IS_KO ? "분" : "分"))))))))));
    if (days > 0) return days + uDay + (hours > 0 ? (hours + uHour) : "");
    if (hours > 0) return hours + uHour + (mins > 0 ? (mins + uMin) : "");
    return mins + uMin;
  }

  function quotaBarColor(pct) {
    if (pct <= 15) return "var(--mgy-dock-red, #dc2626)";
    if (pct < 40) return "var(--mgy-dock-orange, #b45309)";
    return "var(--mgy-dock-green, #15803d)";
  }

  function ensureDockStyles() {
    if (document.getElementById("mgy-desktop-dock-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-desktop-dock-css";
    st.textContent = `
      @keyframes mgyQuotaSpin {
        from { transform: rotate(0deg); }
        to { transform: rotate(360deg); }
      }
      #mgy-desktop-sidebar-extras {
        --mgy-dock-ink: #18181b;
        --mgy-dock-ink-2: #3f3f46;
        --mgy-dock-ink-3: #52525b;
        --mgy-dock-line: rgba(24, 24, 27, 0.10);
        --mgy-dock-hover-bg: rgba(24, 24, 27, 0.06);
        --mgy-dock-hover-ink: #09090b;
        --mgy-dock-track: rgba(24, 24, 27, 0.11);
        --mgy-dock-red: #dc2626;
        --mgy-dock-orange: #b45309;
        --mgy-dock-green: #15803d;
        display: flex;
        flex-direction: column;
        gap: 2px;
        width: 100%;
        padding-top: 8px;
        margin-top: 4px;
        margin-bottom: 2px;
        border-top: 1px solid var(--mgy-dock-line);
        user-select: none;
      }
      body.dark #mgy-desktop-sidebar-extras,
      body.dark-theme #mgy-desktop-sidebar-extras,
      body.theme-dark #mgy-desktop-sidebar-extras,
      html.dark #mgy-desktop-sidebar-extras,
      html.dark-theme #mgy-desktop-sidebar-extras,
      html.theme-dark #mgy-desktop-sidebar-extras,
      [data-theme="dark"] #mgy-desktop-sidebar-extras {
        --mgy-dock-ink: #f4f4f5;
        --mgy-dock-ink-2: #d4d4d8;
        --mgy-dock-ink-3: #a1a1aa;
        --mgy-dock-line: rgba(255, 255, 255, 0.09);
        --mgy-dock-hover-bg: rgba(255, 255, 255, 0.08);
        --mgy-dock-hover-ink: #ffffff;
        --mgy-dock-track: rgba(255, 255, 255, 0.12);
        --mgy-dock-red: #fb7185;
        --mgy-dock-orange: #fbbf24;
        --mgy-dock-green: #4ade80;
      }
      #mgy-desktop-quota-card {
        display: flex;
        flex-direction: column;
        border-radius: 9px;
        padding: 5px 8px 6px;
        background: transparent;
        transition: background-color 180ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      #mgy-desktop-quota-card:hover {
        background: var(--mgy-dock-hover-bg);
      }
      .mgy-dock-qhdr {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 4px;
        min-height: 22px;
        flex-wrap: nowrap;
      }
      .mgy-dock-qtitle-btn {
        display: flex;
        align-items: center;
        gap: 5px;
        min-width: 0;
        flex: 1 1 auto;
        background: transparent;
        border: none;
        padding: 0;
        color: var(--mgy-dock-ink);
        cursor: pointer;
        text-align: left;
        font-size: 11.5px;
        font-weight: 560;
        letter-spacing: -0.01em;
        white-space: nowrap;
        overflow: hidden;
        transition: color 160ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      .mgy-dock-qtitle-btn:hover {
        color: var(--mgy-dock-hover-ink);
      }
      #mgy-desktop-quota-chevron {
        flex: 0 0 auto;
        opacity: 0.78;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        transition: transform 280ms cubic-bezier(0.34, 1.32, 0.64, 1), opacity 160ms ease;
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-chevron {
        transform: rotate(-90deg);
      }
      #mgy-desktop-quota-title {
        flex: 0 0 auto;
        white-space: nowrap;
      }
      #mgy-desktop-quota-summary {
        display: inline-flex;
        align-items: center;
        margin-left: auto;
        min-width: 0;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        font-size: 10.5px;
        font-weight: 500;
        font-variant-numeric: tabular-nums;
        color: var(--mgy-dock-ink-3);
        opacity: 0;
        transform: translateX(4px);
        pointer-events: none;
        transition: opacity 200ms cubic-bezier(0.22, 1, 0.36, 1), transform 240ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-summary.has-data {
        opacity: 1;
        transform: translateX(0);
      }
      #mgy-desktop-quota-refresh {
        flex: 0 0 auto;
        width: 22px;
        height: 22px;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        background: transparent;
        border: none;
        color: var(--mgy-dock-ink-3);
        cursor: pointer;
        padding: 0;
        border-radius: 6px;
        line-height: 1;
        transition: background-color 160ms cubic-bezier(0.22, 1, 0.36, 1), color 160ms cubic-bezier(0.22, 1, 0.36, 1), transform 200ms cubic-bezier(0.34, 1.32, 0.64, 1);
      }
      #mgy-desktop-quota-refresh:hover {
        color: var(--mgy-dock-hover-ink);
        background: var(--mgy-dock-hover-bg);
      }
      #mgy-desktop-quota-refresh:active {
        transform: scale(0.92);
      }
      #mgy-desktop-quota-refresh.is-spinning svg {
        animation: mgyQuotaSpin 760ms linear infinite;
      }
      /* Zero-cut Grid Accordion Collapse (Lucian #023/#044) */
      #mgy-desktop-quota-collapse {
        display: grid;
        grid-template-rows: 1fr;
        transition: grid-template-rows 280ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-collapse {
        grid-template-rows: 0fr;
      }
      #mgy-desktop-quota-collapse > div {
        overflow: hidden;
        min-height: 0;
      }
      #mgy-desktop-quota-body {
        display: flex;
        flex-direction: column;
        gap: 8px;
        padding-top: 7px;
        padding-bottom: 2px;
        opacity: 1;
        transform: translateY(0);
        transition: opacity 220ms cubic-bezier(0.22, 1, 0.36, 1) 40ms, transform 260ms cubic-bezier(0.22, 1, 0.36, 1) 40ms;
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-body {
        opacity: 0;
        transform: translateY(-4px);
        transition: opacity 120ms ease, transform 160ms ease;
      }
      .mgy-dock-qgroup {
        display: flex;
        flex-direction: column;
        gap: 4px;
      }
      .mgy-dock-qgroup-name {
        font-size: 10.5px;
        font-weight: 560;
        letter-spacing: 0.01em;
        color: var(--mgy-dock-ink-2);
        display: flex;
        align-items: center;
        justify-content: space-between;
      }
      .mgy-dock-qrow {
        display: flex;
        align-items: center;
        gap: 7px;
        font-size: 11px;
        line-height: 1.2;
      }
      .mgy-dock-qwin {
        flex: 0 0 32px;
        color: var(--mgy-dock-ink-3);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-dock-qtrack {
        flex: 1 1 auto;
        height: 3px;
        border-radius: 999px;
        background: var(--mgy-dock-track);
        overflow: hidden;
      }
      .mgy-dock-qfill {
        height: 100%;
        border-radius: 999px;
        transition: width 420ms cubic-bezier(0.22, 1, 0.36, 1), background-color 240ms ease;
      }
      .mgy-dock-qval {
        flex: 0 0 auto;
        min-width: 28px;
        text-align: right;
        font-variant-numeric: tabular-nums;
        font-size: 10.5px;
        font-weight: 580;
        color: var(--mgy-dock-ink-2);
      }
      .mgy-dock-qval.is-low {
        color: var(--mgy-dock-red);
      }
      .mgy-dock-qcd {
        flex: 0 0 auto;
        font-size: 10px;
        color: var(--mgy-dock-ink-3);
        font-variant-numeric: tabular-nums;
      }
      /* Native-weight Settings Center Row — matches Antigravity footer buttons seamlessly */
      #mgy-desktop-ai-btn {
        width: 100%;
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        background: transparent;
        color: var(--mgy-dock-ink);
        border: none;
        border-radius: 8px;
        padding: 6px 8px;
        font-size: 12.5px;
        font-weight: 500;
        line-height: 1.25;
        cursor: pointer;
        text-align: left;
        transition: background-color 160ms cubic-bezier(0.22, 1, 0.36, 1), color 160ms cubic-bezier(0.22, 1, 0.36, 1), transform 200ms cubic-bezier(0.34, 1.32, 0.64, 1);
      }
      #mgy-desktop-ai-btn:hover {
        background: var(--mgy-dock-hover-bg);
        color: var(--mgy-dock-hover-ink);
      }
      #mgy-desktop-ai-btn:active {
        transform: scale(0.985);
      }
      #mgy-desktop-ai-status {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        flex: 0 0 auto;
        font-size: 10.5px;
        color: var(--mgy-dock-ink-3);
      }
      #mgy-desktop-ai-dot {
        width: 5px;
        height: 5px;
        border-radius: 999px;
        background: var(--mgy-dock-ink-3);
        display: inline-block;
        transition: background-color 200ms ease;
      }
      @media (prefers-reduced-motion: reduce) {
        #mgy-desktop-quota-collapse, #mgy-desktop-quota-body, #mgy-desktop-quota-chevron,
        #mgy-desktop-quota-summary, #mgy-desktop-quota-refresh svg, .mgy-dock-qfill {
          animation: none !important;
          transition: none !important;
        }
      }
    `;
    document.head.appendChild(st);
  }

  function renderQuotaCard() {
    const card = document.getElementById("mgy-desktop-quota-card");
    const body = document.getElementById("mgy-desktop-quota-body");
    const summary = document.getElementById("mgy-desktop-quota-summary");
    const titleEl = document.getElementById("mgy-desktop-quota-title");
    const refreshBtn = document.getElementById("mgy-desktop-quota-refresh");
    if (!body) return;

    if (card) {
      card.classList.toggle("is-collapsed", !!quotaState.collapsed);
    }

    if (titleEl) {
      titleEl.textContent = quotaState.collapsed ? QL.titleShort : QL.title;
      titleEl.title = QL.title;
    }

    if (refreshBtn) {
      refreshBtn.classList.toggle("is-spinning", !!quotaState.loading);
      refreshBtn.disabled = !!quotaState.loading;
    }

    const groups = Array.isArray(quotaState.groups) ? quotaState.groups : [];

    // Compact single-line summary in header (crossfades smoothly when collapsed)
    if (summary) {
      summary.textContent = "";
      const items = [];
      groups.forEach((g) => {
        const buckets = Array.isArray(g.buckets) ? g.buckets : [];
        const weekly = buckets.find((b) => String(b.window || b.bucketId || "").toLowerCase().includes("week"));
        const fiveH = buckets.find((b) => String(b.window || b.bucketId || "").toLowerCase().includes("5h"));
        const pick = weekly || fiveH || buckets[0];
        if (pick && typeof pick.remainingFraction === "number") {
          const pct = Math.max(0, Math.min(100, Math.round(pick.remainingFraction * 100)));
          const baseName = shortGroupName(g.displayName).split(" ")[0];
          const compactLabel = groups.length >= 2
            ? (baseName.toLowerCase().startsWith("gem") ? "Gem" : (baseName.toLowerCase().startsWith("cla") ? "Cld" : baseName.slice(0, 4)))
            : baseName;
          items.push({ label: compactLabel, full: baseName, pct: pct });
        }
      });
      items.forEach((it, idx) => {
        if (idx > 0) {
          const sep = document.createElement("span");
          sep.style.cssText = "opacity:0.4;margin:0 3px;";
          sep.textContent = "·";
          summary.appendChild(sep);
        }
        const grpSpan = document.createElement("span");
        grpSpan.style.cssText = "display:inline-flex;align-items:center;gap:2.5px;white-space:nowrap;";
        const nameEl = document.createElement("span");
        nameEl.style.cssText = "color:var(--mgy-dock-ink-3);";
        nameEl.textContent = it.label;
        const pctEl = document.createElement("span");
        pctEl.style.cssText = `font-weight:580;color:${it.pct <= 15 ? "var(--mgy-dock-red)" : (it.pct < 40 ? "var(--mgy-dock-orange)" : "var(--mgy-dock-ink-2)")};`;
        pctEl.textContent = it.pct + "%";
        grpSpan.appendChild(nameEl);
        grpSpan.appendChild(pctEl);
        summary.appendChild(grpSpan);
      });
      summary.classList.toggle("has-data", items.length > 0);
    }

    body.textContent = "";

    if (!groups.length) {
      const empty = document.createElement("div");
      empty.style.cssText = "font-size:11px;color:var(--mgy-dock-ink-3);padding:2px 0;";
      empty.textContent = quotaState.loading ? QL.loading : (quotaState.error || QL.unavailable);
      body.appendChild(empty);
      return;
    }

    groups.forEach((g) => {
      const buckets = Array.isArray(g.buckets) ? g.buckets : [];
      if (!buckets.length) return;

      const grpWrap = document.createElement("div");
      grpWrap.className = "mgy-dock-qgroup";
      if (g.description) grpWrap.title = g.description;

      const gTitle = document.createElement("div");
      gTitle.className = "mgy-dock-qgroup-name";
      gTitle.textContent = shortGroupName(g.displayName);
      grpWrap.appendChild(gTitle);

      // Show 5h first then weekly (or preserve order if custom)
      const ordered = buckets.slice().sort((a, b) => {
        const aw = String(a.window || a.bucketId || "").toLowerCase();
        const bw = String(b.window || b.bucketId || "").toLowerCase();
        const ar = aw.includes("5h") ? 0 : (aw.includes("week") ? 1 : 2);
        const br = bw.includes("5h") ? 0 : (bw.includes("week") ? 1 : 2);
        return ar - br;
      });

      ordered.forEach((bk) => {
        const frac = typeof bk.remainingFraction === "number" ? bk.remainingFraction : 0;
        const pct = Math.max(0, Math.min(100, Math.round(frac * 100)));
        const win = String(bk.window || bk.bucketId || "").toLowerCase();
        const winLabel = win.includes("5h") ? QL.w5h : (win.includes("week") ? QL.wWeek : (bk.displayName || win));
        const cd = pct < 100 ? formatShortCountdown(bk.resetTime) : "";
        const color = quotaBarColor(pct);

        const row = document.createElement("div");
        row.className = "mgy-dock-qrow";
        if (bk.description) row.title = (g.description ? g.description + "\n" : "") + bk.description;

        const lbl = document.createElement("span");
        lbl.className = "mgy-dock-qwin";
        lbl.textContent = winLabel;

        const track = document.createElement("div");
        track.className = "mgy-dock-qtrack";
        const fill = document.createElement("div");
        fill.className = "mgy-dock-qfill";
        fill.style.width = `${pct}%`;
        fill.style.background = color;
        track.appendChild(fill);

        const val = document.createElement("span");
        val.className = "mgy-dock-qval" + (pct <= 15 ? " is-low" : "");
        val.textContent = pct + "%";

        row.appendChild(lbl);
        row.appendChild(track);
        row.appendChild(val);

        if (cd) {
          const cdEl = document.createElement("span");
          cdEl.className = "mgy-dock-qcd";
          cdEl.textContent = cd;
          row.appendChild(cdEl);
        }

        grpWrap.appendChild(row);
      });

      body.appendChild(grpWrap);
    });
  }

  async function fetchQuotaSummary(forceRefresh) {
    if (quotaState.loading) return;
    quotaState.loading = true;
    quotaState.error = "";
    renderQuotaCard();
    try {
      const res = await fetch("/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary", {
        method: "POST",
        credentials: "same-origin",
        headers: {
          "Content-Type": "application/json",
          "Connect-Protocol-Version": "1"
        },
        body: JSON.stringify({ forceRefresh: !!forceRefresh })
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      const data = await res.json();
      const groups = data && data.response && Array.isArray(data.response.groups) ? data.response.groups : [];
      quotaState.groups = groups;
      quotaState.lastFetchedAt = Date.now();
    } catch (_) {
      if (!quotaState.groups.length) quotaState.error = QL.unavailable;
    } finally {
      quotaState.loading = false;
      renderQuotaCard();
    }
  }
  window.__mgyRefreshSidebarQuota = () => fetchQuotaSummary(true);

  function mountFooterButton() {
    if (document.getElementById("mgy-desktop-sidebar-extras")) return true;
    let row = document.getElementById("mgy-desktop-footer-row");
    if (!row && typeof window.__mgyMountLangControl === "function") {
      try { window.__mgyMountLangControl(); } catch (_) {}
      row = document.getElementById("mgy-desktop-footer-row");
    }
    if (!row || !row.parentElement) return false;
    ensureDockStyles();

    const extras = document.createElement("div");
    extras.id = "mgy-desktop-sidebar-extras";
    extras.setAttribute("data-mgy-ai-ui", "1");

    // 1. Minimalist Architectural Quota Dock (smooth grid-template-rows collapse, zero boxy border)
    const quotaCard = document.createElement("div");
    quotaCard.id = "mgy-desktop-quota-card";
    if (quotaState.collapsed) quotaCard.classList.add("is-collapsed");

    const qHdr = document.createElement("div");
    qHdr.className = "mgy-dock-qhdr";

    const qTitleBtn = document.createElement("button");
    qTitleBtn.type = "button";
    qTitleBtn.className = "mgy-dock-qtitle-btn";
    const qChevron = document.createElement("span");
    qChevron.id = "mgy-desktop-quota-chevron";
    qChevron.innerHTML = `<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`;
    const qTitleTxt = document.createElement("span");
    qTitleTxt.id = "mgy-desktop-quota-title";
    qTitleTxt.textContent = quotaState.collapsed ? QL.titleShort : QL.title;
    const qSummary = document.createElement("span");
    qSummary.id = "mgy-desktop-quota-summary";
    qTitleBtn.appendChild(qChevron);
    qTitleBtn.appendChild(qTitleTxt);
    qTitleBtn.appendChild(qSummary);
    qTitleBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      quotaState.collapsed = !quotaState.collapsed;
      try { localStorage.setItem(QUOTA_COLLAPSE_KEY, quotaState.collapsed ? "1" : "0"); } catch (_) {}
      renderQuotaCard();
    });

    const qRefresh = document.createElement("button");
    qRefresh.id = "mgy-desktop-quota-refresh";
    qRefresh.type = "button";
    qRefresh.title = QL.refresh;
    qRefresh.innerHTML = `<svg width="12.5" height="12.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`;
    qRefresh.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      fetchQuotaSummary(true);
    });

    qHdr.appendChild(qTitleBtn);
    qHdr.appendChild(qRefresh);

    const qCollapse = document.createElement("div");
    qCollapse.id = "mgy-desktop-quota-collapse";
    const qCollapseInner = document.createElement("div");
    const qBody = document.createElement("div");
    qBody.id = "mgy-desktop-quota-body";
    qCollapseInner.appendChild(qBody);
    qCollapse.appendChild(qCollapseInner);

    quotaCard.appendChild(qHdr);
    quotaCard.appendChild(qCollapse);

    // 2. Native-Weight Settings Center Entry Row (clean hover row matching sidebar footer)
    const btn = document.createElement("button");
    btn.id = "mgy-desktop-ai-btn";
    btn.type = "button";

    const settingsCenterLabel = IS_EN ? "Multigravity Center" : (IS_TR ? "Multigravity Merkezi" : (IS_VI ? "Trung tâm Multigravity" : (IS_KO ? "Multigravity 센터" : (IS_PT_BR ? "Central Multigravity" : (IS_RU ? "Центр Multigravity" : (IS_ES ? "Centro Multigravity" : (IS_DE ? "Multigravity-Zentrale" : (IS_FR ? "Centre Multigravity" : (IS_ID ? "Pusat Multigravity" : (IS_TH ? "ศูนย์ควบคุม Multigravity" : (IS_IT ? "Centro Multigravity" : (IS_PL ? "Centrum Multigravity" : (IS_AR ? "مركز Multigravity" : (IS_UK ? "Центр Multigravity" : (IS_HE ? "מרכז Multigravity" : (IS_MS ? "Pusat Multigravity" : (IS_JA ? "Multigravity 設定" : (IS_ZH_HANT ? "Multigravity 設定中心" : "Multigravity 设置中心"))))))))))))))))));
    const leftWrap = document.createElement("span");
    leftWrap.style.cssText = "display:inline-flex;align-items:center;gap:8px;min-width:0;";
    leftWrap.innerHTML = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" style="flex:0 0 auto;opacity:0.78;"><line x1="4" y1="21" x2="4" y2="14"></line><line x1="4" y1="10" x2="4" y2="3"></line><line x1="12" y1="21" x2="12" y2="12"></line><line x1="12" y1="8" x2="12" y2="3"></line><line x1="20" y1="21" x2="20" y2="16"></line><line x1="20" y1="12" x2="20" y2="3"></line><line x1="1" y1="14" x2="7" y2="14"></line><line x1="9" y1="8" x2="15" y2="8"></line><line x1="17" y1="16" x2="23" y2="16"></line></svg>`;
    const txt = document.createElement("span");
    txt.style.cssText = "white-space:nowrap;overflow:hidden;text-overflow:ellipsis;";
    txt.textContent = settingsCenterLabel;
    leftWrap.appendChild(txt);

    const rightWrap = document.createElement("span");
    rightWrap.id = "mgy-desktop-ai-status";
    rightWrap.style.display = "none";
    const dot = document.createElement("span");
    dot.id = "mgy-desktop-ai-dot";
    const tag = document.createElement("span");
    tag.id = "mgy-desktop-ai-tag";
    tag.textContent = "";
    rightWrap.appendChild(dot);
    rightWrap.appendChild(tag);

    btn.appendChild(leftWrap);
    btn.appendChild(rightWrap);
    btn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof window.__mgyOpenSettingsCenter === "function") {
        window.__mgyOpenSettingsCenter("ai");
      } else {
        openModal();
      }
    });

    extras.appendChild(quotaCard);
    extras.appendChild(btn);
    row.parentElement.insertBefore(extras, row);

    updateFooterButtonDot();
    renderQuotaCard();
    if (!quotaState.lastFetchedAt || Date.now() - quotaState.lastFetchedAt > 180000) {
      fetchQuotaSummary(false);
    }
    return true;
  }

  function isDarkTheme() {
    const body = document.body;
    if (body && (body.classList.contains("dark") || body.classList.contains("dark-theme") || body.classList.contains("theme-dark"))) {
      return true;
    }
    const html = document.documentElement;
    if (html && (html.classList.contains("dark") || html.classList.contains("dark-theme") || html.classList.contains("theme-dark"))) {
      return true;
    }
    const cs = body ? (getComputedStyle(body).backgroundColor || "") : "";
    const m = cs.match(/\d+/g);
    if (m && m.length >= 3) {
      return (Number(m[0]) + Number(m[1]) + Number(m[2])) / 3 < 128;
    }
    return true;
  }

  function ensureModalStyles() {
    if (document.getElementById("mgy-desktop-ai-styles")) return;
    const style = document.createElement("style");
    style.id = "mgy-desktop-ai-styles";
    style.textContent = `
      #mgy-ai-backdrop { position:fixed;inset:0;z-index:99990;background:rgba(0,0,0,0.52);backdrop-filter:blur(14px);-webkit-backdrop-filter:blur(14px);display:flex;align-items:center;justify-content:center;padding:16px; }
      #mgy-ai-modal { width:min(760px,96vw);max-height:88vh;border-radius:16px;display:flex;flex-direction:column;overflow:hidden;box-shadow:0 24px 64px rgba(0,0,0,0.48);font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC",sans-serif;font-size:13px; }
      #mgy-ai-modal.dark { background:var(--card,#1c1c1e);color:var(--foreground,#f5f5f7);border:1px solid var(--border,rgba(255,255,255,0.12)); }
      #mgy-ai-modal.light { background:var(--card,#ffffff);color:var(--foreground,#1d1d1f);border:1px solid var(--border,rgba(0,0,0,0.1)); }
      .mgy-ai-hdr { display:flex;align-items:center;justify-content:space-between;padding:14px 18px;border-bottom:1px solid var(--border,rgba(148,163,184,0.16)); }
      .mgy-ai-tabs { display:flex;gap:6px;padding:10px 18px 0;border-bottom:1px solid var(--border,rgba(148,163,184,0.16)); }
      .mgy-ai-tab { background:transparent;border:none;color:inherit;opacity:0.65;padding:8px 12px;cursor:pointer;font-size:13px;font-weight:500;border-bottom:2px solid transparent; }
      .mgy-ai-tab.active { opacity:1;border-bottom-color:var(--mgy-accent,#0a84ff); }
      .mgy-ai-body { padding:16px 18px;overflow-y:auto;flex:1 1 auto;display:flex;flex-direction:column;gap:14px; }
      .mgy-ai-card { border:1px solid var(--mgy-line,rgba(255,255,255,0.075));background:var(--mgy-surface-card,rgba(255,255,255,0.028));border-radius:12px;padding:14px 16px;display:flex;flex-direction:column;gap:12px;flex-shrink:0;transition:border-color 180ms cubic-bezier(0.22,1,0.36,1); }
      .mgy-ai-row { display:flex;align-items:center;justify-content:space-between;gap:14px;padding:2px 0; }
      .mgy-ai-row + .mgy-ai-row { border-top:1px solid var(--mgy-line,rgba(255,255,255,0.075));padding-top:11px; }
      .mgy-ai-label { font-weight:500;font-size:13px;color:var(--mgy-ink,var(--foreground,inherit));display:flex;align-items:center;gap:6px;flex-wrap:wrap;letter-spacing:-0.01em; }
      .mgy-ai-sub { font-size:11.5px;color:var(--mgy-ink-3,#71717a);margin-top:2px;line-height:1.48; }
      .mgy-ai-input, .mgy-ai-select { width:100%;box-sizing:border-box;padding:7px 10px;border-radius:8px;border:1px solid var(--mgy-line-strong,rgba(255,255,255,0.14));background:var(--mgy-surface,var(--card,#151619));color:var(--mgy-ink,var(--foreground,inherit));font-size:12.5px;outline:none;transition:border-color 160ms cubic-bezier(0.22,1,0.36,1),box-shadow 160ms cubic-bezier(0.22,1,0.36,1); }
      .mgy-ai-select option { background:var(--mgy-surface,var(--card,#151619));color:var(--mgy-ink,var(--foreground,inherit)); }
      .mgy-ai-input:focus, .mgy-ai-select:focus { border-color:var(--mgy-ink-2,#a1a1aa);box-shadow:0 0 0 3px var(--mgy-surface-hover,rgba(255,255,255,0.06)); }
      .mgy-ai-chips { display:flex;flex-wrap:wrap;gap:6px; }
      .mgy-ai-chip { padding:4px 10px;border-radius:999px;border:1px solid var(--mgy-line,rgba(255,255,255,0.08));background:transparent;color:var(--mgy-ink-2,#a1a1aa);font-size:11.5px;font-weight:500;cursor:pointer;transition:border-color 160ms cubic-bezier(0.22,1,0.36,1),background-color 160ms cubic-bezier(0.22,1,0.36,1),color 160ms cubic-bezier(0.22,1,0.36,1),transform 200ms cubic-bezier(0.34,1.32,0.64,1); }
      .mgy-ai-chip:hover { background:var(--mgy-surface-hover,rgba(255,255,255,0.055));color:var(--mgy-ink,inherit); }
      .mgy-ai-chip:active { transform:scale(0.96); }
      .mgy-ai-chip.active { border-color:var(--mgy-ink,currentColor);background:var(--mgy-surface-active,rgba(255,255,255,0.09));color:var(--mgy-ink,inherit);font-weight:600; }
      .mgy-ai-btn { padding:7px 14px;border-radius:8px;border:1px solid var(--mgy-line-strong,rgba(255,255,255,0.14));background:transparent;color:var(--mgy-ink,inherit);font-size:12px;font-weight:500;cursor:pointer;transition:opacity 150ms cubic-bezier(0.22,1,0.36,1),background-color 150ms cubic-bezier(0.22,1,0.36,1),transform 200ms cubic-bezier(0.34,1.32,0.64,1); }
      .mgy-ai-btn:hover:not(:disabled) { background:var(--mgy-surface-hover,rgba(255,255,255,0.055)); }
      .mgy-ai-btn:active:not(:disabled) { transform:scale(0.97); }
      .mgy-ai-btn.primary { background:var(--mgy-ink,#f4f4f5);border-color:transparent;color:var(--mgy-on-ink,#111214);font-weight:600; }
      .mgy-ai-btn.primary:hover:not(:disabled) { opacity:0.88;background:var(--mgy-ink,#f4f4f5); }
      .mgy-ai-btn.danger { color:var(--mgy-red,#f87171);border-color:color-mix(in srgb,var(--mgy-red,#f87171) 36%,transparent);background:var(--mgy-red-soft,rgba(248,113,113,0.1)); }
      .mgy-ai-btn:disabled { opacity:0.44;cursor:not-allowed; }
      .mgy-ai-log-item { border:1px solid var(--mgy-line,rgba(255,255,255,0.075));background:var(--mgy-surface-card,rgba(255,255,255,0.028));border-radius:10px;padding:10px 12px;display:flex;flex-direction:column;gap:6px;font-size:12px;flex-shrink:0; }
      .mgy-ai-badge { display:inline-block;padding:2px 7px;border-radius:5px;font-size:10.5px;font-weight:560; }
      .mgy-ai-badge.ok { background:var(--mgy-green-soft,rgba(52,211,153,0.12));color:var(--mgy-green,#34d399); }
      .mgy-ai-badge.cache { background:var(--mgy-surface-hover,rgba(255,255,255,0.07));color:var(--mgy-ink-2,#a1a1aa); }
      .mgy-ai-badge.err { background:var(--mgy-red-soft,rgba(248,113,113,0.14));color:var(--mgy-red,#f87171); }
      .mgy-ai-badge.skip { background:var(--mgy-surface-hover,rgba(255,255,255,0.06));color:var(--mgy-ink-3,#71717a); }
      .mgy-ai-badge.mod { background:var(--mgy-surface-hover,rgba(255,255,255,0.06));color:var(--mgy-ink-2,#a1a1aa);font-family:ui-monospace,SFMono-Regular,Menlo,monospace; }
      .mgy-ai-sample { font-size:11.5px;background:var(--mgy-surface-hover,rgba(255,255,255,0.045));border-radius:8px;padding:6px 9px;line-height:1.45;word-break:break-word; }
      .mgy-ai-switch { position:relative;width:38px;height:22px;border-radius:999px;background:color-mix(in srgb,var(--mgy-ink,#f4f4f5) 16%,transparent);box-shadow:inset 0 0 0 1px var(--mgy-line,rgba(255,255,255,0.08));border:none;cursor:pointer;flex:0 0 auto;transition:background-color 240ms cubic-bezier(0.22,1,0.36,1),box-shadow 240ms cubic-bezier(0.22,1,0.36,1);padding:0; }
      .mgy-ai-switch[aria-checked="true"] { background:var(--mgy-green,#34d399);box-shadow:inset 0 0 0 1px transparent; }
      .mgy-ai-switch-thumb { position:absolute;top:2px;left:2px;width:18px;height:18px;border-radius:999px;background:#ffffff;box-shadow:0 1px 3px rgba(0,0,0,0.28),0 0 0 0.5px rgba(0,0,0,0.05);transition:transform 320ms cubic-bezier(0.34,1.32,0.64,1),width 180ms cubic-bezier(0.22,1,0.36,1);pointer-events:none; }
      .mgy-ai-switch:active:not(:disabled) .mgy-ai-switch-thumb { width:22px; }
      .mgy-ai-switch[aria-checked="true"] .mgy-ai-switch-thumb { transform:translateX(16px); }
      .mgy-ai-switch[aria-checked="true"]:active:not(:disabled) .mgy-ai-switch-thumb { transform:translateX(12px); }
    `;
    document.head.appendChild(style);
  }

  let fallbackEscHandler = null;

  function pick20D(zh, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) {
    return IS_ZH ? zh
      : IS_ZH_HANT ? zhHant
      : IS_JA ? ja
      : IS_TR ? tr
      : IS_VI ? vi
      : IS_KO ? ko
      : IS_PT_BR ? ptBR
      : IS_RU ? ru
      : IS_ES ? es
      : IS_DE ? de
      : IS_FR ? fr
      : IS_ID ? id
      : IS_TH ? th
      : IS_IT ? it
      : IS_PL ? pl
      : IS_AR ? ar
      : IS_UK ? uk
      : IS_HE ? he
      : IS_MS ? ms
      : en;
  }

  const L2 = {
    noProvider: pick20D("没有可用的主引擎服务商", "沒有可用的主引擎服務商", "No primary engine provider available", "利用可能なメインエンジンのプロバイダーがありません", "Kullanılabilir ana motor sağlayıcısı yok", "Không có nhà cung cấp động cơ chính", "사용 가능한 기본 엔진 제공자가 없습니다", "Nenhum provedor de mecanismo principal disponível", "Нет доступных провайдеров основного движка", "No hay proveedores del motor principal disponibles", "Kein Anbieter für die Haupt-Engine verfügbar", "Aucun fournisseur disponible pour le moteur principal", "Tidak ada penyedia mesin utama yang tersedia", "ไม่มีผู้ให้บริการเอนจินหลักที่ใช้ได้", "Nessun fornitore disponibile per il motore principale", "Brak dostępnych dostawców głównego silnika", "لا يتوفر مزوّد للمحرك الرئيسي", "Немає доступних постачальників основного рушія", "אין ספק זמין למנוע הראשי", "Tiada pembekal enjin utama tersedia"),
    mtLabel: pick20D("机器翻译", "機器翻譯", "Machine translation", "機械翻訳", "Makine çevirisi", "Dịch máy", "기계 번역", "Tradução automática", "Машинный перевод", "Traducción automática", "Maschinelle Übersetzung", "Traduction automatique", "Terjemahan mesin", "การแปลด้วยเครื่อง", "Traduzione automatica", "Tłumaczenie maszynowe", "ترجمة آلية", "Машинний переклад", "תרגום מכונה", "Terjemahan mesin"),
    mtFree: pick20D("免费免密钥", "免費免金鑰", "Free, no key", "無料・キー不要", "Ücretsiz, anahtarsız", "Miễn phí, không cần khóa", "무료, 키 불필요", "Grátis, sem chave", "Бесплатно, без ключа", "Gratis, sin clave", "Kostenlos, ohne Schlüssel", "Gratuit, sans clé", "Gratis, tanpa kunci", "ฟรี ไม่ต้องใช้คีย์", "Gratis, senza chiave", "Bezpłatnie, bez klucza", "مجاني بلا مفتاح", "Безкоштовно, без ключа", "חינם, ללא מפתח", "Percuma, tanpa kunci"),
    mtOptional: pick20D("选填", "選填", "Optional", "任意", "İsteğe bağlı", "Tùy chọn", "선택 사항", "Opcional", "Необязательно", "Opcional", "Optional", "Facultatif", "Opsional", "ไม่บังคับ", "Facoltativo", "Opcjonalne", "اختياري", "Необов’язково", "אופציונלי", "Pilihan"),
    required: pick20D("必填", "必填", "Required", "必須", "Zorunlu", "Bắt buộc", "필수", "Obrigatório", "Обязательно", "Obligatorio", "Erforderlich", "Obligatoire", "Wajib", "จำเป็น", "Obbligatorio", "Wymagane", "مطلوب", "Обов’язково", "חובה", "Wajib"),
    saveTest: pick20D("保存并测试", "儲存並測試", "Save & Test", "保存してテスト", "Kaydet ve test et", "Lưu và kiểm tra", "저장 및 테스트", "Salvar e testar", "Сохранить и проверить", "Guardar y probar", "Speichern und testen", "Enregistrer et tester", "Simpan dan uji", "บันทึกและทดสอบ", "Salva e prova", "Zapisz i przetestuj", "حفظ واختبار", "Зберегти й перевірити", "שמירה ובדיקה", "Simpan dan uji"),
    mtDeepL: pick20D("Base URL 留空时，密钥以 :fx 结尾使用 Free，否则使用 Pro。", "Base URL 留空時，金鑰以 :fx 結尾使用 Free，否則使用 Pro。", "Leave Base URL blank to use Free for keys ending in :fx and Pro otherwise.", "Base URL が空の場合、キーの末尾が :fx なら Free、それ以外は Pro を使用します。", "Base URL boşsa :fx ile biten anahtarlar için Free, diğerleri için Pro kullanılır.", "Nếu để trống Base URL, khóa kết thúc bằng :fx dùng Free, các khóa khác dùng Pro.", "Base URL을 비워 두면 :fx로 끝나는 키는 Free, 나머지는 Pro를 사용합니다.", "Com Base URL em branco, chaves terminadas em :fx usam Free e as demais usam Pro.", "Если Base URL пуст, для ключей с окончанием :fx используется Free, для остальных — Pro.", "Si Base URL está vacía, las claves que terminan en :fx usan Free y las demás, Pro.", "Bei leerer Base URL gilt Free für Schlüssel mit der Endung :fx, sonst Pro.", "Si Base URL est vide, les clés finissant par :fx utilisent Free, les autres Pro.", "Jika Base URL kosong, kunci berakhiran :fx memakai Free, lainnya Pro.", "หากเว้น Base URL ว่างไว้ คีย์ที่ลงท้ายด้วย :fx จะใช้ Free ส่วนคีย์อื่นจะใช้ Pro", "Se Base URL è vuoto, le chiavi che terminano in :fx usano Free, le altre Pro.", "Gdy pole Base URL jest puste, klucze z końcówką :fx używają Free, pozostałe Pro.", "عند ترك Base URL فارغًا، تُستخدم Free للمفاتيح المنتهية بـ ‎:fx وPro لغيرها.", "Якщо Base URL порожня, для ключів із закінченням :fx використовується Free, для решти — Pro.", "כששדה Base URL ריק, מפתחות שמסתיימים ב־‎:fx משתמשים ב־Free והשאר ב־Pro.", "Jika Base URL kosong, kunci berakhir dengan :fx menggunakan Free, yang lain menggunakan Pro."),
    secAssist: pick20D("智能辅助功能", "智慧輔助功能", "AI Assist Capabilities", "AI アシスト機能", "AI Yardım Özellikleri", "Tính năng Trợ lý AI", "AI 어시스트 기능", "Recursos do Assistente de IA", "Функции ИИ-ассистента", "Funciones del asistente IA", "KI-Assistent-Funktionen", "Fonctions de l'assistant IA", "Fitur Asisten AI", "ความสามารถผู้ช่วย AI", "Funzioni Assistente AI", "Funkcje Asystenta AI", "قدرات مساعد AI", "Функції ШІ-помічника", "יכולות עוזר AI", "Keupayaan Pembantu AI"),
    secTranslate: pick20D("智能翻译开关", "智慧翻譯開關", "Smart Translation Toggles", "スマート翻訳スイッチ", "Akıllı Çeviri Anahtarları", "Công tắc Dịch thông minh", "스마트 번역 스위치", "Opções de Tradução Inteligente", "Переключатели умного перевода", "Opciones de traducción inteligente", "Schalter für intelligente Übersetzung", "Options de traduction intelligente", "Sakelar Terjemahan Cerdas", "สวิตช์แปลภาษาอัจฉริยะ", "Interruttori traduzione intelligente", "Przełączniki inteligentnego tłumaczenia", "مفاتيح الترجمة الذكية", "Перемикачі розумного перекладу", "מתגי תרגום חכם", "Togol Terjemahan Pintar"),
    secAssistEngine: pick20D("智能辅助主引擎（用于预测提示词，翻译默认跟随）", "智慧輔助主引擎（用於預測提示詞，翻譯預設跟隨）", "Primary AI Assist Engine (Next-Prompt; Translation follows by default)", "メイン AI アシストエンジン（プロンプト提案用・翻訳も既定で追従）", "Ana AI Yardım Motoru (İstem önerisi; çeviri varsayılan olarak izler)", "Động cơ chính Trợ lý AI (gợi ý lệnh; dịch mặc định theo)", "기본 AI 어시스트 엔진 (프롬프트 제안용 · 번역 기본 따름)", "Motor Principal de IA (Próximo Prompt; tradução segue por padrão)", "Основной движок ИИ-ассистента (подсказки; перевод по умолчанию следует за ним)", "Motor principal de IA (sugerencias; la traducción lo sigue por defecto)", "Haupt-KI-Engine (Folge-Prompts; Übersetzung folgt standardmäßig)", "Moteur principal d'IA (suggestions ; la traduction le suit par défaut)", "Mesin Utama Asisten AI (saran prompt; terjemahan mengikuti secara default)", "เอนจินหลักผู้ช่วย AI (แนะนำพรอมต์ และการแปลจะใช้ตามค่าเริ่มต้น)", "Motore principale AI (suggerimenti; la traduzione lo segue di default)", "Główny silnik Asystenta AI (podpowiedzi; tłumaczenie domyślnie podąża)", "المحرك الرئيسي لمساعد AI (لاقتراح الأوامر؛ تتبعه الترجمة افتراضياً)", "Основний рушій ШІ-помічника (підказки; переклад слідує типово)", "מנוע עוזר AI ראשי (הצעות פרומפט; תרגום עוקב כברירת מחדל)", "Enjin Utama Pembantu AI (cadangan prom; terjemahan ikut secara lalai)"),
    secTranslateEngine: pick20D("翻译推理通道", "翻譯推論通道", "Translation Engine", "翻訳推論チャネル", "Çeviri Motoru", "Động cơ dịch", "번역 추론 채널", "Motor de Tradução", "Движок перевода", "Motor de traducción", "Übersetzungs-Engine", "Moteur de traduction", "Mesin Terjemahan", "เอนจินแปลภาษา", "Motore di traduzione", "Silnik tłumaczenia", "محرك الترجمة", "Рушій перекладу", "מנוע תרגום", "Enjin Terjemahan"),
    optFollowAssist: pick20D("跟随智能辅助引擎", "跟隨智慧輔助引擎", "Follow AI Assist Engine", "AI アシストエンジンに追従", "AI Yardım Motorunu İzle", "Theo động cơ Trợ lý AI", "AI 어시스트 엔진 따르기", "Seguir Motor do Assistente de IA", "Как у ИИ-ассистента", "Seguir motor del asistente IA", "KI-Assistent-Engine übernehmen", "Suivre le moteur de l'assistant IA", "Ikuti Mesin Asisten AI", "ใช้ตามเอนจินผู้ช่วย AI", "Segui motore Assistente AI", "Jak silnik Asystenta AI", "متابعة محرك مساعد AI", "Як у ШІ-помічника", "עקוב אחר מנוע עוזר AI", "Ikut Enjin Pembantu AI"),
    followActiveHint: pick20D("当前翻译跟随「智能辅助」主引擎运行，无需重复填写 API Key。", "目前翻譯跟隨「智慧輔助」主引擎運作，無需重複填寫 API Key。", "Translation is following the primary AI Assist engine — no duplicate API key needed.", "翻訳は「AI アシスト」のメインエンジンに追従して動作します。", "Çeviri ana AI Yardımcı motorunu izliyor; API anahtarını tekrar girmeniz gerekmez.", "Dịch thuật đang theo động cơ chính của Trợ lý AI, không cần nhập lại API Key.", "번역이 AI 어시스트 기본 엔진을 따르므로 API 키를 중복 입력할 필요가 없어요.", "A tradução segue o motor principal do Assistente de IA, sem precisar repetir a chave de API.", "Перевод использует основной движок ИИ-ассистента — повторно вводить API-ключ не нужно.", "La traducción sigue el motor principal del asistente IA sin duplicar la clave API.", "Übersetzung nutzt die Haupt-Engine des KI-Assistenten — kein doppelter API-Key nötig.", "La traduction suit le moteur principal de l'assistant IA sans ressaisir la clé API.", "Terjemahan mengikuti mesin utama Asisten AI tanpa perlu mengisi ulang API Key.", "การแปลกำลังใช้เอนจินหลักของผู้ช่วย AI ไม่ต้องกรอก API Key ซ้ำ", "La traduzione segue il motore principale dell'Assistente AI senza reinserire la chiave API.", "Tłumaczenie korzysta z głównego silnika Asystenta AI bez powtarzania klucza API.", "تتبع الترجمة المحرك الرئيسي لمساعد AI دون الحاجة لإعادة إدخال API Key.", "Переклад використовує основний рушій ШІ-помічника без повторного введення API Key.", "התרגום עוקב אחר המנוע הראשי של עוזר AI ללא הזנה כפולה של מפתח API.", "Terjemahan mengikuti enjin utama Pembantu AI tanpa perlu mengisi semula API Key."),
    followUnsetHint: pick20D("当前翻译跟随「智能辅助」主引擎，但主引擎尚未配置。您可以前往「智能辅助」配置主引擎，或直接在此处选择独立翻译服务商。", "目前翻譯跟隨「智慧輔助」主引擎，但主引擎尚未設定。您可以前往「智慧輔助」設定主引擎，或直接在此處選擇獨立翻譯服務商。", "Translation is set to follow the primary AI Assist engine, which is not configured yet. Configure the primary engine in AI Assist or select an independent provider here.", "翻訳はメインの AI アシストエンジンに追従設定ですが未構成です。AI アシストでメインエンジンを設定するか、ここで専用プロバイダーを選択してください。", "Çeviri ana AI Yardımcı motorunu izleyecek şekilde ayarlı ancak ana motor henüz yapılandırılmadı. Ana motoru yapılandırın veya burada ayrı bir sağlayıcı seçin.", "Dịch đang theo động cơ chính Trợ lý AI nhưng động cơ chính chưa cấu hình. Hãy cấu hình ở Trợ lý AI hoặc chọn nhà cung cấp riêng tại đây.", "번역이 기본 AI 어시스트 엔진을 따르도록 설정되어 있으나 기본 엔진이 아직 미설정 상태예요. AI 어시스트에서 설정하거나 여기서 독립 제공자를 선택하세요.", "A tradução segue o motor principal de IA, mas ele ainda não foi configurado. Configure o motor principal ou escolha um provedor independente aqui.", "Перевод настроен на основной движок ИИ-ассистента, но он ещё не настроен. Настройте основной движок или выберите отдельного провайдера здесь.", "La traducción sigue el motor principal de IA, pero aún no está configurado. Configura el motor principal o elige un proveedor independiente aquí.", "Die Übersetzung folgt der Haupt-KI-Engine, die noch nicht eingerichtet ist. Richte sie im KI-Assistenten ein oder wähle hier einen eigenen Anbieter.", "La traduction suit le moteur principal d'IA, non encore configuré. Configurez-le dans Assistant IA ou choisissez un fournisseur dédié ici.", "Terjemahan mengikuti mesin utama Asisten AI yang belum dikonfigurasi. Atur di Asisten AI atau pilih penyedia mandiri di sini.", "การแปลตั้งค่าให้ใช้ตามเอนจินหลักผู้ช่วย AI ซึ่งยังไม่ได้ตั้งค่า กรุณาตั้งค่าเอนจินหลักหรือเลือกผู้ให้บริการอิสระที่นี่", "La traduzione segue il motore principale AI non ancora configurato. Configuralo in Assistente AI o scegli un provider dedicato qui.", "Tłumaczenie podąża za głównym silnikiem Asystenta AI, który nie jest skonfigurowany. Skonfiguruj go lub wybierz osobnego dostawcę tutaj.", "الترجمة مضبوطة لمتابعة المحرك الرئيسي لمساعد AI لكنه غير مهيأ بعد. قم بتهيئته في مساعد AI أو اختر مزوداً مستقلاً هنا.", "Переклад слідує за основним рушієм ШІ-помічника, який ще не налаштовано. Налаштуйте його або виберіть окремого провайдера тут.", "התרגום עוקב אחר המנוע הראשי של עוזר AI שטרם הוגדר. הגדירו אותו בעוזר AI או בחרו ספק נפרד כאן.", "Terjemahan mengikut enjin utama Pembantu AI yang belum dikonfigurasi. Tetapkan di Pembantu AI atau pilih pembekal berasingan di sini."),
    goAssistEngineBtn: pick20D("前往配置智能辅助主引擎 →", "前往設定智慧輔助主引擎 →", "Configure Primary AI Assist Engine →", "メイン AI エンジンを設定 →", "Ana AI Motorunu Yapılandır →", "Cấu hình động cơ chính Trợ lý AI →", "AI 어시스트 기본 엔진 설정 →", "Configurar Motor Principal de IA →", "Настроить основной движок ИИ →", "Configurar motor principal de IA →", "Haupt-KI-Engine einrichten →", "Configurer le moteur principal IA →", "Atur Mesin Utama Asisten AI →", "ไปตั้งค่าเอนจินหลักผู้ช่วย AI →", "Configura motore principale AI →", "Skonfiguruj główny silnik AI →", "تهيئة المحرك الرئيسي لمساعد AI →", "Налаштувати основний рушій ШІ →", "הגדרת המנוע הראשי של עוזר AI →", "Konfigurasi Enjin Utama Pembantu AI →"),
    testAssistBtn: pick20D("测试主引擎", "測試主引擎", "Test Primary Engine", "メインエンジンをテスト", "Ana Motoru Test Et", "Kiểm tra động cơ chính", "기본 엔진 테스트", "Testar Motor Principal", "Проверить основной движок", "Probar motor principal", "Haupt-Engine testen", "Tester le moteur principal", "Uji Mesin Utama", "ทดสอบเอนจินหลัก", "Testa motore principale", "Testuj główny silnik", "اختبار المحرك الرئيسي", "Перевірити основний рушій", "בדוק מנוע ראשי", "Uji Enjin Utama"),
    tabTrSettings: pick20D("翻译设置与引擎", "翻譯設定與引擎", "Translation & Engine", "翻訳設定とエンジン", "Çeviri ve Motor", "Cài đặt & Động cơ dịch", "번역 설정 및 엔진", "Tradução e Motor", "Настройки и движок", "Traducción y motor", "Übersetzung & Engine", "Traduction et moteur", "Pengaturan & Mesin", "การตั้งค่าและเอนจิน", "Traduzione e motore", "Tłumaczenie i silnik", "إعدادات الترجمة والمحرك", "Налаштування й рушій", "הגדרות תרגום ומנוע", "Tetapan & Enjin Terjemahan"),
    tabTrLogs: pick20D("翻译日志与诊断", "翻譯日誌與診斷", "Translation Logs", "翻訳ログと診断", "Çeviri Günlükleri", "Nhật ký dịch thuật", "번역 로그 및 진단", "Logs de Tradução", "Журнал переводов", "Registros de traducción", "Übersetzungsprotokolle", "Journaux de traduction", "Log Terjemahan", "บันทึกการแปล", "Log di traduzione", "Logi tłumaczeń", "سجلات الترجمة", "Журнал перекладів", "יומני תרגום", "Log Terjemahan"),
    followPrefix: pick20D("跟随主引擎", "跟隨主引擎", "Following primary", "メインに追従", "Ana motoru izliyor", "Theo động cơ chính", "기본 엔진 따름", "Seguindo principal", "Как основной", "Siguiendo al principal", "Folgt Haupt-Engine", "Suit le moteur principal", "Mengikuti utama", "ใช้ตามเอนจินหลัก", "Segue principale", "Jak główny", "يتبع الرئيسي", "Як основний", "עוקב אחר הראשי", "Ikut utama")
  };

  window.__mgyMountAIAssistTab = function (containerEl, mode) {
    if (!containerEl) return;
    ensureModalStyles();
    if (mode === "translate_logs" || mode === "logs") {
      state.activeTab = IS_EN ? "assist" : "translate";
      state.translateSubtab = "logs";
    } else if (mode === "translate") {
      state.activeTab = IS_EN ? "assist" : "translate";
      state.translateSubtab = "settings";
    } else {
      state.activeTab = "assist";
    }
    renderModalBody(containerEl);
    loadPrefs().then(() => {
      if (!containerEl.isConnected) return;
      const scroller = containerEl.closest(".mgy-sc-body");
      const prevTop = scroller ? scroller.scrollTop : 0;
      renderModalBody(containerEl);
      if (scroller) scroller.scrollTop = prevTop;
    });
  };

  function openModal() {
    if (typeof window.__mgyOpenSettingsCenter === "function") {
      window.__mgyOpenSettingsCenter("ai");
      return;
    }
    ensureModalStyles();
    closeModal();
    state.modalOpen = true;

    const backdrop = document.createElement("div");
    backdrop.id = "mgy-ai-backdrop";
    backdrop.setAttribute("data-mgy-ai-ui", "1");
    backdrop.addEventListener("click", (ev) => {
      if (ev.target === backdrop) closeModal();
    });

    const modal = document.createElement("div");
    modal.id = "mgy-ai-modal";
    modal.className = isDarkTheme() ? "dark" : "light";
    modal.setAttribute("role", "dialog");
    modal.setAttribute("aria-modal", "true");
    if (IS_RTL) modal.setAttribute("dir", "rtl");

    const hdr = document.createElement("div");
    hdr.className = "mgy-ai-hdr";
    const titleWrap = document.createElement("div");
    titleWrap.innerHTML = `<div style="font-weight:600;font-size:15px;">${escHtml(L.modalTitle)}</div><div id="mgy-ai-active-engine-sub" style="font-size:11.5px;opacity:0.65;margin-top:2px;"></div>`;
    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "mgy-ai-btn";
    closeBtn.textContent = "✕";
    closeBtn.addEventListener("click", closeModal);
    hdr.appendChild(titleWrap);
    hdr.appendChild(closeBtn);

    const tabs = document.createElement("div");
    tabs.className = "mgy-ai-tabs";
    const tabAssist = document.createElement("button");
    tabAssist.type = "button";
    tabAssist.className = "mgy-ai-tab" + (state.activeTab === "assist" ? " active" : "");
    tabAssist.textContent = pick20D("智能辅助", "智慧輔助", "AI Assist", "AI アシスト", "AI Yardımcı", "Trợ lý AI", "AI 어시스트", "Assistente de IA", "ИИ-ассистент", "Asistente IA", "KI-Assistent", "Assistant IA", "Asisten AI", "ผู้ช่วย AI", "Assistente AI", "Asystent AI", "مساعد AI", "ШІ-помічник", "עוזר AI", "Pembantu AI");

    const body = document.createElement("div");
    body.className = "mgy-ai-body";
    body.id = "mgy-ai-modal-body";

    const syncFallbackTabs = () => {
      tabAssist.classList.toggle("active", state.activeTab === "assist");
      if (tabTranslate) tabTranslate.classList.toggle("active", state.activeTab === "translate");
    };
    let tabTranslate = null;
    tabAssist.addEventListener("click", () => {
      state.activeTab = "assist";
      syncFallbackTabs();
      renderModalBody(body);
    });
    tabs.appendChild(tabAssist);
    if (!IS_EN) {
      tabTranslate = document.createElement("button");
      tabTranslate.type = "button";
      tabTranslate.className = "mgy-ai-tab" + (state.activeTab === "translate" ? " active" : "");
      tabTranslate.textContent = pick20D("智能翻译", "智慧翻譯", "Smart Translation", "スマート翻訳", "Akıllı Çeviri", "Dịch thông minh", "스마트 번역", "Tradução Inteligente", "Умный перевод", "Traducción inteligente", "Intelligente Übersetzung", "Traduction intelligente", "Terjemahan Cerdas", "แปลภาษาอัจฉริยะ", "Traduzione intelligente", "Inteligentne tłumaczenie", "الترجمة الذكية", "Розумний переклад", "תרגום חכם", "Terjemahan Pintar");
      tabTranslate.addEventListener("click", () => {
        state.activeTab = "translate";
        syncFallbackTabs();
        renderModalBody(body);
      });
      tabs.appendChild(tabTranslate);
    } else {
      state.activeTab = "assist";
      syncFallbackTabs();
    }
    modal.appendChild(hdr);
    modal.appendChild(tabs);
    modal.appendChild(body);
    backdrop.appendChild(modal);
    document.body.appendChild(backdrop);

    fallbackEscHandler = (ev) => {
      if (ev.key === "Escape") closeModal();
    };
    document.addEventListener("keydown", fallbackEscHandler);

    loadPrefs().then(() => {
      const sub = document.getElementById("mgy-ai-active-engine-sub");
      if (sub) sub.textContent = state.modelName ? (L.curEnginePrefix + state.modelName + (!IS_EN ? (" · " + L.targetLangPrefix + effectiveTargetLang()) : "")) : "";
      if (state.modalOpen) renderModalBody(body);
    });
    renderModalBody(body);
  }

  function closeModal() {
    state.modalOpen = false;
    if (fallbackEscHandler) {
      document.removeEventListener("keydown", fallbackEscHandler);
      fallbackEscHandler = null;
    }
    const existing = document.getElementById("mgy-ai-backdrop");
    if (existing) existing.remove();
  }

  function escHtml(s) {
    return String(s || "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  }

  function effectiveEngineDisplayLabel(forTranslate) {
    if (forTranslate) {
      const trMode = String(state.prefs.translateEngineMode || "").toLowerCase();
      if (!trMode || trMode === "inherit") {
        const base = effectiveEngineDisplayLabel(false);
        return L2.followPrefix + " · " + base;
      }
      if (activeMachineName()) return activeMachineName();
      if (state.translateUsingCustomEngine) return state.translateModelName || QL.engineUnset;
      if (trMode === "builtin") return state.translateModelName || QL.engineBuiltin;
      return QL.engineUnset;
    }
    if (state.usingCustomEngine) return state.modelName || QL.engineUnset;
    if (String(state.prefs.engineMode || "").toLowerCase() === "builtin") return state.modelName || QL.engineBuiltin;
    return QL.engineUnset;
  }

  function renderModalBody(body) {
    if (!body) return;
    body.textContent = "";
    const sub = document.getElementById("mgy-ai-active-engine-sub");
    if (sub) {
      sub.textContent = effectiveEngineDisplayLabel(state.activeTab === "translate") + (!IS_EN && state.activeTab === "translate" ? (" · " + effectiveTargetLang()) : "");
    }
    if (!IS_EN && state.activeTab === "translate") {
      renderTranslateTab(body);
    } else {
      renderAssistTab(body);
    }
  }

  function appendToggleRows(card, toggleDefs) {
    toggleDefs.forEach(([key, title, subText]) => {
      const row = document.createElement("div");
      row.className = "mgy-ai-row";
      const left = document.createElement("div");
      left.style.cssText = "min-width:0;flex:1 1 auto;";
      let hookBadgeHtml = "";
      if (key === "postCompactRehydrateEnabled" && state.prefs[key] && state.status) {
        const installed = !!state.status.rehydrateHookInstalled;
        hookBadgeHtml = `<span class="mgy-ai-badge ${installed ? "ok" : "skip"}" data-rehydrate-badge="1">${escHtml(installed ? L.hookReady : L.hookPending)}</span>`;
      }
      left.innerHTML = `<div class="mgy-ai-label"><span>${escHtml(title)}</span>${hookBadgeHtml}</div><div class="mgy-ai-sub">${escHtml(subText)}</div>`;
      const sw = document.createElement("button");
      sw.type = "button";
      sw.className = "mgy-ai-switch";
      sw.setAttribute("role", "switch");
      sw.setAttribute("aria-checked", state.prefs[key] ? "true" : "false");
      sw.innerHTML = `<span class="mgy-ai-switch-thumb"></span>`;
      sw.addEventListener("click", async () => {
        const prevVal = sw.getAttribute("aria-checked") === "true";
        const nextVal = !prevVal;
        sw.setAttribute("aria-checked", nextVal ? "true" : "false");
        const patch = {};
        patch[key] = nextVal;
        try {
          await savePrefsPatch(patch);
          state.cache.clear();
          scheduleDomScan();
          if (key === "postCompactRehydrateEnabled") {
            const labelEl = left.querySelector(".mgy-ai-label");
            const oldBadge = labelEl && labelEl.querySelector("[data-rehydrate-badge]");
            if (oldBadge) oldBadge.remove();
            if (nextVal && state.status && labelEl) {
              const b = document.createElement("span");
              const okHook = !!state.status.rehydrateHookInstalled;
              b.className = "mgy-ai-badge " + (okHook ? "ok" : "skip");
              b.setAttribute("data-rehydrate-badge", "1");
              b.textContent = okHook ? L.hookReady : L.hookPending;
              labelEl.appendChild(b);
            }
          }
          if (typeof window.__mgyFlashCenterSyncPill === "function") {
            window.__mgyFlashCenterSyncPill(IS_EN ? "Synced" : IS_TR ? "Eşitlendi" : IS_VI ? "Đã đồng bộ" : IS_KO ? "동기화됨" : IS_PT_BR ? "Sincronizado" : IS_RU ? "Синхронизировано" : IS_ES ? "Sincronizado" : IS_DE ? "Synchronisiert" : IS_FR ? "Synchronisé" : IS_ID ? "Tersinkron" : IS_TH ? "ซิงค์แล้ว" : IS_IT ? "Sincronizzato" : IS_PL ? "Zsynchronizowano" : IS_AR ? "تمت المزامنة" : IS_UK ? "Синхронізовано" : IS_HE ? "סונכרן" : IS_MS ? "Disegerakkan" : IS_JA ? "同期済み" : IS_ZH_HANT ? "已同步" : "已同步", false);
          }
        } catch (_) {
          sw.setAttribute("aria-checked", prevVal ? "true" : "false");
          if (typeof window.__mgyFlashCenterSyncPill === "function") {
            window.__mgyFlashCenterSyncPill(IS_EN ? "Save failed" : IS_TR ? "Kaydetme başarısız" : IS_VI ? "Lưu thất bại" : IS_KO ? "저장 실패" : IS_PT_BR ? "Falha ao salvar" : IS_RU ? "Ошибка сохранения" : IS_ES ? "Error al guardar" : IS_DE ? "Speichern fehlgeschlagen" : IS_FR ? "Échec de l'enregistrement" : IS_ID ? "Gagal menyimpan" : IS_TH ? "บันทึกไม่สำเร็จ" : IS_IT ? "Salvataggio non riuscito" : IS_PL ? "Zapisywanie nie powiodło się" : IS_AR ? "فشل الحفظ" : IS_UK ? "Помилка збереження" : IS_HE ? "השמירה נכשלה" : IS_MS ? "Gagal menyimpan" : IS_JA ? "保存失敗" : IS_ZH_HANT ? "儲存失敗" : "保存失败", true);
          }
        }
      });
      row.appendChild(left);
      row.appendChild(sw);
      card.appendChild(row);
    });
  }

  function renderAssistTab(body) {
    const card1 = document.createElement("div");
    card1.className = "mgy-ai-card";
    card1.innerHTML = `<div style="font-weight:600;font-size:12.5px;opacity:0.8;">${escHtml(L2.secAssist)}</div>`;
    appendToggleRows(card1, [
      ["nextPromptEnabled", L.tNextPrompt, L.tNextPromptSub],
      ["postCompactRehydrateEnabled", L.tRehydrate, L.tRehydrateSub]
    ]);
    body.appendChild(card1);

    const card2 = document.createElement("div");
    card2.className = "mgy-ai-card";
    body.appendChild(card2);
    renderEngineCardInto(card2, "assist", body);
  }

  function renderTranslateTab(body) {
    // Subtab switcher inside Smart Translation: Translation & Engine | Translation Logs
    const subBar = document.createElement("div");
    subBar.className = "mgy-ai-chips";
    subBar.style.marginBottom = "2px";
    [
      ["settings", L2.tabTrSettings],
      ["logs", L2.tabTrLogs]
    ].forEach(([stKey, stLabel]) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "mgy-ai-chip" + (state.translateSubtab === stKey ? " active" : "");
      btn.textContent = stLabel;
      btn.addEventListener("click", () => {
        if (state.translateSubtab === stKey) return;
        state.translateSubtab = stKey;
        renderModalBody(body);
      });
      subBar.appendChild(btn);
    });
    body.appendChild(subBar);

    if (state.translateSubtab === "logs") {
      renderLogsTab(body);
      return;
    }

    // 1. Translation Toggles Card
    const card1 = document.createElement("div");
    card1.className = "mgy-ai-card";
    card1.innerHTML = `<div style="font-weight:600;font-size:12.5px;opacity:0.8;">${escHtml(L2.secTranslate)}</div>`;
    appendToggleRows(card1, [
      ["titleTranslateEnabled", L.tTitle, L.tTitleSub],
      ["stepPlanTranslateEnabled", L.tStepPlan, L.tStepPlanSub],
      ["focusTranslateEnabled", L.tFocus, L.tFocusSub],
      ["stepDetailTranslateEnabled", L.tDetail, L.tDetailSub],
      ["chapterTitleTranslateEnabled", L.tChapter, L.tChapterSub],
      ["swarmTranslateEnabled", L.tSwarm, L.tSwarmSub],
      ["voiceSummaryTranslateEnabled", L.tVoiceSummary, L.tVoiceSummarySub]
    ]);

    // Target language selector (defaults to Follow System / Auto)
    const langRow = document.createElement("div");
    langRow.className = "mgy-ai-row";
    const langLeft = document.createElement("div");
    langLeft.className = "mgy-ai-label";
    langLeft.textContent = L.tLang;
    const langSel = document.createElement("select");
    langSel.className = "mgy-ai-select";
    langSel.style.width = "200px";
    [
      ["", L.langAuto],
      ["zh-Hans", "简体中文 (zh-Hans)"],
      ["zh-Hant", "繁體中文 (zh-Hant)"],
      ["ja", "日本語 (ja)"],
      ["ko", "한국어 (ko)"],
      ["vi", "Tiếng Việt (vi)"],
      ["pt-BR", "Português (Brasil) (pt-BR)"],
      ["ru", "Русский (ru)"],
      ["es", "Español (es)"],
      ["de", "Deutsch (de)"],
      ["fr", "Français (fr)"],
      ["id", "Bahasa Indonesia (id)"],
      ["th", "ภาษาไทย (th)"],
      ["it", "Italiano (it)"],
      ["pl", "Polski (pl)"],
      ["ar", "العربية (ar)"],
      ["uk", "Українська (uk)"],
      ["he", "עברית (he)"],
      ["ms", "Bahasa Melayu (ms)"],
      ["tr", "Türkçe (tr)"],
      ["en", "English (en)"]
    ].forEach(([val, label]) => {
      const o = document.createElement("option");
      o.value = val;
      o.textContent = label;
      langSel.appendChild(o);
    });
    langSel.value = state.prefs.titleTranslateLang || "";
    langSel.addEventListener("change", async () => {
      const prevLang = state.prefs.titleTranslateLang || "";
      try {
        await savePrefsPatch({ titleTranslateLang: langSel.value });
        state.cache.clear();
        scheduleDomScan();
        if (typeof window.__mgyFlashCenterSyncPill === "function") {
          window.__mgyFlashCenterSyncPill(IS_EN ? "Synced" : IS_TR ? "Eşitlendi" : IS_VI ? "Đã đồng bộ" : IS_KO ? "동기화됨" : IS_PT_BR ? "Sincronizado" : IS_RU ? "Синхронизировано" : IS_ES ? "Sincronizado" : IS_DE ? "Synchronisiert" : IS_FR ? "Synchronisé" : IS_ID ? "Tersinkron" : IS_TH ? "ซิงค์แล้ว" : IS_IT ? "Sincronizzato" : IS_PL ? "Zsynchronizowano" : IS_AR ? "تمت المزامنة" : IS_UK ? "Синхронізовано" : IS_HE ? "סונכרן" : IS_MS ? "Disegerakkan" : IS_JA ? "同期済み" : IS_ZH_HANT ? "已同步" : "已同步", false);
        }
      } catch (_) {
        langSel.value = prevLang;
        if (typeof window.__mgyFlashCenterSyncPill === "function") {
          window.__mgyFlashCenterSyncPill(IS_EN ? "Save failed" : IS_TR ? "Kaydetme başarısız" : IS_VI ? "Lưu thất bại" : IS_KO ? "저장 실패" : IS_PT_BR ? "Falha ao salvar" : IS_RU ? "Ошибка сохранения" : IS_ES ? "Error al guardar" : IS_DE ? "Speichern fehlgeschlagen" : IS_FR ? "Échec de l'enregistrement" : IS_ID ? "Gagal menyimpan" : IS_TH ? "บันทึกไม่สำเร็จ" : IS_IT ? "Salvataggio non riuscito" : IS_PL ? "Zapisywanie nie powiodło się" : IS_AR ? "فشل الحفظ" : IS_UK ? "Помилка збереження" : IS_HE ? "השמירה נכשלה" : IS_MS ? "Gagal menyimpan" : IS_JA ? "保存失敗" : IS_ZH_HANT ? "儲存失敗" : "保存失败", true);
        }
      }
    });
    langRow.appendChild(langLeft);
    langRow.appendChild(langSel);
    card1.appendChild(langRow);
    body.appendChild(card1);

    // 2. Translation Engine Card (defaults to following primary AI Assist engine)
    const card2 = document.createElement("div");
    card2.className = "mgy-ai-card";
    body.appendChild(card2);
    renderEngineCardInto(card2, "translate", body);
  }

  function renderEngineCardInto(card2, target, rootBody) {
    const isTr = target === "translate";
    let pendingClearKey = null;
    let draftVersion = 0;
    card2.textContent = "";
    const card2Header = document.createElement("div");
    card2Header.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;";
    card2Header.innerHTML = `<div style="font-weight:600;font-size:12.5px;opacity:0.8;">${escHtml(isTr ? L2.secTranslateEngine : L2.secAssistEngine)}</div>`;
    card2.appendChild(card2Header);

    const baseProviders = state.providers.length ? state.providers : [
      { id: "openai", name: IS_EN ? "OpenAI-Compatible API" : (IS_TR ? "OpenAI Uyumlu API" : (IS_VI ? "API tương thích OpenAI" : (IS_KO ? "OpenAI 호환 API" : (IS_PT_BR ? "API compatível com OpenAI" : (IS_RU ? "OpenAI-совместимый API" : (IS_ES ? "API compatible con OpenAI" : (IS_DE ? "OpenAI-kompatible API" : (IS_FR ? "API compatible OpenAI" : (IS_ID ? "API Kompatibel OpenAI" : (IS_TH ? "API ที่รองรับ OpenAI" : (IS_IT ? "API compatibile OpenAI" : (IS_PL ? "API zgodne z OpenAI" : (IS_AR ? "واجهة API متوافقة مع OpenAI" : (IS_UK ? "OpenAI-сумісний API" : (IS_HE ? "API תואם OpenAI" : (IS_MS ? "API Serasi OpenAI" : (IS_JA ? "OpenAI 互換 API" : (IS_ZH_HANT ? "OpenAI 相容介面" : "OpenAI 兼容接口")))))))))))))))))), defaultBaseUrl: "https://api.openai.com/v1", defaultModel: "gpt-6-luna", requiresApiKey: true, supportsModelFetch: true, endpointPresets: [
        { id: "deepseek", label: "DeepSeek", baseUrl: "https://api.deepseek.com/v1", defaultModel: "deepseek-flash" }
      ] },
      { id: "builtin", name: IS_EN ? "Antigravity Built-in" : (IS_TR ? "Antigravity Dahili" : (IS_VI ? "Antigravity tích hợp" : (IS_KO ? "Antigravity 기본 내장" : (IS_PT_BR ? "Antigravity Integrado" : (IS_RU ? "Встроенный Antigravity" : (IS_ES ? "Antigravity integrado" : (IS_DE ? "Antigravity Integriert" : (IS_FR ? "Antigravity intégré" : (IS_ID ? "Antigravity Bawaan" : (IS_TH ? "Antigravity ในตัว" : (IS_IT ? "Antigravity integrato" : (IS_PL ? "Wbudowany Antigravity" : (IS_AR ? "Antigravity المدمج" : (IS_UK ? "Вбудований Antigravity" : (IS_HE ? "Antigravity מובנה" : (IS_MS ? "Antigravity Terbina Dalam" : (IS_JA ? "Antigravity 内蔵" : (IS_ZH_HANT ? "Antigravity 內建" : "Antigravity 内置")))))))))))))))))), defaultModel: "gemini-3.5-flash-lite", requiresApiKey: false, notice: L.builtinNotice }
    ];
    const providers = baseProviders.filter((spec) => isTr || spec.translationOnly !== true).map((spec) => {
      const custom = spec.id !== "builtin";
      return {
        ...spec,
        translationOnly: spec.translationOnly === true,
        usesModel: spec.usesModel ?? custom,
        usesBaseUrl: spec.usesBaseUrl ?? custom,
        acceptsApiKey: spec.acceptsApiKey ?? custom
      };
    });
    if (isTr) providers.unshift({ id: "inherit", name: L2.optFollowAssist });

    let curMode = isTr
      ? (state.prefs.translateEngineMode || "inherit").toLowerCase()
      : (state.prefs.engineMode || "openai").toLowerCase();
    const provSel = document.createElement("select");
    provSel.className = "mgy-ai-select";
    providers.forEach((p) => {
      const o = document.createElement("option");
      o.value = p.id;
      const tag = p.translationOnly ? (p.acceptsApiKey ? L2.mtLabel : L2.mtFree) : "";
      o.textContent = (p.name || p.id) + (tag ? " · " + tag : "");
      provSel.appendChild(o);
    });
    provSel.value = providers.some((p) => p.id === curMode) ? curMode : providers[0]?.id || "";
    provSel.disabled = !providers.length;

    const provRow = document.createElement("div");
    provRow.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;display:flex;justify-content:space-between;gap:8px;"><span>${escHtml(L.provider)}</span><span style="opacity:0.85;"></span></div>`;
    const activeLabel = provRow.firstElementChild.lastElementChild;
    activeLabel.textContent = effectiveEngineDisplayLabel(isTr);
    provRow.appendChild(provSel);
    card2.appendChild(provRow);

    const followNoticeBox = document.createElement("div");
    followNoticeBox.style.cssText = "display:none;flex-direction:column;gap:8px;padding:10px 12px;border-radius:8px;border:1px solid rgba(99,102,241,0.32);background:rgba(99,102,241,0.09);color:inherit;font-size:12px;line-height:1.5;";
    card2.appendChild(followNoticeBox);

    const builtinNoticeBox = document.createElement("div");
    builtinNoticeBox.id = "mgy-ai-builtin-notice";
    builtinNoticeBox.style.cssText = "display:none;padding:9px 11px;border-radius:8px;border:1px solid rgba(245,158,11,0.38);background:rgba(245,158,11,0.10);color:inherit;font-size:11.5px;line-height:1.5;";
    card2.appendChild(builtinNoticeBox);

    const customWrap = document.createElement("div");
    customWrap.style.cssText = "display:flex;flex-direction:column;gap:10px;";

    const presetsWrap = document.createElement("div");
    const baseInput = document.createElement("input");
    baseInput.className = "mgy-ai-input";
    baseInput.value = isTr ? (state.prefs.translateCustomBaseUrl || "") : (state.prefs.customBaseUrl || "");
    const keyInput = document.createElement("input");
    keyInput.className = "mgy-ai-input";
    keyInput.type = "password";
    keyInput.autocomplete = "off";
    const keyInfoRow = document.createElement("div");
    keyInfoRow.style.cssText = "display:flex;align-items:center;justify-content:space-between;font-size:11.5px;opacity:0.75;margin-top:4px;";
    const modelInput = document.createElement("input");
    modelInput.className = "mgy-ai-input";
    modelInput.value = isTr ? (state.prefs.translateCustomModel || "") : (state.prefs.customModel || "");
    const recChipsWrap = document.createElement("div");
    recChipsWrap.className = "mgy-ai-chips";
    recChipsWrap.style.cssText = "display:none;margin-top:8px;";
    const remoteModelsWrap = document.createElement("div");
    remoteModelsWrap.style.cssText = "display:none;flex-direction:column;gap:6px;margin-top:10px;padding:8px 10px;border-radius:8px;border:1px solid var(--mgy-border,rgba(148,163,184,0.18));background:var(--secondary,rgba(148,163,184,0.05));";

    function syncModelChipActiveStates() {
      const curModel = (modelInput.value || "").trim();
      recChipsWrap.querySelectorAll("button[data-model-id]").forEach((btn) => {
        btn.classList.toggle("active", btn.getAttribute("data-model-id") === curModel);
      });
      remoteModelsWrap.querySelectorAll("button[data-model-id]").forEach((btn) => {
        btn.classList.toggle("active", btn.getAttribute("data-model-id") === curModel);
      });
    }

    function currentSpec() {
      return providers.find((p) => p.id === provSel.value);
    }

    function originSlotKeyFor(modeId, rawUrl, useActiveFallback = true) {
      const m = String(modeId || "").trim().toLowerCase();
      if (!m || m === "builtin" || m === "inherit") return "";
      const sp = providers.find((p) => p.id === m);
      if (!sp?.acceptsApiKey) return "";
      if (m === "deepl" && !String(rawUrl || "").trim()) {
        if (useActiveFallback && isTr && state.prefs.translateEngineMode === m) {
          return originSlotKeyFor(m, String(state.prefs.translateCustomBaseUrl || "").trim() || "https://api.deepl.com");
        }
        const free = "deepl|https://api-free.deepl.com";
        const pro = "deepl|https://api.deepl.com";
        return state.savedKeySlots[free] && !state.savedKeySlots[pro] ? free : pro;
      }
      const eff = String(rawUrl || "").trim() || (sp && sp.defaultBaseUrl) || "";
      if (!eff) return "";
      try {
        const u = new URL(eff);
        if (u.protocol !== "https:" && u.protocol !== "http:") return "";
        let port = u.port;
        if ((u.protocol === "https:" && port === "443") || (u.protocol === "http:" && port === "80")) port = "";
        const rawHost = u.hostname.toLowerCase();
        const host = rawHost.includes(":") && !rawHost.startsWith("[") ? "[" + rawHost + "]" : rawHost;
        return m + "|" + u.protocol + "//" + host + (port ? ":" + port : "");
      } catch (_) {
        return "";
      }
    }

    function savedProfileFor(modeId) {
      const m = String(modeId || "").trim().toLowerCase();
      if (!m || m === "builtin" || m === "inherit") return null;
      if (isTr) {
        const activeTr = String(state.prefs.translateEngineMode || "").trim().toLowerCase();
        if (activeTr === m) {
          const u = String(state.prefs.translateCustomBaseUrl || "").trim();
          const mod = String(state.prefs.translateCustomModel || "").trim();
          if (u || mod) return { baseUrl: u, model: mod };
        }
        const tpp = state.translateProviderProfiles && state.translateProviderProfiles[m];
        if (tpp && (String(tpp.baseUrl || "").trim() || String(tpp.model || "").trim())) {
          return { baseUrl: String(tpp.baseUrl || "").trim(), model: String(tpp.model || "").trim() };
        }
        const pp = state.providerProfiles && state.providerProfiles[m];
        if (pp && (String(pp.baseUrl || "").trim() || String(pp.model || "").trim())) {
          return { baseUrl: String(pp.baseUrl || "").trim(), model: String(pp.model || "").trim() };
        }
        return null;
      }
      const activeMode = String(state.prefs.engineMode || "").trim().toLowerCase() || "openai";
      if (activeMode === m) {
        const u = String(state.prefs.customBaseUrl || "").trim();
        const mod = String(state.prefs.customModel || "").trim();
        if (u || mod) return { baseUrl: u, model: mod };
      }
      const pp = state.providerProfiles && state.providerProfiles[m];
      if (pp && (String(pp.baseUrl || "").trim() || String(pp.model || "").trim())) {
        return { baseUrl: String(pp.baseUrl || "").trim(), model: String(pp.model || "").trim() };
      }
      return null;
    }

    function savedSlotProfileFor(modeId, rawUrl) {
      const slot = originSlotKeyFor(modeId, rawUrl);
      if (!slot) return null;
      const channelProf = savedProfileFor(modeId);
      if (channelProf && originSlotKeyFor(modeId, channelProf.baseUrl) === slot) {
        return channelProf;
      }
      const sp = state.slotProfiles && state.slotProfiles[slot];
      if (sp && (String(sp.baseUrl || "").trim() || String(sp.model || "").trim())) {
        return { baseUrl: String(sp.baseUrl || "").trim(), model: String(sp.model || "").trim() };
      }
      return null;
    }

    function currentSavedMaskedKey(spec, useActiveFallback = true) {
      if (!spec || spec.id === "builtin" || spec.id === "inherit") return "";
      const slot = originSlotKeyFor(spec.id, baseInput.value, useActiveFallback);
      const slots = state.savedKeySlots || {};
      if (slot && slots[slot]) return slots[slot];
      if (Object.keys(slots).length === 0) {
        if (isTr && state.translateHasCustomApiKey) {
          const activeTr = String(state.prefs.translateEngineMode || "").trim().toLowerCase();
          if (activeTr === spec.id && slot && slot === originSlotKeyFor(activeTr, state.prefs.translateCustomBaseUrl)) {
            return state.translateMaskedApiKey || "";
          }
        } else if (!isTr && state.hasCustomApiKey) {
          const activeMode = String(state.prefs.engineMode || "").trim().toLowerCase() || "openai";
          if (activeMode === spec.id && slot && slot === originSlotKeyFor(activeMode, state.prefs.customBaseUrl)) {
            return state.maskedApiKey || "";
          }
        }
      }
      return "";
    }

    function editDraft() {
      draftVersion++;
      feedback.textContent = "";
    }

    function editBaseUrl() {
      editDraft();
      const base = baseInput.value.trim();
      const slot = base && originSlotKeyFor(provSel.value, base);
      if (pendingClearKey && slot && slot !== pendingClearKey.origin) pendingClearKey = null;
      remoteModelsWrap.textContent = "";
      remoteModelsWrap.style.display = "none";
      syncCustomFields(false);
    }

    function syncCustomFields(fromProviderChange) {
      const spec = currentSpec();
      if (!spec) {
        builtinNoticeBox.textContent = L2.noProvider;
        builtinNoticeBox.style.display = "block";
        customWrap.style.display = "none";
        return;
      }
      const isInherit = !!(isTr && spec && spec.id === "inherit");
      const isBuiltin = !!(spec && spec.id === "builtin");

      if (isInherit) {
        followNoticeBox.style.display = "flex";
        followNoticeBox.textContent = "";
        const msgEl = document.createElement("div");
        msgEl.textContent = state.available ? L2.followActiveHint : L2.followUnsetHint;
        followNoticeBox.appendChild(msgEl);
        if (!state.available) {
          followNoticeBox.style.borderColor = "rgba(245,158,11,0.38)";
          followNoticeBox.style.background = "rgba(245,158,11,0.10)";
          const goBtn = document.createElement("button");
          goBtn.type = "button";
          goBtn.className = "mgy-ai-btn primary";
          goBtn.style.alignSelf = "flex-start";
          goBtn.textContent = L2.goAssistEngineBtn;
          goBtn.addEventListener("click", () => {
            if (typeof window.__mgyOpenSettingsCenter === "function" && !state.modalOpen) {
              window.__mgyOpenSettingsCenter("ai");
            } else {
              state.activeTab = "assist";
              renderModalBody(rootBody);
            }
          });
          followNoticeBox.appendChild(goBtn);
        } else {
          followNoticeBox.style.borderColor = "rgba(99,102,241,0.30)";
          followNoticeBox.style.background = "rgba(99,102,241,0.08)";
        }
      } else {
        followNoticeBox.style.display = "none";
      }

      const notice = spec.notice || (isBuiltin ? L.builtinNotice : "");
      builtinNoticeBox.textContent = [notice, spec.id === "deepl" ? L2.mtDeepL : ""].filter(Boolean).join(" ");
      builtinNoticeBox.style.display = builtinNoticeBox.textContent ? "block" : "none";
      const isNonCustom = !spec || spec.id === "builtin" || spec.id === "inherit";
      customWrap.style.display = spec.usesModel || spec.usesBaseUrl || spec.acceptsApiKey ? "flex" : "none";
      baseGroup.style.display = spec.usesBaseUrl ? "block" : "none";
      keyGroup.style.display = spec.acceptsApiKey ? "block" : "none";
      modelGroup.style.display = spec.usesModel ? "block" : "none";
      fetchBtn.style.display = spec.usesModel && spec.supportsModelFetch !== false ? "" : "none";
      baseGroup.firstElementChild.textContent = L.baseUrl + (spec.id === "deeplx" ? " · " + L2.required : "");
      keyGroup.firstElementChild.textContent = L.apiKey + (spec.translationOnly ? " · " + (spec.requiresApiKey ? L2.required : L2.mtOptional) : "");
      if (fromProviderChange) {
        const saved = savedProfileFor(spec.id);
        baseInput.value = spec.usesBaseUrl ? saved?.baseUrl || (spec.id === "deepl" ? "" : spec.defaultBaseUrl || "") : "";
        modelInput.value = spec.usesModel ? saved?.model || spec.defaultModel || "" : "";
        keyInput.value = "";
        pendingClearKey = null;
        remoteModelsWrap.textContent = "";
        remoteModelsWrap.style.display = "none";
      }
      if (isNonCustom) return;
      baseInput.placeholder = spec.id === "deepl" ? "Free / Pro" : spec.defaultBaseUrl || "";
      const savedMasked = spec.acceptsApiKey && !pendingClearKey ? currentSavedMaskedKey(spec) : "";
      keyInput.placeholder = savedMasked ? (L.apiKeySaved + savedMasked) : (spec.keyPlaceholder || "API Key");
      modelInput.placeholder = spec.defaultModel || "";

      presetsWrap.textContent = "";
      if (spec.usesBaseUrl && Array.isArray(spec.endpointPresets) && spec.endpointPresets.length) {
        presetsWrap.style.display = "block";
        const lbl = document.createElement("div");
        lbl.className = "mgy-ai-sub";
        lbl.style.marginBottom = "4px";
        lbl.textContent = L.presets;
        presetsWrap.appendChild(lbl);
        const chips = document.createElement("div");
        chips.className = "mgy-ai-chips";
        spec.endpointPresets.forEach((ep) => {
          const c = document.createElement("button");
          c.type = "button";
          c.className = "mgy-ai-chip" + ((baseInput.value || "").trim().toLowerCase() === (ep.baseUrl || "").trim().toLowerCase() ? " active" : "");
          c.textContent = ep.label;
          c.addEventListener("click", () => {
            const slotSaved = savedSlotProfileFor(spec.id, ep.baseUrl);
            baseInput.value = (slotSaved && slotSaved.baseUrl) ? slotSaved.baseUrl : ep.baseUrl;
            const restoredModel = (slotSaved && slotSaved.model) ? slotSaved.model : (ep.defaultModel || "");
            if (restoredModel) {
              modelInput.value = restoredModel;
            }
            keyInput.value = "";
            editBaseUrl();
          });
          chips.appendChild(c);
        });
        presetsWrap.appendChild(chips);
      } else {
        presetsWrap.style.display = "none";
      }

      keyInfoRow.textContent = "";
      if (savedMasked) {
        keyInfoRow.style.display = "flex";
        const s = document.createElement("span");
        s.textContent = L.apiKeySaved + savedMasked;
        const clr = document.createElement("button");
        clr.type = "button";
        clr.className = "mgy-ai-chip";
        clr.textContent = L.apiKeyClear;
        clr.addEventListener("click", () => {
          editDraft();
          pendingClearKey = { target, provider: spec.id, origin: originSlotKeyFor(spec.id, baseInput.value) };
          keyInput.value = "";
          syncCustomFields(false);
        });
        keyInfoRow.appendChild(s);
        keyInfoRow.appendChild(clr);
      } else {
        keyInfoRow.style.display = "none";
      }

      recChipsWrap.textContent = "";
      if (spec.usesModel && Array.isArray(spec.recommendedModels) && spec.recommendedModels.length) {
        recChipsWrap.style.display = "flex";
        spec.recommendedModels.forEach((mId) => {
          const c = document.createElement("button");
          c.type = "button";
          c.setAttribute("data-model-id", mId);
          c.className = "mgy-ai-chip" + (modelInput.value.trim() === mId ? " active" : "");
          c.textContent = mId;
          c.addEventListener("click", () => {
            editDraft();
            modelInput.value = mId;
            syncModelChipActiveStates();
          });
          recChipsWrap.appendChild(c);
        });
      } else {
        recChipsWrap.style.display = "none";
      }
      syncModelChipActiveStates();
    }

    const baseGroup = document.createElement("div");
    baseGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(L.baseUrl)}</div>`;
    baseGroup.appendChild(baseInput);

    const keyGroup = document.createElement("div");
    keyGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(L.apiKey)}</div>`;
    keyGroup.appendChild(keyInput);
    keyGroup.appendChild(keyInfoRow);

    keyInput.addEventListener("input", () => {
      editDraft();
      if (pendingClearKey) {
        pendingClearKey = null;
        syncCustomFields(false);
      }
    });
    baseInput.addEventListener("input", editBaseUrl);
    modelInput.addEventListener("input", () => {
      editDraft();
      syncModelChipActiveStates();
    });

    const modelGroup = document.createElement("div");
    const modelHdr = document.createElement("div");
    modelHdr.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:6px;";
    modelHdr.innerHTML = `<span class="mgy-ai-sub" style="margin-top:0;">${escHtml(L.modelId)}</span>`;
    const fetchBtn = document.createElement("button");
    fetchBtn.type = "button";
    fetchBtn.className = "mgy-ai-chip";
    fetchBtn.textContent = L.fetchModels;
    fetchBtn.disabled = !providers.length;
    fetchBtn.addEventListener("click", async () => {
      const spec = currentSpec();
      if (!spec?.usesModel || spec.supportsModelFetch === false) return;
      const base = baseInput.value;
      fetchBtn.disabled = true;
      fetchBtn.textContent = L.fetching;
      remoteModelsWrap.textContent = "";
      remoteModelsWrap.style.display = "none";
      try {
        const res = await fetch("/gateway/ai-assist/models", {
          method: "POST",
          credentials: "same-origin",
          headers: { ...aiAssistHeaders, "Content-Type": "application/json" },
          body: JSON.stringify({
            engineMode: provSel.value,
            customBaseUrl: baseInput.value.trim(),
            customApiKey: keyInput.value.trim()
          })
        });
        const data = await res.json();
        if (currentSpec() !== spec || baseInput.value !== base) return;
        const models = Array.isArray(data.models) ? data.models : [];
        remoteModelsWrap.style.display = "flex";
        if (data.error) {
          remoteModelsWrap.innerHTML = `<span style="color:var(--mgy-red,#f87171);font-size:11.5px;">${escHtml(data.error)}</span>`;
        } else if (!models.length) {
          remoteModelsWrap.innerHTML = `<span class="mgy-ai-sub" style="margin-top:0;">${IS_EN ? "No models returned" : (IS_TR ? "Model dönmedi" : (IS_VI ? "Không có mô hình nào trả về" : (IS_KO ? "반환된 모델 없음" : (IS_PT_BR ? "Nenhum modelo retornado" : (IS_RU ? "Модели не найдены" : (IS_ES ? "No se devolvieron modelos" : (IS_DE ? "Keine Modelle zurückgegeben" : (IS_FR ? "Aucun modèle renvoyé" : (IS_ID ? "Tidak ada model dikembalikan" : (IS_TH ? "ไม่พบโมเดลที่ส่งกลับ" : (IS_IT ? "Nessun modello restituito" : (IS_PL ? "Nie zwrócono żadnych modeli" : (IS_AR ? "لم يتم إرجاع أي نماذج" : (IS_UK ? "Моделі не знайдено" : (IS_HE ? "לא הוחזרו מודלים" : (IS_MS ? "Tiada model dikembalikan" : (IS_JA ? "モデルが返されませんでした" : (IS_ZH_HANT ? "未傳回模型" : "未返回模型"))))))))))))))))))}</span>`;
        } else {
          const shown = models.slice(0, 60);
          const cap = document.createElement("div");
          cap.className = "mgy-ai-sub";
          cap.style.cssText = "margin-top:0;font-size:11px;opacity:0.72;";
          cap.textContent = IS_EN
            ? `Fetched models (${models.length})`
            : (IS_TR ? `Alınan modeller (${models.length})` : (IS_VI ? `Mô hình đã lấy (${models.length})` : (IS_KO ? `가져온 모델 (${models.length})` : (IS_PT_BR ? `Modelos obtidos (${models.length})` : (IS_RU ? `Загруженные модели (${models.length})` : (IS_ES ? `Modelos obtenidos (${models.length})` : (IS_DE ? `Abgerufene Modelle (${models.length})` : (IS_FR ? `Modèles récupérés (${models.length})` : (IS_ID ? `Model diambil (${models.length})` : (IS_TH ? `ดึงโมเดลแล้ว (${models.length})` : (IS_IT ? `Modelli recuperati (${models.length})` : (IS_PL ? `Pobrane modele (${models.length})` : (IS_AR ? `النماذج المجلوبة (${models.length})` : (IS_UK ? `Отримані моделі (${models.length})` : (IS_HE ? `מודלים שנטענו (${models.length})` : (IS_MS ? `Model diambil (${models.length})` : (IS_JA ? `取得したモデル (${models.length})` : (IS_ZH_HANT ? `已取得的模型 (${models.length})` : `已获取的模型 (${models.length})`))))))))))))))))));
          const listBox = document.createElement("div");
          listBox.className = "mgy-ai-chips";
          listBox.style.cssText = "max-height:132px;overflow-y:auto;padding-top:2px;";
          shown.forEach((m) => {
            const c = document.createElement("button");
            c.type = "button";
            c.setAttribute("data-model-id", m.id);
            c.className = "mgy-ai-chip" + (modelInput.value.trim() === m.id ? " active" : "");
            c.textContent = m.id;
            c.addEventListener("click", () => {
              editDraft();
              modelInput.value = m.id;
              syncModelChipActiveStates();
            });
            listBox.appendChild(c);
          });
          remoteModelsWrap.appendChild(cap);
          remoteModelsWrap.appendChild(listBox);
        }
      } catch (err) {
        if (currentSpec() !== spec || baseInput.value !== base) return;
        remoteModelsWrap.style.display = "flex";
        remoteModelsWrap.innerHTML = `<span style="color:var(--mgy-red,#f87171);font-size:11.5px;">${escHtml(err.message)}</span>`;
      } finally {
        fetchBtn.disabled = false;
        fetchBtn.textContent = L.fetchModels;
      }
    });
    modelHdr.appendChild(fetchBtn);
    modelGroup.appendChild(modelHdr);
    modelGroup.appendChild(modelInput);
    modelGroup.appendChild(recChipsWrap);
    modelGroup.appendChild(remoteModelsWrap);

    customWrap.appendChild(presetsWrap);
    customWrap.appendChild(baseGroup);
    customWrap.appendChild(keyGroup);
    customWrap.appendChild(modelGroup);
    card2.appendChild(customWrap);

    provSel.addEventListener("change", () => {
      editDraft();
      syncCustomFields(true);
    });
    syncCustomFields(false);

    // Actions row + result feedback
    const feedback = document.createElement("div");
    feedback.setAttribute("role", "status");
    feedback.style.cssText = "font-size:12px;line-height:1.45;min-height:18px;";

    const actRow = document.createElement("div");
    actRow.style.cssText = "display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-top:4px;";

    const saveBtn = document.createElement("button");
    saveBtn.type = "button";
    saveBtn.className = "mgy-ai-btn primary";
    saveBtn.textContent = L.saveBtn;
    const testBtn = document.createElement("button");
    testBtn.type = "button";
    testBtn.className = "mgy-ai-btn";
    testBtn.textContent = isTr ? L2.saveTest : L2.testAssistBtn;
    saveBtn.disabled = testBtn.disabled = !providers.length;

    function buildPatch(test) {
      if (!isTr && test) return { testConnection: true, testTarget: "assist" };
      const spec = currentSpec();
      const mode = spec.id;
      const base = baseInput.value.trim();
      const key = keyInput.value.trim();
      // 空地址不表示换槽。提交时按网关即将使用的槽位再核对一次。
      const clear = !key && pendingClearKey && pendingClearKey.target === target &&
        pendingClearKey.provider === mode && pendingClearKey.origin &&
        pendingClearKey.origin === originSlotKeyFor(mode, base);
      if (isTr) {
        if (spec.translationOnly && spec.usesBaseUrl && !spec.defaultBaseUrl && !base) {
          throw new Error(`${spec.name} · Base URL · ${L2.required}`);
        }
        if (spec.translationOnly && spec.requiresApiKey && !key && (clear ? test : !currentSavedMaskedKey(spec, false))) {
          throw new Error(`${spec.name} · API Key · ${L2.required}`);
        }
        const patch = { translateEngineMode: mode === "inherit" ? "" : mode };
        if (spec.usesBaseUrl) patch.translateCustomBaseUrl = base;
        if (spec.usesModel) patch.translateCustomModel = modelInput.value.trim();
        if (spec.acceptsApiKey && (key || clear)) {
          patch.translateCustomApiKey = key;
          if (mode === "deepl" && !base && clear) {
            const activeUrl = state.prefs.translateEngineMode === "deepl"
              ? String(state.prefs.translateCustomBaseUrl || "").trim()
              : "";
            patch.translateCustomBaseUrl = activeUrl || pendingClearKey.origin.split("|")[1];
          }
        }
        if (test) Object.assign(patch, { testConnection: true, testTarget: "translate" });
        return patch;
      }
      const patch = { engineMode: mode };
      if (spec.usesBaseUrl) patch.customBaseUrl = base;
      if (spec.usesModel) patch.customModel = modelInput.value.trim();
      if (spec.acceptsApiKey && (key || clear)) patch.customApiKey = key;
      return patch;
    }

    async function submitEngine(test) {
      if (!currentSpec() || saveBtn.disabled) return;
      const submittedVersion = draftVersion;
      saveBtn.disabled = true;
      testBtn.disabled = true;
      provSel.disabled = true;
      if (test) testBtn.textContent = L.testing;
      feedback.textContent = "";
      const started = performance.now();
      try {
        const data = await savePrefsPatch(buildPatch(test));
        if (!test || isTr) {
          if (isTr || !String(state.prefs.translateEngineMode || "").trim()) state.cache.clear();
          activeLabel.textContent = effectiveEngineDisplayLabel(isTr);
          if (draftVersion === submittedVersion) {
            pendingClearKey = null;
            keyInput.value = "";
            if (isTr) baseInput.value = state.prefs.translateCustomBaseUrl || "";
          }
          syncCustomFields(false);
        }
        if (draftVersion !== submittedVersion) return;
        if (test) {
          const ms = data.testLatencyMs ?? Math.round(performance.now() - started);
          feedback.style.color = data.testOk ? "var(--mgy-green,#22c55e)" : "var(--mgy-red,#f87171)";
          feedback.textContent = `${data.testOk ? "✓" : "✗"} (${ms} ms) ${data.testMessage || data.error || L.noTranslationReturned}`;
          return;
        }
        const effName = isTr ? effectiveEngineDisplayLabel(true) : state.modelName;
        feedback.style.color = "var(--mgy-green,#22c55e)";
        feedback.textContent = "✓ " + L.savedOk + (effName ? (" (" + effName + ")") : "");
        if (typeof window.__mgyFlashCenterSyncPill === "function") {
          window.__mgyFlashCenterSyncPill(IS_EN ? "Synced" : IS_TR ? "Eşitlendi" : IS_VI ? "Đã đồng bộ" : IS_KO ? "동기화됨" : IS_PT_BR ? "Sincronizado" : IS_RU ? "Синхронизировано" : IS_ES ? "Sincronizado" : IS_DE ? "Synchronisiert" : IS_FR ? "Synchronisé" : IS_ID ? "Tersinkron" : IS_TH ? "ซิงค์แล้ว" : IS_IT ? "Sincronizzato" : IS_PL ? "Zsynchronizowano" : IS_AR ? "تمت المزامنة" : IS_UK ? "Синхронізовано" : IS_HE ? "סונכרן" : IS_MS ? "Disegerakkan" : IS_JA ? "同期済み" : IS_ZH_HANT ? "已同步" : "已同步", false);
        }
        if (isTr) scheduleDomScan();
      } catch (err) {
        if (draftVersion !== submittedVersion) return;
        feedback.style.color = "var(--mgy-red,#f87171)";
        feedback.textContent = "✗ " + err.message;
      } finally {
        saveBtn.disabled = false;
        provSel.disabled = false;
        testBtn.disabled = false;
        testBtn.textContent = isTr ? L2.saveTest : L2.testAssistBtn;
      }
    }
    saveBtn.addEventListener("click", () => submitEngine(false));
    testBtn.addEventListener("click", () => submitEngine(true));

    actRow.appendChild(saveBtn);
    actRow.appendChild(testBtn);
    card2.appendChild(actRow);
    card2.appendChild(feedback);
  }

  async function savePrefsPatch(patch) {
    const prevLang = effectiveTargetLang();
    const res = await fetch("/gateway/ai-assist/prefs", {
      method: "POST",
      credentials: "same-origin",
      headers: { ...aiAssistHeaders, "Content-Type": "application/json" },
      body: JSON.stringify(patch)
    });
    if (!res.ok) {
      const error = await res.json().catch(() => null);
      throw new Error(`HTTP ${res.status}${error?.error ? " · " + error.error : ""}`);
    }
    const data = await res.json();
    applyStatusPayload(data);
    state.loaded = true;
    updateFooterButtonDot();
    const langChanged = prevLang !== effectiveTargetLang();
    // T2-012: Immediately restore original DOM text/blocks/thoughts when any toggle turns OFF or language changes
    restoreDisabledTranslations(langChanged);
    // OPT-07: Connect or disconnect root MutationObserver dynamically according to active toggles
    syncTranslationObserver();
    if (isDomTranslationActive()) {
      scheduleDomScan();
    }
    const sub = document.getElementById("mgy-ai-active-engine-sub");
    if (sub) sub.textContent = effectiveEngineDisplayLabel(state.activeTab === "translate") + (!IS_EN && state.activeTab === "translate" ? (" · " + effectiveTargetLang()) : "");
    try { window.dispatchEvent(new CustomEvent("mgy-ai-prefs-updated", { detail: state.prefs })); } catch (_) {}
    return data;
  }

  function renderLogsTab(body) {
    const controls = document.createElement("div");
    controls.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;";

    const statusSel = document.createElement("select");
    statusSel.className = "mgy-ai-select";
    statusSel.style.width = "140px";
    [
      ["", L.logsStatusAll],
      ["error", L.logsStatusErr],
      ["cache_hit", L.logsStatusCache]
    ].forEach(([v, l]) => {
      const o = document.createElement("option");
      o.value = v;
      o.textContent = l;
      statusSel.appendChild(o);
    });
    statusSel.value = state.logStatusFilter;

    const btnWrap = document.createElement("div");
    btnWrap.style.cssText = "display:flex;gap:6px;";
    const refreshBtn = document.createElement("button");
    refreshBtn.type = "button";
    refreshBtn.className = "mgy-ai-btn";
    refreshBtn.textContent = L.logsRefresh;
    const clearBtn = document.createElement("button");
    clearBtn.type = "button";
    clearBtn.className = "mgy-ai-btn danger";
    clearBtn.textContent = L.logsClear;
    btnWrap.appendChild(refreshBtn);
    btnWrap.appendChild(clearBtn);
    controls.appendChild(statusSel);
    controls.appendChild(btnWrap);

    const chipsWrap = document.createElement("div");
    chipsWrap.className = "mgy-ai-chips";

    const listWrap = document.createElement("div");
    listWrap.style.cssText = "display:flex;flex-direction:column;gap:8px;";

    const note = document.createElement("div");
    note.className = "mgy-ai-sub";
    note.textContent = L.logsNote;

    body.appendChild(controls);
    body.appendChild(chipsWrap);
    body.appendChild(listWrap);
    body.appendChild(note);

    let logsReqSeq = 0;

    async function loadLogs() {
      const mySeq = ++logsReqSeq;
      listWrap.innerHTML = `<div class="mgy-ai-log-item" style="gap:8px;"><div class="mgy-sc-skel" style="height:14px;width:48%;"></div><div class="mgy-sc-skel" style="height:11px;width:72%;"></div><div class="mgy-ai-sub">${escHtml(L.loadingLogs)}</div></div>`;
      const params = new URLSearchParams({ limit: "100" });
      if (state.logModuleFilter) params.set("module", state.logModuleFilter);
      if (state.logStatusFilter) params.set("status", state.logStatusFilter);
      try {
        const res = await fetch("/gateway/ai-assist/logs?" + params.toString(), { credentials: "same-origin" });
        const data = await res.json();
        if (mySeq !== logsReqSeq || !listWrap.isConnected) return;
        chipsWrap.textContent = "";
        const allChip = document.createElement("button");
        allChip.type = "button";
        allChip.className = "mgy-ai-chip" + (!state.logModuleFilter ? " active" : "");
        allChip.textContent = `${L.logsFilterAll} (${data.total || 0})`;
        allChip.addEventListener("click", () => {
          state.logModuleFilter = "";
          loadLogs();
        });
        chipsWrap.appendChild(allChip);

        const byMod = data.byModule || {};
        Object.keys(byMod).sort().forEach((mod) => {
          const c = document.createElement("button");
          c.type = "button";
          c.className = "mgy-ai-chip" + (state.logModuleFilter === mod ? " active" : "");
          c.textContent = `${mod} (${byMod[mod]})`;
          c.addEventListener("click", () => {
            state.logModuleFilter = mod;
            loadLogs();
          });
          chipsWrap.appendChild(c);
        });

        listWrap.textContent = "";
        const entries = Array.isArray(data.entries) ? data.entries : [];
        if (!entries.length) {
          listWrap.innerHTML = `<div class="mgy-ai-sub" style="padding:16px 0;text-align:center;">${escHtml(L.logsEmpty)}</div>`;
          return;
        }
        entries.forEach((e) => {
          const item = document.createElement("div");
          item.className = "mgy-ai-log-item";
          const stClass = e.status === "ok" || e.status === "fallback_ok" ? "ok" : (e.status === "cache_hit" ? "cache" : (e.status === "error" ? "err" : "skip"));
          const timeStr = e.timestamp ? new Date(e.timestamp).toLocaleTimeString(IS_RTL ? "en-GB" : undefined) : "";
          const metaParts = [
            e.client || "gateway",
            e.model || e.provider || "",
            e.durationMs != null ? (e.durationMs + "ms") : "",
            L.logMetaTr(e.translated || 0, e.requested || 0, e.cacheHits || 0)
          ].filter(Boolean);

          item.innerHTML = `
            <div style="display:flex;align-items:center;justify-content:space-between;gap:6px;flex-wrap:wrap;">
              <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
                <span class="mgy-ai-badge mod">${escHtml(e.module || e.category || "")}</span>
                <span class="mgy-ai-badge ${stClass}">${escHtml(e.status || "")}</span>
                ${e.kind ? `<span class="mgy-ai-sub">${escHtml(e.kind)}</span>` : ""}
              </div>
              <span class="mgy-ai-sub">${escHtml(timeStr)}</span>
            </div>
            <div class="mgy-ai-sub">${escHtml(metaParts.join(" · "))}</div>
            ${e.error ? `<div style="color:var(--mgy-red,#f87171);font-size:11.5px;">${escHtml(e.error)}</div>` : ""}
          `;
          if (Array.isArray(e.samples) && e.samples.length) {
            e.samples.forEach((sm) => {
              const sEl = document.createElement("div");
              sEl.className = "mgy-ai-sample";
              sEl.innerHTML = `<div style="opacity:0.7;">${escHtml(sm.source || "")}</div>` +
                (sm.translated ? `<div style="margin-top:2px;">→ ${escHtml(sm.translated)}</div>` : "");
              item.appendChild(sEl);
            });
          }
          listWrap.appendChild(item);
        });
      } catch (err) {
        if (mySeq !== logsReqSeq || !listWrap.isConnected) return;
        listWrap.innerHTML = `<div style="color:var(--mgy-red,#f87171);">${escHtml(err.message)}</div>`;
      }
    }

    statusSel.addEventListener("change", () => {
      state.logStatusFilter = statusSel.value;
      loadLogs();
    });
    refreshBtn.addEventListener("click", loadLogs);
    clearBtn.addEventListener("click", async () => {
      await fetch("/gateway/ai-assist/logs", { method: "DELETE", credentials: "same-origin" });
      state.logModuleFilter = "";
      loadLogs();
    });
    loadLogs();
  }

  // ---- New Project: Create New Folder Enhancement (backed by /gateway/fs/dirs & /gateway/fs/mkdir) ----

  const NF = IS_EN ? {
    btn: "New Folder",
    pickerBtn: "+ New folder here",
    parentLabel: "Parent folder",
    nameLabel: "New folder name",
    namePh: "e.g. my-new-project",
    createAndAdd: "Create & Add",
    createAndSelect: "Create & Select",
    creating: "Creating...",
    cancel: "Cancel",
    emptyErr: "Please enter a folder name.",
    failed: "Failed to create folder."
  } : IS_TR ? {
    btn: "Yeni Klasör",
    pickerBtn: "+ Burada yeni klasör oluştur",
    parentLabel: "Üst klasör",
    nameLabel: "Yeni klasör adı",
    namePh: "örn. my-new-project",
    createAndAdd: "Oluştur ve Ekle",
    createAndSelect: "Oluştur ve Seç",
    creating: "Oluşturuluyor...",
    cancel: "İptal",
    emptyErr: "Lütfen bir klasör adı girin.",
    failed: "Klasör oluşturulamadı."
  } : IS_VI ? {
    btn: "Thư mục mới",
    pickerBtn: "+ Thư mục mới tại đây",
    parentLabel: "Thư mục cha",
    nameLabel: "Tên thư mục mới",
    namePh: "vd: my-new-project",
    createAndAdd: "Tạo & Thêm",
    createAndSelect: "Tạo & Chọn",
    creating: "Đang tạo...",
    cancel: "Hủy",
    emptyErr: "Vui lòng nhập tên thư mục.",
    failed: "Không thể tạo thư mục."
  } : IS_KO ? {
    btn: "새 폴더",
    pickerBtn: "+ 여기에 새 폴더 만들기",
    parentLabel: "상위 폴더",
    nameLabel: "새 폴더 이름",
    namePh: "예: my-new-project",
    createAndAdd: "생성 및 추가",
    createAndSelect: "생성 및 선택",
    creating: "생성 중...",
    cancel: "취소",
    emptyErr: "폴더 이름을 입력하세요.",
    failed: "폴더 생성에 실패했습니다."
  } : IS_PT_BR ? {
    btn: "Nova pasta",
    pickerBtn: "+ Nova pasta aqui",
    parentLabel: "Pasta pai",
    nameLabel: "Nome da nova pasta",
    namePh: "ex.: my-new-project",
    createAndAdd: "Criar e adicionar",
    createAndSelect: "Criar e selecionar",
    creating: "Criando...",
    cancel: "Cancelar",
    emptyErr: "Digite um nome para a pasta.",
    failed: "Falha ao criar a pasta."
  } : IS_RU ? {
    btn: "Новая папка",
    pickerBtn: "+ Новая папка здесь",
    parentLabel: "Родительская папка",
    nameLabel: "Название новой папки",
    namePh: "напр., my-new-project",
    createAndAdd: "Создать и добавить",
    createAndSelect: "Создать и выбрать",
    creating: "Создание...",
    cancel: "Отмена",
    emptyErr: "Введите название папки.",
    failed: "Не удалось создать папку."
  } : IS_ES ? {
    btn: "Nueva carpeta",
    pickerBtn: "+ Nueva carpeta aquí",
    parentLabel: "Carpeta superior",
    nameLabel: "Nombre de la nueva carpeta",
    namePh: "p. ej., my-new-project",
    createAndAdd: "Crear y agregar",
    createAndSelect: "Crear y seleccionar",
    creating: "Creando...",
    cancel: "Cancelar",
    emptyErr: "Ingresa un nombre para la carpeta.",
    failed: "No se pudo crear la carpeta."
  } : IS_DE ? {
    btn: "Neuer Ordner",
    pickerBtn: "+ Neuer Ordner hier",
    parentLabel: "Übergeordneter Ordner",
    nameLabel: "Name des neuen Ordners",
    namePh: "z. B. my-new-project",
    createAndAdd: "Erstellen & hinzufügen",
    createAndSelect: "Erstellen & auswählen",
    creating: "Wird erstellt...",
    cancel: "Abbrechen",
    emptyErr: "Bitte gib einen Ordnernamen ein.",
    failed: "Ordner konnte nicht erstellt werden."
  } : IS_FR ? {
    btn: "Nouveau dossier",
    pickerBtn: "+ Nouveau dossier ici",
    parentLabel: "Dossier parent",
    nameLabel: "Nom du nouveau dossier",
    namePh: "ex. mon-nouveau-projet",
    createAndAdd: "Créer et ajouter",
    createAndSelect: "Créer et sélectionner",
    creating: "Création...",
    cancel: "Annuler",
    emptyErr: "Veuillez saisir un nom de dossier.",
    failed: "Échec de la création du dossier."
  } : IS_ID ? {
    btn: "Folder Baru",
    pickerBtn: "+ Folder baru di sini",
    parentLabel: "Folder induk",
    nameLabel: "Nama folder baru",
    namePh: "mis. my-new-project",
    createAndAdd: "Buat & Tambahkan",
    createAndSelect: "Buat & Pilih",
    creating: "Membuat...",
    cancel: "Batal",
    emptyErr: "Masukkan nama folder.",
    failed: "Gagal membuat folder."
  } : IS_TH ? {
    btn: "โฟลเดอร์ใหม่",
    pickerBtn: "+ สร้างโฟลเดอร์ใหม่ที่นี่",
    parentLabel: "โฟลเดอร์หลัก",
    nameLabel: "ชื่อโฟลเดอร์ใหม่",
    namePh: "เช่น my-new-project",
    createAndAdd: "สร้างและเพิ่ม",
    createAndSelect: "สร้างและเลือก",
    creating: "กำลังสร้าง...",
    cancel: "ยกเลิก",
    emptyErr: "กรุณากรอกชื่อโฟลเดอร์",
    failed: "สร้างโฟลเดอร์ไม่สำเร็จ"
  } : IS_IT ? {
    btn: "Nuova cartella",
    pickerBtn: "+ Nuova cartella qui",
    parentLabel: "Cartella superiore",
    nameLabel: "Nome nuova cartella",
    namePh: "es. my-new-project",
    createAndAdd: "Crea e aggiungi",
    createAndSelect: "Crea e seleziona",
    creating: "Creazione...",
    cancel: "Annulla",
    emptyErr: "Inserisci un nome per la cartella.",
    failed: "Impossibile creare la cartella."
  } : IS_PL ? {
    btn: "Nowy folder",
    pickerBtn: "+ Nowy folder tutaj",
    parentLabel: "Folder nadrzędny",
    nameLabel: "Nazwa nowego folderu",
    namePh: "np. my-new-project",
    createAndAdd: "Utwórz i dodaj",
    createAndSelect: "Utwórz i wybierz",
    creating: "Tworzenie...",
    cancel: "Anuluj",
    emptyErr: "Wpisz nazwę folderu.",
    failed: "Nie udało się utworzyć folderu."
  } : IS_AR ? {
    btn: "مجلد جديد",
    pickerBtn: "+ مجلد جديد هنا",
    parentLabel: "المجلد الأب",
    nameLabel: "اسم المجلد الجديد",
    namePh: "مثل my-new-project",
    createAndAdd: "إنشاء وإضافة",
    createAndSelect: "إنشاء واختيار",
    creating: "جارٍ الإنشاء...",
    cancel: "إلغاء",
    emptyErr: "يرجى إدخال اسم المجلد.",
    failed: "فشل إنشاء المجلد."
  } : IS_UK ? {
    btn: "Нова тека",
    pickerBtn: "+ Нова тека тут",
    parentLabel: "Батьківська тека",
    nameLabel: "Назва нової теки",
    namePh: "напр., my-new-project",
    createAndAdd: "Створити й додати",
    createAndSelect: "Створити й обрати",
    creating: "Створення...",
    cancel: "Скасувати",
    emptyErr: "Введіть назву теки.",
    failed: "Не вдалося створити теку."
  } : IS_HE ? {
    btn: "תיקייה חדשה",
    pickerBtn: "+ תיקייה חדשה כאן",
    parentLabel: "תיקיית אב",
    nameLabel: "שם התיקייה החדשה",
    namePh: "לדוגמה: my-new-project",
    createAndAdd: "צור והוסף",
    createAndSelect: "צור ובחר",
    creating: "יוצר...",
    cancel: "ביטול",
    emptyErr: "יש להזין שם תיקייה.",
    failed: "יצירת התיקייה נכשלה."
  } : IS_MS ? {
    btn: "Folder Baharu",
    pickerBtn: "+ Folder baharu di sini",
    parentLabel: "Folder induk",
    nameLabel: "Nama folder baharu",
    namePh: "cth. my-new-project",
    createAndAdd: "Cipta & Tambah",
    createAndSelect: "Cipta & Pilih",
    creating: "Mencipta...",
    cancel: "Batal",
    emptyErr: "Sila masukkan nama folder.",
    failed: "Gagal mencipta folder."
  } : IS_JA ? {
    btn: "新規フォルダ",
    pickerBtn: "+ この場所に新規フォルダを作成",
    parentLabel: "親ディレクトリ",
    nameLabel: "フォルダ名",
    namePh: "例: my-new-project",
    createAndAdd: "作成して追加",
    createAndSelect: "作成して選択",
    creating: "作成中...",
    cancel: "キャンセル",
    emptyErr: "フォルダ名を入力してください。",
    failed: "フォルダの作成に失敗しました。"
  } : IS_ZH_HANT ? {
    btn: "新建資料夾",
    pickerBtn: "+ 在目前目錄新建資料夾",
    parentLabel: "上級目錄",
    nameLabel: "新資料夾名稱",
    namePh: "例如：my-new-project",
    createAndAdd: "建立並新增",
    createAndSelect: "建立並選擇",
    creating: "建立中...",
    cancel: "取消",
    emptyErr: "請輸入資料夾名稱。",
    failed: "建立資料夾失敗。"
  } : {
    btn: "新建文件夹",
    pickerBtn: "+ 在当前目录新建文件夹",
    parentLabel: "上级目录",
    nameLabel: "新文件夹名称",
    namePh: "例如：my-new-project",
    createAndAdd: "创建并添加",
    createAndSelect: "创建并选择",
    creating: "创建中...",
    cancel: "取消",
    emptyErr: "请输入文件夹名称。",
    failed: "创建文件夹失败。"
  };

  let cachedFsDirs = null;
  let autoSelectingFolder = false;

  async function fetchRecommendedDirs() {
    if (cachedFsDirs && Date.now() - cachedFsDirs.ts < 30000) return cachedFsDirs.data;
    const res = await fetch("/gateway/fs/dirs", { credentials: "same-origin" });
    if (!res.ok) throw new Error("HTTP " + res.status);
    const data = await res.json();
    cachedFsDirs = { ts: Date.now(), data: data };
    return data;
  }

  async function createLocalFolder(parentPath, name) {
    const res = await fetch("/gateway/fs/mkdir", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ parentPath: parentPath, name: name })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok || data.error) {
      throw new Error(data.error || ("HTTP " + res.status));
    }
    return data.path || (parentPath.replace(/\/+$/, "") + "/" + name);
  }

  function setNativeInputValue(inputEl, val) {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set;
    setter.call(inputEl, val);
    inputEl.dispatchEvent(new Event("input", { bubbles: true }));
    inputEl.dispatchEvent(new Event("change", { bubbles: true }));
  }

  function findFolderPickerOverlay() {
    const overlays = document.querySelectorAll('div[class*="z-[5100]"]');
    for (let i = overlays.length - 1; i >= 0; i--) {
      const el = overlays[i];
      const inp = el.querySelector("input");
      if (inp && !inp.closest('[data-mgy-ai-ui="1"]')) {
        return { overlay: el, input: inp };
      }
    }
    return null;
  }

  function findPickerConfirmButton(overlay) {
    if (!overlay) return null;
    const btns = overlay.querySelectorAll("button");
    for (let i = 0; i < btns.length; i++) {
      const b = btns[i];
      if (b.closest('[data-mgy-ai-ui="1"]')) continue;
      const t = (b.textContent || "").trim();
      if (t === "确定" || t === "確定" || t === "決定" || t === "OK") return b;
    }
    return null;
  }

  function selectCreatedFolderViaPicker(addBtn, createdPath) {
    return new Promise((resolve) => {
      autoSelectingFolder = true;
      addBtn.click();
      const startedAt = Date.now();
      const poll = () => {
        const found = findFolderPickerOverlay();
        if (found) {
          const confirmBtn = findPickerConfirmButton(found.overlay);
          if (confirmBtn) {
            found.overlay.style.opacity = "0";
            found.overlay.style.pointerEvents = "none";
            setNativeInputValue(found.input, createdPath);
            setTimeout(() => {
              confirmBtn.click();
              setTimeout(() => {
                autoSelectingFolder = false;
                resolve(true);
              }, 120);
            }, 60);
            return;
          }
        }
        if (Date.now() - startedAt > 2600) {
          autoSelectingFolder = false;
          resolve(false);
          return;
        }
        requestAnimationFrame(poll);
      };
      requestAnimationFrame(poll);
    });
  }

  function mountNewFolderInProjectStep() {
    const stepEl = document.querySelector('[data-testid="project-folder-selection-step"]');
    if (!stepEl) return;
    const addBtn = stepEl.querySelector('[data-testid="project-add-folder-button"]');
    if (!addBtn || !addBtn.parentElement) return;
    const btnRow = addBtn.parentElement;
    const outerCol = btnRow.parentElement;
    if (!outerCol) return;

    const isCloud = /Add Resource|添加资源/i.test(addBtn.textContent || "");
    const existingBtn = btnRow.querySelector('[data-mgy-new-folder-btn="1"]');
    const existingPanel = outerCol.querySelector('[data-mgy-new-folder-panel="1"]');
    if (isCloud) {
      if (existingBtn) existingBtn.style.display = "none";
      if (existingPanel) existingPanel.style.display = "none";
      return;
    }
    if (existingBtn) {
      existingBtn.style.display = "inline-flex";
      return;
    }

    const nfBtn = document.createElement("button");
    nfBtn.type = "button";
    nfBtn.setAttribute("data-mgy-new-folder-btn", "1");
    nfBtn.setAttribute("data-mgy-ai-ui", "1");
    nfBtn.className = addBtn.className;
    nfBtn.style.cssText = "border-left:1px solid rgba(148,163,184,0.22);display:inline-flex;align-items:center;justify-content:center;gap:6px;";
    nfBtn.innerHTML = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="flex:0 0 auto;"><path d="M12 10v6"/><path d="M9 13h6"/><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg><span>${escHtml(NF.btn)}</span>`;

    const panel = document.createElement("div");
    panel.setAttribute("data-mgy-new-folder-panel", "1");
    panel.setAttribute("data-mgy-ai-ui", "1");
    if (IS_RTL) panel.setAttribute("dir", "rtl");
    panel.style.cssText = "display:none;flex-direction:column;gap:8px;padding:10px 12px;border-top:1px solid rgba(148,163,184,0.2);background:rgba(148,163,184,0.06);font-size:12px;";
    panel.innerHTML = `
      <div style="display:flex;flex-direction:column;gap:4px;">
        <div style="opacity:0.72;font-size:11px;">${escHtml(NF.parentLabel)}</div>
        <div data-nf-chips style="display:flex;flex-wrap:wrap;gap:5px;"></div>
        <input data-nf-parent type="text" style="width:100%;box-sizing:border-box;padding:5px 8px;border-radius:6px;border:1px solid rgba(148,163,184,0.3);background:transparent;color:inherit;font-size:12px;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;outline:none;" />
      </div>
      <div style="display:flex;flex-direction:column;gap:4px;">
        <div style="opacity:0.72;font-size:11px;">${escHtml(NF.nameLabel)}</div>
        <input data-nf-name type="text" placeholder="${escHtml(NF.namePh)}" style="width:100%;box-sizing:border-box;padding:6px 8px;border-radius:6px;border:1px solid rgba(148,163,184,0.34);background:transparent;color:inherit;font-size:12.5px;outline:none;" />
      </div>
      <div data-nf-err style="display:none;color:#f87171;font-size:11.5px;"></div>
      <div style="display:flex;justify-content:flex-end;gap:6px;">
        <button data-nf-cancel type="button" style="padding:5px 10px;border-radius:6px;border:1px solid rgba(148,163,184,0.28);background:transparent;color:inherit;font-size:12px;cursor:pointer;">${escHtml(NF.cancel)}</button>
        <button data-nf-submit type="button" style="padding:5px 12px;border-radius:6px;border:none;background:#2563eb;color:#ffffff;font-size:12px;font-weight:500;cursor:pointer;">${escHtml(NF.createAndAdd)}</button>
      </div>
    `;

    const chipsEl = panel.querySelector("[data-nf-chips]");
    const parentInp = panel.querySelector("[data-nf-parent]");
    const nameInp = panel.querySelector("[data-nf-name]");
    const errEl = panel.querySelector("[data-nf-err]");
    const cancelBtn = panel.querySelector("[data-nf-cancel]");
    const submitBtn = panel.querySelector("[data-nf-submit]");
    let dirsLoaded = false;

    const loadDirsIntoPanel = async () => {
      if (dirsLoaded && parentInp.value.trim()) return;
      try {
        const d = await fetchRecommendedDirs();
        dirsLoaded = true;
        if (!parentInp.value.trim()) {
          parentInp.value = d.defaultDir || d.currentPath || d.homePath || "";
        }
        chipsEl.textContent = "";
        const recs = Array.isArray(d.recommendedDirs) ? d.recommendedDirs.slice(0, 4) : [];
        recs.forEach((r) => {
          const chip = document.createElement("button");
          chip.type = "button";
          chip.style.cssText = "padding:2px 7px;border-radius:999px;border:1px solid rgba(148,163,184,0.28);background:rgba(148,163,184,0.08);color:inherit;font-size:11px;cursor:pointer;max-width:180px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;";
          chip.textContent = r.displayPath || r.name || r.path;
          chip.title = r.path;
          chip.addEventListener("click", (ev) => {
            ev.preventDefault();
            ev.stopPropagation();
            parentInp.value = r.path;
            nameInp.focus();
          });
          chipsEl.appendChild(chip);
        });
      } catch (_) {}
    };

    const doSubmit = async () => {
      const name = (nameInp.value || "").trim();
      const parentPath = (parentInp.value || "").trim();
      errEl.style.display = "none";
      if (!name) {
        errEl.textContent = NF.emptyErr;
        errEl.style.display = "block";
        nameInp.focus();
        return;
      }
      submitBtn.disabled = true;
      submitBtn.textContent = NF.creating;
      try {
        const createdPath = await createLocalFolder(parentPath, name);
        panel.style.display = "none";
        nameInp.value = "";
        await selectCreatedFolderViaPicker(addBtn, createdPath);
      } catch (err) {
        errEl.textContent = (err && err.message) || NF.failed;
        errEl.style.display = "block";
      } finally {
        submitBtn.disabled = false;
        submitBtn.textContent = NF.createAndAdd;
      }
    };

    nfBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      const open = panel.style.display === "flex";
      panel.style.display = open ? "none" : "flex";
      errEl.style.display = "none";
      if (!open) {
        loadDirsIntoPanel();
        setTimeout(() => nameInp.focus(), 40);
      }
    });
    cancelBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      panel.style.display = "none";
      errEl.style.display = "none";
    });
    submitBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      doSubmit();
    });
    nameInp.addEventListener("keydown", (ev) => {
      ev.stopPropagation();
      if (ev.key === "Enter") {
        ev.preventDefault();
        doSubmit();
      } else if (ev.key === "Escape") {
        ev.preventDefault();
        panel.style.display = "none";
      }
    });
    parentInp.addEventListener("keydown", (ev) => {
      ev.stopPropagation();
      if (ev.key === "Enter") {
        ev.preventDefault();
        nameInp.focus();
      }
    });

    btnRow.appendChild(nfBtn);
    outerCol.appendChild(panel);
  }

  function mountNewFolderInInteractivePicker() {
    if (autoSelectingFolder) return;
    const found = findFolderPickerOverlay();
    if (!found) return;
    const { overlay, input } = found;
    if (overlay.querySelector('[data-mgy-picker-nf="1"]')) return;
    const headerRow = input.closest("div.flex") || input.parentElement;
    if (!headerRow || !headerRow.parentElement) return;

    const strip = document.createElement("div");
    strip.setAttribute("data-mgy-picker-nf", "1");
    strip.setAttribute("data-mgy-ai-ui", "1");
    strip.style.cssText = "display:flex;align-items:center;gap:6px;padding:6px 12px;border-bottom:1px solid rgba(148,163,184,0.18);background:rgba(148,163,184,0.05);font-size:12px;";

    const openBtn = document.createElement("button");
    openBtn.type = "button";
    openBtn.style.cssText = "background:transparent;border:none;color:#60a5fa;cursor:pointer;font-size:12px;padding:2px 4px;display:inline-flex;align-items:center;gap:4px;";
    openBtn.textContent = NF.pickerBtn;

    const formWrap = document.createElement("div");
    formWrap.style.cssText = "display:none;align-items:center;gap:6px;width:100%;";
    const nameInp = document.createElement("input");
    nameInp.type = "text";
    nameInp.placeholder = NF.namePh;
    nameInp.style.cssText = "flex:1 1 auto;min-width:0;padding:4px 8px;border-radius:6px;border:1px solid rgba(148,163,184,0.32);background:transparent;color:inherit;font-size:12px;outline:none;";
    const okBtn = document.createElement("button");
    okBtn.type = "button";
    okBtn.style.cssText = "flex:0 0 auto;padding:4px 10px;border-radius:6px;border:none;background:#2563eb;color:#fff;font-size:11.5px;font-weight:500;cursor:pointer;";
    okBtn.textContent = NF.createAndSelect;
    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.style.cssText = "flex:0 0 auto;padding:4px 8px;border-radius:6px;border:1px solid rgba(148,163,184,0.28);background:transparent;color:inherit;font-size:11.5px;cursor:pointer;";
    cancelBtn.textContent = NF.cancel;
    const errSpan = document.createElement("span");
    errSpan.style.cssText = "display:none;color:#f87171;font-size:11px;white-space:nowrap;";

    formWrap.appendChild(nameInp);
    formWrap.appendChild(okBtn);
    formWrap.appendChild(cancelBtn);
    formWrap.appendChild(errSpan);

    const doPickerCreate = async () => {
      const name = (nameInp.value || "").trim();
      errSpan.style.display = "none";
      if (!name) {
        errSpan.textContent = NF.emptyErr;
        errSpan.style.display = "inline";
        nameInp.focus();
        return;
      }
      const rawCur = (input.value || "").trim();
      let parentPath = rawCur;
      okBtn.disabled = true;
      okBtn.textContent = NF.creating;
      try {
        let createdPath;
        try {
          createdPath = await createLocalFolder(parentPath, name);
        } catch (firstErr) {
          const lastSlash = Math.max(parentPath.lastIndexOf("/"), parentPath.lastIndexOf("\\"));
          if (lastSlash > 0 && !parentPath.endsWith("/") && !parentPath.endsWith("\\")) {
            createdPath = await createLocalFolder(parentPath.slice(0, lastSlash), name);
          } else {
            throw firstErr;
          }
        }
        setNativeInputValue(input, createdPath);
        const confirmBtn = findPickerConfirmButton(overlay);
        if (confirmBtn) {
          setTimeout(() => confirmBtn.click(), 60);
        }
      } catch (err) {
        errSpan.textContent = (err && err.message) || NF.failed;
        errSpan.style.display = "inline";
      } finally {
        okBtn.disabled = false;
        okBtn.textContent = NF.createAndSelect;
      }
    };

    openBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      openBtn.style.display = "none";
      formWrap.style.display = "flex";
      setTimeout(() => nameInp.focus(), 20);
    });
    cancelBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      formWrap.style.display = "none";
      openBtn.style.display = "inline-flex";
      errSpan.style.display = "none";
    });
    okBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      doPickerCreate();
    });
    nameInp.addEventListener("keydown", (ev) => {
      ev.stopPropagation();
      if (ev.key === "Enter") {
        ev.preventDefault();
        doPickerCreate();
      } else if (ev.key === "Escape") {
        ev.preventDefault();
        formWrap.style.display = "none";
        openBtn.style.display = "inline-flex";
      }
    });

    strip.appendChild(openBtn);
    strip.appendChild(formWrap);
    headerRow.parentElement.insertBefore(strip, headerRow.nextSibling);
  }

  function mountNewFolderEnhancements() {
    mountNewFolderInProjectStep();
    mountNewFolderInInteractivePicker();
  }

  // ---- Boot & Observers ----

  function start() {
    loadPrefs();
    const mountedInitially = mountFooterButton();
    mountNewFolderEnhancements();
    checkCascadeNavigationForTitleSync();

    let uiMountRaf = false;
    const scheduleUiMountCheck = () => {
      if (uiMountRaf) return;
      uiMountRaf = true;
      requestAnimationFrame(() => {
        uiMountRaf = false;
        if (!document.getElementById("mgy-desktop-sidebar-extras")) {
          mountFooterButton();
        }
        mountNewFolderEnhancements();
        checkCascadeNavigationForTitleSync();
      });
    };

    // OPT-07: One-shot bootstrap observer (childList only, NO characterData) that disconnects
    // immediately once #mgy-desktop-sidebar-extras mounts into the sidebar footer.
    let bootMountObs = null;
    const ensureBootMountObserver = () => {
      if (document.getElementById("mgy-desktop-sidebar-extras")) {
        if (bootMountObs) { bootMountObs.disconnect(); bootMountObs = null; }
        return;
      }
      if (bootMountObs) return;
      bootMountObs = new MutationObserver(() => {
        if (mountFooterButton()) {
          if (bootMountObs) { bootMountObs.disconnect(); bootMountObs = null; }
        }
      });
      bootMountObs.observe(document.documentElement, { childList: true, subtree: true });
    };
    if (!mountedInitially) {
      ensureBootMountObserver();
    }

    // OPT-07: Heavy root translation observer (childList + characterData + aria-expanded) is ONLY
    // connected when at least one DOM translation feature toggle is enabled and targetLang != en.
    let translationObsActive = false;
    const translationObs = new MutationObserver((mutations) => {
      if (!isDomTranslationActive()) {
        syncTranslationObserver();
        return;
      }
      let sawExternal = false;
      let sawChildList = false;
      for (let i = 0; i < mutations.length; i++) {
        const mut = mutations[i];
        const t = mut.target;
        if (t && t.nodeType === 3) {
          const rec = state.textOrigMap.get(t);
          if (rec && t.nodeValue === rec.tr) continue;
        }
        if (t && t.nodeType === 1 && t.closest && t.closest('[data-mgy-ai-ui="1"]')) {
          continue;
        }
        sawExternal = true;
        if (mut.type === "childList") sawChildList = true;
        if (sawExternal && sawChildList) break;
      }
      if (!sawExternal) return;
      if (sawChildList) scheduleUiMountCheck();
      scheduleDomScan();
    });

    syncTranslationObserver = () => {
      const shouldObserve = isDomTranslationActive();
      if (shouldObserve && !translationObsActive) {
        translationObs.observe(document.documentElement, {
          childList: true,
          subtree: true,
          characterData: true,
          attributes: true,
          attributeFilter: ["aria-expanded"]
        });
        translationObsActive = true;
      } else if (!shouldObserve && translationObsActive) {
        translationObs.disconnect();
        translationObsActive = false;
      }
    };
    syncTranslationObserver();

    // Lightweight user-driven triggers for New Folder modal & sidebar re-mount when translation observer is OFF
    let clickMountTimer = null;
    document.addEventListener("click", () => {
      scheduleUiMountCheck();
      if (clickMountTimer) clearTimeout(clickMountTimer);
      clickMountTimer = setTimeout(() => {
        clickMountTimer = null;
        scheduleUiMountCheck();
        if (!document.getElementById("mgy-desktop-sidebar-extras")) {
          ensureBootMountObserver();
        }
      }, 150);
    }, { capture: true, passive: true });
    window.addEventListener("popstate", () => {
      scheduleUiMountCheck();
    }, { passive: true });

    // Track explicit user clicks on thinking triggers & general tab activity so idle/background
    // autonomous runs never spam LLM endpoints with hundreds of unviewed thinking blocks.
    let scrollScanTimer = null;
    const markActivity = () => {
      state.lastUserActivityAt = Date.now();
    };
    document.addEventListener("pointerdown", (ev) => {
      markActivity();
      const trig = ev.target && ev.target.closest ? ev.target.closest('[data-testid="thinking-collapsible-trigger"]') : null;
      if (trig) {
        // Clicking a collapsed trigger marks it as explicitly user-expanded
        if (trig.getAttribute("aria-expanded") !== "true") {
          state.userExpandedTriggers.add(trig);
        } else {
          state.userExpandedTriggers.delete(trig);
        }
      }
    }, { capture: true, passive: true });
    document.addEventListener("keydown", markActivity, { passive: true });
    document.addEventListener("wheel", () => {
      markActivity();
      if (isDomTranslationActive() && !scrollScanTimer) {
        scrollScanTimer = setTimeout(() => { scrollScanTimer = null; scheduleDomScan(); }, 280);
      }
    }, { passive: true });
    document.addEventListener("scroll", () => {
      markActivity();
      if (isDomTranslationActive() && !scrollScanTimer) {
        scrollScanTimer = setTimeout(() => { scrollScanTimer = null; scheduleDomScan(); }, 280);
      }
    }, { capture: true, passive: true });
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") {
        markActivity();
        if (!document.getElementById("mgy-desktop-sidebar-extras")) {
          ensureBootMountObserver();
        }
        if (isDomTranslationActive()) {
          scheduleDomScan();
        }
        if (Date.now() - quotaState.lastFetchedAt > 120000) {
          fetchQuotaSummary(false);
        }
      }
    });

    // Periodically refresh quota bar countdowns when visible (avoid redundant full trajectory dumps)
    setInterval(() => {
      pruneDetachedDomTracking();
      if (document.visibilityState === "visible") {
        checkCascadeNavigationForTitleSync();
        if (Date.now() - quotaState.lastFetchedAt > 180000) {
          fetchQuotaSummary(false);
        } else if (!quotaState.collapsed && quotaState.groups.length) {
          renderQuotaCard();
        }
      }
    }, 30000);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
})();
