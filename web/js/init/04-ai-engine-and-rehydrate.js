  function editEngineDraftWeb() {
    const draft = aiAssistState.engineDraft;
    draft.draftVersion++;
    draft.dirty = true;
    draft.feedbackOk = null;
    draft.feedbackMsg = "";
    draft.feedbackLatencyMs = 0;
  }

  function invalidateRemoteModelsWeb() {
    if (aiAssistState.fetchModelsController) {
      try { aiAssistState.fetchModelsController.abort(); } catch (_) {}
      aiAssistState.fetchModelsController = null;
    }
    aiAssistState.isFetchingModels = false;
    aiAssistState.remoteModelsError = "";
    aiAssistState.engineDraft.feedbackOk = null;
    aiAssistState.engineDraft.feedbackMsg = "";
    aiAssistState.engineDraft.feedbackLatencyMs = 0;
  }

  function renderRemoteModelsDialogList() {
    const listEl = document.getElementById("ai-remote-models-list");
    const statusEl = document.getElementById("ai-remote-models-status");
    const titleEl = document.getElementById("ai-models-dialog-title");
    const refreshBtn = document.getElementById("btn-ai-remote-models-refresh");
    const searchInput = document.getElementById("ai-remote-models-search");
    if (titleEl) titleEl.textContent = p4AI("选择可用模型", "選擇可用模型", "Select Model", "モデルを選択", "Model Seç", "Chọn mô hình", "모델 선택", "Selecionar modelo", "Выбор модели", "Seleccionar modelo", "Modell wählen", "Choisir un modèle", "Pilih Model", "เลือกโมเดล", "Seleziona modello", "Wybierz model", "اختر النموذج", "Вибір моделі", "בחירת מודל", "Pilih Model");
    if (refreshBtn) {
      refreshBtn.textContent = aiAssistState.isFetchingModels
        ? p4AI("拉取中...", "取得中...", "Fetching...", "取得中...", "Getiriliyor...", "Đang tải...", "불러오는 중...", "Buscando...", "Загрузка...", "Obteniendo...", "Lädt...", "Chargement...", "Memuat...", "กำลังดึงข้อมูล...", "Caricamento...", "Pobieranie...", "جارٍ الجلب...", "Завантаження...", "טוען...", "Memuat...")
        : p4AI("刷新", "重新整理", "Refresh", "更新", "Yenile", "Làm mới", "새로고침", "Atualizar", "Обновить", "Actualizar", "Aktualisieren", "Actualiser", "Muat ulang", "รีเฟรช", "Aggiorna", "Odśwież", "تحديث", "Оновити", "רענון", "Muat semula");
      refreshBtn.disabled = aiAssistState.isFetchingModels;
    }
    if (searchInput) {
      searchInput.placeholder = p4AI("搜索模型 ID...", "搜尋模型 ID...", "Search model ID...", "モデル ID を検索...", "Model ID ara...", "Tìm ID mô hình...", "모델 ID 검색...", "Buscar ID do modelo...", "Поиск ID модели...", "Buscar ID de modelo...", "Modell-ID suchen...", "Rechercher un ID de modèle...", "Cari ID model...", "ค้นหา ID โมเดล...", "Cerca ID modello...", "Szukaj ID modelu...", "ابحث عن معرّف النموذج...", "Пошук ID моделі...", "חיפוש מזהה מודל...", "Cari ID model...");
    }
    if (statusEl) {
      statusEl.textContent = aiAssistState.remoteModelsError || "";
      statusEl.classList.toggle("hidden", !aiAssistState.remoteModelsError);
    }
    if (!listEl) return;
    const q = String(searchInput?.value || "").trim().toLowerCase();
    const models = Array.isArray(aiAssistState.remoteModels) ? aiAssistState.remoteModels : [];
    const filtered = q
      ? models.filter((m) => String(m.id || "").toLowerCase().includes(q) || String(m.name || "").toLowerCase().includes(q))
      : models;

    listEl.textContent = "";
    if (filtered.length === 0) {
      const empty = document.createElement("div");
      empty.className = "ai-models-empty";
      empty.textContent = aiAssistState.isFetchingModels
        ? p4AI("正在拉取模型列表...", "正在取得模型清單...", "Fetching models...", "モデル一覧を取得中...", "Modeller getiriliyor...", "Đang tải danh sách mô hình...", "모델 목록을 불러오는 중...", "Buscando modelos...", "Загрузка списка моделей...", "Obteniendo modelos...", "Modelle werden geladen...", "Chargement des modèles...", "Memuat daftar model...", "กำลังดึงรายการโมเดล...", "Caricamento modelli...", "Pobieranie modeli...", "جارٍ جلب قائمة النماذج...", "Завантаження списку моделей...", "טוען רשימת מודלים...", "Memuat senarai model...")
        : p4AI("无匹配模型", "無符合的模型", "No matching models", "一致するモデルがありません", "Eşleşen model yok", "Không có mô hình khớp", "일치하는 모델이 없습니다", "Nenhum modelo encontrado", "Подходящих моделей нет", "No hay modelos coincidentes", "Keine passenden Modelle", "Aucun modèle correspondant", "Tidak ada model cocok", "ไม่พบโมเดลที่ตรงกัน", "Nessun modello trovato", "Brak pasujących modeli", "لا توجد نماذج مطابقة", "Немає відповідних моделей", "אין מודלים תואמים", "Tiada model sepadan");
      listEl.appendChild(empty);
      return;
    }

    const currentModel = String(aiAssistState.engineDraft.model || "").trim();
    const frag = document.createDocumentFragment();
    for (const item of filtered) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "ai-models-item" + (currentModel === item.id ? " is-selected" : "");
      const left = document.createElement("div");
      left.className = "ai-models-item-text";
      const idEl = document.createElement("div");
      idEl.className = "ai-models-item-id";
      idEl.textContent = item.id || "";
      left.appendChild(idEl);
      if (item.name && item.name !== item.id) {
        const nameEl = document.createElement("div");
        nameEl.className = "ai-models-item-name";
        nameEl.textContent = item.name;
        left.appendChild(nameEl);
      }
      btn.appendChild(left);
      if (currentModel === item.id) {
        const check = document.createElement("span");
        check.className = "ai-models-item-check";
        check.textContent = "✓";
        btn.appendChild(check);
      }
      btn.addEventListener("click", () => {
        editEngineDraftWeb();
        aiAssistState.engineDraft.model = item.id || "";
        const modelInput = document.getElementById("settings-ai-model-input");
        if (modelInput) modelInput.value = aiAssistState.engineDraft.model;
        renderAIAssistEngineSubpage();
        const dlg = document.getElementById("dialog-ai-remote-models");
        if (dlg?.open) dlg.close();
      });
      frag.appendChild(btn);
    }
    listEl.appendChild(frag);
  }

  async function fetchRemoteModelsWeb(openDialogOnSuccess = true) {
    const draft = aiAssistState.engineDraft;
    const spec = engineSpecWeb(draft);
    if (!spec?.usesModel || !spec.supportsModelFetch) return;
    if (aiAssistState.fetchModelsController) {
      try { aiAssistState.fetchModelsController.abort(); } catch (_) {}
    }
    const controller = new AbortController();
    aiAssistState.fetchModelsController = controller;
    const modeSnap = draft.mode;
    const urlSnap = String(draft.baseUrl || "").trim();
    const targetSlot = originSlotKeyWeb(modeSnap, urlSnap);
    aiAssistState.isFetchingModels = true;
    aiAssistState.remoteModelsError = "";
    renderAIAssistEngineSubpage();
    renderRemoteModelsDialogList();

    try {
      const payload = { engineMode: modeSnap, customBaseUrl: urlSnap };
      const k = String(draft.apiKey || "").trim();
      if (k) payload.customApiKey = k;
      const resp = await fetch("/gateway/ai-assist/models", {
        method: "POST",
        headers: { ...aiAssistHeaders, "Content-Type": "application/json" },
        body: JSON.stringify(payload),
        signal: controller.signal,
      });
      const data = await resp.json().catch(() => ({}));
      if (controller.signal.aborted) return;
      if (modeSnap !== aiAssistState.engineDraft.mode || targetSlot !== originSlotKeyWeb(aiAssistState.engineDraft.mode, aiAssistState.engineDraft.baseUrl)) {
        return;
      }
      aiAssistState.isFetchingModels = false;
      aiAssistState.fetchModelsController = null;
      if (!resp.ok) {
        aiAssistState.remoteModelsError = data?.error || `HTTP ${resp.status}`;
      } else if (data?.error && (!Array.isArray(data.models) || data.models.length === 0)) {
        aiAssistState.remoteModelsError = data.error;
      } else {
        aiAssistState.remoteModels = Array.isArray(data.models) ? data.models : [];
        aiAssistState.remoteModelsSlotKey = targetSlot;
        aiAssistState.remoteModelsError = data?.error || (aiAssistState.remoteModels.length === 0
          ? p4AI("未获取到可用模型", "未取得可用模型", "No models returned", "利用可能なモデルが見つかりませんでした", "Kullanılabilir model bulunamadı", "Không tìm thấy mô hình khả dụng", "사용 가능한 모델을 찾지 못했습니다", "Nenhum modelo retornado", "Модели не найдены", "No se devolvieron modelos", "Keine Modelle zurückgegeben", "Aucun modèle renvoyé", "Tidak ada model yang dikembalikan", "ไม่พบโมเดลที่ใช้งานได้", "Nessun modello restituito", "Nie zwrócono żadnych modeli", "لم يتم إرجاع أي نماذج", "Моделі не знайдено", "לא הוחזרו מודלים", "Tiada model dikembalikan")
          : "");
        if (openDialogOnSuccess && aiAssistState.remoteModels.length > 0) {
          const dlg = document.getElementById("dialog-ai-remote-models");
          const searchInput = document.getElementById("ai-remote-models-search");
          if (searchInput) searchInput.value = "";
          renderRemoteModelsDialogList();
          if (dlg && !dlg.open) dlg.showModal();
        }
      }
    } catch (err) {
      if (controller.signal.aborted) return;
      aiAssistState.isFetchingModels = false;
      aiAssistState.fetchModelsController = null;
      aiAssistState.remoteModelsError = err?.message || p4AI("拉取模型列表失败", "取得模型清單失敗", "Failed to fetch models", "モデル一覧の取得に失敗しました", "Modeller getirilemedi", "Không thể tải danh sách mô hình", "모델 목록을 불러오지 못했습니다", "Falha ao buscar modelos", "Не удалось загрузить модели", "No se pudieron obtener los modelos", "Modelle konnten nicht geladen werden", "Échec du chargement des modèles", "Gagal memuat daftar model", "ดึงรายการโมเดลไม่สำเร็จ", "Impossibile recuperare i modelli", "Nie udało się pobrać modeli", "فشل جلب النماذج", "Не вдалося завантажити моделі", "טעינת המודלים נכשלה", "Gagal mendapatkan senarai model");
    }
    renderAIAssistEngineSubpage();
    renderRemoteModelsDialogList();
  }

  function renderAIAssistEngineSubpage() {
    const root = document.getElementById("settings-sub-ai-assist-engine");
    if (!root) return;
    const draft = aiAssistState.engineDraft;
    const isTr = draft.target === "translate";
    const providers = getAIAssistProvidersWeb(draft.target);
    const unavailable = !isTr && !providers.length;
    const spec = providers.find((item) => item.id === draft.mode);
    const currentSlot = originSlotKeyWeb(draft.mode, draft.baseUrl);
    const slotMasked = getSavedMaskedKeyForSlotWeb(draft.mode, draft.baseUrl, draft.target);
    const hasCachedForSlot = aiAssistState.remoteModels.length > 0 && aiAssistState.remoteModelsSlotKey === currentSlot;

    const selectEl = document.getElementById("settings-ai-engine-mode");
    if (selectEl) {
      selectEl.disabled = unavailable;
      const categoryLabels = {
        machine_free: p4AI("免费机翻", "免費機翻", "Free Machine Translation", "無料機械翻訳", "Ücretsiz Makine Çevirisi", "Dịch máy miễn phí", "무료 기계 번역", "Tradução Automática Gratuita", "Бесплатный машинный перевод", "Traducción automática gratuita", "Kostenlose maschinelle Übersetzung", "Traduction automatique gratuite", "Terjemahan Mesin Gratis", "แปลภาษาด้วยเครื่องฟรี", "Traduzione automatica gratuita", "Darmowe tłumaczenie maszynowe", "ترجمة آلية مجانية", "Безкоштовний машинний переклад", "תרגום מכונה חינמי", "Terjemahan Mesin Percuma"),
        machine_api: p4AI("机器翻译 API", "機器翻譯 API", "Machine Translation API", "機械翻訳 API", "Makine Çevirisi API", "API dịch máy", "기계 번역 API", "API de Tradução Automática", "API машинного перевода", "API de traducción automática", "API für maschinelle Übersetzung", "API de traduction automatique", "API Terjemahan Mesin", "API แปลภาษาด้วยเครื่อง", "API di traduzione automatica", "API tłumaczenia maszynowego", "API للترجمة الآلية", "API машинного перекладу", "API לתרגום מכונה", "API Terjemahan Mesin"),
        dedicated_mt: p4AI("专用翻译模型", "專用翻譯模型", "Dedicated Translation Models", "専用翻訳モデル", "Özel Çeviri Modelleri", "Mô hình dịch chuyên dụng", "전용 번역 모델", "Modelos Dedicados de Tradução", "Специализированные модели перевода", "Modelos dedicados de traducción", "Dedizierte Übersetzungsmodelle", "Modèles de traduction dédiés", "Model Terjemahan Khusus", "โมเดลแปลภาษาเฉพาะทาง", "Modelli di traduzione dedicati", "Dedykowane modele tłumaczenia", "نماذج ترجمة مخصصة", "Спеціалізовані моделі перекладу", "מודלי תרגום ייעודיים", "Model Terjemahan Khusus"),
        llm: p4AI("通用大模型", "通用大模型", "General LLMs", "汎用 LLM", "Genel Büyük Dil Modelleri", "Mô hình ngôn ngữ lớn", "범용 LLM", "LLMs Gerais", "Универсальные LLM", "LLM generales", "Allgemeine LLMs", "LLM généraux", "LLM Umum", "LLM ทั่วไป", "LLM generici", "Ogólne modele LLM", "نماذج لغوية عامة", "Універсальні LLM", "מודלי שפה כלליים", "LLM Umum"),
      };
      const labeled = [];
      if (isTr) {
        labeled.push({ id: "inherit", label: getFollowAssistOptionLabelWeb(), group: "" });
      }
      for (const x of providers) {
        const cat = x.category || (x.id === "openai_mt" ? "dedicated_mt" : (x.translationOnly ? (x.acceptsApiKey ? "machine_api" : "machine_free") : "llm"));
        const tag = x.translationOnly
          ? (cat === "dedicated_mt"
            ? p4AI("专用翻译", "專用翻譯", "Dedicated MT", "専用翻訳", "Özel Çeviri", "Dịch chuyên dụng", "전용 번역", "MT dedicado", "Спец. перевод", "MT dedicado", "Dediziertes MT", "MT dédié", "MT khusus", "แปลเฉพาะทาง", "MT dedicato", "Dedykowane MT", "ترجمة مخصصة", "Спец. переклад", "MT ייעודי", "MT khusus")
            : (x.acceptsApiKey ? t("机器翻译") : t("免费免密钥")))
          : "";
        labeled.push({ id: x.id, label: localizeAIAssistProviderNameWeb(x) + (tag ? ` · ${tag}` : ""), group: isTr ? cat : "" });
      }
      const sig = `${isTr ? "tr" : "as"}|${labeled.map((x) => `${x.group}:${x.id}:${x.label}`).join("|")}`;
      if (selectEl.dataset.providersSig !== sig) {
        selectEl.dataset.providersSig = sig;
        selectEl.textContent = "";
        const groupOrder = ["machine_free", "machine_api", "dedicated_mt", "llm"];
        const groupNodes = new Map();
        for (const item of labeled) {
          const opt = document.createElement("option");
          opt.value = item.id;
          opt.textContent = item.label;
          if (item.group) {
            let grp = groupNodes.get(item.group);
            if (!grp) {
              grp = document.createElement("optgroup");
              grp.label = categoryLabels[item.group] || item.group;
              groupNodes.set(item.group, grp);
            }
            grp.appendChild(opt);
          } else {
            selectEl.appendChild(opt);
          }
        }
        for (const catKey of groupOrder) {
          const grp = groupNodes.get(catKey);
          if (grp) selectEl.appendChild(grp);
        }
        for (const [catKey, grp] of groupNodes.entries()) {
          if (!groupOrder.includes(catKey)) selectEl.appendChild(grp);
        }
      }
      if (selectEl.value !== draft.mode) {
        selectEl.value = draft.mode;
      }
    }

    const activeModelEl = document.getElementById("settings-ai-engine-active-model");
    if (activeModelEl) {
      activeModelEl.textContent = unavailable ? t("不可用") : isTr ? getTranslateEngineSummaryLabelWeb(true) : getEngineSummaryLabelWeb();
    }

    const builtinNoticeEl = document.getElementById("ai-engine-builtin-notice");
    if (builtinNoticeEl) {
      const hint = spec?.id === "deepl" ? t("Base URL 留空时，密钥以 :fx 结尾使用 Free，否则使用 Pro。") : "";
      builtinNoticeEl.textContent = unavailable ? `${t("服务商")} · ${t("不可用")}` : [spec?.notice, hint].filter(Boolean).join(" ");
      builtinNoticeEl.classList.toggle("hidden", !builtinNoticeEl.textContent && draft.mode !== "builtin");
      if (spec?.id === "builtin" && !spec.notice) {
        builtinNoticeEl.textContent = p4AI(
          "说明：Antigravity 内置引擎通过本地 language_server 的 GetModelResponse RPC 调用轻量模型执行翻译/推理，会消耗少量 Antigravity 订阅额度。如果您担心额度或账号风控风险，建议选择 OpenAI 兼容、Gemini 或 Anthropic 等自定义推理/翻译引擎。",
          "說明：Antigravity 內建引擎透過本機 language_server 的 GetModelResponse RPC 呼叫輕量模型執行翻譯／推理，會消耗少量 Antigravity 訂閱額度。如果您擔心額度或帳號風控風險，建議選擇 OpenAI 相容、Gemini 或 Anthropic 等自訂推理／翻譯引擎。",
          "Note: Antigravity Built-in calls a lightweight model via the local language_server GetModelResponse RPC and consumes a small amount of your Antigravity subscription quota. If you are concerned about quota usage or account risk, choose a custom inference/translation engine (OpenAI-compatible, Gemini, or Anthropic).",
          "注意：Antigravity 内蔵エンジンはローカル language_server の GetModelResponse RPC を通じて軽量モデルを呼び出し、Antigravity サブスクリプション枠を少量消費します。枠消費やアカウントリスクが気になる場合は、OpenAI 互換・Gemini・Anthropic などのカスタム推論／翻訳エンジンをご利用ください。",
          "Not: Antigravity Dahili motoru, yerel language_server üzerindeki GetModelResponse RPC çağrısıyla hafif bir model kullanır ve Antigravity abonelik kotanızdan az miktarda tüketir. Kota tüketimi veya hesap riski konusunda endişeliyseniz OpenAI uyumlu, Gemini veya Anthropic gibi özel bir çıkarım/çeviri motoru seçebilirsiniz.",
          "Lưu ý: Động cơ tích hợp Antigravity gọi mô hình nhẹ qua GetModelResponse RPC cục bộ và tiêu tốn một phần nhỏ hạn mức Antigravity. Nếu bạn lo ngại hạn mức hoặc rủi ro tài khoản, hãy chọn động cơ API tùy chỉnh (tương thích OpenAI, Gemini hoặc Anthropic).",
          "안내: Antigravity 내장 엔진은 로컬 language_server의 GetModelResponse RPC로 경량 모델을 호출하여 Antigravity 구독 할당량을 소량 사용합니다. 할당량 소모나 계정 리스크가 우려된다면 OpenAI 호환, Gemini, Anthropic 같은 사용자 지정 엔진을 선택하십시오.",
          "Nota: O motor integrado ao Antigravity chama um modelo leve via GetModelResponse RPC local e consome uma pequena parte da sua cota Antigravity. Se preferir evitar uso de cota ou risco à conta, escolha uma API personalizada (compatível com OpenAI, Gemini ou Anthropic).",
          "Примечание: встроенный движок Antigravity вызывает лёгкую модель через локальный GetModelResponse RPC и расходует небольшую часть квоты Antigravity. Если вы хотите экономить квоту, выберите свой API (OpenAI-совместимый, Gemini или Anthropic).",
          "Nota: el motor integrado en Antigravity usa un modelo ligero mediante GetModelResponse RPC local y consume una pequeña parte de tu cuota de Antigravity. Si prefieres no consumir cuota, elige un motor de API propio (compatible con OpenAI, Gemini o Anthropic).",
          "Hinweis: Antigravity integriert nutzt ein leichtes Modell über den lokalen GetModelResponse-RPC und verbraucht einen kleinen Teil deines Antigravity-Kontingents. Für volle Kontrolle kannst du eine eigene API (OpenAI-kompatibel, Gemini oder Anthropic) wählen.",
          "Remarque : le moteur intégré Antigravity appelle un modèle léger via le RPC local GetModelResponse et consomme une petite part de votre quota Antigravity. Pour préserver votre quota, choisissez votre propre API (compatible OpenAI, Gemini ou Anthropic).",
          "Catatan: mesin bawaan Antigravity memanggil model ringan melalui GetModelResponse RPC lokal dan menggunakan sedikit kuota Antigravity Anda. Jika ingin menghemat kuota, pilih API kustom (kompatibel OpenAI, Gemini, atau Anthropic).",
          "หมายเหตุ: เอ็นจินในตัวของ Antigravity จะเรียกโมเดลขนาดเบาผ่าน GetModelResponse RPC ในเครื่องและใช้โควตา Antigravity เล็กน้อย หากต้องการประหยัดโควตา แนะนำให้เลือกใช้ API กำหนดเอง (รองรับ OpenAI, Gemini หรือ Anthropic)",
          "Nota: il motore integrato Antigravity richiama un modello leggero tramite GetModelResponse RPC locale e consuma una piccola parte della tua quota Antigravity. Per preservare la quota, scegli un'API personalizzata (compatibile OpenAI, Gemini o Anthropic).",
          "Uwaga: wbudowany silnik Antigravity wywołuje lekki model przez lokalne GetModelResponse RPC i zużywa niewielką część limitu Antigravity. Aby oszczędzać limit, wybierz własne API (zgodne z OpenAI, Gemini lub Anthropic).",
          "ملاحظة: يستدعي محرك Antigravity المدمج نموذجًا خفيفًا عبر GetModelResponse RPC المحلي ويستهلك جزءًا بسيطًا من حصة Antigravity. للحفاظ على حصتك، اختر API مخصصًا (متوافق مع OpenAI أو Gemini أو Anthropic).",
          "Примітка: вбудований рушій Antigravity викликає легку модель через локальний GetModelResponse RPC і витрачає невелику частину квоти Antigravity. Щоб заощадити квоту, виберіть власний API (OpenAI-сумісний, Gemini або Anthropic).",
          "הערה: המנוע המובנה של Antigravity מפעיל מודל קל דרך GetModelResponse RPC מקומי וצורך חלק קטן ממכסת Antigravity. כדי לשמור על המכסה, בחרו במנוע API מותאם (תואם OpenAI, Gemini או Anthropic).",
          "Nota: Enjin Antigravity Terbina Dalam memanggil model ringan melalui GetModelResponse RPC tempatan dan menggunakan sedikit kuota Antigravity anda. Untuk menjimatkan kuota, pilih API tersuai (serasi OpenAI, Gemini atau Anthropic)."
        );
      }
    }

    const followBox = document.getElementById("ai-engine-follow-box");
    const followNote = document.getElementById("ai-engine-follow-note");
    const saveInheritBtn = document.getElementById("btn-ai-engine-save-inherit");
    const goAssistBtn = document.getElementById("btn-ai-engine-go-assist");
    const savedTrMode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase();
    const savedIsInherit = !savedTrMode || savedTrMode === "inherit";
    const showFollowBox = isTr && draft.mode === "inherit";
    if (followBox) {
      followBox.classList.toggle("hidden", !showFollowBox);
    }
    if (showFollowBox) {
      if (followNote) {
        followNote.textContent = aiAssistState.available
          ? p4AI(
            `当前翻译跟随「智能辅助」主引擎（${getEngineSummaryLabelWeb()}）运行，无需重复填写 API Key。`,
            `目前翻譯跟隨「智慧輔助」主引擎（${getEngineSummaryLabelWeb()}）運作，無需重複填寫 API Key。`,
            `Translation follows the primary AI Assist engine (${getEngineSummaryLabelWeb()}) — no duplicate API key needed.`,
            `翻訳は「AI アシスト」のメインエンジン（${getEngineSummaryLabelWeb()}）に追従して動作します。`,
            `Çeviri ana AI Yardım motorunu (${getEngineSummaryLabelWeb()}) izliyor; API anahtarını tekrar girmeniz gerekmez.`,
            `Dịch thuật theo động cơ chính Trợ lý AI (${getEngineSummaryLabelWeb()}), không cần nhập lại API Key.`,
            `번역이 AI 어시스트 기본 엔진(${getEngineSummaryLabelWeb()})을 따르므로 API 키를 중복 입력할 필요가 없습니다.`,
            `A tradução segue o motor principal do Assistente de IA (${getEngineSummaryLabelWeb()}), sem repetir a chave de API.`,
            `Перевод использует основной движок ИИ-ассистента (${getEngineSummaryLabelWeb()}) — повторно вводить API-ключ не нужно.`,
            `La traducción sigue el motor principal del Asistente IA (${getEngineSummaryLabelWeb()}) sin duplicar la clave API.`,
            `Übersetzung nutzt die Haupt-KI-Engine (${getEngineSummaryLabelWeb()}) — kein doppelter API-Key nötig.`,
            `La traduction suit le moteur principal de l'Assistant IA (${getEngineSummaryLabelWeb()}) sans ressaisir la clé API.`,
            `Terjemahan mengikuti mesin utama Asisten AI (${getEngineSummaryLabelWeb()}) tanpa perlu mengisi ulang API Key.`,
            `การแปลใช้ตามเอนจินหลักผู้ช่วย AI (${getEngineSummaryLabelWeb()}) ไม่ต้องกรอก API Key ซ้ำ`,
            `La traduzione segue il motore principale AI (${getEngineSummaryLabelWeb()}) senza reinserire la chiave API.`,
            `Tłumaczenie korzysta z głównego silnika Asystenta AI (${getEngineSummaryLabelWeb()}) bez powtarzania klucza API.`,
            `تتبع الترجمة المحرك الرئيسي لمساعد AI (${getEngineSummaryLabelWeb()}) دون الحاجة لإعادة إدخال API Key.`,
            `Переклад використовує основний рушій ШІ-помічника (${getEngineSummaryLabelWeb()}) без повторного введення API Key.`,
            `התרגום עוקב אחר המנוע הראשי של עוזר AI (${getEngineSummaryLabelWeb()}) ללא הזנה כפולה של מפתח API.`,
            `Terjemahan mengikuti enjin utama Pembantu AI (${getEngineSummaryLabelWeb()}) tanpa perlu mengisi semula API Key.`
          )
          : p4AI(
            "当前翻译跟随「智能辅助」主引擎，但主引擎尚未配置。您可以直接前往配置主引擎，或在上方选择独立翻译服务商。",
            "目前翻譯跟隨「智慧輔助」主引擎，但主引擎尚未設定。您可以直接前往設定主引擎，或在上方選擇獨立翻譯服務商。",
            "Translation is set to follow the primary AI Assist engine, which is not configured yet. Configure it below or pick an independent provider above.",
            "メインの AI アシストエンジンに追従設定ですが未構成です。下からメインエンジンを設定するか、上で専用プロバイダーを選択してください。",
            "Çeviri henüz yapılandırılmamış ana AI Yardım motorunu izliyor. Aşağıdan ana motoru yapılandırın veya yukarıdan ayrı sağlayıcı seçin.",
            "Dịch đang theo động cơ chính Trợ lý AI nhưng chưa cấu hình. Hãy cấu hình bên dưới hoặc chọn nhà cung cấp riêng ở trên.",
            "번역이 기본 AI 어시스트 엔진을 따르지만 아직 설정되지 않았습니다. 아래에서 기본 엔진을 설정하거나 위에서 독립 제공업체를 선택하십시오.",
            "A tradução segue o motor principal de IA, que ainda não foi configurado. Configure-o abaixo ou escolha um provedor acima.",
            "Перевод следует за основным движком ИИ-ассистента, но он ещё не настроен. Настройте его ниже или выберите отдельного провайдера выше.",
            "La traducción sigue al motor principal de IA, aún sin configurar. Configúralo abajo o elige un proveedor independiente arriba.",
            "Die Übersetzung folgt der noch nicht eingerichteten Haupt-KI-Engine. Richte sie unten ein oder wähle oben einen eigenen Anbieter.",
            "La traduction suit le moteur principal d'IA, non encore configuré. Configurez-le ci-dessous ou choisissez un fournisseur dédié ci-dessus.",
            "Terjemahan mengikuti mesin utama Asisten AI yang belum dikonfigurasi. Atur di bawah atau pilih penyedia mandiri di atas.",
            "การแปลตั้งค่าให้ใช้ตามเอนจินหลักผู้ช่วย AI ซึ่งยังไม่ได้ตั้งค่า ตั้งค่าด้านล่างหรือเลือกผู้ให้บริการอิสระด้านบน",
            "La traduzione segue il motore principale AI non ancora configurato. Configuralo sotto o scegli un provider dedicato sopra.",
            "Tłumaczenie podąża za nieskonfigurowanym głównym silnikiem AI. Skonfiguruj go poniżej lub wybierz osobnego dostawcę powyżej.",
            "تتبع الترجمة المحرك الرئيسي لمساعد AI غير المهيأ بعد. هيّئه أدناه أو اختر مزوّدًا مستقلاً أعلاه.",
            "Переклад слідує за ненастроєним основним рушієм ШІ-помічника. Налаштуйте його нижче або виберіть окремого провайдера вище.",
            "התרגום עוקב אחר המנוע הראשי של עוזר AI שטרם הוגדר. הגדירו אותו למטה או בחרו ספק נפרד למעלה.",
            "Terjemahan mengikut enjin utama Pembantu AI yang belum dikonfigurasi. Konfigurasi di bawah atau pilih pembekal berasingan di atas."
          );
      }
      if (saveInheritBtn) {
        saveInheritBtn.classList.toggle("hidden", savedIsInherit);
        saveInheritBtn.disabled = draft.busy;
        saveInheritBtn.textContent = p4AI(
          "保存为跟随智能辅助引擎",
          "儲存為跟隨智慧輔助引擎",
          "Save & Follow AI Assist Engine",
          "AI アシストエンジン追従で保存",
          "AI Yardım Motorunu İzle Olarak Kaydet",
          "Lưu theo động cơ Trợ lý AI",
          "AI 어시스트 엔진 따르기로 저장",
          "Salvar e Seguir Assistente de IA",
          "Сохранить следование за ИИ-ассистентом",
          "Guardar y seguir al Asistente IA",
          "Als KI-Assistent-Folgemodus speichern",
          "Enregistrer le suivi de l'Assistant IA",
          "Simpan & Ikuti Mesin Asisten AI",
          "บันทึกให้ใช้ตามเอนจินผู้ช่วย AI",
          "Salva e segui Assistente AI",
          "Zapisz i użyj silnika Asystenta AI",
          "حفظ كمتابعة لمحرك مساعد AI",
          "Зберегти як «Як у ШІ-помічника»",
          "שמירה כמעקב אחר מנוע עוזר AI",
          "Simpan & Ikut Enjin Pembantu AI"
        );
      }
      if (goAssistBtn) {
        goAssistBtn.classList.toggle("hidden", Boolean(aiAssistState.available));
        goAssistBtn.disabled = draft.busy;
        goAssistBtn.textContent = p4AI(
          "前往配置智能辅助主引擎 →",
          "前往設定智慧輔助主引擎 →",
          "Configure Primary AI Assist Engine →",
          "メイン AI エンジンを設定 →",
          "Ana AI Motorunu Yapılandır →",
          "Cấu hình động cơ chính Trợ lý AI →",
          "AI 어시스트 기본 엔진 설정 →",
          "Configurar Motor Principal de IA →",
          "Настроить основной движок ИИ →",
          "Configurar motor principal de IA →",
          "Haupt-KI-Engine einrichten →",
          "Configurer le moteur principal IA →",
          "Atur Mesin Utama Asisten AI →",
          "ไปตั้งค่าเอนจินหลักผู้ช่วย AI →",
          "Configura motore principale AI →",
          "Skonfiguruj główny silnik AI →",
          "تهيئة المحرك الرئيسي لمساعد AI ←",
          "Налаштувати основний рушій ШІ →",
          "הגדרת המנוע הראשי של עוזר AI ←",
          "Konfigurasi Enjin Utama Pembantu AI →"
        );
      }
    }

    const switchWrap = document.getElementById("ai-engine-switch-builtin-wrap");
    const switchBtn = document.getElementById("btn-ai-engine-switch-builtin");
    const savedIsBuiltin = isTr
      ? savedTrMode === "builtin"
      : String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() === "builtin";
    if (switchWrap) {
      switchWrap.classList.toggle("hidden", !(spec?.id === "builtin" && !savedIsBuiltin));
    }
    if (switchBtn) {
      switchBtn.disabled = unavailable || draft.busy;
      switchBtn.textContent = p4AI("切换为 Antigravity 内置通道", "切換為 Antigravity 內建通道", "Use Antigravity Built-in", "Antigravity 内蔵を使用する", "Antigravity Yerleşik Kullan", "Dùng kênh tích hợp Antigravity", "Antigravity 내장 사용", "Usar integrado ao Antigravity", "Использовать встроенный Antigravity", "Usar integrado en Antigravity", "Antigravity integriert nutzen", "Utiliser Antigravity intégré", "Gunakan bawaan Antigravity", "ใช้ Antigravity ในตัว", "Usa Antigravity integrato", "Użyj wbudowanego Antigravity", "استخدام Antigravity المدمج", "Використовувати вбудований Antigravity", "שימוש ב-Antigravity מובנה", "Guna Antigravity Terbina Dalam");
    }

    const draftNoteEl = document.getElementById("settings-ai-engine-draft-note");
    if (draftNoteEl) {
      draftNoteEl.classList.toggle("hidden", unavailable || (showFollowBox && savedIsInherit));
      draftNoteEl.textContent = p4AI(
        "切换服务商仅编辑草稿，不会自动覆盖网关配置；确认后点击下方按钮保存生效。",
        "切換服務商僅編輯草稿，不會自動覆寫閘道設定；確認後點擊下方按鈕儲存生效。",
        "Switching providers only edits your local draft and never auto-saves. Click Save below to apply.",
        "プロバイダーの切り替えは下書きのみを変更し、自動保存しません。下のボタンで保存してください。",
        "Sağlayıcı değiştirmek yalnızca yerel taslağı düzenler, otomatik kaydetmez. Uygulamak için aşağıdan Kaydet'e tıklayın.",
        "Chuyển nhà cung cấp chỉ chỉnh sửa bản nháp cục bộ, không tự động lưu. Nhấn Lưu bên dưới để áp dụng.",
        "제공업체를 변경해도 로컬 초안만 수정되며 자동 저장되지 않습니다. 적용하려면 아래 저장 버튼을 클릭하십시오.",
        "Trocar o provedor edita apenas o rascunho local e não salva automaticamente. Clique em Salvar abaixo para aplicar.",
        "Смена провайдера изменяет только локальный черновик. Нажмите «Сохранить» ниже, чтобы применить.",
        "Cambiar de proveedor solo edita tu borrador local y no guarda automáticamente. Toca Guardar abajo para aplicar.",
        "Ein Anbieterwechsel ändert nur deinen lokalen Entwurf. Tippe unten auf Speichern, um ihn anzuwenden.",
        "Changer de fournisseur ne modifie que votre brouillon local. Touchez Enregistrer ci-dessous pour appliquer.",
        "Mengganti penyedia hanya mengubah draf lokal dan tidak otomatis tersimpan. Ketuk Simpan di bawah untuk menerapkan.",
        "การเปลี่ยนผู้ให้บริการจะแก้ไขเฉพาะฉบับร่างในเครื่องเท่านั้น แตะบันทึกด้านล่างเพื่อนำมาใช้งาน",
        "Cambiare provider modifica solo la bozza locale e non salva automaticamente. Tocca Salva sotto per applicare.",
        "Zmiana dostawcy edytuje tylko lokalny szkic i nie zapisuje automatycznie. Dotknij Zapisz poniżej, aby zastosować.",
        "تبديل المزوّد يعدّل المسودة المحلية فقط ولا يحفظ تلقائيًا. اضغط حفظ أدناه للتطبيق.",
        "Зміна провайдера редагує лише локальну чернетку й не зберігає автоматично. Натисніть «Зберегти» нижче, щоб застосувати.",
        "החלפת ספק עורכת רק את הטיוטה המקומית ואינה נשמרת אוטומטית. הקישו שמירה למטה להחלה.",
        "Menukar pembekal hanya menyunting draf tempatan dan tidak menyimpan secara automatik. Ketik Simpan di bawah untuk menggunakan."
      );
    }

    const customWrap = document.getElementById("ai-engine-custom-fields");
    if (customWrap) customWrap.classList.toggle("hidden", !spec || draft.mode === "builtin");
    const hideForm = !spec?.usesModel && !spec?.usesBaseUrl && !spec?.acceptsApiKey;
    const isKeyPair = isKeyPairSpecWeb(spec);
    document.getElementById("ai-engine-form-title")?.classList.toggle("hidden", hideForm);
    document.getElementById("ai-engine-form")?.classList.toggle("hidden", hideForm);
    document.getElementById("ai-engine-appid-field")?.classList.toggle("hidden", !(spec?.acceptsApiKey && isKeyPair));
    document.getElementById("ai-engine-key-field")?.classList.toggle("hidden", !spec?.acceptsApiKey);
    document.getElementById("ai-engine-url-field")?.classList.toggle("hidden", !spec?.usesBaseUrl);
    document.getElementById("ai-engine-model-field")?.classList.toggle("hidden", !spec?.usesModel);
    const isOpenAIMT = Boolean(isTr && spec?.id === "openai_mt");
    const protoField = document.getElementById("ai-engine-protocol-field");
    if (protoField) {
      protoField.classList.toggle("hidden", !isOpenAIMT);
      if (isOpenAIMT) {
        const protoLabel = document.getElementById("ai-engine-protocol-label");
        if (protoLabel) {
          protoLabel.textContent = p4AI("翻译协议", "翻譯協定", "Translation Protocol", "翻訳プロトコル", "Çeviri Protokolü", "Giao thức dịch", "번역 프로토콜", "Protocolo de Tradução", "Протокол перевода", "Protocolo de traducción", "Übersetzungsprotokoll", "Protocole de traduction", "Protokol Terjemahan", "โปรโตคอลการแปล", "Protocollo di traduzione", "Protokół tłumaczenia", "بروتوكول الترجمة", "Протокол перекладу", "פרוטוקול תרגום", "Protokol Terjemahan");
        }
        const protoSel = document.getElementById("settings-ai-protocol-select");
        if (protoSel) {
          const protoOptions = [
            { value: "", label: p4AI("自动（按模型智能匹配）", "自動（依模型智慧匹配）", "Auto (match by model)", "自動（モデルに応じて判定）", "Otomatik (modele göre)", "Tự động (theo mô hình)", "자동 (모델별 자동 선택)", "Automático (por modelo)", "Авто (по модели)", "Automático (según modelo)", "Automatisch (je nach Modell)", "Automatique (selon le modèle)", "Otomatis (sesuai model)", "อัตโนมัติ (ตามโมเดล)", "Automatico (per modello)", "Automatycznie (wg modelu)", "تلقائي (حسب النموذج)", "Авто (за моделлю)", "אוטומטי (לפי מודל)", "Automatik (ikut model)") },
            { value: "minimal_prompt", label: p4AI("极简指令（支持多语种）", "極簡指令（支援多語種）", "Minimal Prompt (multilingual)", "最小限プロンプト（多言語対応）", "Minimal İstem (çok dilli)", "Lệnh tối giản (đa ngôn ngữ)", "최소 프롬프트 (다국어 지원)", "Prompt Mínimo (multilíngue)", "Минимальный промпт (мультиязычный)", "Prompt mínimo (multilingüe)", "Minimal-Prompt (mehrsprachig)", "Prompt minimal (multilingue)", "Prompt Minimal (multibahasa)", "พรอมต์แบบย่อ (รองรับหลายภาษา)", "Prompt minimo (multilingue)", "Minimalny prompt (wielojęzyczny)", "توجيه مختصر (متعدد اللغات)", "Мінімальний промпт (багатомовний)", "הנחיה מינימלית (רב-לשוני)", "Prom Minimum (pelbagai bahasa)") },
            { value: "direct_mt", label: p4AI("纯裸原文（固定语向代理）", "純裸原文（固定語向代理）", "Direct Bare Text (fixed-direction gateway)", "原文のみ直送り（固定言語ゲートウェイ）", "Doğrudan Ham Metin (sabit yönlü ağ geçidi)", "Văn bản gốc trực tiếp (cổng cố định hướng dịch)", "원문 직접 전송 (고정 언어 게이트웨이)", "Texto Puro Direto (gateway de direção fixa)", "Чистый текст (шлюз с фиксированным направлением)", "Texto puro directo (pasarela de dirección fija)", "Reiner Klartext (Gateway mit fester Sprachrichtung)", "Texte brut direct (passerelle à direction fixe)", "Teks Mentah Langsung (gateway arah tetap)", "ส่งข้อความต้นฉบับตรงๆ (เกตเวย์กำหนดภาษาตายตัว)", "Testo grezzo diretto (gateway a direzione fissa)", "Czysty tekst (bramka stałego kierunku)", "نص خام مباشر (بوابة اتجاه ثابت)", "Чистий текст (шлюз із фіксованим напрямком)", "טקסט גולמי ישיר (שער כיוון קבוע)", "Teks Mentah Terus (get laluan arah tetap)") },
          ];
          const pSig = protoOptions.map((o) => `${o.value}:${o.label}`).join("|");
          if (protoSel.dataset.protoSig !== pSig) {
            protoSel.dataset.protoSig = pSig;
            protoSel.textContent = "";
            for (const o of protoOptions) {
              const opt = document.createElement("option");
              opt.value = o.value;
              opt.textContent = o.label;
              protoSel.appendChild(opt);
            }
          }
          const curProto = draft.protocol === "minimal_prompt" || draft.protocol === "direct_mt" ? draft.protocol : "";
          if (protoSel.value !== curProto) protoSel.value = curProto;
          protoSel.disabled = draft.busy;
        }
        const protoHint = document.getElementById("ai-engine-protocol-hint");
        if (protoHint) {
          protoHint.textContent = p4AI(
            "「自动」对 hy-mt2-* 中英互译使用纯裸原文，其他模型与语种使用极简指令；均在本地保护代码块与占位符。",
            "「自動」對 hy-mt2-* 中英互譯使用純裸原文，其他模型與語種使用極簡指令；均會先在本機保護程式碼區塊與佔位符。",
            "Auto uses bare text for hy-mt2-* zh/en pairs and a single-line prompt for other models/languages; code and placeholders are always protected locally.",
            "「自動」は hy-mt2-* の中英翻訳に原文直送り、その他のモデル・言語に最小限プロンプトを使用します（コード・プレースホルダーは常にローカル保護）。",
            "Otomatik, hy-mt2-* zh/en çiftlerinde ham metin, diğer model ve dillerde tek satırlık istem kullanır; kodlar ve yer tutucular daima yerelde korunur.",
            "Tự động dùng văn bản gốc cho hy-mt2-* Anh/Trung và lệnh ngắn cho các mô hình/ngôn ngữ khác; mã và trình giữ chỗ luôn được bảo vệ cục bộ.",
            "자동은 hy-mt2-* 중·영 번역에 원문 전송을, 다른 모델·언어에는 최소 프롬프트를 사용하며 코드와 자리표시자는 항상 로컬에서 보호됩니다.",
            "Automático usa texto puro para hy-mt2-* zh/en e prompt mínimo nos demais modelos e idiomas; código e marcadores são sempre protegidos localmente.",
            "«Авто» отправляет чистый текст для hy-mt2-* (zh/en) и короткий промпт для остальных моделей и языков; код и плейсхолдеры всегда защищены локально.",
            "Automático usa texto puro para hy-mt2-* zh/en y prompt mínimo para otros modelos e idiomas; el código y los marcadores siempre se protegen localmente.",
            "Automatisch nutzt Klartext für hy-mt2-* (zh/en) und einen Minimal-Prompt für andere Modelle/Sprachen; Code und Platzhalter werden stets lokal geschützt.",
            "Automatique utilise le texte brut pour hy-mt2-* (zh/en) et un prompt minimal pour les autres modèles et langues ; code et espaces réservés sont toujours protégés localement.",
            "Otomatis memakai teks mentah untuk hy-mt2-* zh/en dan prompt minimal untuk model/bahasa lain; kode dan placeholder selalu dilindungi secara lokal.",
            "อัตโนมัติจะส่งข้อความตรงสำหรับ hy-mt2-* จีน/อังกฤษ และใช้พรอมต์สั้นสำหรับโมเดล/ภาษาอื่น โดยปกป้องโค้ดและตัวแทนข้อความในเครื่องเสมอ",
            "Automatico usa testo grezzo per hy-mt2-* zh/en e prompt minimo per altri modelli e lingue; codice e segnaposto sono sempre protetti localmente.",
            "Tryb auto wysyła czysty tekst dla hy-mt2-* (zh/en) i minimalny prompt dla innych modeli i języków; kod i znaczniki są zawsze chronione lokalnie.",
            "الوضع التلقائي يرسل نصًا خامًا لـ hy-mt2-* (الصينية/الإنجليزية) وتوجيهًا مختصرًا للبقية، مع حماية الشيفرة والعناصر النائبة محليًا دائمًا.",
            "«Авто» надсилає чистий текст для hy-mt2-* (zh/en) і короткий промпт для решти моделей та мов; код і заповнювачі завжди захищені локально.",
            "מצב אוטומטי שולח טקסט גולמי ל-hy-mt2-* (סינית/אנגלית) והנחיה מינימלית לשאר המודלים והשפות; קוד וממלאי מקום תמיד מוגנים מקומית.",
            "Automatik menggunakan teks mentah untuk hy-mt2-* zh/en dan prom minimum untuk model/bahasa lain; kod dan pemegang tempat sentiasa dilindungi setempat."
          );
        }
      }
    }
    const appIdLabel = document.getElementById("ai-engine-appid-label");
    const keyLabel = document.getElementById("ai-engine-key-label");
    const urlLabel = document.getElementById("ai-engine-url-label");
    const modelLabel = document.getElementById("ai-engine-model-label");
    if (appIdLabel) {
      appIdLabel.textContent = `${p4AI("应用 ID (AppKey)", "應用 ID (AppKey)", "App ID (AppKey)", "アプリ ID (AppKey)", "Uygulama Kimliği (AppKey)", "ID ứng dụng (AppKey)", "앱 ID (AppKey)", "ID do App (AppKey)", "ID приложения (AppKey)", "ID de aplicación (AppKey)", "App-ID (AppKey)", "ID d'application (AppKey)", "ID Aplikasi (AppKey)", "App ID (AppKey)", "ID app (AppKey)", "ID aplikacji (AppKey)", "معرّف التطبيق (AppKey)", "ID застосунку (AppKey)", "מזהה אפליקציה (AppKey)", "ID Aplikasi (AppKey)")} · ${t("必填")}`;
    }
    if (keyLabel) {
      keyLabel.textContent = isKeyPair
        ? `${p4AI("应用密钥 (AppSecret)", "應用密鑰 (AppSecret)", "App Secret (AppSecret)", "アプリシークレット (AppSecret)", "Uygulama Gizli Anahtarı (AppSecret)", "Khóa bí mật (AppSecret)", "앱 시크릿 (AppSecret)", "Segredo do App (AppSecret)", "Секретный ключ (AppSecret)", "Clave secreta (AppSecret)", "App-Secret (AppSecret)", "Clé secrète (AppSecret)", "Kunci Rahasia (AppSecret)", "App Secret (AppSecret)", "Segreto app (AppSecret)", "Klucz tajny (AppSecret)", "المفتاح السري (AppSecret)", "Секретний ключ (AppSecret)", "מפתח סודי (AppSecret)", "Rahsia Aplikasi (AppSecret)")} · ${t("必填")}`
        : (spec?.translationOnly ? `API Key · ${spec.requiresApiKey ? t("必填") : t("选填")}` : "API Key");
    }
    if (urlLabel) urlLabel.textContent = spec?.translationOnly && spec?.usesBaseUrl && !spec?.defaultBaseUrl ? `Base URL · ${t("必填")}` : "Base URL";
    if (modelLabel) modelLabel.textContent = isOpenAIMT ? `Model ID · ${t("必填")}` : t("轻量模型 ID");

    // Endpoint presets
    const presetsWrap = document.getElementById("ai-engine-presets-wrap");
    const presetsList = document.getElementById("ai-engine-presets-list");
    const presets = spec?.usesBaseUrl && Array.isArray(spec.endpointPresets) ? spec.endpointPresets : [];
    if (presetsWrap) presetsWrap.classList.toggle("hidden", presets.length === 0);
    if (presetsList) {
      presetsList.textContent = "";
      for (const preset of presets) {
        const btn = document.createElement("button");
        btn.type = "button";
        const isActive = String(draft.baseUrl || "").trim().toLowerCase() === String(preset.baseUrl || "").trim().toLowerCase();
        btn.className = "ai-engine-pill" + (isActive ? " is-active" : "");
        btn.textContent = preset.label || preset.id;
        btn.addEventListener("click", () => {
          editEngineDraftWeb();
          const slotSaved = getSavedSlotProfileWeb(draft.mode, preset.baseUrl || "", draft.target);
          draft.baseUrl = (slotSaved && slotSaved.baseUrl) ? slotSaved.baseUrl : (preset.baseUrl || "");
          const restoredModel = (slotSaved && slotSaved.model) ? slotSaved.model : (preset.defaultModel || "");
          if (restoredModel) draft.model = restoredModel;
          if (draft.mode === "openai_mt" && slotSaved && typeof slotSaved.protocol === "string") {
            draft.protocol = slotSaved.protocol;
          }
          draft.appId = "";
          draft.apiKey = "";
          invalidateRemoteModelsWeb();
          const appIdInput = document.getElementById("settings-ai-app-id");
          const urlInput = document.getElementById("settings-ai-base-url");
          const modelInput = document.getElementById("settings-ai-model-input");
          const keyInput = document.getElementById("settings-ai-api-key");
          if (appIdInput) appIdInput.value = "";
          if (urlInput) urlInput.value = draft.baseUrl;
          if (modelInput) modelInput.value = draft.model;
          if (keyInput) keyInput.value = "";
          renderAIAssistEngineSubpage();
        });
        presetsList.appendChild(btn);
      }
    }

    // API Key badge, clear button, placeholder, visibility toggle
    const keyBadge = document.getElementById("ai-engine-key-badge");
    const keyClearBtn = document.getElementById("btn-ai-engine-key-clear");
    if (keyBadge) {
      if (slotMasked) {
        keyBadge.textContent = p4AI(`已保存 ${slotMasked}`, `已儲存 ${slotMasked}`, `Saved ${slotMasked}`, `保存済み ${slotMasked}`, `Kayıtlı ${slotMasked}`, `Đã lưu ${slotMasked}`, `저장됨 ${slotMasked}`, `Salvo ${slotMasked}`, `Сохранено ${slotMasked}`, `Guardado ${slotMasked}`, `Gespeichert ${slotMasked}`, `Enregistré ${slotMasked}`, `Tersimpan ${slotMasked}`, `บันทึกแล้ว ${slotMasked}`, `Salvata ${slotMasked}`, `Zapisano ${slotMasked}`, `محفوظ ${slotMasked}`, `Збережено ${slotMasked}`, `נשמר ${slotMasked}`, `Disimpan ${slotMasked}`);
        keyBadge.classList.add("is-saved");
      } else {
        keyBadge.textContent = spec?.requiresApiKey === false
          ? p4AI("可选", "選填", "Optional", "任意", "İsteğe bağlı", "Tùy chọn", "선택 사항", "Opcional", "Необязательно", "Opcional", "Optional", "Facultatif", "Opsional", "ไม่บังคับ", "Opzionale", "Opcjonalne", "اختياري", "Необов’язково", "אופציונלי", "Pilihan")
          : p4AI("本域未保存", "此網域未儲存", "Not saved for host", "このホストは未保存", "Bu host için kayıtlı değil", "Chưa lưu cho máy chủ này", "이 호스트에 미저장", "Não salvo para este host", "Не сохранено для хоста", "No guardado para este host", "Für Host nicht gespeichert", "Non enregistré pour cet hôte", "Belum disimpan untuk host ini", "ยังไม่บันทึกสำหรับโฮสต์นี้", "Non salvata per host", "Niezapisano dla hosta", "غير محفوظ لهذا المضيف", "Не збережено для хоста", "לא נשמר למארח זה", "Belum disimpan untuk hos ini");
        keyBadge.classList.remove("is-saved");
      }
    }
    if (keyClearBtn) {
      keyClearBtn.classList.toggle("hidden", !slotMasked);
      keyClearBtn.disabled = draft.busy;
      keyClearBtn.textContent = p4AI("清除", "清除", "Clear", "消去", "Temizle", "Xóa", "지우기", "Limpar", "Очистить", "Borrar", "Löschen", "Effacer", "Hapus", "ล้าง", "Cancella", "Wyczyść", "مسح", "Очистити", "ניקוי", "Kosongkan");
    }

    const appIdInput = document.getElementById("settings-ai-app-id");
    if (appIdInput) {
      if (document.activeElement !== appIdInput && appIdInput.value !== (draft.appId || "")) {
        appIdInput.value = draft.appId || "";
      }
      appIdInput.placeholder = slotMasked
        ? p4AI("已保存在本机网关，留空仅在同域名复用", "已儲存在本機閘道，留空僅於同網域沿用", "Saved locally; leave blank for same host", "保存済み（同一ホストは空欄で再利用）", "Yerelde kayıtlı; aynı host için boş bırakın", "Đã lưu cục bộ; để trống để dùng lại cùng máy chủ", "로컬에 저장됨; 같은 호스트는 비워 두면 재사용됩니다", "Salvo localmente; deixe em branco para o mesmo host", "Сохранено локально; оставьте пустым для этого хоста", "Guardado localmente; déjalo vacío para el mismo host", "Lokal gespeichert; für denselben Host leer lassen", "Enregistré localement ; laisser vide pour le même hôte", "Tersimpan lokal; biarkan kosong untuk host yang sama", "บันทึกในเครื่องแล้ว เว้นว่างเพื่อใช้ซ้ำบนโฮสต์เดิม", "Salvata in locale; lascia vuoto per lo stesso host", "Zapisano lokalnie; zostaw puste dla tego hosta", "محفوظ محليًا؛ اتركه فارغًا لنفس المضيف", "Збережено локально; залиште порожнім для цього хоста", "נשמר מקומית; השאירו ריק לאותו מארח", "Disimpan setempat; biarkan kosong untuk hos yang sama")
        : p4AI("例如 0a1b2c3d4e5f6789", "例如 0a1b2c3d4e5f6789", "e.g. 0a1b2c3d4e5f6789", "例: 0a1b2c3d4e5f6789", "örn. 0a1b2c3d4e5f6789", "VD: 0a1b2c3d4e5f6789", "예: 0a1b2c3d4e5f6789", "ex.: 0a1b2c3d4e5f6789", "напр., 0a1b2c3d4e5f6789", "p. ej., 0a1b2c3d4e5f6789", "z. B. 0a1b2c3d4e5f6789", "ex. 0a1b2c3d4e5f6789", "mis. 0a1b2c3d4e5f6789", "เช่น 0a1b2c3d4e5f6789", "es. 0a1b2c3d4e5f6789", "np. 0a1b2c3d4e5f6789", "مثال: 0a1b2c3d4e5f6789", "напр., 0a1b2c3d4e5f6789", "למשל 0a1b2c3d4e5f6789", "cth. 0a1b2c3d4e5f6789");
    }

    const keyInput = document.getElementById("settings-ai-api-key");
    if (keyInput) {
      keyInput.type = draft.showKey ? "text" : "password";
      if (document.activeElement !== keyInput && keyInput.value !== draft.apiKey) {
        keyInput.value = draft.apiKey;
      }
      keyInput.placeholder = slotMasked
        ? p4AI("已保存在本机网关，留空仅在同域名复用", "已儲存在本機閘道，留空僅於同網域沿用", "Saved locally; leave blank for same host", "保存済み（同一ホストは空欄で再利用）", "Yerelde kayıtlı; aynı host için boş bırakın", "Đã lưu cục bộ; để trống để dùng lại cùng máy chủ", "로컬에 저장됨; 같은 호스트는 비워 두면 재사용됩니다", "Salvo localmente; deixe em branco para o mesmo host", "Сохранено локально; оставьте пустым для этого хоста", "Guardado localmente; déjalo vacío para el mismo host", "Lokal gespeichert; für denselben Host leer lassen", "Enregistré localement ; laisser vide pour le même hôte", "Tersimpan lokal; biarkan kosong untuk host yang sama", "บันทึกในเครื่องแล้ว เว้นว่างเพื่อใช้ซ้ำบนโฮสต์เดิม", "Salvata in locale; lascia vuoto per lo stesso host", "Zapisano lokalnie; zostaw puste dla tego hosta", "محفوظ محليًا؛ اتركه فارغًا لنفس المضيف", "Збережено локально; залиште порожнім для цього хоста", "נשמר מקומית; השאירו ריק לאותו מארח", "Disimpan setempat; biarkan kosong untuk hos yang sama")
        : (spec?.requiresApiKey === false
          ? p4AI("可选（本地服务通常无需 Key）", "選填（本機服務通常無需 Key）", "Optional for local endpoints", "任意（ローカルサービスでは通常不要）", "Yerel uç noktalar için isteğe bağlı", "Tùy chọn cho dịch vụ cục bộ", "로컬 서비스는 보통 키가 필요하지 않습니다", "Opcional para endpoints locais", "Необязательно для локальных сервисов", "Opcional para endpoints locales", "Optional für lokale Endpunkte", "Facultatif pour les endpoints locaux", "Opsional untuk endpoint lokal", "ไม่บังคับสำหรับบริการในเครื่อง", "Opzionale per endpoint locali", "Opcjonalne dla lokalnych usług", "اختياري لنقاط النهاية المحلية", "Необов’язково для локальних сервісів", "אופציונלי לנקודות קצה מקומיות", "Pilihan untuk titik akhir tempatan")
          : (isKeyPair
            ? p4AI("输入应用密钥 (AppSecret)", "輸入應用密鑰 (AppSecret)", "Enter App Secret (AppSecret)", "アプリシークレットを入力 (AppSecret)", "Uygulama gizli anahtarını girin", "Nhập khóa bí mật (AppSecret)", "앱 시크릿 입력 (AppSecret)", "Digite o segredo do app", "Введите секретный ключ", "Ingresa la clave secreta", "App-Secret eingeben", "Saisir la clé secrète", "Masukkan kunci rahasia", "กรอก App Secret", "Inserisci il segreto app", "Wpisz klucz tajny", "أدخل المفتاح السري", "Введіть секретний ключ", "הזינו מפתח סודי", "Masukkan rahsia aplikasi")
            : (spec?.keyPlaceholder || "sk-...")));
    }
    const keyToggleBtn = document.getElementById("btn-ai-key-toggle");
    if (keyToggleBtn) {
      keyToggleBtn.textContent = draft.showKey
        ? p4AI("隐藏", "隱藏", "Hide", "隠す", "Gizle", "Ẩn", "숨기기", "Ocultar", "Скрыть", "Ocultar", "Ausblenden", "Masquer", "Sembunyikan", "ซ่อน", "Nascondi", "Ukryj", "إخفاء", "Сховати", "הסתרה", "Sembunyikan")
        : p4AI("显示", "顯示", "Show", "表示", "Göster", "Hiện", "표시", "Mostrar", "Показать", "Mostrar", "Anzeigen", "Afficher", "Tampilkan", "แสดง", "Mostra", "Pokaż", "إظهار", "Показати", "הצגה", "Paparkan");
    }

    const urlInput = document.getElementById("settings-ai-base-url");
    if (urlInput) {
      if (document.activeElement !== urlInput && urlInput.value !== draft.baseUrl) {
        urlInput.value = draft.baseUrl;
      }
      urlInput.placeholder = spec?.id === "deepl" ? "Free / Pro" : spec?.defaultBaseUrl || "https://...";
    }

    const modelInput = document.getElementById("settings-ai-model-input");
    if (modelInput) {
      if (document.activeElement !== modelInput && modelInput.value !== draft.model) {
        modelInput.value = draft.model;
      }
      modelInput.placeholder = spec?.defaultModel || "model-id";
    }

    const fetchBtn = document.getElementById("btn-ai-fetch-models");
    if (fetchBtn) {
      fetchBtn.classList.toggle("hidden", !spec?.usesModel || !spec.supportsModelFetch);
      fetchBtn.disabled = !spec?.usesModel || !spec.supportsModelFetch || aiAssistState.isFetchingModels;
      if (aiAssistState.isFetchingModels) {
        fetchBtn.textContent = p4AI("拉取中...", "取得中...", "Fetching...", "取得中...", "Getiriliyor...", "Đang tải...", "불러오는 중...", "Buscando...", "Загрузка...", "Obteniendo...", "Lädt...", "Chargement...", "Memuat...", "กำลังดึงข้อมูล...", "Caricamento...", "Pobieranie...", "جارٍ الجلب...", "Завантаження...", "טוען...", "Memuat...");
      } else if (hasCachedForSlot) {
        fetchBtn.textContent = p4AI(
          `选择模型 (${aiAssistState.remoteModels.length})`,
          `選擇模型 (${aiAssistState.remoteModels.length})`,
          `Pick Model (${aiAssistState.remoteModels.length})`,
          `モデル選択 (${aiAssistState.remoteModels.length})`,
          `Model Seç (${aiAssistState.remoteModels.length})`,
          `Chọn mô hình (${aiAssistState.remoteModels.length})`,
          `모델 선택 (${aiAssistState.remoteModels.length})`,
          `Escolher modelo (${aiAssistState.remoteModels.length})`,
          `Выбрать модель (${aiAssistState.remoteModels.length})`,
          `Elegir modelo (${aiAssistState.remoteModels.length})`,
          `Modell wählen (${aiAssistState.remoteModels.length})`,
          `Choisir un modèle (${aiAssistState.remoteModels.length})`,
          `Pilih model (${aiAssistState.remoteModels.length})`,
          `เลือกโมเดล (${aiAssistState.remoteModels.length})`,
          `Scegli modello (${aiAssistState.remoteModels.length})`,
          `Wybierz model (${aiAssistState.remoteModels.length})`,
          `اختر نموذجًا (${aiAssistState.remoteModels.length})`,
          `Вибрати модель (${aiAssistState.remoteModels.length})`,
          `בחירת מודל (${aiAssistState.remoteModels.length})`,
          `Pilih model (${aiAssistState.remoteModels.length})`
        );
      } else {
        fetchBtn.textContent = p4AI("拉取可用模型", "取得可用模型", "Fetch Models", "モデル一覧を取得", "Modelleri Getir", "Tải danh sách mô hình", "모델 목록 불러오기", "Buscar modelos", "Загрузить модели", "Obtener modelos", "Modelle laden", "Charger les modèles", "Ambil model", "ดึงรายการโมเดล", "Carica modelli", "Pobierz modele", "جلب النماذج", "Завантажити моделі", "טעינת מודלים", "Dapatkan Model");
      }
    }

    const fetchErrEl = document.getElementById("ai-engine-fetch-error");
    if (fetchErrEl) {
      fetchErrEl.textContent = aiAssistState.remoteModelsError || "";
      fetchErrEl.classList.toggle("hidden", !aiAssistState.remoteModelsError);
    }

    const recList = document.getElementById("ai-engine-rec-models");
    if (recList) {
      recList.textContent = "";
      const recs = spec?.usesModel && Array.isArray(spec.recommendedModels) ? spec.recommendedModels : [];
      for (const rec of recs) {
        const btn = document.createElement("button");
        btn.type = "button";
        const isActive = String(draft.model || "").trim() === rec;
        btn.className = "ai-engine-pill mono" + (isActive ? " is-active" : "");
        btn.textContent = rec;
        btn.addEventListener("click", () => {
          editEngineDraftWeb();
          draft.model = rec;
          if (modelInput) modelInput.value = rec;
          renderAIAssistEngineSubpage();
        });
        recList.appendChild(btn);
      }
    }

    const saveBtn = document.getElementById("btn-ai-engine-save");
    const saveTestBtn = document.getElementById("btn-ai-engine-save-test");
    if (saveBtn) {
      saveBtn.disabled = !spec || draft.busy;
      saveBtn.textContent = p4AI("仅保存", "僅儲存", "Save", "保存のみ", "Kaydet", "Lưu", "저장", "Salvar", "Сохранить", "Guardar", "Speichern", "Enregistrer", "Simpan", "บันทึก", "Salva", "Zapisz", "حفظ", "Зберегти", "שמירה", "Simpan");
    }
    if (saveTestBtn) {
      saveTestBtn.disabled = !spec || draft.busy;
      saveTestBtn.textContent = draft.busy
        ? p4AI("测试中...", "測試中...", "Testing...", "テスト中...", "Test ediliyor...", "Đang kiểm tra...", "테스트 중...", "Testando...", "Проверка...", "Probando...", "Teste...", "Test en cours...", "Menguji...", "กำลังทดสอบ...", "Verifica...", "Testowanie...", "جارٍ الاختبار...", "Перевірка...", "בודק...", "Menguji...")
        : p4AI("保存并测试", "儲存並測試", "Save & Test", "保存してテスト", "Kaydet ve Test Et", "Lưu & Kiểm tra", "저장 및 테스트", "Salvar e testar", "Сохранить и тест", "Guardar y probar", "Speichern & testen", "Enregistrer et tester", "Simpan & Uji", "บันทึกและทดสอบ", "Salva e testa", "Zapisz i testuj", "حفظ واختبار", "Зберегти й перевірити", "שמירה ובדיקה", "Simpan & Uji");
    }

    const subFooter = document.getElementById("settings-ai-engine-sub-footer");
    if (subFooter) {
      subFooter.classList.toggle("hidden", !spec?.acceptsApiKey);
      subFooter.textContent = p4AI(
        "API Key 仅保存在本机网关配置文件（~/.multigravity/ai_assist_prefs.json，权限 0600），按服务商与域名隔离存储且不回传明文；切换服务商或地址后需重新配置对应凭据。",
        "API Key 僅儲存在本機閘道設定檔（~/.multigravity/ai_assist_prefs.json，權限 0600），依服務商與網域隔離儲存且不回傳明文；切換服務商或端點位址後需重新設定對應憑證。",
        "API keys are stored only in your local gateway file (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolated per provider & host, and never echoed in cleartext.",
        "API キーはローカルゲートウェイの設定ファイル（~/.multigravity/ai_assist_prefs.json、権限 0600）にプロバイダー・ホスト別に分離保存され、平文では返却されません。",
        "API anahtarları yalnızca yerel ağ geçidi dosyasında (~/.multigravity/ai_assist_prefs.json, chmod 0600) sağlayıcı ve host bazında izole saklanır, açık metin olarak geri gönderilmez.",
        "API Key chỉ lưu cục bộ trong tệp Gateway (~/.multigravity/ai_assist_prefs.json, quyền 0600), tách biệt theo nhà cung cấp và tên miền, không bao giờ gửi lại dạng văn bản thuần.",
        "API 키는 로컬 게이트웨이 파일(~/.multigravity/ai_assist_prefs.json, 권한 0600)에 제공업체·호스트별로 분리 저장되며 평문으로 반환되지 않습니다.",
        "As API Keys ficam salvas apenas no gateway local (~/.multigravity/ai_assist_prefs.json, chmod 0600), isoladas por provedor e host, sem retorno em texto puro.",
        "API-ключи хранятся только локально в файле шлюза (~/.multigravity/ai_assist_prefs.json, chmod 0600), изолированно по провайдеру и хосту, и никогда не возвращаются в открытом виде.",
        "Las claves API se guardan solo en el archivo local del gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), aisladas por proveedor y host, y nunca se devuelven en texto plano.",
        "API-Schlüssel werden nur lokal im Gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600) getrennt nach Anbieter und Host gespeichert und nie im Klartext zurückgegeben.",
        "Les clés API sont stockées uniquement dans votre fichier Gateway local (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolées par fournisseur et hôte, et jamais renvoyées en clair.",
        "API Key hanya disimpan di file Gateway lokal (~/.multigravity/ai_assist_prefs.json, chmod 0600), terpisah per penyedia & host, dan tidak pernah dikirim balik dalam teks biasa.",
        "API Key จะถูกเก็บไว้ในไฟล์ Gateway ในเครื่องเท่านั้น (~/.multigravity/ai_assist_prefs.json, chmod 0600) แยกตามผู้ให้บริการและโฮสต์ และไม่ส่งกลับเป็นข้อความธรรมดา",
        "Le API Key sono salvate solo nel file del Gateway locale (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolate per provider e host, mai restituite in chiaro.",
        "Klucze API są przechowywane wyłącznie w lokalnym pliku Gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), oddzielnie dla dostawcy i hosta, i nigdy nie są odsyłane otwartym tekstem.",
        "تُحفظ مفاتيح API في ملف Gateway المحلي فقط (~/.multigravity/ai_assist_prefs.json بصلاحيات 0600)، معزولة لكل مزوّد ومضيف، ولا تُعاد كنص صريح أبدًا.",
        "API-ключі зберігаються лише локально у файлі шлюзу (~/.multigravity/ai_assist_prefs.json, chmod 0600), ізольовано для кожного провайдера й хоста, і ніколи не повертаються у відкритому вигляді.",
        "מפתחות API נשמרים רק בקובץ ה-Gateway המקומי (~/.multigravity/ai_assist_prefs.json, הרשאות 0600), מבודדים לפי ספק ומארח ולעולם אינם מוחזרים בטקסט גלוי.",
        "API Key hanya disimpan dalam fail Gateway tempatan (~/.multigravity/ai_assist_prefs.json, chmod 0600), diasingkan mengikut pembekal & hos, dan tidak pernah dikembalikan dalam teks biasa."
      );
    }

    const banner = document.getElementById("ai-engine-test-banner");
    if (banner) {
      if (draft.feedbackMsg) {
        const suffix = draft.feedbackLatencyMs > 0 ? ` (${draft.feedbackLatencyMs} ms)` : "";
        banner.textContent = `${draft.feedbackOk ? "✓ " : "✕ "}${draft.feedbackMsg}${suffix}`;
        banner.classList.remove("hidden", "is-success", "is-error");
        banner.classList.add(draft.feedbackOk ? "is-success" : "is-error");
      } else {
        banner.classList.add("hidden");
      }
    }
  }

  async function submitEnginePatchWeb(patchObj, isTest = false) {
    const draft = aiAssistState.engineDraft;
    if (draft.busy) return;
    const spec = engineSpecWeb(draft);
    if (!spec && !(draft.target === "translate" && draft.mode === "inherit")) return;
    if (spec?.translationOnly) {
      const isKeyPair = isKeyPairSpecWeb(spec);
      const isClearing = patchObj.translateCustomApiKey === "";
      const rawAppId = String(draft.appId || "").trim();
      const rawSecret = String(draft.apiKey || "").trim();
      const pairPartialOrInvalid = isKeyPair && !isClearing && (
        (rawAppId && !rawSecret) || (!rawAppId && rawSecret) ||
        (rawAppId && /[\s:：]/.test(rawAppId)) || (rawSecret && /\s/.test(rawSecret))
      );
      const missingUrl = spec.usesBaseUrl && !spec.defaultBaseUrl && !patchObj.translateCustomBaseUrl;
      const missingModel = spec.usesModel && !spec.defaultModel && !patchObj.translateCustomModel;
      const missingKey = spec.requiresApiKey && patchObj.translateCustomApiKey === undefined &&
        !getSavedMaskedKeyForSlotWeb(draft.mode, draft.baseUrl, draft.target, false);
      if (pairPartialOrInvalid || missingUrl || missingModel || missingKey) {
        draft.feedbackOk = false;
        const pairMsg = p4AI("需要同时填写应用 ID 和应用密钥", "需要同時填寫應用 ID 與應用密鑰", "Both App ID and App Secret are required", "アプリ ID とシークレットの両方が必要です", "Hem Uygulama Kimliği hem de Gizli Anahtar gereklidir", "Cần điền cả ID ứng dụng và Khóa bí mật", "앱 ID와 앱 시크릿이 모두 필요합니다", "ID do App e Segredo são obrigatórios", "Требуются ID приложения и секретный ключ", "Se requieren ID de aplicación y clave secreta", "App-ID und App-Secret sind erforderlich", "ID d'application et clé secrète requis", "ID Aplikasi dan Kunci Rahasia wajib diisi", "ต้องระบุทั้ง App ID และ App Secret", "ID app e segreto app sono obbligatori", "Wymagane są ID aplikacji i klucz tajny", "يلزم إدخال معرّف التطبيق والمفتاح السري معًا", "Потрібні ID застосунку та секретний ключ", "נדרשים מזהה אפליקציה ומפתח סודי יחד", "ID Aplikasi dan Rahsia Aplikasi diperlukan");
        draft.feedbackMsg = (pairPartialOrInvalid || (isKeyPair && missingKey))
          ? `${localizeAIAssistProviderNameWeb(spec)} · ${pairMsg}`
          : `${localizeAIAssistProviderNameWeb(spec)} · ${missingUrl ? "Base URL" : (missingModel ? "Model ID" : "API Key")} · ${t("必填")}`;
        renderAIAssistEngineSubpage();
        return;
      }
    }
    if (draft.target === "translate" && aiAssistState.engineSchemaVersion < 2 && draft.mode !== "inherit") {
      draft.feedbackOk = false;
      draft.feedbackMsg = p4AI(
        "当前宿主机网关版本较旧，暂不支持独立配置翻译通道；请先升级宿主机网关，或在「智能辅助」中配置主引擎。",
        "目前宿主機閘道版本較舊，暫不支援獨立設定翻譯通道；請先升級宿主機閘道，或在「智慧輔助」中設定主引擎。",
        "Your host gateway is on an older version and does not support an independent translation engine yet. Upgrade the gateway or configure the primary engine in AI Assist.",
        "ホストのゲートウェイが旧バージョンのため独立した翻訳チャネルに未対応です。ゲートウェイを更新するか、AI アシストでメインエンジンを設定してください。",
        "Ana bilgisayar ağ geçidi eski sürümde; ayrı çeviri motoru için ağ geçidini güncelleyin veya AI Yardım ana motorunu yapılandırın.",
        "Gateway máy chủ phiên bản cũ chưa hỗ trợ kênh dịch độc lập. Hãy cập nhật Gateway hoặc cấu hình động cơ chính ở Trợ lý AI.",
        "호스트 게이트웨이 버전이 낮아 독립 번역 채널을 지원하지 않습니다. 게이트웨이를 업데이트하거나 AI 어시스트 기본 엔진을 설정하십시오.",
        "O gateway do host está desatualizado para canal de tradução independente. Atualize o gateway ou configure o motor principal.",
        "Шлюз на хосте устарел и не поддерживает отдельный движок перевода. Обновите шлюз или настройте основной движок.",
        "El gateway del host es antiguo y aún no admite un canal de traducción independiente. Actualízalo o configura el motor principal.",
        "Das Host-Gateway ist zu alt für eine eigene Übersetzungs-Engine. Bitte aktualisiere es oder richte die Haupt-Engine ein.",
        "Votre Gateway hôte est trop ancien pour un moteur de traduction dédié. Mettez-le à jour ou configurez le moteur principal.",
        "Gateway host versi lama belum mendukung saluran terjemahan mandiri. Perbarui Gateway atau atur mesin utama di Asisten AI.",
        "เกตเวย์โฮสต์เป็นเวอร์ชันเก่า ยังไม่รองรับช่องทางแปลอิสระ โปรดอัปเดตเกตเวย์หรือตั้งค่าเอนจินหลักในผู้ช่วย AI",
        "Il Gateway host è obsoleto e non supporta ancora un motore di traduzione dedicato. Aggiornalo o configura il motore principale.",
        "Gateway hosta jest starszy i nie obsługuje osobnego silnika tłumaczenia. Zaktualizuj go lub skonfiguruj główny silnik.",
        "بوابة المضيف قديمة ولا تدعم قناة ترجمة مستقلة بعد. يرجى تحديثها أو تهيئة المحرك الرئيسي في مساعد AI.",
        "Шлюз хоста застарів і ще не підтримує окремий рушій перекладу. Оновіть його або налаштуйте основний рушій.",
        "ה-Gateway המארח בגרסה ישנה ואינו תומך עדיין בערוץ תרגום נפרד. עדכנו אותו או הגדירו את המנוע הראשי בעוזר AI.",
        "Gateway hos versi lama belum menyokong saluran terjemahan berasingan. Sila kemas kini atau konfigurasi enjin utama."
      );
      renderAIAssistEngineSubpage();
      return;
    }
    const draftVersion = draft.draftVersion;
    draft.busy = true;
    draft.feedbackOk = null;
    draft.feedbackMsg = "";
    draft.feedbackLatencyMs = 0;
    renderAIAssistEngineSubpage();

    const res = await window.AIAssist.patch(patchObj, { optimistic: false });
    draft.busy = false;
    if (draftVersion !== draft.draftVersion) {
      if (res.ok && !draft.dirty) {
        if (draft.target === "translate") {
          draft.mode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase() || "inherit";
          draft.baseUrl = aiAssistState.prefs.translateCustomBaseUrl || "";
          draft.model = aiAssistState.prefs.translateCustomModel || "";
          draft.protocol = String(aiAssistState.prefs.translationProtocol || "").trim();
        } else {
          draft.mode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
          draft.baseUrl = aiAssistState.prefs.customBaseUrl || "";
          draft.model = aiAssistState.prefs.customModel || "";
          draft.protocol = "";
        }
      }
      renderAIAssistEngineSubpage();
      return;
    }
    if (res.ok) {
      draft.appId = "";
      draft.apiKey = "";
      draft.dirty = false;
      if (draft.target === "translate") {
        draft.mode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase() || "inherit";
        draft.baseUrl = aiAssistState.prefs.translateCustomBaseUrl || "";
        draft.model = aiAssistState.prefs.translateCustomModel || "";
        draft.protocol = String(aiAssistState.prefs.translationProtocol || "").trim();
      } else {
        draft.mode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
        draft.baseUrl = aiAssistState.prefs.customBaseUrl || "";
        draft.model = aiAssistState.prefs.customModel || "";
        draft.protocol = "";
      }
      const appIdInput = document.getElementById("settings-ai-app-id");
      if (appIdInput) appIdInput.value = "";
      const keyInput = document.getElementById("settings-ai-api-key");
      if (keyInput) keyInput.value = "";
      if (isTest && typeof res.data?.testOk === "boolean") {
        draft.feedbackOk = res.data.testOk;
        draft.feedbackLatencyMs = Number(res.data.testLatencyMs) || 0;
        draft.feedbackMsg = res.data.testMessage || res.data.error || (
          res.data.testOk
            ? p4AI("连接测试成功", "連線測試成功", "Connection verified", "接続テストに成功しました", "Bağlantı doğrulandı", "Kiểm tra kết nối thành công", "연결 테스트에 성공했습니다", "Conexão verificada", "Подключение проверено", "Conexión verificada", "Verbindung erfolgreich", "Connexion vérifiée", "Koneksi terverifikasi", "ทดสอบการเชื่อมต่อสำเร็จ", "Connessione verificata", "Połączenie zweryfikowane", "تم التحقق من الاتصال", "Підключення перевірено", "החיבור אומת", "Sambungan disahkan")
            : p4AI("连接测试失败", "連線測試失敗", "Connection test failed", "接続テストに失敗しました", "Bağlantı testi başarısız", "Kiểm tra kết nối thất bại", "연결 테스트에 실패했습니다", "Falha no teste de conexão", "Ошибка проверки подключения", "Falló la prueba de conexión", "Verbindungstest fehlgeschlagen", "Échec du test de connexion", "Tes koneksi gagal", "ทดสอบการเชื่อมต่อไม่สำเร็จ", "Test di connessione fallito", "Test połączenia nieudany", "فشل اختبار الاتصال", "Помилка перевірки підключення", "בדיקת החיבור נכשלה", "Ujian sambungan gagal")
        );
      } else {
        draft.feedbackOk = true;
        draft.feedbackMsg = p4AI("配置已保存到本机网关", "設定已儲存至本機閘道", "Saved to local gateway", "ローカルゲートウェイに保存しました", "Yerel ağ geçidine kaydedildi", "Đã lưu cấu hình vào Gateway cục bộ", "로컬 게이트웨이에 저장되었습니다", "Salvo no gateway local", "Сохранено в локальном шлюзе", "Guardado en el gateway local", "Im lokalen Gateway gespeichert", "Enregistré sur le Gateway local", "Disimpan ke Gateway lokal", "บันทึกไปยัง Gateway ในเครื่องแล้ว", "Salvato sul Gateway locale", "Zapisano w lokalnym Gateway", "تم الحفظ في Gateway المحلي", "Збережено в локальному шлюзі", "נשמר ב-Gateway המקומי", "Disimpan ke Gateway tempatan");
      }
    } else {
      draft.feedbackOk = false;
      draft.feedbackMsg = res.error || p4AI("保存失败，请检查网关连接", "儲存失敗，請檢查閘道連線", "Save failed. Check gateway connection.", "保存に失敗しました。ゲートウェイ接続を確認してください。", "Kaydetme başarısız. Ağ geçidi bağlantısını kontrol edin.", "Lưu thất bại. Hãy kiểm tra kết nối Gateway.", "저장에 실패했습니다. 게이트웨이 연결을 확인하십시오.", "Falha ao salvar. Verifique a conexão com o gateway.", "Не удалось сохранить. Проверьте подключение к шлюзу.", "Error al guardar. Comprueba la conexión con el gateway.", "Speichern fehlgeschlagen. Gateway-Verbindung prüfen.", "Échec de l'enregistrement. Vérifiez la connexion au Gateway.", "Gagal menyimpan. Periksa koneksi Gateway.", "บันทึกไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อ Gateway", "Salvataggio fallito. Controlla la connessione al Gateway.", "Zapis nie powiódł się. Sprawdź połączenie z Gateway.", "فشل الحفظ. تحقّق من اتصال Gateway.", "Не вдалося зберегти. Перевірте підключення до шлюзу.", "השמירה נכשלה. בדקו את החיבור ל-Gateway.", "Gagal menyimpan. Semak sambungan Gateway.");
    }
    renderAIAssistEngineSubpage();
  }

  function editDictationDraftWeb() {
    const draft = aiAssistState.dictationDraft;
    draft.draftVersion++;
    draft.dirty = true;
    draft.feedbackOk = null;
    draft.feedbackMsg = "";
    draft.feedbackLatencyMs = 0;
  }

  function renderDictationEngineSubpage() {
    const root = document.getElementById("settings-sub-ai-assist-stt");
    if (!root) return;
    const draft = aiAssistState.dictationDraft;
    const isCustom = draft.mode === "openai_stt";
    const savedMode = String(aiAssistState.prefs.dictationEngineMode || "").trim().toLowerCase();
    const savedIsCustom = savedMode === "openai_stt";
    const slotMasked = getSavedDictationMaskedKeyWeb(draft.baseUrl);
    const keyOptional = isKeyOptionalSTTEndpointWeb(draft.baseUrl);

    const selectEl = document.getElementById("settings-ai-stt-mode");
    if (selectEl) {
      const opts = [
        { id: "builtin", label: t("Antigravity 原生（默认）") },
        { id: "openai_stt", label: t("自定义 OpenAI 兼容 STT") },
      ];
      const sig = opts.map((o) => `${o.id}:${o.label}`).join("|");
      if (selectEl.dataset.sttSig !== sig) {
        selectEl.dataset.sttSig = sig;
        selectEl.textContent = "";
        for (const item of opts) {
          const opt = document.createElement("option");
          opt.value = item.id;
          opt.textContent = item.label;
          selectEl.appendChild(opt);
        }
      }
      if (selectEl.value !== draft.mode) {
        selectEl.value = draft.mode;
      }
    }

    const activeEl = document.getElementById("settings-ai-stt-active-name");
    if (activeEl) {
      activeEl.textContent = getDictationSummaryLabelWeb();
    }

    const noticeEl = document.getElementById("ai-stt-builtin-notice");
    if (noticeEl) {
      noticeEl.textContent = t("说明：Antigravity 原生语音听写通过本地上游语音通道实时转写，无需额外配置。若希望离线本地识别（如 SenseVoice / Whisper.cpp）或使用自有 STT 服务，可切换为自定义 OpenAI 兼容 STT。");
      noticeEl.classList.toggle("hidden", isCustom);
    }

    const switchWrap = document.getElementById("ai-stt-switch-builtin-wrap");
    const switchBtn = document.getElementById("btn-ai-stt-switch-builtin");
    if (switchWrap) {
      switchWrap.classList.toggle("hidden", !(!isCustom && savedIsCustom));
    }
    if (switchBtn) {
      switchBtn.disabled = draft.busy;
      switchBtn.textContent = t("切换为 Antigravity 原生");
    }

    const draftNoteEl = document.getElementById("settings-ai-stt-draft-note");
    if (draftNoteEl) {
      draftNoteEl.classList.toggle("hidden", !isCustom && !savedIsCustom);
      draftNoteEl.textContent = p4AI(
        "切换服务商仅编辑草稿，不会自动覆盖网关配置；确认后点击下方按钮保存生效。",
        "切換服務商僅編輯草稿，不會自動覆寫閘道設定；確認後點擊下方按鈕儲存生效。",
        "Switching providers only edits your local draft and never auto-saves. Click Save below to apply.",
        "プロバイダーの切り替えは下書きのみを変更し、自動保存しません。下のボタンで保存してください。",
        "Sağlayıcı değiştirmek yalnızca yerel taslağı düzenler, otomatik kaydetmez. Uygulamak için aşağıdan Kaydet'e tıklayın.",
        "Chuyển nhà cung cấp chỉ chỉnh sửa bản nháp cục bộ, không tự động lưu. Nhấn Lưu bên dưới để áp dụng.",
        "제공업체를 변경해도 로컬 초안만 수정되며 자동 저장되지 않습니다. 적용하려면 아래 저장 버튼을 클릭하십시오.",
        "Trocar o provedor edita apenas o rascunho local e não salva automaticamente. Clique em Salvar abaixo para aplicar.",
        "Смена провайдера изменяет только локальный черновик. Нажмите «Сохранить» ниже, чтобы применить.",
        "Cambiar de proveedor solo edita tu borrador local y no guarda automáticamente. Toca Guardar abajo para aplicar.",
        "Ein Anbieterwechsel ändert nur deinen lokalen Entwurf. Tippe unten auf Speichern, um ihn anzuwenden.",
        "Changer de fournisseur ne modifie que votre brouillon local. Touchez Enregistrer ci-dessous pour appliquer.",
        "Mengganti penyedia hanya mengubah draf lokal dan tidak otomatis tersimpan. Ketuk Simpan di bawah untuk menerapkan.",
        "การเปลี่ยนผู้ให้บริการจะแก้ไขเฉพาะฉบับร่างในเครื่องเท่านั้น แตะบันทึกด้านล่างเพื่อนำมาใช้งาน",
        "Cambiare provider modifica solo la bozza locale e non salva automaticamente. Tocca Salva sotto per applicare.",
        "Zmiana dostawcy edytuje tylko lokalny szkic i nie zapisuje automatycznie. Dotknij Zapisz poniżej, aby zastosować.",
        "تبديل المزوّد يعدّل المسودة المحلية فقط ولا يحفظ تلقائيًا. اضغط حفظ أدناه للتطبيق.",
        "Зміна провайдера редагує лише локальну чернетку й не зберігає автоматично. Натисніть «Зберегти» нижче, щоб застосувати.",
        "החלפת ספק עורכת רק את הטיוטה המקומית ואינה נשמרת אוטומטית. הקישו שמירה למטה להחלה.",
        "Menukar pembekal hanya menyunting draf tempatan dan tidak menyimpan secara automatik. Ketik Simpan di bawah untuk menggunakan."
      );
    }

    const customWrap = document.getElementById("ai-stt-custom-fields");
    if (customWrap) customWrap.classList.toggle("hidden", !isCustom);

    const presetsWrap = document.getElementById("ai-stt-presets-wrap");
    const presetsList = document.getElementById("ai-stt-presets-list");
    const presets = Array.isArray(aiAssistState.dictationPresets) ? aiAssistState.dictationPresets : [];
    if (presetsWrap) presetsWrap.classList.toggle("hidden", presets.length === 0);
    if (presetsList) {
      presetsList.textContent = "";
      for (const preset of presets) {
        const btn = document.createElement("button");
        btn.type = "button";
        const isActive = String(draft.baseUrl || "").trim().toLowerCase() === String(preset.baseUrl || "").trim().toLowerCase();
        btn.className = "ai-engine-pill" + (isActive ? " is-active" : "");
        btn.textContent = preset.label || preset.id;
        btn.addEventListener("click", () => {
          editDictationDraftWeb();
          draft.baseUrl = preset.baseUrl || "";
          draft.model = preset.defaultModel || "";
          draft.apiKey = "";
          const urlInput = document.getElementById("settings-ai-stt-base-url");
          const modelInput = document.getElementById("settings-ai-stt-model-input");
          const keyInput = document.getElementById("settings-ai-stt-api-key");
          if (urlInput) urlInput.value = draft.baseUrl;
          if (modelInput) modelInput.value = draft.model;
          if (keyInput) keyInput.value = "";
          renderDictationEngineSubpage();
        });
        presetsList.appendChild(btn);
      }
    }

    const urlInput = document.getElementById("settings-ai-stt-base-url");
    if (urlInput) {
      if (document.activeElement !== urlInput && urlInput.value !== draft.baseUrl) {
        urlInput.value = draft.baseUrl;
      }
      urlInput.placeholder = "http://127.0.0.1:8000/v1";
    }

    const modelInput = document.getElementById("settings-ai-stt-model-input");
    if (modelInput) {
      if (document.activeElement !== modelInput && modelInput.value !== draft.model) {
        modelInput.value = draft.model;
      }
      modelInput.placeholder = t("单模型服务可留空");
    }

    const langInput = document.getElementById("settings-ai-stt-lang-input");
    if (langInput) {
      if (document.activeElement !== langInput && langInput.value !== draft.language) {
        langInput.value = draft.language;
      }
      langInput.placeholder = t("留空自动检测，如 zh / en / ja");
    }
    const nativeLangSaveBtn = document.getElementById("btn-ai-stt-native-lang-save");
    if (nativeLangSaveBtn) {
      const langDirty = String(draft.language || "").trim() !== String(aiAssistState.prefs.dictationLanguage || "").trim();
      const showNativeLangSave = !isCustom && !savedIsCustom && langDirty;
      nativeLangSaveBtn.classList.toggle("hidden", !showNativeLangSave);
      nativeLangSaveBtn.disabled = draft.busy;
      nativeLangSaveBtn.textContent = p4AI("保存", "儲存", "Save", "保存", "Kaydet", "Lưu", "저장", "Salvar", "Сохранить", "Guardar", "Speichern", "Enregistrer", "Simpan", "บันทึก", "Salva", "Zapisz", "حفظ", "Зберегти", "שמירה", "Simpan");
    }

    const promptPlaceholder = t("例如：Multigravity, Antigravity, SwiftUI, SenseVoice, DeepSeek");
    const promptInput = document.getElementById("settings-ai-stt-prompt-input");
    if (promptInput) {
      if (document.activeElement !== promptInput && promptInput.value !== (draft.prompt || "")) {
        promptInput.value = draft.prompt || "";
      }
      promptInput.placeholder = promptPlaceholder;
    }

    const keyBadge = document.getElementById("ai-stt-key-badge");
    const keyClearBtn = document.getElementById("btn-ai-stt-key-clear");
    if (keyBadge) {
      if (slotMasked) {
        keyBadge.textContent = p4AI(`已保存 ${slotMasked}`, `已儲存 ${slotMasked}`, `Saved ${slotMasked}`, `保存済み ${slotMasked}`, `Kayıtlı ${slotMasked}`, `Đã lưu ${slotMasked}`, `저장됨 ${slotMasked}`, `Salvo ${slotMasked}`, `Сохранено ${slotMasked}`, `Guardado ${slotMasked}`, `Gespeichert ${slotMasked}`, `Enregistré ${slotMasked}`, `Tersimpan ${slotMasked}`, `บันทึกแล้ว ${slotMasked}`, `Salvata ${slotMasked}`, `Zapisano ${slotMasked}`, `محفوظ ${slotMasked}`, `Збережено ${slotMasked}`, `נשמר ${slotMasked}`, `Disimpan ${slotMasked}`);
        keyBadge.classList.add("is-saved");
      } else {
        keyBadge.textContent = keyOptional
          ? p4AI("可选", "選填", "Optional", "任意", "İsteğe bağlı", "Tùy chọn", "선택 사항", "Opcional", "Необязательно", "Opcional", "Optional", "Facultatif", "Opsional", "ไม่บังคับ", "Opzionale", "Opcjonalne", "اختياري", "Необов’язково", "אופציונלי", "Pilihan")
          : p4AI("本域未保存", "此網域未儲存", "Not saved for host", "このホストは未保存", "Bu host için kayıtlı değil", "Chưa lưu cho máy chủ này", "이 호스트에 미저장", "Não salvo para este host", "Не сохранено для хоста", "No guardado para este host", "Für Host nicht gespeichert", "Non enregistré pour cet hôte", "Belum disimpan untuk host ini", "ยังไม่บันทึกสำหรับโฮสต์นี้", "Non salvata per host", "Niezapisano dla hosta", "غير محفوظ لهذا المضيف", "Не збережено для хоста", "לא נשמר למארח זה", "Belum disimpan untuk hos ini");
        keyBadge.classList.remove("is-saved");
      }
    }
    if (keyClearBtn) {
      keyClearBtn.classList.toggle("hidden", !slotMasked);
      keyClearBtn.disabled = draft.busy;
      keyClearBtn.textContent = p4AI("清除", "清除", "Clear", "消去", "Temizle", "Xóa", "지우기", "Limpar", "Очистить", "Borrar", "Löschen", "Effacer", "Hapus", "ล้าง", "Cancella", "Wyczyść", "مسح", "Очистити", "ניקוי", "Kosongkan");
    }

    const keyInput = document.getElementById("settings-ai-stt-api-key");
    if (keyInput) {
      keyInput.type = draft.showKey ? "text" : "password";
      if (document.activeElement !== keyInput && keyInput.value !== draft.apiKey) {
        keyInput.value = draft.apiKey;
      }
      keyInput.placeholder = slotMasked
        ? p4AI("已保存在本机网关，留空仅在同域名复用", "已儲存在本機閘道，留空僅於同網域沿用", "Saved locally; leave blank for same host", "保存済み（同一ホストは空欄で再利用）", "Yerelde kayıtlı; aynı host için boş bırakın", "Đã lưu cục bộ; để trống để dùng lại cùng máy chủ", "로컬에 저장됨; 같은 호스트는 비워 두면 재사용됩니다", "Salvo localmente; deixe em branco para o mesmo host", "Сохранено локально; оставьте пустым для этого хоста", "Guardado localmente; déjalo vacío para el mismo host", "Lokal gespeichert; für denselben Host leer lassen", "Enregistré localement ; laisser vide pour le même hôte", "Tersimpan lokal; biarkan kosong untuk host yang sama", "บันทึกในเครื่องแล้ว เว้นว่างเพื่อใช้ซ้ำบนโฮสต์เดิม", "Salvata in locale; lascia vuoto per lo stesso host", "Zapisano lokalnie; zostaw puste dla tego hosta", "محفوظ محليًا؛ اتركه فارغًا لنفس المضيف", "Збережено локально; залиште порожнім для цього хоста", "נשמר מקומית; השאירו ריק לאותו מארח", "Disimpan setempat; biarkan kosong untuk hos yang sama")
        : (keyOptional
          ? p4AI("可选（本地服务通常无需 Key）", "選填（本機服務通常無需 Key）", "Optional for local endpoints", "任意（ローカルサービスでは通常不要）", "Yerel uç noktalar için isteğe bağlı", "Tùy chọn cho dịch vụ cục bộ", "로컬 서비스는 보통 키가 필요하지 않습니다", "Opcional para endpoints locais", "Необязательно для локальных сервисов", "Opcional para endpoints locales", "Optional für lokale Endpunkte", "Facultatif pour les endpoints locaux", "Opsional untuk endpoint lokal", "ไม่บังคับสำหรับบริการในเครื่อง", "Opzionale per endpoint locali", "Opcjonalne dla lokalnych usług", "اختياري لنقاط النهاية المحلية", "Необов’язково для локальних сервісів", "אופציונלי לנקודות קצה מקומיות", "Pilihan untuk titik akhir tempatan")
          : "sk-...");
    }

    const keyToggleBtn = document.getElementById("btn-ai-stt-key-toggle");
    if (keyToggleBtn) {
      keyToggleBtn.textContent = draft.showKey
        ? p4AI("隐藏", "隱藏", "Hide", "隠す", "Gizle", "Ẩn", "숨기기", "Ocultar", "Скрыть", "Ocultar", "Ausblenden", "Masquer", "Sembunyikan", "ซ่อน", "Nascondi", "Ukryj", "إخفاء", "Сховати", "הסתרה", "Sembunyikan")
        : p4AI("显示", "顯示", "Show", "表示", "Göster", "Hiện", "표시", "Mostrar", "Показать", "Mostrar", "Anzeigen", "Afficher", "Tampilkan", "แสดง", "Mostra", "Pokaż", "إظهار", "Показати", "הצגה", "Paparkan");
    }

    const saveBtn = document.getElementById("btn-ai-stt-save");
    const saveTestBtn = document.getElementById("btn-ai-stt-save-test");
    if (saveBtn) {
      saveBtn.disabled = draft.busy;
      saveBtn.textContent = p4AI("仅保存", "僅儲存", "Save", "保存のみ", "Kaydet", "Lưu", "저장", "Salvar", "Сохранить", "Guardar", "Speichern", "Enregistrer", "Simpan", "บันทึก", "Salva", "Zapisz", "حفظ", "Зберегти", "שמירה", "Simpan");
    }
    if (saveTestBtn) {
      saveTestBtn.disabled = draft.busy;
      saveTestBtn.textContent = draft.busy
        ? p4AI("测试中...", "測試中...", "Testing...", "テスト中...", "Test ediliyor...", "Đang kiểm tra...", "테스트 중...", "Testando...", "Проверка...", "Probando...", "Teste...", "Test en cours...", "Menguji...", "กำลังทดสอบ...", "Verifica...", "Testowanie...", "جارٍ الاختبار...", "Перевірка...", "בודק...", "Menguji...")
        : t("保存并测试 STT");
    }

    const subFooter = document.getElementById("settings-ai-stt-sub-footer");
    if (subFooter) {
      subFooter.textContent = t("自定义 STT 音频将直接以 WAV 格式发送到上方 Base URL（/v1/audio/transcriptions），失败时直接报错而不会回退到 Google 原生通道；本机或局域网服务可留空 API Key。");
    }

    // Optional LLM Speech Polish section (available in both Native & Custom STT modes)
    const refineEnabledEl = document.getElementById("settings-ai-stt-refine-enabled");
    if (refineEnabledEl) {
      refineEnabledEl.checked = Boolean(draft.refineEnabled);
      refineEnabledEl.disabled = draft.busy;
    }
    const refineFieldsWrap = document.getElementById("ai-stt-refine-fields");
    if (refineFieldsWrap) {
      refineFieldsWrap.classList.toggle("hidden", !draft.refineEnabled);
    }
    const nativePromptWrap = document.getElementById("ai-stt-refine-native-prompt-wrap");
    if (nativePromptWrap) {
      nativePromptWrap.classList.toggle("hidden", isCustom);
    }
    const refinePromptInput = document.getElementById("settings-ai-stt-refine-prompt-input");
    if (refinePromptInput) {
      if (document.activeElement !== refinePromptInput && refinePromptInput.value !== (draft.prompt || "")) {
        refinePromptInput.value = draft.prompt || "";
      }
      refinePromptInput.placeholder = promptPlaceholder;
    }
    const refineModeEl = document.getElementById("settings-ai-stt-refine-mode");
    const isCustomRefine = draft.refineMode === "custom";
    if (refineModeEl) {
      const rOpts = [
        { id: "", label: t("复用 AI Assist 主引擎") },
        { id: "custom", label: t("独立模型（推荐 DeepSeek）") },
      ];
      const rSig = rOpts.map((o) => `${o.id}:${o.label}`).join("|");
      if (refineModeEl.dataset.refineSig !== rSig) {
        refineModeEl.dataset.refineSig = rSig;
        refineModeEl.textContent = "";
        for (const item of rOpts) {
          const opt = document.createElement("option");
          opt.value = item.id;
          opt.textContent = item.label;
          refineModeEl.appendChild(opt);
        }
      }
      const wantVal = isCustomRefine ? "custom" : "";
      if (refineModeEl.value !== wantVal) {
        refineModeEl.value = wantVal;
      }
      refineModeEl.disabled = draft.busy;
    }
    const refineInheritRow = document.getElementById("ai-stt-refine-inherit-row");
    if (refineInheritRow) refineInheritRow.classList.toggle("hidden", isCustomRefine);
    const refineActiveEl = document.getElementById("settings-ai-stt-refine-active-name");
    if (refineActiveEl) {
      refineActiveEl.textContent = aiAssistState.dictationRefineDisplayName || aiAssistState.modelName || "AI Assist";
    }
    const refineCustomWrap = document.getElementById("ai-stt-refine-custom-wrap");
    if (refineCustomWrap) refineCustomWrap.classList.toggle("hidden", !isCustomRefine);

    const refinePresetsList = document.getElementById("ai-stt-refine-presets-list");
    const refinePresets = (Array.isArray(aiAssistState.dictationRefinePresets) && aiAssistState.dictationRefinePresets.length > 0)
      ? aiAssistState.dictationRefinePresets
      : [
          { id: "deepseek-refine", label: "DeepSeek", baseUrl: "https://api.deepseek.com/v1", defaultModel: "deepseek-chat" },
          { id: "siliconflow-refine", label: "SiliconFlow", baseUrl: "https://api.siliconflow.cn/v1", defaultModel: "Qwen/Qwen2.5-7B-Instruct" },
          { id: "groq-refine", label: "Groq", baseUrl: "https://api.groq.com/openai/v1", defaultModel: "llama-3.1-8b-instant" },
        ];
    if (refinePresetsList) {
      refinePresetsList.textContent = "";
      for (const preset of refinePresets) {
        const btn = document.createElement("button");
        btn.type = "button";
        const isActive = String(draft.refineBaseUrl || "").trim().toLowerCase() === String(preset.baseUrl || "").trim().toLowerCase();
        btn.className = "ai-engine-pill" + (isActive ? " is-active" : "");
        btn.textContent = preset.label || preset.id;
        btn.addEventListener("click", () => {
          editDictationDraftWeb();
          draft.refineBaseUrl = preset.baseUrl || "";
          draft.refineModel = preset.defaultModel || "";
          draft.refineApiKey = "";
          const ru = document.getElementById("settings-ai-stt-refine-base-url");
          const rm = document.getElementById("settings-ai-stt-refine-model");
          const rk = document.getElementById("settings-ai-stt-refine-api-key");
          if (ru) ru.value = draft.refineBaseUrl;
          if (rm) rm.value = draft.refineModel;
          if (rk) rk.value = "";
          renderDictationEngineSubpage();
        });
        refinePresetsList.appendChild(btn);
      }
    }

    const refineUrlInput = document.getElementById("settings-ai-stt-refine-base-url");
    if (refineUrlInput) {
      if (document.activeElement !== refineUrlInput && refineUrlInput.value !== (draft.refineBaseUrl || "")) {
        refineUrlInput.value = draft.refineBaseUrl || "";
      }
      refineUrlInput.placeholder = "https://api.deepseek.com/v1";
    }
    const refineModelInput = document.getElementById("settings-ai-stt-refine-model");
    if (refineModelInput) {
      if (document.activeElement !== refineModelInput && refineModelInput.value !== (draft.refineModel || "")) {
        refineModelInput.value = draft.refineModel || "";
      }
      refineModelInput.placeholder = "deepseek-chat";
    }
    const refineSlotMasked = getSavedDictationRefineMaskedKeyWeb(draft.refineBaseUrl);
    const refineKeyOptional = isKeyOptionalSTTEndpointWeb(draft.refineBaseUrl);
    const refineKeyBadge = document.getElementById("ai-stt-refine-key-badge");
    const refineKeyClearBtn = document.getElementById("btn-ai-stt-refine-key-clear");
    if (refineKeyBadge) {
      if (refineSlotMasked) {
        refineKeyBadge.textContent = p4AI(`已保存 ${refineSlotMasked}`, `已儲存 ${refineSlotMasked}`, `Saved ${refineSlotMasked}`, `保存済み ${refineSlotMasked}`, `Kayıtlı ${refineSlotMasked}`, `Đã lưu ${refineSlotMasked}`, `저장됨 ${refineSlotMasked}`, `Salvo ${refineSlotMasked}`, `Сохранено ${refineSlotMasked}`, `Guardado ${refineSlotMasked}`, `Gespeichert ${refineSlotMasked}`, `Enregistré ${refineSlotMasked}`, `Tersimpan ${refineSlotMasked}`, `บันทึกแล้ว ${refineSlotMasked}`, `Salvata ${refineSlotMasked}`, `Zapisano ${refineSlotMasked}`, `محفوظ ${refineSlotMasked}`, `Збережено ${refineSlotMasked}`, `נשמר ${refineSlotMasked}`, `Disimpan ${refineSlotMasked}`);
        refineKeyBadge.classList.add("is-saved");
      } else {
        refineKeyBadge.textContent = refineKeyOptional
          ? p4AI("可选", "選填", "Optional", "任意", "İsteğe bağlı", "Tùy chọn", "선택 사항", "Opcional", "Необязательно", "Opcional", "Optional", "Facultatif", "Opsional", "ไม่บังคับ", "Opzionale", "Opcjonalne", "اختياري", "Необов’язково", "אופציונלי", "Pilihan")
          : p4AI("本域未保存", "此網域未儲存", "Not saved for host", "このホストは未保存", "Bu host için kayıtlı değil", "Chưa lưu cho máy chủ này", "이 호스트에 미저장", "Não salvo para este host", "Не сохранено для хоста", "No guardado para este host", "Für Host nicht gespeichert", "Non enregistré pour cet hôte", "Belum disimpan untuk host ini", "ยังไม่บันทึกสำหรับโฮสต์นี้", "Non salvata per host", "Niezapisano dla hosta", "غير محفوظ لهذا المضيف", "Не збережено для хоста", "לא נשמר למארח זה", "Belum disimpan untuk hos ini");
        refineKeyBadge.classList.remove("is-saved");
      }
    }
    if (refineKeyClearBtn) {
      refineKeyClearBtn.classList.toggle("hidden", !refineSlotMasked);
      refineKeyClearBtn.disabled = draft.busy;
      refineKeyClearBtn.textContent = p4AI("清除", "清除", "Clear", "消去", "Temizle", "Xóa", "지우기", "Limpar", "Очистить", "Borrar", "Löschen", "Effacer", "Hapus", "ล้าง", "Cancella", "Wyczyść", "مسح", "Очистити", "ניקוי", "Kosongkan");
    }
    const refineKeyInput = document.getElementById("settings-ai-stt-refine-api-key");
    if (refineKeyInput) {
      refineKeyInput.type = draft.showRefineKey ? "text" : "password";
      if (document.activeElement !== refineKeyInput && refineKeyInput.value !== (draft.refineApiKey || "")) {
        refineKeyInput.value = draft.refineApiKey || "";
      }
      refineKeyInput.placeholder = refineSlotMasked
        ? p4AI("已保存在本机网关，留空仅在同域名复用", "已儲存在本機閘道，留空僅於同網域沿用", "Saved locally; leave blank for same host", "保存済み（同一ホストは空欄で再利用）", "Yerelde kayıtlı; aynı host için boş bırakın", "Đã lưu cục bộ; để trống để dùng lại cùng máy chủ", "로컬에 저장됨; 같은 호스트는 비워 두면 재사용됩니다", "Salvo localmente; deixe em branco para o mesmo host", "Сохранено локально; оставьте пустым для этого хоста", "Guardado localmente; déjalo vacío para el mismo host", "Lokal gespeichert; für denselben Host leer lassen", "Enregistré localement ; laisser vide pour le même hôte", "Tersimpan lokal; biarkan kosong untuk host yang sama", "บันทึกในเครื่องแล้ว เว้นว่างเพื่อใช้ซ้ำบนโฮสต์เดิม", "Salvata in locale; lascia vuoto per lo stesso host", "Zapisano lokalnie; zostaw puste dla tego hosta", "محفوظ محليًا؛ اتركه فارغًا لنفس المضيف", "Збережено локально; залиште порожнім для цього хоста", "נשמר מקומית; השאירו ריק לאותו מארח", "Disimpan setempat; biarkan kosong untuk hos yang sama")
        : (refineKeyOptional
          ? p4AI("可选（本地服务通常无需 Key）", "選填（本機服務通常無需 Key）", "Optional for local endpoints", "任意（ローカルサービスでは通常不要）", "Yerel uç noktalar için isteğe bağlı", "Tùy chọn cho dịch vụ cục bộ", "로컬 서비스는 보통 키가 필요하지 않습니다", "Opcional para endpoints locais", "Необязательно для локальных сервисов", "Opcional para endpoints locales", "Optional für lokale Endpunkte", "Facultatif pour les endpoints locaux", "Opsional untuk endpoint lokal", "ไม่บังคับสำหรับบริการในเครื่อง", "Opzionale per endpoint locali", "Opcjonalne dla lokalnych usług", "اختياري لنقاط النهاية المحلية", "Необов’язково для локальних сервісів", "אופציונלי לנקודות קצה מקומיות", "Pilihan untuk titik akhir tempatan")
          : "sk-...");
    }
    const refineKeyToggleBtn = document.getElementById("btn-ai-stt-refine-key-toggle");
    if (refineKeyToggleBtn) {
      refineKeyToggleBtn.textContent = draft.showRefineKey
        ? p4AI("隐藏", "隱藏", "Hide", "隠す", "Gizle", "Ẩn", "숨기기", "Ocultar", "Скрыть", "Ocultar", "Ausblenden", "Masquer", "Sembunyikan", "ซ่อน", "Nascondi", "Ukryj", "إخفاء", "Сховати", "הסתרה", "Sembunyikan")
        : p4AI("显示", "顯示", "Show", "表示", "Göster", "Hiện", "표시", "Mostrar", "Показать", "Mostrar", "Anzeigen", "Afficher", "Tampilkan", "แสดง", "Mostra", "Pokaż", "إظهار", "Показати", "הצגה", "Paparkan");
    }
    const refineSaveBtn = document.getElementById("btn-ai-stt-refine-save");
    const refineSaveTestBtn = document.getElementById("btn-ai-stt-refine-save-test");
    if (refineSaveBtn) {
      refineSaveBtn.disabled = draft.busy;
      refineSaveBtn.textContent = p4AI("仅保存", "僅儲存", "Save", "保存のみ", "Kaydet", "Lưu", "저장", "Salvar", "Сохранить", "Guardar", "Speichern", "Enregistrer", "Simpan", "บันทึก", "Salva", "Zapisz", "حفظ", "Зберегти", "שמירה", "Simpan");
    }
    if (refineSaveTestBtn) {
      refineSaveTestBtn.disabled = draft.busy;
      refineSaveTestBtn.textContent = draft.busy
        ? p4AI("测试中...", "測試中...", "Testing...", "テスト中...", "Test ediliyor...", "Đang kiểm tra...", "테스트 중...", "Testando...", "Проверка...", "Probando...", "Teste...", "Test en cours...", "Menguji...", "กำลังทดสอบ...", "Verifica...", "Testowanie...", "جارٍ الاختبار...", "Перевірка...", "בודק...", "Menguji...")
        : t("保存并测试口语精修");
    }
    const refineFooter = document.getElementById("settings-ai-stt-refine-footer");
    if (refineFooter) {
      refineFooter.textContent = t("原生听写与自定义 STT 均可使用。开启后，松手定稿时对整段语音统一精修一次（去口癖、补标点、按热词纠偏）；关闭时零额外延迟，超时或报错会自动无损回退原转写。");
    }

    const trailingPunctToggle = document.getElementById("settings-ai-stt-trailing-punctuation");
    if (trailingPunctToggle) {
      trailingPunctToggle.checked = Boolean(aiAssistState.prefs.dictationTrailingPunctuation);
    }

    const banner = document.getElementById("ai-stt-test-banner");
    if (banner) {
      if (draft.feedbackMsg) {
        const suffix = draft.feedbackLatencyMs > 0 ? ` (${draft.feedbackLatencyMs} ms)` : "";
        banner.textContent = `${draft.feedbackOk ? "✓ " : "✕ "}${draft.feedbackMsg}${suffix}`;
        banner.classList.remove("hidden", "is-success", "is-error");
        banner.classList.add(draft.feedbackOk ? "is-success" : "is-error");
      } else {
        banner.classList.add("hidden");
      }
    }
  }

  async function submitDictationPatchWeb(patchObj, isTest = false) {
    const draft = aiAssistState.dictationDraft;
    if (draft.busy) return;
    if (patchObj.dictationEngineMode === "openai_stt" && !String(patchObj.dictationBaseUrl || "").trim()) {
      draft.feedbackOk = false;
      draft.feedbackMsg = t("请先填写自定义 STT 的 Base URL");
      draft.feedbackLatencyMs = 0;
      renderDictationEngineSubpage();
      return;
    }
    const draftVersion = draft.draftVersion;
    draft.busy = true;
    draft.feedbackOk = null;
    draft.feedbackMsg = "";
    draft.feedbackLatencyMs = 0;
    renderDictationEngineSubpage();

    const res = await window.AIAssist.patch(patchObj, { optimistic: false });
    draft.busy = false;
    if (draftVersion !== draft.draftVersion) {
      renderDictationEngineSubpage();
      return;
    }
    if (res.ok) {
      draft.apiKey = "";
      draft.refineApiKey = "";
      draft.dirty = false;
      const dm = String(aiAssistState.prefs.dictationEngineMode || "").trim().toLowerCase();
      draft.mode = dm === "openai_stt" ? "openai_stt" : "builtin";
      draft.baseUrl = aiAssistState.prefs.dictationBaseUrl || "";
      draft.model = aiAssistState.prefs.dictationModel || "";
      draft.language = aiAssistState.prefs.dictationLanguage || "";
      draft.prompt = aiAssistState.prefs.dictationPrompt || "";
      draft.refineEnabled = Boolean(aiAssistState.prefs.dictationRefineEnabled);
      const rm = String(aiAssistState.prefs.dictationRefineEngineMode || "").trim().toLowerCase();
      draft.refineMode = rm === "custom" ? "custom" : "";
      draft.refineBaseUrl = aiAssistState.prefs.dictationRefineBaseUrl || "https://api.deepseek.com/v1";
      draft.refineModel = aiAssistState.prefs.dictationRefineModel || "deepseek-chat";
      const keyInput = document.getElementById("settings-ai-stt-api-key");
      if (keyInput) keyInput.value = "";
      const refineKeyInput = document.getElementById("settings-ai-stt-refine-api-key");
      if (refineKeyInput) refineKeyInput.value = "";
      if (isTest && typeof res.data?.testOk === "boolean") {
        draft.feedbackOk = res.data.testOk;
        draft.feedbackLatencyMs = Number(res.data.testLatencyMs) || 0;
        draft.feedbackMsg = res.data.testMessage || res.data.error || (
          res.data.testOk
            ? p4AI("连接测试成功", "連線測試成功", "Connection verified", "接続テストに成功しました", "Bağlantı doğrulandı", "Kiểm tra kết nối thành công", "연결 테스트에 성공했습니다", "Conexão verificada", "Подключение проверено", "Conexión verificada", "Verbindung erfolgreich", "Connexion vérifiée", "Koneksi terverifikasi", "ทดสอบการเชื่อมต่อสำเร็จ", "Connessione verificata", "Połączenie zweryfikowane", "تم التحقق من الاتصال", "Підключення перевірено", "החיבור אומת", "Sambungan disahkan")
            : p4AI("连接测试失败", "連線測試失敗", "Connection test failed", "接続テストに失敗しました", "Bağlantı testi başarısız", "Kiểm tra kết nối thất bại", "연결 테스트에 실패했습니다", "Falha no teste de conexão", "Ошибка проверки подключения", "Falló la prueba de conexión", "Verbindungstest fehlgeschlagen", "Échec du test de connexion", "Tes koneksi gagal", "ทดสอบการเชื่อมต่อไม่สำเร็จ", "Test di connessione fallito", "Test połączenia nieudany", "فشل اختبار الاتصال", "Помилка перевірки підключення", "בדיקת החיבור נכשלה", "Ujian sambungan gagal")
        );
      } else {
        draft.feedbackOk = true;
        draft.feedbackMsg = p4AI("配置已保存到本机网关", "設定已儲存至本機閘道", "Saved to local gateway", "ローカルゲートウェイに保存しました", "Yerel ağ geçidine kaydedildi", "Đã lưu cấu hình vào Gateway cục bộ", "로컬 게이트웨이에 저장되었습니다", "Salvo no gateway local", "Сохранено в локальном шлюзе", "Guardado en el gateway local", "Im lokalen Gateway gespeichert", "Enregistré sur le Gateway local", "Disimpan ke Gateway lokal", "บันทึกไปยัง Gateway ในเครื่องแล้ว", "Salvato sul Gateway locale", "Zapisano w lokalnym Gateway", "تم الحفظ في Gateway المحلي", "Збережено в локальному шлюзі", "נשמר ב-Gateway המקומי", "Disimpan ke Gateway tempatan");
      }
    } else {
      draft.feedbackOk = false;
      draft.feedbackMsg = res.error || p4AI("保存失败，请检查网关连接", "儲存失敗，請檢查閘道連線", "Save failed. Check gateway connection.", "保存に失敗しました。ゲートウェイ接続を確認してください。", "Kaydetme başarısız. Ağ geçidi bağlantısını kontrol edin.", "Lưu thất bại. Hãy kiểm tra kết nối Gateway.", "저장에 실패했습니다. 게이트웨이 연결을 확인하십시오.", "Falha ao salvar. Verifique a conexão com o gateway.", "Не удалось сохранить. Проверьте подключение к шлюзу.", "Error al guardar. Comprueba la conexión con el gateway.", "Speichern fehlgeschlagen. Gateway-Verbindung prüfen.", "Échec de l'enregistrement. Vérifiez la connexion au Gateway.", "Gagal menyimpan. Periksa koneksi Gateway.", "บันทึกไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อ Gateway", "Salvataggio fallito. Controlla la connessione al Gateway.", "Zapis nie powiódł się. Sprawdź połączenie z Gateway.", "فشل الحفظ. تحقّق من اتصال Gateway.", "Не вдалося зберегти. Перевірте підключення до шлюзу.", "השמירה נכשלה. בדקו את החיבור ל-Gateway.", "Gagal menyimpan. Semak sambungan Gateway.");
    }
    renderDictationEngineSubpage();
  }

  window.AIAssist = {
    getTargetLangTag() {
      return resolveWebTitleTargetLanguage().bcp47;
    },
    isStepDetailTranslateActive() {
      return isStepDetailTranslateActiveWeb();
    },
    isSwarmTranslateActive() {
      return isSwarmTranslateActiveWeb();
    },
    isVoiceSummaryTranslateActive() {
      return isVoiceSummaryTranslateActiveWeb();
    },
    isDictationTrailingPunctuationEnabled() {
      return Boolean(aiAssistState.prefs.dictationTrailingPunctuation);
    },
    getCachedVoiceSummary(rawText) {
      return getCachedVoiceSummaryWeb(rawText);
    },
    hydrateVoiceCallBubble(bubbleEl) {
      return hydrateVoiceCallBubbleWeb(bubbleEl);
    },
    isManualTranslateAvailable() {
      return isManualTranslateAvailableWeb();
    },
    getCachedManualAgentReply(msgId, raw) {
      return getCachedManualAgentReplyWeb(msgId, raw);
    },
    translateAgentReplyManually(raw, msgId, cascadeId) {
      return translateAgentReplyManuallyWeb(raw, msgId, cascadeId);
    },
    needsStepDetailTranslation(raw) {
      return needsStepDetailTranslationWeb(raw);
    },
    isSubagentTranslateActive() {
      return isSubagentTranslateActiveWeb();
    },
    getCachedSubagentText(rawText) {
      if (!isSubagentTranslateActiveWeb()) return null;
      const clean = String(rawText || "").trim();
      if (!clean) return null;
      return stepDetailCacheGet("subagent", resolveWebTitleTargetLanguage().bcp47, clean);
    },
    translateSubagentTexts(items, cascadeId = "") {
      return translateStepDetailsOnDemandWeb(items, false, {
        allowSubagentGate: true,
        sourceModule: "web.subagent_detail",
        cascadeId: cascadeId || (typeof activeCascadeId === "string" ? activeCascadeId : ""),
      });
    },
    hydrateSubagentElements(rootEl, forceVisualRefresh = false) {
      hydrateWorkflowAndSubagentTextsWeb(rootEl, forceVisualRefresh);
    },
    getCachedStepDetail(kind, rawText) {
      if (!isStepDetailTranslateActiveWeb()) return null;
      return stepDetailCacheGet(kind, resolveWebTitleTargetLanguage().bcp47, rawText);
    },
    renderTranslatedParagraphs(kind, rawText, blockKey) {
      return renderTranslatedParagraphsWeb(kind, rawText, blockKey);
    },
    buildPillHtml(blockKey, kind, hasTr) {
      const isLoading = (stepDetailActiveOps.get(blockKey) || 0) > 0;
      const showOrig = Boolean(stepDetailShowOriginal.get(blockKey));
      const activeCls = hasTr && !showOrig ? " is-active" : "";
      return `<button type="button" class="step-tr-pill${activeCls}" data-action="toggle-step-tr" data-tr-kind="${kind}" data-tr-key="${blockKey}">${buildStepTrPillInnerHtml(isLoading, hasTr, showOrig)}</button>`;
    },
    hydrateOpenStepDetails(rootEl, forceVisualRefresh = false) {
      hydrateOpenStepDetailsWeb(rootEl, forceVisualRefresh);
    },
    toggleStepDetailBlock(detailsEl) {
      if (!detailsEl || !isStepDetailTranslateActiveWeb()) return;
      const isThink = detailsEl.classList.contains("desktop-thinking-row");
      const kind = isThink ? "thought" : "tool_body";
      const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
      const bodyEl = isThink
        ? detailsEl.querySelector(":scope > .desktop-thinking-body")
        : detailsEl.querySelector(":scope > .desktop-step-detail-body .desktop-step-markdown");
      const raw = bodyEl?.dataset.rawText ?? bodyEl?.textContent ?? "";
      const { hasTr } = renderTranslatedParagraphsWeb(kind, raw, blockKey);
      if (hasTr) {
        stepDetailShowOriginal.set(blockKey, !Boolean(stepDetailShowOriginal.get(blockKey)));
        updateStepDetailBlockVisualWeb(detailsEl);
      } else if ((stepDetailActiveOps.get(blockKey) || 0) === 0) {
        if (isThink) scheduleThinkingRowTranslationWeb(detailsEl, true);
        else scheduleToolMarkdownTranslationWeb(detailsEl, true);
      }
    },
    shouldShowSmartTranslation() {
      return !resolveWebTitleTargetLanguage().isEnglish;
    },
    mountEngineSubpage(target = "assist") {
      const normalizedTarget = target === "translate" ? "translate" : "assist";
      aiAssistState.engineDraft.draftVersion++;
      aiAssistState.engineDraft.target = normalizedTarget;
      aiAssistState.engineDraft.dirty = false;
      aiAssistState.engineDraft.appId = "";
      aiAssistState.engineDraft.apiKey = "";
      aiAssistState.engineDraft.showKey = false;
      aiAssistState.engineDraft.feedbackOk = null;
      aiAssistState.engineDraft.feedbackMsg = "";
      aiAssistState.engineDraft.feedbackLatencyMs = 0;
      if (normalizedTarget === "translate") {
        aiAssistState.engineDraft.mode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase() || "inherit";
        aiAssistState.engineDraft.baseUrl = aiAssistState.prefs.translateCustomBaseUrl || "";
        aiAssistState.engineDraft.model = aiAssistState.prefs.translateCustomModel || "";
        aiAssistState.engineDraft.protocol = String(aiAssistState.prefs.translationProtocol || "").trim();
      } else {
        aiAssistState.engineDraft.mode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
        aiAssistState.engineDraft.baseUrl = aiAssistState.prefs.customBaseUrl || "";
        aiAssistState.engineDraft.model = aiAssistState.prefs.customModel || "";
        aiAssistState.engineDraft.protocol = "";
      }
      aiAssistState.remoteModelsError = "";
      renderAIAssistEngineSubpage();
      this.refresh();
    },
    unmountEngineSubpage() {
      aiAssistState.engineDraft.draftVersion++;
      invalidateRemoteModelsWeb();
      aiAssistState.engineDraft.appId = "";
      aiAssistState.engineDraft.apiKey = "";
      aiAssistState.engineDraft.showKey = false;
      aiAssistState.engineDraft.dirty = false;
      const dlg = document.getElementById("dialog-ai-remote-models");
      if (dlg?.open) dlg.close();
    },
    mountDictationSubpage() {
      const dm = String(aiAssistState.prefs.dictationEngineMode || "").trim().toLowerCase();
      aiAssistState.dictationDraft.draftVersion++;
      aiAssistState.dictationDraft.mode = dm === "openai_stt" ? "openai_stt" : "builtin";
      aiAssistState.dictationDraft.baseUrl = aiAssistState.prefs.dictationBaseUrl || "";
      aiAssistState.dictationDraft.model = aiAssistState.prefs.dictationModel || "";
      aiAssistState.dictationDraft.language = aiAssistState.prefs.dictationLanguage || "";
      aiAssistState.dictationDraft.prompt = aiAssistState.prefs.dictationPrompt || "";
      aiAssistState.dictationDraft.apiKey = "";
      aiAssistState.dictationDraft.showKey = false;
      aiAssistState.dictationDraft.refineEnabled = Boolean(aiAssistState.prefs.dictationRefineEnabled);
      const rm = String(aiAssistState.prefs.dictationRefineEngineMode || "").trim().toLowerCase();
      aiAssistState.dictationDraft.refineMode = rm === "custom" ? "custom" : "";
      aiAssistState.dictationDraft.refineBaseUrl = aiAssistState.prefs.dictationRefineBaseUrl || "https://api.deepseek.com/v1";
      aiAssistState.dictationDraft.refineModel = aiAssistState.prefs.dictationRefineModel || "deepseek-chat";
      aiAssistState.dictationDraft.refineApiKey = "";
      aiAssistState.dictationDraft.showRefineKey = false;
      aiAssistState.dictationDraft.dirty = false;
      aiAssistState.dictationDraft.feedbackOk = null;
      aiAssistState.dictationDraft.feedbackMsg = "";
      aiAssistState.dictationDraft.feedbackLatencyMs = 0;
      renderDictationEngineSubpage();
      this.refresh();
    },
    unmountDictationSubpage() {
      aiAssistState.dictationDraft.draftVersion++;
      aiAssistState.dictationDraft.apiKey = "";
      aiAssistState.dictationDraft.showKey = false;
      aiAssistState.dictationDraft.refineApiKey = "";
      aiAssistState.dictationDraft.showRefineKey = false;
      aiAssistState.dictationDraft.dirty = false;
    },
    async refresh(force = false) {
      const reqGen = window.__MGY_AI_PREFS_GEN__ || 0;
      try {
        let data = null;
        if (typeof window.__MGY_FETCH_AI_PREFS__ === "function") {
          data = await window.__MGY_FETCH_AI_PREFS__(force);
        } else {
          const resp = await fetch("/gateway/ai-assist/prefs", { headers: aiAssistHeaders });
          if (resp && resp.ok) data = await resp.json();
        }
        if (data && reqGen === (window.__MGY_AI_PREFS_GEN__ || 0)) {
          applyAIAssistStatusResponse(data);
        }
      } catch (_) {}
      syncAIAssistUI();
      hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
      hydrateOpenStepDetailsWeb(document.getElementById("btw-status-body"), true);
    },
    async patch(patchObj, opts = {}) {
      const optimistic = opts.optimistic !== false;
      const prev = { ...aiAssistState.prefs };
      if (optimistic) {
        aiAssistState.prefs = { ...aiAssistState.prefs, ...patchObj };
        syncAIAssistUI();
        hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
        hydrateOpenStepDetailsWeb(document.getElementById("btw-status-body"), true);
      }
      try {
        const resp = await fetch("/gateway/ai-assist/prefs", {
          method: "POST",
          headers: { ...aiAssistHeaders, "Content-Type": "application/json" },
          body: JSON.stringify(patchObj),
        });
        const data = await resp.json().catch(() => ({}));
        if (!resp || !resp.ok) {
          const errMsg = `HTTP ${resp.status} · ${data?.error || t("同步失败，请稍后重试")}`;
          if (optimistic) {
            aiAssistState.prefs = prev;
            syncAIAssistUI(errMsg);
            hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
            hydrateOpenStepDetailsWeb(document.getElementById("btw-status-body"), true);
          }
          return { ok: false, error: errMsg, data };
        }
        window.__MGY_AI_PREFS_GEN__ = (window.__MGY_AI_PREFS_GEN__ || 0) + 1;
        applyAIAssistStatusResponse(data);
        if (data && typeof data === "object") {
          window.__MGY_AI_PREFS_CACHE__ = { data, at: Date.now() };
          window.__MGY_AI_PREFS_PROMISE__ = null;
        }
        syncAIAssistUI();
        hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
        hydrateOpenStepDetailsWeb(document.getElementById("btw-status-body"), true);
        return { ok: true, data };
      } catch (_) {
        const errMsg = typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接";
        if (optimistic) {
          aiAssistState.prefs = prev;
          syncAIAssistUI(errMsg);
          hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
          hydrateOpenStepDetailsWeb(document.getElementById("btw-status-body"), true);
        }
        return { ok: false, error: errMsg };
      }
    },
  };

  // Delegated capture-phase toggle & pill click listeners on #messages-stream for lazy on-expand translation
  const streamElForStepTr = document.getElementById("messages-stream");
  if (streamElForStepTr && streamElForStepTr.dataset.stepTrBound !== "1") {
    streamElForStepTr.dataset.stepTrBound = "1";
    streamElForStepTr.addEventListener("toggle", (e) => {
      const el = e.target;
      if (!(el instanceof HTMLDetailsElement)) return;
      if (!isStepDetailTranslateActiveWeb()) return;
      if (!el.open) {
        const key = el.getAttribute("data-tr-key") || el.getAttribute("data-step-key") || "";
        const tid = stepDetailTailTimers.get(key);
        if (tid) {
          clearTimeout(tid);
          stepDetailTailTimers.delete(key);
        }
        return;
      }
      if (el.classList.contains("tool-batch-accordion") || el.classList.contains("focus-tool-row")) {
        hydrateOpenStepDetailsWeb(el, false);
      } else if (el.classList.contains("desktop-thinking-row")) {
        updateStepDetailBlockVisualWeb(el);
        scheduleThinkingRowTranslationWeb(el, false);
      } else if (el.classList.contains("desktop-step-expandable")) {
        updateStepDetailBlockVisualWeb(el);
        scheduleToolMarkdownTranslationWeb(el, false);
      }
    }, true);

    streamElForStepTr.addEventListener("click", (e) => {
      const pill = e.target?.closest?.(".step-tr-pill");
      if (!pill) return;
      e.preventDefault();
      e.stopPropagation();
      const detailsEl = pill.closest("details.desktop-thinking-row, details.desktop-step-expandable");
      if (!detailsEl) return;
      window.AIAssist?.toggleStepDetailBlock?.(detailsEl);
    });
  }

  document.getElementById("settings-ai-title-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { titleTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-chapter-title-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { chapterTitleTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-live-status-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { focusTranslateEnabled: enabled, stepPlanTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-step-detail-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { stepDetailTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-swarm-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { swarmTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch).finally(() => {
      if (typeof SwarmManager !== "undefined" && typeof SwarmManager.onTranslatePrefChanged === "function") {
        SwarmManager.onTranslatePrefChanged();
      }
    });
  });
  document.getElementById("settings-ai-voice-summary-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { voiceSummaryTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-next-prompt")?.addEventListener("change", (e) => {
    window.AIAssist.patch({ nextPromptEnabled: Boolean(e.target.checked) });
  });
  document.getElementById("settings-ai-rehydrate")?.addEventListener("change", (e) => {
    window.AIAssist.patch({ postCompactRehydrateEnabled: Boolean(e.target.checked) });
  });
  const AUTO_COMPACT_PRESETS_WEB = {
    saver: { pct: 60, tokens: 150000 },
    balanced: { pct: 75, tokens: 200000 },
    long: { pct: 85, tokens: 350000 },
  };
  let autoCompactForceCustomWeb = false;
  function resolveAutoCompactPresetWeb(pct, tokens) {
    if (autoCompactForceCustomWeb) return "custom";
    for (const [key, val] of Object.entries(AUTO_COMPACT_PRESETS_WEB)) {
      if (Number(pct) === val.pct && Number(tokens) === val.tokens) return key;
    }
    return "custom";
  }
  function renderAutoCompactWeb(p) {
    const modeSel = document.getElementById("settings-ai-auto-compact-mode");
    const panel = document.getElementById("settings-ai-auto-compact-panel");
    const presetSel = document.getElementById("settings-ai-auto-compact-preset");
    const customWrap = document.getElementById("settings-ai-auto-compact-custom-wrap");
    const pctSel = document.getElementById("settings-ai-auto-compact-pct");
    const tokSel = document.getElementById("settings-ai-auto-compact-tokens");
    const settleSel = document.getElementById("settings-ai-auto-compact-settle");
    const idleChk = document.getElementById("settings-ai-auto-compact-idle-enabled");
    const idleWrap = document.getElementById("settings-ai-auto-compact-idle-wrap");
    const idleMinsSel = document.getElementById("settings-ai-auto-compact-idle-mins");
    const idleTokSel = document.getElementById("settings-ai-auto-compact-idle-tokens");
    const rehydrateHint = document.getElementById("settings-ai-auto-compact-rehydrate-hint");
    if (!modeSel || !panel) return;
    const rawMode = String(p?.autoCompactMode || "off").trim().toLowerCase();
    const mode = rawMode === "notify" || rawMode === "auto" ? rawMode : "off";
    modeSel.value = mode;
    panel.classList.toggle("hidden", mode === "off");

    const pct = Number.isFinite(Number(p?.autoCompactThresholdPercent)) && Number(p.autoCompactThresholdPercent) > 0
      ? Number(p.autoCompactThresholdPercent)
      : 75;
    const tokens = p?.autoCompactThresholdTokens === 0
      ? 0
      : (Number.isFinite(Number(p?.autoCompactThresholdTokens)) && Number(p.autoCompactThresholdTokens) > 0
        ? Number(p.autoCompactThresholdTokens)
        : 200000);
    const preset = resolveAutoCompactPresetWeb(pct, tokens);
    if (presetSel) presetSel.value = preset;
    if (customWrap) customWrap.classList.toggle("hidden", preset !== "custom");
    if (pctSel) pctSel.value = String(pct);
    if (tokSel) tokSel.value = String(tokens);

    const settleSec = Number.isFinite(Number(p?.autoCompactSettleSec)) && Number(p.autoCompactSettleSec) > 0
      ? Number(p.autoCompactSettleSec)
      : 90;
    if (settleSel) settleSel.value = String(settleSec);

    const idleOn = Boolean(p?.autoCompactIdleEnabled);
    if (idleChk) idleChk.checked = idleOn;
    if (idleWrap) idleWrap.classList.toggle("hidden", !idleOn);
    if (idleMinsSel) {
      const m = Number.isFinite(Number(p?.autoCompactIdleMinutes)) && Number(p.autoCompactIdleMinutes) > 0 ? Number(p.autoCompactIdleMinutes) : 15;
      idleMinsSel.value = String(m);
    }
    if (idleTokSel) {
      const it = Number.isFinite(Number(p?.autoCompactIdleMinTokens)) && Number(p.autoCompactIdleMinTokens) > 0 ? Number(p.autoCompactIdleMinTokens) : 120000;
      idleTokSel.value = String(it);
    }
    if (rehydrateHint) {
      rehydrateHint.classList.toggle("hidden", mode === "off" || Boolean(p?.postCompactRehydrateEnabled));
    }
    const alertSummaryEl = document.getElementById("settings-alert-auto-compact-summary");
    if (alertSummaryEl) {
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      if (mode === "off") {
        alertSummaryEl.textContent = tr("已关闭");
      } else {
        const modeLabel = mode === "notify" ? tr("仅推送提醒") : tr("自动压缩");
        const rawThreshold = tokens > 0 ? `${pct}% / ${Math.round(tokens / 1000)}K` : `${pct}%`;
        const isRtl = typeof document !== "undefined" && document.documentElement?.dir === "rtl";
        const threshold = isRtl ? `\u2066${rawThreshold}\u2069` : rawThreshold;
        alertSummaryEl.textContent = `${modeLabel} · ${threshold}`;
      }
    }
  }
  document.getElementById("settings-ai-auto-compact-mode")?.addEventListener("change", (e) => {
    const mode = String(e.target.value || "off").trim().toLowerCase();
    window.AIAssist.patch({ autoCompactMode: mode });
  });
  document.getElementById("settings-ai-auto-compact-preset")?.addEventListener("change", (e) => {
    const preset = String(e.target.value || "balanced").trim().toLowerCase();
    if (preset === "custom") {
      autoCompactForceCustomWeb = true;
      renderAutoCompactWeb(aiAssistState.prefs);
      return;
    }
    autoCompactForceCustomWeb = false;
    const cfg = AUTO_COMPACT_PRESETS_WEB[preset];
    if (cfg) {
      window.AIAssist.patch({
        autoCompactThresholdPercent: cfg.pct,
        autoCompactThresholdTokens: cfg.tokens,
      });
    }
  });
  document.getElementById("settings-ai-auto-compact-pct")?.addEventListener("change", (e) => {
    const val = parseInt(e.target.value, 10);
    if (Number.isFinite(val) && val >= 50 && val <= 90) {
      window.AIAssist.patch({ autoCompactThresholdPercent: val });
    }
  });
  document.getElementById("settings-ai-auto-compact-tokens")?.addEventListener("change", (e) => {
    const val = parseInt(e.target.value, 10);
    if (Number.isFinite(val) && val >= 0) {
      window.AIAssist.patch({ autoCompactThresholdTokens: val });
    }
  });
  document.getElementById("settings-ai-auto-compact-settle")?.addEventListener("change", (e) => {
    const val = parseInt(e.target.value, 10);
    if (Number.isFinite(val) && val >= 60 && val <= 300) {
      window.AIAssist.patch({ autoCompactSettleSec: val });
    }
  });
  document.getElementById("settings-ai-auto-compact-idle-enabled")?.addEventListener("change", (e) => {
    window.AIAssist.patch({ autoCompactIdleEnabled: Boolean(e.target.checked) });
  });
  document.getElementById("settings-ai-auto-compact-idle-mins")?.addEventListener("change", (e) => {
    const val = parseInt(e.target.value, 10);
    if (Number.isFinite(val) && val >= 10 && val <= 60) {
      window.AIAssist.patch({ autoCompactIdleMinutes: val });
    }
  });
  document.getElementById("settings-ai-auto-compact-idle-tokens")?.addEventListener("change", (e) => {
    const val = parseInt(e.target.value, 10);
    if (Number.isFinite(val) && val >= 50000 && val <= 500000) {
      window.AIAssist.patch({ autoCompactIdleMinTokens: val });
    }
  });
  document.getElementById("settings-ai-rehydrate-scope")?.addEventListener("change", (e) => {
    const scope = String(e.target.value || "all").trim().toLowerCase();
    const paths = Array.isArray(aiAssistState.prefs.postCompactRehydratePaths)
      ? aiAssistState.prefs.postCompactRehydratePaths
      : [];
    queueRehydrateScopePatchWeb(scope, paths);
  });

  function webI18nT(s) {
    return window.I18n && typeof window.I18n.t === "function" ? window.I18n.t(s) : s;
  }

  function isRemoteHubProjectWeb(it) {
    if (!it || typeof it !== "object") return false;
    if (typeof it.id === "string" && it.id.startsWith("mgy-node:")) return true;
    if (typeof it.uri === "string" && /[?&]mgy_node=[^&]+/.test(it.uri)) return true;
    return false;
  }

  function renderRehydrateLoadingNoticeWeb(list) {
    list.textContent = "";
    const loadingEl = document.createElement("div");
    loadingEl.className = "compact-subdesc";
    loadingEl.textContent = webI18nT("正在加载项目列表…");
    list.appendChild(loadingEl);
  }

  async function queueRehydrateScopePatchWeb(rawScope, rawPaths) {
    const scope = rawScope === "include" || rawScope === "exclude" ? rawScope : "all";
    const paths = Array.isArray(rawPaths) ? Array.from(rawPaths) : [];
    if (!aiAssistState.rehydrateScopeFlushing) {
      aiAssistState.rehydrateScopeCommitted = {
        postCompactRehydrateScope: typeof aiAssistState.prefs.postCompactRehydrateScope === "string"
          ? aiAssistState.prefs.postCompactRehydrateScope
          : "",
        postCompactRehydratePaths: Array.isArray(aiAssistState.prefs.postCompactRehydratePaths)
          ? [...aiAssistState.prefs.postCompactRehydratePaths]
          : [],
      };
    }
    aiAssistState.prefs = {
      ...aiAssistState.prefs,
      postCompactRehydrateScope: scope === "all" ? "" : scope,
      postCompactRehydratePaths: paths,
    };
    syncAIAssistUI();
    aiAssistState.rehydrateScopePending = {
      postCompactRehydrateScope: scope,
      postCompactRehydratePaths: paths,
    };
    if (aiAssistState.rehydrateScopeFlushing) return;
    aiAssistState.rehydrateScopeFlushing = true;
    try {
      while (aiAssistState.rehydrateScopePending) {
        const payload = aiAssistState.rehydrateScopePending;
        aiAssistState.rehydrateScopePending = null;
        const res = await window.AIAssist.patch(payload, { optimistic: false });
        if (!res || !res.ok) {
          if (!aiAssistState.rehydrateScopePending && aiAssistState.rehydrateScopeCommitted) {
            aiAssistState.prefs = {
              ...aiAssistState.prefs,
              ...aiAssistState.rehydrateScopeCommitted,
            };
            syncAIAssistUI(res?.error || webI18nT("同步失败，请稍后重试"));
          }
          if (!aiAssistState.rehydrateScopePending) break;
          continue;
        }
        aiAssistState.rehydrateScopeCommitted = {
          postCompactRehydrateScope: typeof aiAssistState.prefs.postCompactRehydrateScope === "string"
            ? aiAssistState.prefs.postCompactRehydrateScope
            : "",
          postCompactRehydratePaths: Array.isArray(aiAssistState.prefs.postCompactRehydratePaths)
            ? [...aiAssistState.prefs.postCompactRehydratePaths]
            : [],
        };
        if (aiAssistState.rehydrateScopePending) {
          const queued = aiAssistState.rehydrateScopePending;
          aiAssistState.prefs = {
            ...aiAssistState.prefs,
            postCompactRehydrateScope: queued.postCompactRehydrateScope === "all" ? "" : queued.postCompactRehydrateScope,
            postCompactRehydratePaths: queued.postCompactRehydratePaths,
          };
          syncAIAssistUI();
        }
      }
    } finally {
      aiAssistState.rehydrateScopeFlushing = false;
      aiAssistState.rehydrateScopeCommitted = null;
    }
  }

  async function ensureRehydrateProjectsLoadedWeb(force) {
    if (aiAssistState.rehydrateProjectsLoading) return;
    if (!force && aiAssistState.rehydrateProjectsCache !== null) return;
    aiAssistState.rehydrateProjectsLoading = true;
    aiAssistState.rehydrateProjectsError = false;
    try {
      const res = await fetch("/gateway/projects", { credentials: "same-origin" });
      if (!res.ok) {
        // Leave cache null on transient failures so reopening or clicking retry refetches.
        aiAssistState.rehydrateProjectsError = true;
        return;
      }
      const data = await res.json();
      const arr = Array.isArray(data) ? data : (Array.isArray(data?.projects) ? data.projects : []);
      const seen = new Set();
      aiAssistState.rehydrateProjectsCache = arr.filter((it) => {
        if (!it || it.isCloud || it.isVirtual || isRemoteHubProjectWeb(it) || typeof it.path !== "string" || !it.path.trim()) return false;
        if (seen.has(it.path)) return false;
        seen.add(it.path);
        return true;
      });
    } catch (_) {
      aiAssistState.rehydrateProjectsError = true;
    } finally {
      aiAssistState.rehydrateProjectsLoading = false;
      renderRehydrateScopeWeb(aiAssistState.prefs);
    }
  }

  function renderRehydrateScopeWeb(p) {
    const scopeRow = document.getElementById("settings-ai-rehydrate-scope-row");
    const scopeSel = document.getElementById("settings-ai-rehydrate-scope");
    const wrap = document.getElementById("settings-ai-rehydrate-projects-wrap");
    const hint = document.getElementById("settings-ai-rehydrate-projects-hint");
    const list = document.getElementById("settings-ai-rehydrate-projects-list");
    if (!scopeRow || !scopeSel || !wrap || !list) return;

    const acMode = String(p?.autoCompactMode || "off").trim().toLowerCase();
    const enabled = Boolean(p?.postCompactRehydrateEnabled) || acMode === "notify" || acMode === "auto";
    scopeRow.classList.toggle("hidden", !enabled);
    const rawScope = String(p?.postCompactRehydrateScope || "").trim().toLowerCase();
    const scope = rawScope === "include" || rawScope === "exclude" ? rawScope : "all";
    scopeSel.value = scope;

    if (!enabled || scope === "all") {
      wrap.classList.add("hidden");
      return;
    }
    wrap.classList.remove("hidden");
    if (hint) {
      hint.textContent = webI18nT(
        scope === "include"
          ? "未勾选任何项目时将暂停所有会话的压缩回灌。"
          : "未勾选任何项目时对所有本地项目生效。"
      );
    }
    const selected = Array.isArray(p?.postCompactRehydratePaths) ? p.postCompactRehydratePaths : [];
    const selectedSet = new Set(selected);

    if (aiAssistState.rehydrateProjectsCache === null) {
      list.textContent = "";
      if (aiAssistState.rehydrateProjectsError) {
        const errWrap = document.createElement("div");
        errWrap.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:8px;padding:4px 2px;";
        const errText = document.createElement("span");
        errText.className = "compact-subdesc";
        errText.textContent = webI18nT("加载项目列表失败");
        const retryBtn = document.createElement("button");
        retryBtn.type = "button";
        retryBtn.style.cssText = "font-size:12px;color:var(--accent-color, #2563eb);background:none;border:none;cursor:pointer;padding:2px 6px;";
        retryBtn.textContent = webI18nT("重试加载");
        retryBtn.addEventListener("click", () => {
          renderRehydrateLoadingNoticeWeb(list);
          ensureRehydrateProjectsLoadedWeb(true);
        });
        errWrap.appendChild(errText);
        errWrap.appendChild(retryBtn);
        list.appendChild(errWrap);
      } else {
        renderRehydrateLoadingNoticeWeb(list);
        ensureRehydrateProjectsLoadedWeb(false);
      }
      return;
    }

    const prevScrollTop = list.scrollTop;
    const items = aiAssistState.rehydrateProjectsCache.map((it) => ({
      name: (it.alias && String(it.alias).trim()) || it.name || it.path,
      path: it.path,
    }));
    const known = new Set(items.map((it) => it.path));
    selected.forEach((sp) => {
      if (!known.has(sp)) {
        const base = sp.replace(/[\\/]+$/, "").split(/[\\/]/).pop() || sp;
        items.push({ name: base, path: sp });
      }
    });

    list.textContent = "";
    if (items.length === 0) {
      const emptyEl = document.createElement("div");
      emptyEl.className = "compact-subdesc";
      emptyEl.textContent = webI18nT("暂无本地工作区项目");
      list.appendChild(emptyEl);
      return;
    }

    items.forEach((it) => {
      const row = document.createElement("label");
      row.style.cssText = "display:flex;align-items:center;gap:10px;padding:6px 0;cursor:pointer;";
      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.checked = selectedSet.has(it.path);
      cb.addEventListener("change", () => {
        const nextSet = new Set(
          Array.isArray(aiAssistState.prefs.postCompactRehydratePaths)
            ? aiAssistState.prefs.postCompactRehydratePaths
            : []
        );
        if (cb.checked) nextSet.add(it.path);
        else nextSet.delete(it.path);
        const rawCur = String(aiAssistState.prefs.postCompactRehydrateScope || "").trim().toLowerCase();
        const activeScope = rawCur === "include" || rawCur === "exclude" ? rawCur : scope;
        queueRehydrateScopePatchWeb(activeScope, Array.from(nextSet));
      });
      const textWrap = document.createElement("div");
      textWrap.style.cssText = "display:flex;flex-direction:column;min-width:0;flex:1;";
      const nameEl = document.createElement("span");
      nameEl.setAttribute("data-i18n-skip", "1");
      nameEl.style.cssText = "font-size:13px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;";
      nameEl.textContent = it.name;
      const pathEl = document.createElement("span");
      pathEl.className = "compact-subdesc";
      pathEl.setAttribute("data-i18n-skip", "1");
      pathEl.style.cssText = "font-family:monospace;font-size:11px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;";
      pathEl.textContent = it.path;
      textWrap.appendChild(nameEl);
      textWrap.appendChild(pathEl);
      row.appendChild(cb);
      row.appendChild(textWrap);
      list.appendChild(row);
    });
    list.scrollTop = prevScrollTop;
  }

