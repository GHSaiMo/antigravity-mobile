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
      .mgy-ai-tabs { display:flex;gap:6px;padding:10px 18px 0;border-bottom:1px solid var(--border,rgba(148,163,184,0.16));overflow-x:auto; }
      .mgy-ai-tab { background:transparent;border:none;color:inherit;opacity:0.65;padding:8px 12px;cursor:pointer;font-size:13px;font-weight:500;border-bottom:2px solid transparent;white-space:nowrap;flex:0 0 auto; }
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
      .mgy-ai-switch-thumb { position:absolute;top:2px;inset-inline-start:2px;width:18px;height:18px;border-radius:999px;background:#ffffff;box-shadow:0 1px 3px rgba(0,0,0,0.28),0 0 0 0.5px rgba(0,0,0,0.05);transition:transform 320ms cubic-bezier(0.34,1.32,0.64,1),width 180ms cubic-bezier(0.22,1,0.36,1);pointer-events:none; }
      .mgy-ai-switch:active:not(:disabled) .mgy-ai-switch-thumb { width:22px; }
      .mgy-ai-switch[aria-checked="true"] .mgy-ai-switch-thumb { transform:translateX(16px); }
      .mgy-ai-switch[aria-checked="true"]:active:not(:disabled) .mgy-ai-switch-thumb { transform:translateX(12px); }
      [dir="rtl"] .mgy-ai-switch[aria-checked="true"] .mgy-ai-switch-thumb { transform:translateX(-16px); }
      [dir="rtl"] .mgy-ai-switch[aria-checked="true"]:active:not(:disabled) .mgy-ai-switch-thumb { transform:translateX(-12px); }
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
    mtDedicated: pick20D("专用翻译", "專用翻譯", "Dedicated MT", "専用翻訳", "Özel Çeviri", "Dịch chuyên dụng", "전용 번역", "MT dedicado", "Спец. перевод", "MT dedicado", "Dediziertes MT", "MT dédié", "MT khusus", "แปลเฉพาะทาง", "MT dedicato", "Dedykowane MT", "ترجمة مخصصة", "Спец. переклад", "MT ייעודי", "MT khusus"),
    catMachineFree: pick20D("免费机翻", "免費機翻", "Free Machine Translation", "無料機械翻訳", "Ücretsiz Makine Çevirisi", "Dịch máy miễn phí", "무료 기계 번역", "Tradução Automática Gratuita", "Бесплатный машинный перевод", "Traducción automática gratuita", "Kostenlose maschinelle Übersetzung", "Traduction automatique gratuite", "Terjemahan Mesin Gratis", "แปลภาษาด้วยเครื่องฟรี", "Traduzione automatica gratuita", "Darmowe tłumaczenie maszynowe", "ترجمة آلية مجانية", "Безкоштовний машинний переклад", "תרגום מכונה חינמי", "Terjemahan Mesin Percuma"),
    catMachineApi: pick20D("机器翻译 API", "機器翻譯 API", "Machine Translation API", "機械翻訳 API", "Makine Çevirisi API", "API dịch máy", "기계 번역 API", "API de Tradução Automática", "API машинного перевода", "API de traducción automática", "API für maschinelle Übersetzung", "API de traduction automatique", "API Terjemahan Mesin", "API แปลภาษาด้วยเครื่อง", "API di traduzione automatica", "API tłumaczenia maszynowego", "API للترجمة الآلية", "API машинного перекладу", "API לתרגום מכונה", "API Terjemahan Mesin"),
    catDedicatedMt: pick20D("专用翻译模型", "專用翻譯模型", "Dedicated Translation Models", "専用翻訳モデル", "Özel Çeviri Modelleri", "Mô hình dịch chuyên dụng", "전용 번역 모델", "Modelos Dedicados de Tradução", "Специализированные модели перевода", "Modelos dedicados de traducción", "Dedizierte Übersetzungsmodelle", "Modèles de traduction dédiés", "Model Terjemahan Khusus", "โมเดลแปลภาษาเฉพาะทาง", "Modelli di traduzione dedicati", "Dedykowane modele tłumaczenia", "نماذج ترجمة مخصصة", "Спеціалізовані моделі перекладу", "מודלי תרגום ייעודיים", "Model Terjemahan Khusus"),
    catLlm: pick20D("通用大模型", "通用大模型", "General LLMs", "汎用 LLM", "Genel Büyük Dil Modelleri", "Mô hình ngôn ngữ lớn", "범용 LLM", "LLMs Gerais", "Универсальные LLM", "LLM generales", "Allgemeine LLMs", "LLM généraux", "LLM Umum", "LLM ทั่วไป", "LLM generici", "Ogólne modele LLM", "نماذج لغوية عامة", "Універсальні LLM", "מודלי שפה כלליים", "LLM Umum"),
    protoLabel: pick20D("翻译协议", "翻譯協定", "Translation Protocol", "翻訳プロトコル", "Çeviri Protokolü", "Giao thức dịch", "번역 프로토콜", "Protocolo de Tradução", "Протокол перевода", "Protocolo de traducción", "Übersetzungsprotokoll", "Protocole de traduction", "Protokol Terjemahan", "โปรโตคอลการแปล", "Protocollo di traduzione", "Protokół tłumaczenia", "بروتوكول الترجمة", "Протокол перекладу", "פרוטוקול תרגום", "Protokol Terjemahan"),
    protoAuto: pick20D("自动（按模型智能匹配）", "自動（依模型智慧匹配）", "Auto (match by model)", "自動（モデルに応じて判定）", "Otomatik (modele göre)", "Tự động (theo mô hình)", "자동 (모델별 자동 선택)", "Automático (por modelo)", "Авто (по модели)", "Automático (según modelo)", "Automatisch (je nach Modell)", "Automatique (selon le modèle)", "Otomatis (sesuai model)", "อัตโนมัติ (ตามโมเดล)", "Automatico (per modello)", "Automatycznie (wg modelu)", "تلقائي (حسب النموذج)", "Авто (за моделлю)", "אוטומטי (לפי מודל)", "Automatik (ikut model)"),
    protoMinimal: pick20D("极简指令（支持多语种）", "極簡指令（支援多語種）", "Minimal Prompt (multilingual)", "最小限プロンプト（多言語対応）", "Minimal İstem (çok dilli)", "Lệnh tối giản (đa ngôn ngữ)", "최소 프롬프트 (다국어 지원)", "Prompt Mínimo (multilíngue)", "Минимальный промпт (мультиязычный)", "Prompt mínimo (multilingüe)", "Minimal-Prompt (mehrsprachig)", "Prompt minimal (multilingue)", "Prompt Minimal (multibahasa)", "พรอมต์แบบย่อ (รองรับหลายภาษา)", "Prompt minimo (multilingue)", "Minimalny prompt (wielojęzyczny)", "توجيه مختصر (متعدد اللغات)", "Мінімальний промпт (багатомовний)", "הנחיה מינימלית (רב-לשוני)", "Prom Minimum (pelbagai bahasa)"),
    protoDirect: pick20D("纯裸原文（固定语向代理）", "純裸原文（固定語向代理）", "Direct Bare Text (fixed-direction gateway)", "原文のみ直送り（固定言語ゲートウェイ）", "Doğrudan Ham Metin (sabit yönlü ağ geçidi)", "Văn bản gốc trực tiếp (cổng cố định hướng dịch)", "원문 직접 전송 (고정 언어 게이트웨이)", "Texto Puro Direto (gateway de direção fixa)", "Чистый текст (шлюз с фиксированным направлением)", "Texto puro directo (pasarela de dirección fija)", "Reiner Klartext (Gateway mit fester Sprachrichtung)", "Texte brut direct (passerelle à direction fixe)", "Teks Mentah Langsung (gateway arah tetap)", "ส่งข้อความต้นฉบับตรงๆ (เกตเวย์กำหนดภาษาตายตัว)", "Testo grezzo diretto (gateway a direzione fissa)", "Czysty tekst (bramka stałego kierunku)", "نص خام مباشر (بوابة اتجاه ثابت)", "Чистий текст (шлюз із фіксованим напрямком)", "טקסט גולמי ישיר (שער כיוון קבוע)", "Teks Mentah Terus (get laluan arah tetap)"),
    protoHint: pick20D("「自动」对 hy-mt2-* 中英互译使用纯裸原文，其他模型与语种使用极简指令；均在本地保护代码块与占位符。", "「自動」對 hy-mt2-* 中英互譯使用純裸原文，其他模型與語種使用極簡指令；均會先在本機保護程式碼區塊與佔位符。", "Auto uses bare text for hy-mt2-* zh/en pairs and a single-line prompt for other models/languages; code and placeholders are always protected locally.", "「自動」は hy-mt2-* の中英翻訳に原文直送り、その他のモデル・言語に最小限プロンプトを使用します（コード・プレースホルダーは常にローカル保護）。", "Otomatik, hy-mt2-* zh/en çiftlerinde ham metin, diğer model ve dillerde tek satırlık istem kullanır; kodlar ve yer tutucular daima yerelde korunur.", "Tự động dùng văn bản gốc cho hy-mt2-* Anh/Trung và lệnh ngắn cho các mô hình/ngôn ngữ khác; mã và trình giữ chỗ luôn được bảo vệ cục bộ.", "자동은 hy-mt2-* 중·영 번역에 원문 전송을, 다른 모델·언어에는 최소 프롬프트를 사용하며 코드와 자리표시자는 항상 로컬에서 보호됩니다.", "Automático usa texto puro para hy-mt2-* zh/en e prompt mínimo nos demais modelos e idiomas; código e marcadores são sempre protegidos localmente.", "«Авто» отправляет чистый текст для hy-mt2-* (zh/en) и короткий промпт для остальных моделей и языков; код и плейсхолдеры всегда защищены локально.", "Automático usa texto puro para hy-mt2-* zh/en y prompt mínimo para otros modelos e idiomas; el código y los marcadores siempre se protegen localmente.", "Automatisch nutzt Klartext für hy-mt2-* (zh/en) und einen Minimal-Prompt für andere Modelle/Sprachen; Code und Platzhalter werden stets lokal geschützt.", "Automatique utilise le texte brut pour hy-mt2-* (zh/en) et un prompt minimal pour les autres modèles et langues ; code et espaces réservés sont toujours protégés localement.", "Otomatis memakai teks mentah untuk hy-mt2-* zh/en dan prompt minimal untuk model/bahasa lain; kode dan placeholder selalu dilindungi secara lokal.", "อัตโนมัติจะส่งข้อความตรงสำหรับ hy-mt2-* จีน/อังกฤษ และใช้พรอมต์สั้นสำหรับโมเดล/ภาษาอื่น โดยปกป้องโค้ดและตัวแทนข้อความในเครื่องเสมอ", "Automatico usa testo grezzo per hy-mt2-* zh/en e prompt minimo per altri modelli e lingue; codice e segnaposto sono sempre protetti localmente.", "Tryb auto wysyła czysty tekst dla hy-mt2-* (zh/en) i minimalny prompt dla innych modeli i języków; kod i znaczniki są zawsze chronione lokalnie.", "الوضع التلقائي يرسل نصًا خامًا لـ hy-mt2-* (الصينية/الإنجليزية) وتوجيهًا مختصرًا للبقية، مع حماية الشيفرة والعناصر النائبة محليًا دائمًا.", "«Авто» надсилає чистий текст для hy-mt2-* (zh/en) і короткий промпт для решти моделей та мов; код і заповнювачі завжди захищені локально.", "מצב אוטומטי שולח טקסט גולמי ל-hy-mt2-* (סינית/אנגלית) והנחיה מינימלית לשאר המודלים והשפות; קוד וממלאי מקום תמיד מוגנים מקומית.", "Automatik menggunakan teks mentah untuk hy-mt2-* zh/en dan prom minimum untuk model/bahasa lain; kod dan pemegang tempat sentiasa dilindungi setempat."),
    mtOptional: pick20D("选填", "選填", "Optional", "任意", "İsteğe bağlı", "Tùy chọn", "선택 사항", "Opcional", "Необязательно", "Opcional", "Optional", "Facultatif", "Opsional", "ไม่บังคับ", "Facoltativo", "Opcjonalne", "اختياري", "Необов’язково", "אופציונלי", "Pilihan"),
    required: pick20D("必填", "必填", "Required", "必須", "Zorunlu", "Bắt buộc", "필수", "Obrigatório", "Обязательно", "Obligatorio", "Erforderlich", "Obligatoire", "Wajib", "จำเป็น", "Obbligatorio", "Wymagane", "مطلوب", "Обов’язково", "חובה", "Wajib"),
    saveTest: pick20D("保存并测试", "儲存並測試", "Save & Test", "保存してテスト", "Kaydet ve test et", "Lưu và kiểm tra", "저장 및 테스트", "Salvar e testar", "Сохранить и проверить", "Guardar y probar", "Speichern und testen", "Enregistrer et tester", "Simpan dan uji", "บันทึกและทดสอบ", "Salva e prova", "Zapisz i przetestuj", "حفظ واختبار", "Зберегти й перевірити", "שמירה ובדיקה", "Simpan dan uji"),
    mtDeepL: pick20D("Base URL 留空时，密钥以 :fx 结尾使用 Free，否则使用 Pro。", "Base URL 留空時，金鑰以 :fx 結尾使用 Free，否則使用 Pro。", "Leave Base URL blank to use Free for keys ending in :fx and Pro otherwise.", "Base URL が空の場合、キーの末尾が :fx なら Free、それ以外は Pro を使用します。", "Base URL boşsa :fx ile biten anahtarlar için Free, diğerleri için Pro kullanılır.", "Nếu để trống Base URL, khóa kết thúc bằng :fx dùng Free, các khóa khác dùng Pro.", "Base URL을 비워 두면 :fx로 끝나는 키는 Free, 나머지는 Pro를 사용합니다.", "Com Base URL em branco, chaves terminadas em :fx usam Free e as demais usam Pro.", "Если Base URL пуст, для ключей с окончанием :fx используется Free, для остальных — Pro.", "Si Base URL está vacía, las claves que terminan en :fx usan Free y las demás, Pro.", "Bei leerer Base URL gilt Free für Schlüssel mit der Endung :fx, sonst Pro.", "Si Base URL est vide, les clés finissant par :fx utilisent Free, les autres Pro.", "Jika Base URL kosong, kunci berakhiran :fx memakai Free, lainnya Pro.", "หากเว้น Base URL ว่างไว้ คีย์ที่ลงท้ายด้วย :fx จะใช้ Free ส่วนคีย์อื่นจะใช้ Pro", "Se Base URL è vuoto, le chiavi che terminano in :fx usano Free, le altre Pro.", "Gdy pole Base URL jest puste, klucze z końcówką :fx używają Free, pozostałe Pro.", "عند ترك Base URL فارغًا، تُستخدم Free للمفاتيح المنتهية بـ ‎:fx وPro لغيرها.", "Якщо Base URL порожня, для ключів із закінченням :fx використовується Free, для решти — Pro.", "כששדה Base URL ריק, מפתחות שמסתיימים ב־‎:fx משתמשים ב־Free והשאר ב־Pro.", "Jika Base URL kosong, kunci berakhir dengan :fx menggunakan Free, yang lain menggunakan Pro."),
    appIdLabel: pick20D("应用 ID (AppKey)", "應用 ID (AppKey)", "App ID (AppKey)", "アプリ ID (AppKey)", "Uygulama Kimliği (AppKey)", "ID ứng dụng (AppKey)", "앱 ID (AppKey)", "ID do App (AppKey)", "ID приложения (AppKey)", "ID de aplicación (AppKey)", "App-ID (AppKey)", "ID d'application (AppKey)", "ID Aplikasi (AppKey)", "รหัสแอป (AppKey)", "ID app (AppKey)", "ID aplikacji (AppKey)", "معرّف التطبيق (AppKey)", "ID застосунку (AppKey)", "מזהה אפליקציה (AppKey)", "ID Aplikasi (AppKey)"),
    appSecretLabel: pick20D("应用密钥 (AppSecret)", "應用密鑰 (AppSecret)", "App Secret (AppSecret)", "アプリシークレット (AppSecret)", "Uygulama Gizli Anahtarı (AppSecret)", "Khóa bí mật (AppSecret)", "앱 시크릿 (AppSecret)", "Segredo do App (AppSecret)", "Секретный ключ (AppSecret)", "Clave secreta (AppSecret)", "App-Secret (AppSecret)", "Clé secrète (AppSecret)", "Kunci Rahasia (AppSecret)", "รหัสลับแอป (AppSecret)", "Segreto app (AppSecret)", "Klucz tajny (AppSecret)", "المفتاح السري (AppSecret)", "Секретний ключ (AppSecret)", "מפתח סודי (AppSecret)", "Rahsia Aplikasi (AppSecret)"),
    appIdPlaceholder: pick20D("例如 0a1b2c3d4e5f6789", "例如 0a1b2c3d4e5f6789", "e.g. 0a1b2c3d4e5f6789", "例: 0a1b2c3d4e5f6789", "örn. 0a1b2c3d4e5f6789", "VD: 0a1b2c3d4e5f6789", "예: 0a1b2c3d4e5f6789", "ex.: 0a1b2c3d4e5f6789", "напр., 0a1b2c3d4e5f6789", "p. ej., 0a1b2c3d4e5f6789", "z. B. 0a1b2c3d4e5f6789", "ex. 0a1b2c3d4e5f6789", "mis. 0a1b2c3d4e5f6789", "เช่น 0a1b2c3d4e5f6789", "es. 0a1b2c3d4e5f6789", "np. 0a1b2c3d4e5f6789", "مثال: 0a1b2c3d4e5f6789", "напр., 0a1b2c3d4e5f6789", "למשל 0a1b2c3d4e5f6789", "cth. 0a1b2c3d4e5f6789"),
    appSecretPlaceholder: pick20D("输入应用密钥 (AppSecret)", "輸入應用密鑰 (AppSecret)", "Enter App Secret (AppSecret)", "アプリシークレットを入力 (AppSecret)", "Uygulama gizli anahtarını girin", "Nhập khóa bí mật (AppSecret)", "앱 시크릿 입력 (AppSecret)", "Digite o segredo do app", "Введите секретный ключ", "Ingresa la clave secreta", "App-Secret eingeben", "Saisir la clé secrète", "Masukkan kunci rahasia", "กรอกรหัสลับแอป (AppSecret)", "Inserisci il segreto app", "Wpisz klucz tajny", "أدخل المفتاح السري", "Введіть секретний ключ", "הזינו מפתח סודי", "Masukkan rahsia aplikasi"),
    pairRequired: pick20D("需要同时填写应用 ID 和应用密钥", "需要同時填寫應用 ID 與應用密鑰", "Both App ID and App Secret are required", "アプリ ID とシークレットの両方が必要です", "Hem Uygulama Kimliği hem de Gizli Anahtar gereklidir", "Cần điền cả ID ứng dụng và Khóa bí mật", "앱 ID와 앱 시크릿이 모두 필요합니다", "ID do App e Segredo são obrigatórios", "Требуются ID приложения и секретный ключ", "Se requieren ID de aplicación y clave secreta", "App-ID und App-Secret sind erforderlich", "ID d'application et clé secrète requis", "ID Aplikasi dan Kunci Rahasia wajib diisi", "ต้องระบุทั้งรหัสแอปและรหัสลับแอป", "ID app e segreto app sono obbligatori", "Wymagane są ID aplikacji i klucz tajny", "يلزم إدخال معرّف التطبيق والمفتاح السري معًا", "Потрібні ID застосунку та секретний ключ", "נדרשים מזהה אפליקציה ומפתח סודי יחד", "ID Aplikasi dan Rahsia Aplikasi diperlukan"),
    secAssist: pick20D("智能辅助功能", "智慧輔助功能", "AI Assist Capabilities", "AI アシスト機能", "AI Yardım Özellikleri", "Tính năng Trợ lý AI", "AI 어시스트 기능", "Recursos do Assistente de IA", "Функции ИИ-ассистента", "Funciones del asistente IA", "KI-Assistent-Funktionen", "Fonctions de l'assistant IA", "Fitur Asisten AI", "ความสามารถผู้ช่วย AI", "Funzioni Assistente AI", "Funkcje Asystenta AI", "قدرات مساعد AI", "Функції ШІ-помічника", "יכולות עוזר AI", "Keupayaan Pembantu AI"),
    acTitle: pick20D("自动压缩上下文", "自動壓縮上下文", "Auto-Compact Context", "コンテキスト自動圧縮", "Otomatik Bağlam Sıkıştırma", "Tự động nén ngữ cảnh", "컨텍스트 자동 압축", "Auto-compactar contexto", "Автосжатие контекста", "Autocompactar contexto", "Kontext automatisch komprimieren", "Compression auto du contexte", "Padatkan konteks otomatis", "บีบอัดบริบทอัตโนมัติ", "Compattazione automatica contesto", "Autokompaktacja kontekstu", "ضغط السياق تلقائيًا", "Автостискання контексту", "דחיסת הקשר אוטומטית", "Pemadatan konteks automatik"),
    acSub: pick20D("上下文达阈值或闲置缓存冷却后自动提醒或压缩，共享下方项目范围", "上下文達閾值或閒置快取冷卻後自動提醒或壓縮，共享下方專案範圍", "Notify or compact automatically on high context or cold-cache idle; shares Rehydrate project scope", "しきい値到達やアイドル冷却時に通知または自動圧縮（プロジェクト範囲は復元と共有）", "Yüksek bağlamda veya boşta soğuk önbellekte uyarır/sıkıştırır; proje kapsamını paylaşır", "Nhắc hoặc nén tự động khi đạt ngưỡng hay cache nguội; dùng chung phạm vi dự án", "임계값 도달 또는 유휴 캐시 만료 시 알림/자동 압축(프로젝트 범위 공유)", "Notifica ou compacta automaticamente no limite ou cache frio; compartilha escopo", "Уведомляет или сжимает при пороге или остывании кэша; общий список проектов", "Notifica o compacta al alcanzar el umbral o en inactividad; comparte alcance de proyectos", "Benachrichtigt oder komprimiert bei Schwellenwert/Leerlauf; teilt Projektbereich", "Notifie ou compacte automatiquement au seuil ou au repos ; partage la portée", "Beri tahu atau padatkan otomatis saat ambang/diam; berbagi cakupan proyek", "แจ้งเตือนหรือบีบอัดอัตโนมัติเมื่อถึงเกณฑ์หรือแคชเย็น ใช้ขอบเขตโปรเจกต์ร่วมกัน", "Avvisa o compatta automaticamente a soglia o inattività; condivide ambito progetti", "Powiadamia lub kompaktuje po progu lub bezczynności; współdzieli zakres projektów", "ينبّه أو يضغط تلقائيًا عند الحد أو الخمول البارد؛ يشارك نطاق المشاريع", "Сповіщає або стискає за порогом чи в простої; спільний обсяг проєктів", "מתריע או דוחס אוטומטית בסף או בחוסר פעילות; חולק טווח פרויקטים", "Maklumkan atau padatkan automatik pada ambang atau melahu; kongsi skop projek"),
    acOff: pick20D("关闭", "關閉", "Off", "オフ", "Kapalı", "Tắt", "꺼짐", "Desativado", "Выкл.", "Desactivado", "Aus", "Désactivé", "Nonaktif", "ปิด", "Spento", "Wył.", "متوقف", "Вимк.", "כבוי", "Dimatikan"),
    acNotify: pick20D("仅推送提醒", "僅推送提醒", "Notify Only", "通知のみ", "Yalnızca Bildir", "Chỉ thông báo", "알림만 받기", "Apenas notificar", "Только уведомлять", "Solo notificar", "Nur benachrichtigen", "Notifier seulement", "Hanya notifikasi", "แจ้งเตือนเท่านั้น", "Solo notifica", "Tylko powiadom", "إشعار فقط", "Лише сповіщати", "התראה בלבד", "Maklumkan sahaja"),
    acAuto: pick20D("自动压缩", "自動壓縮", "Auto-Compact", "自動圧縮", "Otomatik Sıkıştır", "Tự động nén", "자동 압축", "Compactar automaticamente", "Автосжатие", "Compactar automáticamente", "Automatisch komprimieren", "Compacter automatiquement", "Padatkan otomatis", "บีบอัดอัตโนมัติ", "Compatta automaticamente", "Kompaktuj automatycznie", "ضغط تلقائي", "Стискати автоматично", "דחיסה אוטומטית", "Padatkan automatik"),
    acPreset: pick20D("触发预设", "觸發預設", "Threshold Preset", "しきい値プリセット", "Eşik Ön Ayarı", "Mức ngưỡng", "임계값 프리셋", "Predefinição de limite", "Профиль порога", "Perfil de umbral", "Schwellen-Vorlage", "Préréglage de seuil", "Preset ambang", "พรีเซ็ตเกณฑ์", "Preset soglia", "Preset progu", "إعداد الحد", "Профіль порога", "תבנית סף", "Praset ambang"),
    acSaver: pick20D("省额度 (60% / 150K)", "省額度 (60% / 150K)", "Quota Saver (60% / 150K)", "枠節約 (60% / 150K)", "Kota Tasarrufu (60% / 150K)", "Tiết kiệm (60% / 150K)", "할당량 절약 (60% / 150K)", "Economia (60% / 150K)", "Экономия (60% / 150K)", "Ahorro (60% / 150K)", "Sparsam (60% / 150K)", "Économe (60% / 150K)", "Hemat (60% / 150K)", "ประหยัดโควตา (60% / 150K)", "Risparmio (60% / 150K)", "Oszczędny (60% / 150K)", "توفير الحصة (60% / 150K)", "Економія (60% / 150K)", "חסכוני (60% / 150K)", "Jimat Kuota (60% / 150K)"),
    acBalanced: pick20D("均衡推荐 (75% / 200K)", "均衡推薦 (75% / 200K)", "Balanced (75% / 200K)", "バランス推奨 (75% / 200K)", "Dengeli (75% / 200K)", "Cân bằng (75% / 200K)", "균형 권장 (75% / 200K)", "Equilibrado (75% / 200K)", "Баланс (75% / 200K)", "Equilibrado (75% / 200K)", "Ausgewogen (75% / 200K)", "Équilibré (75% / 200K)", "Seimbang (75% / 200K)", "สมดุลแนะนำ (75% / 200K)", "Bilanciato (75% / 200K)", "Zrównoważony (75% / 200K)", "متوازن (75% / 200K)", "Збалансований (75% / 200K)", "מאוזן מומלץ (75% / 200K)", "Seimbang (75% / 200K)"),
    acLong: pick20D("长上下文 (85% / 350K)", "長上下文 (85% / 350K)", "Long Context (85% / 350K)", "長文優先 (85% / 350K)", "Uzun Bağlam (85% / 350K)", "Ngữ cảnh dài (85% / 350K)", "긴 컨텍스트 (85% / 350K)", "Contexto longo (85% / 350K)", "Длинный контекст (85% / 350K)", "Contexto largo (85% / 350K)", "Langer Kontext (85% / 350K)", "Contexte long (85% / 350K)", "Konteks panjang (85% / 350K)", "บริบทยาว (85% / 350K)", "Contesto lungo (85% / 350K)", "Długi kontekst (85% / 350K)", "سياق طويل (85% / 350K)", "Довгий контекст (85% / 350K)", "הקשר ארוך (85% / 350K)", "Konteks panjang (85% / 350K)"),
    acCustom: pick20D("自定义", "自訂", "Custom", "カスタム", "Özel", "Tùy chỉnh", "사용자 지정", "Personalizado", "Свой", "Personalizado", "Benutzerdefiniert", "Personnalisé", "Kustom", "กำหนดเอง", "Personalizzato", "Własny", "مخصص", "Власний", "מותאם אישית", "Tersuai"),
    acPct: pick20D("占比上限", "占比上限", "Max Usage %", "上限割合", "Üst Yüzde", "Tỷ lệ tối đa", "최대 비율", "Limite (%)", "Порог %", "Límite (%)", "Max. Auslastung %", "Seuil %", "Batas %", "เพดาน %", "Soglia %", "Limit %", "الحد الأقصى %", "Поріг %", "סף אחוזים", "Had %"),
    acTok: pick20D("Token 封顶", "Token 封頂", "Token Cap", "トークン上限", "Token Sınırı", "Trần Token", "토큰 상한", "Teto de tokens", "Лимит токенов", "Tope de tokens", "Token-Limit", "Plafond de tokens", "Batas Token", "เพดานโทเคน", "Tetto token", "Limit tokenów", "سقف الرموز", "Ліміт токенів", "תקרת טוקנים", "Had Token"),
    acUnlimited: pick20D("不限", "不限", "Unlimited", "制限なし", "Sınırsız", "Không giới hạn", "제한 없음", "Sem limite", "Без лимита", "Sin límite", "Unbegrenzt", "Illimité", "Tanpa batas", "ไม่จำกัด", "Illimitato", "Bez limitu", "بلا حد", "Без ліміту", "ללא הגבלה", "Tiada had"),
    acSettle: pick20D("回合后静置等待", "回合後靜置等待", "Post-Turn Settle", "完了後待機時間", "Tur Sonrası Bekleme", "Chờ sau lượt", "턴 완료 후 대기", "Espera pós-turno", "Пауза после хода", "Espera tras turno", "Wartezeit nach Zug", "Délai après tour", "Jeda setelah giliran", "รอหลังจบรอบ", "Attesa post-turno", "Odczekanie po turze", "انتظار بعد الدور", "Пауза після ходу", "המתנה אחרי תור", "Tunggu selepas giliran"),
    acIdle: pick20D("闲置冷缓存预压缩", "閒置冷快取預壓縮", "Cold-Cache Idle Pre-Compact", "アイドル時キャッシュ冷却前圧縮", "Soğuk Önbellek Boşta Ön Sıkıştırma", "Nén trước khi rảnh (cache nguội)", "유휴 콜드 캐시 사전 압축", "Pré-compactar ao ficar inativo", "Сжатие при простое (холодный кэш)", "Precompactar al quedar inactivo", "Vorab-Komprimierung bei kaltem Cache", "Pré-compression en veille (cache froid)", "Pra-padatkan saat diam (cache dingin)", "บีบอัดล่วงหน้าเมื่อว่าง (แคชเย็น)", "Pre-compattazione inattiva (cache fredda)", "Wstępna kompaktacja przy bezczynności", "ضغط مسبق عند الخمول البارد", "Попереднє стискання в простої", "דחיסה מוקדמת בחוסר פעילות", "Pra-padat melahu (cache sejuk)"),
    acIdleSub: pick20D("高上下文离开超过热缓存窗时预先压缩，省冷缓存重算", "高上下文離開超過熱快取窗時預先壓縮，省冷快取重算", "Pre-compact heavy sessions once prompt cache goes cold to avoid cold-prefill spikes", "キャッシュ失効後の重いセッションを先に圧縮し再計算コストを削減", "Önbellek soğuduktan sonra ağır oturumları önceden sıkıştırır", "Nén trước phiên nặng khi prompt cache nguội để tránh tốn hạn mức", "캐시가 식은 무거운 세션을 미리 압축해 재계산 비용을 줄여요", "Compacta sessões pesadas após o cache esfriar para economizar cota", "Сжимает тяжёлые сессии после остывания кэша для экономии квоты", "Compacta sesiones pesadas cuando la caché enfría para ahorrar cuota", "Komprimiert große Sitzungen nach kaltem Cache, um Neuberechnung zu sparen", "Compacte les sessions lourdes une fois le cache refroidi", "Padatkan sesi berat saat cache dingin agar hemat kuota", "บีบอัดเซสชันหนักเมื่อแคชเย็นแล้วเพื่อลดต้นทุนคำนวณใหม่", "Compatta sessioni pesanti a cache fredda per evitare picchi di costo", "Kompaktuje ciężkie sesje po wystygnięciu cache, by oszczędzać limit", "يضغط الجلسات الثقيلة بعد برودة الذاكرة لتجنّب إعادة الحساب المكلفة", "Стискає важкі сесії після охолодження кешу для економії квоти", "דוחס שיחות כבדות כשהמטמון מתקרר כדי לחסוך חישוב מחדש", "Padatkan sesi berat selepas cache sejuk untuk jimat kuota"),
    acIdleMins: pick20D("闲置时长", "閒置時長", "Idle Time", "アイドル時間", "Boşta Süresi", "Thời gian rảnh", "유휴 시간", "Tempo inativo", "Время простоя", "Tiempo inactivo", "Leerlaufzeit", "Durée d'inactivité", "Durasi diam", "ระยะเวลาว่าง", "Durata inattività", "Czas bezczynności", "مدة الخمول", "Час простою", "זמן חוסר פעילות", "Tempoh melahu"),
    acIdleTok: pick20D("最低上下文", "最低上下文", "Min Context", "最小コンテキスト", "En Az Bağlam", "Ngữ cảnh tối thiểu", "최소 컨텍스트", "Contexto mínimo", "Мин. контекст", "Contexto mínimo", "Min. Kontext", "Contexte minimum", "Konteks minimum", "บริบทขั้นต่ำ", "Contesto minimo", "Min. kontekst", "الحد الأدنى للسياق", "Мін. контекст", "הקשר מינימלי", "Konteks minimum"),
    acRehydrateTip: pick20D("建议同时开启下方「压缩后自动回灌上下文」，压缩后自动保留目标与关键文件脉络。", "建議同時開啟下方「壓縮後自動回灌上下文」，壓縮後自動保留目標與關鍵檔案脈絡。", "Tip: enable Post-Compact Context Rehydration below to preserve intent and edited files automatically.", "ヒント: 下の「圧縮後コンテキスト自動復元」も有効にすると文脈と編集ファイルを保てます。", "İpucu: Sıkıştırma sonrası bağlamı korumak için aşağıdaki Yenileme seçeneğini de açın.", "Mẹo: bật thêm Nạp lại ngữ cảnh bên dưới để giữ mục tiêu và tệp quan trọng sau khi nén.", "팁: 아래 '압축 후 컨텍스트 자동 복원'도 켜 두면 목표와 핵심 파일 맥락이 유지돼요.", "Dica: ative também a Restauração pós-compactação abaixo para manter o contexto.", "Совет: включите восстановление контекста ниже, чтобы сохранять цель и файлы после сжатия.", "Consejo: activa también la restauración post-compactación abajo para conservar el contexto.", "Tipp: Aktiviere unten auch die Kontext-Wiederherstellung nach Komprimierung.", "Astuce : activez aussi la réhydratation ci-dessous pour conserver le contexte.", "Tips: aktifkan juga Pemulihan Konteks di bawah agar tujuan & file tetap terjaga.", "เคล็ดลับ: เปิดการกู้คืนบริบทด้านล่างด้วยเพื่อรักษาเป้าหมายและไฟล์สำคัญหลังบีบอัด", "Suggerimento: attiva anche il Ripristino contesto qui sotto per conservare i dettagli.", "Wskazówka: włącz poniżej przywracanie kontekstu, aby zachować cel i pliki po kompresji.", "نصيحة: فعّل استعادة السياق أدناه أيضًا للحفاظ على الأهداف والملفات المهمة بعد الضغط.", "Порада: увімкніть відновлення контексту нижче, щоб зберегти мету й файли після стискання.", "טיפ: הפעילו גם שחזור הקשר למטה כדי לשמור על המטרה והקבצים לאחר הדחיסה.", "Petua: dayakan juga Pemulihan Konteks di bawah untuk mengekalkan konteks selepas pemadatan."),
    secTranslate: pick20D("智能翻译开关", "智慧翻譯開關", "Smart Translation Toggles", "スマート翻訳スイッチ", "Akıllı Çeviri Anahtarları", "Công tắc Dịch thông minh", "스마트 번역 스위치", "Opções de Tradução Inteligente", "Переключатели умного перевода", "Opciones de traducción inteligente", "Schalter für intelligente Übersetzung", "Options de traduction intelligente", "Sakelar Terjemahan Cerdas", "สวิตช์แปลภาษาอัจฉริยะ", "Interruttori traduzione intelligente", "Przełączniki inteligentnego tłumaczenia", "مفاتيح الترجمة الذكية", "Перемикачі розумного перекладу", "מתגי תרגום חכם", "Togol Terjemahan Pintar"),
    secAssistEngine: pick20D("智能辅助主引擎（用于预测提示词，翻译默认跟随）", "智慧輔助主引擎（用於預測提示詞，翻譯預設跟隨）", "Primary AI Assist Engine (Next-Prompt; Translation follows by default)", "メイン AI アシストエンジン（プロンプト提案用・翻訳も既定で追従）", "Ana AI Yardım Motoru (İstem önerisi; çeviri varsayılan olarak izler)", "Động cơ chính Trợ lý AI (gợi ý lệnh; dịch mặc định theo)", "기본 AI 어시스트 엔진 (프롬프트 제안용 · 번역 기본 따름)", "Motor Principal de IA (Próximo Prompt; tradução segue por padrão)", "Основной движок ИИ-ассистента (подсказки; перевод по умолчанию следует за ним)", "Motor principal de IA (sugerencias; la traducción lo sigue por defecto)", "Haupt-KI-Engine (Folge-Prompts; Übersetzung folgt standardmäßig)", "Moteur principal d'IA (suggestions ; la traduction le suit par défaut)", "Mesin Utama Asisten AI (saran prompt; terjemahan mengikuti secara default)", "เอนจินหลักผู้ช่วย AI (แนะนำพรอมต์ และการแปลจะใช้ตามค่าเริ่มต้น)", "Motore principale AI (suggerimenti; la traduzione lo segue di default)", "Główny silnik Asystenta AI (podpowiedzi; tłumaczenie domyślnie podąża)", "المحرك الرئيسي لمساعد AI (لاقتراح الأوامر؛ تتبعه الترجمة افتراضيًا)", "Основний рушій ШІ-помічника (підказки; переклад слідує типово)", "מנוע עוזר AI ראשי (הצעות פרומפט; תרגום עוקב כברירת מחדל)", "Enjin Utama Pembantu AI (cadangan prom; terjemahan ikut secara lalai)"),
    secTranslateEngine: pick20D("翻译推理通道", "翻譯推論通道", "Translation Engine", "翻訳推論チャネル", "Çeviri Motoru", "Động cơ dịch", "번역 추론 채널", "Motor de Tradução", "Движок перевода", "Motor de traducción", "Übersetzungs-Engine", "Moteur de traduction", "Mesin Terjemahan", "เอนจินแปลภาษา", "Motore di traduzione", "Silnik tłumaczenia", "محرك الترجمة", "Рушій перекладу", "מנוע תרגום", "Enjin Terjemahan"),
    optFollowAssist: pick20D("跟随智能辅助引擎", "跟隨智慧輔助引擎", "Follow AI Assist Engine", "AI アシストエンジンに追従", "AI Yardım Motorunu İzle", "Theo động cơ Trợ lý AI", "AI 어시스트 엔진 따르기", "Seguir Motor do Assistente de IA", "Как у ИИ-ассистента", "Seguir motor del asistente IA", "KI-Assistent-Engine übernehmen", "Suivre le moteur de l'assistant IA", "Ikuti Mesin Asisten AI", "ใช้ตามเอนจินผู้ช่วย AI", "Segui motore Assistente AI", "Jak silnik Asystenta AI", "متابعة محرك مساعد AI", "Як у ШІ-помічника", "עקוב אחר מנוע עוזר AI", "Ikut Enjin Pembantu AI"),
    followActiveHint: pick20D("当前翻译跟随「智能辅助」主引擎运行，无需重复填写 API Key。", "目前翻譯跟隨「智慧輔助」主引擎運作，無需重複填寫 API Key。", "Translation is following the primary AI Assist engine — no duplicate API key needed.", "翻訳は「AI アシスト」のメインエンジンに追従して動作します。", "Çeviri ana AI Yardımcı motorunu izliyor; API anahtarını tekrar girmeniz gerekmez.", "Dịch thuật đang theo động cơ chính của Trợ lý AI, không cần nhập lại API Key.", "번역이 AI 어시스트 기본 엔진을 따르므로 API 키를 중복 입력할 필요가 없습니다.", "A tradução segue o motor principal do Assistente de IA, sem precisar repetir a chave de API.", "Перевод использует основной движок ИИ-ассистента — повторно вводить API-ключ не нужно.", "La traducción sigue el motor principal del asistente IA sin duplicar la clave API.", "Übersetzung nutzt die Haupt-Engine des KI-Assistenten — kein doppelter API-Key nötig.", "La traduction suit le moteur principal de l'assistant IA sans ressaisir la clé API.", "Terjemahan mengikuti mesin utama Asisten AI tanpa perlu mengisi ulang API Key.", "การแปลกำลังใช้เอนจินหลักของผู้ช่วย AI ไม่ต้องกรอก API Key ซ้ำ", "La traduzione segue il motore principale dell'Assistente AI senza reinserire la chiave API.", "Tłumaczenie korzysta z głównego silnika Asystenta AI bez powtarzania klucza API.", "تتبع الترجمة المحرك الرئيسي لمساعد AI دون الحاجة لإعادة إدخال API Key.", "Переклад використовує основний рушій ШІ-помічника без повторного введення API Key.", "התרגום עוקב אחר המנוע הראשי של עוזר AI ללא הזנה כפולה של מפתח API.", "Terjemahan mengikuti enjin utama Pembantu AI tanpa perlu mengisi semula API Key."),
    followUnsetHint: pick20D("当前翻译跟随「智能辅助」主引擎，但主引擎尚未配置。您可以前往「智能辅助」配置主引擎，或直接在此处选择独立翻译服务商。", "目前翻譯跟隨「智慧輔助」主引擎，但主引擎尚未設定。您可以前往「智慧輔助」設定主引擎，或直接在此處選擇獨立翻譯服務商。", "Translation is set to follow the primary AI Assist engine, which is not configured yet. Configure the primary engine in AI Assist or select an independent provider here.", "翻訳はメインの AI アシストエンジンに追従設定ですが未構成です。AI アシストでメインエンジンを設定するか、ここで専用プロバイダーを選択してください。", "Çeviri ana AI Yardımcı motorunu izleyecek şekilde ayarlı ancak ana motor henüz yapılandırılmadı. Ana motoru yapılandırın veya burada ayrı bir sağlayıcı seçin.", "Dịch đang theo động cơ chính Trợ lý AI nhưng động cơ chính chưa cấu hình. Hãy cấu hình ở Trợ lý AI hoặc chọn nhà cung cấp riêng tại đây.", "번역이 기본 AI 어시스트 엔진을 따르도록 설정되어 있으나 기본 엔진이 아직 미설정 상태입니다. AI 어시스트에서 설정하거나 여기서 독립 제공자를 선택하세요.", "A tradução segue o motor principal de IA, mas ele ainda não foi configurado. Configure o motor principal ou escolha um provedor independente aqui.", "Перевод настроен на основной движок ИИ-ассистента, но он ещё не настроен. Настройте основной движок или выберите отдельного провайдера здесь.", "La traducción sigue el motor principal de IA, pero aún no está configurado. Configura el motor principal o elige un proveedor independiente aquí.", "Die Übersetzung folgt der Haupt-KI-Engine, die noch nicht eingerichtet ist. Richte sie im KI-Assistenten ein oder wähle hier einen eigenen Anbieter.", "La traduction suit le moteur principal d'IA, non encore configuré. Configurez-le dans Assistant IA ou choisissez un fournisseur dédié ici.", "Terjemahan mengikuti mesin utama Asisten AI yang belum dikonfigurasi. Atur di Asisten AI atau pilih penyedia mandiri di sini.", "การแปลตั้งค่าให้ใช้ตามเอนจินหลักผู้ช่วย AI ซึ่งยังไม่ได้ตั้งค่า กรุณาตั้งค่าเอนจินหลักหรือเลือกผู้ให้บริการอิสระที่นี่", "La traduzione segue il motore principale AI non ancora configurato. Configuralo in Assistente AI o scegli un provider dedicato qui.", "Tłumaczenie podąża za głównym silnikiem Asystenta AI, który nie jest skonfigurowany. Skonfiguruj go lub wybierz osobnego dostawcę tutaj.", "الترجمة مضبوطة لمتابعة المحرك الرئيسي لمساعد AI لكنه غير مهيأ بعد. قم بتهيئته في مساعد AI أو اختر مزودًا مستقلًا هنا.", "Переклад слідує за основним рушієм ШІ-помічника, який ще не налаштовано. Налаштуйте його або виберіть окремого провайдера тут.", "התרגום עוקב אחר המנוע הראשי של עוזר AI שטרם הוגדר. הגדירו אותו בעוזר AI או בחרו ספק נפרד כאן.", "Terjemahan mengikut enjin utama Pembantu AI yang belum dikonfigurasi. Tetapkan di Pembantu AI atau pilih pembekal berasingan di sini."),
    goAssistEngineBtn: pick20D("前往配置智能辅助主引擎 →", "前往設定智慧輔助主引擎 →", "Configure Primary AI Assist Engine →", "メイン AI エンジンを設定 →", "Ana AI Motorunu Yapılandır →", "Cấu hình động cơ chính Trợ lý AI →", "AI 어시스트 기본 엔진 설정 →", "Configurar Motor Principal de IA →", "Настроить основной движок ИИ →", "Configurar motor principal de IA →", "Haupt-KI-Engine einrichten →", "Configurer le moteur principal IA →", "Atur Mesin Utama Asisten AI →", "ไปตั้งค่าเอนจินหลักผู้ช่วย AI →", "Configura motore principale AI →", "Skonfiguruj główny silnik AI →", "تهيئة المحرك الرئيسي لمساعد AI ←", "Налаштувати основний рушій ШІ →", "הגדרת המנוע הראשי של עוזר AI ←", "Konfigurasi Enjin Utama Pembantu AI →"),
    testAssistBtn: pick20D("测试主引擎", "測試主引擎", "Test Primary Engine", "メインエンジンをテスト", "Ana Motoru Test Et", "Kiểm tra động cơ chính", "기본 엔진 테스트", "Testar Motor Principal", "Проверить основной движок", "Probar motor principal", "Haupt-Engine testen", "Tester le moteur principal", "Uji Mesin Utama", "ทดสอบเอนจินหลัก", "Testa motore principale", "Testuj główny silnik", "اختبار المحرك الرئيسي", "Перевірити основний рушій", "בדיקת מנוע ראשי", "Uji Enjin Utama"),
    tabTrSettings: pick20D("翻译设置与引擎", "翻譯設定與引擎", "Translation & Engine", "翻訳設定とエンジン", "Çeviri ve Motor", "Cài đặt & Động cơ dịch", "번역 설정 및 엔진", "Tradução e Motor", "Настройки и движок", "Traducción y motor", "Übersetzung & Engine", "Traduction et moteur", "Pengaturan & Mesin", "การตั้งค่าและเอนจิน", "Traduzione e motore", "Tłumaczenie i silnik", "إعدادات الترجمة والمحرك", "Налаштування й рушій", "הגדרות תרגום ומנוע", "Tetapan & Enjin Terjemahan"),
    tabTrLogs: pick20D("翻译日志与诊断", "翻譯日誌與診斷", "Translation Logs", "翻訳ログと診断", "Çeviri Günlükleri", "Nhật ký dịch thuật", "번역 로그 및 진단", "Logs de Tradução", "Журнал переводов", "Registros de traducción", "Übersetzungsprotokolle", "Journaux de traduction", "Log Terjemahan", "บันทึกการแปล", "Log di traduzione", "Logi tłumaczeń", "سجلات الترجمة", "Журнал перекладів", "יומני תרגום", "Log Terjemahan"),
    followPrefix: pick20D("跟随主引擎", "跟隨主引擎", "Following primary", "メインに追従", "Ana motoru izliyor", "Theo động cơ chính", "기본 엔진 따름", "Seguindo principal", "Как основной", "Siguiendo al principal", "Folgt Haupt-Engine", "Suit le moteur principal", "Mengikuti utama", "ใช้ตามเอนจินหลัก", "Segue principale", "Jak główny", "يتبع الرئيسي", "Як основний", "עוקב אחר הראשי", "Ikut utama")
  };

  window.__mgyMountAIAssistTab = function (containerEl, mode) {
    if (!containerEl) return;
    ensureModalStyles();
    if (IS_RTL) containerEl.setAttribute("dir", "rtl");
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
    toggleDefs.forEach(([keyOrKeys, title, subText]) => {
      const keys = Array.isArray(keyOrKeys) ? keyOrKeys : [keyOrKeys];
      const primaryKey = keys[0];
      const row = document.createElement("div");
      row.className = "mgy-ai-row";
      const left = document.createElement("div");
      left.style.cssText = "min-width:0;flex:1 1 auto;";
      let hookBadgeHtml = "";
      if (primaryKey === "postCompactRehydrateEnabled" && state.prefs[primaryKey] && state.status) {
        const installed = !!state.status.rehydrateHookInstalled;
        hookBadgeHtml = `<span class="mgy-ai-badge ${installed ? "ok" : "skip"}" data-rehydrate-badge="1">${escHtml(installed ? L.hookReady : L.hookPending)}</span>`;
      }
      left.innerHTML = `<div class="mgy-ai-label"><span>${escHtml(title)}</span>${hookBadgeHtml}</div><div class="mgy-ai-sub">${escHtml(subText)}</div>`;
      const sw = document.createElement("button");
      sw.type = "button";
      sw.className = "mgy-ai-switch";
      sw.setAttribute("role", "switch");
      sw.setAttribute("aria-checked", keys.some((k) => !!state.prefs[k]) ? "true" : "false");
      sw.innerHTML = `<span class="mgy-ai-switch-thumb"></span>`;
      sw.addEventListener("click", async () => {
        const prevVal = sw.getAttribute("aria-checked") === "true";
        const nextVal = !prevVal;
        sw.setAttribute("aria-checked", nextVal ? "true" : "false");
        const patch = {};
        keys.forEach((k) => { patch[k] = nextVal; });
        try {
          await savePrefsPatch(patch);
          state.cache.clear();
          scheduleDomScan();
          if (primaryKey === "postCompactRehydrateEnabled") {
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

  let acDesktopForceCustom = false;
  function appendAutoCompactControls(card, body) {
    const presets = {
      saver: { pct: 60, tokens: 150000 },
      balanced: { pct: 75, tokens: 200000 },
      long: { pct: 85, tokens: 350000 }
    };
    const rawMode = String(state.prefs.autoCompactMode || "off").trim().toLowerCase();
    const mode = (rawMode === "notify" || rawMode === "auto") ? rawMode : "off";
    const pct = Number.isFinite(Number(state.prefs.autoCompactThresholdPercent)) && Number(state.prefs.autoCompactThresholdPercent) > 0
      ? Number(state.prefs.autoCompactThresholdPercent) : 75;
    const tokens = state.prefs.autoCompactThresholdTokens === 0
      ? 0
      : (Number.isFinite(Number(state.prefs.autoCompactThresholdTokens)) && Number(state.prefs.autoCompactThresholdTokens) > 0
        ? Number(state.prefs.autoCompactThresholdTokens) : 200000);
    const settleSec = Number.isFinite(Number(state.prefs.autoCompactSettleSec)) && Number(state.prefs.autoCompactSettleSec) > 0
      ? Number(state.prefs.autoCompactSettleSec) : 90;
    const idleOn = Boolean(state.prefs.autoCompactIdleEnabled);
    const idleMins = Number.isFinite(Number(state.prefs.autoCompactIdleMinutes)) && Number(state.prefs.autoCompactIdleMinutes) > 0
      ? Number(state.prefs.autoCompactIdleMinutes) : 15;
    const idleTok = Number.isFinite(Number(state.prefs.autoCompactIdleMinTokens)) && Number(state.prefs.autoCompactIdleMinTokens) > 0
      ? Number(state.prefs.autoCompactIdleMinTokens) : 120000;

    let activePreset = "custom";
    if (!acDesktopForceCustom) {
      for (const [k, v] of Object.entries(presets)) {
        if (pct === v.pct && tokens === v.tokens) { activePreset = k; break; }
      }
    }

    const saveAndRerender = async (patch) => {
      try {
        await savePrefsPatch(patch);
        renderModalBody(body);
        if (typeof window.__mgyFlashCenterSyncPill === "function") {
          window.__mgyFlashCenterSyncPill(pick20D("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan"), false);
        }
      } catch (_) {
        renderModalBody(body);
        if (typeof window.__mgyFlashCenterSyncPill === "function") {
          window.__mgyFlashCenterSyncPill(pick20D("保存失败", "儲存失敗", "Save failed", "保存失敗", "Kaydetme başarısız", "Lưu thất bại", "저장 실패", "Falha ao salvar", "Ошибка сохранения", "Error al guardar", "Speichern fehlgeschlagen", "Échec de l'enregistrement", "Gagal menyimpan", "บันทึกไม่สำเร็จ", "Salvataggio non riuscito", "Zapisywanie nie powiodło się", "فشل الحفظ", "Помилка збереження", "השמירה נכשלה", "Gagal menyimpan"), true);
        }
      }
    };

    const makeSelectRow = (labelText, subText, options, currentValue, onChange) => {
      const row = document.createElement("div");
      row.className = "mgy-ai-row";
      const left = document.createElement("div");
      left.style.cssText = "min-width:0;flex:1 1 auto;";
      left.innerHTML = `<div class="mgy-ai-label"><span>${escHtml(labelText)}</span></div>` + (subText ? `<div class="mgy-ai-sub">${escHtml(subText)}</div>` : "");
      const sel = document.createElement("select");
      sel.className = "mgy-ai-select";
      sel.style.cssText = "width:auto;min-width:136px;max-width:210px;flex:0 0 auto;";
      options.forEach(([val, txt]) => {
        const opt = document.createElement("option");
        opt.value = String(val);
        opt.textContent = txt;
        if (String(val) === String(currentValue)) opt.selected = true;
        sel.appendChild(opt);
      });
      sel.addEventListener("change", () => onChange(sel.value));
      row.appendChild(left);
      row.appendChild(sel);
      card.appendChild(row);
    };

    makeSelectRow(L2.acTitle, L2.acSub, [
      ["off", L2.acOff],
      ["notify", L2.acNotify],
      ["auto", L2.acAuto]
    ], mode, (val) => saveAndRerender({ autoCompactMode: val }));

    if (mode === "off") return;

    makeSelectRow(L2.acPreset, "", [
      ["saver", L2.acSaver],
      ["balanced", L2.acBalanced],
      ["long", L2.acLong],
      ["custom", L2.acCustom]
    ], activePreset, (val) => {
      if (val === "custom") {
        acDesktopForceCustom = true;
        renderModalBody(body);
        return;
      }
      acDesktopForceCustom = false;
      const cfg = presets[val];
      if (cfg) saveAndRerender({ autoCompactThresholdPercent: cfg.pct, autoCompactThresholdTokens: cfg.tokens });
    });

    if (activePreset === "custom") {
      makeSelectRow(L2.acPct, "", [50, 55, 60, 65, 70, 75, 80, 85, 90].map((v) => [v, v + "%"]), pct, (val) => {
        saveAndRerender({ autoCompactThresholdPercent: parseInt(val, 10) });
      });
      makeSelectRow(L2.acTok, "", [
        [0, L2.acUnlimited],
        [120000, "120K"], [150000, "150K"], [200000, "200K"],
        [300000, "300K"], [350000, "350K"], [400000, "400K"], [500000, "500K"]
      ], tokens, (val) => saveAndRerender({ autoCompactThresholdTokens: parseInt(val, 10) }));
    }

    makeSelectRow(L2.acSettle, "", [
      [60, "60s"], [90, "90s"], [180, "180s"]
    ], settleSec, (val) => saveAndRerender({ autoCompactSettleSec: parseInt(val, 10) }));

    const idleRow = document.createElement("div");
    idleRow.className = "mgy-ai-row";
    const idleLeft = document.createElement("div");
    idleLeft.style.cssText = "min-width:0;flex:1 1 auto;";
    idleLeft.innerHTML = `<div class="mgy-ai-label"><span>${escHtml(L2.acIdle)}</span></div><div class="mgy-ai-sub">${escHtml(L2.acIdleSub)}</div>`;
    const idleSw = document.createElement("button");
    idleSw.type = "button";
    idleSw.className = "mgy-ai-switch";
    idleSw.setAttribute("role", "switch");
    idleSw.setAttribute("aria-checked", idleOn ? "true" : "false");
    idleSw.innerHTML = `<span class="mgy-ai-switch-thumb"></span>`;
    idleSw.addEventListener("click", () => saveAndRerender({ autoCompactIdleEnabled: !idleOn }));
    idleRow.appendChild(idleLeft);
    idleRow.appendChild(idleSw);
    card.appendChild(idleRow);

    if (idleOn) {
      makeSelectRow(L2.acIdleMins, "", [[10, "10m"], [15, "15m"], [30, "30m"]], idleMins, (val) => saveAndRerender({ autoCompactIdleMinutes: parseInt(val, 10) }));
      makeSelectRow(L2.acIdleTok, "", [[100000, "100K"], [120000, "120K"], [150000, "150K"]], idleTok, (val) => saveAndRerender({ autoCompactIdleMinTokens: parseInt(val, 10) }));
    }

    if (!state.prefs.postCompactRehydrateEnabled) {
      const tip = document.createElement("div");
      tip.className = "mgy-ai-sub";
      tip.style.cssText = "padding:2px 0 4px;";
      tip.textContent = L2.acRehydrateTip;
      card.appendChild(tip);
    }
  }

  function renderAssistTab(body) {
    const card1 = document.createElement("div");
    card1.className = "mgy-ai-card";
    card1.innerHTML = `<div style="font-weight:600;font-size:12.5px;opacity:0.8;">${escHtml(L2.secAssist)}</div>`;
    appendToggleRows(card1, [
      ["nextPromptEnabled", L.tNextPrompt, L.tNextPromptSub]
    ]);
    appendAutoCompactControls(card1, body);
    appendToggleRows(card1, [
      ["postCompactRehydrateEnabled", L.tRehydrate, L.tRehydrateSub]
    ]);
    body.appendChild(card1);

    const card2 = document.createElement("div");
    card2.className = "mgy-ai-card";
    body.appendChild(card2);
    renderEngineCardInto(card2, "assist", body);

    const card3 = document.createElement("div");
    card3.className = "mgy-ai-card";
    body.appendChild(card3);
    renderDictationEngineCardInto(card3);
  }

  function renderDictationEngineCardInto(card) {
    let pendingClearKey = false;
    let draftVersion = 0;
    card.textContent = "";

    const hdr = document.createElement("div");
    hdr.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;";
    const titleEl = document.createElement("div");
    titleEl.style.cssText = "font-weight:600;font-size:12.5px;opacity:0.8;";
    titleEl.textContent = STT_L.title;
    const activeLbl = document.createElement("span");
    activeLbl.className = "mgy-ai-sub";
    activeLbl.style.marginTop = "0";
    activeLbl.textContent = state.dictationDisplayName || STT_L.optBuiltin;
    hdr.appendChild(titleEl);
    hdr.appendChild(activeLbl);
    card.appendChild(hdr);

    const modeSel = document.createElement("select");
    modeSel.className = "mgy-ai-select";
    modeSel.setAttribute("data-mgy-stt-mode", "1");
    [
      ["", STT_L.optBuiltin],
      ["openai_stt", STT_L.optCustom]
    ].forEach(([val, lbl]) => {
      const o = document.createElement("option");
      o.value = val;
      o.textContent = lbl;
      modeSel.appendChild(o);
    });
    modeSel.value = String(state.prefs.dictationEngineMode || "").toLowerCase() === "openai_stt" ? "openai_stt" : "";
    card.appendChild(modeSel);

    const hintEl = document.createElement("div");
    hintEl.className = "mgy-ai-sub";
    hintEl.style.lineHeight = "1.5";
    hintEl.textContent = STT_L.hintBuiltin;
    card.appendChild(hintEl);

    const customWrap = document.createElement("div");
    customWrap.style.cssText = "display:flex;flex-direction:column;gap:10px;";

    const presetsWrap = document.createElement("div");
    const baseInput = document.createElement("input");
    baseInput.className = "mgy-ai-input";
    baseInput.dir = "ltr";
    baseInput.placeholder = "http://127.0.0.1:8000/v1";
    baseInput.value = state.prefs.dictationBaseUrl || "";

    const modelInput = document.createElement("input");
    modelInput.className = "mgy-ai-input";
    modelInput.dir = "ltr";
    modelInput.placeholder = "FunAudioLLM/SenseVoiceSmall / whisper-1";
    modelInput.value = state.prefs.dictationModel || "";

    const langInput = document.createElement("input");
    langInput.className = "mgy-ai-input";
    langInput.dir = "ltr";
    langInput.placeholder = "zh / en / ja";
    langInput.value = state.prefs.dictationLanguage || "";

    const keyInput = document.createElement("input");
    keyInput.className = "mgy-ai-input";
    keyInput.dir = "ltr";
    keyInput.type = "password";
    keyInput.autocomplete = "off";
    const keyInfoRow = document.createElement("div");
    keyInfoRow.style.cssText = "display:flex;align-items:center;justify-content:space-between;font-size:11.5px;opacity:0.75;margin-top:4px;";

    const feedback = document.createElement("div");
    feedback.setAttribute("role", "status");
    feedback.style.cssText = "font-size:12px;line-height:1.45;min-height:18px;";

    function originKeyForSTT(rawUrl) {
      const eff = String(rawUrl || "").trim();
      if (!eff) return "";
      try {
        const u = new URL(eff);
        if (u.protocol !== "https:" && u.protocol !== "http:") return "";
        let port = u.port;
        if ((u.protocol === "https:" && port === "443") || (u.protocol === "http:" && port === "80")) port = "";
        const rawHost = u.hostname.toLowerCase();
        const host = rawHost.includes(":") && !rawHost.startsWith("[") ? "[" + rawHost + "]" : rawHost;
        return "openai_stt|" + u.protocol + "//" + host + (port ? ":" + port : "");
      } catch (_) {
        return "";
      }
    }

    function currentSavedMaskedKey() {
      if (pendingClearKey) return "";
      const slot = originKeyForSTT(baseInput.value);
      const slots = state.savedKeySlots || {};
      if (slot && slots[slot]) return slots[slot];
      if (state.dictationHasCustomApiKey && slot && slot === originKeyForSTT(state.prefs.dictationBaseUrl)) {
        return state.dictationMaskedApiKey || "";
      }
      return "";
    }

    function syncFields() {
      const isCustom = modeSel.value === "openai_stt";
      customWrap.style.display = isCustom ? "flex" : "none";
      if (!isCustom) return;

      presetsWrap.textContent = "";
      const presets = Array.isArray(state.dictationPresets) && state.dictationPresets.length ? state.dictationPresets : [
        { id: "local-sensevoice", label: "Local SenseVoice", baseUrl: "http://127.0.0.1:8000/v1", defaultModel: "FunAudioLLM/SenseVoiceSmall" },
        { id: "whisper-cpp", label: "whisper.cpp", baseUrl: "http://127.0.0.1:8080/v1", defaultModel: "whisper-1" },
        { id: "siliconflow-stt", label: "SiliconFlow", baseUrl: "https://api.siliconflow.cn/v1", defaultModel: "FunAudioLLM/SenseVoiceSmall" },
        { id: "groq-stt", label: "Groq", baseUrl: "https://api.groq.com/openai/v1", defaultModel: "whisper-large-v3-turbo" },
        { id: "openai-stt", label: "OpenAI", baseUrl: "https://api.openai.com/v1", defaultModel: "gpt-4o-mini-transcribe" }
      ];
      const lbl = document.createElement("div");
      lbl.className = "mgy-ai-sub";
      lbl.style.marginBottom = "4px";
      lbl.textContent = L.presets;
      presetsWrap.appendChild(lbl);
      const chips = document.createElement("div");
      chips.className = "mgy-ai-chips";
      presets.forEach((ep) => {
        const c = document.createElement("button");
        c.type = "button";
        c.className = "mgy-ai-chip" + ((baseInput.value || "").trim().toLowerCase() === (ep.baseUrl || "").trim().toLowerCase() ? " active" : "");
        c.textContent = ep.label;
        c.addEventListener("click", () => {
          draftVersion++;
          feedback.textContent = "";
          pendingClearKey = false;
          baseInput.value = ep.baseUrl || "";
          if (ep.defaultModel) modelInput.value = ep.defaultModel;
          keyInput.value = "";
          syncFields();
        });
        chips.appendChild(c);
      });
      presetsWrap.appendChild(chips);

      const savedMasked = currentSavedMaskedKey();
      keyInput.placeholder = savedMasked ? (L.apiKeySaved + savedMasked) : ("sk-... · " + STT_L.optionalTag);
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
          draftVersion++;
          pendingClearKey = true;
          keyInput.value = "";
          syncFields();
        });
        keyInfoRow.appendChild(s);
        keyInfoRow.appendChild(clr);
      } else {
        keyInfoRow.style.display = "none";
      }
    }

    const baseGroup = document.createElement("div");
    baseGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(L.baseUrl)}</div>`;
    baseGroup.appendChild(baseInput);

    const modelGroup = document.createElement("div");
    modelGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(L.modelId + " · " + STT_L.optionalTag)}</div>`;
    modelGroup.appendChild(modelInput);

    const langGroup = document.createElement("div");
    langGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(STT_L.langLabel)}</div>`;
    langGroup.appendChild(langInput);

    const keyGroup = document.createElement("div");
    keyGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(L.apiKey + " · " + STT_L.optionalTag)}</div>`;
    keyGroup.appendChild(keyInput);
    keyGroup.appendChild(keyInfoRow);

    [baseInput, modelInput, langInput, keyInput].forEach((inp) => {
      inp.addEventListener("input", () => {
        draftVersion++;
        feedback.textContent = "";
        if (inp === keyInput && pendingClearKey) pendingClearKey = false;
        if (inp === baseInput || inp === keyInput) syncFields();
      });
    });

    customWrap.appendChild(presetsWrap);
    customWrap.appendChild(baseGroup);
    customWrap.appendChild(modelGroup);
    customWrap.appendChild(keyGroup);
    card.appendChild(langGroup);
    card.appendChild(customWrap);

    modeSel.addEventListener("change", () => {
      draftVersion++;
      feedback.textContent = "";
      syncFields();
    });
    syncFields();

    const actRow = document.createElement("div");
    actRow.style.cssText = "display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-top:4px;";
    const saveBtn = document.createElement("button");
    saveBtn.type = "button";
    saveBtn.className = "mgy-ai-btn primary";
    saveBtn.textContent = L.saveBtn;
    const testBtn = document.createElement("button");
    testBtn.type = "button";
    testBtn.className = "mgy-ai-btn";
    testBtn.textContent = STT_L.testBtn;

    async function submitSTT(test) {
      if (saveBtn.disabled) return;
      const submittedVersion = draftVersion;
      saveBtn.disabled = testBtn.disabled = modeSel.disabled = true;
      if (test) testBtn.textContent = L.testing;
      feedback.textContent = "";
      const started = performance.now();
      try {
        const patch = {
          dictationEngineMode: modeSel.value,
          dictationLanguage: langInput.value.trim()
        };
        if (modeSel.value === "openai_stt") {
          patch.dictationBaseUrl = baseInput.value.trim();
          patch.dictationModel = modelInput.value.trim();
          const k = keyInput.value.trim();
          if (k || pendingClearKey) patch.dictationApiKey = k;
        }
        if (test) {
          patch.testConnection = true;
          patch.testTarget = "dictation";
        }
        const data = await savePrefsPatch(patch);
        activeLbl.textContent = state.dictationDisplayName || STT_L.optBuiltin;
        if (draftVersion === submittedVersion) {
          pendingClearKey = false;
          keyInput.value = "";
          syncFields();
        }
        if (draftVersion !== submittedVersion) return;
        if (test) {
          const ms = data.testLatencyMs ?? Math.round(performance.now() - started);
          feedback.style.color = data.testOk ? "var(--mgy-green,#22c55e)" : "var(--mgy-red,#f87171)";
          feedback.textContent = `${data.testOk ? "✓" : "✗"} (${ms} ms) ${data.testMessage || data.error || ""}`;
          return;
        }
        feedback.style.color = "var(--mgy-green,#22c55e)";
        feedback.textContent = "✓ " + L.savedOk + (state.dictationDisplayName ? (" (" + state.dictationDisplayName + ")") : "");
      } catch (err) {
        if (draftVersion !== submittedVersion) return;
        feedback.style.color = "var(--mgy-red,#f87171)";
        feedback.textContent = "✗ " + err.message;
      } finally {
        saveBtn.disabled = testBtn.disabled = modeSel.disabled = false;
        testBtn.textContent = STT_L.testBtn;
      }
    }
    saveBtn.addEventListener("click", () => submitSTT(false));
    testBtn.addEventListener("click", () => submitSTT(true));
    actRow.appendChild(saveBtn);
    actRow.appendChild(testBtn);
    card.appendChild(actRow);
    card.appendChild(feedback);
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
      ["chapterTitleTranslateEnabled", L.tChapter, L.tChapterSub],
      [["stepPlanTranslateEnabled", "focusTranslateEnabled"], L.tLiveStatus, L.tLiveStatusSub],
      ["stepDetailTranslateEnabled", L.tDetail, L.tDetailSub],
      ["swarmTranslateEnabled", L.tSwarm, L.tSwarmSub],
      ["voiceSummaryTranslateEnabled", L.tVoiceSummary, L.tVoiceSummarySub]
    ]);

    // Target language selector (defaults to Follow System / Auto)
    const langRow = document.createElement("div");
    langRow.className = "mgy-ai-row";
    const langLeft = document.createElement("div");
    langLeft.className = "mgy-ai-label";
    langLeft.style.cssText = "min-width:0;flex:1 1 auto;";
    langLeft.textContent = L.tLang;
    const langSel = document.createElement("select");
    langSel.className = "mgy-ai-select";
    langSel.style.cssText = "width:200px;max-width:55%;flex:0 0 auto;";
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
      { id: "openai", name: IS_EN ? "OpenAI-Compatible API" : (IS_TR ? "OpenAI Uyumlu API" : (IS_VI ? "API tương thích OpenAI" : (IS_KO ? "OpenAI 호환 API" : (IS_PT_BR ? "API compatível com OpenAI" : (IS_RU ? "OpenAI-совместимый API" : (IS_ES ? "API compatible con OpenAI" : (IS_DE ? "OpenAI-kompatible API" : (IS_FR ? "API compatible OpenAI" : (IS_ID ? "API Kompatibel OpenAI" : (IS_TH ? "API ที่เข้ากันได้กับ OpenAI" : (IS_IT ? "API compatibile OpenAI" : (IS_PL ? "API zgodne z OpenAI" : (IS_AR ? "واجهة API متوافقة مع OpenAI" : (IS_UK ? "OpenAI-сумісний API" : (IS_HE ? "API תואם OpenAI" : (IS_MS ? "API Serasi OpenAI" : (IS_JA ? "OpenAI 互換 API" : (IS_ZH_HANT ? "OpenAI 相容介面" : "OpenAI 兼容接口")))))))))))))))))), defaultBaseUrl: "https://api.openai.com/v1", defaultModel: "gpt-6-luna", requiresApiKey: true, supportsModelFetch: true, endpointPresets: [
        { id: "deepseek", label: "DeepSeek", baseUrl: "https://api.deepseek.com/v1", defaultModel: "deepseek-flash" }
      ] },
      { id: "builtin", name: IS_EN ? "Antigravity Built-in" : (IS_TR ? "Antigravity Dahili" : (IS_VI ? "Antigravity tích hợp" : (IS_KO ? "Antigravity 기본 내장" : (IS_PT_BR ? "Antigravity Integrado" : (IS_RU ? "Встроенный Antigravity" : (IS_ES ? "Antigravity integrado" : (IS_DE ? "Antigravity Integriert" : (IS_FR ? "Antigravity intégré" : (IS_ID ? "Antigravity Bawaan" : (IS_TH ? "Antigravity ในตัว" : (IS_IT ? "Antigravity integrato" : (IS_PL ? "Wbudowany Antigravity" : (IS_AR ? "Antigravity المدمج" : (IS_UK ? "Вбудований Antigravity" : (IS_HE ? "Antigravity מובנה" : (IS_MS ? "Antigravity Terbina Dalam" : (IS_JA ? "Antigravity 内蔵" : (IS_ZH_HANT ? "Antigravity 內建" : "Antigravity 内置")))))))))))))))))), defaultModel: "gemini-3.5-flash-lite", requiresApiKey: false, notice: L.builtinNotice }
    ];
    const providers = baseProviders.filter((spec) => isTr || spec.translationOnly !== true).map((spec) => {
      const custom = spec.id !== "builtin";
      const translationOnly = spec.translationOnly === true;
      const acceptsApiKey = spec.acceptsApiKey ?? custom;
      const category = spec.category || (
        spec.id === "openai_mt"
          ? "dedicated_mt"
          : (translationOnly ? (acceptsApiKey ? "machine_api" : "machine_free") : "llm")
      );
      return {
        ...spec,
        category,
        translationOnly,
        usesModel: spec.usesModel ?? custom,
        usesBaseUrl: spec.usesBaseUrl ?? custom,
        acceptsApiKey
      };
    });
    if (isTr) providers.unshift({ id: "inherit", name: L2.optFollowAssist, category: "" });

    let curMode = isTr
      ? (state.prefs.translateEngineMode || "inherit").toLowerCase()
      : (state.prefs.engineMode || "openai").toLowerCase();
    const provSel = document.createElement("select");
    provSel.className = "mgy-ai-select";
    const catLabels = {
      machine_free: L2.catMachineFree || L2.mtFree || "Free MT",
      machine_api: L2.catMachineApi || L2.mtLabel || "MT API",
      dedicated_mt: L2.catDedicatedMt || "Dedicated MT",
      llm: L2.catLlm || "General LLMs"
    };
    const groupOrder = ["machine_free", "machine_api", "dedicated_mt", "llm"];
    const groupEls = new Map();
    providers.forEach((p) => {
      const o = document.createElement("option");
      o.value = p.id;
      const tag = p.translationOnly
        ? (p.category === "dedicated_mt" ? (L2.mtDedicated || "MT") : (p.acceptsApiKey ? L2.mtLabel : L2.mtFree))
        : "";
      o.textContent = (p.name || p.id) + (tag ? " · " + tag : "");
      if (isTr && p.category) {
        let grp = groupEls.get(p.category);
        if (!grp) {
          grp = document.createElement("optgroup");
          grp.label = catLabels[p.category] || p.category;
          groupEls.set(p.category, grp);
        }
        grp.appendChild(o);
      } else {
        provSel.appendChild(o);
      }
    });
    if (isTr) {
      groupOrder.forEach((k) => {
        const grp = groupEls.get(k);
        if (grp) provSel.appendChild(grp);
      });
      groupEls.forEach((grp, k) => {
        if (!groupOrder.includes(k)) provSel.appendChild(grp);
      });
    }
    provSel.value = providers.some((p) => p.id === curMode) ? curMode : providers[0]?.id || "";
    provSel.disabled = !providers.length;

    const provRow = document.createElement("div");
    provRow.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;display:flex;justify-content:space-between;gap:8px;flex-wrap:wrap;"><span>${escHtml(L.provider)}</span><span style="opacity:0.85;min-width:0;overflow:hidden;text-overflow:ellipsis;"></span></div>`;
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
    baseInput.dir = "ltr";
    baseInput.value = isTr ? (state.prefs.translateCustomBaseUrl || "") : (state.prefs.customBaseUrl || "");
    const appIdInput = document.createElement("input");
    appIdInput.className = "mgy-ai-input";
    appIdInput.dir = "ltr";
    appIdInput.type = "text";
    appIdInput.autocomplete = "off";
    const keyInput = document.createElement("input");
    keyInput.className = "mgy-ai-input";
    keyInput.dir = "ltr";
    keyInput.type = "password";
    keyInput.autocomplete = "off";
    const keyInfoRow = document.createElement("div");
    keyInfoRow.style.cssText = "display:flex;align-items:center;justify-content:space-between;font-size:11.5px;opacity:0.75;margin-top:4px;";
    const modelInput = document.createElement("input");
    modelInput.className = "mgy-ai-input";
    modelInput.dir = "ltr";
    modelInput.value = isTr ? (state.prefs.translateCustomModel || "") : (state.prefs.customModel || "");
    const protoSel = document.createElement("select");
    protoSel.className = "mgy-ai-select";
    [
      { value: "", label: L2.protoAuto || "Auto" },
      { value: "minimal_prompt", label: L2.protoMinimal || "Minimal Prompt" },
      { value: "direct_mt", label: L2.protoDirect || "Direct Bare Text" }
    ].forEach((optItem) => {
      const o = document.createElement("option");
      o.value = optItem.value;
      o.textContent = optItem.label;
      protoSel.appendChild(o);
    });
    const initProto = String(state.prefs.translationProtocol || "").trim().toLowerCase();
    protoSel.value = (initProto === "minimal_prompt" || initProto === "direct_mt") ? initProto : "";
    protoSel.addEventListener("change", editDraft);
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

    function isKeyPairSpec(sp) {
      return Boolean(sp && (sp.credentialFormat === "app_key_secret" || sp.id === "youdao"));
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
          const proto = m === "openai_mt" ? String(state.prefs.translationProtocol || "").trim() : "";
          if (u || mod || proto) return { baseUrl: u, model: mod, protocol: proto };
        }
        const tpp = state.translateProviderProfiles && state.translateProviderProfiles[m];
        if (tpp && (String(tpp.baseUrl || "").trim() || String(tpp.model || "").trim() || String(tpp.protocol || "").trim())) {
          return { baseUrl: String(tpp.baseUrl || "").trim(), model: String(tpp.model || "").trim(), protocol: String(tpp.protocol || "").trim() };
        }
        const pp = state.providerProfiles && state.providerProfiles[m];
        if (pp && (String(pp.baseUrl || "").trim() || String(pp.model || "").trim())) {
          return { baseUrl: String(pp.baseUrl || "").trim(), model: String(pp.model || "").trim(), protocol: "" };
        }
        return null;
      }
      const activeMode = String(state.prefs.engineMode || "").trim().toLowerCase() || "openai";
      if (activeMode === m) {
        const u = String(state.prefs.customBaseUrl || "").trim();
        const mod = String(state.prefs.customModel || "").trim();
        if (u || mod) return { baseUrl: u, model: mod, protocol: "" };
      }
      const pp = state.providerProfiles && state.providerProfiles[m];
      if (pp && (String(pp.baseUrl || "").trim() || String(pp.model || "").trim())) {
        return { baseUrl: String(pp.baseUrl || "").trim(), model: String(pp.model || "").trim(), protocol: "" };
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
      if (sp && (String(sp.baseUrl || "").trim() || String(sp.model || "").trim() || String(sp.protocol || "").trim())) {
        return { baseUrl: String(sp.baseUrl || "").trim(), model: String(sp.model || "").trim(), protocol: String(sp.protocol || "").trim() };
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
      const isOpenAIMT = !!(isTr && spec.id === "openai_mt");
      const isKeyPair = isKeyPairSpec(spec);
      customWrap.style.display = spec.usesModel || spec.usesBaseUrl || spec.acceptsApiKey ? "flex" : "none";
      baseGroup.style.display = spec.usesBaseUrl ? "block" : "none";
      appIdGroup.style.display = spec.acceptsApiKey && isKeyPair ? "block" : "none";
      keyGroup.style.display = spec.acceptsApiKey ? "block" : "none";
      modelGroup.style.display = spec.usesModel ? "block" : "none";
      protoGroup.style.display = isOpenAIMT ? "block" : "none";
      fetchBtn.style.display = spec.usesModel && spec.supportsModelFetch !== false ? "" : "none";
      baseGroup.firstElementChild.textContent = L.baseUrl + (spec.translationOnly && spec.usesBaseUrl && !spec.defaultBaseUrl ? " · " + L2.required : "");
      appIdGroup.firstElementChild.textContent = `${L2.appIdLabel} · ${L2.required}`;
      keyGroup.firstElementChild.textContent = isKeyPair
        ? `${L2.appSecretLabel} · ${L2.required}`
        : L.apiKey + (spec.translationOnly ? " · " + (spec.requiresApiKey ? L2.required : L2.mtOptional) : "");
      modelHdr.firstElementChild.textContent = L.modelId + (isOpenAIMT ? " · " + L2.required : "");
      if (fromProviderChange) {
        const saved = savedProfileFor(spec.id);
        baseInput.value = spec.usesBaseUrl ? saved?.baseUrl || (spec.id === "deepl" ? "" : spec.defaultBaseUrl || "") : "";
        modelInput.value = spec.usesModel ? saved?.model || spec.defaultModel || "" : "";
        const sp = isOpenAIMT ? String(saved?.protocol || "").trim().toLowerCase() : "";
        protoSel.value = (sp === "minimal_prompt" || sp === "direct_mt") ? sp : "";
        appIdInput.value = "";
        keyInput.value = "";
        pendingClearKey = null;
        remoteModelsWrap.textContent = "";
        remoteModelsWrap.style.display = "none";
      }
      if (isNonCustom) return;
      baseInput.placeholder = spec.id === "deepl" ? "Free / Pro" : spec.defaultBaseUrl || "";
      const savedMasked = spec.acceptsApiKey && !pendingClearKey ? currentSavedMaskedKey(spec) : "";
      appIdInput.placeholder = savedMasked ? (L.apiKeySaved + savedMasked) : L2.appIdPlaceholder;
      keyInput.placeholder = savedMasked
        ? (L.apiKeySaved + savedMasked)
        : (isKeyPair ? L2.appSecretPlaceholder : (spec.keyPlaceholder || "API Key"));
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
            if (spec.id === "openai_mt" && slotSaved && typeof slotSaved.protocol === "string") {
              const sp = slotSaved.protocol.trim().toLowerCase();
              protoSel.value = (sp === "minimal_prompt" || sp === "direct_mt") ? sp : "";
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
          appIdInput.value = "";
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

    const appIdGroup = document.createElement("div");
    appIdGroup.style.display = "none";
    appIdGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(L2.appIdLabel)}</div>`;
    appIdGroup.appendChild(appIdInput);

    const keyGroup = document.createElement("div");
    keyGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(L.apiKey)}</div>`;
    keyGroup.appendChild(keyInput);
    keyGroup.appendChild(keyInfoRow);

    appIdInput.addEventListener("input", () => {
      editDraft();
      if (pendingClearKey) {
        pendingClearKey = null;
        syncCustomFields(false);
      }
    });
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

    const protoGroup = document.createElement("div");
    protoGroup.style.display = "none";
    protoGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(L2.protoLabel || "Translation Protocol")}</div>`;
    protoGroup.appendChild(protoSel);
    const protoHintEl = document.createElement("div");
    protoHintEl.className = "mgy-ai-sub";
    protoHintEl.style.cssText = "margin-top:4px;font-size:11px;opacity:0.74;line-height:1.4;";
    protoHintEl.textContent = L2.protoHint || "";
    protoGroup.appendChild(protoHintEl);

    customWrap.appendChild(presetsWrap);
    customWrap.appendChild(baseGroup);
    customWrap.appendChild(appIdGroup);
    customWrap.appendChild(keyGroup);
    customWrap.appendChild(modelGroup);
    customWrap.appendChild(protoGroup);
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
      const isKeyPair = isKeyPairSpec(spec);
      const rawAppId = appIdInput.value.trim();
      const rawSecret = keyInput.value.trim();
      let key = rawSecret;
      if (isKeyPair) {
        if ((rawAppId && !rawSecret) || (!rawAppId && rawSecret) || (rawAppId && /[\s:：]/.test(rawAppId)) || (rawSecret && /\s/.test(rawSecret))) {
          throw new Error(`${spec.name} · ${L2.pairRequired}`);
        }
        key = rawAppId && rawSecret ? `${rawAppId}:${rawSecret}` : "";
      }
      // 空地址不表示换槽。提交时按网关即将使用的槽位再核对一次。
      const clear = !key && pendingClearKey && pendingClearKey.target === target &&
        pendingClearKey.provider === mode && pendingClearKey.origin &&
        pendingClearKey.origin === originSlotKeyFor(mode, base);
      if (isTr) {
        if (spec.translationOnly && spec.usesBaseUrl && !spec.defaultBaseUrl && !base) {
          throw new Error(`${spec.name} · Base URL · ${L2.required}`);
        }
        const trimmedModel = modelInput.value.trim();
        if (spec.translationOnly && spec.usesModel && !spec.defaultModel && !trimmedModel) {
          throw new Error(`${spec.name} · Model ID · ${L2.required}`);
        }
        if (spec.translationOnly && spec.requiresApiKey && !key && (clear ? test : !currentSavedMaskedKey(spec, false))) {
          throw new Error(isKeyPair ? `${spec.name} · ${L2.pairRequired}` : `${spec.name} · API Key · ${L2.required}`);
        }
        const patch = { translateEngineMode: mode === "inherit" ? "" : mode };
        if (spec.usesBaseUrl) patch.translateCustomBaseUrl = base;
        if (spec.usesModel) patch.translateCustomModel = trimmedModel;
        if (mode === "openai_mt") patch.translationProtocol = protoSel.value || "auto";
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
            appIdInput.value = "";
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
    statusSel.style.cssText = "width:auto;min-width:140px;max-width:100%;";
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
                (sm.translated ? `<div style="margin-top:2px;">${IS_RTL ? "←" : "→"} ${escHtml(sm.translated)}</div>` : "");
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

